package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type ShipmentFilter struct {
	Keyword    string
	SupplierID *uuid.UUID
	OrderID    *uuid.UUID
	ShipStatus string
	Status     string
	Page       int
	PageSize   int
}

type SaveShipmentReq struct {
	SupplierID        uuid.UUID       `json:"supplierId"`
	WarehouseID       *uuid.UUID      `json:"warehouseId,omitempty"`
	OrderIDs          []uuid.UUID     `json:"orderIds"`
	ReceiptIDs        []uuid.UUID     `json:"receiptIds"`
	Carrier           string          `json:"carrier"`
	TrackingNo        string          `json:"trackingNo"`
	ExpectedArrivalAt *time.Time      `json:"expectedArrivalAt,omitempty"`
	SenderName        string          `json:"senderName"`
	SenderPhone       string          `json:"senderPhone"`
	ShippingAddress   string          `json:"shippingAddress"`
	FreightAmount     decimal.Decimal `json:"freightAmount"`
	FreightPayer      string          `json:"freightPayer"`
	Remark            string          `json:"remark"`
}

type DispatchShipmentReq struct {
	Carrier           string     `json:"carrier"`
	TrackingNo        string     `json:"trackingNo"`
	ExpectedArrivalAt *time.Time `json:"expectedArrivalAt,omitempty"`
}

// ==================== 出参 ====================

type ShipmentDTO struct {
	ID                uuid.UUID        `json:"id"`
	ShipmentNo        string           `json:"shipmentNo"`
	SupplierID        uuid.UUID        `json:"supplierId"`
	SupplierName      string           `json:"supplierName,omitempty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	OrderIDs          []uuid.UUID      `json:"orderIds"`
	OrderNos          string           `json:"orderNos"`
	ReceiptIDs        []uuid.UUID      `json:"receiptIds"`
	ReceiptNos        string           `json:"receiptNos"`
	Carrier           string           `json:"carrier"`
	TrackingNo        string           `json:"trackingNo"`
	ShipStatus        string           `json:"shipStatus"`
	Status            string           `json:"status"`
	StatusLabel       string           `json:"statusLabel"`
	StatusTag         string           `json:"statusTag"`
	ShippedAt         *time.Time       `json:"shippedAt,omitempty"`
	ExpectedArrivalAt *time.Time       `json:"expectedArrivalAt,omitempty"`
	DeliveredAt       *time.Time       `json:"deliveredAt,omitempty"`
	SenderName        string           `json:"senderName"`
	SenderPhone       *string          `json:"senderPhone,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	ShippingAddress   string           `json:"shippingAddress" sens:"S3"`
	FreightAmount     *decimal.Decimal `json:"freightAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	FreightPayer      string           `json:"freightPayer"`
	ReceiptNote       string           `json:"receiptNote"`
	Remark            string           `json:"remark"`
	CreatedAt         time.Time        `json:"createdAt"`
}
