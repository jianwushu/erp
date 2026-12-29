package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// --- 1. 物料分类 ---

type Category struct {
	pgdb.BaseModel
	CatCode     string      `gorm:"size:40;not null" json:"catCode"`
	CatName     string      `gorm:"size:80;not null" json:"catName"`
	CodePrefix  string      `gorm:"-" json:"codePrefix"`
	ParentID    *uuid.UUID  `gorm:"type:uuid" json:"parentId,omitempty"`
	Ancestors   UUIDArray   `gorm:"type:uuid[];default:'{}'" json:"ancestors"`
	DateFmt      string      `gorm:"column:date_fmt;size:16;not null;default:''" json:"dateFmt"`
	SeqLen       int16       `gorm:"column:seq_len;not null;default:4" json:"seqLen"`
	ResetPolicy  string      `gorm:"column:reset_policy;size:16;not null;default:'never'" json:"resetPolicy"`
	AllowGap     bool        `gorm:"column:allow_gap;not null;default:false" json:"allowGap"`
	UseGlobalSeq bool        `gorm:"column:use_global_seq;not null;default:false" json:"useGlobalSeq"`
	Sort         int         `gorm:"default:0" json:"sort"`
	Status      string      `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark      string      `gorm:"size:255;not null;default:''" json:"remark"`
	Children    []*Category `gorm:"-" json:"children,omitempty"`
}

func (Category) TableName() string { return "mdm_category" }

// CategoryCodeSeq 物料分类编码序列（mdm_category_code_seq）。
type CategoryCodeSeq struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	CategoryID uuid.UUID `gorm:"column:category_id;type:uuid;not null" json:"categoryId"`
	ScopeKey   string    `gorm:"column:scope_key;size:64;not null" json:"scopeKey"`
	Seq        int64     `gorm:"column:seq;not null" json:"seq"`
	UpdatedAt  time.Time `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (CategoryCodeSeq) TableName() string { return "mdm_category_code_seq" }

// --- 2. 计量单位 ---

type Unit struct {
	pgdb.BaseModel
	UnitCode  string `gorm:"size:32;not null" json:"unitCode"`
	UnitName  string `gorm:"size:64;not null" json:"unitName"`
	Precision int16  `gorm:"not null;default:2" json:"precision"`
	Status    string `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark    string `gorm:"size:255;not null;default:''" json:"remark"`
}

func (Unit) TableName() string { return "mdm_unit" }

// --- 3. 税率 ---

type TaxRate struct {
	pgdb.BaseModel
	TaxCode   string          `gorm:"size:32;not null" json:"taxCode"`
	TaxName   string          `gorm:"size:64;not null" json:"taxName"`
	Rate      decimal.Decimal `gorm:"type:numeric(7,4);not null;default:0" json:"rate"`
	IsDefault bool            `gorm:"not null;default:false" json:"isDefault"`
	Status    string          `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark    string          `gorm:"size:255;not null;default:''" json:"remark"`
}

func (TaxRate) TableName() string { return "mdm_tax_rate" }

// --- 4. 币种 ---

type Currency struct {
	pgdb.BaseModel
	CurrencyCode string          `gorm:"size:16;not null" json:"currencyCode"`
	CurrencyName string          `gorm:"size:64;not null" json:"currencyName"`
	Symbol       string          `gorm:"size:16;not null;default:''" json:"symbol"`
	ExchangeRate decimal.Decimal `gorm:"type:numeric(18,6);not null;default:1" json:"exchangeRate"`
	IsBase       bool            `gorm:"not null;default:false" json:"isBase"`
	Status       string          `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark       string          `gorm:"size:255;not null;default:''" json:"remark"`
}

func (Currency) TableName() string { return "mdm_currency" }

// --- 5. 结算条件 ---

type PaymentTerm struct {
	pgdb.BaseModel
	TermCode   string           `gorm:"size:32;not null" json:"termCode"`
	TermName   string           `gorm:"size:64;not null" json:"termName"`
	CreditDays int              `gorm:"not null;default:0" json:"creditDays"`
	Stages     PaymentStageList `gorm:"type:jsonb;not null;default:'[]'" json:"stages"`
	Status     string           `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark     string           `gorm:"size:255;not null;default:''" json:"remark"`
}

func (PaymentTerm) TableName() string { return "mdm_payment_term" }
