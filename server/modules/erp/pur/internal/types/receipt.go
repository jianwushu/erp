package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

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
	UnitID        uuid.UUID       `json:"unitId"`
	Qty           decimal.Decimal `json:"qty"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	LocationID    *uuid.UUID      `json:"locationId"`
	BatchNo       string          `json:"batchNo"`
	ProdDate      *time.Time      `json:"prodDate"`
	ExpiryDate    *time.Time      `json:"expiryDate"`
	SerialNos     []string        `json:"serialNos"`
	SerialPoolID  *uuid.UUID      `json:"serialPoolId"`
	Price         decimal.Decimal `json:"price"`
	TaxRate       decimal.Decimal `json:"taxRate"`
	PriceWithTax  decimal.Decimal `json:"priceWithTax"`
	ProductURL    string          `json:"productUrl"`
	Remark        string          `json:"remark"`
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
	PoItemID     uuid.UUID       `json:"poItemId" binding:"required"`
	Qty          decimal.Decimal `json:"qty"`
	WarehouseID  *uuid.UUID      `json:"warehouseId"`
	LocationID   *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	ProdDate     *time.Time      `json:"prodDate"`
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

// ==================== 出参 ====================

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
	LocationName      string           `json:"locationName,omitempty"`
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

// CheckExtOrderMatch 外部订单号重复检查命中项。
type CheckExtOrderMatch struct {
	ID         uuid.UUID `json:"id"`
	BillNo     string    `json:"billNo"`
	BillDate   time.Time `json:"billDate"`
	DocStatus  string    `json:"docStatus"`
	ShopName   string    `json:"shopName,omitempty"`
	ExtOrderNo string    `json:"extOrderNo"`
}
