package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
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
	"gorm.io/gorm/clause"
)

// ============================================================================
// 采购收料单（pur_receive）：可选环节，区分入库/非入库物料 + 零散采购统一入口
// ============================================================================

type ReceiveQuery struct {
	BillNo       string
	SupplierID   *uuid.UUID
	OrderID      *uuid.UUID
	PurchaseMode string
	PlatformType string
	ExtOrderNo   string
	ShopName     string
	NeedStock    string // "" | "true" | "false"
	DocStatus    string
	Status       string
	Page         int
	PageSize     int
}

type ReceiveItemReq struct {
	PoID          *uuid.UUID      `json:"poId"`
	PoItemID      *uuid.UUID      `json:"poItemId"`
	ItemID        uuid.UUID       `json:"itemId" binding:"required"`
	UnitID        uuid.UUID       `json:"unitId"`
	NeedStock     *bool           `json:"needStock"`
	Qty           decimal.Decimal `json:"qty"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	ReceiveDeptID *uuid.UUID      `json:"receiveDeptId"`
	ReceiverID    *uuid.UUID      `json:"receiverId"`
	Price         decimal.Decimal `json:"price"`
	TaxRate       decimal.Decimal `json:"taxRate"`
	PriceWithTax  decimal.Decimal `json:"priceWithTax"`
	ProductURL    string          `json:"productUrl"`
	Remark        string          `json:"remark"`
}

type SaveReceiveReq struct {
	BillDate      time.Time        `json:"billDate"`
	SupplierID    *uuid.UUID       `json:"supplierId"`
	OrderID       *uuid.UUID       `json:"orderId"`
	WarehouseID   *uuid.UUID       `json:"warehouseId"`
	ReceiveDeptID *uuid.UUID       `json:"receiveDeptId"`
	ReceiverID    *uuid.UUID       `json:"receiverId"`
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
	Items         []ReceiveItemReq `json:"items" binding:"required,min=1"`
}

type PushOrderToReceiveLineReq struct {
	PoItemID      uuid.UUID       `json:"poItemId" binding:"required"`
	Qty           decimal.Decimal `json:"qty"`
	NeedStock     *bool           `json:"needStock"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	ReceiveDeptID *uuid.UUID      `json:"receiveDeptId"`
	ReceiverID    *uuid.UUID      `json:"receiverId"`
}

type PushOrderToReceiveReq struct {
	BillDate      time.Time                   `json:"billDate"`
	WarehouseID   *uuid.UUID                  `json:"warehouseId"`
	ReceiveDeptID *uuid.UUID                  `json:"receiveDeptId"`
	ReceiverID    *uuid.UUID                  `json:"receiverId"`
	Remark        string                      `json:"remark"`
	Lines         []PushOrderToReceiveLineReq `json:"lines"`
}

type PushReceiveToReceiptLineReq struct {
	ReceiveItemID uuid.UUID       `json:"receiveItemId" binding:"required"`
	Qty           decimal.Decimal `json:"qty"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	LocationID    *uuid.UUID      `json:"locationId"`
	BatchNo       string          `json:"batchNo"`
	ProdDate      *time.Time      `json:"prodDate"`
	ExpiryDate    *time.Time      `json:"expiryDate"`
	SerialNos     []string        `json:"serialNos"`
	SerialPoolID  *uuid.UUID      `json:"serialPoolId"`
}

type PushReceiveToReceiptReq struct {
	BillDate    time.Time                     `json:"billDate"`
	WarehouseID uuid.UUID                     `json:"warehouseId"`
	Remark      string                        `json:"remark"`
	Lines       []PushReceiveToReceiptLineReq `json:"lines"`
}

type ReceiveItemView struct {
	ID                uuid.UUID        `json:"id"`
	ReceiveID         uuid.UUID        `json:"receiveId"`
	LineNo            int              `json:"lineNo"`
	PoID              *uuid.UUID       `json:"poId,omitempty"`
	PoItemID          *uuid.UUID       `json:"poItemId,omitempty"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	NeedStock         bool             `json:"needStock"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	StockedQty        decimal.Decimal  `json:"stockedQty"`
	RemainStockQty    decimal.Decimal  `json:"remainStockQty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	ReceiveDeptID     *uuid.UUID       `json:"receiveDeptId,omitempty"`
	ReceiveDeptName   string           `json:"receiveDeptName,omitempty"`
	ReceiverID        *uuid.UUID       `json:"receiverId,omitempty"`
	ReceiverName      string           `json:"receiverName,omitempty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OnTime            *bool            `json:"onTime,omitempty"`
	ProductURL        string           `json:"productUrl,omitempty"`
	Remark            string           `json:"remark"`
}

type ReceiveView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	SupplierID         *uuid.UUID       `json:"supplierId,omitempty"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	OrderID            *uuid.UUID       `json:"orderId,omitempty"`
	OrderBillNo        string           `json:"orderBillNo,omitempty"`
	WarehouseID        *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	ReceiveDeptID      *uuid.UUID       `json:"receiveDeptId,omitempty"`
	ReceiveDeptName    string           `json:"receiveDeptName,omitempty"`
	ReceiverID         *uuid.UUID       `json:"receiverId,omitempty"`
	ReceiverName       string           `json:"receiverName,omitempty"`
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
	TotalQty           decimal.Decimal  `json:"totalQty"`
	StockQty           decimal.Decimal  `json:"stockQty"`
	NonStockQty        decimal.Decimal  `json:"nonStockQty"`
	RemainStockQty     decimal.Decimal  `json:"remainStockQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount         *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OnTimeDelivery     *bool            `json:"onTimeDelivery,omitempty"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
}

type ReceiveDetailResp struct {
	ReceiveView
	auditmeta.Names
	Items []ReceiveItemView `json:"items"`
}

func (s *Service) toReceiveView(r model.PurReceive, supMap map[uuid.UUID]mdmapi.PartnerInfo, whMap map[uuid.UUID]mdmapi.WarehouseInfo) ReceiveView {
	proj := docstate.Project(billtype.PurReceive, docstate.Facts{
		DocStatus:  r.DocStatus,
		ExecStatus: r.ExecStatus,
	})
	v := ReceiveView{
		ID:                 r.ID,
		BillNo:             r.BillNo,
		BillDate:           r.BillDate,
		SupplierID:         r.SupplierID,
		OrderID:            r.OrderID,
		WarehouseID:        r.WarehouseID,
		ReceiveDeptID:      r.ReceiveDeptID,
		ReceiverID:         r.ReceiverID,
		PurchaseMode:       r.PurchaseMode,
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
		TotalQty:           r.TotalQty,
		StockQty:           r.StockQty,
		NonStockQty:        r.NonStockQty,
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
	if r.SupplierID != nil {
		if sup, ok := supMap[*r.SupplierID]; ok {
			v.SupplierCode = sup.Code
			v.SupplierName = sup.Name
		}
	}
	if r.WarehouseID != nil {
		if wh, ok := whMap[*r.WarehouseID]; ok {
			v.WarehouseName = wh.WhName
		}
	}
	return v
}

func (s *Service) ListReceives(ctx context.Context, q ReceiveQuery) ([]ReceiveView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurReceive{})
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.SupplierID != nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.OrderID != nil {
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
	if q.NeedStock == "true" {
		db = db.Where("stock_qty > 0")
	} else if q.NeedStock == "false" {
		db = db.Where("non_stock_qty > 0")
	}
	if q.Status != "" {
		cond, err := docstate.FilterCond(billtype.PurReceive, docstate.Status(q.Status))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	} else if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurReceive
	if err := db.Order("bill_date DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	supIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	orderIDs := make([]uuid.UUID, 0, len(rows))
	recIDs := make([]uuid.UUID, 0, len(rows))
	userIDs := make([]uuid.UUID, 0, len(rows)*3)
	deptIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		recIDs = append(recIDs, r.ID)
		if r.SupplierID != nil {
			supIDs = append(supIDs, *r.SupplierID)
		}
		if r.WarehouseID != nil {
			whIDs = append(whIDs, *r.WarehouseID)
		}
		if r.OrderID != nil {
			orderIDs = append(orderIDs, *r.OrderID)
		}
		if r.BuyerID != nil {
			userIDs = append(userIDs, *r.BuyerID)
		}
		if r.ReceiverID != nil {
			userIDs = append(userIDs, *r.ReceiverID)
		}
		if r.ReceiveDeptID != nil {
			deptIDs = append(deptIDs, *r.ReceiveDeptID)
		}
	}

	orderNoMap := make(map[uuid.UUID]string)
	if len(orderIDs) > 0 {
		var orders []model.PurOrder
		_ = pgdb.DB(ctx).Select("id, bill_no").Where("id IN ?", orderIDs).Find(&orders).Error
		for _, o := range orders {
			orderNoMap[o.ID] = o.BillNo
		}
	}

	// 计算每张收料单的待入库剩余量（仅统计 need_stock=true 的明细行）
	remainMap := make(map[uuid.UUID]decimal.Decimal, len(recIDs))
	if len(recIDs) > 0 {
		var rItems []model.PurReceiveItem
		if err := pgdb.DB(ctx).Select("receive_id, need_stock, qty, linked_qty").Where("receive_id IN ?", recIDs).Find(&rItems).Error; err == nil {
			for _, it := range rItems {
				if it.NeedStock && it.Qty.GreaterThan(it.LinkedQty) {
					remainMap[it.ReceiveID] = remainMap[it.ReceiveID].Add(it.Qty.Sub(it.LinkedQty))
				}
			}
		}
	}

	supMap := s.prefetchSuppliers(ctx, supIDs)
	whMap := s.prefetchWarehouses(ctx, whIDs)
	userMap, deptNames := auditmeta.ResolveUserDeptMaps(ctx, userIDs, deptIDs)

	out := make([]ReceiveView, 0, len(rows))
	for _, r := range rows {
		v := s.toReceiveView(r, supMap, whMap)
		if r.OrderID != nil {
			v.OrderBillNo = orderNoMap[*r.OrderID]
		}
		if r.BuyerID != nil {
			v.BuyerName = userMap[*r.BuyerID].DisplayName()
		}
		if r.ReceiverID != nil {
			v.ReceiverName = userMap[*r.ReceiverID].DisplayName()
		}
		if r.ReceiveDeptID != nil {
			v.ReceiveDeptName = deptNames[*r.ReceiveDeptID]
		}
		v.RemainStockQty = remainMap[r.ID]
		out = append(out, v)
	}
	mask.Apply(ctx, out)
	return out, total, nil
}

func (s *Service) GetReceive(ctx context.Context, id uuid.UUID) (*ReceiveDetailResp, error) {
	var head model.PurReceive
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurReceiveItem
	if err := pgdb.DB(ctx).Where("receive_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}

	itemIDs := make([]uuid.UUID, 0, len(items))
	whIDs := make([]uuid.UUID, 0, len(items)+1)
	userIDs := make([]uuid.UUID, 0, len(items)+3)
	deptIDs := make([]uuid.UUID, 0, len(items)+1)
	if head.WarehouseID != nil {
		whIDs = append(whIDs, *head.WarehouseID)
	}
	if head.BuyerID != nil {
		userIDs = append(userIDs, *head.BuyerID)
	}
	if head.ReceiverID != nil {
		userIDs = append(userIDs, *head.ReceiverID)
	}
	if head.ReceiveDeptID != nil {
		deptIDs = append(deptIDs, *head.ReceiveDeptID)
	}
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
		if it.WarehouseID != nil {
			whIDs = append(whIDs, *it.WarehouseID)
		}
		if it.ReceiverID != nil {
			userIDs = append(userIDs, *it.ReceiverID)
		}
		if it.ReceiveDeptID != nil {
			deptIDs = append(deptIDs, *it.ReceiveDeptID)
		}
	}

	var supIDs []uuid.UUID
	if head.SupplierID != nil {
		supIDs = []uuid.UUID{*head.SupplierID}
	}
	supMap := s.prefetchSuppliers(ctx, supIDs)
	whMap := s.prefetchWarehouses(ctx, whIDs)
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	userMap, deptNames := auditmeta.ResolveUserDeptMaps(ctx, userIDs, deptIDs)

	resp := &ReceiveDetailResp{
		ReceiveView: s.toReceiveView(head, supMap, whMap),
		Names:       auditmeta.ResolveNames(ctx, head.ReceiveDeptID, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		Items:       make([]ReceiveItemView, 0, len(items)),
	}
	if head.OrderID != nil {
		var po model.PurOrder
		if err := pgdb.DB(ctx).Select("bill_no").Where("id = ?", *head.OrderID).First(&po).Error; err == nil {
			resp.OrderBillNo = po.BillNo
		}
	}
	if head.BuyerID != nil {
		resp.BuyerName = userMap[*head.BuyerID].DisplayName()
	}
	if head.ReceiverID != nil {
		resp.ReceiverName = userMap[*head.ReceiverID].DisplayName()
	}
	if head.ReceiveDeptID != nil {
		resp.ReceiveDeptName = deptNames[*head.ReceiveDeptID]
	}

	for _, it := range items {
		remain := decimal.Zero
		if it.NeedStock && it.Qty.GreaterThan(it.LinkedQty) {
			remain = it.Qty.Sub(it.LinkedQty)
			resp.RemainStockQty = resp.RemainStockQty.Add(remain)
		}
		iv := ReceiveItemView{
			ID:                it.ID,
			ReceiveID:         it.ReceiveID,
			LineNo:            it.LineNo,
			PoID:              it.PoID,
			PoItemID:          it.PoItemID,
			ItemID:            it.ItemID,
			UnitID:            it.UnitID,
			NeedStock:         it.NeedStock,
			Qty:               it.Qty,
			BaseQty:           it.BaseQty,
			LinkedQty:         it.LinkedQty,
			StockedQty:        it.StockedQty,
			RemainStockQty:    remain,
			WarehouseID:       it.WarehouseID,
			ReceiveDeptID:     it.ReceiveDeptID,
			ReceiverID:        it.ReceiverID,
			Price:             decPtr(it.Price),
			TaxRate:           it.TaxRate,
			PriceWithTax:      decPtr(it.PriceWithTax),
			Amount:            decPtr(it.Amount),
			TaxAmount:         decPtr(it.TaxAmount),
			AmountWithTax:     decPtr(it.AmountWithTax),
			BaseAmount:        decPtr(it.BaseAmount),
			BaseAmountWithTax: decPtr(it.BaseAmountWithTax),
			OnTime:            it.OnTime,
			ProductURL:        it.ProductURL,
			Remark:            it.Remark,
		}
		if info, ok := itemMap[it.ItemID]; ok {
			iv.ItemCode = info.ItemCode
			iv.ItemName = info.ItemName
			iv.Spec = info.Spec
			iv.UnitName = info.BaseUnitName
		}
		if it.WarehouseID != nil {
			if wh, ok := whMap[*it.WarehouseID]; ok {
				iv.WarehouseName = wh.WhName
			}
		}
		if it.ReceiveDeptID != nil {
			iv.ReceiveDeptName = deptNames[*it.ReceiveDeptID]
		}
		if it.ReceiverID != nil {
			iv.ReceiverName = userMap[*it.ReceiverID].DisplayName()
		}
		resp.Items = append(resp.Items, iv)
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) normalizeAndValidateReceiveMode(ctx context.Context, req *SaveReceiveReq) (string, *uuid.UUID, error) {
	mode := strings.TrimSpace(req.PurchaseMode)
	if mode == "" {
		mode = model.PurchaseModeFormal
	}
	if !model.IsValidPurchaseMode(mode) {
		return "", nil, httpx.BadRequest("无效的采购收料模式，仅支持 formal / sporadic")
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
	var supID *uuid.UUID
	if req.SupplierID != nil && *req.SupplierID != uuid.Nil {
		id := *req.SupplierID
		supID = &id
	}
	if mode == model.PurchaseModeFormal {
		if supID == nil {
			return "", nil, httpx.BadRequest("正式采购收料单必须选择供应商")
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

func (s *Service) buildReceiveItems(
	ctx context.Context,
	receiveID uuid.UUID,
	headWhID *uuid.UUID,
	headDeptID *uuid.UUID,
	headReceiverID *uuid.UUID,
	taxIncluded bool,
	exchangeRate decimal.Decimal,
	reqs []ReceiveItemReq,
) ([]model.PurReceiveItem, decimal.Decimal, decimal.Decimal, decimal.Decimal, pricing.DocResult, error) {
	if len(reqs) == 0 {
		return nil, decimal.Zero, decimal.Zero, decimal.Zero, pricing.DocResult{}, httpx.BadRequest("采购收料单明细不能为空")
	}
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	poItemIDs := make([]uuid.UUID, 0)
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
		if r.PoItemID != nil && *r.PoItemID != uuid.Nil {
			poItemIDs = append(poItemIDs, *r.PoItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil {
		var err error
		itemMap, err = s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, pricing.DocResult{}, err
		}
	}
	canEditPrice := mask.HasFieldPerm(ctx, mask.PermPurPrice, "S2")
	poPriceMap := make(map[uuid.UUID]model.PurOrderItem)
	if !canEditPrice && len(poItemIDs) > 0 {
		var poLines []model.PurOrderItem
		if err := pgdb.DB(ctx).Select("id, price, tax_rate, price_with_tax").Where("id IN ?", poItemIDs).Find(&poLines).Error; err == nil {
			for _, pl := range poLines {
				poPriceMap[pl.ID] = pl
			}
		}
	}

	items := make([]model.PurReceiveItem, 0, len(reqs))
	lineResults := make([]pricing.LineResult, 0, len(reqs))
	totalQty := decimal.Zero
	stockQty := decimal.Zero
	nonStockQty := decimal.Zero

	for i, r := range reqs {
		if !r.Qty.IsPositive() {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(fmt.Sprintf("第 %d 行收料数量必须大于 0", i+1))
		}
		info, ok := itemMap[r.ItemID]
		if s.mdm != nil && !ok {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(fmt.Sprintf("第 %d 行物料不存在", i+1))
		}
		unitID := r.UnitID
		if unitID == uuid.Nil {
			unitID = info.BaseUnitID
		}
		baseQty := r.Qty
		if s.mdm != nil && unitID != uuid.Nil {
			var err error
			baseQty, err = s.mdm.ConvertUom(ctx, r.ItemID, unitID, r.Qty)
			if err != nil {
				return nil, decimal.Zero, decimal.Zero, decimal.Zero, pricing.DocResult{}, err
			}
		}

		needStock := true
		if ok {
			needStock = info.NeedStock
		}
		if r.NeedStock != nil {
			needStock = *r.NeedStock
		}

		whID := cleanOptUUID(r.WarehouseID)
		if whID == nil && needStock {
			whID = cleanOptUUID(headWhID)
			if whID == nil && ok && info.DefaultWhID != nil {
				id := *info.DefaultWhID
				whID = &id
			}
		}
		deptID := cleanOptUUID(r.ReceiveDeptID)
		if deptID == nil {
			deptID = cleanOptUUID(headDeptID)
		}
		receiverID := cleanOptUUID(r.ReceiverID)
		if receiverID == nil {
			receiverID = cleanOptUUID(headReceiverID)
		}

		price, priceWithTax, taxRate := r.Price, r.PriceWithTax, r.TaxRate
		if !canEditPrice && r.PoItemID != nil {
			if pl, ok := poPriceMap[*r.PoItemID]; ok {
				price, priceWithTax, taxRate = pl.Price, pl.PriceWithTax, pl.TaxRate
			}
		}

		pr, err := pricing.CalcLine(pricing.LineInput{
			Qty:          r.Qty,
			Price:        price,
			PriceWithTax: priceWithTax,
			TaxRate:      taxRate,
		}, taxIncluded, exchangeRate)
		if err != nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(err.Error())
		}
		lineResults = append(lineResults, pr)
		totalQty = totalQty.Add(r.Qty)
		if needStock {
			stockQty = stockQty.Add(r.Qty)
		} else {
			nonStockQty = nonStockQty.Add(r.Qty)
		}

		items = append(items, model.PurReceiveItem{
			ID:                pgdb.NewID(),
			ReceiveID:         receiveID,
			LineNo:            i + 1,
			PoID:              cleanOptUUID(r.PoID),
			PoItemID:          cleanOptUUID(r.PoItemID),
			ItemID:            r.ItemID,
			UnitID:            unitID,
			NeedStock:         needStock,
			Qty:               r.Qty,
			BaseQty:           baseQty,
			WarehouseID:       whID,
			ReceiveDeptID:     deptID,
			ReceiverID:        receiverID,
			Price:             pr.Price,
			TaxRate:           pr.TaxRate,
			PriceWithTax:      pr.PriceWithTax,
			Amount:            pr.Amount,
			TaxAmount:         pr.TaxAmount,
			AmountWithTax:     pr.AmountWithTax,
			BaseAmount:        pr.AmountLocal,
			BaseAmountWithTax: pr.AmountWithTaxLocal,
			ProductURL:        strings.TrimSpace(r.ProductURL),
			Remark:            r.Remark,
		})
	}
	return items, totalQty, stockQty, nonStockQty, sumPricingLines(lineResults), nil
}

// validateReceiveSourceConsistency 校验采购收料单与上游采购订单的一致性（严格模式：关联订单禁止混入无源行，锁定物料、计量单位与供应商）。
func (s *Service) validateReceiveSourceConsistency(txCtx context.Context, headOrderID, headSupplierID *uuid.UUID, items []model.PurReceiveItem) error {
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
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联采购订单行，关联源单的收料单禁止追加无源明细行", it.LineNo))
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
			if headSupplierID == nil || *headSupplierID == uuid.Nil || po.SupplierID != *headSupplierID {
				return httpx.BadRequest("收料单供应商与关联采购订单供应商不一致，禁止修改供应商")
			}
		}
	}
	return nil
}

// validateOverReceive 检查收料单关联采购订单行的超收容差（与未走收料单直推的入库单合并计算，避免双算）。
func (s *Service) validateOverReceive(txCtx context.Context, excludeReceiveID uuid.UUID, items []model.PurReceiveItem) error {
	poLineQty := make(map[uuid.UUID]decimal.Decimal)
	poLineIDs := make([]uuid.UUID, 0)
	for _, it := range items {
		if it.PoItemID == nil || *it.PoItemID == uuid.Nil {
			continue
		}
		id := *it.PoItemID
		if _, ok := poLineQty[id]; !ok {
			poLineIDs = append(poLineIDs, id)
		}
		poLineQty[id] = poLineQty[id].Add(it.Qty)
	}
	if len(poLineIDs) == 0 {
		return nil
	}

	tolPct := decimal.Zero
	if s.bill != nil {
		tolPct = s.bill.ResolvePushTolerance(txCtx, "pur_po_to_receive", billtype.PurOrder, billtype.PurReceive)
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
		var otherReceiveQty decimal.Decimal
		qRec := db.Table("pur_receive_item AS i").
			Select("COALESCE(SUM(i.qty), 0)").
			Joins("JOIN pur_receive AS h ON h.id = i.receive_id").
			Where("h.deleted_at IS NULL AND h.doc_status <> ? AND i.po_item_id = ?", docstate.Voided, id)
		if excludeReceiveID != uuid.Nil {
			qRec = qRec.Where("h.id <> ?", excludeReceiveID)
		}
		if err := qRec.Scan(&otherReceiveQty).Error; err != nil {
			return err
		}

		// 轻量直推入库单（未关联收料单）占用的 PO 数量
		var directGrnQty decimal.Decimal
		if err := db.Table("pur_receipt_item AS i").
			Select("COALESCE(SUM(i.qty), 0)").
			Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
			Where("h.deleted_at IS NULL AND h.doc_status <> ? AND i.receive_item_id IS NULL AND i.po_item_id = ?", docstate.Voided, id).
			Scan(&directGrnQty).Error; err != nil {
			return err
		}

		maxAllowed := pl.Qty.Mul(money.One.Add(tolPct.Div(money.Hundred)))
		if otherReceiveQty.Add(directGrnQty).Add(curQty).GreaterThan(maxAllowed) {
			return httpx.BadRequestKey("pur.error.over_receipt_exceeded")
		}
	}
	return nil
}

// CheckReceiveExtOrderNo 检查当前租户内是否存在相同外部订单号的收料单或历史入库单（零散采购防重）。
func (s *Service) CheckReceiveExtOrderNo(ctx context.Context, extOrderNo string, excludeID *uuid.UUID) ([]CheckExtOrderMatch, error) {
	extOrderNo = strings.TrimSpace(extOrderNo)
	if extOrderNo == "" {
		return []CheckExtOrderMatch{}, nil
	}
	db := pgdb.DB(ctx)
	qRec := db.Model(&model.PurReceive{}).
		Select("id, bill_no, bill_date, doc_status, shop_name, ext_order_no").
		Where("ext_order_no = ?", extOrderNo)
	if excludeID != nil && *excludeID != uuid.Nil {
		qRec = qRec.Where("id <> ?", *excludeID)
	}
	var recRows []CheckExtOrderMatch
	if err := qRec.Order("created_at DESC").Limit(10).Find(&recRows).Error; err != nil {
		return nil, err
	}
	// 同时检查历史直录零散入库单（receive_id IS NULL），避免历史重复报销
	var grnRows []CheckExtOrderMatch
	_ = db.Model(&model.PurReceipt{}).
		Select("id, bill_no, bill_date, doc_status, shop_name, ext_order_no").
		Where("receive_id IS NULL AND ext_order_no = ?", extOrderNo).
		Order("created_at DESC").Limit(5).Find(&grnRows).Error
	return append(recRows, grnRows...), nil
}

func (s *Service) CreateReceive(ctx context.Context, req SaveReceiveReq) (*ReceiveDetailResp, error) {
	purchaseMode, supID, err := s.normalizeAndValidateReceiveMode(ctx, &req)
	if err != nil {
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
	ch := strings.TrimSpace(req.SourceChannel)
	if ch == "" {
		ch = docstate.ChannelManual
	}
	billNo, err := s.nextCode(ctx, billtype.PurReceive, "PRV")
	if err != nil {
		return nil, err
	}

	head := model.PurReceive{
		BillNo:        billNo,
		BillDate:      billDate.Truncate(24 * time.Hour),
		SupplierID:    supID,
		OrderID:       cleanOptUUID(req.OrderID),
		WarehouseID:   cleanOptUUID(req.WarehouseID),
		ReceiveDeptID: cleanOptUUID(req.ReceiveDeptID),
		ReceiverID:    cleanOptUUID(req.ReceiverID),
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

	items, totalQty, stockQty, nonStockQty, totals, err := s.buildReceiveItems(
		ctx, head.ID, head.WarehouseID, head.ReceiveDeptID, head.ReceiverID, taxIncluded, exchangeRate, req.Items,
	)
	if err != nil {
		return nil, err
	}
	head.TotalQty = totalQty
	head.StockQty = stockQty
	head.NonStockQty = nonStockQty
	head.TotalAmount = totals.Amount
	head.TotalTaxAmount = totals.TaxAmount
	head.TotalAmountWithTax = totals.AmountWithTax
	head.BaseAmount = totals.AmountLocal
	head.BaseAmountWithTax = totals.AmountWithTaxLocal

	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.PoID != nil && it.PoItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurOrder,
				SrcID:     *it.PoID,
				SrcLineID: *it.PoItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_po_to_receive",
			})
		}
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := s.validateOrderOpenForReceipt(txCtx, head.OrderID); err != nil {
			return err
		}
		if err := s.validateReceiveSourceConsistency(txCtx, head.OrderID, head.SupplierID, items); err != nil {
			return err
		}
		if err := s.validateOverReceive(txCtx, uuid.Nil, items); err != nil {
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
			if err := s.bill.Link(txCtx, billtype.PurReceive, head.ID, head.DocStatus, links); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetReceive(ctx, head.ID)
}

func (s *Service) UpdateReceive(ctx context.Context, id uuid.UUID, req SaveReceiveReq) (*ReceiveDetailResp, error) {
	purchaseMode, supID, err := s.normalizeAndValidateReceiveMode(ctx, &req)
	if err != nil {
		return nil, err
	}
	var head model.PurReceive
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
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

	items, totalQty, stockQty, nonStockQty, totals, err := s.buildReceiveItems(
		ctx, id, cleanOptUUID(req.WarehouseID), cleanOptUUID(req.ReceiveDeptID), cleanOptUUID(req.ReceiverID), taxIncluded, exchangeRate, req.Items,
	)
	if err != nil {
		return nil, err
	}

	reqOrderID := cleanOptUUID(req.OrderID)
	if head.OrderID != nil && *head.OrderID != uuid.Nil {
		if reqOrderID == nil || *reqOrderID != *head.OrderID {
			return nil, httpx.BadRequest("已关联采购订单的收料单禁止解除或变更源采购订单")
		}
	}

	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.PoID != nil && it.PoItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurOrder,
				SrcID:     *it.PoID,
				SrcLineID: *it.PoItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_po_to_receive",
			})
		}
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var oldItems []model.PurReceiveItem
		if err := db.Where("receive_id = ?", id).Order("line_no ASC").Find(&oldItems).Error; err != nil {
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
				HasLink: ni.PoItemID != nil && *ni.PoItemID != uuid.Nil,
			})
		}
		mergedLinks, mergedLineSet, err := s.preserveMergedLineLinks(txCtx, billtype.PurReceive, id, oldSnaps, newSnaps)
		if err != nil {
			return err
		}
		checkItems := make([]model.PurReceiveItem, 0, len(items))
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
			if err := s.validateReceiveSourceConsistency(txCtx, reqOrderID, supID, checkItems); err != nil {
				return err
			}
			if err := s.validateOverReceive(txCtx, id, checkItems); err != nil {
				return err
			}
		}
		if err := db.Model(&model.PurReceive{}).Where("id = ?", id).Updates(map[string]any{
			"bill_date":             billDate.Truncate(24 * time.Hour),
			"supplier_id":           supID,
			"order_id":              cleanOptUUID(req.OrderID),
			"warehouse_id":          cleanOptUUID(req.WarehouseID),
			"receive_dept_id":       cleanOptUUID(req.ReceiveDeptID),
			"receiver_id":           cleanOptUUID(req.ReceiverID),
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
			"stock_qty":             stockQty,
			"non_stock_qty":         nonStockQty,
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
		if err := db.Where("receive_id = ?", id).Delete(&model.PurReceiveItem{}).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if len(allLinks) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurReceive, id, head.DocStatus, allLinks); err != nil {
					return err
				}
			} else {
				if err := s.bill.UnlinkTarget(txCtx, billtype.PurReceive, id); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetReceive(ctx, id)
}

func (s *Service) DeleteReceive(ctx context.Context, id uuid.UUID) error {
	var head model.PurReceive
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	if !docstate.CanDelete(head.DocStatus) {
		return httpx.BadRequestKey("pur.error.doc_not_editable")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurReceive, id); err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Delete(&model.PurReceive{}, "id = ?", id).Error
	})
}

func (s *Service) AuditReceive(ctx context.Context, id uuid.UUID) (*ReceiveDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法审核", nil)
	}
	if _, err := s.bill.Audit(ctx, billapi.ActionReq{
		BillType: billtype.PurReceive,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReceive(ctx, id)
}

func (s *Service) UnauditReceive(ctx context.Context, id uuid.UUID) (*ReceiveDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.PurReceive,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReceive(ctx, id)
}

// onReceiveApprove 采购收料审核生效：校验超收、记录准时交货、设置 exec_status（全非入库直接 done）、回算 PO 实际金额。
func (s *Service) onReceiveApprove(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var head model.PurReceive
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	var items []model.PurReceiveItem
	if err := db.Where("receive_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return httpx.BadRequest("采购收料单明细不能为空")
	}
	if err := s.validateOverReceive(txCtx, id, items); err != nil {
		return err
	}

	poIDs := make([]uuid.UUID, 0)
	poItemIDs := make([]uuid.UUID, 0)
	hasNeedStock := false
	for _, it := range items {
		if it.NeedStock {
			hasNeedStock = true
		}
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
			_ = db.Model(&model.PurReceiveItem{}).Where("id = ?", it.ID).Update("on_time", ot).Error
		}
		if hasAnyExp {
			headOnTime = &allOnTime
		}
	}

	// 若全部明细均为非入库物料，审核即完结（exec_status = done）；否则为待入库（exec_status = none）
	execStatus := docstate.ExecNone
	if !hasNeedStock {
		execStatus = docstate.ExecDone
	}
	if err := db.Model(&model.PurReceive{}).Where("id = ?", id).Updates(map[string]any{
		"on_time_delivery": headOnTime,
		"exec_status":      execStatus,
	}).Error; err != nil {
		return err
	}
	return s.recalcOrderActuals(txCtx, poIDs)
}

func (s *Service) onReceiveUnaudit(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	if err := db.Model(&model.PurReceive{}).Where("id = ?", id).Update("exec_status", docstate.ExecNone).Error; err != nil {
		return err
	}
	var items []model.PurReceiveItem
	if err := db.Where("receive_id = ?", id).Find(&items).Error; err != nil {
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

func (s *Service) beforeReceiveUnaudit(ctx context.Context, id uuid.UUID) error {
	var grnCount int64
	if err := pgdb.DB(ctx).Table("pur_receipt_item AS i").
		Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
		Where("h.deleted_at IS NULL AND i.receive_id = ?", id).
		Count(&grnCount).Error; err != nil {
		return err
	}
	if grnCount > 0 {
		return httpx.BadRequestKey("pur.error.has_downstream")
	}
	return nil
}

// PushOrderToReceive 由已审核且未关闭的采购订单下推生成采购收料单草稿（支持入库与非入库物料混合）。
func (s *Service) PushOrderToReceive(ctx context.Context, poID uuid.UUID, req PushOrderToReceiveReq) (*ReceiveDetailResp, error) {
	db := pgdb.DB(ctx)
	var po model.PurOrder
	if err := db.Where("id = ?", poID).First(&po).Error; err != nil {
		return nil, err
	}
	if po.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核的采购订单允许下推采购收料单")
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

	whID := cleanOptUUID(req.WarehouseID)
	if whID == nil && po.WarehouseID != nil {
		id := *po.WarehouseID
		whID = &id
	}
	deptID := cleanOptUUID(req.ReceiveDeptID)
	if deptID == nil {
		deptID = cleanOptUUID(po.RequesterDeptID)
	}
	receiverID := cleanOptUUID(req.ReceiverID)
	if receiverID == nil {
		receiverID = cleanOptUUID(po.RequesterID)
	}

	saveItems := make([]ReceiveItemReq, 0)
	if len(req.Lines) == 0 {
		for _, it := range poItems {
			if it.Closed {
				continue
			}
			remain := it.Qty.Sub(it.LinkedQty)
			if !remain.IsPositive() {
				continue
			}
			pid := po.ID
			plid := it.ID
			needStock := true
			if info, ok := itemMap[it.ItemID]; ok {
				needStock = info.NeedStock
			}
			lineWh := it.WarehouseID
			if lineWh == nil && needStock {
				lineWh = whID
				if lineWh == nil {
					if info, ok := itemMap[it.ItemID]; ok && info.DefaultWhID != nil {
						id := *info.DefaultWhID
						lineWh = &id
					}
				}
			}
			ns := needStock
			saveItems = append(saveItems, ReceiveItemReq{
				PoID:          &pid,
				PoItemID:      &plid,
				ItemID:        it.ItemID,
				UnitID:        it.UnitID,
				NeedStock:     &ns,
				Qty:           remain,
				WarehouseID:   lineWh,
				ReceiveDeptID: deptID,
				ReceiverID:    receiverID,
				Price:         it.Price,
				TaxRate:       it.TaxRate,
				PriceWithTax:  it.PriceWithTax,
				Remark:        it.Remark,
			})
		}
	} else {
		for _, ln := range req.Lines {
			poIt, ok := poItemMap[ln.PoItemID]
			if !ok {
				return nil, httpx.BadRequest("下推明细包含不属于该采购订单的行")
			}
			if poIt.Closed {
				return nil, httpx.BadRequestKey("pur.error.order_closed")
			}
			qty := ln.Qty
			if !qty.IsPositive() {
				qty = poIt.Qty.Sub(poIt.LinkedQty)
			}
			if !qty.IsPositive() {
				continue
			}
			pid := po.ID
			plid := poIt.ID
			needStock := true
			if info, ok := itemMap[poIt.ItemID]; ok {
				needStock = info.NeedStock
			}
			if ln.NeedStock != nil {
				needStock = *ln.NeedStock
			}
			lineWh := cleanOptUUID(ln.WarehouseID)
			if lineWh == nil && needStock {
				lineWh = poIt.WarehouseID
				if lineWh == nil {
					lineWh = whID
				}
			}
			ns := needStock
			saveItems = append(saveItems, ReceiveItemReq{
				PoID:          &pid,
				PoItemID:      &plid,
				ItemID:        poIt.ItemID,
				UnitID:        poIt.UnitID,
				NeedStock:     &ns,
				Qty:           qty,
				WarehouseID:   lineWh,
				ReceiveDeptID: cleanOptUUID(ln.ReceiveDeptID),
				ReceiverID:    cleanOptUUID(ln.ReceiverID),
				Price:         poIt.Price,
				TaxRate:       poIt.TaxRate,
				PriceWithTax:  poIt.PriceWithTax,
				Remark:        poIt.Remark,
			})
		}
	}
	if len(saveItems) == 0 {
		return nil, httpx.BadRequest("该采购订单已无剩余可收料数量")
	}
	taxIncl := po.TaxIncluded
	supID := po.SupplierID
	return s.CreateReceive(ctx, SaveReceiveReq{
		BillDate:      req.BillDate,
		SupplierID:    &supID,
		OrderID:       &po.ID,
		WarehouseID:   whID,
		ReceiveDeptID: deptID,
		ReceiverID:    receiverID,
		PurchaseMode:  model.PurchaseModeFormal,
		BuyerID:       po.BuyerID,
		CurrencyCode:  po.CurrencyCode,
		ExchangeRate:  po.ExchangeRate,
		TaxIncluded:   &taxIncl,
		SourceChannel: docstate.ChannelPush,
		Remark:        req.Remark,
		Items:         saveItems,
	})
}

// PushReceiveToReceipt 将已审核采购收料单中「需入库（need_stock=true）」且未完全入库的行下推生成采购入库单草稿。
func (s *Service) PushReceiveToReceipt(ctx context.Context, receiveID uuid.UUID, req PushReceiveToReceiptReq) (*ReceiptDetailResp, error) {
	db := pgdb.DB(ctx)
	var rec model.PurReceive
	if err := db.Where("id = ?", receiveID).First(&rec).Error; err != nil {
		return nil, err
	}
	if rec.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核的采购收料单允许下推采购入库单")
	}
	var recItems []model.PurReceiveItem
	if err := db.Where("receive_id = ?", receiveID).Order("line_no ASC").Find(&recItems).Error; err != nil {
		return nil, err
	}
	recItemMap := make(map[uuid.UUID]model.PurReceiveItem, len(recItems))
	itemIDs := make([]uuid.UUID, 0, len(recItems))
	for _, it := range recItems {
		recItemMap[it.ID] = it
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}

	whID := req.WarehouseID
	if whID == uuid.Nil && rec.WarehouseID != nil {
		whID = *rec.WarehouseID
	}

	saveItems := make([]ReceiptItemReq, 0)
	if len(req.Lines) == 0 {
		for _, it := range recItems {
			if !it.NeedStock {
				continue
			}
			remain := it.Qty.Sub(it.LinkedQty)
			if !remain.IsPositive() {
				continue
			}
			lineWh := it.WarehouseID
			if lineWh == nil && whID != uuid.Nil {
				w := whID
				lineWh = &w
			}
			if lineWh == nil {
				if info, ok := itemMap[it.ItemID]; ok && info.DefaultWhID != nil {
					w := *info.DefaultWhID
					lineWh = &w
				}
			}
			if whID == uuid.Nil && lineWh != nil {
				whID = *lineWh
			}
			rid := rec.ID
			rlid := it.ID
			saveItems = append(saveItems, ReceiptItemReq{
				PoID:          it.PoID,
				PoItemID:      it.PoItemID,
				ReceiveID:     &rid,
				ReceiveItemID: &rlid,
				ItemID:        it.ItemID,
				UnitID:        it.UnitID,
				Qty:           remain,
				WarehouseID:   lineWh,
				Price:         it.Price,
				TaxRate:       it.TaxRate,
				PriceWithTax:  it.PriceWithTax,
				ProductURL:    it.ProductURL,
				Remark:        it.Remark,
			})
		}
	} else {
		for _, ln := range req.Lines {
			it, ok := recItemMap[ln.ReceiveItemID]
			if !ok {
				return nil, httpx.BadRequest("下推明细包含不属于该收料单的行")
			}
			if !it.NeedStock {
				return nil, httpx.BadRequest("非入库物料不可下推采购入库单")
			}
			qty := ln.Qty
			if !qty.IsPositive() {
				qty = it.Qty.Sub(it.LinkedQty)
			}
			if !qty.IsPositive() {
				continue
			}
			lineWh := cleanOptUUID(ln.WarehouseID)
			if lineWh == nil {
				lineWh = it.WarehouseID
			}
			if lineWh == nil && whID != uuid.Nil {
				w := whID
				lineWh = &w
			}
			if lineWh == nil {
				if info, ok := itemMap[it.ItemID]; ok && info.DefaultWhID != nil {
					w := *info.DefaultWhID
					lineWh = &w
				}
			}
			if whID == uuid.Nil && lineWh != nil {
				whID = *lineWh
			}
			rid := rec.ID
			rlid := it.ID
			saveItems = append(saveItems, ReceiptItemReq{
				PoID:          it.PoID,
				PoItemID:      it.PoItemID,
				ReceiveID:     &rid,
				ReceiveItemID: &rlid,
				ItemID:        it.ItemID,
				UnitID:        it.UnitID,
				Qty:           qty,
				WarehouseID:   lineWh,
				LocationID:    ln.LocationID,
				BatchNo:       ln.BatchNo,
				ProdDate:      ln.ProdDate,
				ExpiryDate:    ln.ExpiryDate,
				SerialNos:     ln.SerialNos,
				SerialPoolID:  ln.SerialPoolID,
				Price:         it.Price,
				TaxRate:       it.TaxRate,
				PriceWithTax:  it.PriceWithTax,
				ProductURL:    it.ProductURL,
				Remark:        it.Remark,
			})
		}
	}
	if len(saveItems) == 0 {
		return nil, httpx.BadRequest("该收料单已无剩余可入库物料")
	}
	if whID == uuid.Nil && s.mdm != nil {
		if whs, err := s.mdm.ListActiveWarehouses(ctx); err == nil && len(whs) > 0 {
			whID = whs[0].ID
			for i := range saveItems {
				if saveItems[i].WarehouseID == nil {
					w := whID
					saveItems[i].WarehouseID = &w
				}
			}
		}
	}
	if whID == uuid.Nil {
		return nil, httpx.BadRequest("请先指定入库仓库")
	}

	taxIncl := rec.TaxIncluded
	rid := rec.ID
	return s.CreateReceipt(ctx, SaveReceiptReq{
		BillDate:      req.BillDate,
		SupplierID:    rec.SupplierID,
		WarehouseID:   whID,
		OrderID:       rec.OrderID,
		ReceiveID:     &rid,
		PurchaseMode:  rec.PurchaseMode,
		PlatformType:  rec.PlatformType,
		ShopName:      rec.ShopName,
		ExtOrderNo:    rec.ExtOrderNo,
		TrackingNo:    rec.TrackingNo,
		BuyerID:       rec.BuyerID,
		CurrencyCode:  rec.CurrencyCode,
		ExchangeRate:  rec.ExchangeRate,
		TaxIncluded:   &taxIncl,
		SourceChannel: docstate.ChannelPush,
		Remark:        req.Remark,
		Items:         saveItems,
	})
}

// ============================================================================
// bill.SourceProvider 实现：pur_receive（供采购入库单反写 linked_qty / stocked_qty）
// ============================================================================

type receiveSourceProvider struct{}

func (p *receiveSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	if len(lineIDs) == 0 {
		return map[uuid.UUID]billapi.SourceLineInfo{}, nil
	}
	var lines []model.PurReceiveItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{
			SrcID:  l.ReceiveID,
			LineID: l.ID,
			LineNo: l.LineNo,
			ItemID: l.ItemID,
			UnitID: l.UnitID,
			Qty:    l.Qty,
		}
	}
	return out, nil
}

func (p *receiveSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	db := pgdb.DB(txCtx)
	recIDs := make(map[uuid.UUID]struct{})
	for _, it := range items {
		if err := db.Model(&model.PurReceiveItem{}).Where("id = ?", it.SrcLineID).Updates(map[string]any{
			"linked_qty":  it.LinkedQty,
			"stocked_qty": it.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		recIDs[it.SrcID] = struct{}{}
	}
	for rid := range recIDs {
		var lines []model.PurReceiveItem
		if err := db.Where("receive_id = ?", rid).Find(&lines).Error; err != nil {
			return err
		}
		hasStockLines := false
		allStocked := true
		anyStocked := false
		for _, l := range lines {
			if !l.NeedStock {
				continue
			}
			hasStockLines = true
			if l.StockedQty.GreaterThan(decimal.Zero) {
				anyStocked = true
			}
			if l.StockedQty.LessThan(l.Qty) {
				allStocked = false
			}
		}
		status := docstate.ExecNone
		if !hasStockLines || allStocked {
			status = docstate.ExecDone
		} else if anyStocked {
			status = docstate.ExecPartial
		}
		if err := db.Model(&model.PurReceive{}).Where("id = ?", rid).Update("exec_status", status).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *receiveSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var head model.PurReceive
	err := pgdb.DB(ctx).Where("id = ?", billID).First(&head).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	proj := docstate.Project(billtype.PurReceive, docstate.Facts{
		DocStatus:  head.DocStatus,
		ExecStatus: head.ExecStatus,
	})
	return &billapi.DocSummary{
		BillType:      billtype.PurReceive,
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
