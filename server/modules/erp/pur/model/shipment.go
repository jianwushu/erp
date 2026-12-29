package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurShipment 采购发运与到货签收记录（可关联多张采购订单及可选采购入库单，支持单订单多物流单号与多单合并发运）。
type PurShipment struct {
	pgdb.BaseModel
	ShipmentNo        string          `gorm:"column:shipment_no;type:varchar(64);not null" json:"shipmentNo"`
	SupplierID        uuid.UUID       `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	WarehouseID       *uuid.UUID      `gorm:"column:warehouse_id;type:uuid" json:"warehouseId,omitempty"`
	OrderIDs          string          `gorm:"column:order_ids;type:text;not null;default:'[]'" json:"orderIds"`
	OrderNos          string          `gorm:"column:order_nos;type:text;not null;default:''" json:"orderNos"`
	ReceiptIDs        string          `gorm:"column:receipt_ids;type:text;not null;default:'[]'" json:"receiptIds"`
	ReceiptNos        string          `gorm:"column:receipt_nos;type:text;not null;default:''" json:"receiptNos"`
	Carrier           string          `gorm:"column:carrier;type:varchar(100);not null;default:''" json:"carrier"`
	TrackingNo        string          `gorm:"column:tracking_no;type:varchar(100);not null;default:''" json:"trackingNo"`
	ShipStatus        string          `gorm:"column:ship_status;type:varchar(20);not null;default:'pending'" json:"shipStatus"`
	ShippedAt         *time.Time      `gorm:"column:shipped_at" json:"shippedAt,omitempty"`
	ExpectedArrivalAt *time.Time      `gorm:"column:expected_arrival_at;type:date" json:"expectedArrivalAt,omitempty"`
	DeliveredAt       *time.Time      `gorm:"column:delivered_at" json:"deliveredAt,omitempty"`
	SenderName        string          `gorm:"column:sender_name;type:varchar(64);not null;default:''" json:"senderName"`
	SenderPhone       string          `gorm:"column:sender_phone;type:varchar(32);not null;default:''" json:"senderPhone"`
	ShippingAddress   string          `gorm:"column:shipping_address;type:text;not null;default:''" json:"shippingAddress"`
	FreightAmount     decimal.Decimal `gorm:"column:freight_amount;type:numeric(20,2);not null;default:0" json:"freightAmount"`
	FreightPayer      string          `gorm:"column:freight_payer;type:varchar(16);not null;default:'supplier'" json:"freightPayer"`
	ReceiptNote       string          `gorm:"column:receipt_note;type:text;not null;default:''" json:"receiptNote"`
	Remark            string          `gorm:"column:remark;type:text;not null;default:''" json:"remark"`
	Version           int             `gorm:"column:version;not null;default:1" json:"version"`
}

func (PurShipment) TableName() string { return "pur_shipment" }
