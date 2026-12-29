package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// InvCountPlan 盘点方案表（inv_count_plan）。
type InvCountPlan struct {
	pgdb.BaseModel
	PlanNo               string            `gorm:"column:plan_no;size:40;not null" json:"planNo"`
	PlanName             string            `gorm:"column:plan_name;size:120;not null" json:"planName"`
	WarehouseID          uuid.UUID         `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	CountType            string            `gorm:"column:count_type;size:16;not null" json:"countType"`
	BlindMode            bool              `gorm:"column:blind_mode;not null;default:false" json:"blindMode"`
	FreezeStock          bool              `gorm:"column:freeze_stock;not null;default:true" json:"freezeStock"`
	FilterConfig         CountFilterConfig `gorm:"column:filter_config;type:jsonb;not null" json:"filterConfig"`
	RecountRateThreshold decimal.Decimal   `gorm:"column:recount_rate_threshold;type:numeric(8,4);not null" json:"recountRateThreshold"`
	RecountAmtThreshold  decimal.Decimal   `gorm:"column:recount_amt_threshold;type:numeric(20,2);not null" json:"recountAmtThreshold"`
	Status               string            `gorm:"column:status;size:20;not null" json:"status"`
	SnapshotAt           *time.Time        `gorm:"column:snapshot_at" json:"snapshotAt,omitempty"`
	Remark               string            `gorm:"column:remark;size:500;not null" json:"remark"`
	Version              int               `gorm:"column:version;not null;default:1" json:"version"`
}

func (InvCountPlan) TableName() string { return "inv_count_plan" }

// InvCount 盘点单主表（inv_count）。
type InvCount struct {
	pgdb.BaseModel
	CountNo      string    `gorm:"column:count_no;size:40;not null" json:"countNo"`
	PlanID       uuid.UUID `gorm:"column:plan_id;type:uuid;not null" json:"planId"`
	PlanNo       string    `gorm:"-" json:"planNo,omitempty"`
	WarehouseID  uuid.UUID `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	CountType    string    `gorm:"column:count_type;size:16;not null" json:"countType"`
	BlindMode    bool      `gorm:"column:blind_mode;not null;default:false" json:"blindMode"`
	FreezeStock  bool      `gorm:"column:freeze_stock;not null;default:true" json:"freezeStock"`
	SnapshotAt   time.Time `gorm:"column:snapshot_at;not null" json:"snapshotAt"`
	Status       string    `gorm:"column:status;size:20;not null" json:"status"`
	TotalItems   int       `gorm:"column:total_items;not null;default:0" json:"totalItems"`
	DiffItems    int       `gorm:"column:diff_items;not null;default:0" json:"diffItems"`
	RecountItems int       `gorm:"column:recount_items;not null;default:0" json:"recountItems"`
	Remark       string    `gorm:"column:remark;size:500;not null" json:"remark"`
	Version      int       `gorm:"column:version;not null;default:1" json:"version"`
}

func (InvCount) TableName() string { return "inv_count" }

// InvCountItem 盘点单明细表（inv_count_item）。
type InvCountItem struct {
	ID          uuid.UUID        `gorm:"type:uuid;primaryKey" json:"id"`
	CountID     uuid.UUID        `gorm:"column:count_id;type:uuid;not null" json:"countId"`
	LineNo      int              `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID      uuid.UUID        `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	LocationID  uuid.UUID        `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	BatchID     uuid.UUID        `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	StockStatus string           `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	BookQty     decimal.Decimal  `gorm:"column:book_qty;type:numeric(20,6);not null" json:"bookQty"`
	FirstQty    *decimal.Decimal `gorm:"column:first_qty;type:numeric(20,6)" json:"firstQty,omitempty"`
	RecountQty  *decimal.Decimal `gorm:"column:recount_qty;type:numeric(20,6)" json:"recountQty,omitempty"`
	FinalQty    *decimal.Decimal `gorm:"column:final_qty;type:numeric(20,6)" json:"finalQty,omitempty"`
	DiffQty     decimal.Decimal  `gorm:"column:diff_qty;type:numeric(20,6);not null" json:"diffQty"`
	DiffRate    decimal.Decimal  `gorm:"column:diff_rate;type:numeric(10,4);not null" json:"diffRate"`
	UnitCost          decimal.Decimal  `gorm:"column:unit_cost;type:numeric(20,6);not null" json:"unitCost" mask:"erp:field:inv_cost" sens:"S2"`
	DiffAmount        decimal.Decimal  `gorm:"column:diff_amount;type:numeric(20,2);not null" json:"diffAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TaxRate           decimal.Decimal  `gorm:"column:tax_rate;type:numeric(8,4);not null" json:"taxRate"`
	UnitCostWithTax   decimal.Decimal  `gorm:"column:unit_cost_with_tax;type:numeric(20,6);not null" json:"unitCostWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	DiffTaxAmount     decimal.Decimal  `gorm:"column:diff_tax_amount;type:numeric(20,2);not null" json:"diffTaxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	DiffAmountWithTax decimal.Decimal  `gorm:"column:diff_amount_with_tax;type:numeric(20,2);not null" json:"diffAmountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	NeedRecount       bool             `gorm:"column:need_recount;not null;default:false" json:"needRecount"`
	SerialPoolID *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount  int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	Remark      string           `gorm:"column:remark;size:255;not null" json:"remark"`
}

func (InvCountItem) TableName() string { return "inv_count_item" }

// InvCountDiff 盘盈盘亏单主表（inv_count_diff）。
type InvCountDiff struct {
	pgdb.BaseModel
	BillNo       string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate     time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	PlanID       uuid.UUID       `gorm:"column:plan_id;type:uuid;not null" json:"planId"`
	CountID      uuid.UUID       `gorm:"column:count_id;type:uuid;not null" json:"countId"`
	CountNo      string          `gorm:"-" json:"countNo,omitempty"`
	WarehouseID  uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	DocStatus    string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	PostSeq      int             `gorm:"column:post_seq;not null;default:0" json:"postSeq"`
	ProfitQty           decimal.Decimal `gorm:"column:profit_qty;type:numeric(20,6);not null" json:"profitQty"`
	ProfitAmount        decimal.Decimal `gorm:"column:profit_amount;type:numeric(20,2);not null" json:"profitAmount" mask:"erp:field:inv_cost" sens:"S2"`
	ProfitTaxAmount     decimal.Decimal `gorm:"column:profit_tax_amount;type:numeric(20,2);not null" json:"profitTaxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	ProfitAmountWithTax decimal.Decimal `gorm:"column:profit_amount_with_tax;type:numeric(20,2);not null" json:"profitAmountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	LossQty             decimal.Decimal `gorm:"column:loss_qty;type:numeric(20,6);not null" json:"lossQty"`
	LossAmount          decimal.Decimal `gorm:"column:loss_amount;type:numeric(20,2);not null" json:"lossAmount" mask:"erp:field:inv_cost" sens:"S2"`
	LossTaxAmount       decimal.Decimal `gorm:"column:loss_tax_amount;type:numeric(20,2);not null" json:"lossTaxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	LossAmountWithTax   decimal.Decimal `gorm:"column:loss_amount_with_tax;type:numeric(20,2);not null" json:"lossAmountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	NetAmount           decimal.Decimal `gorm:"-" json:"netAmount" mask:"erp:field:inv_cost" sens:"S2"`
	Remark       string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version      int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy   *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt   *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
}

func (InvCountDiff) TableName() string { return "inv_count_diff" }

// InvCountDiffItem 盘盈盘亏单明细表（inv_count_diff_item）。
type InvCountDiffItem struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	DiffID      uuid.UUID       `gorm:"column:diff_id;type:uuid;not null" json:"diffId"`
	CountItemID uuid.UUID       `gorm:"column:count_item_id;type:uuid;not null" json:"countItemId"`
	LineNo      int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID      uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	ItemCode    string          `gorm:"-" json:"itemCode,omitempty"`
	ItemName    string          `gorm:"-" json:"itemName,omitempty"`
	LocationID  uuid.UUID       `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	BatchID     uuid.UUID       `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	StockStatus string          `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	Direction   string          `gorm:"column:direction;size:8;not null" json:"direction"` // in(盘盈) | out(盘亏)
	Qty         decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	BookQty     decimal.Decimal `gorm:"-" json:"bookQty"`
	ActualQty   decimal.Decimal `gorm:"-" json:"actualQty"`
	DiffQty     decimal.Decimal `gorm:"-" json:"diffQty"`
	UnitCost        decimal.Decimal `gorm:"column:unit_cost;type:numeric(20,6);not null" json:"unitCost" mask:"erp:field:inv_cost" sens:"S2"`
	Amount          decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null" json:"amount" mask:"erp:field:inv_cost" sens:"S2"`
	TaxRate         decimal.Decimal `gorm:"column:tax_rate;type:numeric(8,4);not null" json:"taxRate"`
	UnitCostWithTax decimal.Decimal `gorm:"column:unit_cost_with_tax;type:numeric(20,6);not null" json:"unitCostWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	TaxAmount       decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null" json:"taxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	AmountWithTax   decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null" json:"amountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	SerialPoolID    *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount     int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	SerialPreview   []string        `gorm:"-" json:"serialPreview,omitempty"`
	Remark      string          `gorm:"column:remark;size:255;not null" json:"remark"`
}

func (InvCountDiffItem) TableName() string { return "inv_count_diff_item" }
