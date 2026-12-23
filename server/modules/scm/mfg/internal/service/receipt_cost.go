package service

import (
	"context"
	"errors"
	"strings"
	"time"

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
	BatchNo      string          `json:"batchNo"`
	SerialNos    string          `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Remark       string          `json:"remark"`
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
	SerialPoolID  *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount   int              `json:"serialCount"`
	SerialPreview []string         `json:"serialPreview,omitempty"`
	CostUnitPrice *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount    *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
}

type ReceiptView struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	WarehouseID          *uuid.UUID       `json:"warehouseId,omitempty"`
	PlanTrackNo          string           `json:"planTrackNo"`
	DocStatus            string           `json:"docStatus"`
	PostSeq              int              `json:"postSeq"`
	TotalGoodQty         decimal.Decimal  `json:"totalGoodQty"`
	TotalScrapQty        decimal.Decimal  `json:"totalScrapQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark               string           `json:"remark"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type ReceiptDetailResp struct {
	ReceiptView
	auditmeta.Names
	UpdatedAt time.Time         `json:"updatedAt"`
	Items     []ReceiptItemView `json:"items"`
}

// CloseOrderCostReq 工单结案与最终成本核算入参。
type CloseOrderCostReq struct {
	Reason             string           `json:"reason"`
	ActualLaborCost    *decimal.Decimal `json:"actualLaborCost,omitempty"`
	ActualOverheadCost *decimal.Decimal `json:"actualOverheadCost,omitempty"`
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
	out := s.enrichReceiptViews(ctx, rows)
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
		ReceiptView: s.enrichReceiptViews(ctx, []model.MfgReceipt{head})[0],
		Names:       auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt:   head.UpdatedAt,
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
		lines = append(lines, model.MfgReceiptItem{
			LineNo:       i + 1,
			OrderID:      order.ID,
			ItemID:       order.ItemID,
			UnitID:       order.UnitID,
			GoodQty:      it.GoodQty,
			ScrapQty:     it.ScrapQty,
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
				return nil, decimal.Zero, decimal.Zero, err
			}
			for i := range lines {
				if lines[i].SerialPoolID != nil {
					lines[i].SerialCount = sums[*lines[i].SerialPoolID].Count
				}
			}
		}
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
	if err := s.checkMfgReceiptBatchDuplicates(ctx, uuid.Nil, lines); err != nil {
		return nil, err
	}
	if err := s.assertReceiptMaterialSufficient(ctx, order, uuid.Nil, totalGood, true); err != nil {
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
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgReceipt, head.ID, "单据", "编辑"); err != nil {
			return err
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
		if err := s.checkMfgReceiptBatchDuplicates(txCtx, id, lines); err != nil {
			return err
		}
		if err := s.assertReceiptMaterialSufficient(txCtx, order, head.ID, totalGood, true); err != nil {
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
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgReceipt, head.ID, "单据", "删除"); err != nil {
			return err
		}
		if err := db.Delete(&head).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.MfgReceipt, head.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) checkMfgReceiptBatchDuplicates(ctx context.Context, excludeID uuid.UUID, items []model.MfgReceiptItem) error {
	if s.inv == nil || len(items) == 0 {
		return nil
	}
	lines := make([]invapi.BatchCheckLine, 0, len(items))
	for i, it := range items {
		lineNo := it.LineNo
		if lineNo <= 0 {
			lineNo = i + 1
		}
		lines = append(lines, invapi.BatchCheckLine{
			LineNo:  lineNo,
			ItemID:  it.ItemID,
			BatchNo: it.BatchNo,
		})
	}
	return s.inv.CheckDuplicateInboundBatches(ctx, billtype.MfgReceipt, excludeID, lines)
}

// AuditReceipt 审核过账生产完工入库单：按工单当前分批单位成本 inv.Post(in)，回写 completed_qty/scrap_qty/actual_receipt_cost，达标自动置 finished。
func (s *Service) AuditReceipt(ctx context.Context, id uuid.UUID) (*ReceiptDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReceipt
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产入库单不存在")
		}
		if head.DocStatus != docstate.Draft && head.DocStatus != docstate.Pending {
			return httpx.BadRequest("当前状态不允许审核")
		}
		var order model.MfgOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if order.DocStatus != docstate.Approved {
			return httpx.BadRequest("关联生产订单未审核，禁止完工入库")
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止完工入库")
		}
		var items []model.MfgReceiptItem
		if err := db.Where("receipt_id = ?", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return err
		}
		if err := s.checkMfgReceiptBatchDuplicates(txCtx, head.ID, items); err != nil {
			return err
		}
		if err := s.assertReceiptMaterialSufficient(txCtx, order, head.ID, head.TotalGoodQty, false); err != nil {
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
			if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
				pl.SerialPoolID = *it.SerialPoolID
			} else if it.SerialNos != "" {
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
			amt := lineAmt[it.ID]
			_ = db.Model(&model.MfgReceiptItem{}).Where("id = ?", it.ID).Updates(map[string]any{
				"cost_unit_price":          unitCost,
				"cost_amount":              amt,
				"tax_rate":                 decimal.Zero,
				"cost_unit_price_with_tax": unitCost,
				"tax_amount":               decimal.Zero,
				"cost_amount_with_tax":     amt,
				"updated_at":               now,
			}).Error
		}

		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"doc_status":                 docstate.Approved,
			"post_seq":                   nextSeq,
			"total_cost_amount":          totalCost,
			"total_tax_amount":           decimal.Zero,
			"total_cost_amount_with_tax": totalCost,
			"approved_by":                uid,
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
			if err := s.bill.Execute(txCtx, billtype.MfgReceipt, head.ID, docstate.Approved); err != nil {
				return err
			}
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
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产入库单不存在")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的完工入库单允许反审核")
		}
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgReceipt, head.ID, "单据", "反审核"); err != nil {
			return err
		}
		var order model.MfgOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return err
		}
		if order.DocStatus != docstate.Approved {
			return httpx.BadRequest("关联生产订单未审核，禁止反审核入库单")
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
		// 入库全部反审核且工单无已领料时，若曾下达则退回 released（避免仅由入库推进的 started 卡住反审核/反下达）
		if !newCompleted.IsPositive() && mfgStatus == docstate.MfgStarted && order.ReleasedAt != nil {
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
				mfgStatus = docstate.MfgReleased
			}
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
			if err := s.bill.Execute(txCtx, billtype.MfgReceipt, head.ID, docstate.Draft); err != nil {
				return err
			}
		}
		return nil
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

		actualTotal := money.RoundAmount(head.ActualMaterialCost.Add(actualLabor).Add(actualOverhead))
		now := time.Now()
		uid := currentUserID(txCtx)

		if err := db.Model(&head).Updates(map[string]any{
			"closed":               true,
			"mfg_status":           docstate.MfgClosed,
			"actual_labor_cost":    actualLabor,
			"actual_overhead_cost": actualOverhead,
			"actual_total_cost":    actualTotal,
			"closed_by":            uid,
			"closed_at":            &now,
			"close_reason":         strings.TrimSpace(req.Reason),
			"updated_by":           uid,
			"updated_at":           now,
			"version":              gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) enrichReceiptViews(ctx context.Context, rows []model.MfgReceipt) []ReceiptView {
	out := make([]ReceiptView, 0, len(rows))
	if len(rows) == 0 {
		return out
	}
	ids := make([]uuid.UUID, 0, len(rows))
	orderIDSeen := make(map[uuid.UUID]struct{}, len(rows))
	orderIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.OrderID != uuid.Nil {
			if _, ok := orderIDSeen[r.OrderID]; !ok {
				orderIDSeen[r.OrderID] = struct{}{}
				orderIDs = append(orderIDs, r.OrderID)
			}
		}
	}
	ordersByID := s.loadOrdersByID(ctx, orderIDs)
	downstream := s.activeDownstreamSet(ctx, billtype.MfgReceipt, ids)
	for _, r := range rows {
		v := toReceiptView(r)
		if r.DocStatus == docstate.Approved {
			order, ok := ordersByID[r.OrderID]
			reason := ""
			if downstream[r.ID] {
				reason = "存在未作废的下游单据，请先反审核或删除下游单据"
			} else {
				reason = orderUnauditBlockReason(order, ok)
			}
			v.CanUnaudit = reason == ""
			v.UnauditBlockedReason = reason
		}
		out = append(out, v)
	}
	return out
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
	out := make([]ReceiptItemView, 0, len(rows))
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
