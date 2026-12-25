package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	msgapi "base-admin/modules/platform/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/mfg/model"
	purapi "base-admin/modules/scm/pur/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 下达库存预扣、缺料三级联动、替代料补位与再预扣（docs/26 §3~§4）
// ============================================================================

type ReleaseResult struct {
	OrderID       uuid.UUID         `json:"orderId"`
	BillNo        string            `json:"billNo"`
	MfgStatus     string            `json:"mfgStatus"`
	ReserveMode   string            `json:"reserveMode"`
	ActionTaken   string            `json:"actionTaken,omitempty"`
	GeneratedPrID *uuid.UUID        `json:"generatedPrId,omitempty"`
	GeneratedPrNo string            `json:"generatedPrNo,omitempty"`
	Shortages     []ShortageLogView `json:"shortages,omitempty"`
}

type ShortageLogView struct {
	ID               uuid.UUID        `json:"id"`
	OrderID          uuid.UUID        `json:"orderId"`
	OrderBomID       uuid.UUID        `json:"orderBomId"`
	OrderBillNo      string           `json:"orderBillNo"`
	ItemID           uuid.UUID        `json:"itemId"`
	ItemCode         string           `json:"itemCode,omitempty"`
	ItemName         string           `json:"itemName,omitempty"`
	Spec             string           `json:"spec,omitempty"`
	UnitName         string           `json:"unitName,omitempty"`
	WarehouseID      *uuid.UUID       `json:"warehouseId,omitempty"`
	PlanTrackNo      string           `json:"planTrackNo"`
	RequiredQty      decimal.Decimal  `json:"requiredQty"`
	AvailableQty     decimal.Decimal  `json:"availableQty"`
	InTransitQty     decimal.Decimal  `json:"inTransitQty"`
	ShortageQty      decimal.Decimal  `json:"shortageQty"`
	PrQty            decimal.Decimal  `json:"prQty"`
	ActionTaken      string           `json:"actionTaken"`
	PrID             *uuid.UUID       `json:"prId,omitempty"`
	PrBillNo         string           `json:"prBillNo"`
	EstAmount        *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Notified         bool             `json:"notified"`
	Resolved         bool             `json:"resolved"`
	ResolvedAt       *time.Time       `json:"resolvedAt,omitempty"`
	Remark           string           `json:"remark"`
	CreatedAt        time.Time        `json:"createdAt"`
}

type SubstituteCandidate struct {
	OrderBomID     uuid.UUID       `json:"orderBomId"`
	MainItemID     uuid.UUID       `json:"mainItemId"`
	MainItemCode   string          `json:"mainItemCode"`
	MainItemName   string          `json:"mainItemName"`
	ShortageQty    decimal.Decimal `json:"shortageQty"`
	SubItemID      uuid.UUID       `json:"subItemId"`
	SubItemCode    string          `json:"subItemCode"`
	SubItemName    string          `json:"subItemName"`
	SubSpec        string          `json:"subSpec"`
	SubUnitName    string          `json:"subUnitName"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	SubRequiredQty decimal.Decimal `json:"subRequiredQty"`
	SubAvailable   decimal.Decimal `json:"subAvailable"`
	Priority       int             `json:"priority"`
}

type ApplySubstituteReq struct {
	OrderBomID uuid.UUID `json:"orderBomId" binding:"required"`
	SubItemID  uuid.UUID `json:"subItemId" binding:"required"`
}

// ReleaseOrder 下达生产订单并执行库存预扣与缺料联动（partial / strict）。
func (s *Service) ReleaseOrder(ctx context.Context, id uuid.UUID) (*ReleaseResult, error) {
	reserveMode := "partial"
	if s.bill != nil {
		if v, err := s.bill.GetParam(ctx, "mfg.reserve.mode"); err == nil && (v == "strict" || v == "partial") {
			reserveMode = v
		}
	}
	partialAllowed := reserveMode != "strict"

	var head model.MfgOrder
	var boms []model.MfgOrderBom
	var shortageItems []shortageCalcItem

	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequestKey("mfg.err.notApproved")
		}
		if head.MfgStatus != docstate.MfgPlanned {
			return httpx.BadRequestKey("mfg.err.alreadyReleased")
		}
		if err := db.Where("order_id = ?", head.ID).Order("line_no ASC").Find(&boms).Error; err != nil {
			return err
		}

		// 确定可预扣仓库集合（默认全部启用仓库）
		activeWhIDs := s.resolveActiveWhIDs(txCtx, head.TargetWhID)
		resLines, calcShortages, err := s.reserveBomLines(txCtx, head, boms, activeWhIDs, partialAllowed)
		if err != nil {
			return err
		}
		shortageItems = calcShortages

		// 更新每一行 reserved_qty / shortage_qty（不再计算订单级齐套率/缺料项数）
		for i := range boms {
			b := &boms[i]
			if addQty, ok := resLines[b.ID]; ok && addQty.IsPositive() {
				b.ReservedQty = b.ReservedQty.Add(addQty)
			}
			netIssued := b.IssuedQty.Sub(b.ReturnedQty)
			if netIssued.IsNegative() {
				netIssued = decimal.Zero
			}
			shQty := b.RequiredQty.Sub(netIssued).Sub(b.ReservedQty)
			if shQty.IsNegative() {
				shQty = decimal.Zero
			}
			b.ShortageQty = shQty
			if err := db.Model(&model.MfgOrderBom{}).Where("id = ?", b.ID).Updates(map[string]any{
				"reserved_qty": b.ReservedQty,
				"shortage_qty": b.ShortageQty,
				"updated_at":   time.Now(),
			}).Error; err != nil {
				return err
			}
		}

		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"mfg_status":  docstate.MfgReleased,
			"released_by": uid,
			"released_at": &now,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		head.MfgStatus = docstate.MfgReleased
		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &ReleaseResult{
		OrderID:     head.ID,
		BillNo:      head.BillNo,
		MfgStatus:   head.MfgStatus,
		ReserveMode: reserveMode,
	}

	// 存在缺料时写入缺料记录并发送通知（采购申请由人工在工单详情触发）
	if len(shortageItems) > 0 {
		action, prID, prNo, logs, handleErr := s.handleShortages(ctx, head, shortageItems, false)
		if handleErr != nil {
			// 自动触发补采失败时降级记录 notify 缺料跟踪，保留缺料可见性供后续手工点击「增量补采」
			logs = s.recordFallbackShortageLogs(ctx, head, shortageItems, handleErr)
			action = "notify"
		}
		res.ActionTaken = action
		res.GeneratedPrID = prID
		res.GeneratedPrNo = prNo
		res.Shortages = s.enrichShortageViews(ctx, logs)
		mask.Apply(ctx, &res.Shortages)
	}
	return res, nil
}

// onShortagePRUnlinked 缺料采购申请被删除或作废时，同事务同步校准上游工单用料 pr_qty 与缺料日志。
func (s *Service) onShortagePRUnlinked(txCtx context.Context, prID uuid.UUID, removed []billapi.LinkInput) error {
	if prID == uuid.Nil {
		return nil
	}
	db := pgdb.DB(txCtx)
	orderIDSet := make(map[uuid.UUID]struct{})
	for _, r := range removed {
		if r.SrcType == billtype.MfgOrder && r.SrcID != uuid.Nil {
			orderIDSet[r.SrcID] = struct{}{}
		}
	}
	var logOrderIDs []uuid.UUID
	if err := db.Model(&model.MfgShortageLog{}).
		Where("pr_id = ?", prID).
		Distinct("order_id").
		Pluck("order_id", &logOrderIDs).Error; err != nil {
		return err
	}
	for _, oid := range logOrderIDs {
		if oid != uuid.Nil {
			orderIDSet[oid] = struct{}{}
		}
	}
	if len(orderIDSet) == 0 {
		return nil
	}
	for orderID := range orderIDSet {
		var boms []model.MfgOrderBom
		if err := db.Where("order_id = ?", orderID).Order("line_no ASC, created_at ASC").Find(&boms).Error; err != nil {
			return err
		}
		if err := s.syncPurchaseArrangement(txCtx, orderID, boms); err != nil {
			return err
		}
	}
	return nil
}

// syncPurchaseArrangement 以仍有效的采购申请校准用料行 pr_qty 与缺料日志；关联申请被删除/作废/关闭后同步清除/重算。
func (s *Service) syncPurchaseArrangement(ctx context.Context, parentID uuid.UUID, boms []model.MfgOrderBom) error {
	if len(boms) == 0 || (s.pur == nil && s.bill == nil) {
		return nil
	}
	arr := s.collectBomArrangement(ctx, parentID, boms)
	db := pgdb.DB(ctx)
	now := time.Now()
	bomIDs := make([]uuid.UUID, 0, len(boms))
	for i := range boms {
		bomIDs = append(bomIDs, boms[i].ID)
	}
	var openLogs []model.MfgShortageLog
	if err := db.Where("order_bom_id IN ? AND resolved = false", bomIDs).Find(&openLogs).Error; err != nil {
		return err
	}
	logsByBom := make(map[uuid.UUID][]model.MfgShortageLog, len(openLogs))
	for _, l := range openLogs {
		logsByBom[l.OrderBomID] = append(logsByBom[l.OrderBomID], l)
	}

	for i := range boms {
		b := &boms[i]
		eff := arr.prQty[b.ID]
		if !b.PrQty.Equal(eff) {
			if err := db.Model(&model.MfgOrderBom{}).Where("id = ?", b.ID).
				Updates(map[string]any{"pr_qty": eff, "updated_at": now}).Error; err != nil {
				return err
			}
			b.PrQty = eff
		}

		effPrID, effBillNo, effRemark, effAction, eff := calcShortageLogSync(arr.prDocs[b.ID], eff)

		for _, lg := range logsByBom[b.ID] {
			samePrID := (lg.PrID == nil && effPrID == nil) || (lg.PrID != nil && effPrID != nil && *lg.PrID == *effPrID)
			if samePrID && lg.PrQty.Equal(eff) && lg.PrBillNo == effBillNo && lg.ActionTaken == effAction {
				continue
			}
			upd := map[string]any{
				"pr_id":        effPrID,
				"pr_bill_no":   effBillNo,
				"pr_qty":       eff,
				"action_taken": effAction,
				"updated_at":   now,
			}
			if effRemark != "" {
				upd["remark"] = effRemark
			} else if strings.HasPrefix(lg.Remark, "累计补采申请:") {
				upd["remark"] = ""
			}
			if effPrID == nil {
				upd["est_amount"] = decimal.Zero
				upd["est_amount_with_tax"] = decimal.Zero
			}
			if err := db.Model(&model.MfgShortageLog{}).Where("id = ?", lg.ID).Updates(upd).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// calcShortageLogSync 纯函数：根据当前仍活跃的补料申请单，计算缺料日志应保留的关联信息。
func calcShortageLogSync(docs []BomRelatedDoc, curQty decimal.Decimal) (effPrID *uuid.UUID, effBillNo, effRemark, effAction string, effQty decimal.Decimal) {
	for _, d := range docs {
		if !d.Active {
			continue
		}
		idCopy := d.DocID
		effPrID = &idCopy
		var extra string
		effBillNo, extra = mergePrBillNos(effBillNo, d.BillNo)
		if extra != "" {
			effRemark = extra
		}
	}
	if effPrID != nil && curQty.IsPositive() {
		return effPrID, effBillNo, effRemark, "draft_pr", curQty
	}
	return nil, "", "", "notify", decimal.Zero
}

// UnreleaseOrder 反下达生产订单，释放全部预扣。
func (s *Service) UnreleaseOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.MfgStatus != docstate.MfgReleased {
			return httpx.BadRequestKey("mfg.err.cannotUnrelease")
		}
		var issuedCnt int64
		if err := db.Model(&model.MfgOrderBom{}).Where("order_id = ? AND issued_qty > 0", head.ID).Count(&issuedCnt).Error; err != nil {
			return err
		}
		if issuedCnt > 0 {
			return httpx.BadRequestKey("mfg.err.cannotUnrelease")
		}
		if s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.MfgOrder, head.ID, nil); err != nil {
				return err
			}
		}
		if err := db.Model(&model.MfgOrderBom{}).Where("order_id = ?", head.ID).Updates(map[string]any{
			"reserved_qty": decimal.Zero,
			"shortage_qty": decimal.Zero,
		}).Error; err != nil {
			return err
		}
		now := time.Now()
		_ = db.Model(&model.MfgShortageLog{}).
			Where("order_id = ? AND resolved = false", head.ID).
			Updates(map[string]any{"resolved": true, "resolved_at": &now, "updated_at": now}).Error
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"mfg_status":  docstate.MfgPlanned,
			"released_by": nil,
			"released_at": nil,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// ReReserveOrder 缺料再预扣（采购入库到货后，对已下达但有缺口的工单补扣新到货库存）。
func (s *Service) ReReserveOrder(ctx context.Context, id uuid.UUID) (*ReleaseResult, error) {
	var head model.MfgOrder
	var boms []model.MfgOrderBom

	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.MfgStatus != docstate.MfgReleased && head.MfgStatus != docstate.MfgStarted {
			return httpx.BadRequest("仅已下达或已开工的生产订单支持缺料再预扣")
		}
		if err := db.Where("order_id = ?", head.ID).Order("line_no ASC").Find(&boms).Error; err != nil {
			return err
		}
		activeWhIDs := s.resolveActiveWhIDs(txCtx, head.TargetWhID)
		resLines, _, err := s.reserveBomLines(txCtx, head, boms, activeWhIDs, true)
		if err != nil {
			return err
		}

		now := time.Now()
		for i := range boms {
			b := &boms[i]
			if addQty, ok := resLines[b.ID]; ok && addQty.IsPositive() {
				b.ReservedQty = b.ReservedQty.Add(addQty)
			}
			netIssued := b.IssuedQty.Sub(b.ReturnedQty)
			if netIssued.IsNegative() {
				netIssued = decimal.Zero
			}
			shQty := b.RequiredQty.Sub(netIssued).Sub(b.ReservedQty)
			if shQty.IsNegative() {
				shQty = decimal.Zero
			}
			b.ShortageQty = shQty
			if !shQty.IsPositive() {
				_ = db.Model(&model.MfgShortageLog{}).
					Where("order_bom_id = ? AND resolved = false", b.ID).
					Updates(map[string]any{"resolved": true, "resolved_at": &now, "updated_at": now}).Error
			} else {
				_ = db.Model(&model.MfgShortageLog{}).
					Where("order_bom_id = ? AND resolved = false", b.ID).
					Updates(map[string]any{"shortage_qty": shQty, "updated_at": now}).Error
			}
			if err := db.Model(&model.MfgOrderBom{}).Where("id = ?", b.ID).Updates(map[string]any{
				"reserved_qty": b.ReservedQty,
				"shortage_qty": b.ShortageQty,
				"updated_at":   now,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &ReleaseResult{
		OrderID:     head.ID,
		BillNo:      head.BillNo,
		MfgStatus:   head.MfgStatus,
		ReserveMode: "partial",
	}, nil
}

// ListSubstitutes 查询工单缺料行可用的替代料方案（含替代料可用库存，docs/26 §3）。
func (s *Service) ListSubstitutes(ctx context.Context, orderID uuid.UUID) ([]SubstituteCandidate, error) {
	db := pgdb.DB(ctx)
	var boms []model.MfgOrderBom
	if err := db.Where("order_id = ? AND shortage_qty > 0", orderID).Order("line_no ASC").Find(&boms).Error; err != nil {
		return nil, err
	}
	if len(boms) == 0 || s.mdm == nil {
		return nil, nil
	}
	bomItemIDs := make([]uuid.UUID, 0, len(boms))
	mainItemIDs := make([]uuid.UUID, 0, len(boms))
	for _, b := range boms {
		mainItemIDs = append(mainItemIDs, b.ChildItemID)
		if b.BomItemID != nil {
			bomItemIDs = append(bomItemIDs, *b.BomItemID)
		}
	}
	subMap, err := s.mdm.ListBomSubstitutes(ctx, bomItemIDs)
	if err != nil {
		return nil, err
	}
	mainItems, _ := s.mdm.GetItems(ctx, mainItemIDs)

	subItemIDs := make([]uuid.UUID, 0)
	for _, subs := range subMap {
		for _, sub := range subs {
			subItemIDs = append(subItemIDs, sub.SubItemID)
		}
	}
	availByItem := s.queryAvailableByItem(ctx, subItemIDs, nil)

	out := make([]SubstituteCandidate, 0)
	for _, b := range boms {
		if b.BomItemID == nil {
			continue
		}
		subs := subMap[*b.BomItemID]
		mainInfo := mainItems[b.ChildItemID]
		for _, sub := range subs {
			conv := sub.ConversionRate
			if !conv.IsPositive() {
				conv = decimal.NewFromInt(1)
			}
			subReq := money.RoundQty(b.ShortageQty.Mul(conv), 6)
			out = append(out, SubstituteCandidate{
				OrderBomID:     b.ID,
				MainItemID:     b.ChildItemID,
				MainItemCode:   mainInfo.ItemCode,
				MainItemName:   mainInfo.ItemName,
				ShortageQty:    b.ShortageQty,
				SubItemID:      sub.SubItemID,
				SubItemCode:    sub.SubItemCode,
				SubItemName:    sub.SubItemName,
				SubSpec:        sub.SubSpec,
				SubUnitName:    sub.SubUnitName,
				ConversionRate: conv,
				SubRequiredQty: subReq,
				SubAvailable:   availByItem[sub.SubItemID],
				Priority:       sub.Priority,
			})
		}
	}
	return out, nil
}

// ApplySubstitute 人工确认后用替代料替换工单用料行，若工单已下达则释放原行预扣并锁定替代料。
func (s *Service) ApplySubstitute(ctx context.Context, orderID uuid.UUID, req ApplySubstituteReq) (*OrderDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", orderID).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.MfgStatus != docstate.MfgPlanned && head.MfgStatus != docstate.MfgReleased {
			return httpx.BadRequest("仅计划中或已下达（未开工）的生产订单允许替代料替换")
		}
		var bom model.MfgOrderBom
		if err := db.Where("id = ? AND order_id = ?", req.OrderBomID, orderID).First(&bom).Error; err != nil {
			return httpx.NotFound("工单用料行不存在")
		}
		if bom.IssuedQty.IsPositive() {
			return httpx.BadRequest("该用料行已有领料，禁止替换")
		}

		// 查找替代料换算系数：目标物料必须命中"本用料行声明过的替代料"，否则拒绝。
		// 禁止把任意物料（含其他 BOM 版本里的物料）直接换进来，避免跨 BOM 混搭。
		conv := decimal.NewFromInt(1)
		subUnitID := bom.UnitID
		matched := false
		if s.mdm != nil && bom.BomItemID != nil {
			if subMap, err := s.mdm.ListBomSubstitutes(txCtx, []uuid.UUID{*bom.BomItemID}); err == nil {
				for _, sub := range subMap[*bom.BomItemID] {
					if sub.SubItemID == req.SubItemID {
						matched = true
						if sub.ConversionRate.IsPositive() {
							conv = sub.ConversionRate
						}
						if sub.SubUnitID != uuid.Nil {
							subUnitID = sub.SubUnitID
						}
						break
					}
				}
			}
		}
		if !matched {
			return httpx.BadRequest("该物料不是本用料行声明过的替代料，禁止替换（请改用整单换 BOM 或先在本行配置替代料）")
		}

		// 若已下达，先释放原行预扣
		if head.MfgStatus == docstate.MfgReleased && s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.MfgOrder, head.ID, []uuid.UUID{bom.ID}); err != nil {
				return err
			}
		}

		origItemID := bom.ChildItemID
		newReqQty := money.RoundQty(bom.RequiredQty.Mul(conv), 6)
		bom.OrigItemID = &origItemID
		bom.ChildItemID = req.SubItemID
		bom.UnitID = subUnitID
		bom.RequiredQty = newReqQty
		bom.ReservedQty = decimal.Zero
		bom.ShortageQty = newReqQty
		bom.IsSubstituted = true

		if err := db.Model(&model.MfgOrderBom{}).Where("id = ?", bom.ID).Updates(map[string]any{
			"orig_item_id":   bom.OrigItemID,
			"child_item_id":  bom.ChildItemID,
			"unit_id":        bom.UnitID,
			"required_qty":   bom.RequiredQty,
			"reserved_qty":   decimal.Zero,
			"shortage_qty":   bom.ShortageQty,
			"is_substituted": true,
			"updated_at":     time.Now(),
		}).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// 若工单已下达，立刻对新替代料执行再预扣
	var head model.MfgOrder
	if err := pgdb.DB(ctx).Where("id = ?", orderID).First(&head).Error; err == nil && head.MfgStatus == docstate.MfgReleased {
		_, _ = s.ReReserveOrder(ctx, orderID)
	}
	return s.GetOrder(ctx, orderID)
}

// TriggerShortagePR 对指定生产订单未补采的增量缺料手工触发一次补采；bomIDs 非空时只处理指定用料行。
func (s *Service) TriggerShortagePR(ctx context.Context, orderID uuid.UUID, bomIDs []uuid.UUID) (*ReleaseResult, error) {
	var head model.MfgOrder
	var action string
	var prID *uuid.UUID
	var prNo string
	var logs []model.MfgShortageLog
	var notify *shortageNotifyInfo

	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", orderID).First(&head).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mfg.err.orderNotFound")
			}
			return err
		}
		if head.Closed || head.MfgStatus == docstate.MfgClosed || head.MfgStatus == docstate.MfgFinished {
			return httpx.BadRequest("已完工或已结案的生产订单禁止触发缺料补采")
		}
		if head.MfgStatus == docstate.MfgPlanned {
			return httpx.BadRequest("生产订单尚未下达预扣，请先下达后再处理缺料")
		}
		var boms []model.MfgOrderBom
		q := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_id = ? AND shortage_qty > 0", orderID).
			Order("line_no ASC")
		if len(bomIDs) > 0 {
			q = q.Where("id IN ?", bomIDs)
		}
		if err := q.Find(&boms).Error; err != nil {
			return err
		}
		if len(boms) == 0 {
			return httpx.BadRequest("所选生产订单用料当前无缺料")
		}
		// 关联采购申请被删除/作废/关闭时校准 pr_qty，允许再次发起补采
		if err := s.syncPurchaseArrangement(txCtx, head.ID, boms); err != nil {
			return err
		}
		items := FilterIncrementalShortageBoms(boms)
		if len(items) == 0 {
			return httpx.BadRequest("该生产订单当前缺料已全部触发补采，暂无新增增量缺口")
		}
		var err error
		action, prID, prNo, logs, notify, err = s.handleShortagesInTx(txCtx, head, items, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.sendShortageNotify(ctx, notify)

	views := s.enrichShortageViews(ctx, logs)
	mask.Apply(ctx, &views)
	return &ReleaseResult{
		OrderID:       head.ID,
		BillNo:        head.BillNo,
		MfgStatus:     head.MfgStatus,
		ActionTaken:   action,
		GeneratedPrID: prID,
		GeneratedPrNo: prNo,
		Shortages:     views,
	}, nil
}

// ============================================================================
// 内部预扣与缺料联动核心算法
// ============================================================================

type shortageCalcItem struct {
	Bom          model.MfgOrderBom
	AvailableQty decimal.Decimal
	InTransitQty decimal.Decimal
	ShortageQty  decimal.Decimal
	FromTrigger  bool
}

type shortageNotifyInfo struct {
	Head         model.MfgOrder
	ItemCount    int
	PrBillNo     string
	TotalEstExcl decimal.Decimal
	TotalEstIncl decimal.Decimal
}

// FilterIncrementalShortageBoms 过滤存在净增量缺口（shortage_qty - pr_qty > 0）的用料行。
func FilterIncrementalShortageBoms(boms []model.MfgOrderBom) []shortageCalcItem {
	items := make([]shortageCalcItem, 0, len(boms))
	for _, b := range boms {
		if !b.ShortageQty.Sub(b.PrQty).IsPositive() {
			continue
		}
		items = append(items, shortageCalcItem{
			Bom:          b,
			AvailableQty: b.ReservedQty,
			ShortageQty:  b.ShortageQty,
			FromTrigger:  true,
		})
	}
	return items
}

func mergePrBillNos(existingNo, newNo string) (billNo string, extraRemark string) {
	existingNo = strings.TrimSpace(existingNo)
	newNo = strings.TrimSpace(newNo)
	if newNo == "" {
		return existingNo, ""
	}
	if existingNo == "" {
		return newNo, ""
	}
	for _, part := range strings.Split(existingNo, ",") {
		if strings.TrimSpace(part) == newNo {
			return existingNo, ""
		}
	}
	combined := existingNo + "," + newNo
	if len(combined) <= 64 {
		return combined, ""
	}
	return newNo, "累计补采申请: " + combined
}

// BuildMergedShortageLog 计算单条用料缺口在现有未解决跟踪记录基础上合并更新后的日志状态（纯函数，便于单测）。
func BuildMergedShortageLog(
	existing *model.MfgShortageLog,
	head model.MfgOrder,
	it shortageCalcItem,
	addPrQty decimal.Decimal,
	action string,
	prID *uuid.UUID,
	prBillNo string,
	estExcl, estIncl decimal.Decimal,
) model.MfgShortageLog {
	totalPrQty := it.Bom.PrQty.Add(addPrQty)
	if existing == nil {
		return model.MfgShortageLog{
			OrderID:          head.ID,
			OrderBomID:       it.Bom.ID,
			OrderBillNo:      head.BillNo,
			ItemID:           it.Bom.ChildItemID,
			WarehouseID:      it.Bom.IssueWhID,
			PlanTrackNo:      head.PlanTrackNo,
			RequiredQty:      it.Bom.RequiredQty,
			AvailableQty:     it.AvailableQty,
			InTransitQty:     it.InTransitQty,
			ShortageQty:      it.ShortageQty,
			PrQty:            totalPrQty,
			ActionTaken:      action,
			PrID:             prID,
			PrBillNo:         prBillNo,
			EstAmount:        estExcl,
			EstAmountWithTax: estIncl,
			Notified:         true,
			Resolved:         false,
		}
	}

	merged := *existing
	merged.OrderBillNo = head.BillNo
	merged.ItemID = it.Bom.ChildItemID
	merged.WarehouseID = it.Bom.IssueWhID
	merged.PlanTrackNo = head.PlanTrackNo
	merged.RequiredQty = it.Bom.RequiredQty
	if !it.FromTrigger {
		merged.AvailableQty = it.AvailableQty
		merged.InTransitQty = it.InTransitQty
	}
	merged.ShortageQty = it.ShortageQty
	merged.PrQty = totalPrQty
	if prID != nil || merged.ActionTaken == "" || merged.ActionTaken == "notify" {
		merged.ActionTaken = action
	}
	if prID != nil {
		merged.PrID = prID
	}
	mergedNo, extraRemark := mergePrBillNos(merged.PrBillNo, prBillNo)
	merged.PrBillNo = mergedNo
	if extraRemark != "" {
		merged.Remark = extraRemark
	} else if prID != nil && strings.HasPrefix(merged.Remark, "自动触发补采失败") {
		merged.Remark = ""
	}
	// 原记录尚未触发过 PR（pr_qty=0）时，本次估价已覆盖当前全部缺口，直接覆盖避免翻倍
	if existing.PrQty.IsZero() {
		merged.EstAmount = estExcl
		merged.EstAmountWithTax = estIncl
	} else if addPrQty.IsPositive() {
		merged.EstAmount = existing.EstAmount.Add(estExcl)
		merged.EstAmountWithTax = existing.EstAmountWithTax.Add(estIncl)
	}
	merged.Notified = true
	merged.Resolved = false
	merged.ResolvedAt = nil
	return merged
}

func (s *Service) resolveActiveWhIDs(ctx context.Context, fallbackWh *uuid.UUID) []uuid.UUID {
	if s.mdm != nil {
		if whs, err := s.mdm.ListActiveWarehouses(ctx); err == nil && len(whs) > 0 {
			ids := make([]uuid.UUID, 0, len(whs))
			for _, w := range whs {
				ids = append(ids, w.ID)
			}
			return ids
		}
	}
	if fallbackWh != nil && *fallbackWh != uuid.Nil {
		return []uuid.UUID{*fallbackWh}
	}
	return nil
}

func (s *Service) reserveBomLines(
	txCtx context.Context,
	head model.MfgOrder,
	boms []model.MfgOrderBom,
	activeWhIDs []uuid.UUID,
	partialAllowed bool,
) (map[uuid.UUID]decimal.Decimal, []shortageCalcItem, error) {
	reservedByBom := make(map[uuid.UUID]decimal.Decimal, len(boms))
	if len(boms) == 0 {
		return reservedByBom, nil, nil
	}

	itemIDs := make([]uuid.UUID, 0, len(boms))
	for _, b := range boms {
		itemIDs = append(itemIDs, b.ChildItemID)
	}

	// 查询可用量与预计入库（按仓库+物料）
	availByWhItem := make(map[string]invapi.AvailableSummary)
	whListByItem := make(map[uuid.UUID][]invapi.AvailableSummary)
	if s.inv != nil {
		sums, err := s.inv.QueryAvailable(txCtx, invapi.AvailableFilter{
			WarehouseIDs:        activeWhIDs,
			ItemIDs:             itemIDs,
			IncludeSupplyDemand: true,
		})
		if err != nil {
			return nil, nil, err
		}
		for _, sm := range sums {
			k := sm.WarehouseID.String() + ":" + sm.ItemID.String()
			availByWhItem[k] = sm
			whListByItem[sm.ItemID] = append(whListByItem[sm.ItemID], sm)
		}
	}

	reserveLines := make([]invapi.ReserveLine, 0, len(boms))
	shortages := make([]shortageCalcItem, 0)

	for _, b := range boms {
		netIssued := b.IssuedQty.Sub(b.ReturnedQty)
		if netIssued.IsNegative() {
			netIssued = decimal.Zero
		}
		need := b.RequiredQty.Sub(netIssued).Sub(b.ReservedQty)
		if !need.IsPositive() {
			continue
		}

		// 选择扣减仓库：优先行指定发料仓，否则遍历启用仓库中可用量最大的仓
		var avail decimal.Decimal
		var inTransit decimal.Decimal
		var targetWh uuid.UUID

		if b.IssueWhID != nil && *b.IssueWhID != uuid.Nil {
			targetWh = *b.IssueWhID
			sm := availByWhItem[targetWh.String()+":"+b.ChildItemID.String()]
			avail = sm.AvailableQty
			inTransit = sm.ExpectedInQty.Add(sm.InTransitQty)
		} else {
			bestAvail := decimal.Zero
			for _, sm := range whListByItem[b.ChildItemID] {
				inTransit = inTransit.Add(sm.ExpectedInQty).Add(sm.InTransitQty)
				if sm.AvailableQty.GreaterThan(bestAvail) {
					bestAvail = sm.AvailableQty
					targetWh = sm.WarehouseID
				}
			}
			avail = bestAvail
		}
		if avail.IsNegative() {
			avail = decimal.Zero
		}

		lockQty := need
		if avail.LessThan(need) {
			lockQty = avail
		}

		if lockQty.IsPositive() && targetWh != uuid.Nil {
			reserveLines = append(reserveLines, invapi.ReserveLine{
				BillLineID:  b.ID,
				WarehouseID: targetWh,
				LocationID:  invapi.ZeroUUID,
				ItemID:      b.ChildItemID,
				BatchID:     invapi.ZeroUUID,
				StockStatus: invapi.StockStatusNormal,
				PlanTrackNo: head.PlanTrackNo,
				Qty:         lockQty,
				ReserveType: invapi.ReserveTypeHard,
			})
			// 更新本地快照防止同工单重复子件重复分配
			key := targetWh.String() + ":" + b.ChildItemID.String()
			sm := availByWhItem[key]
			sm.AvailableQty = sm.AvailableQty.Sub(lockQty)
			availByWhItem[key] = sm
			reservedByBom[b.ID] = lockQty
		}

		shQty := need.Sub(lockQty)
		if shQty.IsPositive() {
			shortages = append(shortages, shortageCalcItem{
				Bom:          b,
				AvailableQty: avail,
				InTransitQty: inTransit,
				ShortageQty:  shQty,
			})
		}
	}

	if !partialAllowed && len(shortages) > 0 {
		// strict 模式下若存在缺料直接拒绝下达
		invShortages := make([]invapi.Shortage, 0, len(shortages))
		for _, sh := range shortages {
			whID := invapi.ZeroUUID
			if sh.Bom.IssueWhID != nil {
				whID = *sh.Bom.IssueWhID
			}
			invShortages = append(invShortages, invapi.Shortage{
				BillLineID:   sh.Bom.ID,
				WarehouseID:  whID,
				ItemID:       sh.Bom.ChildItemID,
				PlanTrackNo:  head.PlanTrackNo,
				RequiredQty:  sh.Bom.RequiredQty,
				AvailableQty: sh.AvailableQty,
				ShortageQty:  sh.ShortageQty,
			})
		}
		return nil, shortages, &invapi.ShortageError{Shortages: invShortages}
	}

	if s.inv != nil && len(reserveLines) > 0 {
		res, err := s.inv.Reserve(txCtx, invapi.ReserveCmd{
			BillType:       billtype.MfgOrder,
			BillID:         head.ID,
			BillNo:         head.BillNo,
			PartialAllowed: partialAllowed,
			Lines:          reserveLines,
		})
		if err != nil {
			return nil, shortages, err
		}
		// 若 inv.Reserve 在并发下返回了额外缺口，修正本地预扣量并同步缺料列表
		if res != nil && len(res.Shortages) > 0 {
			bomByID := make(map[uuid.UUID]model.MfgOrderBom, len(boms))
			for _, b := range boms {
				bomByID[b.ID] = b
			}
			shortIdx := make(map[uuid.UUID]int, len(shortages))
			for idx, sh := range shortages {
				shortIdx[sh.Bom.ID] = idx
			}
			for _, invSh := range res.Shortages {
				if !invSh.ShortageQty.IsPositive() {
					continue
				}
				if cur, ok := reservedByBom[invSh.BillLineID]; ok {
					adj := cur.Sub(invSh.ShortageQty)
					if adj.IsNegative() {
						adj = decimal.Zero
					}
					reservedByBom[invSh.BillLineID] = adj
				}
				if idx, exists := shortIdx[invSh.BillLineID]; exists {
					shortages[idx].ShortageQty = shortages[idx].ShortageQty.Add(invSh.ShortageQty)
					shortages[idx].AvailableQty = invSh.AvailableQty
				} else if b, ok := bomByID[invSh.BillLineID]; ok {
					shortIdx[b.ID] = len(shortages)
					shortages = append(shortages, shortageCalcItem{
						Bom:          b,
						AvailableQty: invSh.AvailableQty,
						ShortageQty:  invSh.ShortageQty,
					})
				}
			}
		}
	}

	return reservedByBom, shortages, nil
}

// handleShortages 写入/更新 mfg_shortage_log 并发送缺料通知；manualTrigger=true 时额外生成采购申请草稿（增量防重复 pr_qty）。
func (s *Service) handleShortages(ctx context.Context, head model.MfgOrder, items []shortageCalcItem, manualTrigger bool) (string, *uuid.UUID, string, []model.MfgShortageLog, error) {
	var action, prBillNo string
	var prID *uuid.UUID
	var logs []model.MfgShortageLog
	var notify *shortageNotifyInfo

	err := s.inTx(ctx, func(txCtx context.Context) error {
		var lockedHead model.MfgOrder
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", head.ID).First(&lockedHead).Error; err == nil {
			head = lockedHead
		}
		var err error
		action, prID, prBillNo, logs, notify, err = s.handleShortagesInTx(txCtx, head, items, manualTrigger)
		return err
	})
	if err != nil {
		return action, nil, "", nil, err
	}
	s.sendShortageNotify(ctx, notify)
	return action, prID, prBillNo, logs, nil
}

// BuildShortagePrLines 构建缺料补采采购申请单行（纯函数，确保使用 TraceOnly=true 及行级 SrcLineID）。
func BuildShortagePrLines(
	head model.MfgOrder,
	items []shortageCalcItem,
	deltaByBom map[uuid.UUID]decimal.Decimal,
	reqDate time.Time,
	lookupPriceCand func(model.MfgOrderBom) (purapi.ItemPriceCandidates, bool),
) []purapi.DraftRequisitionLineReq {
	prLines := make([]purapi.DraftRequisitionLineReq, 0, len(deltaByBom))
	reqDateCopy := reqDate
	for _, it := range items {
		delta := deltaByBom[it.Bom.ID]
		if !delta.IsPositive() {
			continue
		}
		line := purapi.DraftRequisitionLineReq{
			ItemID:       it.Bom.ChildItemID,
			UnitID:       it.Bom.UnitID,
			Qty:          delta,
			TaxRate:      decimal.NewFromInt(13),
			RequiredDate: &reqDateCopy,
			SrcType:      billtype.MfgOrder,
			SrcID:        head.ID,
			SrcLineID:    it.Bom.ID,
			RuleCode:     "mfg_shortage_to_pr",
			TraceOnly:    true,
			Remark:       fmt.Sprintf("生产工单 %s 缺料人工触发补采", head.BillNo),
		}
		if lookupPriceCand != nil {
			if pc, ok := lookupPriceCand(it.Bom); ok && pc.RecommendIdx >= 0 && pc.RecommendIdx < len(pc.Candidates) {
				cand := pc.Candidates[pc.RecommendIdx]
				supID := cand.SupplierID
				line.SuggestedSupplierID = &supID
				if cand.Price != nil {
					line.EstPrice = *cand.Price
				}
				line.TaxRate = cand.TaxRate
				if cand.PriceWithTax != nil {
					line.EstPriceWithTax = *cand.PriceWithTax
				}
			}
		}
		prLines = append(prLines, line)
	}
	return prLines
}

func (s *Service) handleShortagesInTx(txCtx context.Context, head model.MfgOrder, items []shortageCalcItem, manualTrigger bool) (string, *uuid.UUID, string, []model.MfgShortageLog, *shortageNotifyInfo, error) {
	// 缺料补采一律人工触发：下达/再预扣只记录缺料与发送通知，不自动生成采购申请单
	action := "notify"
	if manualTrigger && s.pur != nil {
		action = "draft_pr"
	}
	bufferDays := 2
	if s.bill != nil {
		bufferDays = s.bill.GetInt(txCtx, "mfg.shortage.buffer_days", 2)
	}

	// 计算每行需要补采的增量（shortage_qty - pr_qty）
	priceReqs := make([]purapi.PriceCandidateLineReq, 0, len(items))
	reqBomIDs := make([]uuid.UUID, 0, len(items))
	deltaByBom := make(map[uuid.UUID]decimal.Decimal, len(items))
	for _, it := range items {
		// 防重复触发核心逻辑：只对 shortage_qty - pr_qty 的增量部分补采
		netShort := it.ShortageQty.Sub(it.Bom.PrQty)
		if netShort.IsPositive() {
			deltaByBom[it.Bom.ID] = netShort
			priceReqs = append(priceReqs, purapi.PriceCandidateLineReq{
				ItemID: it.Bom.ChildItemID,
				Qty:    netShort,
			})
			reqBomIDs = append(reqBomIDs, it.Bom.ID)
		}
	}

	// 查询预估未税/含税采购花费（按 BOM 行索引对齐，兼容同物料多行）
	estByBom := make(map[uuid.UUID]purapi.ItemPriceCandidates, len(reqBomIDs))
	estByItem := make(map[uuid.UUID]purapi.ItemPriceCandidates, len(reqBomIDs))
	if s.pur != nil && len(priceReqs) > 0 {
		if resp, err := s.pur.PriceCandidates(txCtx, purapi.PriceCandidatesReq{Lines: priceReqs}); err == nil && resp != nil {
			for idx, pc := range resp.Items {
				estByItem[pc.ItemID] = pc
				if idx < len(reqBomIDs) && pc.ItemID == priceReqs[idx].ItemID {
					estByBom[reqBomIDs[idx]] = pc
				}
			}
		}
	}

	lookupPriceCand := func(bom model.MfgOrderBom) (purapi.ItemPriceCandidates, bool) {
		if pc, ok := estByBom[bom.ID]; ok {
			return pc, true
		}
		pc, ok := estByItem[bom.ChildItemID]
		return pc, ok
	}

	var prID *uuid.UUID
	var prBillNo string

	// 人工触发补采：对增量缺口创建一张关联本工单的采购申请草稿（仅追溯关联 TraceOnly，避免与完工入库数量校验冲突）
	if action == "draft_pr" && s.pur != nil && len(deltaByBom) > 0 {
		reqDate := time.Now()
		if head.PlanStartDate != nil {
			d := head.PlanStartDate.AddDate(0, 0, -bufferDays)
			if d.After(reqDate) {
				reqDate = d
			}
		}
		prLines := BuildShortagePrLines(head, items, deltaByBom, reqDate, lookupPriceCand)
		if len(prLines) > 0 {
			draftRes, err := s.pur.CreateRequisitionDraft(txCtx, purapi.CreateRequisitionDraftReq{
				BillDate:      time.Now(),
				RequiredDate:  &reqDate,
				SourceChannel: docstate.ChannelSystem,
				PlanTrackNo:   head.PlanTrackNo,
				AutoSubmit:    false,
				Remark:        fmt.Sprintf("生产订单 %s 缺料人工触发补采", head.BillNo),
				Lines:         prLines,
			})
			if err != nil {
				return action, nil, "", nil, nil, err
			}
			if draftRes == nil {
				return action, nil, "", nil, nil, httpx.BadRequest("生成缺料采购申请失败：未返回单据信息")
			}
			idCopy := draftRes.BillID
			prID = &idCopy
			prBillNo = draftRes.BillNo
		}
	}

	db := pgdb.DB(txCtx)
	bomIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		bomIDs = append(bomIDs, it.Bom.ID)
	}
	var existingLogs []model.MfgShortageLog
	if len(bomIDs) > 0 {
		if err := db.Where("order_bom_id IN ? AND resolved = false", bomIDs).
			Order("created_at DESC").Find(&existingLogs).Error; err != nil {
			return action, prID, prBillNo, nil, nil, err
		}
	}
	existingByBom := make(map[uuid.UUID][]model.MfgShortageLog, len(bomIDs))
	for _, el := range existingLogs {
		existingByBom[el.OrderBomID] = append(existingByBom[el.OrderBomID], el)
	}

	logs := make([]model.MfgShortageLog, 0, len(items))
	totalEstExcl := decimal.Zero
	totalEstIncl := decimal.Zero
	now := time.Now()

	for _, it := range items {
		delta := deltaByBom[it.Bom.ID]
		var estExcl, estIncl decimal.Decimal
		if pc, ok := lookupPriceCand(it.Bom); ok {
			if pc.RecommendIdx >= 0 && pc.RecommendIdx < len(pc.Candidates) {
				c := pc.Candidates[pc.RecommendIdx]
				if c.Amount != nil {
					estExcl = *c.Amount
				}
				if c.AmountWithTax != nil {
					estIncl = *c.AmountWithTax
				}
			} else if pc.RefAmount != nil {
				estExcl = *pc.RefAmount
				if pc.RefAmountTax != nil {
					estIncl = *pc.RefAmountTax
				}
			}
		}
		totalEstExcl = totalEstExcl.Add(estExcl)
		totalEstIncl = totalEstIncl.Add(estIncl)

		addPrQty := decimal.Zero
		if prID != nil && delta.IsPositive() {
			addPrQty = delta
			if err := db.Model(&model.MfgOrderBom{}).Where("id = ?", it.Bom.ID).
				Updates(map[string]any{
					"pr_qty":     gorm.Expr("pr_qty + ?", addPrQty),
					"updated_at": now,
				}).Error; err != nil {
				return action, prID, prBillNo, nil, nil, err
			}
		}

		existingList := existingByBom[it.Bom.ID]
		if len(existingList) == 0 {
			logRow := BuildMergedShortageLog(nil, head, it, addPrQty, action, prID, prBillNo, estExcl, estIncl)
			if err := db.Create(&logRow).Error; err != nil {
				return action, prID, prBillNo, nil, nil, err
			}
			logs = append(logs, logRow)
			continue
		}

		// 已存在未解决缺料记录时，原地合并更新主记录，并关闭历史重复行，禁止复制出多条一模一样的缺料记录
		primary := existingList[0]
		merged := BuildMergedShortageLog(&primary, head, it, addPrQty, action, prID, prBillNo, estExcl, estIncl)
		if err := db.Model(&model.MfgShortageLog{}).Where("id = ?", primary.ID).Updates(map[string]any{
			"order_bill_no":       merged.OrderBillNo,
			"item_id":             merged.ItemID,
			"warehouse_id":        merged.WarehouseID,
			"plan_track_no":       merged.PlanTrackNo,
			"required_qty":        merged.RequiredQty,
			"available_qty":       merged.AvailableQty,
			"in_transit_qty":      merged.InTransitQty,
			"shortage_qty":        merged.ShortageQty,
			"pr_qty":              merged.PrQty,
			"action_taken":        merged.ActionTaken,
			"pr_id":               merged.PrID,
			"pr_bill_no":          merged.PrBillNo,
			"est_amount":          merged.EstAmount,
			"est_amount_with_tax": merged.EstAmountWithTax,
			"notified":            true,
			"resolved":            false,
			"resolved_at":         nil,
			"remark":              merged.Remark,
			"updated_at":          now,
		}).Error; err != nil {
			return action, prID, prBillNo, nil, nil, err
		}
		merged.UpdatedAt = now
		logs = append(logs, merged)

		if len(existingList) > 1 {
			dupIDs := make([]uuid.UUID, 0, len(existingList)-1)
			for _, dup := range existingList[1:] {
				dupIDs = append(dupIDs, dup.ID)
			}
			_ = db.Model(&model.MfgShortageLog{}).Where("id IN ?", dupIDs).Updates(map[string]any{
				"resolved":    true,
				"resolved_at": &now,
				"remark":      "重复缺料记录已合并",
				"updated_at":  now,
			}).Error
		}
	}

	notify := &shortageNotifyInfo{
		Head:         head,
		ItemCount:    len(items),
		PrBillNo:     prBillNo,
		TotalEstExcl: totalEstExcl,
		TotalEstIncl: totalEstIncl,
	}
	return action, prID, prBillNo, logs, notify, nil
}

func (s *Service) recordFallbackShortageLogs(ctx context.Context, head model.MfgOrder, items []shortageCalcItem, cause error) []model.MfgShortageLog {
	logs := make([]model.MfgShortageLog, 0, len(items))
	remark := "自动触发补采失败，请手工点击增量补采"
	if cause != nil {
		remark = "自动触发补采失败: " + cause.Error()
	}
	_ = s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		for _, it := range items {
			row := BuildMergedShortageLog(nil, head, it, decimal.Zero, "notify", nil, "", decimal.Zero, decimal.Zero)
			row.Remark = remark
			if err := db.Create(&row).Error; err == nil {
				logs = append(logs, row)
			}
		}
		return nil
	})
	return logs
}

func (s *Service) sendShortageNotify(ctx context.Context, info *shortageNotifyInfo) {
	if s.msg == nil || info == nil {
		return
	}
	head := info.Head
	userIDs := make([]uuid.UUID, 0, 2)
	if head.OwnerID != nil {
		userIDs = append(userIDs, *head.OwnerID)
	}
	if uid := currentUserID(ctx); uid != nil {
		userIDs = append(userIDs, *uid)
	}
	content := fmt.Sprintf("生产订单 %s 下达检测存在 %d 项缺料，预计采购花费未税 %s / 含税 %s。",
		head.BillNo, info.ItemCount, info.TotalEstExcl.StringFixed(2), info.TotalEstIncl.StringFixed(2))
	if info.PrBillNo != "" {
		content += fmt.Sprintf(" 已自动生成采购申请单 %s。", info.PrBillNo)
	}
	dedupKey := fmt.Sprintf("mfg_shortage:%s:%d", head.ID.String(), info.ItemCount)
	if info.PrBillNo != "" {
		dedupKey = fmt.Sprintf("mfg_shortage:%s:%s", head.ID.String(), info.PrBillNo)
	}
	orderIDCopy := head.ID
	_ = s.msg.Send(ctx, msgapi.SendReq{
		UserIDs:   userIDs,
		PermCodes: []string{"mfg:shortage:trigger", "mfg:shortage:sub-mo", "pur:requisition:push"},
		Category:  msgapi.CategoryShortage,
		Level:     msgapi.LevelWarn,
		Title:     fmt.Sprintf("生产工单 %s 缺料预警", head.BillNo),
		Content:   content,
		BizType:   billtype.MfgOrder,
		BizID:     &orderIDCopy,
		ActionURL: "/mfg/order",
		DedupKey:  dedupKey,
		SkipInbox: true,
	})
}

func (s *Service) enrichShortageViews(ctx context.Context, rows []model.MfgShortageLog) []ShortageLogView {
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]ShortageLogView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		out = append(out, ShortageLogView{
			ID:               r.ID,
			OrderID:          r.OrderID,
			OrderBomID:       r.OrderBomID,
			OrderBillNo:      r.OrderBillNo,
			ItemID:           r.ItemID,
			ItemCode:         it.ItemCode,
			ItemName:         it.ItemName,
			Spec:             it.Spec,
			UnitName:         it.BaseUnitName,
			WarehouseID:      r.WarehouseID,
			PlanTrackNo:      r.PlanTrackNo,
			RequiredQty:      r.RequiredQty,
			AvailableQty:     r.AvailableQty,
			InTransitQty:     r.InTransitQty,
			ShortageQty:      r.ShortageQty,
			PrQty:            r.PrQty,
			ActionTaken:      r.ActionTaken,
			PrID:             r.PrID,
			PrBillNo:         r.PrBillNo,
			EstAmount:        decPtr(r.EstAmount),
			EstAmountWithTax: decPtr(r.EstAmountWithTax),
			Notified:         r.Notified,
			Resolved:         r.Resolved,
			ResolvedAt:       r.ResolvedAt,
			Remark:           r.Remark,
			CreatedAt:        r.CreatedAt,
		})
	}
	return out
}

func (s *Service) queryAvailableByItem(ctx context.Context, itemIDs []uuid.UUID, whIDs []uuid.UUID) map[uuid.UUID]decimal.Decimal {
	out := make(map[uuid.UUID]decimal.Decimal, len(itemIDs))
	if s.inv == nil || len(itemIDs) == 0 {
		return out
	}
	sums, err := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
		WarehouseIDs: whIDs,
		ItemIDs:      itemIDs,
	})
	if err != nil {
		return out
	}
	for _, sm := range sums {
		out[sm.ItemID] = out[sm.ItemID].Add(sm.AvailableQty)
	}
	return out
}
