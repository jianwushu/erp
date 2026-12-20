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

// --- 调拨单 DTO ---

type TransferItemReq struct {
	ItemID         uuid.UUID       `json:"itemId" binding:"required"`
	FromLocationID uuid.UUID       `json:"fromLocationId"`
	ToLocationID   uuid.UUID       `json:"toLocationId"`
	BatchID        uuid.UUID       `json:"batchId"`
	BatchNo        string          `json:"batchNo"`
	StockStatus    string          `json:"stockStatus"`
	Qty            decimal.Decimal `json:"qty"`
	SerialNos      []string        `json:"serialNos"`
	SerialPoolID   *uuid.UUID      `json:"serialPoolId"`
	Remark         string          `json:"remark"`
}

type SaveTransferReq struct {
	BillDate      time.Time         `json:"billDate"`
	FromWhID      uuid.UUID         `json:"fromWhId" binding:"required"`
	ToWhID        uuid.UUID         `json:"toWhId" binding:"required"`
	TransferMode  string            `json:"transferMode"` // one_step | two_step
	DocStatus     string            `json:"docStatus"`
	SourceChannel string            `json:"sourceChannel"`
	Remark        string            `json:"remark"`
	Items         []TransferItemReq `json:"items" binding:"required,min=1"`
}

type TransferDetailResp struct {
	model.InvTransfer
	auditmeta.Names
	FromWhName string                  `json:"fromWhName,omitempty"`
	ToWhName   string                  `json:"toWhName,omitempty"`
	Items      []model.InvTransferItem `json:"items"`
}

// ============================================================================
// 调拨单 Service（支持 one_step 一步调拨 & two_step 两步在途调拨）
// ============================================================================

func (s *Service) ListTransfers(ctx context.Context, q DocListQuery) ([]model.InvTransfer, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvTransfer{})
	if s.mdm != nil {
		scope, err := s.mdm.UserWarehouses(ctx)
		if err != nil {
			return nil, 0, err
		}
		if !scope.All {
			if len(scope.WarehouseIDs) == 0 {
				return []model.InvTransfer{}, 0, nil
			}
			db = db.Where("(from_wh_id IN ? OR to_wh_id IN ?)", scope.WarehouseIDs, scope.WarehouseIDs)
		}
	}
	if q.FromWhID != nil {
		db = db.Where("from_wh_id = ?", *q.FromWhID)
	}
	if q.ToWhID != nil {
		db = db.Where("to_wh_id = ?", *q.ToWhID)
	}
	if q.WarehouseID != nil {
		db = db.Where("(from_wh_id = ? OR to_wh_id = ?)", *q.WarehouseID, *q.WarehouseID)
	}
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.InStatus != "" {
		db = db.Where("in_status = ?", q.InStatus)
	}
	if q.DateFrom != nil {
		db = db.Where("bill_date >= ?", *q.DateFrom)
	}
	if q.DateTo != nil {
		db = db.Where("bill_date <= ?", *q.DateTo)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计调拨单失败", err)
	}
	var rows []model.InvTransfer
	if err := db.Order("bill_date DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询调拨单失败", err)
	}
	mask.Apply(ctx, &rows)
	return rows, total, nil
}

func (s *Service) GetTransfer(ctx context.Context, id uuid.UUID) (*TransferDetailResp, error) {
	var doc model.InvTransfer
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("调拨单不存在")
		}
		return nil, httpx.Internal("查询调拨单失败", err)
	}
	if s.mdm != nil {
		scope, err := s.mdm.UserWarehouses(ctx)
		if err != nil {
			return nil, err
		}
		if !scope.All {
			allowed := false
			for _, wid := range scope.WarehouseIDs {
				if wid == doc.FromWhID || wid == doc.ToWhID {
					allowed = true
					break
				}
			}
			if !allowed {
				return nil, httpx.Forbidden("当前用户无权查看该调拨单")
			}
		}
	}
	var items []model.InvTransferItem
	if err := pgdb.DB(ctx).Where("transfer_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, httpx.Internal("查询调拨明细失败", err)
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
	resp := &TransferDetailResp{
		InvTransfer: doc,
		Names:       auditmeta.ResolveNames(ctx, nil, doc.CreatedBy, doc.UpdatedBy, doc.ApprovedBy),
		Items:       items,
	}
	if s.mdm != nil {
		if whMap, err := s.mdm.GetWarehouses(ctx, []uuid.UUID{doc.FromWhID, doc.ToWhID}); err == nil {
			resp.FromWhName = whMap[doc.FromWhID].WhName
			resp.ToWhName = whMap[doc.ToWhID].WhName
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func normalizeTransferMode(mode string) string {
	if strings.TrimSpace(mode) == model.TransferModeTwoStep {
		return model.TransferModeTwoStep
	}
	return model.TransferModeOneStep
}

func (s *Service) CreateTransfer(ctx context.Context, req SaveTransferReq) (*TransferDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.FromWhID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("调拨单明细不能为空")
	}
	if req.FromWhID == req.ToWhID {
		for i, it := range req.Items {
			if it.FromLocationID == uuid.Nil || it.ToLocationID == uuid.Nil || it.FromLocationID == it.ToLocationID {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行同仓移库必须指定不同的调出库位与调入库位", i+1))
			}
		}
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	billNo, err := s.nextBillNo(ctx, billtype.InvTransfer, "TRF")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	now := time.Now()
	docID := pgdb.NewID()

	totalQty := decimal.Zero
	items := make([]model.InvTransferItem, 0, len(req.Items))
	for i, it := range req.Items {
		if it.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行数量必须大于 0", i+1))
		}
		totalQty = totalQty.Add(it.Qty)
		lineSns, linePoolID, lineSnCnt := resolveLineSerialInput(it.SerialPoolID, it.SerialNos)
		items = append(items, model.InvTransferItem{
			ID:             pgdb.NewID(),
			TransferID:     docID,
			LineNo:         i + 1,
			ItemID:         it.ItemID,
			FromLocationID: it.FromLocationID,
			ToLocationID:   it.ToLocationID,
			BatchID:        it.BatchID,
			BatchNo:        strings.TrimSpace(it.BatchNo),
			StockStatus:    NormalizeStockStatus(it.StockStatus),
			Qty:            it.Qty,
			UnitCost:       decimal.Zero,
			Amount:         decimal.Zero,
			SerialNos:      lineSns,
			SerialPoolID:   linePoolID,
			SerialCount:    lineSnCnt,
			Remark:         strings.TrimSpace(it.Remark),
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

	doc := model.InvTransfer{
		BaseModel: pgdb.BaseModel{
			ID:        docID,
			CreatedBy: uid,
			UpdatedBy: uid,
			CreatedAt: now,
			UpdatedAt: now,
		},
		BillNo:        billNo,
		BillDate:      billDate,
		FromWhID:      req.FromWhID,
		ToWhID:        req.ToWhID,
		TransferMode:  normalizeTransferMode(req.TransferMode),
		InStatus:      model.TransferInStatusNone,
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
			return httpx.Internal("创建调拨单失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("创建调拨明细失败", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvTransfer, doc.ID, doc.BillNo, docstate.ActionSave, "", doc.DocStatus, "")
	return s.GetTransfer(ctx, doc.ID)
}

func (s *Service) UpdateTransfer(ctx context.Context, id uuid.UUID, req SaveTransferReq) (*TransferDetailResp, error) {
	if err := s.checkWarehousePerm(ctx, req.FromWhID); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("调拨单明细不能为空")
	}
	if req.FromWhID == req.ToWhID {
		for i, it := range req.Items {
			if it.FromLocationID == uuid.Nil || it.ToLocationID == uuid.Nil || it.FromLocationID == it.ToLocationID {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行同仓移库必须指定不同的调出库位与调入库位", i+1))
			}
		}
	}
	uid := currentUserID(ctx)
	now := time.Now()

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvTransfer
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("调拨单不存在")
			}
			return httpx.Internal("查询调拨单失败", err)
		}
		if !docstate.CanEdit(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许修改")
		}
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = doc.BillDate
		}
		totalQty := decimal.Zero
		items := make([]model.InvTransferItem, 0, len(req.Items))
		for i, it := range req.Items {
			if it.Qty.LessThanOrEqual(decimal.Zero) {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行数量必须大于 0", i+1))
			}
			totalQty = totalQty.Add(it.Qty)
			lineSns, linePoolID, lineSnCnt := resolveLineSerialInput(it.SerialPoolID, it.SerialNos)
			items = append(items, model.InvTransferItem{
				ID:             pgdb.NewID(),
				TransferID:     id,
				LineNo:         i + 1,
				ItemID:         it.ItemID,
				FromLocationID: it.FromLocationID,
				ToLocationID:   it.ToLocationID,
				BatchID:        it.BatchID,
				BatchNo:        strings.TrimSpace(it.BatchNo),
				StockStatus:    NormalizeStockStatus(it.StockStatus),
				Qty:            it.Qty,
				UnitCost:       decimal.Zero,
				Amount:         decimal.Zero,
				SerialNos:      lineSns,
				SerialPoolID:   linePoolID,
				SerialCount:    lineSnCnt,
				Remark:         strings.TrimSpace(it.Remark),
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
		if err := db.Where("transfer_id = ?", id).Delete(&model.InvTransferItem{}).Error; err != nil {
			return httpx.Internal("清理调拨明细失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("更新调拨明细失败", err)
		}
		nextStatus := doc.DocStatus
		if strings.TrimSpace(req.DocStatus) != "" {
			nextStatus = normalizeDocStatus(req.DocStatus)
		}
		return db.Model(&doc).Updates(map[string]any{
			"bill_date":     billDate,
			"from_wh_id":    req.FromWhID,
			"to_wh_id":      req.ToWhID,
			"transfer_mode": normalizeTransferMode(req.TransferMode),
			"doc_status":    nextStatus,
			"total_qty":     totalQty,
			"remark":        strings.TrimSpace(req.Remark),
			"version":       gorm.Expr("version + 1"),
			"updated_by":    uid,
			"updated_at":    now,
		}).Error
	}); err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, id)
}

func (s *Service) DeleteTransfer(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvTransfer
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("调拨单不存在")
			}
			return httpx.Internal("查询调拨单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, doc.FromWhID); err != nil {
			return err
		}
		if !docstate.CanDelete(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许删除")
		}
		return db.Delete(&doc).Error
	})
}

func (s *Service) AuditTransfer(ctx context.Context, id uuid.UUID) (*TransferDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo, fromSt string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvTransfer
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("调拨单不存在")
			}
			return httpx.Internal("查询调拨单失败", err)
		}
		if doc.DocStatus != docstate.Draft && doc.DocStatus != docstate.Pending {
			return httpx.Conflict("只有草稿或待审状态的调拨单允许审核")
		}
		var items []model.InvTransferItem
		if err := db.Where("transfer_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
			return httpx.Internal("查询调拨明细失败", err)
		}
		if len(items) == 0 {
			return httpx.BadRequest("调拨单明细不能为空")
		}

		// 1. 源仓出库过账（自动计算移动加权均价）
		outSeq := maxInt(doc.PostSeq, doc.ReceivePostSeq) + 1
		outLines := make([]invapi.PostLine, 0, len(items))
		itemMap := make(map[uuid.UUID]model.InvTransferItem, len(items))
		for _, it := range items {
			itemMap[it.ID] = it
			outLines = append(outLines, invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionOut,
				WarehouseID: doc.FromWhID,
				LocationID:  it.FromLocationID,
				ItemID:      it.ItemID,
				BatchID:     it.BatchID,
				BatchNo:     it.BatchNo,
				StockStatus:  it.StockStatus,
				Qty:          it.Qty,
				SerialNos:    []string(it.SerialNos),
				SerialPoolID: uuidPtrVal(it.SerialPoolID),
				Remark:       it.Remark,
			})
		}
		outLedgers, err := s.Post(txCtx, invapi.PostCmd{
			BillType: billtype.InvTransfer,
			BillID:   doc.ID,
			BillNo:   doc.BillNo,
			BillDate: doc.BillDate,
			PostSeq:  outSeq,
			Lines:    outLines,
		})
		if err != nil {
			return err
		}

		totalAmt := decimal.Zero
		totalTaxAmt := decimal.Zero
		totalAmtWT := decimal.Zero
		for _, l := range outLedgers {
			totalAmt = totalAmt.Add(l.Amount)
			totalTaxAmt = totalTaxAmt.Add(l.TaxAmount)
			totalAmtWT = totalAmtWT.Add(l.AmountWithTax)
			if err := db.Model(&model.InvTransferItem{}).Where("id = ?", l.BillLineID).Updates(map[string]any{
				"unit_cost":          l.UnitCost,
				"amount":             l.Amount,
				"tax_rate":           l.TaxRate,
				"unit_cost_with_tax": l.UnitCostWithTax,
				"tax_amount":         l.TaxAmount,
				"amount_with_tax":    l.AmountWithTax,
				"batch_id":           l.BatchID,
			}).Error; err != nil {
				return httpx.Internal("回填调拨出库成本失败", err)
			}
		}

		updates := map[string]any{
			"doc_status":            docstate.Approved,
			"post_seq":              outSeq,
			"total_amount":          money.RoundAmount(totalAmt),
			"total_tax_amount":      money.RoundAmount(totalTaxAmt),
			"total_amount_with_tax": money.RoundAmount(totalAmtWT),
			"approved_by":           uid,
			"approved_at":  now,
			"version":      gorm.Expr("version + 1"),
			"updated_by":   uid,
			"updated_at":   now,
		}

		if doc.TransferMode == model.TransferModeTwoStep {
			// 两步调拨：增加目标仓在途量，状态置 in_transit
			deltas := make([]inTransitDelta, 0, len(outLedgers))
			for _, l := range outLedgers {
				it := itemMap[l.BillLineID]
				deltas = append(deltas, inTransitDelta{
					Dim: invapi.DimKey{
						WarehouseID: doc.ToWhID,
						LocationID:  it.ToLocationID,
						ItemID:      it.ItemID,
						BatchID:     l.BatchID,
						StockStatus: it.StockStatus,
					},
					Delta: l.Qty,
				})
			}
			if err := s.adjustInTransit(txCtx, deltas); err != nil {
				return err
			}
			updates["in_status"] = model.TransferInStatusInTransit
		} else {
			// 一步调拨：同事务按调出均价/金额原子入目标仓
			inSeq := outSeq + 1
			inLines := make([]invapi.PostLine, 0, len(outLedgers))
			for _, l := range outLedgers {
				it := itemMap[l.BillLineID]
				inLines = append(inLines, invapi.PostLine{
					BillLineID:  it.ID,
					Direction:   invapi.DirectionIn,
					WarehouseID: doc.ToWhID,
					LocationID:  it.ToLocationID,
					ItemID:      it.ItemID,
					BatchID:     l.BatchID,
					BatchNo:     it.BatchNo,
					StockStatus: it.StockStatus,
					Qty:         l.Qty,
					UnitCost:        l.UnitCost,
					Amount:          l.Amount,
					TaxRate:         l.TaxRate,
					UnitCostWithTax: l.UnitCostWithTax,
					TaxAmount:       l.TaxAmount,
					AmountWithTax:   l.AmountWithTax,
					SerialNos:       []string(it.SerialNos),
					SerialPoolID:    uuidPtrVal(it.SerialPoolID),
					Remark:      it.Remark,
				})
			}
			if _, err := s.Post(txCtx, invapi.PostCmd{
				BillType: billtype.InvTransfer,
				BillID:   doc.ID,
				BillNo:   doc.BillNo,
				BillDate: doc.BillDate,
				PostSeq:  inSeq,
				Lines:    inLines,
			}); err != nil {
				return err
			}
			updates["receive_post_seq"] = inSeq
			updates["in_status"] = model.TransferInStatusReceived
			updates["received_by"] = uid
			updates["received_at"] = now
		}

		billNo = doc.BillNo
		fromSt = doc.DocStatus
		return db.Model(&doc).Updates(updates).Error
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvTransfer, id, billNo, docstate.ActionAudit, fromSt, docstate.Approved, "")
	return s.GetTransfer(ctx, id)
}

func (s *Service) ReceiveTransfer(ctx context.Context, id uuid.UUID) (*TransferDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvTransfer
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("调拨单不存在")
			}
			return httpx.Internal("查询调拨单失败", err)
		}
		if doc.TransferMode != model.TransferModeTwoStep || doc.DocStatus != docstate.Approved || doc.InStatus != model.TransferInStatusInTransit {
			return httpx.Conflict("只有已审核且在途中的两步调拨单允许调入确认")
		}
		var items []model.InvTransferItem
		if err := db.Where("transfer_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
			return httpx.Internal("查询调拨明细失败", err)
		}

		inSeq := maxInt(doc.PostSeq, doc.ReceivePostSeq) + 1
		inLines := make([]invapi.PostLine, 0, len(items))
		deltas := make([]inTransitDelta, 0, len(items))
		for _, it := range items {
			inLines = append(inLines, invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionIn,
				WarehouseID: doc.ToWhID,
				LocationID:  it.ToLocationID,
				ItemID:      it.ItemID,
				BatchID:     it.BatchID,
				BatchNo:     it.BatchNo,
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
			deltas = append(deltas, inTransitDelta{
				Dim: invapi.DimKey{
					WarehouseID: doc.ToWhID,
					LocationID:  it.ToLocationID,
					ItemID:      it.ItemID,
					BatchID:     it.BatchID,
					StockStatus: it.StockStatus,
				},
				Delta: it.Qty.Neg(),
			})
		}

		if _, err := s.Post(txCtx, invapi.PostCmd{
			BillType: billtype.InvTransfer,
			BillID:   doc.ID,
			BillNo:   doc.BillNo,
			BillDate: now,
			PostSeq:  inSeq,
			Lines:    inLines,
		}); err != nil {
			return err
		}
		if err := s.adjustInTransit(txCtx, deltas); err != nil {
			return err
		}

		billNo = doc.BillNo
		return db.Model(&doc).Updates(map[string]any{
			"receive_post_seq": inSeq,
			"in_status":        model.TransferInStatusReceived,
			"received_by":      uid,
			"received_at":      now,
			"version":          gorm.Expr("version + 1"),
			"updated_by":       uid,
			"updated_at":       now,
		}).Error
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvTransfer, id, billNo, "receive", model.TransferInStatusInTransit, model.TransferInStatusReceived, "")
	return s.GetTransfer(ctx, id)
}

func (s *Service) UnauditTransfer(ctx context.Context, id uuid.UUID) (*TransferDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var doc model.InvTransfer
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&doc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("调拨单不存在")
			}
			return httpx.Internal("查询调拨单失败", err)
		}
		if doc.DocStatus != docstate.Approved {
			return httpx.Conflict("只有已审核的调拨单允许反审核")
		}

		// 若已入目标仓，先冲销调入流水；若在途，扣减目标仓在途量
		if doc.InStatus == model.TransferInStatusReceived && doc.ReceivePostSeq > 0 {
			if _, err := s.Reverse(txCtx, billtype.InvTransfer, doc.ID, doc.ReceivePostSeq); err != nil {
				return err
			}
		} else if doc.InStatus == model.TransferInStatusInTransit {
			var items []model.InvTransferItem
			if err := db.Where("transfer_id = ?", id).Find(&items).Error; err != nil {
				return httpx.Internal("查询调拨明细失败", err)
			}
			deltas := make([]inTransitDelta, 0, len(items))
			for _, it := range items {
				deltas = append(deltas, inTransitDelta{
					Dim: invapi.DimKey{
						WarehouseID: doc.ToWhID,
						LocationID:  it.ToLocationID,
						ItemID:      it.ItemID,
						BatchID:     it.BatchID,
						StockStatus: it.StockStatus,
					},
					Delta: it.Qty.Neg(),
				})
			}
			if err := s.adjustInTransit(txCtx, deltas); err != nil {
				return err
			}
		}

		// 再冲销源仓调出流水
		if _, err := s.Reverse(txCtx, billtype.InvTransfer, doc.ID, doc.PostSeq); err != nil {
			return err
		}

		billNo = doc.BillNo
		return db.Model(&doc).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"in_status":   model.TransferInStatusNone,
			"approved_by": nil,
			"approved_at": nil,
			"received_by": nil,
			"received_at": nil,
			"version":     gorm.Expr("version + 1"),
			"updated_by":  uid,
			"updated_at":  now,
		}).Error
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvTransfer, id, billNo, docstate.ActionUnaudit, docstate.Approved, docstate.Draft, "")
	return s.GetTransfer(ctx, id)
}
