package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 1. 期初库存单（inv_init / inv_init_item）
// ============================================================================

type InvInit struct {
	pgdb.BaseModel
	BillNo        string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate      time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	WarehouseID   uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	DocStatus     string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	PostSeq       int             `gorm:"column:post_seq;not null;default:0" json:"postSeq"`
	TotalQty           decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null" json:"totalQty"`
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null" json:"totalAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TaxIncluded        bool            `gorm:"column:tax_included;not null;default:false" json:"taxIncluded"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null" json:"totalTaxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null" json:"totalAmountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string          `gorm:"column:source_channel;size:16;not null" json:"sourceChannel"`
	Remark        string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version       int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy    *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
}

func (InvInit) TableName() string { return "inv_init" }

type InvInitItem struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	InitID      uuid.UUID       `gorm:"column:init_id;type:uuid;not null" json:"initId"`
	LineNo      int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID      uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	LocationID  uuid.UUID       `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	BatchNo     string          `gorm:"column:batch_no;size:64;not null" json:"batchNo"`
	ProdDate    *time.Time      `gorm:"column:prod_date;type:date" json:"prodDate,omitempty"`
	ExpiryDate  *time.Time      `gorm:"column:expiry_date;type:date" json:"expiryDate,omitempty"`
	StockStatus string          `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	Qty         decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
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

func (InvInitItem) TableName() string { return "inv_init_item" }

// ============================================================================
// 2. 其他入库单（inv_other_in / inv_other_in_item）
// ============================================================================

type InvOtherIn struct {
	pgdb.BaseModel
	BillNo        string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate      time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	WarehouseID   uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	ReasonCode    string          `gorm:"column:reason_code;size:32;not null" json:"reasonCode"`
	DeptID        *uuid.UUID      `gorm:"column:dept_id;type:uuid" json:"deptId,omitempty"`
	HandlerID     *uuid.UUID      `gorm:"column:handler_id;type:uuid" json:"handlerId,omitempty"`
	DocStatus     string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	PostSeq       int             `gorm:"column:post_seq;not null;default:0" json:"postSeq"`
	TotalQty           decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null" json:"totalQty"`
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null" json:"totalAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TaxIncluded        bool            `gorm:"column:tax_included;not null;default:false" json:"taxIncluded"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null" json:"totalTaxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null" json:"totalAmountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string          `gorm:"column:source_channel;size:16;not null" json:"sourceChannel"`
	Remark        string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version       int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy    *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
}

func (InvOtherIn) TableName() string { return "inv_other_in" }

type InvOtherInItem struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OtherInID   uuid.UUID       `gorm:"column:other_in_id;type:uuid;not null" json:"otherInId"`
	LineNo      int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID      uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	LocationID  uuid.UUID       `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	BatchNo     string          `gorm:"column:batch_no;size:64;not null" json:"batchNo"`
	ProdDate    *time.Time      `gorm:"column:prod_date;type:date" json:"prodDate,omitempty"`
	ExpiryDate  *time.Time      `gorm:"column:expiry_date;type:date" json:"expiryDate,omitempty"`
	StockStatus string          `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	Qty         decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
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

func (InvOtherInItem) TableName() string { return "inv_other_in_item" }

// ============================================================================
// 3. 其他出库单（inv_other_out / inv_other_out_item）
// ============================================================================

type InvOtherOut struct {
	pgdb.BaseModel
	BillNo        string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate      time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	WarehouseID   uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	ReasonCode    string          `gorm:"column:reason_code;size:32;not null" json:"reasonCode"`
	DeptID        *uuid.UUID      `gorm:"column:dept_id;type:uuid" json:"deptId,omitempty"`
	HandlerID     *uuid.UUID      `gorm:"column:handler_id;type:uuid" json:"handlerId,omitempty"`
	DocStatus     string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	PostSeq       int             `gorm:"column:post_seq;not null;default:0" json:"postSeq"`
	TotalQty           decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null" json:"totalQty"`
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null" json:"totalAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TaxIncluded        bool            `gorm:"column:tax_included;not null;default:false" json:"taxIncluded"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null" json:"totalTaxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null" json:"totalAmountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string          `gorm:"column:source_channel;size:16;not null" json:"sourceChannel"`
	Remark        string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version       int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy    *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
}

func (InvOtherOut) TableName() string { return "inv_other_out" }

type InvOtherOutItem struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OtherOutID  uuid.UUID       `gorm:"column:other_out_id;type:uuid;not null" json:"otherOutId"`
	LineNo      int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID      uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	LocationID  uuid.UUID       `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	BatchID     uuid.UUID       `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	BatchNo     string          `gorm:"column:batch_no;size:64;not null" json:"batchNo"`
	StockStatus string          `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	Qty         decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	UnitCost        decimal.Decimal `gorm:"column:unit_cost;type:numeric(20,6);not null" json:"unitCost" mask:"erp:field:inv_cost" sens:"S2"`
	Amount          decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null" json:"amount" mask:"erp:field:inv_cost" sens:"S2"`
	TaxRate         decimal.Decimal `gorm:"column:tax_rate;type:numeric(8,4);not null" json:"taxRate"`
	UnitCostWithTax decimal.Decimal `gorm:"column:unit_cost_with_tax;type:numeric(20,6);not null" json:"unitCostWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	TaxAmount       decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null" json:"taxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	AmountWithTax   decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null" json:"amountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	SerialPoolID    *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount     int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	SerialPreview   []string        `gorm:"-" json:"serialPreview,omitempty"`
	SrcType         string          `gorm:"column:src_type;size:40;not null;default:''" json:"srcType,omitempty"`
	SrcID           *uuid.UUID      `gorm:"column:src_id;type:uuid" json:"srcId,omitempty"`
	SrcLineID       *uuid.UUID      `gorm:"column:src_line_id;type:uuid" json:"srcLineId,omitempty"`
	Remark      string          `gorm:"column:remark;size:255;not null" json:"remark"`
}

func (InvOtherOutItem) TableName() string { return "inv_other_out_item" }

// ============================================================================
// 4. 调拨单（inv_transfer / inv_transfer_item）
// ============================================================================

type InvTransfer struct {
	pgdb.BaseModel
	BillNo         string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate       time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	FromWhID       uuid.UUID       `gorm:"column:from_wh_id;type:uuid;not null" json:"fromWhId"`
	ToWhID         uuid.UUID       `gorm:"column:to_wh_id;type:uuid;not null" json:"toWhId"`
	TransferMode   string          `gorm:"column:transfer_mode;size:16;not null" json:"transferMode"` // one_step | two_step
	InStatus       string          `gorm:"column:in_status;size:16;not null" json:"inStatus"`        // none | in_transit | received
	DocStatus      string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	PostSeq        int             `gorm:"column:post_seq;not null;default:0" json:"postSeq"`
	ReceivePostSeq int             `gorm:"column:receive_post_seq;not null;default:0" json:"receivePostSeq"`
	TotalQty           decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null" json:"totalQty"`
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null" json:"totalAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null" json:"totalTaxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null" json:"totalAmountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string          `gorm:"column:source_channel;size:16;not null" json:"sourceChannel"`
	Remark         string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version        int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy     *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt     *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
	ReceivedBy     *uuid.UUID      `gorm:"column:received_by;type:uuid" json:"receivedBy,omitempty"`
	ReceivedAt     *time.Time      `gorm:"column:received_at" json:"receivedAt,omitempty"`
}

func (InvTransfer) TableName() string { return "inv_transfer" }

type InvTransferItem struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	TransferID     uuid.UUID       `gorm:"column:transfer_id;type:uuid;not null" json:"transferId"`
	LineNo         int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID         uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	FromLocationID uuid.UUID       `gorm:"column:from_location_id;type:uuid;not null" json:"fromLocationId"`
	ToLocationID   uuid.UUID       `gorm:"column:to_location_id;type:uuid;not null" json:"toLocationId"`
	BatchID        uuid.UUID       `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	BatchNo        string          `gorm:"column:batch_no;size:64;not null" json:"batchNo"`
	StockStatus    string          `gorm:"column:stock_status;size:16;not null" json:"stockStatus"`
	Qty            decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	UnitCost        decimal.Decimal `gorm:"column:unit_cost;type:numeric(20,6);not null" json:"unitCost" mask:"erp:field:inv_cost" sens:"S2"`
	Amount          decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null" json:"amount" mask:"erp:field:inv_cost" sens:"S2"`
	TaxRate         decimal.Decimal `gorm:"column:tax_rate;type:numeric(8,4);not null" json:"taxRate"`
	UnitCostWithTax decimal.Decimal `gorm:"column:unit_cost_with_tax;type:numeric(20,6);not null" json:"unitCostWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	TaxAmount       decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null" json:"taxAmount" mask:"erp:field:inv_cost" sens:"S2"`
	AmountWithTax   decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null" json:"amountWithTax" mask:"erp:field:inv_cost" sens:"S2"`
	SerialPoolID    *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount     int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	SerialPreview   []string        `gorm:"-" json:"serialPreview,omitempty"`
	Remark         string          `gorm:"column:remark;size:255;not null" json:"remark"`
}

func (InvTransferItem) TableName() string { return "inv_transfer_item" }

// ============================================================================
// 5. 领用申请单（inv_requisition / inv_requisition_item）
// ============================================================================

type InvRequisition struct {
	pgdb.BaseModel
	BillNo        string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate      time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	DeptID        *uuid.UUID      `gorm:"column:dept_id;type:uuid" json:"deptId,omitempty"`
	ApplicantID   *uuid.UUID      `gorm:"column:applicant_id;type:uuid" json:"applicantId,omitempty"`
	WarehouseID   *uuid.UUID      `gorm:"column:warehouse_id;type:uuid" json:"warehouseId,omitempty"`
	PurposeCode   string          `gorm:"column:purpose_code;size:32;not null" json:"purposeCode"`
	RequiredDate  *time.Time      `gorm:"column:required_date;type:date" json:"requiredDate,omitempty"`
	DocStatus     string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	ExecStatus    string          `gorm:"column:exec_status;size:16;not null" json:"execStatus"`
	Closed        bool            `gorm:"column:closed;not null;default:false" json:"closed"`
	ClosedBy      *uuid.UUID      `gorm:"column:closed_by;type:uuid" json:"closedBy,omitempty"`
	ClosedAt      *time.Time      `gorm:"column:closed_at" json:"closedAt,omitempty"`
	CloseReason   string          `gorm:"column:close_reason;size:500;not null" json:"closeReason"`
	SourceChannel string          `gorm:"column:source_channel;size:16;not null" json:"sourceChannel"`
	TotalQty      decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null" json:"totalQty"`
	EstAmount     decimal.Decimal `gorm:"column:est_amount;type:numeric(20,2);not null" json:"estAmount" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version       int             `gorm:"column:version;not null;default:1" json:"version"`
	WfInstanceID  *uuid.UUID      `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
	ApprovedBy    *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
}

func (InvRequisition) TableName() string { return "inv_requisition" }

type InvRequisitionItem struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	RequisitionID uuid.UUID       `gorm:"column:requisition_id;type:uuid;not null" json:"requisitionId"`
	LineNo        int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID        uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID        uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty           decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	LinkedQty     decimal.Decimal `gorm:"column:linked_qty;type:numeric(20,6);not null" json:"linkedQty"`
	ExecutedQty   decimal.Decimal `gorm:"column:executed_qty;type:numeric(20,6);not null" json:"executedQty"`
	EstUnitCost   decimal.Decimal `gorm:"column:est_unit_cost;type:numeric(20,6);not null" json:"estUnitCost" mask:"erp:field:inv_cost" sens:"S2"`
	EstAmount     decimal.Decimal `gorm:"column:est_amount;type:numeric(20,2);not null" json:"estAmount" mask:"erp:field:inv_cost" sens:"S2"`
	RequiredDate  *time.Time      `gorm:"column:required_date;type:date" json:"requiredDate,omitempty"`
	Closed        bool            `gorm:"column:closed;not null;default:false" json:"closed"`
	Remark        string          `gorm:"column:remark;size:255;not null" json:"remark"`
}

func (InvRequisitionItem) TableName() string { return "inv_requisition_item" }
