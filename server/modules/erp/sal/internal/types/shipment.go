package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type ShipmentFilter struct {
	Keyword    string
	CustomerID *uuid.UUID
	OutboundID *uuid.UUID
	ShipStatus string
	Status     string
	Page       int
	PageSize   int
}

type SaveShipmentReq struct {
	CustomerID      uuid.UUID       `json:"customerId"`
	OutboundIDs     []uuid.UUID     `json:"outboundIds"`
	Carrier         string          `json:"carrier"`
	TrackingNo      string          `json:"trackingNo"`
	ReceiverName    string          `json:"receiverName"`
	ReceiverPhone   string          `json:"receiverPhone"`
	ShippingAddress string          `json:"shippingAddress"`
	FreightAmount   decimal.Decimal `json:"freightAmount"`
	Remark          string          `json:"remark"`
}

// ==================== 出参 ====================

// ShipmentListItemDTO 发运管理列表轻量行模型：仅返回列表展示与操作所需字段。
type ShipmentListItemDTO struct {
	ID            uuid.UUID        `json:"id"`
	ShipmentNo    string           `json:"shipmentNo"`
	CustomerID    uuid.UUID        `json:"customerId"`
	CustomerName  string           `json:"customerName,omitempty"`
	OutboundNos   string           `json:"outboundNos"`
	Carrier       string           `json:"carrier"`
	TrackingNo    string           `json:"trackingNo"`
	ShipStatus    string           `json:"shipStatus"`
	Status        string           `json:"status"`
	StatusLabel   string           `json:"statusLabel"`
	StatusTag     string           `json:"statusTag"`
	ShippedAt     *time.Time       `json:"shippedAt,omitempty"`
	DeliveredAt   *time.Time       `json:"deliveredAt,omitempty"`
	ReceiverName  string           `json:"receiverName"`
	ReceiverPhone *string          `json:"receiverPhone,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	FreightAmount *decimal.Decimal `json:"freightAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	CreatedAt     time.Time        `json:"createdAt"`
}

type ShipmentDTO struct {
	ID              uuid.UUID        `json:"id"`
	ShipmentNo      string           `json:"shipmentNo"`
	CustomerID      uuid.UUID        `json:"customerId"`
	CustomerName    string           `json:"customerName,omitempty"`
	OutboundIDs     []uuid.UUID      `json:"outboundIds"`
	OutboundNos     string           `json:"outboundNos"`
	Carrier         string           `json:"carrier"`
	TrackingNo      string           `json:"trackingNo"`
	ShipStatus      string           `json:"shipStatus"`
	Status          string           `json:"status"`
	StatusLabel     string           `json:"statusLabel"`
	StatusTag       string           `json:"statusTag"`
	ShippedAt       *time.Time       `json:"shippedAt,omitempty"`
	DeliveredAt     *time.Time       `json:"deliveredAt,omitempty"`
	ReceiverName    string           `json:"receiverName"`
	ReceiverPhone   *string          `json:"receiverPhone,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	ShippingAddress string           `json:"shippingAddress" sens:"S3"`
	FreightAmount   *decimal.Decimal `json:"freightAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ReceiptNote     string           `json:"receiptNote"`
	Remark          string           `json:"remark"`
	CreatedAt       time.Time        `json:"createdAt"`
}
