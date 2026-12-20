package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

// --- 期初库存单 DTO ---

type InitItemReq struct {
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

type SaveInitReq struct {
	BillDate      time.Time     `json:"billDate"`
	WarehouseID   uuid.UUID     `json:"warehouseId" binding:"required"`
	TaxIncluded   bool          `json:"taxIncluded"`
	DocStatus     string        `json:"docStatus"` // draft | pending
	SourceChannel string        `json:"sourceChannel"`
	Remark        string        `json:"remark"`
	Items         []InitItemReq `json:"items" binding:"required,min=1"`
}

type InitDetailResp struct {
	model.InvInit
	auditmeta.Names
	WhName string              `json:"whName,omitempty"`
	Items  []model.InvInitItem `json:"items"`
}

// ============================================================================
// 期初库存单 Service
// ============================================================================

func (s *Service) ListInits(ctx context.Context, q DocListQuery) ([]model.InvInit, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvInit{})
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
		return nil, 0, httpx.Internal("统计期初库存单失败", err)
	}
	var rows []model.InvInit
	if err := db.Order("bill_date DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询期初库存单失败", err)
	}
	mask.Apply(ctx, &rows)
	return rows, total, nil
}

func (s *Service) GetInit(ctx context.Context, id uuid.UUID) (*InitDetailResp, error) {
	var doc model.InvInit
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("期初库存单不存在")
		}
		return nil, httpx.Internal("查询期初库存单失败", err)
	}
	if err := s.checkWarehousePerm(ctx, doc.WarehouseID); err != nil {
		return nil, err
	}
	var items []model.InvInitItem
	if err := pgdb.DB(ctx).Where("init_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, httpx.Internal("查询期初库存明细失败", err)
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
		} else if len(items[i].SerialNos) > 0 {
			items[i].SerialCount = len(items[i].SerialNos)
			items[i].SerialPreview = previewOfSlice([]string(items[i].SerialNos))
		}
	}
	resp := &InitDetailResp{
		InvInit: doc,
		Names:   auditmeta.ResolveNames(ctx, nil, doc.CreatedBy, doc.UpdatedBy, doc.ApprovedBy),
		Items:   items,
	}
	if s.mdm != nil {
		if wh, err := s.mdm.GetWarehouse(ctx, doc.WarehouseID); err == nil && wh != nil {
			resp.WhName = wh.WhName
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) CreateInit(ctx context.Context, req SaveInitReq) (*InitDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("期初库存单明细不能为空")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	billNo, err := s.nextBillNo(ctx, billtype.InvInit, "INI")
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
	items := make([]model.InvInitItem, 0, len(req.Items))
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
		lineSns, linePoolID, lineSnCnt := resolveLineSerialInput(it.SerialPoolID, it.SerialNos)
		items = append(items, model.InvInitItem{
			ID:              pgdb.NewID(),
			InitID:          docID,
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
			SerialNos:       lineSns,
			SerialPoolID:    linePoolID,
			SerialCount:     lineSnCnt,
			Remark:          strings.TrimSpace(it.Remark),
		})
	}
	{
		var poolIDs []uuid.UUID
		for _, it := range items {
			if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
				poolIDs = append(poolIDs, *it.SerialPoolID)
			}
		}
		if len(poolIDs) > 0 {
			sums, sErr := s.GetSerialPoolSummaries(ctx, poolIDs)
			if sErr != nil {
				return nil, sErr
			}
			for i := range items {
				if items[i].SerialPoolID != nil {
					items[i].SerialCount = sums[*items[i].SerialPoolID].Count
				}
			}
		}
	}

	doc := model.InvInit{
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
			return httpx.Internal("创建期初库存单失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("创建期初库存明细失败", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvInit, doc.ID, doc.BillNo, docstate.ActionSave, "", doc.DocStatus, "")
	return s.GetInit(ctx, doc.ID)
}

func (s *Service) UpdateInit(ctx context.Context, id uuid.UUID, req SaveInitReq) (*InitDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("期初库存单明细不能为空")
	}
	uid := currentUserID(ctx)
	now := time.Now()

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvInit
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("期初库存单不存在")
			}
			return httpx.Internal("查询期初库存单失败", err)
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
		items := make([]model.InvInitItem, 0, len(req.Items))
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
			lineSns, linePoolID, lineSnCnt := resolveLineSerialInput(it.SerialPoolID, it.SerialNos)
			items = append(items, model.InvInitItem{
				ID:              pgdb.NewID(),
				InitID:          id,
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
				SerialNos:       lineSns,
				SerialPoolID:    linePoolID,
				SerialCount:     lineSnCnt,
				Remark:          strings.TrimSpace(it.Remark),
			})
		}
		{
			var poolIDs []uuid.UUID
			for _, it := range items {
				if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
					poolIDs = append(poolIDs, *it.SerialPoolID)
				}
			}
			if len(poolIDs) > 0 {
				sums, sErr := s.GetSerialPoolSummaries(txCtx, poolIDs)
				if sErr != nil {
					return sErr
				}
				for i := range items {
					if items[i].SerialPoolID != nil {
						items[i].SerialCount = sums[*items[i].SerialPoolID].Count
					}
				}
			}
		}
		if err := db.Where("init_id = ?", id).Delete(&model.InvInitItem{}).Error; err != nil {
			return httpx.Internal("清理期初库存明细失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("更新期初库存明细失败", err)
		}
		nextStatus := doc.DocStatus
		if strings.TrimSpace(req.DocStatus) != "" {
			nextStatus = normalizeDocStatus(req.DocStatus)
		}
		if err := db.Model(&doc).Updates(map[string]any{
			"bill_date":    billDate,
			"warehouse_id": req.WarehouseID,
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
		}).Error; err != nil {
			return httpx.Internal("更新期初库存单失败", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetInit(ctx, id)
}

func (s *Service) DeleteInit(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvInit
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("期初库存单不存在")
			}
			return httpx.Internal("查询期初库存单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if !docstate.CanDelete(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许删除")
		}
		if err := db.Delete(&doc).Error; err != nil {
			return httpx.Internal("删除期初库存单失败", err)
		}
		return nil
	})
}

func (s *Service) AuditInit(ctx context.Context, id uuid.UUID) (*InitDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo, fromSt string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvInit
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("期初库存单不存在")
			}
			return httpx.Internal("查询期初库存单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if doc.DocStatus != docstate.Draft && doc.DocStatus != docstate.Pending {
			return httpx.Conflict("只有草稿或待审状态的期初库存单允许审核")
		}
		var items []model.InvInitItem
		if err := db.Where("init_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
			return httpx.Internal("查询期初库存明细失败", err)
		}
		if len(items) == 0 {
			return httpx.BadRequest("期初库存单明细不能为空")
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
				SerialNos:       []string(it.SerialNos),
				SerialPoolID:    uuidPtrVal(it.SerialPoolID),
				Remark:      it.Remark,
			})
		}
		if _, err := s.Post(txCtx, invapi.PostCmd{
			BillType: billtype.InvInit,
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
	s.logDocAction(ctx, billtype.InvInit, id, billNo, docstate.ActionAudit, fromSt, docstate.Approved, "")
	return s.GetInit(ctx, id)
}

func (s *Service) UnauditInit(ctx context.Context, id uuid.UUID) (*InitDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvInit
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("期初库存单不存在")
			}
			return httpx.Internal("查询期初库存单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.WarehouseID); err != nil {
			return err
		}
		if doc.DocStatus != docstate.Approved {
			return httpx.Conflict("只有已审核的期初库存单允许反审核")
		}
		if _, err := s.Reverse(txCtx, billtype.InvInit, doc.ID, doc.PostSeq); err != nil {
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
	s.logDocAction(ctx, billtype.InvInit, id, billNo, docstate.ActionUnaudit, docstate.Approved, docstate.Draft, "")
	return s.GetInit(ctx, id)
}
