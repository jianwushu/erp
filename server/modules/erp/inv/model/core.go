package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// InvStock 实时库存余额表（inv_stock）。
type InvStock struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	WarehouseID  uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	LocationID   uuid.UUID       `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	ItemID       uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	BatchID      uuid.UUID       `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	StockStatus  string          `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	OnHandQty    decimal.Decimal `gorm:"column:on_hand_qty;type:numeric(20,6);not null" json:"onHandQty"`
	ReservedQty  decimal.Decimal `gorm:"column:reserved_qty;type:numeric(20,6);not null" json:"reservedQty"`
	InTransitQty decimal.Decimal `gorm:"column:in_transit_qty;type:numeric(20,6);not null" json:"inTransitQty"`
	Version      int             `gorm:"column:version;not null;default:1" json:"version"`
	UpdatedAt    time.Time       `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (InvStock) TableName() string { return "inv_stock" }

// InvCost 金额制移动加权成本表（inv_cost）。
type InvCost struct {
	ID                  uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ScopeID             uuid.UUID       `gorm:"column:scope_id;type:uuid;not null" json:"scopeId"`
	ItemID              uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	Qty                 decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	Amount              decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null" json:"amount"`
	TaxAmount           decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null" json:"taxAmount"`
	AmountWithTax       decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null" json:"amountWithTax"`
	LastUnitCost        decimal.Decimal `gorm:"column:last_unit_cost;type:numeric(20,6);not null" json:"lastUnitCost"`
	LastUnitCostWithTax decimal.Decimal `gorm:"column:last_unit_cost_with_tax;type:numeric(20,6);not null" json:"lastUnitCostWithTax"`
	Version             int             `gorm:"column:version;not null;default:1" json:"version"`
	UpdatedAt           time.Time       `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (InvCost) TableName() string { return "inv_cost" }

// InvLedger 不可变库存流水表（inv_ledger，只追加不删改）。
type InvLedger struct {
	ID          uuid.UUID             `gorm:"type:uuid;primaryKey" json:"id"`
	LedgerNo    string                `gorm:"column:ledger_no;size:40;not null" json:"ledgerNo"`
	WarehouseID uuid.UUID             `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	LocationID  uuid.UUID             `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	ItemID      uuid.UUID             `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	BatchID     uuid.UUID             `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	StockStatus string                `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	BillType    string                `gorm:"column:bill_type;size:40;not null" json:"billType"`
	BillID      uuid.UUID             `gorm:"column:bill_id;type:uuid;not null" json:"billId"`
	BillNo      string                `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillLineID  uuid.UUID             `gorm:"column:bill_line_id;type:uuid;not null" json:"billLineId"`
	PostSeq     int                   `gorm:"column:post_seq;not null" json:"postSeq"`
	Direction   string                `gorm:"column:direction;size:8;not null" json:"direction"`
	Qty         decimal.Decimal       `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	BeforeQty   decimal.Decimal       `gorm:"column:before_qty;type:numeric(20,6);not null" json:"beforeQty"`
	AfterQty    decimal.Decimal       `gorm:"column:after_qty;type:numeric(20,6);not null" json:"afterQty"`
	UnitCost        decimal.Decimal       `gorm:"column:unit_cost;type:numeric(20,6);not null" json:"unitCost"`
	Amount          decimal.Decimal       `gorm:"column:amount;type:numeric(20,2);not null" json:"amount"`
	TaxRate         decimal.Decimal       `gorm:"column:tax_rate;type:numeric(8,4);not null" json:"taxRate"`
	UnitCostWithTax decimal.Decimal       `gorm:"column:unit_cost_with_tax;type:numeric(20,6);not null" json:"unitCostWithTax"`
	TaxAmount       decimal.Decimal       `gorm:"column:tax_amount;type:numeric(20,2);not null" json:"taxAmount"`
	AmountWithTax   decimal.Decimal       `gorm:"column:amount_with_tax;type:numeric(20,2);not null" json:"amountWithTax"`
	CostMethod      string                `gorm:"column:cost_method;size:16;not null" json:"costMethod"`
	CostScopeID uuid.UUID             `gorm:"column:cost_scope_id;type:uuid;not null" json:"costScopeId"`
	ReversalOf  *uuid.UUID            `gorm:"column:reversal_of;type:uuid" json:"reversalOf,omitempty"`
	ReserveMeta ReserveAllocationList `gorm:"column:reserve_meta;type:jsonb;not null" json:"reserveMeta,omitempty"`
	Remark      string                `gorm:"column:remark;size:255;not null" json:"remark"`
	PostedAt    time.Time             `gorm:"column:posted_at;not null" json:"postedAt"`
	PostedBy    *uuid.UUID            `gorm:"column:posted_by;type:uuid" json:"postedBy,omitempty"`
}

func (InvLedger) TableName() string { return "inv_ledger" }

// InvReserve 库存预留表（inv_reserve）。
type InvReserve struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ReserveType string          `gorm:"column:reserve_type;size:16;not null" json:"reserveType"`
	BillType    string          `gorm:"column:bill_type;size:40;not null" json:"billType"`
	BillID      uuid.UUID       `gorm:"column:bill_id;type:uuid;not null" json:"billId"`
	BillNo      string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillLineID  uuid.UUID       `gorm:"column:bill_line_id;type:uuid;not null" json:"billLineId"`
	PlanTrackNo string          `gorm:"column:plan_track_no;size:64;not null" json:"planTrackNo"`
	WarehouseID uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	LocationID  uuid.UUID       `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	ItemID      uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	BatchID     uuid.UUID       `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	StockStatus string          `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	Qty         decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	ConsumedQty decimal.Decimal `gorm:"column:consumed_qty;type:numeric(20,6);not null" json:"consumedQty"`
	ReleasedQty decimal.Decimal `gorm:"column:released_qty;type:numeric(20,6);not null" json:"releasedQty"`
	Status      string          `gorm:"column:status;size:16;not null" json:"status"`
	CreatedBy   *uuid.UUID      `gorm:"column:created_by;type:uuid" json:"createdBy,omitempty"`
	CreatedAt   time.Time       `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedAt   time.Time       `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (InvReserve) TableName() string { return "inv_reserve" }

// InvBatch 批次档案表（inv_batch）。
type InvBatch struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	ItemID     uuid.UUID  `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	BatchNo    string     `gorm:"column:batch_no;size:64;not null" json:"batchNo"`
	ProdDate   *time.Time `gorm:"column:prod_date;type:date" json:"prodDate,omitempty"`
	ExpiryDate *time.Time `gorm:"column:expiry_date;type:date" json:"expiryDate,omitempty"`
	SupplierID *uuid.UUID `gorm:"column:supplier_id;type:uuid" json:"supplierId,omitempty"`
	Status     string     `gorm:"column:status;size:16;not null" json:"status"`
	Remark     string     `gorm:"column:remark;size:255;not null" json:"remark"`
	CreatedBy  *uuid.UUID `gorm:"column:created_by;type:uuid" json:"createdBy,omitempty"`
	CreatedAt  time.Time  `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (InvBatch) TableName() string { return "inv_batch" }

// InvSerial 序列号档案表（inv_serial）。
type InvSerial struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	SerialNo     string     `gorm:"column:serial_no;size:80;not null" json:"serialNo"`
	ItemID       uuid.UUID  `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	BatchID      uuid.UUID  `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	WarehouseID  uuid.UUID  `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	LocationID   uuid.UUID  `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	Status       string     `gorm:"column:status;size:16;not null" json:"status"`
	LastBillType string     `gorm:"column:last_bill_type;size:40;not null" json:"lastBillType"`
	LastBillID   *uuid.UUID `gorm:"column:last_bill_id;type:uuid" json:"lastBillId,omitempty"`
	LastBillNo   string     `gorm:"column:last_bill_no;size:40;not null" json:"lastBillNo"`
	CreatedAt    time.Time  `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedAt    time.Time  `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (InvSerial) TableName() string { return "inv_serial" }

// InvSerialTrace 序列号全生命周期流水表（inv_serial_trace）。
type InvSerialTrace struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	SerialID    uuid.UUID  `gorm:"column:serial_id;type:uuid;not null" json:"serialId"`
	SerialNo    string     `gorm:"column:serial_no;size:80;not null" json:"serialNo"`
	ItemID      uuid.UUID  `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	WarehouseID uuid.UUID  `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	LocationID  uuid.UUID  `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	BillType    string     `gorm:"column:bill_type;size:40;not null" json:"billType"`
	BillID      uuid.UUID  `gorm:"column:bill_id;type:uuid;not null" json:"billId"`
	BillNo      string     `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	Action      string     `gorm:"column:action;size:24;not null" json:"action"`
	OccurredAt  time.Time  `gorm:"column:occurred_at;not null" json:"occurredAt"`
	OperatorID  *uuid.UUID `gorm:"column:operator_id;type:uuid" json:"operatorId,omitempty"`
}

func (InvSerialTrace) TableName() string { return "inv_serial_trace" }

// InvBillSerial 单据序列号池表（inv_bill_serial）。
// 通过 pool_id 关联任意业务单据明细行，支持 10w+ 级大批量序列号的草稿暂存、分页查询与批量过账。
type InvBillSerial struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	PoolID    uuid.UUID `gorm:"column:pool_id;type:uuid;not null" json:"poolId"`
	SeqNo     int       `gorm:"column:seq_no;not null" json:"seqNo"`
	SerialNo  string    `gorm:"column:serial_no;size:80;not null" json:"serialNo"`
	CreatedAt time.Time `gorm:"column:created_at;not null" json:"createdAt"`
}

func (InvBillSerial) TableName() string { return "inv_bill_serial" }

// InvFreeze 盘点库存冻结记录表（inv_freeze）。
type InvFreeze struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	PlanID      uuid.UUID  `gorm:"column:plan_id;type:uuid;not null" json:"planId"`
	WarehouseID uuid.UUID  `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	LocationID  uuid.UUID  `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	ItemID      uuid.UUID  `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	CreatedBy   *uuid.UUID `gorm:"column:created_by;type:uuid" json:"createdBy,omitempty"`
	CreatedAt   time.Time  `gorm:"column:created_at;not null" json:"createdAt"`
}

func (InvFreeze) TableName() string { return "inv_freeze" }
