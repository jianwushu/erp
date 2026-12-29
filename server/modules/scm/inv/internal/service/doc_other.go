package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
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

// --- 其他入库单 / 其他出库单 DTO ---

type OtherInItemReq struct {
	ItemID      uuid.UUID       `json:"itemId" binding:"required"`
	LocationID  uuid.UUID       `json:"locationId"`
	BatchNo     string          `json:"batchNo"`
	ProdDate    *time.Time      `json:"prodDate"`
	ExpiryDate  *time.Time      `json:"expiryDate"`
	StockStatus string          `json:"stockStatus"`
	Qty             decimal.Decimal `json:"qty"`
	UnitCost        decimal.Decimal `json:"unitCost"`
	UnitCostWithTax decimal.Decimal `json:"unitCostWithTax"`
	TaxRate         decimal.Decimal `json:"taxRate"`
	Amount          decimal.Decimal `json:"amount"`
	SerialNos       []string        `json:"serialNos"`
	SerialPoolID    *uuid.UUID      `json:"serialPoolId"`
	Remark      string          `json:"remark"`
}

type SaveOtherInReq struct {
	BillDate      time.Time        `json:"billDate"`
	WarehouseID   uuid.UUID        `json:"warehouseId" binding:"required"`
	TaxIncluded   bool             `json:"taxIncluded"`
	ReasonCode    string           `json:"reasonCode"`
	DeptID        *uuid.UUID       `json:"deptId"`
	HandlerID     *uuid.UUID       `json:"handlerId"`
	DocStatus     string           `json:"docStatus"`
	SourceChannel string           `json:"sourceChannel"`
	Remark        string           `json:"remark"`
	Items         []OtherInItemReq `json:"items" binding:"required,min=1"`
}

type OtherInDetailResp struct {
	model.InvOtherIn
	auditmeta.Names
	WhName string                 `json:"whName,omitempty"`
	Items  []model.InvOtherInItem `json:"items"`
}

type OtherOutItemReq struct {
	ItemID      uuid.UUID       `json:"itemId" binding:"required"`
	LocationID  uuid.UUID       `json:"locationId"`
	BatchID     uuid.UUID       `json:"batchId"`
	BatchNo     string          `json:"batchNo"`
	StockStatus string          `json:"stockStatus"`
	Qty         decimal.Decimal `json:"qty"`
	SerialNos    []string   `json:"serialNos"`
	SerialPoolID *uuid.UUID `json:"serialPoolId"`
	SrcType      string     `json:"srcType"`
	SrcID        *uuid.UUID `json:"srcId"`
	SrcLineID    *uuid.UUID `json:"srcLineId"`
	Remark       string     `json:"remark"`
}

type SaveOtherOutReq struct {
	BillDate      time.Time         `json:"billDate"`
	WarehouseID   uuid.UUID         `json:"warehouseId" binding:"required"`
	ReasonCode    string            `json:"reasonCode"`
	DeptID        *uuid.UUID        `json:"deptId"`
	HandlerID     *uuid.UUID        `json:"handlerId"`
	DocStatus     string            `json:"docStatus"`
	SourceChannel string            `json:"sourceChannel"`
	Remark        string            `json:"remark"`
	Items         []OtherOutItemReq `json:"items" binding:"required,min=1"`
}

type OtherOutDetailResp struct {
	model.InvOtherOut
	auditmeta.Names
	WhName string                  `json:"whName,omitempty"`
	Items  []model.InvOtherOutItem `json:"items"`
}

// ============================================================================
// 1. 其他入库单 Service
// ============================================================================

func (s *Service) ListOtherIns(ctx context.Context, q DocListQuery) ([]model.InvOtherIn, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvOtherIn{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.WarehouseID != nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.DateFrom != nil {
		db = db.Where("bill_date >= ?", *q.DateFrom)
	}
	if q.DateTo != nil {
		db = db.Where("bill_date <= ?", *q.DateTo)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计其他入库单失败", err)
	}
	var rows []model.InvOtherIn
	if err := db.Order("bill_date DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询其他入库单失败", err)
	}
	mask.Apply(ctx, &rows)
	return rows, total, nil
}

func (s *Service) GetOtherIn(ctx context.Context, id uuid.UUID) (*OtherInDetailResp, error) {
	var doc model.InvOtherIn
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("其他入库单不存在")
		}
		return nil, httpx.Internal("查询其他入库单失败", err)
	}
	if err := s.checkWarehousePerm(ctx, doc.WarehouseID); err != nil {
		return nil, err
	}
	var items []model.InvOtherInItem
	if err := pgdb.DB(ctx).Where("other_in_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, httpx.Internal("查询其他入库明细失败", err)
	}
	var poolIDs []uuid.UUID
	for _, it := range items {
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			poolIDs = append(poolIDs, *it.SerialPoolID)
		}
	}
	var poolSums map[uuid.UUID]invapi.SerialPoolSummary
	if len(poolIDs) > 0 {
		var sErr error
		poolSums, sErr = s.GetSerialPoolSummaries(ctx, poolIDs)
		if sErr != nil {
			return nil, sErr
		}
	}
	for i := range items {
		if items[i].SerialPoolID != nil && *items[i].SerialPoolID != uuid.Nil {
			if sum, ok := poolSums[*items[i].SerialPoolID]; ok {
				items[i].SerialCount = sum.Count
				items[i].SerialPreview = sum.Preview
			}
		}
	}
	resp := &OtherInDetailResp{
		InvOtherIn: doc,
		Names:      auditmeta.ResolveNames(ctx, doc.DeptID, doc.CreatedBy, doc.UpdatedBy, doc.ApprovedBy),
		Items:      items,
	}
	if s.mdm != nil {
		if wh, err := s.mdm.GetWarehouse(ctx, doc.WarehouseID); err == nil && wh != nil {
			resp.WhName = wh.WhName
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) CreateOtherIn(ctx context.Context, req SaveOtherInReq) (*OtherInDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("其他入库单明细不能为空")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	billNo, err := s.nextBillNo(ctx, billtype.InvOtherIn, "OIN")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	now := time.Now()
	docID := pgdb.NewID()

	totalQty := decimal.Zero
	totalAmt := decimal.Zero
	totalTaxAmt := decimal.Zero
	totalAmtWT := decimal.Zero
	items := make([]model.InvOtherInItem, 0, len(req.Items))
	for i, it := range req.Items {
		if it.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行数量必须大于 0", i+1))
		}
		pr, err := calcInvLinePricing(it.Qty, it.UnitCost, it.UnitCostWithTax, it.TaxRate, it.Amount, req.TaxIncluded)
		if err != nil {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行价税参数非法: %v", i+1, err))
		}
		totalQty = totalQty.Add(it.Qty)
		totalAmt = totalAmt.Add(pr.Amount)
		totalTaxAmt = totalTaxAmt.Add(pr.TaxAmount)
		totalAmtWT = totalAmtWT.Add(pr.AmountWithTax)
		linePoolID, lineSnCnt, sErr := s.SyncSerialPool(ctx, it.SerialPoolID, it.SerialNos)
		if sErr != nil {
			return nil, sErr
		}
		items = append(items, model.InvOtherInItem{
			ID:              pgdb.NewID(),
			OtherInID:       docID,
			LineNo:          i + 1,
			ItemID:          it.ItemID,
			LocationID:      it.LocationID,
			BatchNo:         strings.TrimSpace(it.BatchNo),
			ProdDate:        it.ProdDate,
			ExpiryDate:      it.ExpiryDate,
			StockStatus:     NormalizeStockStatus(it.StockStatus),
			Qty:             it.Qty,
			UnitCost:        pr.UnitCost,
			Amount:          pr.Amount,
			TaxRate:         pr.TaxRate,
			UnitCostWithTax: pr.UnitCostWithTax,
			TaxAmount:       pr.TaxAmount,
			AmountWithTax:   pr.AmountWithTax,
			SerialPoolID:    linePoolID,
			SerialCount:     lineSnCnt,
			Remark:          strings.TrimSpace(it.Remark),
		})
	}
	if err := s.checkOtherInBatchDuplicates(ctx, uuid.Nil, items); err != nil {
		return nil, err
	}

	doc := model.InvOtherIn{
		BaseModel: pgdb.BaseModel{
			ID:        docID,
			CreatedBy: uid,
			UpdatedBy: uid,
			CreatedAt: now,
			UpdatedAt: now,
		},
		BillNo:             billNo,
		BillDate:           billDate,
		WarehouseID:        req.WarehouseID,
		ReasonCode:         strings.TrimSpace(req.ReasonCode),
		DeptID:             req.DeptID,
		HandlerID:          req.HandlerID,
		DocStatus:          normalizeDocStatus(req.DocStatus),
		PostSeq:            0,
		TotalQty:           totalQty,
		TotalAmount:        money.RoundAmount(totalAmt),
		TaxIncluded:        req.TaxIncluded,
		TotalTaxAmount:     money.RoundAmount(totalTaxAmt),
		TotalAmountWithTax: money.RoundAmount(totalAmtWT),
		SourceChannel:      normalizeSourceChannel(req.SourceChannel),
		Remark:        strings.TrimSpace(req.Remark),
		Version:       1,
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Create(&doc).Error; err != nil {
			return httpx.Internal("创建其他入库单失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("创建其他入库明细失败", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvOtherIn, doc.ID, doc.BillNo, docstate.ActionSave, "", doc.DocStatus, "")
	return s.GetOtherIn(ctx, doc.ID)
}

func (s *Service) UpdateOtherIn(ctx context.Context, id uuid.UUID, req SaveOtherInReq) (*OtherInDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("其他入库单明细不能为空")
	}
	uid := currentUserID(ctx)
	now := time.Now()

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherIn
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他入库单不存在")
			}
			return httpx.Internal("查询其他入库单失败", err)
		}
		if !docstate.CanEdit(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许修改")
		}
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = doc.BillDate
		}
		totalQty := decimal.Zero
		totalAmt := decimal.Zero
		totalTaxAmt := decimal.Zero
		totalAmtWT := decimal.Zero
		items := make([]model.InvOtherInItem, 0, len(req.Items))
		for i, it := range req.Items {
			if it.Qty.LessThanOrEqual(decimal.Zero) {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行数量必须大于 0", i+1))
			}
			pr, err := calcInvLinePricing(it.Qty, it.UnitCost, it.UnitCostWithTax, it.TaxRate, it.Amount, req.TaxIncluded)
			if err != nil {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行价税参数非法: %v", i+1, err))
			}
			totalQty = totalQty.Add(it.Qty)
			totalAmt = totalAmt.Add(pr.Amount)
			totalTaxAmt = totalTaxAmt.Add(pr.TaxAmount)
			totalAmtWT = totalAmtWT.Add(pr.AmountWithTax)
			linePoolID, lineSnCnt, sErr := s.SyncSerialPool(txCtx, it.SerialPoolID, it.SerialNos)
			if sErr != nil {
				return sErr
			}
			items = append(items, model.InvOtherInItem{
				ID:              pgdb.NewID(),
				OtherInID:       id,
				LineNo:          i + 1,
				ItemID:          it.ItemID,
				LocationID:      it.LocationID,
				BatchNo:         strings.TrimSpace(it.BatchNo),
				ProdDate:        it.ProdDate,
				ExpiryDate:      it.ExpiryDate,
				StockStatus:     NormalizeStockStatus(it.StockStatus),
				Qty:             it.Qty,
				UnitCost:        pr.UnitCost,
				Amount:          pr.Amount,
				TaxRate:         pr.TaxRate,
				UnitCostWithTax: pr.UnitCostWithTax,
				TaxAmount:       pr.TaxAmount,
				AmountWithTax:   pr.AmountWithTax,
				SerialPoolID:    linePoolID,
				SerialCount:     lineSnCnt,
				Remark:          strings.TrimSpace(it.Remark),
			})
		}
		if err := s.checkOtherInBatchDuplicates(txCtx, id, items); err != nil {
			return err
		}
		if err := db.Where("other_in_id = ?", id).Delete(&model.InvOtherInItem{}).Error; err != nil {
			return httpx.Internal("清理其他入库明细失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("更新其他入库明细失败", err)
		}
		nextStatus := doc.DocStatus
		if strings.TrimSpace(req.DocStatus) != "" {
			nextStatus = normalizeDocStatus(req.DocStatus)
		}
		return db.Model(&doc).Updates(map[string]any{
			"bill_date":    billDate,
			"warehouse_id": req.WarehouseID,
			"reason_code":  strings.TrimSpace(req.ReasonCode),
			"dept_id":      req.DeptID,
			"handler_id":   req.HandlerID,
			"doc_status":   nextStatus,
			"total_qty":             totalQty,
			"total_amount":          money.RoundAmount(totalAmt),
			"tax_included":          req.TaxIncluded,
			"total_tax_amount":      money.RoundAmount(totalTaxAmt),
			"total_amount_with_tax": money.RoundAmount(totalAmtWT),
			"remark":       strings.TrimSpace(req.Remark),
			"version":      gorm.Expr("version + 1"),
			"updated_by":   uid,
			"updated_at":   now,
		}).Error
	}); err != nil {
		return nil, err
	}
	return s.GetOtherIn(ctx, id)
}

func (s *Service) DeleteOtherIn(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherIn
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他入库单不存在")
			}
			return httpx.Internal("查询其他入库单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if !docstate.CanDelete(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许删除")
		}
		return db.Delete(&doc).Error
	})
}

func (s *Service) checkOtherInBatchDuplicates(ctx context.Context, excludeID uuid.UUID, items []model.InvOtherInItem) error {
	if len(items) == 0 {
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
	return s.CheckDuplicateInboundBatches(ctx, billtype.InvOtherIn, excludeID, lines)
}

func (s *Service) AuditOtherIn(ctx context.Context, id uuid.UUID) (*OtherInDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo, fromSt string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherIn
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他入库单不存在")
			}
			return httpx.Internal("查询其他入库单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if doc.DocStatus != docstate.Draft && doc.DocStatus != docstate.Pending {
			return httpx.Conflict("只有草稿或待审状态的其他入库单允许审核")
		}
		var items []model.InvOtherInItem
		if err := db.Where("other_in_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
			return httpx.Internal("查询其他入库明细失败", err)
		}
		if len(items) == 0 {
			return httpx.BadRequest("其他入库单明细不能为空")
		}
		if err := s.checkOtherInBatchDuplicates(txCtx, doc.ID, items); err != nil {
			return err
		}
		nextSeq := doc.PostSeq + 1
		lines := make([]invapi.PostLine, 0, len(items))
		for _, it := range items {
			lines = append(lines, invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionIn,
				WarehouseID: doc.WarehouseID,
				LocationID:  it.LocationID,
				ItemID:      it.ItemID,
				BatchNo:     it.BatchNo,
				ProdDate:    it.ProdDate,
				ExpiryDate:  it.ExpiryDate,
				StockStatus: it.StockStatus,
				Qty:         it.Qty,
				UnitCost:        it.UnitCost,
				Amount:          it.Amount,
				TaxRate:         it.TaxRate,
				UnitCostWithTax: it.UnitCostWithTax,
				TaxAmount:       it.TaxAmount,
				AmountWithTax:   it.AmountWithTax,
				SerialPoolID:    uuidPtrVal(it.SerialPoolID),
				Remark:      it.Remark,
			})
		}
		if _, err := s.Post(txCtx, invapi.PostCmd{
			BillType: billtype.InvOtherIn,
			BillID:   doc.ID,
			BillNo:   doc.BillNo,
			BillDate: doc.BillDate,
			PostSeq:  nextSeq,
			Lines:    lines,
		}); err != nil {
			return err
		}
		billNo = doc.BillNo
		fromSt = doc.DocStatus
		return db.Model(&doc).Updates(map[string]any{
			"doc_status":  docstate.Approved,
			"post_seq":    nextSeq,
			"approved_by": uid,
			"approved_at": now,
			"version":     gorm.Expr("version + 1"),
			"updated_by":  uid,
			"updated_at":  now,
		}).Error
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvOtherIn, id, billNo, docstate.ActionAudit, fromSt, docstate.Approved, "")
	return s.GetOtherIn(ctx, id)
}

func (s *Service) UnauditOtherIn(ctx context.Context, id uuid.UUID) (*OtherInDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherIn
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他入库单不存在")
			}
			return httpx.Internal("查询其他入库单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if doc.DocStatus != docstate.Approved {
			return httpx.Conflict("只有已审核的其他入库单允许反审核")
		}
		if _, err := s.Reverse(txCtx, billtype.InvOtherIn, doc.ID, doc.PostSeq); err != nil {
			return err
		}
		billNo = doc.BillNo
		return db.Model(&doc).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
			"version":     gorm.Expr("version + 1"),
			"updated_by":  uid,
			"updated_at":  now,
		}).Error
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvOtherIn, id, billNo, docstate.ActionUnaudit, docstate.Approved, docstate.Draft, "")
	return s.GetOtherIn(ctx, id)
}

// ============================================================================
// 2. 其他出库单 Service
// ============================================================================

func (s *Service) ListOtherOuts(ctx context.Context, q DocListQuery) ([]model.InvOtherOut, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvOtherOut{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.WarehouseID != nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.DateFrom != nil {
		db = db.Where("bill_date >= ?", *q.DateFrom)
	}
	if q.DateTo != nil {
		db = db.Where("bill_date <= ?", *q.DateTo)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计其他出库单失败", err)
	}
	var rows []model.InvOtherOut
	if err := db.Order("bill_date DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询其他出库单失败", err)
	}
	mask.Apply(ctx, &rows)
	return rows, total, nil
}

func (s *Service) GetOtherOut(ctx context.Context, id uuid.UUID) (*OtherOutDetailResp, error) {
	var doc model.InvOtherOut
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("其他出库单不存在")
		}
		return nil, httpx.Internal("查询其他出库单失败", err)
	}
	if err := s.checkWarehousePerm(ctx, doc.WarehouseID); err != nil {
		return nil, err
	}
	var items []model.InvOtherOutItem
	if err := pgdb.DB(ctx).Where("other_out_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, httpx.Internal("查询其他出库明细失败", err)
	}
	var poolIDs []uuid.UUID
	for _, it := range items {
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			poolIDs = append(poolIDs, *it.SerialPoolID)
		}
	}
	var poolSums map[uuid.UUID]invapi.SerialPoolSummary
	if len(poolIDs) > 0 {
		var sErr error
		poolSums, sErr = s.GetSerialPoolSummaries(ctx, poolIDs)
		if sErr != nil {
			return nil, sErr
		}
	}
	for i := range items {
		if items[i].SerialPoolID != nil && *items[i].SerialPoolID != uuid.Nil {
			if sum, ok := poolSums[*items[i].SerialPoolID]; ok {
				items[i].SerialCount = sum.Count
				items[i].SerialPreview = sum.Preview
			}
		}
	}
	resp := &OtherOutDetailResp{
		InvOtherOut: doc,
		Names:       auditmeta.ResolveNames(ctx, doc.DeptID, doc.CreatedBy, doc.UpdatedBy, doc.ApprovedBy),
		Items:       items,
	}
	if s.mdm != nil {
		if wh, err := s.mdm.GetWarehouse(ctx, doc.WarehouseID); err == nil && wh != nil {
			resp.WhName = wh.WhName
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) CreateOtherOut(ctx context.Context, req SaveOtherOutReq) (*OtherOutDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("其他出库单明细不能为空")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	billNo, err := s.nextBillNo(ctx, billtype.InvOtherOut, "OOT")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	now := time.Now()
	docID := pgdb.NewID()

	totalQty := decimal.Zero
	items := make([]model.InvOtherOutItem, 0, len(req.Items))
	for i, it := range req.Items {
		if it.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行数量必须大于 0", i+1))
		}
		totalQty = totalQty.Add(it.Qty)
		linePoolID, lineSnCnt, sErr := s.SyncSerialPool(ctx, it.SerialPoolID, it.SerialNos)
		if sErr != nil {
			return nil, sErr
		}
		items = append(items, model.InvOtherOutItem{
			ID:           pgdb.NewID(),
			OtherOutID:   docID,
			LineNo:       i + 1,
			ItemID:       it.ItemID,
			LocationID:   it.LocationID,
			BatchID:      it.BatchID,
			BatchNo:      strings.TrimSpace(it.BatchNo),
			StockStatus:  NormalizeStockStatus(it.StockStatus),
			Qty:          it.Qty,
			UnitCost:     decimal.Zero,
			Amount:       decimal.Zero,
			SerialPoolID: linePoolID,
			SerialCount:  lineSnCnt,
			SrcType:      strings.TrimSpace(it.SrcType),
			SrcID:        it.SrcID,
			SrcLineID:    it.SrcLineID,
			Remark:       strings.TrimSpace(it.Remark),
		})
	}

	doc := model.InvOtherOut{
		BaseModel: pgdb.BaseModel{
			ID:        docID,
			CreatedBy: uid,
			UpdatedBy: uid,
			CreatedAt: now,
			UpdatedAt: now,
		},
		BillNo:        billNo,
		BillDate:      billDate,
		WarehouseID:   req.WarehouseID,
		ReasonCode:    strings.TrimSpace(req.ReasonCode),
		DeptID:        req.DeptID,
		HandlerID:     req.HandlerID,
		DocStatus:     normalizeDocStatus(req.DocStatus),
		PostSeq:       0,
		TotalQty:      totalQty,
		TotalAmount:   decimal.Zero,
		SourceChannel: normalizeSourceChannel(req.SourceChannel),
		Remark:        strings.TrimSpace(req.Remark),
		Version:       1,
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Create(&doc).Error; err != nil {
			return httpx.Internal("创建其他出库单失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("创建其他出库明细失败", err)
		}
		if s.bill != nil {
			links := make([]billapi.LinkInput, 0)
			for _, it := range items {
				if it.SrcType != "" && it.SrcID != nil && *it.SrcID != uuid.Nil && it.SrcLineID != nil && *it.SrcLineID != uuid.Nil {
					links = append(links, billapi.LinkInput{
						SrcType:   it.SrcType,
						SrcID:     *it.SrcID,
						SrcLineID: *it.SrcLineID,
						TgtLineID: it.ID,
						ItemID:    it.ItemID,
						Qty:       it.Qty,
						RuleCode:  "inv_req_to_other_out",
					})
				}
			}
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.InvOtherOut, doc.ID, doc.DocStatus, links); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvOtherOut, doc.ID, doc.BillNo, docstate.ActionSave, "", doc.DocStatus, "")
	return s.GetOtherOut(ctx, doc.ID)
}

func (s *Service) UpdateOtherOut(ctx context.Context, id uuid.UUID, req SaveOtherOutReq) (*OtherOutDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("其他出库单明细不能为空")
	}
	uid := currentUserID(ctx)
	now := time.Now()

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherOut
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他出库单不存在")
			}
			return httpx.Internal("查询其他出库单失败", err)
		}
		if !docstate.CanEdit(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许修改")
		}
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = doc.BillDate
		}
		totalQty := decimal.Zero
		items := make([]model.InvOtherOutItem, 0, len(req.Items))
		for i, it := range req.Items {
			if it.Qty.LessThanOrEqual(decimal.Zero) {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行数量必须大于 0", i+1))
			}
			totalQty = totalQty.Add(it.Qty)
			linePoolID, lineSnCnt, sErr := s.SyncSerialPool(txCtx, it.SerialPoolID, it.SerialNos)
			if sErr != nil {
				return sErr
			}
			items = append(items, model.InvOtherOutItem{
				ID:           pgdb.NewID(),
				OtherOutID:   id,
				LineNo:       i + 1,
				ItemID:       it.ItemID,
				LocationID:   it.LocationID,
				BatchID:      it.BatchID,
				BatchNo:      strings.TrimSpace(it.BatchNo),
				StockStatus:  NormalizeStockStatus(it.StockStatus),
				Qty:          it.Qty,
				UnitCost:     decimal.Zero,
				Amount:       decimal.Zero,
				SerialPoolID: linePoolID,
				SerialCount:  lineSnCnt,
				SrcType:      strings.TrimSpace(it.SrcType),
				SrcID:        it.SrcID,
				SrcLineID:    it.SrcLineID,
				Remark:       strings.TrimSpace(it.Remark),
			})
		}
		if err := db.Where("other_out_id = ?", id).Delete(&model.InvOtherOutItem{}).Error; err != nil {
			return httpx.Internal("清理其他出库明细失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("更新其他出库明细失败", err)
		}
		nextStatus := doc.DocStatus
		if strings.TrimSpace(req.DocStatus) != "" {
			nextStatus = normalizeDocStatus(req.DocStatus)
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.InvOtherOut, id); err != nil {
				return err
			}
			links := make([]billapi.LinkInput, 0)
			for _, it := range items {
				if it.SrcType != "" && it.SrcID != nil && *it.SrcID != uuid.Nil && it.SrcLineID != nil && *it.SrcLineID != uuid.Nil {
					links = append(links, billapi.LinkInput{
						SrcType:   it.SrcType,
						SrcID:     *it.SrcID,
						SrcLineID: *it.SrcLineID,
						TgtLineID: it.ID,
						ItemID:    it.ItemID,
						Qty:       it.Qty,
						RuleCode:  "inv_req_to_other_out",
					})
				}
			}
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.InvOtherOut, id, nextStatus, links); err != nil {
					return err
				}
			}
		}
		return db.Model(&doc).Updates(map[string]any{
			"bill_date":    billDate,
			"warehouse_id": req.WarehouseID,
			"reason_code":  strings.TrimSpace(req.ReasonCode),
			"dept_id":      req.DeptID,
			"handler_id":   req.HandlerID,
			"doc_status":   nextStatus,
			"total_qty":    totalQty,
			"remark":       strings.TrimSpace(req.Remark),
			"version":      gorm.Expr("version + 1"),
			"updated_by":   uid,
			"updated_at":   now,
		}).Error
	}); err != nil {
		return nil, err
	}
	return s.GetOtherOut(ctx, id)
}

func (s *Service) DeleteOtherOut(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherOut
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他出库单不存在")
			}
			return httpx.Internal("查询其他出库单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if !docstate.CanDelete(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许删除")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.InvOtherOut, id); err != nil {
				return err
			}
		}
		return db.Delete(&doc).Error
	})
}

func (s *Service) AuditOtherOut(ctx context.Context, id uuid.UUID) (*OtherOutDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo, fromSt string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherOut
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他出库单不存在")
			}
			return httpx.Internal("查询其他出库单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if doc.DocStatus != docstate.Draft && doc.DocStatus != docstate.Pending {
			return httpx.Conflict("只有草稿或待审状态的其他出库单允许审核")
		}
		var items []model.InvOtherOutItem
		if err := db.Where("other_out_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
			return httpx.Internal("查询其他出库明细失败", err)
		}
		if len(items) == 0 {
			return httpx.BadRequest("其他出库单明细不能为空")
		}
		nextSeq := doc.PostSeq + 1
		lines := make([]invapi.PostLine, 0, len(items))
		for _, it := range items {
			lines = append(lines, invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionOut,
				WarehouseID: doc.WarehouseID,
				LocationID:  it.LocationID,
				ItemID:      it.ItemID,
				BatchID:     it.BatchID,
				BatchNo:     it.BatchNo,
				StockStatus: it.StockStatus,
				Qty:          it.Qty,
				SerialPoolID: uuidPtrVal(it.SerialPoolID),
				Remark:       it.Remark,
			})
		}
		ledgers, err := s.Post(txCtx, invapi.PostCmd{
			BillType: billtype.InvOtherOut,
			BillID:   doc.ID,
			BillNo:   doc.BillNo,
			BillDate: doc.BillDate,
			PostSeq:  nextSeq,
			Lines:    lines,
		})
		if err != nil {
			return err
		}
		// 回填移动加权出库成本（未税 + 税率/税额/含税同步回填）
		totalAmt := decimal.Zero
		totalTaxAmt := decimal.Zero
		totalAmtWT := decimal.Zero
		for _, l := range ledgers {
			totalAmt = totalAmt.Add(l.Amount)
			totalTaxAmt = totalTaxAmt.Add(l.TaxAmount)
			totalAmtWT = totalAmtWT.Add(l.AmountWithTax)
			if err := db.Model(&model.InvOtherOutItem{}).Where("id = ?", l.BillLineID).Updates(map[string]any{
				"unit_cost":          l.UnitCost,
				"amount":             l.Amount,
				"tax_rate":           l.TaxRate,
				"unit_cost_with_tax": l.UnitCostWithTax,
				"tax_amount":         l.TaxAmount,
				"amount_with_tax":    l.AmountWithTax,
				"batch_id":           l.BatchID,
			}).Error; err != nil {
				return httpx.Internal("回填出库明细成本失败", err)
			}
		}
		billNo = doc.BillNo
		fromSt = doc.DocStatus
		if err := db.Model(&doc).Updates(map[string]any{
			"doc_status":            docstate.Approved,
			"post_seq":              nextSeq,
			"total_amount":          money.RoundAmount(totalAmt),
			"total_tax_amount":      money.RoundAmount(totalTaxAmt),
			"total_amount_with_tax": money.RoundAmount(totalAmtWT),
			"approved_by":           uid,
			"approved_at":  now,
			"version":      gorm.Expr("version + 1"),
			"updated_by":   uid,
			"updated_at":   now,
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.InvOtherOut, doc.ID, docstate.Approved); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvOtherOut, id, billNo, docstate.ActionAudit, fromSt, docstate.Approved, "")
	return s.GetOtherOut(ctx, id)
}

func (s *Service) UnauditOtherOut(ctx context.Context, id uuid.UUID) (*OtherOutDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvOtherOut
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("其他出库单不存在")
			}
			return httpx.Internal("查询其他出库单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if doc.DocStatus != docstate.Approved {
			return httpx.Conflict("只有已审核的其他出库单允许反审核")
		}
		if _, err := s.Reverse(txCtx, billtype.InvOtherOut, doc.ID, doc.PostSeq); err != nil {
			return err
		}
		billNo = doc.BillNo
		if err := db.Model(&doc).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
			"version":     gorm.Expr("version + 1"),
			"updated_by":  uid,
			"updated_at":  now,
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.InvOtherOut, doc.ID, docstate.Draft); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvOtherOut, id, billNo, docstate.ActionUnaudit, docstate.Approved, docstate.Draft, "")
	return s.GetOtherOut(ctx, id)
}
