package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 生产完工入库（mfg_receipt / mfg_receipt_item）与工单结案成本核算（docs/26 §5）
// ============================================================================

type ReceiptQuery struct {
	BillNo    string
	OrderID   string
	DocStatus string
	Page      int
	PageSize  int
}

type ReceiptItemReq struct {
	GoodQty     decimal.Decimal `json:"goodQty" binding:"required"`
	ScrapQty    decimal.Decimal `json:"scrapQty"`
	WarehouseID uuid.UUID       `json:"warehouseId" binding:"required"`
	LocationID  *uuid.UUID      `json:"locationId"`
	BatchNo     string          `json:"batchNo"`
	SerialNos   string          `json:"serialNos"`
	Remark      string          `json:"remark"`
}

type SaveReceiptReq struct {
	BillDate      time.Time        `json:"billDate"`
	OrderID       uuid.UUID        `json:"orderId" binding:"required"`
	WarehouseID   *uuid.UUID       `json:"warehouseId"`
	SourceChannel string           `json:"sourceChannel"`
	Remark        string           `json:"remark"`
	Items         []ReceiptItemReq `json:"items" binding:"required,min=1"`
}

type ReceiptItemView struct {
	ID            uuid.UUID        `json:"id"`
	ReceiptID     uuid.UUID        `json:"receiptId"`
	LineNo        int              `json:"lineNo"`
	OrderID       uuid.UUID        `json:"orderId"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	TrackMode     string           `json:"trackMode,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	GoodQty       decimal.Decimal  `json:"goodQty"`
	ScrapQty      decimal.Decimal  `json:"scrapQty"`
	WarehouseID   uuid.UUID        `json:"warehouseId"`
	WarehouseName string           `json:"warehouseName,omitempty"`
	LocationID    *uuid.UUID       `json:"locationId,omitempty"`
	BatchNo       string           `json:"batchNo"`
	SerialNos     string           `json:"serialNos"`
	CostUnitPrice *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount    *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
}

type ReceiptView struct {
	ID              uuid.UUID        `json:"id"`
	BillNo          string           `json:"billNo"`
	BillDate        time.Time        `json:"billDate"`
	OrderID         uuid.UUID        `json:"orderId"`
	OrderBillNo     string           `json:"orderBillNo"`
	WarehouseID     *uuid.UUID       `json:"warehouseId,omitempty"`
	PlanTrackNo     string           `json:"planTrackNo"`
	DocStatus       string           `json:"docStatus"`
	PostSeq         int              `json:"postSeq"`
	TotalGoodQty    decimal.Decimal  `json:"totalGoodQty"`
	TotalScrapQty   decimal.Decimal  `json:"totalScrapQty"`
	TotalCostAmount *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark          string           `json:"remark"`
	ApprovedAt      *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt       time.Time        `json:"createdAt"`
}

type ReceiptDetailResp struct {
	ReceiptView
	Items []ReceiptItemView `json:"items"`
}

// CloseOrderCostReq 工单结案与最终成本核算入参。
type CloseOrderCostReq struct {
	Reason             string           `json:"reason"`
	ActualLaborCost    *decimal.Decimal `json:"actualLaborCost,omitempty"`
	ActualOverheadCost *decimal.Decimal `json:"actualOverheadCost,omitempty"`
}

type CostVarianceView struct {
	ID                 uuid.UUID        `json:"id"`
	OrderID            uuid.UUID        `json:"orderId"`
	OrderBillNo        string           `json:"orderBillNo"`
	ItemID             uuid.UUID        `json:"itemId"`
	ItemCode           string           `json:"itemCode,omitempty"`
	ItemName           string           `json:"itemName,omitempty"`
	PlanQty            decimal.Decimal  `json:"planQty"`
	CompletedQty       decimal.Decimal  `json:"completedQty"`
	EstMaterialCost    *decimal.Decimal `json:"estMaterialCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstLaborCost       *decimal.Decimal `json:"estLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstOverheadCost    *decimal.Decimal `json:"estOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstTotalCost       *decimal.Decimal `json:"estTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualMaterialCost *decimal.Decimal `json:"actualMaterialCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualLaborCost    *decimal.Decimal `json:"actualLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualOverheadCost *decimal.Decimal `json:"actualOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualTotalCost    *decimal.Decimal `json:"actualTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ReceiptCostAmount  *decimal.Decimal `json:"receiptCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	VarianceAmount     *decimal.Decimal `json:"varianceAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	MaterialVariance   *decimal.Decimal `json:"materialVariance,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	LaborVariance      *decimal.Decimal `json:"laborVariance,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	OverheadVariance   *decimal.Decimal `json:"overheadVariance,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ClosedAt           time.Time        `json:"closedAt"`
	Remark             string           `json:"remark"`
}

// CalcBatchReceiptUnitCost 计算分批完工入库单位成本（严格对齐 docs/26 §5）。
// unit_cost = (actual_material_cost + est_labor + est_overhead) / max(plan_qty, completed_qty + incoming_qty)
// 若未领料（actual_material_cost <= 0），则回退 est_unit_cost。
func CalcBatchReceiptUnitCost(order model.MfgOrder, incomingGoodQty decimal.Decimal) decimal.Decimal {
	if !order.ActualMaterialCost.IsPositive() {
		return order.EstUnitCost.Round(6)
	}
	denom := order.PlanQty
	projectedCompleted := order.CompletedQty.Add(incomingGoodQty)
	if projectedCompleted.GreaterThan(denom) {
		denom = projectedCompleted
	}
	if !denom.IsPositive() {
		return order.EstUnitCost.Round(6)
	}
	totalPool := order.ActualMaterialCost.Add(order.EstLaborCost).Add(order.EstOverheadCost)
	return totalPool.Div(denom).Round(6)
}

// CalcOrderCloseVariance 纯函数：计算工单结案时的实际总成本与已入库金额尾差及分项差异。
func CalcOrderCloseVariance(order model.MfgOrder, actualLabor, actualOverhead decimal.Decimal) model.MfgCostVariance {
	actualTotal := money.RoundAmount(order.ActualMaterialCost.Add(actualLabor).Add(actualOverhead))
	variance := money.RoundAmount(actualTotal.Sub(order.ActualReceiptCost))
	return model.MfgCostVariance{
		OrderID:            order.ID,
		OrderBillNo:        order.BillNo,
		ItemID:             order.ItemID,
		PlanQty:            order.PlanQty,
		CompletedQty:       order.CompletedQty,
		EstMaterialCost:    order.EstMaterialCost,
		EstLaborCost:       order.EstLaborCost,
		EstOverheadCost:    order.EstOverheadCost,
		EstTotalCost:       order.EstTotalCost,
		ActualMaterialCost: order.ActualMaterialCost,
		ActualLaborCost:    actualLabor,
		ActualOverheadCost: actualOverhead,
		ActualTotalCost:    actualTotal,
		ReceiptCostAmount:  order.ActualReceiptCost,
		VarianceAmount:     variance,
		MaterialVariance:   money.RoundAmount(order.ActualMaterialCost.Sub(order.EstMaterialCost)),
		LaborVariance:      money.RoundAmount(actualLabor.Sub(order.EstLaborCost)),
		OverheadVariance:   money.RoundAmount(actualOverhead.Sub(order.EstOverheadCost)),
	}
}

func (s *Service) ListReceipts(ctx context.Context, q ReceiptQuery) ([]ReceiptView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.MfgReceipt{})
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
	var rows []model.MfgReceipt
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]ReceiptView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toReceiptView(r))
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetReceipt(ctx context.Context, id uuid.UUID) (*ReceiptDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.MfgReceipt
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("生产入库单不存在")
		}
		return nil, err
	}
	var items []model.MfgReceiptItem
	if err := db.Where("receipt_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	resp := &ReceiptDetailResp{
		ReceiptView: toReceiptView(head),
		Items:       s.enrichReceiptItems(ctx, items),
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildReceiptLines(ctx context.Context, order model.MfgOrder, req SaveReceiptReq) ([]model.MfgReceiptItem, decimal.Decimal, decimal.Decimal, error) {
	totalGood := decimal.Zero
	totalScrap := decimal.Zero
	lines := make([]model.MfgReceiptItem, 0, len(req.Items))
	for i, it := range req.Items {
		if !it.GoodQty.IsPositive() && !it.ScrapQty.IsPositive() {
			return nil, decimal.Zero, decimal.Zero, httpx.BadRequest("合格品数量与不良品数量不能同时为 0")
		}
		if s.mdm != nil {
			if ok, err := s.mdm.AllowsWarehouse(ctx, it.WarehouseID); err == nil && !ok {
				return nil, decimal.Zero, decimal.Zero, httpx.Forbidden("无该完工入库仓库的操作权限")
			}
		}
		totalGood = totalGood.Add(it.GoodQty)
		totalScrap = totalScrap.Add(it.ScrapQty)
		lines = append(lines, model.MfgReceiptItem{
			LineNo:      i + 1,
			OrderID:     order.ID,
			ItemID:      order.ItemID,
			UnitID:      order.UnitID,
			GoodQty:     it.GoodQty,
			ScrapQty:    it.ScrapQty,
			WarehouseID: it.WarehouseID,
			LocationID:  it.LocationID,
			BatchNo:     strings.TrimSpace(it.BatchNo),
			SerialNos:   strings.TrimSpace(it.SerialNos),
			Remark:      strings.TrimSpace(it.Remark),
		})
	}
	return lines, totalGood, totalScrap, nil
}

func (s *Service) CreateReceipt(ctx context.Context, req SaveReceiptReq) (*ReceiptDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("完工入库明细不能为空")
	}
	db := pgdb.DB(ctx)
	var order model.MfgOrder
	if err := db.Where("id = ?", req.OrderID).First(&order).Error; err != nil {
		return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
	}
	if order.DocStatus != docstate.Approved || order.Closed {
		return nil, httpx.BadRequest("仅已审核且未结案的生产订单允许完工入库")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	srcChan := strings.TrimSpace(req.SourceChannel)
	if srcChan == "" {
		srcChan = docstate.ChannelManual
	}

	lines, totalGood, totalScrap, err := s.buildReceiptLines(ctx, order, req)
	if err != nil {
		return nil, err
	}

	billNo, err := s.nextCode(ctx, billtype.MfgReceipt, "MRC")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	head := &model.MfgReceipt{
		BillNo:        billNo,
		BillDate:      billDate,
		OrderID:       order.ID,
		OrderBillNo:   order.BillNo,
		WarehouseID:   req.WarehouseID,
		PlanTrackNo:   order.PlanTrackNo,
		SourceChannel: srcChan,
		DocStatus:     docstate.Draft,
		TotalGoodQty:  totalGood,
		TotalScrapQty: totalScrap,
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
			lines[i].ReceiptID = head.ID
		}
		return tdb.Create(&lines).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, head.ID)
}

// UpdateReceipt 编辑草稿/已驳回状态的生产完工入库单（支持调整合格/不良量、多批拆行与批次/序列号）。
func (s *Service) UpdateReceipt(ctx context.Context, id uuid.UUID, req SaveReceiptReq) (*ReceiptDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("完工入库明细不能为空")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReceipt
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产入库单不存在")
		}
		if !docstate.CanEdit(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		var order model.MfgOrder
		if err := db.Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if order.DocStatus != docstate.Approved || order.Closed {
			return httpx.BadRequest("关联生产订单已结案或未审核，禁止编辑入库单")
		}

		lines, totalGood, totalScrap, err := s.buildReceiptLines(txCtx, order, req)
		if err != nil {
			return err
		}
		billDate := head.BillDate
		if !req.BillDate.IsZero() {
			billDate = req.BillDate
		}
		whID := req.WarehouseID
		if whID == nil && len(lines) > 0 {
			w := lines[0].WarehouseID
			whID = &w
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":       billDate,
			"warehouse_id":    whID,
			"total_good_qty":  totalGood,
			"total_scrap_qty": totalScrap,
			"remark":          strings.TrimSpace(req.Remark),
			"updated_by":      uid,
			"updated_at":      now,
			"version":         gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("receipt_id = ?", head.ID).Delete(&model.MfgReceiptItem{}).Error; err != nil {
			return err
		}
		for i := range lines {
			lines[i].ReceiptID = head.ID
		}
		return db.Create(&lines).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, id)
}

func (s *Service) DeleteReceipt(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReceipt
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产入库单不存在")
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		if s.bill != nil {
			_ = s.bill.UnlinkTarget(txCtx, billtype.MfgReceipt, head.ID)
		}
		return db.Delete(&head).Error
	})
}

// AuditReceipt 审核过账生产完工入库单：按工单当前分批单位成本 inv.Post(in)，回写 completed_qty/scrap_qty/actual_receipt_cost，达标自动置 finished。
func (s *Service) AuditReceipt(ctx context.Context, id uuid.UUID) (*ReceiptDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReceipt
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产入库单不存在")
		}
		if head.DocStatus != docstate.Draft && head.DocStatus != docstate.Pending {
			return httpx.BadRequest("当前状态不允许审核")
		}
		var order model.MfgOrder
		if err := db.Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止完工入库")
		}
		var items []model.MfgReceiptItem
		if err := db.Where("receipt_id = ?", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return err
		}

		unitCost := CalcBatchReceiptUnitCost(order, head.TotalGoodQty)
		postLines := make([]invapi.PostLine, 0, len(items))
		lineAmt := make(map[uuid.UUID]decimal.Decimal, len(items))
		totalCost := decimal.Zero

		for _, it := range items {
			if s.mdm != nil {
				if ok, err := s.mdm.AllowsWarehouse(txCtx, it.WarehouseID); err == nil && !ok {
					return httpx.Forbidden("无该完工入库仓库的操作权限")
				}
			}
			amt := money.RoundAmount(it.GoodQty.Mul(unitCost))
			lineAmt[it.ID] = amt
			totalCost = totalCost.Add(amt)
			if !it.GoodQty.IsPositive() {
				continue
			}
			locID := invapi.ZeroUUID
			if it.LocationID != nil {
				locID = *it.LocationID
			}
			pl := invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionIn,
				WarehouseID: it.WarehouseID,
				LocationID:  locID,
				ItemID:      it.ItemID,
				BatchID:     invapi.ZeroUUID,
				BatchNo:     it.BatchNo,
				StockStatus: invapi.StockStatusNormal,
				Qty:         it.GoodQty,
				UnitCost:    unitCost,
				Amount:      amt,
				PlanTrackNo: head.PlanTrackNo,
				Remark:      it.Remark,
			}
			if it.SerialNos != "" {
				pl.SerialNos = splitCSV(it.SerialNos)
			}
			postLines = append(postLines, pl)
		}

		nextSeq := head.PostSeq + 1
		if s.inv != nil && len(postLines) > 0 {
			if _, err := s.inv.Post(txCtx, invapi.PostCmd{
				BillType: billtype.MfgReceipt,
				BillID:   head.ID,
				BillNo:   head.BillNo,
				BillDate: head.BillDate,
				PostSeq:  nextSeq,
				Lines:    postLines,
			}); err != nil {
				return err
			}
		}

		now := time.Now()
		for _, it := range items {
			_ = db.Model(&model.MfgReceiptItem{}).Where("id = ?", it.ID).Updates(map[string]any{
				"cost_unit_price": unitCost,
				"cost_amount":     lineAmt[it.ID],
				"updated_at":      now,
			}).Error
		}

		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"doc_status":        docstate.Approved,
			"post_seq":          nextSeq,
			"total_cost_amount": totalCost,
			"approved_by":       uid,
			"approved_at":       &now,
			"updated_by":        uid,
			"updated_at":        now,
			"version":           gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		newCompleted := order.CompletedQty.Add(head.TotalGoodQty)
		newScrap := order.ScrapQty.Add(head.TotalScrapQty)
		newReceiptCost := money.RoundAmount(order.ActualReceiptCost.Add(totalCost))
		execStatus := docstate.ExecPartial
		mfgStatus := order.MfgStatus
		if newCompleted.GreaterThanOrEqual(order.PlanQty) && order.PlanQty.IsPositive() {
			execStatus = docstate.ExecDone
			mfgStatus = docstate.MfgFinished
		} else if !newCompleted.IsPositive() {
			execStatus = docstate.ExecNone
		} else if mfgStatus == docstate.MfgReleased {
			mfgStatus = docstate.MfgStarted
		}

		if err := db.Model(&model.MfgOrder{}).Where("id = ?", order.ID).Updates(map[string]any{
			"completed_qty":       newCompleted,
			"scrap_qty":           newScrap,
			"actual_receipt_cost": newReceiptCost,
			"exec_status":         execStatus,
			"mfg_status":          mfgStatus,
			"updated_at":          now,
		}).Error; err != nil {
			return err
		}

		if s.bill != nil {
			_, _ = s.bill.Emit(txCtx, billapi.TopicDocApproved, map[string]any{
				"billType":    billtype.MfgReceipt,
				"billId":      head.ID,
				"billNo":      head.BillNo,
				"orderId":     order.ID,
				"orderBillNo": order.BillNo,
				"goodQty":     head.TotalGoodQty.String(),
				"costAmount":  totalCost.StringFixed(2),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, id)
}

func (s *Service) UnauditReceipt(ctx context.Context, id uuid.UUID) (*ReceiptDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReceipt
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产入库单不存在")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的完工入库单允许反审核")
		}
		var order model.MfgOrder
		if err := db.Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return err
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止反审核入库单")
		}
		if s.inv != nil && head.PostSeq > 0 {
			if _, err := s.inv.Reverse(txCtx, billtype.MfgReceipt, head.ID, head.PostSeq); err != nil {
				return err
			}
		}

		now := time.Now()
		newCompleted := order.CompletedQty.Sub(head.TotalGoodQty)
		if newCompleted.IsNegative() {
			newCompleted = decimal.Zero
		}
		newScrap := order.ScrapQty.Sub(head.TotalScrapQty)
		if newScrap.IsNegative() {
			newScrap = decimal.Zero
		}
		newReceiptCost := money.RoundAmount(order.ActualReceiptCost.Sub(head.TotalCostAmount))
		if newReceiptCost.IsNegative() {
			newReceiptCost = decimal.Zero
		}
		execStatus := docstate.ExecNone
		mfgStatus := order.MfgStatus
		if newCompleted.GreaterThanOrEqual(order.PlanQty) && order.PlanQty.IsPositive() {
			execStatus = docstate.ExecDone
		} else if newCompleted.IsPositive() {
			execStatus = docstate.ExecPartial
			if mfgStatus == docstate.MfgFinished {
				mfgStatus = docstate.MfgStarted
			}
		} else if mfgStatus == docstate.MfgFinished {
			mfgStatus = docstate.MfgStarted
		}

		_ = db.Model(&model.MfgOrder{}).Where("id = ?", order.ID).Updates(map[string]any{
			"completed_qty":       newCompleted,
			"scrap_qty":           newScrap,
			"actual_receipt_cost": newReceiptCost,
			"exec_status":         execStatus,
			"mfg_status":          mfgStatus,
			"updated_at":          now,
		}).Error

		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"doc_status":        docstate.Draft,
			"total_cost_amount": decimal.Zero,
			"approved_by":       nil,
			"approved_at":       nil,
			"updated_by":        uid,
			"updated_at":        now,
			"version":           gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, id)
}

// CloseOrderWithCost 工单结案与最终成本核算（释放剩余预扣、归集实际人工/制费、生成尾差记录 mfg_cost_variance）。
func (s *Service) CloseOrderWithCost(ctx context.Context, id uuid.UUID, req CloseOrderCostReq) (*OrderDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.Closed {
			return nil
		}
		if s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.MfgOrder, head.ID, nil); err != nil {
				return err
			}
		}
		if err := db.Model(&model.MfgOrderBom{}).Where("order_id = ?", head.ID).Update("reserved_qty", decimal.Zero).Error; err != nil {
			return err
		}
		closeNow := time.Now()
		_ = db.Model(&model.MfgShortageLog{}).
			Where("order_id = ? AND resolved = false", head.ID).
			Updates(map[string]any{"resolved": true, "resolved_at": &closeNow, "updated_at": closeNow}).Error

		actualLabor := head.EstLaborCost
		if req.ActualLaborCost != nil {
			actualLabor = money.RoundAmount(*req.ActualLaborCost)
		}
		actualOverhead := head.EstOverheadCost
		if req.ActualOverheadCost != nil {
			actualOverhead = money.RoundAmount(*req.ActualOverheadCost)
		}

		varRec := CalcOrderCloseVariance(head, actualLabor, actualOverhead)
		now := time.Now()
		uid := currentUserID(txCtx)
		varRec.ClosedBy = uid
		varRec.ClosedAt = now
		varRec.Remark = strings.TrimSpace(req.Reason)

		if err := db.Model(&head).Updates(map[string]any{
			"closed":               true,
			"mfg_status":           docstate.MfgClosed,
			"actual_labor_cost":    actualLabor,
			"actual_overhead_cost": actualOverhead,
			"actual_total_cost":    varRec.ActualTotalCost,
			"closed_by":            uid,
			"closed_at":            &now,
			"close_reason":         strings.TrimSpace(req.Reason),
			"updated_by":           uid,
			"updated_at":           now,
			"version":              gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 只要存在尾差或已归集成本，写入结案成本差异记录供财务结转
		if !varRec.VarianceAmount.IsZero() || varRec.ActualTotalCost.IsPositive() || varRec.ReceiptCostAmount.IsPositive() {
			if err := db.Create(&varRec).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// ListCostVariances 查询工单结案成本差异记录列表。
func (s *Service) ListCostVariances(ctx context.Context, orderBillNo string, page, pageSize int) ([]CostVarianceView, int64, error) {
	page, pageSize = NormalizePage(page, pageSize)
	db := pgdb.DB(ctx).Model(&model.MfgCostVariance{})
	if kw := strings.TrimSpace(orderBillNo); kw != "" {
		db = db.Where("order_bill_no ILIKE ?", "%"+kw+"%")
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.MfgCostVariance
	if err := db.Order("closed_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]CostVarianceView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		out = append(out, CostVarianceView{
			ID:                 r.ID,
			OrderID:            r.OrderID,
			OrderBillNo:        r.OrderBillNo,
			ItemID:             r.ItemID,
			ItemCode:           it.ItemCode,
			ItemName:           it.ItemName,
			PlanQty:            r.PlanQty,
			CompletedQty:       r.CompletedQty,
			EstMaterialCost:    decPtr(r.EstMaterialCost),
			EstLaborCost:       decPtr(r.EstLaborCost),
			EstOverheadCost:    decPtr(r.EstOverheadCost),
			EstTotalCost:       decPtr(r.EstTotalCost),
			ActualMaterialCost: decPtr(r.ActualMaterialCost),
			ActualLaborCost:    decPtr(r.ActualLaborCost),
			ActualOverheadCost: decPtr(r.ActualOverheadCost),
			ActualTotalCost:    decPtr(r.ActualTotalCost),
			ReceiptCostAmount:  decPtr(r.ReceiptCostAmount),
			VarianceAmount:     decPtr(r.VarianceAmount),
			MaterialVariance:   decPtr(r.MaterialVariance),
			LaborVariance:      decPtr(r.LaborVariance),
			OverheadVariance:   decPtr(r.OverheadVariance),
			ClosedAt:           r.ClosedAt,
			Remark:             r.Remark,
		})
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func toReceiptView(r model.MfgReceipt) ReceiptView {
	return ReceiptView{
		ID:              r.ID,
		BillNo:          r.BillNo,
		BillDate:        r.BillDate,
		OrderID:         r.OrderID,
		OrderBillNo:     r.OrderBillNo,
		WarehouseID:     r.WarehouseID,
		PlanTrackNo:     r.PlanTrackNo,
		DocStatus:       r.DocStatus,
		PostSeq:         r.PostSeq,
		TotalGoodQty:    r.TotalGoodQty,
		TotalScrapQty:   r.TotalScrapQty,
		TotalCostAmount: decPtr(r.TotalCostAmount),
		Remark:          r.Remark,
		ApprovedAt:      r.ApprovedAt,
		CreatedAt:       r.CreatedAt,
	}
}

func (s *Service) enrichReceiptItems(ctx context.Context, rows []model.MfgReceiptItem) []ReceiptItemView {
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
	out := make([]ReceiptItemView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		out = append(out, ReceiptItemView{
			ID:            r.ID,
			ReceiptID:     r.ReceiptID,
			LineNo:        r.LineNo,
			OrderID:       r.OrderID,
			ItemID:        r.ItemID,
			ItemCode:      it.ItemCode,
			ItemName:      it.ItemName,
			Spec:          it.Spec,
			TrackMode:     it.TrackMode,
			UnitID:        r.UnitID,
			UnitName:      it.BaseUnitName,
			GoodQty:       r.GoodQty,
			ScrapQty:      r.ScrapQty,
			WarehouseID:   r.WarehouseID,
			WarehouseName: whMap[r.WarehouseID].WhName,
			LocationID:    r.LocationID,
			BatchNo:       r.BatchNo,
			SerialNos:     r.SerialNos,
			CostUnitPrice: decPtr(r.CostUnitPrice),
			CostAmount:    decPtr(r.CostAmount),
			Remark:        r.Remark,
		})
	}
	return out
}
