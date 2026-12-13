package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// WP-19 fin 财务接口核心模型（8 张表，全部支持多租户）
// ============================================================================

// FinAP 应付单（由采购入库/采购退料自动生成或手工录入）。
type FinAP struct {
	pgdb.BaseModel
	BillNo         string          `gorm:"size:64;not null" json:"billNo"`
	BillDate       time.Time       `gorm:"type:date;not null" json:"billDate"`
	SupplierID     uuid.UUID       `gorm:"type:uuid;not null" json:"supplierId"`
	SourceBillType string          `gorm:"size:32;not null;default:''" json:"sourceBillType"`
	SourceBillID   *uuid.UUID      `gorm:"type:uuid" json:"sourceBillId,omitempty"`
	SourceBillNo   string          `gorm:"size:64;not null;default:''" json:"sourceBillNo"`
	IsRed          bool            `gorm:"not null;default:false" json:"isRed"`
	CurrencyCode   string          `gorm:"size:16;not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate   decimal.Decimal `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	Amount         decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amount"`
	TaxAmount      decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"taxAmount"`
	AmountWithTax  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amountWithTax"`
	SettledAmount  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"settledAmount"`
	BalanceAmount  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"balanceAmount"`
	DueDate        *time.Time      `gorm:"type:date" json:"dueDate,omitempty"`
	DocStatus      string          `gorm:"size:16;not null;default:'approved'" json:"docStatus"`
	VoucherID      *uuid.UUID      `gorm:"type:uuid" json:"voucherId,omitempty"`
	ApprovedBy     *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt     *time.Time      `json:"approvedAt,omitempty"`
	Remark         string          `gorm:"size:500;not null;default:''" json:"remark"`
	Version        int             `gorm:"not null;default:1" json:"version"`
}

func (FinAP) TableName() string { return "fin_ap" }

// FinAR 应收单（由销售出库/销售退货自动生成或手工录入）。
type FinAR struct {
	pgdb.BaseModel
	BillNo         string          `gorm:"size:64;not null" json:"billNo"`
	BillDate       time.Time       `gorm:"type:date;not null" json:"billDate"`
	CustomerID     uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	SourceBillType string          `gorm:"size:32;not null;default:''" json:"sourceBillType"`
	SourceBillID   *uuid.UUID      `gorm:"type:uuid" json:"sourceBillId,omitempty"`
	SourceBillNo   string          `gorm:"size:64;not null;default:''" json:"sourceBillNo"`
	IsRed          bool            `gorm:"not null;default:false" json:"isRed"`
	CurrencyCode   string          `gorm:"size:16;not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate   decimal.Decimal `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	Amount         decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amount"`
	TaxAmount      decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"taxAmount"`
	AmountWithTax  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amountWithTax"`
	CostAmount     decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"costAmount"`
	SettledAmount  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"settledAmount"`
	BalanceAmount  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"balanceAmount"`
	DueDate        *time.Time      `gorm:"type:date" json:"dueDate,omitempty"`
	LastSettledAt  *time.Time      `json:"lastSettledAt,omitempty"`
	DocStatus      string          `gorm:"size:16;not null;default:'approved'" json:"docStatus"`
	VoucherID      *uuid.UUID      `gorm:"type:uuid" json:"voucherId,omitempty"`
	ApprovedBy     *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt     *time.Time      `json:"approvedAt,omitempty"`
	Remark         string          `gorm:"size:500;not null;default:''" json:"remark"`
	Version        int             `gorm:"not null;default:1" json:"version"`
}

func (FinAR) TableName() string { return "fin_ar" }

// FinPayment 付款单（支持普通付款/预付款，关联银行账户与回单附件）。
type FinPayment struct {
	pgdb.BaseModel
	BillNo          string          `gorm:"size:64;not null" json:"billNo"`
	BillDate        time.Time       `gorm:"type:date;not null" json:"billDate"`
	SupplierID      uuid.UUID       `gorm:"type:uuid;not null" json:"supplierId"`
	PayType         string          `gorm:"size:16;not null;default:'normal'" json:"payType"` // normal / prepay
	BankAccount     string          `gorm:"size:128;not null;default:''" json:"bankAccount"`
	PayMethod       string          `gorm:"size:32;not null;default:'bank_transfer'" json:"payMethod"`
	CurrencyCode    string          `gorm:"size:16;not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate    decimal.Decimal `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	Amount          decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amount"`
	SettledAmount   decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"settledAmount"`
	UnsettledAmount decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"unsettledAmount"`
	AttachmentIDs   string          `gorm:"type:jsonb;not null;default:'[]'" json:"attachmentIds"`
	DocStatus       string          `gorm:"size:16;not null;default:'draft'" json:"docStatus"`
	VoucherID       *uuid.UUID      `gorm:"type:uuid" json:"voucherId,omitempty"`
	ApprovedBy      *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt      *time.Time      `json:"approvedAt,omitempty"`
	Remark          string          `gorm:"size:500;not null;default:''" json:"remark"`
	Version         int             `gorm:"not null;default:1" json:"version"`
}

func (FinPayment) TableName() string { return "fin_payment" }

// FinCollection 收款单（支持普通收款/预收款）。
type FinCollection struct {
	pgdb.BaseModel
	BillNo          string          `gorm:"size:64;not null" json:"billNo"`
	BillDate        time.Time       `gorm:"type:date;not null" json:"billDate"`
	CustomerID      uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	CollectType     string          `gorm:"size:16;not null;default:'normal'" json:"collectType"` // normal / precollect
	BankAccount     string          `gorm:"size:128;not null;default:''" json:"bankAccount"`
	PayMethod       string          `gorm:"size:32;not null;default:'bank_transfer'" json:"payMethod"`
	CurrencyCode    string          `gorm:"size:16;not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate    decimal.Decimal `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	Amount          decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amount"`
	SettledAmount   decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"settledAmount"`
	UnsettledAmount decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"unsettledAmount"`
	AttachmentIDs   string          `gorm:"type:jsonb;not null;default:'[]'" json:"attachmentIds"`
	DocStatus       string          `gorm:"size:16;not null;default:'draft'" json:"docStatus"`
	VoucherID       *uuid.UUID      `gorm:"type:uuid" json:"voucherId,omitempty"`
	ApprovedBy      *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt      *time.Time      `json:"approvedAt,omitempty"`
	Remark          string          `gorm:"size:500;not null;default:''" json:"remark"`
	Version         int             `gorm:"not null;default:1" json:"version"`
}

func (FinCollection) TableName() string { return "fin_collection" }

// FinSettle 核销记录表（多对多核销付款↔应付、收款↔应收）。
type FinSettle struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	Direction    string          `gorm:"size:8;not null" json:"direction"` // ap / ar
	TargetBillID uuid.UUID       `gorm:"type:uuid;not null" json:"targetBillId"`
	TargetBillNo string          `gorm:"size:64;not null;default:''" json:"targetBillNo"`
	FundBillID   uuid.UUID       `gorm:"type:uuid;not null" json:"fundBillId"`
	FundBillNo   string          `gorm:"size:64;not null;default:''" json:"fundBillNo"`
	PartnerID    uuid.UUID       `gorm:"type:uuid;not null" json:"partnerId"`
	SettleDate   time.Time       `gorm:"type:date;not null" json:"settleDate"`
	SettleAmount decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"settleAmount"`
	IsReversed   bool            `gorm:"not null;default:false" json:"isReversed"`
	Remark       string          `gorm:"size:500;not null;default:''" json:"remark"`
	CreatedBy    *uuid.UUID      `gorm:"type:uuid" json:"createdBy,omitempty"`
	CreatedAt    time.Time       `gorm:"autoCreateTime" json:"createdAt"`
}

func (FinSettle) TableName() string { return "fin_settle" }

// FinVoucherTpl 业务凭证生成模板（按 bill_type 匹配借贷分录规则）。
type FinVoucherTpl struct {
	pgdb.BaseModel
	Code           string `gorm:"size:64;not null" json:"code"`
	Name           string `gorm:"size:128;not null" json:"name"`
	SourceBillType string `gorm:"size:32;not null" json:"sourceBillType"`
	VoucherWord    string `gorm:"size:16;not null;default:'记'" json:"voucherWord"`
	SummaryTpl     string `gorm:"size:255;not null;default:''" json:"summaryTpl"`
	EntriesJSON    string `gorm:"type:jsonb;not null;default:'[]'" json:"entriesJson"`
	Enabled        bool   `gorm:"not null;default:true" json:"enabled"`
	Remark         string `gorm:"size:500;not null;default:''" json:"remark"`
}

func (FinVoucherTpl) TableName() string { return "fin_voucher_tpl" }

// FinVoucher 业务凭证主表（强制借贷平衡 ∑debit == ∑credit）。
type FinVoucher struct {
	pgdb.BaseModel
	BillNo            string          `gorm:"size:64;not null" json:"billNo"`
	VoucherWord       string          `gorm:"size:16;not null;default:'记'" json:"voucherWord"`
	VoucherDate       time.Time       `gorm:"type:date;not null" json:"voucherDate"`
	PeriodMonth       string          `gorm:"size:7;not null" json:"periodMonth"` // YYYY-MM
	SourceBillType    string          `gorm:"size:32;not null;default:''" json:"sourceBillType"`
	SourceBillID      *uuid.UUID      `gorm:"type:uuid" json:"sourceBillId,omitempty"`
	SourceBillNo      string          `gorm:"size:64;not null;default:''" json:"sourceBillNo"`
	Summary           string          `gorm:"size:255;not null;default:''" json:"summary"`
	TotalDebit        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalDebit"`
	TotalCredit       decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalCredit"`
	DocStatus         string          `gorm:"size:16;not null;default:'draft'" json:"docStatus"`
	ExternalVoucherNo string          `gorm:"size:64;not null;default:''" json:"externalVoucherNo"`
	ExportedFormat    string          `gorm:"size:32;not null;default:''" json:"exportedFormat"`
	ExportedAt        *time.Time      `json:"exportedAt,omitempty"`
	ApprovedBy        *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt        *time.Time      `json:"approvedAt,omitempty"`
	Remark            string          `gorm:"size:500;not null;default:''" json:"remark"`
	Version           int             `gorm:"not null;default:1" json:"version"`
}

func (FinVoucher) TableName() string { return "fin_voucher" }

// FinVoucherItem 业务凭证分录明细表。
type FinVoucherItem struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	VoucherID      uuid.UUID       `gorm:"type:uuid;not null" json:"voucherId"`
	LineNo         int             `gorm:"not null;default:1" json:"lineNo"`
	Summary        string          `gorm:"size:255;not null;default:''" json:"summary"`
	AccountCode    string          `gorm:"size:64;not null" json:"accountCode"`
	AccountName    string          `gorm:"size:128;not null;default:''" json:"accountName"`
	Direction      string          `gorm:"size:8;not null" json:"direction"` // debit / credit
	DebitAmount    decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"debitAmount"`
	CreditAmount   decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"creditAmount"`
	AuxPartnerType string          `gorm:"size:16;not null;default:''" json:"auxPartnerType"`
	AuxPartnerID   *uuid.UUID      `gorm:"type:uuid" json:"auxPartnerId,omitempty"`
	AuxPartnerName string          `gorm:"size:128;not null;default:''" json:"auxPartnerName"`
	AuxWarehouseID *uuid.UUID      `gorm:"type:uuid" json:"auxWarehouseId,omitempty"`
	AuxDeptID      *uuid.UUID      `gorm:"type:uuid" json:"auxDeptId,omitempty"`
	AuxItemID      *uuid.UUID      `gorm:"type:uuid" json:"auxItemId,omitempty"`
	SourceBillNo   string          `gorm:"size:64;not null;default:''" json:"sourceBillNo"`
	CreatedAt      time.Time       `gorm:"autoCreateTime" json:"createdAt"`
}

func (FinVoucherItem) TableName() string { return "fin_voucher_item" }
