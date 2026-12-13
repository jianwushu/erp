package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// --- 供应商、客户及联系人/地址 ---

type Supplier struct {
	pgdb.BaseModel
	SupplierCode     string          `gorm:"size:64;not null" json:"supplierCode"`
	SupplierName     string          `gorm:"size:128;not null" json:"supplierName"`
	ShortName        string          `gorm:"size:64;not null;default:''" json:"shortName"`
	Category         string          `gorm:"size:64;not null;default:''" json:"category"`
	Grade            string          `gorm:"size:8;not null;default:'B'" json:"grade"`
	CreditScore      decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"creditScore"`
	Status           string          `gorm:"size:16;not null;default:'active'" json:"status"`
	TaxNo            string          `gorm:"size:64;not null;default:''" json:"taxNo"`
	BankName         string          `gorm:"size:128;not null;default:''" json:"bankName"`
	BankAccount      string          `gorm:"size:64;not null;default:''" json:"bankAccount"`
	DefaultTaxRateID *uuid.UUID      `gorm:"type:uuid" json:"defaultTaxRateId,omitempty"`
	CurrencyCode     string          `gorm:"size:16;not null;default:'CNY'" json:"currencyCode"`
	PaymentTermID    *uuid.UUID      `gorm:"type:uuid" json:"paymentTermId,omitempty"`
	OwnerID          *uuid.UUID      `gorm:"type:uuid" json:"ownerId,omitempty"`
	DeptID           *uuid.UUID      `gorm:"type:uuid" json:"deptId,omitempty"`
	Remark           string          `gorm:"size:500;not null;default:''" json:"remark"`
}

func (Supplier) TableName() string { return "mdm_supplier" }

type Customer struct {
	pgdb.BaseModel
	CustomerCode     string          `gorm:"size:64;not null" json:"customerCode"`
	CustomerName     string          `gorm:"size:128;not null" json:"customerName"`
	ShortName        string          `gorm:"size:64;not null;default:''" json:"shortName"`
	Category         string          `gorm:"size:64;not null;default:''" json:"category"`
	Grade            string          `gorm:"size:8;not null;default:'B'" json:"grade"`
	CreditScore      decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"creditScore"`
	Status           string          `gorm:"size:16;not null;default:'active'" json:"status"`
	CreditLimit      decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"creditLimit"`
	CreditDays       int             `gorm:"not null;default:0" json:"creditDays"`
	PriceLevel       string          `gorm:"size:32;not null;default:''" json:"priceLevel"`
	TaxNo            string          `gorm:"size:64;not null;default:''" json:"taxNo"`
	BankName         string          `gorm:"size:128;not null;default:''" json:"bankName"`
	BankAccount      string          `gorm:"size:64;not null;default:''" json:"bankAccount"`
	DefaultTaxRateID *uuid.UUID      `gorm:"type:uuid" json:"defaultTaxRateId,omitempty"`
	CurrencyCode     string          `gorm:"size:16;not null;default:'CNY'" json:"currencyCode"`
	PaymentTermID    *uuid.UUID      `gorm:"type:uuid" json:"paymentTermId,omitempty"`
	SalesmanID       *uuid.UUID      `gorm:"type:uuid" json:"salesmanId,omitempty"`
	DeptID           *uuid.UUID      `gorm:"type:uuid" json:"deptId,omitempty"`
	Remark           string          `gorm:"size:500;not null;default:''" json:"remark"`
}

func (Customer) TableName() string { return "mdm_customer" }

type PartnerContact struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	PartnerType string    `gorm:"size:16;not null" json:"partnerType"`
	PartnerID   uuid.UUID `gorm:"type:uuid;not null" json:"partnerId"`
	Name        string    `gorm:"size:64;not null" json:"name"`
	Title       string    `gorm:"size:64;not null;default:''" json:"title"`
	Phone       string    `gorm:"size:32;not null;default:''" json:"phone"`
	Email       string    `gorm:"size:128;not null;default:''" json:"email"`
	IsDefault   bool      `gorm:"not null;default:false" json:"isDefault"`
	Remark      string    `gorm:"size:255;not null;default:''" json:"remark"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (PartnerContact) TableName() string { return "mdm_partner_contact" }

type PartnerAddress struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	PartnerType string    `gorm:"size:16;not null" json:"partnerType"`
	PartnerID   uuid.UUID `gorm:"type:uuid;not null" json:"partnerId"`
	Label       string    `gorm:"size:64;not null;default:''" json:"label"`
	Address     string    `gorm:"size:300;not null" json:"address"`
	Receiver    string    `gorm:"size:64;not null;default:''" json:"receiver"`
	Phone       string    `gorm:"size:32;not null;default:''" json:"phone"`
	IsDefault   bool      `gorm:"not null;default:false" json:"isDefault"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (PartnerAddress) TableName() string { return "mdm_partner_address" }
