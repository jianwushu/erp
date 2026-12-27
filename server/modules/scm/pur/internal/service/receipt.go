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
	purapi "base-admin/modules/scm/pur/api"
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
	"gorm.io/gorm/clause"
)

// ============================================================================
// 采购入库单（pur_receipt）+ inv.Post(in) + bill.SourceProvider
// ============================================================================

type ReceiptQuery struct {
	BillNo       string
	SupplierID   *uuid.UUID
	WarehouseID  *uuid.UUID
	OrderID      *uuid.UUID
	PurchaseMode string
	PlatformType string
	ExtOrderNo   string
	ShopName     string
	DocStatus    string
	Status       string
	Page         int
	PageSize     int
}

type ReceiptItemReq struct {
	PoID          *uuid.UUID      `json:"poId"`
	PoItemID      *uuid.UUID      `json:"poItemId"`
	ReceiveID     *uuid.UUID      `json:"receiveId"`
	ReceiveItemID *uuid.UUID      `json:"receiveItemId"`
	ItemID        uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	WarehouseID  *uuid.UUID      `json:"warehouseId"`
	LocationID   *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	ProdDate     *time.Time      `json:"prodDate"`
	ExpiryDate   *time.Time      `json:"expiryDate"`
	SerialNos    []string        `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	ProductURL   string          `json:"productUrl"`
	Remark       string          `json:"remark"`
}

type SaveReceiptReq struct {
	BillDate      time.Time        `json:"billDate"`
	SupplierID    *uuid.UUID       `json:"supplierId"`
	WarehouseID   uuid.UUID        `json:"warehouseId"`
	OrderID       *uuid.UUID       `json:"orderId"`
	ReceiveID     *uuid.UUID       `json:"receiveId"`
	PurchaseMode  string           `json:"purchaseMode"`
	PlatformType  string           `json:"platformType"`
	ShopName      string           `json:"shopName"`
	ExtOrderNo    string           `json:"extOrderNo"`
	TrackingNo    string           `json:"trackingNo"`
	BuyerID       *uuid.UUID       `json:"buyerId"`
	CurrencyCode  string           `json:"currencyCode"`
	ExchangeRate  decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded   *bool            `json:"taxIncluded"`
	SourceChannel string           `json:"sourceChannel"`
	Remark        string           `json:"remark"`
	Items         []ReceiptItemReq `json:"items" binding:"required,min=1"`
}

type PushOrderToReceiptLineReq struct {
	PoItemID    uuid.UUID       `json:"poItemId" binding:"required"`
	Qty         decimal.Decimal `json:"qty"`
	WarehouseID *uuid.UUID      `json:"warehouseId"`
	LocationID  *uuid.UUID      `json:"locationId"`
	BatchNo     string          `json:"batchNo"`
	ProdDate    *time.Time      `json:"prodDate"`
	ExpiryDate   *time.Time      `json:"expiryDate"`
	SerialNos    []string        `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
}

type PushOrderToReceiptReq struct {
	BillDate    time.Time                   `json:"billDate"`
	WarehouseID uuid.UUID                   `json:"warehouseId"`
	Remark      string                      `json:"remark"`
	Lines       []PushOrderToReceiptLineReq `json:"lines"`
}

type ReceiptItemView struct {
	ID                uuid.UUID        `json:"id"`
	ReceiptID         uuid.UUID        `json:"receiptId"`
	LineNo            int              `json:"lineNo"`
	PoID              *uuid.UUID       `json:"poId,omitempty"`
	PoItemID          *uuid.UUID       `json:"poItemId,omitempty"`
	ReceiveID         *uuid.UUID       `json:"receiveId,omitempty"`
	ReceiveItemID     *uuid.UUID       `json:"receiveItemId,omitempty"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	NeedInspect       bool             `json:"needInspect"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ReturnedQty       decimal.Decimal  `json:"returnedQty"`
	WarehouseID       uuid.UUID        `json:"warehouseId"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	LocationID        uuid.UUID        `json:"locationId"`
	BatchNo           string           `json:"batchNo,omitempty"`
	ProdDate          *time.Time       `json:"prodDate,omitempty"`
	ExpiryDate        *time.Time       `json:"expiryDate,omitempty"`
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
	OnTime            *bool            `json:"onTime,omitempty"`
	ProductURL        string           `json:"productUrl,omitempty"`
	Remark            string           `json:"remark"`
}

type ReceiptView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	SupplierID         *uuid.UUID       `json:"supplierId,omitempty"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	WarehouseNames     []string         `json:"warehouseNames,omitempty"`
	OrderID            *uuid.UUID       `json:"orderId,omitempty"`
	OrderBillNo        string           `json:"orderBillNo,omitempty"`
	ReceiveID          *uuid.UUID       `json:"receiveId,omitempty"`
	ReceiveBillNo      string           `json:"receiveBillNo,omitempty"`
	PurchaseMode       string           `json:"purchaseMode"`
	PlatformType       string           `json:"platformType,omitempty"`
	ShopName           string           `json:"shopName,omitempty"`
	ExtOrderNo         string           `json:"extOrderNo,omitempty"`
	TrackingNo         string           `json:"trackingNo,omitempty"`
	BuyerID            *uuid.UUID       `json:"buyerId,omitempty"`
	BuyerName          string           `json:"buyerName,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	SourceChannel      string           `json:"sourceChannel"`
	DocStatus          string           `json:"docStatus"`
	ExecStatus         string           `json:"execStatus"`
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
	OnTimeDelivery     *bool            `json:"onTimeDelivery,omitempty"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
}

type ReceiptDetailResp struct {
	ReceiptView
	auditmeta.Names
	Items []ReceiptItemView `json:"items"`
}

func (s *Service) checkWarehousePerm(ctx context.Context, whID uuid.UUID) error {
	if s.mdm == nil || whID == uuid.Nil {
		return nil
	}
	ok, err := s.mdm.AllowsWarehouse(ctx, whID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.ForbiddenKey("pur.error.warehouse_denied")
	}
	return nil
}

func (s *Service) toReceiptView(r model.PurReceipt, supMap map[uuid.UUID]mdmapi.PartnerInfo, whMap map[uuid.UUID]mdmapi.WarehouseInfo) ReceiptView {
	proj := docstate.Project(billtype.PurReceipt, docstate.Facts{
		DocStatus:  r.DocStatus,
		ExecStatus: r.ExecStatus,
	})
	mode := r.PurchaseMode
	if mode == "" {
		mode = model.PurchaseModeFormal
	}
	v := ReceiptView{
		ID:                 r.ID,
		BillNo:             r.BillNo,
		BillDate:           r.BillDate,
		SupplierID:         r.SupplierID,
		WarehouseID:        r.WarehouseID,
		OrderID:            r.OrderID,
		ReceiveID:          r.ReceiveID,
		PurchaseMode:       mode,
		PlatformType:       r.PlatformType,
		ShopName:           r.ShopName,
		ExtOrderNo:         r.ExtOrderNo,
		TrackingNo:         r.TrackingNo,
		BuyerID:            r.BuyerID,
		CurrencyCode:       r.CurrencyCode,
		ExchangeRate:       r.ExchangeRate,
		TaxIncluded:        r.TaxIncluded,
		SourceChannel:      r.SourceChannel,
		DocStatus:          r.DocStatus,
		ExecStatus:         r.ExecStatus,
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
		OnTimeDelivery:     r.OnTimeDelivery,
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

func (s *Service) ListReceipts(ctx context.Context, q ReceiptQuery) ([]ReceiptView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurReceipt{})
	if s.mdm != nil {
		var err error
		db, err = s.applyMultiWarehouseScope(ctx, db, "pur_receipt", "pur_receipt_item", "receipt_id")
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
		db = applyMultiWarehouseFilter(db, "pur_receipt", "pur_receipt_item", "receipt_id", *q.WarehouseID)
	}
	if q.OrderID != nil && *q.OrderID != uuid.Nil {
		db = db.Where("order_id = ?", *q.OrderID)
	}
	if q.PurchaseMode != "" {
		db = db.Where("purchase_mode = ?", q.PurchaseMode)
	}
	if q.PlatformType != "" {
		db = db.Where("platform_type = ?", q.PlatformType)
	}
	if q.ExtOrderNo != "" {
		db = db.Where("ext_order_no ILIKE ?", "%"+q.ExtOrderNo+"%")
	}
	if q.ShopName != "" {
		db = db.Where("shop_name ILIKE ?", "%"+q.ShopName+"%")
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurReceipt, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurReceipt
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	receiptIDs := make([]uuid.UUID, 0, len(rows))
	supplierIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	orderIDs := make([]uuid.UUID, 0, len(rows))
	userIDs := make([]uuid.UUID, 0, len(rows)*2)
	for _, r := range rows {
		receiptIDs = append(receiptIDs, r.ID)
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			supplierIDs = append(supplierIDs, *r.SupplierID)
		}
		whIDs = append(whIDs, r.WarehouseID)
		if r.OrderID != nil && *r.OrderID != uuid.Nil {
			orderIDs = append(orderIDs, *r.OrderID)
		}
		if r.BuyerID != nil && *r.BuyerID != uuid.Nil {
			userIDs = append(userIDs, *r.BuyerID)
		}
	}
	docWhMap, err := loadDocWarehouseIDs(ctx, &model.PurReceiptItem{}, "receipt_id", receiptIDs)
	if err != nil {
		return nil, 0, err
	}
	for _, ids := range docWhMap {
		whIDs = append(whIDs, ids...)
	}
	supMap := s.prefetchSuppliers(ctx, supplierIDs)
	whMap := s.prefetchWarehouses(ctx, whIDs)
	userMap, _ := auditmeta.ResolveUserDeptMaps(ctx, userIDs, nil)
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
	remainMap, err := loadPurRemainQty(ctx, &model.PurReceiptItem{}, "receipt_id", receiptIDs, false)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ReceiptView, 0, len(rows))
	for _, r := range rows {
		v := s.toReceiptView(r, supMap, whMap)
		if r.BuyerID != nil {
			if u, ok := userMap[*r.BuyerID]; ok {
				v.BuyerName = u.DisplayName()
			}
		}
		if names := collectWarehouseNames(docWhMap[r.ID], whMap); len(names) > 0 {
			v.WarehouseNames = names
			if v.WarehouseName == "" {
				v.WarehouseName = names[0]
			}
		}
		if r.OrderID != nil {
			v.OrderBillNo = orderNoMap[*r.OrderID]
		}
		v.RemainQty = remainMap[r.ID]
		out = append(out, v)
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetReceipt(ctx context.Context, id uuid.UUID) (*ReceiptDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurReceipt
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurReceiptItem
	if err := db.Where("receipt_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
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

	var supIDs []uuid.UUID
	if head.SupplierID != nil && *head.SupplierID != uuid.Nil {
		supIDs = []uuid.UUID{*head.SupplierID}
	}
	resp := &ReceiptDetailResp{
		ReceiptView: s.toReceiptView(head, s.prefetchSuppliers(ctx, supIDs), whMap),
		Names:       auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		Items:       make([]ReceiptItemView, 0, len(items)),
	}
	var uIDs []uuid.UUID
	if head.BuyerID != nil && *head.BuyerID != uuid.Nil {
		uIDs = append(uIDs, *head.BuyerID)
	}
	if len(uIDs) > 0 {
		uMap, _ := auditmeta.ResolveUserDeptMaps(ctx, uIDs, nil)
		if head.BuyerID != nil {
			if u, ok := uMap[*head.BuyerID]; ok {
				resp.BuyerName = u.DisplayName()
			}
		}
	}
	if names := collectWarehouseNames(lineWhIDs, whMap); len(names) > 0 {
		resp.WarehouseNames = names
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
	if head.ReceiveID != nil && *head.ReceiveID != uuid.Nil {
		var rcv struct{ BillNo string }
		if err := db.Model(&model.PurReceive{}).Select("bill_no").Where("id = ?", *head.ReceiveID).Take(&rcv).Error; err == nil {
			resp.ReceiveBillNo = rcv.BillNo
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
		if it.Qty.GreaterThan(it.LinkedQty) {
			resp.RemainQty = resp.RemainQty.Add(it.Qty.Sub(it.LinkedQty))
		}
		info := itemMap[it.ItemID]
		serialCount := it.SerialCount
		var serialPreview []string
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			if sum, ok := poolSummaries[*it.SerialPoolID]; ok {
				serialCount = sum.Count
				serialPreview = sum.Preview
			}
		}
		resp.Items = append(resp.Items, ReceiptItemView{
			ID:                it.ID,
			ReceiptID:         it.ReceiptID,
			LineNo:            it.LineNo,
			PoID:              it.PoID,
			PoItemID:          it.PoItemID,
			ReceiveID:         it.ReceiveID,
			ReceiveItemID:     it.ReceiveItemID,
			ItemID:            it.ItemID,
			ItemCode:          info.ItemCode,
			ItemName:          info.ItemName,
			Spec:              info.Spec,
			NeedInspect:       info.NeedInspect,
			UnitID:            it.UnitID,
			UnitName:          info.BaseUnitName,
			Qty:               it.Qty,
			BaseQty:           it.BaseQty,
			LinkedQty:         it.LinkedQty,
			ReturnedQty:       it.ReturnedQty,
			WarehouseID:       it.WarehouseID,
			WarehouseName:     whMap[it.WarehouseID].WhName,
			LocationID:        it.LocationID,
			BatchNo:           it.BatchNo,
			ProdDate:          it.ProdDate,
			ExpiryDate:        it.ExpiryDate,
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
			OnTime:            it.OnTime,
			ProductURL:        it.ProductURL,
			Remark:            it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildReceiptItems(
	ctx context.Context,
	receiptID uuid.UUID,
	headWhID uuid.UUID,
	taxIncluded bool,
	exchangeRate decimal.Decimal,
	deductible bool,
	reqs []ReceiptItemReq,
) ([]model.PurReceiptItem, decimal.Decimal, pricing.DocResult, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	poItemIDs := make([]uuid.UUID, 0)
	receiveItemIDs := make([]uuid.UUID, 0)
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
		if r.PoItemID != nil && *r.PoItemID != uuid.Nil {
			poItemIDs = append(poItemIDs, *r.PoItemID)
		}
		if r.ReceiveItemID != nil && *r.ReceiveItemID != uuid.Nil {
			receiveItemIDs = append(receiveItemIDs, *r.ReceiveItemID)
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
	// L5 脱敏角色（无 erp:field:pur_price 权限，如仓库主管）保存关联源单的入库单时，
	// 忽略前端回传的脱敏零价，强制从源收料行/源采购订单行回填真实成交单价与税率。
	canEditPrice := mask.HasFieldPerm(ctx, mask.PermPurPrice, "S2")
	poPriceMap := make(map[uuid.UUID]model.PurOrderItem)
	recPriceMap := make(map[uuid.UUID]model.PurReceiveItem)
	if !canEditPrice {
		if len(receiveItemIDs) > 0 {
			var recLines []model.PurReceiveItem
			if err := pgdb.DB(ctx).Select("id, price, tax_rate, price_with_tax").Where("id IN ?", receiveItemIDs).Find(&recLines).Error; err == nil {
				for _, rl := range recLines {
					recPriceMap[rl.ID] = rl
				}
			}
		}
		if len(poItemIDs) > 0 {
			var poLines []model.PurOrderItem
			if err := pgdb.DB(ctx).Select("id, price, tax_rate, price_with_tax").Where("id IN ?", poItemIDs).Find(&poLines).Error; err == nil {
				for _, pl := range poLines {
					poPriceMap[pl.ID] = pl
				}
			}
		}
	}

	out := make([]model.PurReceiptItem, 0, len(reqs))
	calcs := make([]pricing.LineResult, 0, len(reqs))
	locPairs := make([]whLocPair, 0, len(reqs))
	totalQty := decimal.Zero

	for idx, r := range reqs {
		if r.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest("实收数量必须大于 0")
		}
		info := itemMap[r.ItemID]
		whID := resolveLineWarehouse(r.WarehouseID, info.DefaultWhID, headWhID)
		if whID == uuid.Nil {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(fmt.Sprintf("第 %d 行未指定收货仓库", idx+1))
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

		price, priceWithTax, taxRate := r.Price, r.PriceWithTax, r.TaxRate
		if !canEditPrice {
			if r.ReceiveItemID != nil {
				if rl, ok := recPriceMap[*r.ReceiveItemID]; ok {
					price, priceWithTax, taxRate = rl.Price, rl.PriceWithTax, rl.TaxRate
				}
			}
			if r.PoItemID != nil && price.IsZero() && priceWithTax.IsZero() {
				if pl, ok := poPriceMap[*r.PoItemID]; ok {
					price, priceWithTax, taxRate = pl.Price, pl.PriceWithTax, pl.TaxRate
				}
			}
		}

		calc, err := pricing.CalcLine(pricing.LineInput{
			Qty:          r.Qty,
			Price:        price,
			PriceWithTax: priceWithTax,
			TaxRate:      taxRate,
		}, taxIncluded, exchangeRate)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(err.Error())
		}
		calcs = append(calcs, calc)
		totalQty = totalQty.Add(r.Qty)

		invAmt := calc.AmountLocal
		if !deductible {
			invAmt = calc.AmountWithTaxLocal
		}
		invUnitCost := decimal.Zero
		if baseQty.GreaterThan(decimal.Zero) {
			invUnitCost = money.RoundPrice(invAmt.Div(baseQty))
		}

		var linePoolID *uuid.UUID
		lineSerialCount := 0
		if s.inv != nil {
			var sErr error
			linePoolID, lineSerialCount, sErr = s.inv.SyncSerialPool(ctx, r.SerialPoolID, r.SerialNos)
			if sErr != nil {
				return nil, decimal.Zero, pricing.DocResult{}, sErr
			}
		} else if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			pid := *r.SerialPoolID
			linePoolID = &pid
		}

		out = append(out, model.PurReceiptItem{
			ID:                pgdb.NewID(),
			ReceiptID:         receiptID,
			LineNo:            idx + 1,
			PoID:              r.PoID,
			PoItemID:          r.PoItemID,
			ReceiveID:         cleanOptUUID(r.ReceiveID),
			ReceiveItemID:     cleanOptUUID(r.ReceiveItemID),
			ItemID:            r.ItemID,
			UnitID:            unitID,
			Qty:               r.Qty,
			BaseQty:           baseQty,
			WarehouseID:       whID,
			LocationID:        locID,
			BatchNo:           strings.TrimSpace(r.BatchNo),
			ProdDate:          r.ProdDate,
			ExpiryDate:        r.ExpiryDate,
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
			ProductURL:        strings.TrimSpace(r.ProductURL),
			Remark:            r.Remark,
		})
	}
	if err := s.validateLineLocations(ctx, locPairs); err != nil {
		return nil, decimal.Zero, pricing.DocResult{}, err
	}
	return out, totalQty, sumPricingLines(calcs), nil
}

// validateOrderOpenForReceipt 校验入库单关联的采购订单未关闭且已审核。
func (s *Service) validateOrderOpenForReceipt(txCtx context.Context, orderID *uuid.UUID) error {
	if orderID == nil || *orderID == uuid.Nil {
		return nil
	}
	var po model.PurOrder
	if err := pgdb.DB(txCtx).Select("id, closed, doc_status").Where("id = ?", *orderID).First(&po).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.BadRequest("关联采购订单不存在")
		}
		return err
	}
	if po.Closed {
		return httpx.BadRequestKey("pur.error.order_closed")
	}
	if po.DocStatus != docstate.Approved {
		return httpx.BadRequest("仅已审核的采购订单允许关联采购入库单")
	}
	return nil
}

// validateReceiptSourceConsistency 校验采购入库单与上游源单（采购收料单 / 采购订单）的一致性（严格模式：关联源单禁止混入无源行，锁定物料、计量单位与供应商）。
func (s *Service) validateReceiptSourceConsistency(txCtx context.Context, headOrderID, headReceiveID, headSupplierID *uuid.UUID, items []model.PurReceiptItem) error {
	// 1. 关联采购收料单一致性校验（含正式收料单与零散采购收料单）
	hasReceiveSource := headReceiveID != nil && *headReceiveID != uuid.Nil
	if !hasReceiveSource {
		for _, it := range items {
			if (it.ReceiveID != nil && *it.ReceiveID != uuid.Nil) || (it.ReceiveItemID != nil && *it.ReceiveItemID != uuid.Nil) {
				hasReceiveSource = true
				break
			}
		}
	}
	if hasReceiveSource {
		recLineIDs := make([]uuid.UUID, 0, len(items))
		seenRec := make(map[uuid.UUID]struct{}, len(items))
		for _, it := range items {
			if it.ReceiveItemID == nil || *it.ReceiveItemID == uuid.Nil {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联采购收料单行，关联源单的入库单禁止追加无源明细行", it.LineNo))
			}
			if _, ok := seenRec[*it.ReceiveItemID]; !ok {
				seenRec[*it.ReceiveItemID] = struct{}{}
				recLineIDs = append(recLineIDs, *it.ReceiveItemID)
			}
		}
		db := pgdb.DB(txCtx)
		var recLines []model.PurReceiveItem
		if err := db.Where("id IN ?", recLineIDs).Find(&recLines).Error; err != nil {
			return err
		}
		recLineMap := make(map[uuid.UUID]model.PurReceiveItem, len(recLines))
		recIDs := make([]uuid.UUID, 0, len(recLines))
		seenRecHead := make(map[uuid.UUID]struct{}, len(recLines))
		for _, rl := range recLines {
			recLineMap[rl.ID] = rl
			if _, ok := seenRecHead[rl.ReceiveID]; !ok {
				seenRecHead[rl.ReceiveID] = struct{}{}
				recIDs = append(recIDs, rl.ReceiveID)
			}
		}
		var receives []model.PurReceive
		if len(recIDs) > 0 {
			if err := db.Select("id, supplier_id, order_id, doc_status").Where("id IN ?", recIDs).Find(&receives).Error; err != nil {
				return err
			}
		}
		recMap := make(map[uuid.UUID]model.PurReceive, len(receives))
		for _, r := range receives {
			recMap[r.ID] = r
		}
		for _, it := range items {
			rl, ok := recLineMap[*it.ReceiveItemID]
			if !ok {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购收料单行不存在", it.LineNo))
			}
			if it.ReceiveID != nil && *it.ReceiveID != uuid.Nil && *it.ReceiveID != rl.ReceiveID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购收料单与收料单行不匹配", it.LineNo))
			}
			if it.ItemID != rl.ItemID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游采购收料单第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, rl.LineNo))
			}
			if it.UnitID != rl.UnitID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游采购收料单第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, rl.LineNo))
			}
			if rec, ok := recMap[rl.ReceiveID]; ok && rec.SupplierID != nil && *rec.SupplierID != uuid.Nil {
				if headSupplierID == nil || *headSupplierID == uuid.Nil || *rec.SupplierID != *headSupplierID {
					return httpx.BadRequest("入库单供应商与关联采购收料单供应商不一致，禁止修改供应商")
				}
			}
		}
	}

	// 2. 关联采购订单一致性校验
	hasSource := headOrderID != nil && *headOrderID != uuid.Nil
	if !hasSource {
		for _, it := range items {
			if (it.PoID != nil && *it.PoID != uuid.Nil) || (it.PoItemID != nil && *it.PoItemID != uuid.Nil) {
				hasSource = true
				break
			}
		}
	}
	if !hasSource {
		return nil
	}

	poLineIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if it.PoItemID == nil || *it.PoItemID == uuid.Nil {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联采购订单行，关联源单的入库单禁止追加无源明细行", it.LineNo))
		}
		if _, ok := seen[*it.PoItemID]; !ok {
			seen[*it.PoItemID] = struct{}{}
			poLineIDs = append(poLineIDs, *it.PoItemID)
		}
	}

	db := pgdb.DB(txCtx)
	var poLines []model.PurOrderItem
	if err := db.Where("id IN ?", poLineIDs).Find(&poLines).Error; err != nil {
		return err
	}
	poLineMap := make(map[uuid.UUID]model.PurOrderItem, len(poLines))
	orderIDs := make([]uuid.UUID, 0, len(poLines))
	seenOrder := make(map[uuid.UUID]struct{}, len(poLines))
	for _, pl := range poLines {
		poLineMap[pl.ID] = pl
		if _, ok := seenOrder[pl.OrderID]; !ok {
			seenOrder[pl.OrderID] = struct{}{}
			orderIDs = append(orderIDs, pl.OrderID)
		}
	}
	var orders []model.PurOrder
	if len(orderIDs) > 0 {
		if err := db.Select("id, supplier_id, closed, doc_status").Where("id IN ?", orderIDs).Find(&orders).Error; err != nil {
			return err
		}
	}
	orderMap := make(map[uuid.UUID]model.PurOrder, len(orders))
	for _, o := range orders {
		orderMap[o.ID] = o
	}

	for _, it := range items {
		pl, ok := poLineMap[*it.PoItemID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购订单行不存在", it.LineNo))
		}
		if it.PoID != nil && *it.PoID != uuid.Nil && *it.PoID != pl.OrderID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购订单与订单行不匹配", it.LineNo))
		}
		if it.ItemID != pl.ItemID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游采购订单第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, pl.LineNo))
		}
		if it.UnitID != pl.UnitID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游采购订单第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, pl.LineNo))
		}
		if po, ok := orderMap[pl.OrderID]; ok {
			if headSupplierID != nil && *headSupplierID != uuid.Nil && po.SupplierID != *headSupplierID {
				return httpx.BadRequest("入库单供应商与关联采购订单供应商不一致，禁止修改供应商")
			}
		}
	}
	return nil
}

// validateOverReceipt 检查入库单关联上游行（直推 PO 行或来源收料单行）的数量上限。
func (s *Service) validateOverReceipt(txCtx context.Context, excludeReceiptID uuid.UUID, items []model.PurReceiptItem) error {
	// 1. 来自收料单的行：校验对应收料单已审核、need_stock=true 且累计入库量不超过收料量
	recLineQty := make(map[uuid.UUID]decimal.Decimal)
	recLineIDs := make([]uuid.UUID, 0)
	// 2. 未经收料单直推 PO 的行：按 PO 容差校验（合并已存在收料单与直推入库单）
	poLineQty := make(map[uuid.UUID]decimal.Decimal)
	poLineIDs := make([]uuid.UUID, 0)
	for _, it := range items {
		if it.ReceiveItemID != nil && *it.ReceiveItemID != uuid.Nil {
			id := *it.ReceiveItemID
			if _, ok := recLineQty[id]; !ok {
				recLineIDs = append(recLineIDs, id)
			}
			recLineQty[id] = recLineQty[id].Add(it.Qty)
			continue
		}
		if it.PoItemID == nil || *it.PoItemID == uuid.Nil {
			continue
		}
		id := *it.PoItemID
		if _, ok := poLineQty[id]; !ok {
			poLineIDs = append(poLineIDs, id)
		}
		poLineQty[id] = poLineQty[id].Add(it.Qty)
	}

	db := pgdb.DB(txCtx)
	if len(recLineIDs) > 0 {
		var recLines []model.PurReceiveItem
		if err := db.Where("id IN ?", recLineIDs).Find(&recLines).Error; err != nil {
			return err
		}
		recLineMap := make(map[uuid.UUID]model.PurReceiveItem, len(recLines))
		recHeadIDs := make([]uuid.UUID, 0, len(recLines))
		for _, rl := range recLines {
			recLineMap[rl.ID] = rl
			recHeadIDs = append(recHeadIDs, rl.ReceiveID)
		}
		var unapprovedCnt int64
		if err := db.Model(&model.PurReceive{}).Where("id IN ? AND doc_status <> ?", recHeadIDs, docstate.Approved).Count(&unapprovedCnt).Error; err != nil {
			return err
		}
		if unapprovedCnt > 0 {
			return httpx.BadRequest("仅已审核的采购收料单允许生成采购入库单")
		}
		recTolPct := decimal.Zero
		if s.bill != nil {
			recTolPct = s.bill.ResolvePushTolerance(txCtx, "pur_receive_to_receipt", billtype.PurReceive, billtype.PurReceipt)
		}
		for id, curQty := range recLineQty {
			rl, ok := recLineMap[id]
			if !ok {
				return httpx.BadRequest("关联的采购收料单行不存在")
			}
			if !rl.NeedStock {
				return httpx.BadRequest("非入库物料行不允许生成采购入库单")
			}
			var otherQty decimal.Decimal
			q := db.Table("pur_receipt_item AS i").
				Select("COALESCE(SUM(i.qty), 0)").
				Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
				Where("h.deleted_at IS NULL AND h.doc_status <> ? AND i.receive_item_id = ?", docstate.Voided, id)
			if excludeReceiptID != uuid.Nil {
				q = q.Where("h.id <> ?", excludeReceiptID)
			}
			if err := q.Scan(&otherQty).Error; err != nil {
				return err
			}
			maxAllowed := rl.Qty.Mul(money.One.Add(recTolPct.Div(money.Hundred)))
			if otherQty.Add(curQty).GreaterThan(maxAllowed) {
				return httpx.BadRequest("入库数量超过来源采购收料单的可入库数量")
			}
		}
	}

	if len(poLineIDs) == 0 {
		return nil
	}

	tolPct := decimal.Zero
	if s.bill != nil {
		tolPct = s.bill.ResolvePushTolerance(txCtx, "pur_po_to_receipt", billtype.PurOrder, billtype.PurReceipt)
	}

	var poLines []model.PurOrderItem
	if err := db.Where("id IN ?", poLineIDs).Find(&poLines).Error; err != nil {
		return err
	}
	poLineMap := make(map[uuid.UUID]model.PurOrderItem, len(poLines))
	orderIDs := make([]uuid.UUID, 0, len(poLines))
	seenOrder := make(map[uuid.UUID]struct{}, len(poLines))
	for _, pl := range poLines {
		poLineMap[pl.ID] = pl
		if _, ok := seenOrder[pl.OrderID]; !ok {
			seenOrder[pl.OrderID] = struct{}{}
			orderIDs = append(orderIDs, pl.OrderID)
		}
	}
	if len(orderIDs) > 0 {
		var closedCnt int64
		if err := db.Model(&model.PurOrder{}).Where("id IN ? AND closed = true", orderIDs).Count(&closedCnt).Error; err != nil {
			return err
		}
		if closedCnt > 0 {
			return httpx.BadRequestKey("pur.error.order_closed")
		}
	}

	for id, curQty := range poLineQty {
		pl, ok := poLineMap[id]
		if !ok {
			return httpx.BadRequest("关联的采购订单行不存在")
		}
		if pl.Closed {
			return httpx.BadRequestKey("pur.error.order_closed")
		}
		var otherGrnQty decimal.Decimal
		q := db.Table("pur_receipt_item AS i").
			Select("COALESCE(SUM(i.qty), 0)").
			Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
			Where("h.deleted_at IS NULL AND h.doc_status <> ? AND i.receive_item_id IS NULL AND i.po_item_id = ?", docstate.Voided, id)
		if excludeReceiptID != uuid.Nil {
			q = q.Where("h.id <> ?", excludeReceiptID)
		}
		if err := q.Scan(&otherGrnQty).Error; err != nil {
			return err
		}
		var otherRecQty decimal.Decimal
		if err := db.Table("pur_receive_item AS i").
			Select("COALESCE(SUM(i.qty), 0)").
			Joins("JOIN pur_receive AS h ON h.id = i.receive_id").
			Where("h.deleted_at IS NULL AND h.doc_status <> ? AND i.po_item_id = ?", docstate.Voided, id).
			Scan(&otherRecQty).Error; err != nil {
			return err
		}
		maxAllowed := pl.Qty.Mul(money.One.Add(tolPct.Div(money.Hundred)))
		if otherGrnQty.Add(otherRecQty).Add(curQty).GreaterThan(maxAllowed) {
			return httpx.BadRequestKey("pur.error.over_receipt_exceeded")
		}
	}
	return nil
}

// CheckExtOrderMatch 外部订单号重复检查命中项。
type CheckExtOrderMatch struct {
	ID         uuid.UUID `json:"id"`
	BillNo     string    `json:"billNo"`
	BillDate   time.Time `json:"billDate"`
	DocStatus  string    `json:"docStatus"`
	ShopName   string    `json:"shopName,omitempty"`
	ExtOrderNo string    `json:"extOrderNo"`
}

// CheckExtOrderNo 检查当前租户内是否存在相同外部订单号的采购入库单（用于零散采购防重提醒）。
func (s *Service) CheckExtOrderNo(ctx context.Context, extOrderNo string, excludeID *uuid.UUID) ([]CheckExtOrderMatch, error) {
	extOrderNo = strings.TrimSpace(extOrderNo)
	if extOrderNo == "" {
		return []CheckExtOrderMatch{}, nil
	}
	db := pgdb.DB(ctx).Model(&model.PurReceipt{}).
		Select("id, bill_no, bill_date, doc_status, shop_name, ext_order_no").
		Where("ext_order_no = ?", extOrderNo)
	if excludeID != nil && *excludeID != uuid.Nil {
		db = db.Where("id <> ?", *excludeID)
	}
	var rows []CheckExtOrderMatch
	if err := db.Order("created_at DESC").Limit(10).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) normalizeAndValidateReceiptMode(ctx context.Context, req *SaveReceiptReq) (string, *uuid.UUID, error) {
	mode := strings.TrimSpace(req.PurchaseMode)
	if mode == "" {
		mode = model.PurchaseModeFormal
	}
	if !model.IsValidPurchaseMode(mode) {
		return "", nil, httpx.BadRequest("无效的采购入库模式，仅支持 formal / sporadic")
	}
	hasPO := req.OrderID != nil && *req.OrderID != uuid.Nil
	if !hasPO {
		for _, it := range req.Items {
			if (it.PoID != nil && *it.PoID != uuid.Nil) || (it.PoItemID != nil && *it.PoItemID != uuid.Nil) {
				hasPO = true
				break
			}
		}
	}
	if mode == model.PurchaseModeSporadic && hasPO {
		return "", nil, httpx.BadRequest("零散采购模式不可关联采购订单")
	}
	if mode == model.PurchaseModeSporadic && (req.ReceiveID == nil || *req.ReceiveID == uuid.Nil) {
		return "", nil, httpx.BadRequest("零散采购请统一从采购收料单发起，审核后再下推采购入库单")
	}
	var supID *uuid.UUID
	if req.SupplierID != nil && *req.SupplierID != uuid.Nil {
		id := *req.SupplierID
		supID = &id
	}
	if mode == model.PurchaseModeFormal {
		if supID == nil {
			return "", nil, httpx.BadRequest("正式采购入库单必须选择供应商")
		}
		if _, err := s.validateSupplierActive(ctx, *supID); err != nil {
			return "", nil, err
		}
	} else {
		if supID != nil {
			if _, err := s.validateSupplierActive(ctx, *supID); err != nil {
				return "", nil, err
			}
		} else if strings.TrimSpace(req.PlatformType) == "" && strings.TrimSpace(req.ShopName) == "" {
			return "", nil, httpx.BadRequest("零散采购未选择供应商时，请至少填写采购渠道或店铺/门店名称")
		}
	}
	return mode, supID, nil
}

func cleanOptUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	v := *id
	return &v
}

func (s *Service) CreateReceipt(ctx context.Context, req SaveReceiptReq) (*ReceiptDetailResp, error) {
	purchaseMode, supID, err := s.normalizeAndValidateReceiptMode(ctx, &req)
	if err != nil {
		return nil, err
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
	billNo, err := s.nextCode(ctx, billtype.PurReceipt, "GRN")
	if err != nil {
		return nil, err
	}

	head := model.PurReceipt{
		BillNo:        billNo,
		BillDate:      billDate.Truncate(24 * time.Hour),
		SupplierID:    supID,
		WarehouseID:   req.WarehouseID,
		OrderID:       cleanOptUUID(req.OrderID),
		ReceiveID:     cleanOptUUID(req.ReceiveID),
		PurchaseMode:  purchaseMode,
		PlatformType:  strings.TrimSpace(req.PlatformType),
		ShopName:      strings.TrimSpace(req.ShopName),
		ExtOrderNo:    strings.TrimSpace(req.ExtOrderNo),
		TrackingNo:    strings.TrimSpace(req.TrackingNo),
		BuyerID:       cleanOptUUID(req.BuyerID),
		CurrencyCode:  currencyCode,
		ExchangeRate:  exchangeRate,
		TaxIncluded:   taxIncluded,
		SourceChannel: ch,
		DocStatus:     docstate.Draft,
		ExecStatus:    docstate.ExecNone,
		Remark:        req.Remark,
		Version:       1,
	}
	head.ID = pgdb.NewID()

	items, totalQty, totals, err := s.buildReceiptItems(ctx, head.ID, head.WarehouseID, taxIncluded, exchangeRate, deductible, req.Items)
	if err != nil {
		return nil, err
	}
	if err := s.checkReceiptBatchDuplicates(ctx, uuid.Nil, items); err != nil {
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
		if it.ReceiveID != nil && it.ReceiveItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurReceive,
				SrcID:     *it.ReceiveID,
				SrcLineID: *it.ReceiveItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_receive_to_receipt",
			})
		} else if it.PoID != nil && it.PoItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurOrder,
				SrcID:     *it.PoID,
				SrcLineID: *it.PoItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_po_to_receipt",
			})
		}
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := s.validateOrderOpenForReceipt(txCtx, head.OrderID); err != nil {
			return err
		}
		if err := s.validateReceiptSourceConsistency(txCtx, head.OrderID, head.ReceiveID, head.SupplierID, items); err != nil {
			return err
		}
		if err := s.validateOverReceipt(txCtx, uuid.Nil, items); err != nil {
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
			if err := s.bill.Link(txCtx, billtype.PurReceipt, head.ID, head.DocStatus, links); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, head.ID)
}

func (s *Service) UpdateReceipt(ctx context.Context, id uuid.UUID, req SaveReceiptReq) (*ReceiptDetailResp, error) {
	purchaseMode, supID, err := s.normalizeAndValidateReceiptMode(ctx, &req)
	if err != nil {
		return nil, err
	}
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	var head model.PurReceipt
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var oldItems []model.PurReceiptItem
	if err := pgdb.DB(ctx).Where("receipt_id = ?", id).Find(&oldItems).Error; err != nil {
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

	items, totalQty, totals, err := s.buildReceiptItems(ctx, id, req.WarehouseID, taxIncluded, exchangeRate, deductible, req.Items)
	if err != nil {
		return nil, err
	}
	if err := s.checkReceiptBatchDuplicates(ctx, id, items); err != nil {
		return nil, err
	}
	headWhID := req.WarehouseID
	if headWhID == uuid.Nil && len(items) > 0 {
		headWhID = items[0].WarehouseID
	}

	reqOrderID := cleanOptUUID(req.OrderID)
	if head.OrderID != nil && *head.OrderID != uuid.Nil {
		if reqOrderID == nil || *reqOrderID != *head.OrderID {
			return nil, httpx.BadRequest("已关联采购订单的入库单禁止解除或变更源采购订单")
		}
	}
	reqReceiveID := cleanOptUUID(req.ReceiveID)
	if head.ReceiveID != nil && *head.ReceiveID != uuid.Nil {
		if reqReceiveID == nil || *reqReceiveID != *head.ReceiveID {
			return nil, httpx.BadRequest("已关联采购收料单的入库单禁止解除或变更源采购收料单")
		}
	}

	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.ReceiveID != nil && it.ReceiveItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurReceive,
				SrcID:     *it.ReceiveID,
				SrcLineID: *it.ReceiveItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_receive_to_receipt",
			})
		} else if it.PoID != nil && it.PoItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurOrder,
				SrcID:     *it.PoID,
				SrcLineID: *it.PoItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_po_to_receipt",
			})
		}
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var oldItems []model.PurReceiptItem
		if err := db.Where("receipt_id = ?", id).Order("line_no ASC").Find(&oldItems).Error; err != nil {
			return err
		}
		oldSnaps := make([]mergedLineSnapshot, 0, len(oldItems))
		for _, oi := range oldItems {
			oldSnaps = append(oldSnaps, mergedLineSnapshot{ID: oi.ID, LineNo: oi.LineNo, ItemID: oi.ItemID, UnitID: oi.UnitID, Qty: oi.Qty})
		}
		newSnaps := make([]mergedLineSnapshot, 0, len(items))
		for _, ni := range items {
			newSnaps = append(newSnaps, mergedLineSnapshot{
				ID: ni.ID, LineNo: ni.LineNo, ItemID: ni.ItemID, UnitID: ni.UnitID, Qty: ni.Qty,
				HasLink: (ni.ReceiveItemID != nil && *ni.ReceiveItemID != uuid.Nil) || (ni.PoItemID != nil && *ni.PoItemID != uuid.Nil),
			})
		}
		mergedLinks, mergedLineSet, err := s.preserveMergedLineLinks(txCtx, billtype.PurReceipt, id, oldSnaps, newSnaps)
		if err != nil {
			return err
		}
		checkItems := make([]model.PurReceiptItem, 0, len(items))
		for _, it := range items {
			if !mergedLineSet[it.ID] {
				checkItems = append(checkItems, it)
			}
		}
		allLinks := append(append([]billapi.LinkInput(nil), links...), mergedLinks...)

		if err := s.validateOrderOpenForReceipt(txCtx, reqOrderID); err != nil {
			return err
		}
		if len(checkItems) > 0 {
			if err := s.validateReceiptSourceConsistency(txCtx, reqOrderID, reqReceiveID, supID, checkItems); err != nil {
				return err
			}
			if err := s.validateOverReceipt(txCtx, id, checkItems); err != nil {
				return err
			}
		}
		if err := db.Model(&model.PurReceipt{}).Where("id = ?", id).Updates(map[string]any{
			"bill_date":             billDate.Truncate(24 * time.Hour),
			"supplier_id":           supID,
			"warehouse_id":          headWhID,
			"order_id":              cleanOptUUID(req.OrderID),
			"receive_id":            cleanOptUUID(req.ReceiveID),
			"purchase_mode":         purchaseMode,
			"platform_type":         strings.TrimSpace(req.PlatformType),
			"shop_name":             strings.TrimSpace(req.ShopName),
			"ext_order_no":          strings.TrimSpace(req.ExtOrderNo),
			"tracking_no":           strings.TrimSpace(req.TrackingNo),
			"buyer_id":              cleanOptUUID(req.BuyerID),
			"currency_code":         currencyCode,
			"exchange_rate":         exchangeRate,
			"tax_included":          taxIncluded,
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
		if err := db.Where("receipt_id = ?", id).Delete(&model.PurReceiptItem{}).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if len(allLinks) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurReceipt, id, head.DocStatus, allLinks); err != nil {
					return err
				}
			} else {
				if err := s.bill.UnlinkTarget(txCtx, billtype.PurReceipt, id); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, id)
}

func (s *Service) DeleteReceipt(ctx context.Context, id uuid.UUID) error {
	var head model.PurReceipt
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	var items []model.PurReceiptItem
	if err := pgdb.DB(ctx).Where("receipt_id = ?", id).Find(&items).Error; err != nil {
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
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurReceipt, id); err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Delete(&model.PurReceipt{}, "id = ?", id).Error
	})
}

// PushOrderToReceipt 由已审核且未关闭的采购订单下推生成采购入库单草稿。
func (s *Service) PushOrderToReceipt(ctx context.Context, poID uuid.UUID, req PushOrderToReceiptReq) (*ReceiptDetailResp, error) {
	db := pgdb.DB(ctx)
	var po model.PurOrder
	if err := db.Where("id = ?", poID).First(&po).Error; err != nil {
		return nil, err
	}
	if po.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核的采购订单允许下推采购入库单")
	}
	if po.Closed {
		return nil, httpx.BadRequestKey("pur.error.order_closed")
	}
	var poItems []model.PurOrderItem
	if err := db.Where("order_id = ?", poID).Order("line_no ASC").Find(&poItems).Error; err != nil {
		return nil, err
	}
	poItemMap := make(map[uuid.UUID]model.PurOrderItem, len(poItems))
	itemIDs := make([]uuid.UUID, 0, len(poItems))
	for _, it := range poItems {
		poItemMap[it.ID] = it
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}

	whID := req.WarehouseID
	if whID == uuid.Nil && po.WarehouseID != nil {
		whID = *po.WarehouseID
	}

	receiptItems := make([]ReceiptItemReq, 0)
	if len(req.Lines) > 0 {
		for _, l := range req.Lines {
			pi, ok := poItemMap[l.PoItemID]
			if !ok {
				return nil, httpx.BadRequest("采购订单明细行不存在")
			}
			if pi.Closed {
				return nil, httpx.BadRequestKey("pur.error.order_closed")
			}
			qty := l.Qty
			if qty.LessThanOrEqual(decimal.Zero) {
				qty = pi.Qty.Sub(pi.LinkedQty)
			}
			if qty.LessThanOrEqual(decimal.Zero) {
				continue
			}
			poIDCopy := po.ID
			poItemIDCopy := pi.ID
			info := itemMap[pi.ItemID]
			if s.mdm != nil && !info.NeedStock {
				return nil, httpx.BadRequest("非入库物料不允许直接下推采购入库单，请下推采购收料单")
			}
			lineWh := resolveLineWarehouse(l.WarehouseID, nil, uuid.Nil)
			if lineWh == uuid.Nil {
				lineWh = resolveLineWarehouse(pi.WarehouseID, info.DefaultWhID, whID)
			}
			if lineWh == uuid.Nil {
				return nil, httpx.BadRequest("请指定收货仓库")
			}
			receiptItems = append(receiptItems, ReceiptItemReq{
				PoID:         &poIDCopy,
				PoItemID:     &poItemIDCopy,
				ItemID:       pi.ItemID,
				UnitID:       pi.UnitID,
				Qty:          qty,
				WarehouseID:  &lineWh,
				LocationID:   l.LocationID,
				BatchNo:      l.BatchNo,
				ProdDate:     l.ProdDate,
				ExpiryDate:   l.ExpiryDate,
				SerialNos:    l.SerialNos,
				SerialPoolID: l.SerialPoolID,
				Price:        pi.Price,
				TaxRate:      pi.TaxRate,
				PriceWithTax: pi.PriceWithTax,
				Remark:       pi.Remark,
			})
		}
	} else {
		for _, pi := range poItems {
			rem := pi.Qty.Sub(pi.LinkedQty)
			if pi.Closed || rem.LessThanOrEqual(decimal.Zero) {
				continue
			}
			poIDCopy := po.ID
			poItemIDCopy := pi.ID
			info := itemMap[pi.ItemID]
			if s.mdm != nil && !info.NeedStock {
				continue
			}
			lineWh := resolveLineWarehouse(pi.WarehouseID, info.DefaultWhID, whID)
			if lineWh == uuid.Nil {
				return nil, httpx.BadRequest("请指定收货仓库")
			}
			receiptItems = append(receiptItems, ReceiptItemReq{
				PoID:         &poIDCopy,
				PoItemID:     &poItemIDCopy,
				ItemID:       pi.ItemID,
				UnitID:       pi.UnitID,
				Qty:          rem,
				WarehouseID:  &lineWh,
				Price:        pi.Price,
				TaxRate:      pi.TaxRate,
				PriceWithTax: pi.PriceWithTax,
				Remark:       pi.Remark,
			})
		}
	}

	if len(receiptItems) == 0 {
		return nil, httpx.BadRequest("没有可下推入库的采购订单明细（非入库物料请下推采购收料单）")
	}

	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	remark := req.Remark
	if remark == "" {
		remark = fmt.Sprintf("由采购订单 %s 下推入库", po.BillNo)
	}
	taxIncluded := po.TaxIncluded
	supID := po.SupplierID
	return s.CreateReceipt(ctx, SaveReceiptReq{
		BillDate:      billDate,
		SupplierID:    &supID,
		WarehouseID:   whID,
		OrderID:       &po.ID,
		PurchaseMode:  model.PurchaseModeFormal,
		CurrencyCode:  po.CurrencyCode,
		ExchangeRate:  po.ExchangeRate,
		TaxIncluded:   &taxIncluded,
		SourceChannel: docstate.ChannelPush,
		Remark:        remark,
		Items:         receiptItems,
	})
}

// AuditReceipt 审核采购入库单：L4 仓库权限校验后交由 bill 引擎审核，
// 过账（inv.Post）与反写等业务效果在 onReceiptApprove 中同事务完成。
func (s *Service) AuditReceipt(ctx context.Context, id uuid.UUID) (*ReceiptDetailResp, error) {
	var head model.PurReceipt
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurReceiptItem
	if err := pgdb.DB(ctx).Where("receipt_id = ?", id).Find(&items).Error; err != nil {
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
		BillType: billtype.PurReceipt,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, id)
}

// UnauditReceipt 反审核采购入库单：冲销过账并回退上游反写。
func (s *Service) UnauditReceipt(ctx context.Context, id uuid.UUID) (*ReceiptDetailResp, error) {
	var head model.PurReceipt
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurReceiptItem
	if err := pgdb.DB(ctx).Where("receipt_id = ?", id).Find(&items).Error; err != nil {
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
		BillType: billtype.PurReceipt,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReceipt(ctx, id)
}

// onReceiptApprove 采购入库审核生效的同事务业务效果：inv.Post(in) 过账、准时交货指标、实际入库金额反写。
func (s *Service) checkReceiptBatchDuplicates(ctx context.Context, excludeID uuid.UUID, items []model.PurReceiptItem) error {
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
	return s.inv.CheckDuplicateInboundBatches(ctx, billtype.PurReceipt, excludeID, lines)
}

func (s *Service) checkReceiptInspection(ctx context.Context, head model.PurReceipt, items []model.PurReceiptItem) error {
	if s.mdm == nil || s.inspectGuard == nil || len(items) == 0 {
		return nil
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if _, ok := seen[it.ItemID]; !ok {
			seen[it.ItemID] = struct{}{}
			itemIDs = append(itemIDs, it.ItemID)
		}
	}
	itemMap, err := s.mdm.GetItems(ctx, itemIDs)
	if err != nil {
		return err
	}
	inspectLines := make([]purapi.ReceiptInspectLine, 0)
	for i, it := range items {
		info, ok := itemMap[it.ItemID]
		if !ok || !info.NeedInspect {
			continue
		}
		lineNo := it.LineNo
		if lineNo <= 0 {
			lineNo = i + 1
		}
		inspectLines = append(inspectLines, purapi.ReceiptInspectLine{
			LineNo:   lineNo,
			ItemID:   it.ItemID,
			ItemCode: info.ItemCode,
			ItemName: info.ItemName,
			BatchNo:  strings.TrimSpace(it.BatchNo),
			Qty:      it.Qty,
		})
	}
	if len(inspectLines) == 0 {
		return nil
	}
	return s.inspectGuard(ctx, head.ID, head.BillNo, inspectLines)
}

func (s *Service) onReceiptApprove(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var head model.PurReceipt
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	var items []model.PurReceiptItem
	if err := db.Where("receipt_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return httpx.BadRequest("采购入库单明细不能为空")
	}
	if err := s.validateOverReceipt(txCtx, id, items); err != nil {
		return err
	}
	if err := s.checkReceiptBatchDuplicates(txCtx, id, items); err != nil {
		return err
	}
	if err := s.checkReceiptInspection(txCtx, head, items); err != nil {
		return err
	}
	nextSeq := head.PostSeq + 1

	// 1. 同事务调用 inv.Post(in) 过账入库
	if s.inv != nil {
		postLines := make([]invapi.PostLine, 0, len(items))
		for _, it := range items {
			var supIDPtr *uuid.UUID
			if head.SupplierID != nil && *head.SupplierID != uuid.Nil {
				sid := *head.SupplierID
				supIDPtr = &sid
			}
			amtWithTaxLocal := it.BaseAmountWithTax
			taxAmtLocal := amtWithTaxLocal.Sub(it.BaseAmount)
			unitCostWithTax := decimal.Zero
			if it.BaseQty.IsPositive() {
				unitCostWithTax = money.RoundPrice(amtWithTaxLocal.Div(it.BaseQty))
			}
			postLines = append(postLines, invapi.PostLine{
				BillLineID:      it.ID,
				Direction:       invapi.DirectionIn,
				WarehouseID:     it.WarehouseID,
				LocationID:      it.LocationID,
				ItemID:          it.ItemID,
				BatchID:         invapi.ZeroUUID,
				BatchNo:         it.BatchNo,
				ProdDate:        it.ProdDate,
				ExpiryDate:      it.ExpiryDate,
				SupplierID:      supIDPtr,
				StockStatus:     invapi.StockStatusNormal,
				Qty:             it.BaseQty,
				UnitCost:        it.InvUnitCost,
				Amount:          it.InvAmount,
				TaxRate:         it.TaxRate,
				UnitCostWithTax: unitCostWithTax,
				TaxAmount:       taxAmtLocal,
				AmountWithTax:   amtWithTaxLocal,
				SerialPoolID:    uuidPtrValue(it.SerialPoolID),
				Remark:          it.Remark,
			})
		}
		if _, err := s.inv.Post(txCtx, invapi.PostCmd{
			BillType: billtype.PurReceipt,
			BillID:   head.ID,
			BillNo:   head.BillNo,
			BillDate: head.BillDate,
			PostSeq:  nextSeq,
			Lines:    postLines,
		}); err != nil {
			return err
		}
	}

	// 2. 记录准时交货指标（供 WP-18 供应商信誉度评分）
	poIDs := make([]uuid.UUID, 0)
	poItemIDs := make([]uuid.UUID, 0)
	for _, it := range items {
		if it.PoID != nil && *it.PoID != uuid.Nil {
			poIDs = append(poIDs, *it.PoID)
		}
		if it.PoItemID != nil && *it.PoItemID != uuid.Nil {
			poItemIDs = append(poItemIDs, *it.PoItemID)
		}
	}
	var headOnTime *bool
	if len(poItemIDs) > 0 {
		var poLines []model.PurOrderItem
		_ = db.Where("id IN ?", poItemIDs).Find(&poLines).Error
		expMap := make(map[uuid.UUID]*time.Time, len(poLines))
		for _, pl := range poLines {
			expMap[pl.ID] = pl.ExpectedDate
		}
		allOnTime := true
		hasAnyExp := false
		for _, it := range items {
			if it.PoItemID == nil {
				continue
			}
			exp := expMap[*it.PoItemID]
			if exp == nil {
				continue
			}
			hasAnyExp = true
			ot := !head.BillDate.After(exp.Truncate(24 * time.Hour))
			if !ot {
				allOnTime = false
			}
			_ = db.Model(&model.PurReceiptItem{}).Where("id = ?", it.ID).Update("on_time", ot).Error
		}
		if hasAnyExp {
			headOnTime = &allOnTime
		}
	}

	// 3. 过账序号与准时交货标记（单据状态与审核人由 bill 引擎写入）
	if err := db.Model(&model.PurReceipt{}).Where("id = ?", id).Updates(map[string]any{
		"post_seq":         nextSeq,
		"on_time_delivery": headOnTime,
	}).Error; err != nil {
		return err
	}

	// 4. 上游 PO 实际入库金额回算（executed_qty 反写由 bill.Execute 完成）
	return s.recalcOrderActuals(txCtx, poIDs)
}

// onReceiptUnaudit 采购入库反审核的同事务业务效果：inv.Reverse 冲销并回算 PO 实际金额。
func (s *Service) onReceiptUnaudit(txCtx context.Context, id uuid.UUID) error {
	var head model.PurReceipt
	if err := pgdb.DB(txCtx).Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	if s.inv != nil && head.PostSeq > 0 {
		if _, err := s.inv.Reverse(txCtx, billtype.PurReceipt, head.ID, head.PostSeq); err != nil {
			return err
		}
	}
	var items []model.PurReceiptItem
	if err := pgdb.DB(txCtx).Where("receipt_id = ?", id).Find(&items).Error; err != nil {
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

// beforeReceiptUnaudit 反审核前守卫：兜底检查是否已被未删除的退料单引用。
func (s *Service) beforeReceiptUnaudit(ctx context.Context, id uuid.UUID) error {
	var retCount int64
	if err := pgdb.DB(ctx).Table("pur_return_item AS i").
		Joins("JOIN pur_return AS h ON h.id = i.return_id").
		Where("h.deleted_at IS NULL AND i.receipt_id = ?", id).
		Count(&retCount).Error; err != nil {
		return err
	}
	if retCount > 0 {
		return httpx.BadRequestKey("pur.error.has_downstream")
	}
	return nil
}

// ============================================================================
// bill.SourceProvider 实现：pur_receipt（供采购退料单反写 returned_qty）
// ============================================================================

type receiptSourceProvider struct{}

func (p *receiptSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	if len(lineIDs) == 0 {
		return map[uuid.UUID]billapi.SourceLineInfo{}, nil
	}
	var lines []model.PurReceiptItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{
			SrcID:  l.ReceiptID,
			LineID: l.ID,
			LineNo: l.LineNo,
			ItemID: l.ItemID,
			UnitID: l.UnitID,
			Qty:    l.Qty,
		}
	}
	return out, nil
}

func (p *receiptSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	db := pgdb.DB(txCtx)
	receiptIDs := make(map[uuid.UUID]struct{})
	for _, it := range items {
		if err := db.Model(&model.PurReceiptItem{}).Where("id = ?", it.SrcLineID).Updates(map[string]any{
			"linked_qty":   it.LinkedQty,
			"returned_qty": it.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		receiptIDs[it.SrcID] = struct{}{}
	}
	for rid := range receiptIDs {
		var lines []model.PurReceiptItem
		if err := db.Where("receipt_id = ?", rid).Find(&lines).Error; err != nil {
			return err
		}
		allDone := len(lines) > 0
		anyExec := false
		for _, l := range lines {
			if l.ReturnedQty.GreaterThan(decimal.Zero) {
				anyExec = true
			}
			if l.ReturnedQty.LessThan(l.Qty) {
				allDone = false
			}
		}
		status := docstate.ExecNone
		if allDone {
			status = docstate.ExecDone
		} else if anyExec {
			status = docstate.ExecPartial
		}
		if err := db.Model(&model.PurReceipt{}).Where("id = ?", rid).Update("exec_status", status).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *receiptSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var head model.PurReceipt
	err := pgdb.DB(ctx).Where("id = ?", billID).First(&head).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 入库单审核即过账，exec_status 仅记录退料回流进度，不参与统一状态（见 docs/供应链单据统一状态定义.md §4.5）
	proj := docstate.Project(billtype.PurReceipt, docstate.Facts{
		DocStatus: head.DocStatus,
	})
	return &billapi.DocSummary{
		BillType:      billtype.PurReceipt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		DocStatus:     head.DocStatus,
		ExecStatus:    head.ExecStatus,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: head.BaseAmountWithTax.StringFixed(2),
		TotalQty:      head.TotalQty.String(),
		Remark:        head.Remark,
	}, nil
}

func uuidPtrValue(p *uuid.UUID) uuid.UUID {
	if p == nil {
		return uuid.Nil
	}
	return *p
}

// ListReceiptOptions 返回精简只读采购入库单列表（供 QMS IQC 等业务模块下拉选择，不含价格等敏感列）。
func (s *Service) ListReceiptOptions(ctx context.Context, keyword string, limit int) ([]purapi.ReceiptOption, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	q := pgdb.DB(ctx).Model(&model.PurReceipt{}).
		Where("doc_status <> ?", docstate.Voided)
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("bill_no ILIKE ?", "%"+kw+"%")
	}
	var heads []model.PurReceipt
	if err := q.Order("created_at DESC").Limit(limit).Find(&heads).Error; err != nil {
		return nil, err
	}
	if len(heads) == 0 {
		return []purapi.ReceiptOption{}, nil
	}
	supIDs := make([]uuid.UUID, 0, len(heads))
	seen := make(map[uuid.UUID]struct{}, len(heads))
	for _, h := range heads {
		if h.SupplierID == nil || *h.SupplierID == uuid.Nil {
			continue
		}
		if _, ok := seen[*h.SupplierID]; !ok {
			seen[*h.SupplierID] = struct{}{}
			supIDs = append(supIDs, *h.SupplierID)
		}
	}
	var partners map[uuid.UUID]mdmapi.PartnerInfo
	if len(supIDs) > 0 {
		partners, _ = s.mdm.GetPartners(ctx, mdmapi.PartnerTypeSupplier, supIDs)
	}
	out := make([]purapi.ReceiptOption, 0, len(heads))
	for _, h := range heads {
		supID := uuidPtrValue(h.SupplierID)
		opt := purapi.ReceiptOption{
			ID:         h.ID,
			BillNo:     h.BillNo,
			SupplierID: supID,
			DocStatus:  h.DocStatus,
		}
		if supID != uuid.Nil {
			if p, ok := partners[supID]; ok {
				opt.SupplierCode = p.Code
				opt.SupplierName = p.Name
			}
		}
		out = append(out, opt)
	}
	return out, nil
}

// GetReceiptOption 查询单张采购入库单及其明细的精简只读选项（供 QMS IQC 选单带出物料/批次/数量）。
func (s *Service) GetReceiptOption(ctx context.Context, id uuid.UUID) (*purapi.ReceiptOption, error) {
	var head model.PurReceipt
	err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []model.PurReceiptItem
	if err := pgdb.DB(ctx).Where("receipt_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	itemMap, _ := s.mdm.GetItems(ctx, itemIDs)
	supID := uuidPtrValue(head.SupplierID)
	var partner *mdmapi.PartnerInfo
	if supID != uuid.Nil {
		partner, _ = s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, supID)
	}

	opt := &purapi.ReceiptOption{
		ID:         head.ID,
		BillNo:     head.BillNo,
		SupplierID: supID,
		DocStatus:  head.DocStatus,
		Lines:      make([]purapi.ReceiptLineOption, 0, len(items)),
	}
	if partner != nil {
		opt.SupplierCode = partner.Code
		opt.SupplierName = partner.Name
	}
	for _, it := range items {
		line := purapi.ReceiptLineOption{
			ID:      it.ID,
			LineNo:  it.LineNo,
			ItemID:  it.ItemID,
			BatchNo: it.BatchNo,
			Qty:     it.Qty,
		}
		if info, ok := itemMap[it.ItemID]; ok {
			line.ItemCode = info.ItemCode
			line.ItemName = info.ItemName
			line.UnitName = info.BaseUnitName
			line.NeedInspect = info.NeedInspect
		}
		opt.Lines = append(opt.Lines, line)
	}
	return opt, nil
}
