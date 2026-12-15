package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SalShipment 物流发运与签收记录（可关联多张销售出库单）。
type SalShipment struct {
	pgdb.BaseModel
	ShipmentNo      string          `gorm:"type:varchar(64);not null" json:"shipmentNo"`
	CustomerID      uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	OutboundIDs     string          `gorm:"type:text;not null;default:'[]'" json:"outboundIds"`
	OutboundNos     string          `gorm:"type:text;not null;default:''" json:"outboundNos"`
	Carrier         string          `gorm:"type:varchar(100);not null;default:''" json:"carrier"`
	TrackingNo      string          `gorm:"type:varchar(100);not null;default:''" json:"trackingNo"`
	ShipStatus      string          `gorm:"type:varchar(20);not null;default:'pending'" json:"shipStatus"`
	ShippedAt       *time.Time      `json:"shippedAt,omitempty"`
	DeliveredAt     *time.Time      `json:"deliveredAt,omitempty"`
	ReceiverName    string          `gorm:"type:varchar(64);not null;default:''" json:"receiverName"`
	ReceiverPhone   string          `gorm:"type:varchar(32);not null;default:''" json:"receiverPhone"`
	ShippingAddress string          `gorm:"type:text;not null;default:''" json:"shippingAddress"`
	FreightAmount   decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"freightAmount"`
	ReceiptNote     string          `gorm:"type:text;not null;default:''" json:"receiptNote"`
	Remark          string          `gorm:"type:text;not null;default:''" json:"remark"`
	Version         int             `gorm:"not null;default:1" json:"version"`
}

func (SalShipment) TableName() string { return "sal_shipment" }
