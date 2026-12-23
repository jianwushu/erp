package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/scm/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 采购退料单（pur_return）+ inv.Post(out) + 反写 GRN & PO
// ============================================================================

type ReturnQuery struct {
	BillNo      string
	SupplierID  *uuid.UUID
	WarehouseID *uuid.UUID
	ReceiptID   *uuid.UUID
	DocStatus   string
	Status      string
	Page        int
	PageSize    int
}

type ReturnItemReq struct {
	ReceiptID     *uuid.UUID      `json:"receiptId"`
	ReceiptItemID *uuid.UUID      `json:"receiptItemId"`
	PoID          *uuid.UUID      `json:"poId"`
	PoItemID      *uuid.UUID      `json:"poItemId"`
	ItemID        uuid.UUID       `json:"itemId" binding:"required"`
	UnitID        uuid.UUID       `json:"unitId"`
	Qty           decimal.Decimal `json:"qty"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	LocationID    *uuid.UUID      `json:"locationId"`
	BatchNo       string          `json:"batchNo"`
	SerialNos     []string        `json:"serialNos"`
	SerialPoolID  *uuid.UUID      `json:"serialPoolId"`
	Price         decimal.Decimal `json:"price"`
	TaxRate       decimal.Decimal `json:"taxRate"`
	PriceWithTax  decimal.Decimal `json:"priceWithTax"`
	Remark        string          `json:"remark"`
}

type SaveReturnReq struct {
	BillDate       time.Time       `json:"billDate"`
	SupplierID     *uuid.UUID      `json:"supplierId"`
	WarehouseID    uuid.UUID       `json:"warehouseId"`
	ReceiptID      *uuid.UUID      `json:"receiptId"`
	OrderID        *uuid.UUID      `json:"orderId"`
	CurrencyCode   string          `json:"currencyCode"`
	ExchangeRate   decimal.Decimal `json:"exchangeRate"`
	TaxIncluded    *bool           `json:"taxIncluded"`
	ReturnReason   string          `json:"returnReason"`
	IsQualityIssue bool            `json:"isQualityIssue"`
	SourceChannel  string          `json:"sourceChannel"`
	Remark         string          `json:"remark"`
	Items          []ReturnItemReq `json:"items" binding:"required,min=1"`
}

type PushReceiptToReturnLineReq struct {
	ReceiptItemID uuid.UUID       `json:"receiptItemId" binding:"required"`
	Qty           decimal.Decimal `json:"qty"`
	SerialNos     []string        `json:"serialNos"`
	SerialPoolID  *uuid.UUID      `json:"serialPoolId"`
}

type PushReceiptToReturnReq struct {
	BillDate       time.Time                    `json:"billDate"`
	ReturnReason   string                       `json:"returnReason"`
	IsQualityIssue bool                         `json:"isQualityIssue"`
	Remark         string                       `json:"remark"`
	Lines          []PushReceiptToReturnLineReq `json:"lines"`
}

type ReturnItemView struct {
	ID                uuid.UUID        `json:"id"`
	ReturnID          uuid.UUID        `json:"returnId"`
	LineNo            int              `json:"lineNo"`
	ReceiptID         *uuid.UUID       `json:"receiptId,omitempty"`
	ReceiptItemID     *uuid.UUID       `json:"receiptItemId,omitempty"`
	PoID              *uuid.UUID       `json:"poId,omitempty"`
	PoItemID          *uuid.UUID       `json:"poItemId,omitempty"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	WarehouseID       uuid.UUID        `json:"warehouseId"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	LocationID        uuid.UUID        `json:"locationId"`
	BatchNo           string           `json:"batchNo,omitempty"`
	SerialNos         []string         `json:"serialNos,omitempty"`
	SerialPoolID      *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount       int              `json:"serialCount"`
	SerialPreview     []string         `json:"serialPreview,omitempty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	InvUnitCost       *decimal.Decimal `json:"invUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	InvAmount         *decimal.Decimal `json:"invAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark            string           `json:"remark"`
}

type ReturnView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	SupplierID         *uuid.UUID       `json:"supplierId,omitempty"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	WarehouseNames     []string         `json:"warehouseNames,omitempty"`
	ReceiptID          *uuid.UUID       `json:"receiptId,omitempty"`
	ReceiptBillNo      string           `json:"receiptBillNo,omitempty"`
	OrderID            *uuid.UUID       `json:"orderId,omitempty"`
	OrderBillNo        string           `json:"orderBillNo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	ReturnReason       string           `json:"returnReason"`
	IsQualityIssue     bool             `json:"isQualityIssue"`
	SourceChannel      string           `json:"sourceChannel"`
	DocStatus          string           `json:"docStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	PostSeq            int              `json:"postSeq"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount         *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
}

type ReturnDetailResp struct {
	ReturnView
	auditmeta.Names
	Items []ReturnItemView `json:"items"`
}

func (s *Service) toReturnView(r model.PurReturn, supMap map[uuid.UUID]mdmapi.PartnerInfo, whMap map[uuid.UUID]mdmapi.WarehouseInfo) ReturnView {
	proj := docstate.Project(billtype.PurReturn, docstate.Facts{
		DocStatus: r.DocStatus,
	})
	v := ReturnView{
		ID:                 r.ID,
		BillNo:             r.BillNo,
		BillDate:           r.BillDate,
		SupplierID:         r.SupplierID,
		WarehouseID:        r.WarehouseID,
		ReceiptID:          r.ReceiptID,
		OrderID:            r.OrderID,
		CurrencyCode:       r.CurrencyCode,
		ExchangeRate:       r.ExchangeRate,
		TaxIncluded:        r.TaxIncluded,
		ReturnReason:       r.ReturnReason,
		IsQualityIssue:     r.IsQualityIssue,
		SourceChannel:      r.SourceChannel,
		DocStatus:          r.DocStatus,
		Status:             string(proj.Status),
		StatusLabel:        proj.Label,
		StatusTag:          proj.Tag,
		PostSeq:            r.PostSeq,
		TotalQty:           r.TotalQty,
		TotalAmount:        decPtr(r.TotalAmount),
		TotalTaxAmount:     decPtr(r.TotalTaxAmount),
		TotalAmountWithTax: decPtr(r.TotalAmountWithTax),
		BaseAmount:         decPtr(r.BaseAmount),
		BaseAmountWithTax:  decPtr(r.BaseAmountWithTax),
		Remark:             r.Remark,
		Version:            r.Version,
		ApprovedAt:         r.ApprovedAt,
		CreatedAt:          r.CreatedAt,
		UpdatedAt:          r.UpdatedAt,
	}
	if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
		if sup, ok := supMap[*r.SupplierID]; ok {
			v.SupplierCode = sup.Code
			v.SupplierName = sup.Name
		}
	}
	if wh, ok := whMap[r.WarehouseID]; ok {
		v.WarehouseName = wh.WhName
	}
	return v
}

func (s *Service) ListReturns(ctx context.Context, q ReturnQuery) ([]ReturnView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurReturn{})
	if s.mdm != nil {
		var err error
		db, err = s.applyMultiWarehouseScope(ctx, db, "pur_return", "pur_return_item", "return_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.WarehouseID != nil && *q.WarehouseID != uuid.Nil {
		db = applyMultiWarehouseFilter(db, "pur_return", "pur_return_item", "return_id", *q.WarehouseID)
	}
	if q.ReceiptID != nil && *q.ReceiptID != uuid.Nil {
		db = db.Where("receipt_id = ?", *q.ReceiptID)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurReturn, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurReturn
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	returnIDs := make([]uuid.UUID, 0, len(rows))
	supplierIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	receiptIDs := make([]uuid.UUID, 0, len(rows))
	orderIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		returnIDs = append(returnIDs, r.ID)
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			supplierIDs = append(supplierIDs, *r.SupplierID)
		}
		whIDs = append(whIDs, r.WarehouseID)
		if r.ReceiptID != nil && *r.ReceiptID != uuid.Nil {
			receiptIDs = append(receiptIDs, *r.ReceiptID)
		}
		if r.OrderID != nil && *r.OrderID != uuid.Nil {
			orderIDs = append(orderIDs, *r.OrderID)
		}
	}
	docWhMap, err := loadDocWarehouseIDs(ctx, &model.PurReturnItem{}, "return_id", returnIDs)
	if err != nil {
		return nil, 0, err
	}
	for _, ids := range docWhMap {
		whIDs = append(whIDs, ids...)
	}
	supMap := s.prefetchSuppliers(ctx, supplierIDs)
	whMap := s.prefetchWarehouses(ctx, whIDs)
	receiptNoMap := make(map[uuid.UUID]string, len(receiptIDs))
	if len(receiptIDs) > 0 {
		var recs []struct {
			ID     uuid.UUID
			BillNo string
		}
		if err := pgdb.DB(ctx).Model(&model.PurReceipt{}).Select("id, bill_no").Where("id IN ?", receiptIDs).Find(&recs).Error; err == nil {
			for _, rec := range recs {
				receiptNoMap[rec.ID] = rec.BillNo
			}
		}
	}
	orderNoMap := make(map[uuid.UUID]string, len(orderIDs))
	if len(orderIDs) > 0 {
		var orders []struct {
			ID     uuid.UUID
			BillNo string
		}
		if err := pgdb.DB(ctx).Model(&model.PurOrder{}).Select("id, bill_no").Where("id IN ?", orderIDs).Find(&orders).Error; err == nil {
			for _, o := range orders {
				orderNoMap[o.ID] = o.BillNo
			}
		}
	}
	out := make([]ReturnView, 0, len(rows))
	for _, r := range rows {
		v := s.toReturnView(r, supMap, whMap)
		if names := collectWarehouseNames(docWhMap[r.ID], whMap); len(names) > 0 {
			v.WarehouseNames = names
			if v.WarehouseName == "" {
				v.WarehouseName = names[0]
			}
		}
		if r.ReceiptID != nil {
			v.ReceiptBillNo = receiptNoMap[*r.ReceiptID]
		}
		if r.OrderID != nil {
			v.OrderBillNo = orderNoMap[*r.OrderID]
		}
		out = append(out, v)
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetReturn(ctx context.Context, id uuid.UUID) (*ReturnDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurReturn
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurReturnItem
	if err := db.Where("return_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	permWhIDs := make([]uuid.UUID, 0, len(items)+1)
	permWhIDs = append(permWhIDs, head.WarehouseID)
	lineWhIDs := make([]uuid.UUID, 0, len(items))
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
		permWhIDs = append(permWhIDs, it.WarehouseID)
		lineWhIDs = append(lineWhIDs, it.WarehouseID)
	}
	if err := s.checkAnyWarehousePerm(ctx, permWhIDs...); err != nil {
		return nil, err
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	whMap := s.prefetchWarehouses(ctx, permWhIDs)

	var retSupIDs []uuid.UUID
	if head.SupplierID != nil && *head.SupplierID != uuid.Nil {
		retSupIDs = []uuid.UUID{*head.SupplierID}
	}
	resp := &ReturnDetailResp{
		ReturnView: s.toReturnView(head, s.prefetchSuppliers(ctx, retSupIDs), whMap),
		Names:      auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		Items:      make([]ReturnItemView, 0, len(items)),
	}
	if names := collectWarehouseNames(lineWhIDs, whMap); len(names) > 0 {
		resp.WarehouseNames = names
	}
	srcRecID := head.ReceiptID
	if srcRecID == nil {
		for _, it := range items {
			if it.ReceiptID != nil && *it.ReceiptID != uuid.Nil {
				srcRecID = it.ReceiptID
				break
			}
		}
	}
	if srcRecID != nil && *srcRecID != uuid.Nil {
		var rec struct{ BillNo string }
		if err := db.Model(&model.PurReceipt{}).Select("bill_no").Where("id = ?", *srcRecID).Take(&rec).Error; err == nil {
			resp.ReceiptID = srcRecID
			resp.ReceiptBillNo = rec.BillNo
		}
	}
	srcOrderID := head.OrderID
	if srcOrderID == nil {
		for _, it := range items {
			if it.PoID != nil && *it.PoID != uuid.Nil {
				srcOrderID = it.PoID
				break
			}
		}
	}
	if srcOrderID != nil && *srcOrderID != uuid.Nil {
		var po struct{ BillNo string }
		if err := db.Model(&model.PurOrder{}).Select("bill_no").Where("id = ?", *srcOrderID).Take(&po).Error; err == nil {
			resp.OrderID = srcOrderID
			resp.OrderBillNo = po.BillNo
		}
	}
	var poolIDs []uuid.UUID
	for _, it := range items {
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			poolIDs = append(poolIDs, *it.SerialPoolID)
		}
	}
	var poolSummaries map[uuid.UUID]invapi.SerialPoolSummary
	if s.inv != nil && len(poolIDs) > 0 {
		var sErr error
		poolSummaries, sErr = s.inv.GetSerialPoolSummaries(ctx, poolIDs)
		if sErr != nil {
			return nil, sErr
		}
	}

	for _, it := range items {
		info := itemMap[it.ItemID]
		serialCount := it.SerialCount
		var serialPreview []string
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			if sum, ok := poolSummaries[*it.SerialPoolID]; ok {
				serialCount = sum.Count
				serialPreview = sum.Preview
			}
		} else if len(it.SerialNos) > 0 {
			serialCount = len(it.SerialNos)
			limit := len(it.SerialNos)
			if limit > 3 {
				limit = 3
			}
			serialPreview = it.SerialNos[:limit]
		}
		resp.Items = append(resp.Items, ReturnItemView{
			ID:                it.ID,
			ReturnID:          it.ReturnID,
			LineNo:            it.LineNo,
			ReceiptID:         it.ReceiptID,
			ReceiptItemID:     it.ReceiptItemID,
			PoID:              it.PoID,
			PoItemID:          it.PoItemID,
			ItemID:            it.ItemID,
			ItemCode:          info.ItemCode,
			ItemName:          info.ItemName,
			Spec:              info.Spec,
			UnitID:            it.UnitID,
			UnitName:          info.BaseUnitName,
			Qty:               it.Qty,
			BaseQty:           it.BaseQty,
			WarehouseID:       it.WarehouseID,
			WarehouseName:     whMap[it.WarehouseID].WhName,
			LocationID:        it.LocationID,
			BatchNo:           it.BatchNo,
			SerialNos:         it.SerialNos,
			SerialPoolID:      it.SerialPoolID,
			SerialCount:       serialCount,
			SerialPreview:     serialPreview,
			Price:             decPtr(it.Price),
			TaxRate:           it.TaxRate,
			PriceWithTax:      decPtr(it.PriceWithTax),
			Amount:            decPtr(it.Amount),
			TaxAmount:         decPtr(it.TaxAmount),
			AmountWithTax:     decPtr(it.AmountWithTax),
			BaseAmount:        decPtr(it.BaseAmount),
			BaseAmountWithTax: decPtr(it.BaseAmountWithTax),
			InvUnitCost:       decPtr(it.InvUnitCost),
			InvAmount:         decPtr(it.InvAmount),
			Remark:            it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildReturnItems(
	ctx context.Context,
	returnID uuid.UUID,
	headWhID uuid.UUID,
	taxIncluded bool,
	exchangeRate decimal.Decimal,
	deductible bool,
	reqs []ReturnItemReq,
) ([]model.PurReturnItem, decimal.Decimal, pricing.DocResult, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	receiptItemIDs := make([]uuid.UUID, 0)
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
		if r.ReceiptItemID != nil && *r.ReceiptItemID != uuid.Nil {
			receiptItemIDs = append(receiptItemIDs, *r.ReceiptItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		var err error
		itemMap, err = s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, err
		}
	}
	recItemMap := make(map[uuid.UUID]model.PurReceiptItem)
	if len(receiptItemIDs) > 0 {
		var recLines []model.PurReceiptItem
		if err := pgdb.DB(ctx).Where("id IN ?", receiptItemIDs).Find(&recLines).Error; err == nil {
			for _, rl := range recLines {
				recItemMap[rl.ID] = rl
			}
		}
	}

	out := make([]model.PurReturnItem, 0, len(reqs))
	calcs := make([]pricing.LineResult, 0, len(reqs))
	locPairs := make([]whLocPair, 0, len(reqs))
	totalQty := decimal.Zero

	for idx, r := range reqs {
		if r.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest("退料数量必须大于 0")
		}
		info := itemMap[r.ItemID]
		var srcWh *uuid.UUID
		if r.ReceiptItemID != nil {
			if rl, ok := recItemMap[*r.ReceiptItemID]; ok && rl.WarehouseID != uuid.Nil {
				w := rl.WarehouseID
				srcWh = &w
			}
		}
		whID := resolveLineWarehouse(r.WarehouseID, srcWh, uuid.Nil)
		if whID == uuid.Nil {
			whID = resolveLineWarehouse(nil, info.DefaultWhID, headWhID)
		}
		if whID == uuid.Nil {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(fmt.Sprintf("第 %d 行未指定退料仓库", idx+1))
		}
		if err := s.checkWarehousePerm(ctx, whID); err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, err
		}
		locID := invapi.ZeroUUID
		if r.LocationID != nil {
			locID = *r.LocationID
		}
		if locID != uuid.Nil && locID != invapi.ZeroUUID {
			locPairs = append(locPairs, whLocPair{LineNo: idx + 1, WhID: whID, LocID: locID})
		}
		unitID := r.UnitID
		if unitID == uuid.Nil {
			unitID = info.BaseUnitID
		}
		if unitID == uuid.Nil {
			unitID = pgdb.NewID()
		}
		baseQty := s.resolveBaseQty(ctx, r.ItemID, unitID, r.Qty, info)

		calc, err := pricing.CalcLine(pricing.LineInput{
			Qty:          r.Qty,
			Price:        r.Price,
			PriceWithTax: r.PriceWithTax,
			TaxRate:      r.TaxRate,
		}, taxIncluded, exchangeRate)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(err.Error())
		}
		calcs = append(calcs, calc)
		totalQty = totalQty.Add(r.Qty)

		// 优先沿用原入库行的单位入账成本冲减
		invUnitCost := decimal.Zero
		invAmt := calc.AmountLocal
		if !deductible {
			invAmt = calc.AmountWithTaxLocal
		}
		poID := r.PoID
		poItemID := r.PoItemID
		if r.ReceiptItemID != nil {
			if rl, ok := recItemMap[*r.ReceiptItemID]; ok {
				if poID == nil {
					poID = rl.PoID
				}
				if poItemID == nil {
					poItemID = rl.PoItemID
				}
				if rl.InvUnitCost.GreaterThan(decimal.Zero) {
					invUnitCost = rl.InvUnitCost
					invAmt = money.RoundAmount(rl.InvUnitCost.Mul(baseQty))
				}
			}
		}
		if invUnitCost.IsZero() && baseQty.GreaterThan(decimal.Zero) {
			invUnitCost = money.RoundPrice(invAmt.Div(baseQty))
		}

		var lineSerialNos []string
		var linePoolID *uuid.UUID
		lineSerialCount := 0
		if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			pid := *r.SerialPoolID
			linePoolID = &pid
		} else if len(r.SerialNos) > 0 {
			lineSerialNos = r.SerialNos
			lineSerialCount = len(r.SerialNos)
		}

		out = append(out, model.PurReturnItem{
			ID:                pgdb.NewID(),
			ReturnID:          returnID,
			LineNo:            idx + 1,
			ReceiptID:         r.ReceiptID,
			ReceiptItemID:     r.ReceiptItemID,
			PoID:              poID,
			PoItemID:          poItemID,
			ItemID:            r.ItemID,
			UnitID:            unitID,
			Qty:               r.Qty,
			BaseQty:           baseQty,
			WarehouseID:       whID,
			LocationID:        locID,
			BatchNo:           strings.TrimSpace(r.BatchNo),
			SerialNos:         lineSerialNos,
			SerialPoolID:      linePoolID,
			SerialCount:       lineSerialCount,
			Price:             calc.Price,
			TaxRate:           calc.TaxRate,
			PriceWithTax:      calc.PriceWithTax,
			Amount:            calc.Amount,
			TaxAmount:         calc.TaxAmount,
			AmountWithTax:     calc.AmountWithTax,
			BaseAmount:        calc.AmountLocal,
			BaseAmountWithTax: calc.AmountWithTaxLocal,
			InvUnitCost:       invUnitCost,
			InvAmount:         money.RoundAmount(invAmt),
			Remark:            r.Remark,
		})
	}
	if err := s.validateLineLocations(ctx, locPairs); err != nil {
		return nil, decimal.Zero, pricing.DocResult{}, err
	}
	if s.inv != nil {
		var poolIDs []uuid.UUID
		for _, it := range out {
			if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
				poolIDs = append(poolIDs, *it.SerialPoolID)
			}
		}
		if len(poolIDs) > 0 {
			summaries, err := s.inv.GetSerialPoolSummaries(ctx, poolIDs)
			if err != nil {
				return nil, decimal.Zero, pricing.DocResult{}, err
			}
			for i := range out {
				if out[i].SerialPoolID != nil {
					out[i].SerialCount = summaries[*out[i].SerialPoolID].Count
				}
			}
		}
	}
	return out, totalQty, sumPricingLines(calcs), nil
}

// validateReturnSourceConsistency 校验采购退料单与上游采购入库单的一致性（严格模式：锁定物料、计量单位与供应商，禁止混入无源行）。
func (s *Service) validateReturnSourceConsistency(txCtx context.Context, headReceiptID, headSupplierID *uuid.UUID, items []model.PurReturnItem) error {
	hasSource := headReceiptID != nil && *headReceiptID != uuid.Nil
	if !hasSource {
		for _, it := range items {
			if (it.ReceiptID != nil && *it.ReceiptID != uuid.Nil) || (it.ReceiptItemID != nil && *it.ReceiptItemID != uuid.Nil) {
				hasSource = true
				break
			}
		}
	}
	if !hasSource {
		return nil
	}

	recLineIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if it.ReceiptItemID == nil || *it.ReceiptItemID == uuid.Nil {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联采购入库行，关联源单的退料单禁止追加无源明细行", it.LineNo))
		}
		if _, ok := seen[*it.ReceiptItemID]; !ok {
			seen[*it.ReceiptItemID] = struct{}{}
			recLineIDs = append(recLineIDs, *it.ReceiptItemID)
		}
	}

	db := pgdb.DB(txCtx)
	var recLines []model.PurReceiptItem
	if err := db.Where("id IN ?", recLineIDs).Find(&recLines).Error; err != nil {
		return err
	}
	recLineMap := make(map[uuid.UUID]model.PurReceiptItem, len(recLines))
	recIDs := make([]uuid.UUID, 0, len(recLines))
	seenRec := make(map[uuid.UUID]struct{}, len(recLines))
	for _, rl := range recLines {
		recLineMap[rl.ID] = rl
		if _, ok := seenRec[rl.ReceiptID]; !ok {
			seenRec[rl.ReceiptID] = struct{}{}
			recIDs = append(recIDs, rl.ReceiptID)
		}
	}
	var receipts []model.PurReceipt
	if len(recIDs) > 0 {
		if err := db.Select("id, supplier_id").Where("id IN ?", recIDs).Find(&receipts).Error; err != nil {
			return err
		}
	}
	recMap := make(map[uuid.UUID]model.PurReceipt, len(receipts))
	for _, r := range receipts {
		recMap[r.ID] = r
	}

	for _, it := range items {
		rl, ok := recLineMap[*it.ReceiptItemID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的原采购入库行不存在", it.LineNo))
		}
		if it.ReceiptID != nil && *it.ReceiptID != uuid.Nil && *it.ReceiptID != rl.ReceiptID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购入库单与入库行不匹配", it.LineNo))
		}
		if headReceiptID != nil && *headReceiptID != uuid.Nil && rl.ReceiptID != *headReceiptID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购入库行不属于当前源采购入库单", it.LineNo))
		}
		if it.ItemID != rl.ItemID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与原采购入库单第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, rl.LineNo))
		}
		if it.UnitID != rl.UnitID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与原采购入库单第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, rl.LineNo))
		}
		if rec, ok := recMap[rl.ReceiptID]; ok && rec.SupplierID != nil && *rec.SupplierID != uuid.Nil {
			if headSupplierID == nil || *headSupplierID != *rec.SupplierID {
				return httpx.BadRequest("退料单供应商与关联采购入库单供应商不一致，禁止修改供应商")
			}
		}
	}
	return nil
}

// validateOverReturn 检查退料量不得超过原入库行可退量（<= received - returned）。
func (s *Service) validateOverReturn(txCtx context.Context, excludeReturnID uuid.UUID, items []model.PurReturnItem) error {
	recLineQty := make(map[uuid.UUID]decimal.Decimal)
	recLineIDs := make([]uuid.UUID, 0)
	for _, it := range items {
		if it.ReceiptItemID == nil || *it.ReceiptItemID == uuid.Nil {
			continue
		}
		id := *it.ReceiptItemID
		if _, ok := recLineQty[id]; !ok {
			recLineIDs = append(recLineIDs, id)
		}
		recLineQty[id] = recLineQty[id].Add(it.Qty)
	}
	if len(recLineIDs) == 0 {
		return nil
	}

	db := pgdb.DB(txCtx)
	var recLines []model.PurReceiptItem
	if err := db.Where("id IN ?", recLineIDs).Find(&recLines).Error; err != nil {
		return err
	}
	recMap := make(map[uuid.UUID]model.PurReceiptItem, len(recLines))
	for _, rl := range recLines {
		recMap[rl.ID] = rl
	}

	for id, curQty := range recLineQty {
		rl, ok := recMap[id]
		if !ok {
			return httpx.BadRequest("关联的原采购入库行不存在")
		}
		var otherQty decimal.Decimal
		q := db.Table("pur_return_item AS i").
			Select("COALESCE(SUM(i.qty), 0)").
			Joins("JOIN pur_return AS h ON h.id = i.return_id").
			Where("h.deleted_at IS NULL AND h.doc_status <> ? AND i.receipt_item_id = ?", docstate.Voided, id)
		if excludeReturnID != uuid.Nil {
			q = q.Where("h.id <> ?", excludeReturnID)
		}
		if err := q.Scan(&otherQty).Error; err != nil {
			return err
		}
		if otherQty.Add(curQty).GreaterThan(rl.Qty) {
			return httpx.BadRequestKey("pur.error.over_return_exceeded")
		}
	}
	return nil
}

func (s *Service) CreateReturn(ctx context.Context, req SaveReturnReq) (*ReturnDetailResp, error) {
	supID := cleanOptUUID(req.SupplierID)
	if supID != nil {
		if _, err := s.validateSupplierActive(ctx, *supID); err != nil {
			return nil, err
		}
	} else if req.ReceiptID == nil || *req.ReceiptID == uuid.Nil {
		return nil, httpx.BadRequest("未关联零散采购入库单时，退料单必须选择供应商")
	}
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currencyCode, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)
	deductible := true
	if s.bill != nil {
		deductible = s.bill.GetBool(ctx, "pur.tax.deductible", true)
	}
	ch := strings.TrimSpace(req.SourceChannel)
	if ch == "" {
		ch = docstate.ChannelManual
	}
	billNo, err := s.nextCode(ctx, billtype.PurReturn, "PRT")
	if err != nil {
		return nil, err
	}

	head := model.PurReturn{
		BillNo:         billNo,
		BillDate:       billDate.Truncate(24 * time.Hour),
		SupplierID:     supID,
		WarehouseID:    req.WarehouseID,
		ReceiptID:      req.ReceiptID,
		OrderID:        req.OrderID,
		CurrencyCode:   currencyCode,
		ExchangeRate:   exchangeRate,
		TaxIncluded:    taxIncluded,
		ReturnReason:   req.ReturnReason,
		IsQualityIssue: req.IsQualityIssue,
		SourceChannel:  ch,
		DocStatus:      docstate.Draft,
		Remark:         req.Remark,
		Version:        1,
	}
	head.ID = pgdb.NewID()

	items, totalQty, totals, err := s.buildReturnItems(ctx, head.ID, head.WarehouseID, taxIncluded, exchangeRate, deductible, req.Items)
	if err != nil {
		return nil, err
	}
	if head.WarehouseID == uuid.Nil && len(items) > 0 {
		head.WarehouseID = items[0].WarehouseID
	}
	head.TotalQty = totalQty
	head.TotalAmount = totals.Amount
	head.TotalTaxAmount = totals.TaxAmount
	head.TotalAmountWithTax = totals.AmountWithTax
	head.BaseAmount = totals.AmountLocal
	head.BaseAmountWithTax = totals.AmountWithTaxLocal

	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.ReceiptID != nil && it.ReceiptItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurReceipt,
				SrcID:     *it.ReceiptID,
				SrcLineID: *it.ReceiptItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_receipt_to_pur_return",
			})
		}
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := s.validateReturnSourceConsistency(txCtx, cleanOptUUID(head.ReceiptID), head.SupplierID, items); err != nil {
			return err
		}
		if err := s.validateOverReturn(txCtx, uuid.Nil, items); err != nil {
			return err
		}
		db := pgdb.DB(txCtx)
		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if len(links) > 0 && s.bill != nil {
			if err := s.bill.Link(txCtx, billtype.PurReturn, head.ID, head.DocStatus, links); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, head.ID)
}

func (s *Service) UpdateReturn(ctx context.Context, id uuid.UUID, req SaveReturnReq) (*ReturnDetailResp, error) {
	supID := cleanOptUUID(req.SupplierID)
	if supID != nil {
		if _, err := s.validateSupplierActive(ctx, *supID); err != nil {
			return nil, err
		}
	} else if req.ReceiptID == nil || *req.ReceiptID == uuid.Nil {
		return nil, httpx.BadRequest("未关联零散采购入库单时，退料单必须选择供应商")
	}
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	var head model.PurReturn
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var oldItems []model.PurReturnItem
	if err := pgdb.DB(ctx).Where("return_id = ?", id).Find(&oldItems).Error; err != nil {
		return nil, err
	}
	oldWhIDs := make([]uuid.UUID, 0, len(oldItems)+1)
	oldWhIDs = append(oldWhIDs, head.WarehouseID)
	for _, it := range oldItems {
		oldWhIDs = append(oldWhIDs, it.WarehouseID)
	}
	if err := s.checkWarehousesPerm(ctx, oldWhIDs...); err != nil {
		return nil, err
	}
	if !docstate.CanEdit(head.DocStatus) {
		return nil, httpx.BadRequestKey("pur.error.doc_not_editable")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = head.BillDate
	}
	taxIncluded := head.TaxIncluded
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currencyCode, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)
	deductible := true
	if s.bill != nil {
		deductible = s.bill.GetBool(ctx, "pur.tax.deductible", true)
	}

	items, totalQty, totals, err := s.buildReturnItems(ctx, id, req.WarehouseID, taxIncluded, exchangeRate, deductible, req.Items)
	if err != nil {
		return nil, err
	}
	headWhID := req.WarehouseID
	if headWhID == uuid.Nil && len(items) > 0 {
		headWhID = items[0].WarehouseID
	}

	reqReceiptID := cleanOptUUID(req.ReceiptID)
	if head.ReceiptID != nil && *head.ReceiptID != uuid.Nil {
		if reqReceiptID == nil || *reqReceiptID != *head.ReceiptID {
			return nil, httpx.BadRequest("已关联采购入库单的退料单禁止解除或变更源采购入库单")
		}
	}

	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.ReceiptID != nil && it.ReceiptItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurReceipt,
				SrcID:     *it.ReceiptID,
				SrcLineID: *it.ReceiptItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_receipt_to_pur_return",
			})
		}
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := s.validateReturnSourceConsistency(txCtx, reqReceiptID, supID, items); err != nil {
			return err
		}
		if err := s.validateOverReturn(txCtx, id, items); err != nil {
			return err
		}
		db := pgdb.DB(txCtx)
		if err := db.Model(&model.PurReturn{}).Where("id = ?", id).Updates(map[string]any{
			"bill_date":             billDate.Truncate(24 * time.Hour),
			"supplier_id":           supID,
			"warehouse_id":          headWhID,
			"receipt_id":            req.ReceiptID,
			"order_id":              req.OrderID,
			"currency_code":         currencyCode,
			"exchange_rate":         exchangeRate,
			"tax_included":          taxIncluded,
			"return_reason":         req.ReturnReason,
			"is_quality_issue":      req.IsQualityIssue,
			"total_qty":             totalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"remark":                req.Remark,
			"version":               gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("return_id = ?", id).Delete(&model.PurReturnItem{}).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurReturn, id, head.DocStatus, links); err != nil {
					return err
				}
			} else {
				if err := s.bill.UnlinkTarget(txCtx, billtype.PurReturn, id); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

func (s *Service) DeleteReturn(ctx context.Context, id uuid.UUID) error {
	var head model.PurReturn
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	var items []model.PurReturnItem
	if err := pgdb.DB(ctx).Where("return_id = ?", id).Find(&items).Error; err != nil {
		return err
	}
	whIDs := make([]uuid.UUID, 0, len(items)+1)
	whIDs = append(whIDs, head.WarehouseID)
	for _, it := range items {
		whIDs = append(whIDs, it.WarehouseID)
	}
	if err := s.checkWarehousesPerm(ctx, whIDs...); err != nil {
		return err
	}
	if !docstate.CanDelete(head.DocStatus) {
		return httpx.BadRequestKey("pur.error.doc_not_editable")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurReturn, id); err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Delete(&model.PurReturn{}, "id = ?", id).Error
	})
}

// PushReceiptToReturn 由已审核采购入库单下推生成采购退料单草稿。
func (s *Service) PushReceiptToReturn(ctx context.Context, receiptID uuid.UUID, req PushReceiptToReturnReq) (*ReturnDetailResp, error) {
	db := pgdb.DB(ctx)
	var rec model.PurReceipt
	if err := db.Where("id = ?", receiptID).First(&rec).Error; err != nil {
		return nil, err
	}
	if rec.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核的采购入库单允许下推采购退料单")
	}
	var recItems []model.PurReceiptItem
	if err := db.Where("receipt_id = ?", receiptID).Order("line_no ASC").Find(&recItems).Error; err != nil {
		return nil, err
	}
	recMap := make(map[uuid.UUID]model.PurReceiptItem, len(recItems))
	for _, ri := range recItems {
		recMap[ri.ID] = ri
	}

	retItems := make([]ReturnItemReq, 0)
	if len(req.Lines) > 0 {
		for _, l := range req.Lines {
			ri, ok := recMap[l.ReceiptItemID]
			if !ok {
				return nil, httpx.BadRequest("采购入库明细行不存在")
			}
			qty := l.Qty
			if qty.LessThanOrEqual(decimal.Zero) {
				qty = ri.Qty.Sub(ri.LinkedQty)
			}
			if qty.LessThanOrEqual(decimal.Zero) {
				continue
			}
			recIDCopy := rec.ID
			recItemIDCopy := ri.ID
			whID := ri.WarehouseID
			locID := ri.LocationID
			retItems = append(retItems, ReturnItemReq{
				ReceiptID:     &recIDCopy,
				ReceiptItemID: &recItemIDCopy,
				PoID:          ri.PoID,
				PoItemID:      ri.PoItemID,
				ItemID:        ri.ItemID,
				UnitID:        ri.UnitID,
				Qty:           qty,
				WarehouseID:   &whID,
				LocationID:    &locID,
				BatchNo:       ri.BatchNo,
				SerialNos:     l.SerialNos,
				SerialPoolID:  l.SerialPoolID,
				Price:         ri.Price,
				TaxRate:       ri.TaxRate,
				PriceWithTax:  ri.PriceWithTax,
				Remark:        ri.Remark,
			})
		}
	} else {
		for _, ri := range recItems {
			rem := ri.Qty.Sub(ri.LinkedQty)
			if rem.LessThanOrEqual(decimal.Zero) {
				continue
			}
			recIDCopy := rec.ID
			recItemIDCopy := ri.ID
			whID := ri.WarehouseID
			locID := ri.LocationID
			retItems = append(retItems, ReturnItemReq{
				ReceiptID:     &recIDCopy,
				ReceiptItemID: &recItemIDCopy,
				PoID:          ri.PoID,
				PoItemID:      ri.PoItemID,
				ItemID:        ri.ItemID,
				UnitID:        ri.UnitID,
				Qty:           rem,
				WarehouseID:   &whID,
				LocationID:    &locID,
				BatchNo:       ri.BatchNo,
				Price:         ri.Price,
				TaxRate:       ri.TaxRate,
				PriceWithTax:  ri.PriceWithTax,
				Remark:        ri.Remark,
			})
		}
	}
	if len(retItems) == 0 {
		return nil, httpx.BadRequest("没有可退料的采购入库明细")
	}

	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	remark := req.Remark
	if remark == "" {
		remark = fmt.Sprintf("由采购入库单 %s 下推退料", rec.BillNo)
	}
	taxIncluded := rec.TaxIncluded
	return s.CreateReturn(ctx, SaveReturnReq{
		BillDate:       billDate,
		SupplierID:     rec.SupplierID,
		WarehouseID:    rec.WarehouseID,
		ReceiptID:      &rec.ID,
		OrderID:        rec.OrderID,
		CurrencyCode:   rec.CurrencyCode,
		ExchangeRate:   rec.ExchangeRate,
		TaxIncluded:    &taxIncluded,
		ReturnReason:   req.ReturnReason,
		IsQualityIssue: req.IsQualityIssue,
		SourceChannel:  docstate.ChannelPush,
		Remark:         remark,
		Items:          retItems,
	})
}

// AuditReturn 审核采购退料单：L4 仓库权限校验后交由 bill 引擎审核，
// 出库过账（inv.Post(out)）与反写在 onReturnApprove 中同事务完成。
func (s *Service) AuditReturn(ctx context.Context, id uuid.UUID) (*ReturnDetailResp, error) {
	var head model.PurReturn
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurReturnItem
	if err := pgdb.DB(ctx).Where("return_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	whIDs := make([]uuid.UUID, 0, len(items)+1)
	whIDs = append(whIDs, head.WarehouseID)
	for _, it := range items {
		whIDs = append(whIDs, it.WarehouseID)
	}
	if err := s.checkWarehousesPerm(ctx, whIDs...); err != nil {
		return nil, err
	}
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法审核", nil)
	}
	if _, err := s.bill.Audit(ctx, billapi.ActionReq{
		BillType: billtype.PurReturn,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

// UnauditReturn 反审核采购退料单：冲销出库并回退上游反写。
func (s *Service) UnauditReturn(ctx context.Context, id uuid.UUID) (*ReturnDetailResp, error) {
	var head model.PurReturn
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurReturnItem
	if err := pgdb.DB(ctx).Where("return_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	whIDs := make([]uuid.UUID, 0, len(items)+1)
	whIDs = append(whIDs, head.WarehouseID)
	for _, it := range items {
		whIDs = append(whIDs, it.WarehouseID)
	}
	if err := s.checkWarehousesPerm(ctx, whIDs...); err != nil {
		return nil, err
	}
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.PurReturn,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

// onReturnApprove 采购退料审核生效的同事务业务效果：inv.Post(out) 过账并回算 PO 实际退料金额。
func (s *Service) onReturnApprove(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var head model.PurReturn
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	var items []model.PurReturnItem
	if err := db.Where("return_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return httpx.BadRequest("采购退料单明细不能为空")
	}
	if err := s.validateOverReturn(txCtx, id, items); err != nil {
		return err
	}
	nextSeq := head.PostSeq + 1

	if s.inv != nil {
		postLines := make([]invapi.PostLine, 0, len(items))
		for _, it := range items {
			postLines = append(postLines, invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionOut,
				WarehouseID: it.WarehouseID,
				LocationID:  it.LocationID,
				ItemID:      it.ItemID,
				BatchID:     invapi.ZeroUUID,
				BatchNo:     it.BatchNo,
				StockStatus: invapi.StockStatusNormal,
				Qty:         it.BaseQty,
				UnitCost:     it.InvUnitCost,
				Amount:       it.InvAmount,
				SerialNos:    it.SerialNos,
				SerialPoolID: uuidPtrValue(it.SerialPoolID),
				Remark:       it.Remark,
			})
		}
		ledgers, err := s.inv.Post(txCtx, invapi.PostCmd{
			BillType: billtype.PurReturn,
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
			_ = db.Model(&model.PurReturnItem{}).Where("id = ?", lg.BillLineID).Updates(map[string]any{
				"inv_unit_cost": lg.UnitCost,
				"inv_amount":    lg.Amount,
			}).Error
		}
	}

	// 过账序号（单据状态与审核人由 bill 引擎写入）
	if err := db.Model(&model.PurReturn{}).Where("id = ?", id).
		Update("post_seq", nextSeq).Error; err != nil {
		return err
	}

	poIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		if it.PoID != nil && *it.PoID != uuid.Nil {
			poIDs = append(poIDs, *it.PoID)
		}
	}
	return s.recalcOrderActuals(txCtx, poIDs)
}

// onReturnUnaudit 采购退料反审核的同事务业务效果：inv.Reverse 冲销并回算 PO 实际金额。
func (s *Service) onReturnUnaudit(txCtx context.Context, id uuid.UUID) error {
	var head model.PurReturn
	if err := pgdb.DB(txCtx).Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	if s.inv != nil && head.PostSeq > 0 {
		if _, err := s.inv.Reverse(txCtx, billtype.PurReturn, head.ID, head.PostSeq); err != nil {
			return err
		}
	}
	var items []model.PurReturnItem
	if err := pgdb.DB(txCtx).Where("return_id = ?", id).Find(&items).Error; err != nil {
		return err
	}
	poIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		if it.PoID != nil && *it.PoID != uuid.Nil {
			poIDs = append(poIDs, *it.PoID)
		}
	}
	return s.recalcOrderActuals(txCtx, poIDs)
}
