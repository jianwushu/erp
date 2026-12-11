package master

import (
	"encoding/json"

	"github.com/erp-base/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Category struct {
	pgdb.TenantModel
	ParentID *uuid.UUID `json:"parentId" gorm:"type:uuid"`
	CatCode  string     `json:"catCode" gorm:"type:varchar(64);not null"`
	CatName  string     `json:"catName" gorm:"type:varchar(128);not null"`
	TreePath string     `json:"treePath" gorm:"type:varchar(512);not null;default:'/'"`
	Sort     int        `json:"sort" gorm:"not null;default:0"`
	Status   int16      `json:"status" gorm:"not null;default:1"`
}

func (Category) TableName() string { return "scm_category" }

type Unit struct {
	pgdb.TenantModel
	UnitCode  string `json:"unitCode" gorm:"type:varchar(32);not null"`
	UnitName  string `json:"unitName" gorm:"type:varchar(64);not null"`
	Precision int16  `json:"precision" gorm:"not null;default:0"`
	Status    int16  `json:"status" gorm:"not null;default:1"`
}

func (Unit) TableName() string { return "scm_unit" }

type Item struct {
	pgdb.TenantModel
	CategoryID     *uuid.UUID      `json:"categoryId" gorm:"type:uuid"`
	ItemCode       string          `json:"itemCode" gorm:"type:varchar(64);not null"`
	ItemName       string          `json:"itemName" gorm:"type:varchar(200);not null"`
	Spec           string          `json:"spec" gorm:"type:varchar(200);not null;default:''"`
	Barcode        string          `json:"barcode" gorm:"type:varchar(64);not null;default:''"`
	ItemType       string          `json:"itemType" gorm:"type:varchar(16);not null;default:'goods'"`
	BaseUnitID     uuid.UUID       `json:"baseUnitId" gorm:"type:uuid;not null"`
	TrackMode      string          `json:"trackMode" gorm:"type:varchar(16);not null;default:'none'"` // none / batch / serial
	EnableExpiry   bool            `json:"enableExpiry" gorm:"not null;default:false"`
	ShelfLifeDays  int             `json:"shelfLifeDays" gorm:"not null;default:0"`
	MinStock       decimal.Decimal `json:"minStock" gorm:"type:numeric(18,4);not null;default:0"`
	MaxStock       decimal.Decimal `json:"maxStock" gorm:"type:numeric(18,4);not null;default:0"`
	RefPurPrice    decimal.Decimal `json:"refPurPrice" gorm:"type:numeric(18,6);not null;default:0"`
	RefSalPrice    decimal.Decimal `json:"refSalPrice" gorm:"type:numeric(18,6);not null;default:0"`
	DefaultTaxRate decimal.Decimal `json:"defaultTaxRate" gorm:"type:numeric(5,2);not null;default:13"`
	ExtAttrs       json.RawMessage `json:"extAttrs" gorm:"type:jsonb;not null;default:'{}'"`
	Status         int16           `json:"status" gorm:"not null;default:1"`
	Remark         string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (Item) TableName() string { return "scm_item" }

type ItemUOM struct {
	pgdb.TenantModel
	ItemID         uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	UnitID         uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	ConversionRate decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	Barcode        string          `json:"barcode" gorm:"type:varchar(64);not null;default:''"`
	IsPurDefault   bool            `json:"isPurDefault" gorm:"not null;default:false"`
	IsSalDefault   bool            `json:"isSalDefault" gorm:"not null;default:false"`
}

func (ItemUOM) TableName() string { return "scm_item_uom" }

type Supplier struct {
	pgdb.TenantModel
	SupplierCode   string          `json:"supplierCode" gorm:"type:varchar(64);not null"`
	SupplierName   string          `json:"supplierName" gorm:"type:varchar(200);not null"`
	ShortName      string          `json:"shortName" gorm:"type:varchar(100);not null;default:''"`
	Level          string          `json:"level" gorm:"type:varchar(16);not null;default:'B'"`
	ContactName    string          `json:"contactName" gorm:"type:varchar(64);not null;default:''"`
	Phone          string          `json:"phone" gorm:"type:varchar(32);not null;default:''"`
	Email          string          `json:"email" gorm:"type:varchar(128);not null;default:''"`
	Address        string          `json:"address" gorm:"type:varchar(300);not null;default:''"`
	TaxNo          string          `json:"taxNo" gorm:"type:varchar(64);not null;default:''"`
	DefaultTaxRate decimal.Decimal `json:"defaultTaxRate" gorm:"type:numeric(5,2);not null;default:13"`
	CurrencyCode   string          `json:"currencyCode" gorm:"type:varchar(8);not null;default:'CNY'"`
	PaymentTerms   string          `json:"paymentTerms" gorm:"type:varchar(64);not null;default:''"`
	Status         int16           `json:"status" gorm:"not null;default:1"`
	Remark         string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (Supplier) TableName() string { return "scm_supplier" }

type Customer struct {
	pgdb.TenantModel
	CustomerCode      string          `json:"customerCode" gorm:"type:varchar(64);not null"`
	CustomerName      string          `json:"customerName" gorm:"type:varchar(200);not null"`
	ShortName         string          `json:"shortName" gorm:"type:varchar(100);not null;default:''"`
	Level             string          `json:"level" gorm:"type:varchar(16);not null;default:'B'"`
	ContactName       string          `json:"contactName" gorm:"type:varchar(64);not null;default:''"`
	Phone             string          `json:"phone" gorm:"type:varchar(32);not null;default:''"`
	Email             string          `json:"email" gorm:"type:varchar(128);not null;default:''"`
	ShippingAddresses json.RawMessage `json:"shippingAddresses" gorm:"type:jsonb;not null;default:'[]'"`
	SalesmanID        *uuid.UUID      `json:"salesmanId" gorm:"type:uuid"`
	DeptID            *uuid.UUID      `json:"deptId" gorm:"type:uuid"`
	TaxNo             string          `json:"taxNo" gorm:"type:varchar(64);not null;default:''"`
	CurrencyCode      string          `json:"currencyCode" gorm:"type:varchar(8);not null;default:'CNY'"`
	PaymentTerms      string          `json:"paymentTerms" gorm:"type:varchar(64);not null;default:''"`
	CreditLimit       decimal.Decimal `json:"creditLimit" gorm:"type:numeric(18,2);not null;default:0"`
	Status            int16           `json:"status" gorm:"not null;default:1"`
	Remark            string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (Customer) TableName() string { return "scm_customer" }

type Warehouse struct {
	pgdb.TenantModel
	WhCode         string     `json:"whCode" gorm:"type:varchar(64);not null"`
	WhName         string     `json:"whName" gorm:"type:varchar(128);not null"`
	WhType         string     `json:"whType" gorm:"type:varchar(16);not null;default:'normal'"`
	ManagerID      *uuid.UUID `json:"managerId" gorm:"type:uuid"`
	Address        string     `json:"address" gorm:"type:varchar(300);not null;default:''"`
	AllowNegative  bool       `json:"allowNegative" gorm:"not null;default:false"`
	EnableLocation bool       `json:"enableLocation" gorm:"not null;default:false"`
	IsDefault      bool       `json:"isDefault" gorm:"not null;default:false"`
	Status         int16      `json:"status" gorm:"not null;default:1"`
	Remark         string     `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (Warehouse) TableName() string { return "scm_warehouse" }

type Location struct {
	pgdb.TenantModel
	WarehouseID uuid.UUID `json:"warehouseId" gorm:"type:uuid;not null"`
	ZoneCode    string    `json:"zoneCode" gorm:"type:varchar(32);not null;default:''"`
	LocCode     string    `json:"locCode" gorm:"type:varchar(64);not null"`
	LocName     string    `json:"locName" gorm:"type:varchar(128);not null"`
	Status      int16     `json:"status" gorm:"not null;default:1"`
}

func (Location) TableName() string { return "scm_location" }
