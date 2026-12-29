package types

import (
	"time"

	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 入参（Query / Req）
// ============================================================================

type PartnerListQuery struct {
	httpx.PageQuery
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
	Grade    string `form:"grade"`
	Category string `form:"category"`
}

type SavePartnerContactReq struct {
	Name      string `json:"name" binding:"required"`
	Title     string `json:"title"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	IsDefault bool   `json:"isDefault"`
	Remark    string `json:"remark"`
}

type SavePartnerAddressReq struct {
	Label     string `json:"label"`
	Address   string `json:"address" binding:"required"`
	Receiver  string `json:"receiver"`
	Phone     string `json:"phone"`
	IsDefault bool   `json:"isDefault"`
}

type SaveSupplierReq struct {
	SupplierCode     string                  `json:"supplierCode" binding:"required"`
	SupplierName     string                  `json:"supplierName" binding:"required"`
	ShortName        string                  `json:"shortName"`
	Category         string                  `json:"category"`
	Grade            string                  `json:"grade"`
	CreditScore      *decimal.Decimal        `json:"creditScore"`
	Status           string                  `json:"status"`
	TaxNo            string                  `json:"taxNo"`
	BankName         string                  `json:"bankName"`
	BankAccount      string                  `json:"bankAccount"`
	DefaultTaxRateID *uuid.UUID              `json:"defaultTaxRateId"`
	CurrencyCode     string                  `json:"currencyCode"`
	PaymentTermID    *uuid.UUID              `json:"paymentTermId"`
	OwnerID          *uuid.UUID              `json:"ownerId"`
	DeptID           *uuid.UUID              `json:"deptId"`
	Remark           string                  `json:"remark"`
	Contacts         []SavePartnerContactReq `json:"contacts"`
	Addresses        []SavePartnerAddressReq `json:"addresses"`
}

type SaveCustomerReq struct {
	CustomerCode     string                  `json:"customerCode" binding:"required"`
	CustomerName     string                  `json:"customerName" binding:"required"`
	ShortName        string                  `json:"shortName"`
	Category         string                  `json:"category"`
	Grade            string                  `json:"grade"`
	CreditScore      *decimal.Decimal        `json:"creditScore"`
	Status           string                  `json:"status"`
	CreditLimit      decimal.Decimal         `json:"creditLimit"`
	CreditDays       int                     `json:"creditDays"`
	PriceLevel       string                  `json:"priceLevel"`
	TaxNo            string                  `json:"taxNo"`
	BankName         string                  `json:"bankName"`
	BankAccount      string                  `json:"bankAccount"`
	DefaultTaxRateID *uuid.UUID              `json:"defaultTaxRateId"`
	CurrencyCode     string                  `json:"currencyCode"`
	PaymentTermID    *uuid.UUID              `json:"paymentTermId"`
	SalesmanID       *uuid.UUID              `json:"salesmanId"`
	DeptID           *uuid.UUID              `json:"deptId"`
	Remark           string                  `json:"remark"`
	Contacts         []SavePartnerContactReq `json:"contacts"`
	Addresses        []SavePartnerAddressReq `json:"addresses"`
}

// ============================================================================
// 出参（Resp / DTO）
// ============================================================================

// PartnerContactResp 联系人响应 DTO（phone/email 接入 S3 脱敏）。
type PartnerContactResp struct {
	ID          uuid.UUID `json:"id"`
	PartnerType string    `json:"partnerType"`
	PartnerID   uuid.UUID `json:"partnerId"`
	Name        string    `json:"name"`
	Title       string    `json:"title"`
	Phone       string    `json:"phone" mask:"erp:field:partner_contact" sens:"S3"`
	Email       string    `json:"email" mask:"erp:field:partner_contact" sens:"S3"`
	IsDefault   bool      `json:"isDefault"`
	Remark      string    `json:"remark"`
}

// PartnerAddressResp 收发货地址响应 DTO（phone 接入 S3 脱敏）。
type PartnerAddressResp struct {
	ID          uuid.UUID `json:"id"`
	PartnerType string    `json:"partnerType"`
	PartnerID   uuid.UUID `json:"partnerId"`
	Label       string    `json:"label"`
	Address     string    `json:"address" mask:"erp:field:partner_contact" sens:"S3"`
	Receiver    string    `json:"receiver" mask:"erp:field:partner_contact" sens:"S3"`
	Phone       string    `json:"phone" mask:"erp:field:partner_contact" sens:"S3"`
	IsDefault   bool      `json:"isDefault"`
}

// SupplierResp 供应商响应 DTO（taxNo/bankName/bankAccount 接入 S3 脱敏）。
type SupplierResp struct {
	ID               uuid.UUID            `json:"id"`
	SupplierCode     string               `json:"supplierCode"`
	SupplierName     string               `json:"supplierName"`
	ShortName        string               `json:"shortName"`
	Category         string               `json:"category"`
	Grade            string               `json:"grade"`
	CreditScore      decimal.Decimal      `json:"creditScore"`
	Status           string               `json:"status"`
	TaxNo            string               `json:"taxNo" mask:"erp:field:partner_contact" sens:"S3"`
	BankName         string               `json:"bankName" mask:"erp:field:partner_contact" sens:"S3"`
	BankAccount      string               `json:"bankAccount" mask:"erp:field:partner_contact" sens:"S3"`
	DefaultTaxRateID *uuid.UUID           `json:"defaultTaxRateId,omitempty"`
	CurrencyCode     string               `json:"currencyCode"`
	PaymentTermID    *uuid.UUID           `json:"paymentTermId,omitempty"`
	OwnerID          *uuid.UUID           `json:"ownerId,omitempty"`
	DeptID           *uuid.UUID           `json:"deptId,omitempty"`
	Remark           string               `json:"remark"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
	Contacts         []PartnerContactResp `json:"contacts,omitempty"`
	Addresses        []PartnerAddressResp `json:"addresses,omitempty"`
}

// CustomerResp 客户响应 DTO（creditLimit 标 S2，taxNo/bankName/bankAccount 标 S3）。
type CustomerResp struct {
	ID               uuid.UUID            `json:"id"`
	CustomerCode     string               `json:"customerCode"`
	CustomerName     string               `json:"customerName"`
	ShortName        string               `json:"shortName"`
	Category         string               `json:"category"`
	Grade            string               `json:"grade"`
	CreditScore      decimal.Decimal      `json:"creditScore"`
	Status           string               `json:"status"`
	CreditLimit      *decimal.Decimal     `json:"creditLimit,omitempty" sens:"S2"`
	CreditDays       int                  `json:"creditDays"`
	PriceLevel       string               `json:"priceLevel"`
	TaxNo            string               `json:"taxNo" mask:"erp:field:partner_contact" sens:"S3"`
	BankName         string               `json:"bankName" mask:"erp:field:partner_contact" sens:"S3"`
	BankAccount      string               `json:"bankAccount" mask:"erp:field:partner_contact" sens:"S3"`
	DefaultTaxRateID *uuid.UUID           `json:"defaultTaxRateId,omitempty"`
	CurrencyCode     string               `json:"currencyCode"`
	PaymentTermID    *uuid.UUID           `json:"paymentTermId,omitempty"`
	SalesmanID       *uuid.UUID           `json:"salesmanId,omitempty"`
	DeptID           *uuid.UUID           `json:"deptId,omitempty"`
	Remark           string               `json:"remark"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
	Contacts         []PartnerContactResp `json:"contacts,omitempty"`
	Addresses        []PartnerAddressResp `json:"addresses,omitempty"`
}
