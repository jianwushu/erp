package service

import (
	"context"
	"time"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 单据层层下推：生产订单 → 领料单 → 退料单 / 完工入库单
// 下推只生成草稿，并通过 bill_link 建立上下游追溯关系（TraceOnly，不反写数量）。
// 建单与写关联必须在同一事务内，避免关联缺失导致下游反审核守卫失效。
// ============================================================================

// PushPickFromOrder 按工单剩余应领量下推一张生产领料草稿。
func (s *Service) PushPickFromOrder(ctx context.Context, orderID uuid.UUID) (*PickDetailResp, error) {
	var out *PickDetailResp
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", orderID).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.DocStatus != docstate.Approved || head.Closed {
			return httpx.BadRequest("仅已审核且未结案的生产订单允许下推领料")
		}
		if head.MfgStatus == docstate.MfgPlanned {
			return httpx.BadRequest("生产订单尚未下达，请先下达再下推领料")
		}
		if head.MfgStatus == docstate.MfgFinished || head.MfgStatus == docstate.MfgClosed {
			return httpx.BadRequest("已完工或已关闭的生产订单不允许继续下推领料")
		}
		var boms []model.MfgOrderBom
		if err := db.Where("order_id = ?", head.ID).Order("line_no ASC").Find(&boms).Error; err != nil {
			return err
		}
		unapprovedPickByBom := make(map[uuid.UUID]decimal.Decimal)
		if s.bill != nil {
			if pickLinks, err := s.bill.ListDownstreamLineLinks(txCtx, billtype.MfgOrder, []uuid.UUID{head.ID}, billtype.MfgPick); err == nil {
				for _, ln := range pickLinks[head.ID] {
					if ln.TgtStatus != docstate.Approved {
						unapprovedPickByBom[ln.SrcLineID] = unapprovedPickByBom[ln.SrcLineID].Add(ln.Qty)
					}
				}
			}
		}
		activeWhIDs := s.resolveActiveWhIDs(txCtx, head.TargetWhID)
		var defaultWh uuid.UUID
		if len(activeWhIDs) > 0 {
			defaultWh = activeWhIDs[0]
		}
		items := make([]PickItemReq, 0, len(boms))
		bomIDs := make([]uuid.UUID, 0, len(boms))
		for i := range boms {
			b := &boms[i]
			remain := b.RequiredQty.Sub(b.IssuedQty).Add(b.ReturnedQty).Sub(unapprovedPickByBom[b.ID])
			if !remain.IsPositive() {
				continue
			}
			whID := defaultWh
			if b.IssueWhID != nil && *b.IssueWhID != uuid.Nil {
				whID = *b.IssueWhID
			}
			if whID == uuid.Nil {
				continue
			}
			bomID := b.ID
			items = append(items, PickItemReq{
				OrderBomID:  &bomID,
				ItemID:      b.ChildItemID,
				UnitID:      b.UnitID,
				Qty:         remain,
				WarehouseID: whID,
			})
			bomIDs = append(bomIDs, bomID)
		}
		if len(items) == 0 {
			return httpx.BadRequest("该生产订单没有可下推的领料明细（应领量已全部领用或无发料仓）")
		}
		pick, err := s.CreatePick(txCtx, SavePickReq{
			BillDate:      time.Now(),
			OrderID:       head.ID,
			PickType:      model.PickTypeKit,
			SourceChannel: docstate.ChannelSystem,
			Remark:        "工单 " + head.BillNo + " 下推领料",
			Items:         items,
		})
		if err != nil {
			return err
		}
		if s.bill != nil {
			links := make([]billapi.LinkInput, 0, len(pick.Items))
			for _, it := range pick.Items {
				if it.OrderBomID == nil || !it.BaseQty.IsPositive() {
					continue
				}
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.MfgOrder,
					SrcID:     head.ID,
					SrcLineID: *it.OrderBomID,
					TgtLineID: it.ID,
					Qty:       it.BaseQty,
					RuleCode:  "mfg_order_to_pick",
					TraceOnly: true,
				})
			}
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.MfgPick, pick.ID, pick.DocStatus, links); err != nil {
					return err
				}
			}
		}
		out = pick
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PushReturnFromPick 按已审核领料单，下推一张生产退料草稿（数量默认取领料量，可在草稿中调整）。
func (s *Service) PushReturnFromPick(ctx context.Context, pickID uuid.UUID) (*ReturnDetailResp, error) {
	var out *ReturnDetailResp
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var pick model.MfgPick
		if err := db.Where("id = ?", pickID).First(&pick).Error; err != nil {
			return httpx.NotFound("生产领料单不存在")
		}
		if pick.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核过账的生产领料单允许下推退料")
		}
		var items []model.MfgPickItem
		if err := db.Where("pick_id = ?", pick.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return err
		}
		returnedByPickItem := make(map[uuid.UUID]decimal.Decimal)
		if s.bill != nil {
			if retLinks, err := s.bill.ListDownstreamLineLinks(txCtx, billtype.MfgPick, []uuid.UUID{pick.ID}, billtype.MfgReturn); err == nil {
				for _, ln := range retLinks[pick.ID] {
					if ln.TgtStatus != docstate.Voided {
						returnedByPickItem[ln.SrcLineID] = returnedByPickItem[ln.SrcLineID].Add(ln.Qty)
					}
				}
			}
		}
		retItems := make([]ReturnItemReq, 0, len(items))
		retLines := make([]model.MfgPickItem, 0, len(items))
		for _, it := range items {
			if !it.Qty.IsPositive() {
				continue
			}
			qty := it.Qty
			if returnedBase := returnedByPickItem[it.ID]; returnedBase.IsPositive() && it.BaseQty.IsPositive() {
				remBase := it.BaseQty.Sub(returnedBase)
				if !remBase.IsPositive() {
					continue
				}
				if remBase.LessThan(it.BaseQty) {
					qty = money.RoundQty(it.Qty.Mul(remBase).Div(it.BaseQty), 6)
				}
			}
			if !qty.IsPositive() {
				continue
			}
			retItems = append(retItems, ReturnItemReq{
				OrderBomID:  it.OrderBomID,
				ItemID:      it.ItemID,
				UnitID:      it.UnitID,
				Qty:         qty,
				WarehouseID: it.WarehouseID,
				BatchNo:     it.BatchNo,
			})
			retLines = append(retLines, it)
		}
		if len(retItems) == 0 {
			return httpx.BadRequest("该领料单没有可下推的退料明细")
		}
		ret, err := s.CreateReturn(txCtx, SaveReturnReq{
			BillDate:      time.Now(),
			OrderID:       pick.OrderID,
			ReturnType:    model.ReturnTypeSurplus,
			ReturnReason:  "领料单 " + pick.BillNo + " 下推退料",
			SourceChannel: docstate.ChannelSystem,
			Items:         retItems,
		})
		if err != nil {
			return err
		}
		if s.bill != nil {
			links := make([]billapi.LinkInput, 0, len(ret.Items))
			for i, it := range ret.Items {
				if i >= len(retLines) {
					break
				}
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.MfgPick,
					SrcID:     pick.ID,
					SrcLineID: retLines[i].ID,
					TgtLineID: it.ID,
					Qty:       it.BaseQty,
					RuleCode:  "mfg_pick_to_return",
					TraceOnly: true,
				})
			}
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.MfgReturn, ret.ID, ret.DocStatus, links); err != nil {
					return err
				}
			}
		}
		out = ret
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PushReceiptFromPick 按已审核领料单对应的工单，下推一张完工入库草稿（合格量 = 计划量 − 已完工量）。
func (s *Service) PushReceiptFromPick(ctx context.Context, pickID uuid.UUID) (*ReceiptDetailResp, error) {
	var out *ReceiptDetailResp
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var pick model.MfgPick
		if err := db.Where("id = ?", pickID).First(&pick).Error; err != nil {
			return httpx.NotFound("生产领料单不存在")
		}
		if pick.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核过账的生产领料单允许下推入库")
		}
		var head model.MfgOrder
		if err := db.Where("id = ?", pick.OrderID).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止下推完工入库")
		}
		var unapprovedGoodQty decimal.Decimal
		if err := db.Model(&model.MfgReceipt{}).
			Select("COALESCE(SUM(total_good_qty), 0)").
			Where("order_id = ? AND doc_status NOT IN ?", head.ID, []string{docstate.Approved, docstate.Voided}).
			Scan(&unapprovedGoodQty).Error; err != nil {
			return err
		}
		occupied := head.CompletedQty.Add(unapprovedGoodQty)
		remain := head.PlanQty.Sub(occupied)
		if !remain.IsPositive() {
			return httpx.BadRequest("该工单计划数量已全部完工或已生成完工入库草稿，无需再下推入库")
		}
		var boms []model.MfgOrderBom
		if err := db.Where("order_id = ?", head.ID).Order("line_no ASC").Find(&boms).Error; err != nil {
			return err
		}
		if maxReceivable, hasBom := CalcMaxReceivableQty(head, boms, occupied); hasBom {
			if !maxReceivable.IsPositive() {
				return httpx.BadRequest("当前已领物料库存不足以继续完工入库，请先补领物料")
			}
			if maxReceivable.LessThan(remain) {
				remain = maxReceivable
			}
		}
		whID := uuid.Nil
		if head.TargetWhID != nil {
			whID = *head.TargetWhID
		}
		if whID == uuid.Nil && pick.WarehouseID != nil {
			whID = *pick.WarehouseID
		}
		if whID == uuid.Nil {
			return httpx.BadRequest("工单未设置完工入库仓，无法下推入库")
		}
		receipt, err := s.CreateReceipt(txCtx, SaveReceiptReq{
			BillDate:      time.Now(),
			OrderID:       head.ID,
			WarehouseID:   &whID,
			SourceChannel: docstate.ChannelSystem,
			Remark:        "领料单 " + pick.BillNo + " 下推完工入库",
			Items: []ReceiptItemReq{{
				GoodQty:     remain,
				WarehouseID: whID,
			}},
		})
		if err != nil {
			return err
		}
		if s.bill != nil && len(receipt.Items) > 0 {
			var items []model.MfgPickItem
			_ = db.Where("pick_id = ?", pick.ID).Order("line_no ASC").Limit(1).Find(&items).Error
			var srcLineID uuid.UUID
			if len(items) > 0 {
				srcLineID = items[0].ID
			} else {
				srcLineID = pick.ID
			}
			if err := s.bill.Link(txCtx, billtype.MfgReceipt, receipt.ID, receipt.DocStatus, []billapi.LinkInput{{
				SrcType:   billtype.MfgPick,
				SrcID:     pick.ID,
				SrcLineID: srcLineID,
				TgtLineID: receipt.Items[0].ID,
				Qty:       remain,
				RuleCode:  "mfg_pick_to_receipt",
				TraceOnly: true,
			}}); err != nil {
				return err
			}
		}
		out = receipt
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
