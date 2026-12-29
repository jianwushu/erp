package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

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

// ==================== 出参 ====================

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
