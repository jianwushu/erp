package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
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
// 生产领料（mfg_pick / mfg_pick_item，docs/26 §5）
// 支持配套领料、按行领料与超领（overPick=true），审核过账 inv.Post(out) 核销预扣并累加材料成本。
// ============================================================================

type PickQuery struct {
	BillNo    string
	OrderID   string
	DocStatus string
	Page      int
	PageSize  int
}

type PickItemReq struct {
	OrderBomID  *uuid.UUID      `json:"orderBomId"`
	ItemID      uuid.UUID       `json:"itemId" binding:"required"`
	UnitID      uuid.UUID       `json:"unitId"`
	Qty         decimal.Decimal `json:"qty" binding:"required"`
	WarehouseID uuid.UUID       `json:"warehouseId" binding:"required"`
	LocationID  *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	SerialNos    string          `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Remark       string          `json:"remark"`
}

type SavePickReq struct {
	BillDate      time.Time       `json:"billDate"`
	OrderID       uuid.UUID       `json:"orderId" binding:"required"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	PickType      string          `json:"pickType"` // kit | line | over
	KitQty        decimal.Decimal `json:"kitQty"`
	OverReason    string          `json:"overReason"`
	SourceChannel string          `json:"sourceChannel"`
	Remark        string          `json:"remark"`
	Items         []PickItemReq   `json:"items" binding:"required,min=1"`
}

type KitPickSuggestion struct {
	OrderBomID   uuid.UUID       `json:"orderBomId"`
	ItemID       uuid.UUID       `json:"itemId"`
	ItemCode     string          `json:"itemCode"`
	ItemName     string          `json:"itemName"`
	Spec         string          `json:"spec"`
	TrackMode    string          `json:"trackMode"`
	UnitID       uuid.UUID       `json:"unitId"`
	UnitName     string          `json:"unitName"`
	WarehouseID  *uuid.UUID      `json:"warehouseId,omitempty"`
	RequiredQty  decimal.Decimal `json:"requiredQty"`
	IssuedQty    decimal.Decimal `json:"issuedQty"`
	RemainingQty decimal.Decimal `json:"remainingQty"`
	SuggestQty   decimal.Decimal `json:"suggestQty"`
}

type PickItemView struct {
	ID            uuid.UUID        `json:"id"`
	PickID        uuid.UUID        `json:"pickId"`
	LineNo        int              `json:"lineNo"`
	OrderID       uuid.UUID        `json:"orderId"`
	OrderBomID    *uuid.UUID       `json:"orderBomId,omitempty"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	TrackMode     string           `json:"trackMode,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	BaseQty       decimal.Decimal  `json:"baseQty"`
	OverQty       decimal.Decimal  `json:"overQty"`
	WarehouseID   uuid.UUID        `json:"warehouseId"`
	WarehouseName string           `json:"warehouseName,omitempty"`
	LocationID    *uuid.UUID       `json:"locationId,omitempty"`
	BatchNo       string           `json:"batchNo"`
	SerialNos     string           `json:"serialNos"`
	SerialPoolID  *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount   int              `json:"serialCount"`
	SerialPreview []string         `json:"serialPreview,omitempty"`
	CostUnitPrice *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount    *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
}

type PickView struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	WarehouseID          *uuid.UUID       `json:"warehouseId,omitempty"`
	PickType             string           `json:"pickType"`
	KitQty               decimal.Decimal  `json:"kitQty"`
	IsOverPick           bool             `json:"isOverPick"`
	OverReason           string           `json:"overReason"`
	PlanTrackNo          string           `json:"planTrackNo"`
	DocStatus            string           `json:"docStatus"`
	PostSeq              int              `json:"postSeq"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	RemainReturnQty      decimal.Decimal  `json:"remainReturnQty"`
	RemainReceiptQty     decimal.Decimal  `json:"remainReceiptQty"`
	Remark               string           `json:"remark"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type PickDetailResp struct {
	PickView
	auditmeta.Names
	UpdatedAt time.Time      `json:"updatedAt"`
	Items     []PickItemView `json:"items"`
}

// CalcKitPickLines 纯函数：按工单计划量与目标套数按 BOM 比例算出各子件配套领料建议量。
func CalcKitPickLines(planQty, kitQty decimal.Decimal, boms []model.MfgOrderBom) map[uuid.UUID]decimal.Decimal {
	out := make(map[uuid.UUID]decimal.Decimal, len(boms))
	if !planQty.IsPositive() || !kitQty.IsPositive() {
		return out
	}
	ratio := kitQty.Div(planQty)
	for _, b := range boms {
		suggest := money.RoundQty(b.RequiredQty.Mul(ratio), 6)
		remain := b.RequiredQty.Sub(b.IssuedQty).Add(b.ReturnedQty)
		if remain.IsNegative() {
			remain = decimal.Zero
		}
		if suggest.GreaterThan(remain) && remain.IsPositive() {
			suggest = remain
		}
		if suggest.IsPositive() {
			out[b.ID] = suggest
		}
	}
	return out
}

// SuggestKitPick 按工单套数计算配套领料明细（供前端一键带出）。
func (s *Service) SuggestKitPick(ctx context.Context, orderID uuid.UUID, kitQty decimal.Decimal) ([]KitPickSuggestion, error) {
	if !kitQty.IsPositive() {
		return nil, httpx.BadRequest("配套领料套数必须大于 0")
	}
	db := pgdb.DB(ctx)
	var head model.MfgOrder
	if err := db.Where("id = ?", orderID).First(&head).Error; err != nil {
		return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
	}
	var boms []model.MfgOrderBom
	if err := db.Where("order_id = ?", orderID).Order("line_no ASC").Find(&boms).Error; err != nil {
		return nil, err
	}
	suggestMap := CalcKitPickLines(head.PlanQty, kitQty, boms)
	itemIDs := make([]uuid.UUID, 0, len(boms))
	for _, b := range boms {
		itemIDs = append(itemIDs, b.ChildItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]KitPickSuggestion, 0, len(boms))
	for _, b := range boms {
		it := itemMap[b.ChildItemID]
		remain := b.RequiredQty.Sub(b.IssuedQty).Add(b.ReturnedQty)
		if remain.IsNegative() {
			remain = decimal.Zero
		}
		whID := b.IssueWhID
		if whID == nil {
			whID = head.TargetWhID
		}
		out = append(out, KitPickSuggestion{
			OrderBomID:   b.ID,
			ItemID:       b.ChildItemID,
			ItemCode:     it.ItemCode,
			ItemName:     it.ItemName,
			Spec:         it.Spec,
			TrackMode:    it.TrackMode,
			UnitID:       b.UnitID,
			UnitName:     it.BaseUnitName,
			WarehouseID:  whID,
			RequiredQty:  b.RequiredQty,
			IssuedQty:    b.IssuedQty,
			RemainingQty: remain,
			SuggestQty:   suggestMap[b.ID],
		})
	}
	return out, nil
}

func (s *Service) ListPicks(ctx context.Context, q PickQuery) ([]PickView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.MfgPick{})
	if kw := strings.TrimSpace(q.BillNo); kw != "" {
		db = db.Where("bill_no ILIKE ? OR order_bill_no ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if q.OrderID != "" {
		if id, err := uuid.Parse(q.OrderID); err == nil {
			db = db.Where("order_id = ?", id)
		}
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.MfgPick
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := s.enrichPickViews(ctx, rows)
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetPick(ctx context.Context, id uuid.UUID) (*PickDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.MfgPick
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("生产领料单不存在")
		}
		return nil, err
	}
	var items []model.MfgPickItem
	if err := db.Where("pick_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	views := s.enrichPickViews(ctx, []model.MfgPick{head})
	resp := &PickDetailResp{
		PickView:  views[0],
		Names:     auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt: head.UpdatedAt,
		Items:     s.enrichPickItems(ctx, items),
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildPickLines(
	ctx context.Context,
	order model.MfgOrder,
	req SavePickReq,
	bomByID map[uuid.UUID]model.MfgOrderBom,
	allowOver bool,
) ([]model.MfgPickItem, decimal.Decimal, bool, string, error) {
	pickType := strings.TrimSpace(req.PickType)
	if pickType == "" {
		pickType = model.PickTypeKit
	}
	isOver := false
	totalQty := decimal.Zero
	accumByBom := make(map[uuid.UUID]decimal.Decimal, len(bomByID))
	lines := make([]model.MfgPickItem, 0, len(req.Items))

	for i, it := range req.Items {
		if !it.Qty.IsPositive() {
			return nil, decimal.Zero, false, "", httpx.BadRequest("领料数量必须大于 0")
		}
		if s.mdm != nil {
			if ok, err := s.mdm.AllowsWarehouse(ctx, it.WarehouseID); err == nil && !ok {
				return nil, decimal.Zero, false, "", httpx.Forbidden("无该领料仓库的操作权限")
			}
		}
		baseQty := it.Qty
		unitID := it.UnitID
		if s.mdm != nil && unitID != uuid.Nil {
			if q, err := s.mdm.ConvertUom(ctx, it.ItemID, unitID, it.Qty); err == nil && q.IsPositive() {
				baseQty = q
			}
		}
		if unitID == uuid.Nil && s.mdm != nil {
			if im, _ := s.mdm.GetItems(ctx, []uuid.UUID{it.ItemID}); im != nil {
				unitID = im[it.ItemID].BaseUnitID
			}
		}

		// 检查超领（支持同工单 BOM 行按多批次拆行后累加合并判断是否超领）
		overQty := decimal.Zero
		if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil {
			bom, ok := bomByID[*it.OrderBomID]
			if !ok {
				return nil, decimal.Zero, false, "", httpx.BadRequest(fmt.Sprintf("第 %d 行关联的工单用料行不存在或不属于当前生产订单", i+1))
			}
			if it.ItemID != bom.ChildItemID {
				return nil, decimal.Zero, false, "", httpx.BadRequest(fmt.Sprintf("第 %d 行子件物料与工单用料第 %d 行不一致，禁止更换物料（如需替代请先在工单执行替代料）", i+1, bom.LineNo))
			}
			if unitID != uuid.Nil && bom.UnitID != uuid.Nil && unitID != bom.UnitID {
				return nil, decimal.Zero, false, "", httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与工单用料第 %d 行不一致，禁止更换计量单位", i+1, bom.LineNo))
			}
			netIssued := bom.IssuedQty.Sub(bom.ReturnedQty)
			prevAccum := accumByBom[*it.OrderBomID]
			remainQuota := bom.RequiredQty.Sub(netIssued).Sub(prevAccum)
			if remainQuota.IsNegative() {
				remainQuota = decimal.Zero
			}
			if baseQty.GreaterThan(remainQuota) {
				overQty = baseQty.Sub(remainQuota)
				isOver = true
			}
			accumByBom[*it.OrderBomID] = prevAccum.Add(baseQty)
		} else if len(bomByID) > 0 {
			return nil, decimal.Zero, false, "", httpx.BadRequest(fmt.Sprintf("第 %d 行缺少工单用料行关联，生产领料单禁止追加无源明细行", i+1))
		}
		totalQty = totalQty.Add(baseQty)
		var lineSerialNos string
		var linePoolID *uuid.UUID
		lineSerialCnt := 0
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			pid := *it.SerialPoolID
			linePoolID = &pid
		} else if sns := splitCSV(it.SerialNos); len(sns) > 0 {
			lineSerialNos = strings.TrimSpace(it.SerialNos)
			lineSerialCnt = len(sns)
		}
		lines = append(lines, model.MfgPickItem{
			LineNo:       i + 1,
			OrderID:      order.ID,
			OrderBomID:   it.OrderBomID,
			ItemID:       it.ItemID,
			UnitID:       unitID,
			Qty:          it.Qty,
			BaseQty:      baseQty,
			OverQty:      overQty,
			WarehouseID:  it.WarehouseID,
			LocationID:   it.LocationID,
			BatchNo:      strings.TrimSpace(it.BatchNo),
			SerialNos:    lineSerialNos,
			SerialPoolID: linePoolID,
			SerialCount:  lineSerialCnt,
			Remark:       strings.TrimSpace(it.Remark),
		})
	}
	if s.inv != nil {
		var poolIDs []uuid.UUID
		for _, ln := range lines {
			if ln.SerialPoolID != nil && *ln.SerialPoolID != uuid.Nil {
				poolIDs = append(poolIDs, *ln.SerialPoolID)
			}
		}
		if len(poolIDs) > 0 {
			sums, err := s.inv.GetSerialPoolSummaries(ctx, poolIDs)
			if err != nil {
				return nil, decimal.Zero, false, "", err
			}
			for i := range lines {
				if lines[i].SerialPoolID != nil {
					lines[i].SerialCount = sums[*lines[i].SerialPoolID].Count
				}
			}
		}
	}

	if isOver {
		if !allowOver {
			return nil, decimal.Zero, false, "", httpx.BadRequest("系统参数已禁止超领（mfg.pick.allow_over=false）")
		}
		if strings.TrimSpace(req.OverReason) == "" {
			return nil, decimal.Zero, false, "", httpx.BadRequest("存在超领明细，请填写超领原因")
		}
		pickType = model.PickTypeOver
	}
	return lines, totalQty, isOver, pickType, nil
}

func (s *Service) CreatePick(ctx context.Context, req SavePickReq) (*PickDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("领料明细不能为空")
	}
	db := pgdb.DB(ctx)
	var order model.MfgOrder
	if err := db.Where("id = ?", req.OrderID).First(&order).Error; err != nil {
		return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
	}
	if order.DocStatus != docstate.Approved || order.Closed {
		return nil, httpx.BadRequest("仅已审核且未结案的生产订单允许领料")
	}
	if order.MfgStatus == docstate.MfgPlanned {
		return nil, httpx.BadRequest("生产订单尚未下达，请先下达再领料")
	}

	var boms []model.MfgOrderBom
	_ = db.Where("order_id = ?", order.ID).Find(&boms).Error
	bomByID := make(map[uuid.UUID]model.MfgOrderBom, len(boms))
	for _, b := range boms {
		bomByID[b.ID] = b
	}

	allowOver := true
	if s.bill != nil {
		allowOver = s.bill.GetBool(ctx, "mfg.pick.allow_over", true)
	}

	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	srcChan := strings.TrimSpace(req.SourceChannel)
	if srcChan == "" {
		srcChan = docstate.ChannelManual
	}

	lines, totalQty, isOver, pickType, err := s.buildPickLines(ctx, order, req, bomByID, allowOver)
	if err != nil {
		return nil, err
	}

	billNo, err := s.nextCode(ctx, billtype.MfgPick, "MPK")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	head := &model.MfgPick{
		BillNo:        billNo,
		BillDate:      billDate,
		OrderID:       order.ID,
		OrderBillNo:   order.BillNo,
		WarehouseID:   req.WarehouseID,
		PickType:      pickType,
		KitQty:        req.KitQty,
		IsOverPick:    isOver,
		OverReason:    strings.TrimSpace(req.OverReason),
		PlanTrackNo:   order.PlanTrackNo,
		SourceChannel: srcChan,
		DocStatus:     docstate.Draft,
		TotalQty:      totalQty,
		Remark:        strings.TrimSpace(req.Remark),
		Version:       1,
	}
	head.CreatedBy = uid
	head.UpdatedBy = uid

	err = s.inTx(ctx, func(txCtx context.Context) error {
		tdb := pgdb.DB(txCtx)
		if err := tdb.Create(head).Error; err != nil {
			return err
		}
		for i := range lines {
			lines[i].PickID = head.ID
		}
		if err := tdb.Create(&lines).Error; err != nil {
			return err
		}
		if s.bill != nil {
			links := make([]billapi.LinkInput, 0, len(lines))
			for _, it := range lines {
				if it.OrderBomID == nil || !it.BaseQty.IsPositive() {
					continue
				}
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.MfgOrder,
					SrcID:     order.ID,
					SrcLineID: *it.OrderBomID,
					TgtLineID: it.ID,
					Qty:       it.BaseQty,
					RuleCode:  "mfg_order_to_pick",
					TraceOnly: true,
				})
			}
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.MfgPick, head.ID, head.DocStatus, links); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPick(ctx, head.ID)
}

// UpdatePick 编辑草稿/已驳回状态的生产领料单（支持拆行多批次与序列号调整）。
func (s *Service) UpdatePick(ctx context.Context, id uuid.UUID, req SavePickReq) (*PickDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("领料明细不能为空")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgPick
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产领料单不存在")
		}
		if !docstate.CanEdit(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgPick, head.ID, "单据", "编辑"); err != nil {
			return err
		}
		var order model.MfgOrder
		if err := db.Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if order.DocStatus != docstate.Approved || order.Closed {
			return httpx.BadRequest("关联生产订单已关闭或未审核，禁止编辑领料单")
		}
		if order.MfgStatus == docstate.MfgPlanned {
			return httpx.BadRequest("生产订单尚未下达，禁止编辑领料单")
		}

		var boms []model.MfgOrderBom
		_ = db.Where("order_id = ?", order.ID).Find(&boms).Error
		bomByID := make(map[uuid.UUID]model.MfgOrderBom, len(boms))
		for _, b := range boms {
			bomByID[b.ID] = b
		}

		allowOver := true
		if s.bill != nil {
			allowOver = s.bill.GetBool(txCtx, "mfg.pick.allow_over", true)
		}
		lines, totalQty, isOver, pickType, err := s.buildPickLines(txCtx, order, req, bomByID, allowOver)
		if err != nil {
			return err
		}

		billDate := head.BillDate
		if !req.BillDate.IsZero() {
			billDate = req.BillDate
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":    billDate,
			"warehouse_id": req.WarehouseID,
			"pick_type":    pickType,
			"kit_qty":      req.KitQty,
			"is_over_pick": isOver,
			"over_reason":  strings.TrimSpace(req.OverReason),
			"total_qty":    totalQty,
			"remark":       strings.TrimSpace(req.Remark),
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		if err := db.Where("pick_id = ?", head.ID).Delete(&model.MfgPickItem{}).Error; err != nil {
			return err
		}
		for i := range lines {
			lines[i].PickID = head.ID
		}
		if err := db.Create(&lines).Error; err != nil {
			return err
		}

		if s.bill != nil {
			links := make([]billapi.LinkInput, 0, len(lines))
			for _, it := range lines {
				if it.OrderBomID == nil || !it.BaseQty.IsPositive() {
					continue
				}
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.MfgOrder,
					SrcID:     order.ID,
					SrcLineID: *it.OrderBomID,
					TgtLineID: it.ID,
					Qty:       it.BaseQty,
					RuleCode:  "mfg_order_to_pick",
					TraceOnly: true,
				})
			}
			if err := s.bill.Link(txCtx, billtype.MfgPick, head.ID, head.DocStatus, links); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPick(ctx, id)
}

func (s *Service) DeletePick(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgPick
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产领料单不存在")
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgPick, head.ID, "单据", "删除"); err != nil {
			return err
		}
		if err := db.Delete(&head).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.MfgPick, head.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// AuditPick 审核并过账生产领料单：inv.Post(out) 核销工单预扣、回写 issued_qty、累加 actual_material_cost、推进工单为 started。
func (s *Service) AuditPick(ctx context.Context, id uuid.UUID) (*PickDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgPick
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产领料单不存在")
		}
		if head.DocStatus != docstate.Draft && head.DocStatus != docstate.Pending {
			return httpx.BadRequest("当前状态不允许审核")
		}
		var order model.MfgOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if order.DocStatus != docstate.Approved {
			return httpx.BadRequest("关联生产订单未审核，禁止领料过账")
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止领料过账")
		}
		if order.MfgStatus == docstate.MfgPlanned {
			return httpx.BadRequest("生产订单尚未下达，请先下达再领料过账")
		}
		var items []model.MfgPickItem
		if err := db.Where("pick_id = ?", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return httpx.BadRequest("领料明细为空")
		}

		// L4 仓库权限校验 + 组装 inv.Post(out) 行
		postLines := make([]invapi.PostLine, 0, len(items))
		for _, it := range items {
			if s.mdm != nil {
				if ok, err := s.mdm.AllowsWarehouse(txCtx, it.WarehouseID); err == nil && !ok {
					return httpx.Forbidden("无该领料仓库的操作权限")
				}
			}
			locID := invapi.ZeroUUID
			if it.LocationID != nil {
				locID = *it.LocationID
			}
			pl := invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionOut,
				WarehouseID: it.WarehouseID,
				LocationID:  locID,
				ItemID:      it.ItemID,
				BatchID:     invapi.ZeroUUID,
				BatchNo:     it.BatchNo,
				StockStatus: invapi.StockStatusNormal,
				Qty:         it.BaseQty,
				PlanTrackNo: head.PlanTrackNo,
				Remark:      it.Remark,
			}
			if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
				pl.SerialPoolID = *it.SerialPoolID
			} else if it.SerialNos != "" {
				pl.SerialNos = splitCSV(it.SerialNos)
			}
			if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil {
				pl.ReserveBillType = billtype.MfgOrder
				pl.ReserveBillID = head.OrderID
				pl.ReserveLineID = *it.OrderBomID
			}
			postLines = append(postLines, pl)
		}

		nextSeq := head.PostSeq + 1
		costByLine := make(map[uuid.UUID]invapi.LedgerResult, len(items))
		if s.inv != nil {
			ledgers, err := s.inv.Post(txCtx, invapi.PostCmd{
				BillType: billtype.MfgPick,
				BillID:   head.ID,
				BillNo:   head.BillNo,
				BillDate: head.BillDate,
				PostSeq:  nextSeq,
				Lines:    postLines,
			})
			if err != nil {
				return err
			}
			for _, lg := range ledgers {
				costByLine[lg.BillLineID] = lg
			}
		}

		// 回写明细成本（未税 + 税率/税额/含税同步回写）、工单 BOM issued_qty/reserved_qty、累加 actual_material_cost
		totalCost := decimal.Zero
		totalTax := decimal.Zero
		totalCostWT := decimal.Zero
		now := time.Now()
		for _, it := range items {
			lg := costByLine[it.ID]
			uCost := lg.UnitCost
			amt := lg.Amount
			totalCost = totalCost.Add(amt)
			totalTax = totalTax.Add(lg.TaxAmount)
			totalCostWT = totalCostWT.Add(lg.AmountWithTax)
			if err := db.Model(&model.MfgPickItem{}).Where("id = ?", it.ID).Updates(map[string]any{
				"cost_unit_price":          uCost,
				"cost_amount":              amt,
				"tax_rate":                 lg.TaxRate,
				"cost_unit_price_with_tax": lg.UnitCostWithTax,
				"tax_amount":               lg.TaxAmount,
				"cost_amount_with_tax":     lg.AmountWithTax,
				"updated_at":               now,
			}).Error; err != nil {
				return err
			}
			if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil {
				var bom model.MfgOrderBom
				if err := db.Where("id = ?", *it.OrderBomID).First(&bom).Error; err == nil {
					newIssued := bom.IssuedQty.Add(it.BaseQty)
					newReserved := bom.ReservedQty.Sub(it.BaseQty)
					if newReserved.IsNegative() {
						newReserved = decimal.Zero
					}
					_ = db.Model(&model.MfgOrderBom{}).Where("id = ?", bom.ID).Updates(map[string]any{
						"issued_qty":   newIssued,
						"reserved_qty": newReserved,
						"updated_at":   now,
					}).Error
				}
			}
		}

		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"doc_status":                 docstate.Approved,
			"post_seq":                   nextSeq,
			"total_cost_amount":          totalCost,
			"total_tax_amount":           money.RoundAmount(totalTax),
			"total_cost_amount_with_tax": money.RoundAmount(totalCostWT),
			"approved_by":                uid,
			"approved_at":       &now,
			"updated_by":        uid,
			"updated_at":        now,
			"version":           gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 累加生产订单实际材料成本，首次领料自动推进 mfg_status -> started
		newMatCost := money.RoundAmount(order.ActualMaterialCost.Add(totalCost))
		newTotalCost := money.RoundAmount(newMatCost.Add(order.ActualLaborCost).Add(order.ActualOverheadCost))
		orderUpdates := map[string]any{
			"actual_material_cost": newMatCost,
			"actual_total_cost":    newTotalCost,
			"updated_at":           now,
		}
		if order.MfgStatus == docstate.MfgReleased {
			orderUpdates["mfg_status"] = docstate.MfgStarted
		}
		if err := db.Model(&model.MfgOrder{}).Where("id = ?", order.ID).Updates(orderUpdates).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.MfgPick, head.ID, docstate.Approved); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPick(ctx, id)
}

// UnauditPick 反审核生产领料单：调用 inv.Reverse 红字冲销并回退工单已领数量、预扣与材料成本。
func (s *Service) UnauditPick(ctx context.Context, id uuid.UUID) (*PickDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgPick
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产领料单不存在")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的领料单允许反审核")
		}
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgPick, head.ID, "单据", "反审核"); err != nil {
			return err
		}
		var order model.MfgOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return err
		}
		if order.DocStatus != docstate.Approved {
			return httpx.BadRequest("关联生产订单未审核，禁止反审核领料单")
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止反审核领料单")
		}
		if err := s.assertOrderNoApprovedReceipt(txCtx, order.ID, "反审核领料单"); err != nil {
			return err
		}
		var items []model.MfgPickItem
		if err := db.Where("pick_id = ?", head.ID).Find(&items).Error; err != nil {
			return err
		}
		// 先按用料行汇总校验可回退量，避免冲销库存后才发现已退料超过剩余已领量
		pickQtyByBom := make(map[uuid.UUID]decimal.Decimal)
		for _, it := range items {
			if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil && it.BaseQty.IsPositive() {
				pickQtyByBom[*it.OrderBomID] = pickQtyByBom[*it.OrderBomID].Add(it.BaseQty)
			}
		}
		bomByID := make(map[uuid.UUID]model.MfgOrderBom, len(pickQtyByBom))
		for bomID, qty := range pickQtyByBom {
			var bom model.MfgOrderBom
			if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", bomID).First(&bom).Error; err != nil {
				return err
			}
			if err := assertPickReversible(bom, qty); err != nil {
				return err
			}
			bomByID[bomID] = bom
		}
		if s.inv != nil && head.PostSeq > 0 {
			if _, err := s.inv.Reverse(txCtx, billtype.MfgPick, head.ID, head.PostSeq); err != nil {
				return err
			}
		}
		now := time.Now()
		for _, it := range items {
			if it.OrderBomID == nil || *it.OrderBomID == uuid.Nil {
				continue
			}
			bom, ok := bomByID[*it.OrderBomID]
			if !ok {
				continue
			}
			newIssued := bom.IssuedQty.Sub(it.BaseQty)
			if newIssued.IsNegative() {
				newIssued = decimal.Zero
			}
			restore := calcReserveRestore(bom.RequiredQty, newIssued, bom.ShortageQty, bom.ReservedQty, it.BaseQty)
			newReserved := bom.ReservedQty.Add(restore)
			if err := db.Model(&model.MfgOrderBom{}).Where("id = ?", bom.ID).Updates(map[string]any{
				"issued_qty":   newIssued,
				"reserved_qty": newReserved,
				"updated_at":   now,
			}).Error; err != nil {
				return err
			}
			bom.IssuedQty = newIssued
			bom.ReservedQty = newReserved
			bomByID[bom.ID] = bom
		}
		newMatCost := money.RoundAmount(order.ActualMaterialCost.Sub(head.TotalCostAmount))
		if newMatCost.IsNegative() {
			newMatCost = decimal.Zero
		}
		newTotalCost := money.RoundAmount(newMatCost.Add(order.ActualLaborCost).Add(order.ActualOverheadCost))
		orderUpdates := map[string]any{
			"actual_material_cost": newMatCost,
			"actual_total_cost":    newTotalCost,
			"updated_at":           now,
		}
		// 领料全部反审核且无完工量时，工单从 started 退回 released，避免卡在已开工无法反审核
		if order.MfgStatus == docstate.MfgStarted && !order.CompletedQty.IsPositive() {
			var sumRow struct {
				Qty decimal.Decimal `gorm:"column:qty"`
			}
			if err := db.Model(&model.MfgOrderBom{}).
				Select("COALESCE(SUM(issued_qty), 0) AS qty").
				Where("order_id = ?", order.ID).
				Scan(&sumRow).Error; err != nil {
				return err
			}
			if !sumRow.Qty.IsPositive() {
				orderUpdates["mfg_status"] = docstate.MfgReleased
			}
		}
		if err := db.Model(&model.MfgOrder{}).Where("id = ?", order.ID).Updates(orderUpdates).Error; err != nil {
			return err
		}

		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"doc_status":        docstate.Draft,
			"total_cost_amount": decimal.Zero,
			"approved_by":       nil,
			"approved_at":       nil,
			"updated_by":        uid,
			"updated_at":        now,
			"version":           gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.MfgPick, head.ID, docstate.Draft); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPick(ctx, id)
}

func (s *Service) enrichPickViews(ctx context.Context, rows []model.MfgPick) []PickView {
	out := make([]PickView, 0, len(rows))
	if len(rows) == 0 {
		return out
	}
	pickIDs := make([]uuid.UUID, 0, len(rows))
	orderIDSet := make(map[uuid.UUID]struct{}, len(rows))
	orderIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		pickIDs = append(pickIDs, r.ID)
		if r.OrderID != uuid.Nil {
			if _, ok := orderIDSet[r.OrderID]; !ok {
				orderIDSet[r.OrderID] = struct{}{}
				orderIDs = append(orderIDs, r.OrderID)
			}
		}
	}

	returnedByPickItem := make(map[uuid.UUID]decimal.Decimal)
	if s.bill != nil && len(pickIDs) > 0 {
		if retLinks, err := s.bill.ListDownstreamLineLinks(ctx, billtype.MfgPick, pickIDs, billtype.MfgReturn); err == nil {
			for _, links := range retLinks {
				for _, ln := range links {
					if ln.TgtStatus != docstate.Voided {
						returnedByPickItem[ln.SrcLineID] = returnedByPickItem[ln.SrcLineID].Add(ln.Qty)
					}
				}
			}
		}
	}

	remainReturnByPick := make(map[uuid.UUID]decimal.Decimal, len(pickIDs))
	var pickItems []model.MfgPickItem
	if err := pgdb.DB(ctx).Where("pick_id IN ?", pickIDs).Find(&pickItems).Error; err == nil {
		for _, it := range pickItems {
			rem := it.BaseQty.Sub(returnedByPickItem[it.ID])
			if rem.IsPositive() {
				remainReturnByPick[it.PickID] = remainReturnByPick[it.PickID].Add(rem)
			}
		}
	}

	remainReceiptByOrder := make(map[uuid.UUID]decimal.Decimal, len(orderIDs))
	if len(orderIDs) > 0 {
		db := pgdb.DB(ctx)
		unapprovedByOrder := make(map[uuid.UUID]decimal.Decimal, len(orderIDs))
		type recSumRow struct {
			OrderID uuid.UUID       `gorm:"column:order_id"`
			Qty     decimal.Decimal `gorm:"column:qty"`
		}
		var recRows []recSumRow
		if err := db.Model(&model.MfgReceipt{}).
			Select("order_id, COALESCE(SUM(total_good_qty), 0) AS qty").
			Where("order_id IN ? AND doc_status NOT IN ?", orderIDs, []string{docstate.Approved, docstate.Voided}).
			Group("order_id").
			Scan(&recRows).Error; err == nil {
			for _, rr := range recRows {
				unapprovedByOrder[rr.OrderID] = rr.Qty
			}
		}
		var orders []model.MfgOrder
		if err := db.Where("id IN ?", orderIDs).Find(&orders).Error; err == nil {
			bomsByOrder := make(map[uuid.UUID][]model.MfgOrderBom, len(orders))
			var orderBoms []model.MfgOrderBom
			if err := db.Where("order_id IN ?", orderIDs).Order("line_no ASC").Find(&orderBoms).Error; err == nil {
				for _, b := range orderBoms {
					bomsByOrder[b.OrderID] = append(bomsByOrder[b.OrderID], b)
				}
			}
			for _, ord := range orders {
				if ord.Closed {
					continue
				}
				occupied := ord.CompletedQty.Add(unapprovedByOrder[ord.ID])
				rem := ord.PlanQty.Sub(occupied)
				if !rem.IsPositive() {
					continue
				}
				if maxReceivable, hasBom := CalcMaxReceivableQty(ord, bomsByOrder[ord.ID], occupied); hasBom {
					if maxReceivable.LessThan(rem) {
						rem = maxReceivable
					}
				}
				if rem.IsPositive() {
					remainReceiptByOrder[ord.ID] = rem
				}
			}
		}
	}

	ordersByID := s.loadOrdersByID(ctx, orderIDs)
	approvedReceiptOrders := s.approvedReceiptOrderSet(ctx, orderIDs)
	downstreamPicks := s.activeDownstreamSet(ctx, billtype.MfgPick, pickIDs)
	// 批量加载领料明细对应的工单用料行，用于判定是否存在“已退料超过剩余已领”导致不可反审核
	bomIDs := make([]uuid.UUID, 0)
	bomIDSeen := make(map[uuid.UUID]struct{})
	for _, it := range pickItems {
		if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil {
			if _, ok := bomIDSeen[*it.OrderBomID]; !ok {
				bomIDSeen[*it.OrderBomID] = struct{}{}
				bomIDs = append(bomIDs, *it.OrderBomID)
			}
		}
	}
	bomsByID := make(map[uuid.UUID]model.MfgOrderBom, len(bomIDs))
	if len(bomIDs) > 0 {
		var boms []model.MfgOrderBom
		if err := pgdb.DB(ctx).Where("id IN ?", bomIDs).Find(&boms).Error; err == nil {
			for _, b := range boms {
				bomsByID[b.ID] = b
			}
		}
	}
	blockedByReturn := blockedPickByReturn(pickItems, bomsByID)

	for _, r := range rows {
		v := PickView{
			ID:              r.ID,
			BillNo:          r.BillNo,
			BillDate:        r.BillDate,
			OrderID:         r.OrderID,
			OrderBillNo:     r.OrderBillNo,
			WarehouseID:     r.WarehouseID,
			PickType:        r.PickType,
			KitQty:          r.KitQty,
			IsOverPick:      r.IsOverPick,
			OverReason:      r.OverReason,
			PlanTrackNo:     r.PlanTrackNo,
			DocStatus:       r.DocStatus,
			PostSeq:         r.PostSeq,
			TotalQty:        r.TotalQty,
			TotalCostAmount: decPtr(r.TotalCostAmount),
			Remark:          r.Remark,
			ApprovedAt:      r.ApprovedAt,
			CreatedAt:       r.CreatedAt,
		}
		if r.DocStatus == docstate.Approved {
			v.RemainReturnQty = remainReturnByPick[r.ID]
			v.RemainReceiptQty = remainReceiptByOrder[r.OrderID]
			order, ok := ordersByID[r.OrderID]
			reason := ""
			switch {
			case downstreamPicks[r.ID]:
				reason = "存在未作废的下游单据，请先反审核或删除下游单据"
			case approvedReceiptOrders[r.OrderID]:
				reason = "关联工单已存在已审核完工入库单，请先反审核入库单"
			case blockedByReturn[r.ID]:
				reason = "对应工单用料行已退料，请先反审核退料单"
			default:
				reason = orderUnauditBlockReason(order, ok)
			}
			v.CanUnaudit = reason == ""
			v.UnauditBlockedReason = reason
		}
		out = append(out, v)
	}
	return out
}

func (s *Service) enrichPickItems(ctx context.Context, rows []model.MfgPickItem) []PickItemView {
	itemIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
		whIDs = append(whIDs, r.WarehouseID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	var whMap map[uuid.UUID]mdmapi.WarehouseInfo
	if s.mdm != nil {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
	}
	var poolIDs []uuid.UUID
	for _, r := range rows {
		if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			poolIDs = append(poolIDs, *r.SerialPoolID)
		}
	}
	var poolSums map[uuid.UUID]invapi.SerialPoolSummary
	if s.inv != nil && len(poolIDs) > 0 {
		poolSums, _ = s.inv.GetSerialPoolSummaries(ctx, poolIDs)
	}
	out := make([]PickItemView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		snCnt := r.SerialCount
		var snPreview []string
		if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			if sum, ok := poolSums[*r.SerialPoolID]; ok {
				snCnt = sum.Count
				snPreview = sum.Preview
			}
		} else if sns := splitCSV(r.SerialNos); len(sns) > 0 {
			snCnt = len(sns)
			snPreview = mfgPreviewSerials(sns)
		}
		out = append(out, PickItemView{
			ID:            r.ID,
			PickID:        r.PickID,
			LineNo:        r.LineNo,
			OrderID:       r.OrderID,
			OrderBomID:    r.OrderBomID,
			ItemID:        r.ItemID,
			ItemCode:      it.ItemCode,
			ItemName:      it.ItemName,
			Spec:          it.Spec,
			TrackMode:     it.TrackMode,
			UnitID:        r.UnitID,
			UnitName:      it.BaseUnitName,
			Qty:           r.Qty,
			BaseQty:       r.BaseQty,
			OverQty:       r.OverQty,
			WarehouseID:   r.WarehouseID,
			WarehouseName: whMap[r.WarehouseID].WhName,
			LocationID:    r.LocationID,
			BatchNo:       r.BatchNo,
			SerialNos:     r.SerialNos,
			SerialPoolID:  r.SerialPoolID,
			SerialCount:   snCnt,
			SerialPreview: snPreview,
			CostUnitPrice: decPtr(r.CostUnitPrice),
			CostAmount:    decPtr(r.CostAmount),
			Remark:        r.Remark,
		})
	}
	return out
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func mfgPreviewSerials(sns []string) []string {
	if len(sns) <= 3 {
		return sns
	}
	return sns[:3]
}

func mfgUUIDPtrVal(p *uuid.UUID) uuid.UUID {
	if p == nil {
		return uuid.Nil
	}
	return *p
}
