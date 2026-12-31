package api

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// 伙伴类型常量（mdm_partner_contact / mdm_partner_address / GetPartner 共用）。
const (
	PartnerTypeSupplier = "supplier"
	PartnerTypeCustomer = "customer"
)

// 伙伴状态常量。
const (
	PartnerStatusPotential = "potential"
	PartnerStatusActive    = "active"
	PartnerStatusFrozen    = "frozen"
	PartnerStatusBlacklist = "blacklist"
)

// 仓库类型常量（对齐 docs/91 §5）。
const (
	WhTypeNormal  = "normal"
	WhTypeDefect  = "defect"
	WhTypeTransit = "transit"
	WhTypeVirtual = "virtual"
)

// 物料追踪方式常量（对齐 docs/91 §5）。
const (
	TrackModeNone   = "none"
	TrackModeBatch  = "batch"
	TrackModeSerial = "serial"
)

// 物料属性常量（对齐 docs/91 §5）。
const (
	ItemTypeRaw      = "raw"
	ItemTypeSemi     = "semi"
	ItemTypeFinished = "finished"
	ItemTypeGoods    = "goods"
	ItemTypeService  = "service"
)

// 补货方式常量（对齐 docs/91 §5）。
const (
	SupplyTypeBuy       = "buy"
	SupplyTypeMake      = "make"
	SupplyTypeOutsource = "outsource"
)

// ItemInfo 物料主档只读摘要（跨模块共享）。
type ItemInfo struct {
	ID                uuid.UUID       `json:"id"`
	ItemCode          string          `json:"itemCode"`
	ItemName          string          `json:"itemName"`
	Spec              string          `json:"spec"`
	Model             string          `json:"model"`
	Barcode           string          `json:"barcode"`
	CategoryID        *uuid.UUID      `json:"categoryId,omitempty"`
	ItemType          string          `json:"itemType"`
	NeedStock         bool            `json:"needStock"`
	SupplyType        string          `json:"supplyType"`
	BaseUnitID        uuid.UUID       `json:"baseUnitId"`
	BaseUnitCode      string          `json:"baseUnitCode"`
	BaseUnitName      string          `json:"baseUnitName"`
	BaseUnitPrecision int16           `json:"baseUnitPrecision"`
	TrackMode         string          `json:"trackMode"`
	EnableExpiry      bool            `json:"enableExpiry"`
	ShelfLifeDays     int             `json:"shelfLifeDays"`
	NeedInspect       bool            `json:"needInspect"`
	SafetyStock       decimal.Decimal `json:"safetyStock"`
	MinStock          decimal.Decimal `json:"minStock"`
	MaxStock          decimal.Decimal `json:"maxStock"`
	LeadTimeDays      int             `json:"leadTimeDays"`
	RefPurPrice       decimal.Decimal `json:"refPurPrice"`
	RefSalPrice       decimal.Decimal `json:"refSalPrice"`
	StdCost           decimal.Decimal `json:"stdCost"`
	StdLaborCost      decimal.Decimal `json:"stdLaborCost"`
	StdOverheadCost   decimal.Decimal `json:"stdOverheadCost"`
	DefaultTaxRateID  *uuid.UUID      `json:"defaultTaxRateId,omitempty"`
	DefaultWhID       *uuid.UUID      `json:"defaultWhId,omitempty"`
	CoverFileID       *uuid.UUID      `json:"coverFileId,omitempty"`
	Status            string          `json:"status"`
}

// ItemImageInfo 物料图片只读摘要（跨模块共享）。
type ItemImageInfo struct {
	FileID  uuid.UUID `json:"fileId"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

// PartnerInfo 供应商/客户只读摘要（跨模块共享）。
type PartnerInfo struct {
	PartnerType      string          `json:"partnerType"`
	ID               uuid.UUID       `json:"id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	ShortName        string          `json:"shortName"`
	Grade            string          `json:"grade"`
	CreditScore      decimal.Decimal `json:"creditScore"`
	Status           string          `json:"status"`
	TaxNo            string          `json:"taxNo,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	BankName         string          `json:"bankName,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	BankAccount      string          `json:"bankAccount,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	DefaultTaxRateID *uuid.UUID      `json:"defaultTaxRateId,omitempty"`
	CurrencyCode     string          `json:"currencyCode"`
	PaymentTermID    *uuid.UUID      `json:"paymentTermId,omitempty"`
	CreditLimit      decimal.Decimal `json:"creditLimit"`
	CreditDays       int             `json:"creditDays"`
	PriceLevel       string          `json:"priceLevel"`
	OwnerID          *uuid.UUID      `json:"ownerId,omitempty"`
	DeptID           *uuid.UUID      `json:"deptId,omitempty"`
}

// PartnerDeliveryInfo 供应商/客户默认收发货联系人与地址摘要（跨模块共享）。
type PartnerDeliveryInfo struct {
	ReceiverName    string `json:"receiverName"`
	ReceiverPhone   string `json:"receiverPhone" mask:"erp:field:partner_contact" sens:"S3"`
	ShippingAddress string `json:"shippingAddress" sens:"S3"`
}

// SupplierOption 供应商下拉精简选项（仅业务引用所需字段，不含联系人/银行/税号等敏感信息）。
type SupplierOption struct {
	ID           uuid.UUID `json:"id"`
	SupplierCode string    `json:"supplierCode"`
	SupplierName string    `json:"supplierName"`
	ShortName    string    `json:"shortName,omitempty"`
	CurrencyCode string    `json:"currencyCode,omitempty"`
}

// CustomerOption 客户下拉精简选项（仅业务引用所需字段，不含联系人/银行/税号等敏感信息）。
type CustomerOption struct {
	ID            uuid.UUID  `json:"id"`
	CustomerCode  string     `json:"customerCode"`
	CustomerName  string     `json:"customerName"`
	ShortName     string     `json:"shortName,omitempty"`
	CurrencyCode  string     `json:"currencyCode,omitempty"`
	PriceLevel    string     `json:"priceLevel,omitempty"`
	PaymentTermID *uuid.UUID `json:"paymentTermId,omitempty"`
}

// PaymentTermOption 结算条件下拉精简选项。
type PaymentTermOption struct {
	ID         uuid.UUID `json:"id"`
	TermCode   string    `json:"termCode"`
	TermName   string    `json:"termName"`
	CreditDays int       `json:"creditDays"`
}

// ItemOption 物料下拉精简只读选项（参考价字段按 L5 字段权限自动脱敏）。
// ItemUomOption 物料辅助单位精简只读选项。
type ItemUomOption struct {
	UnitID         uuid.UUID       `json:"unitId"`
	UnitName       string          `json:"unitName,omitempty"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	IsPurDefault   bool            `json:"isPurDefault"`
	IsSalDefault   bool            `json:"isSalDefault"`
}

type ItemOption struct {
	ID               uuid.UUID        `json:"id"`
	ItemCode         string           `json:"itemCode"`
	ItemName         string           `json:"itemName"`
	Spec             string           `json:"spec,omitempty"`
	Model            string           `json:"model,omitempty"`
	ItemType         string           `json:"itemType"`
	NeedStock        bool             `json:"needStock"`
	SupplyType       string           `json:"supplyType"`
	CategoryID       *uuid.UUID       `json:"categoryId,omitempty"`
	BaseUnitID       uuid.UUID        `json:"baseUnitId"`
	BaseUnitName     string           `json:"baseUnitName,omitempty"`
	Uoms             []ItemUomOption  `json:"uoms,omitempty"`
	TrackMode        string           `json:"trackMode"`
	EnableExpiry     bool             `json:"enableExpiry"`
	ShelfLifeDays    int              `json:"shelfLifeDays"`
	NeedInspect      bool             `json:"needInspect"`
	LeadTimeDays     int              `json:"leadTimeDays"`
	DefaultTaxRateID *uuid.UUID       `json:"defaultTaxRateId,omitempty"`
	DefaultWhID      *uuid.UUID       `json:"defaultWhId,omitempty"`
	CoverFileID      *uuid.UUID       `json:"coverFileId,omitempty"`
	RefPurPrice      *decimal.Decimal `json:"refPurPrice" mask:"erp:field:pur_price"`
	RefSalPrice      *decimal.Decimal `json:"refSalPrice" mask:"erp:field:sal_price"`
}

// CategoryOption 物料分类下拉精简只读选项。
type CategoryOption struct {
	ID           uuid.UUID  `json:"id"`
	ParentID     *uuid.UUID `json:"parentId,omitempty"`
	CatCode      string     `json:"catCode"`
	CatName      string     `json:"catName"`
	CodePrefix   string     `json:"codePrefix"`
	DateFmt      string     `json:"dateFmt"`
	SeqLen       int16      `json:"seqLen"`
	ResetPolicy  string     `json:"resetPolicy"`
	AllowGap     bool       `json:"allowGap"`
	UseGlobalSeq bool       `json:"useGlobalSeq"`
}

// LocationOption 库位下拉精简只读选项（受 L4 仓库权限过滤）。
type LocationOption struct {
	ID          uuid.UUID `json:"id"`
	WarehouseID uuid.UUID `json:"warehouseId"`
	LocCode     string    `json:"locCode"`
	LocName     string    `json:"locName"`
}

// WarehouseInfo 仓库只读摘要。
type WarehouseInfo struct {
	ID             uuid.UUID  `json:"id"`
	WhCode         string     `json:"whCode"`
	WhName         string     `json:"whName"`
	WhType         string     `json:"whType"`
	ManagerID      *uuid.UUID `json:"managerId,omitempty"`
	Address        string     `json:"address,omitempty"`
	AllowNegative  bool       `json:"allowNegative"`
	EnableLocation bool       `json:"enableLocation"`
	Status         string     `json:"status"`
}

// LocationInfo 库位只读摘要。
type LocationInfo struct {
	ID          uuid.UUID `json:"id"`
	WarehouseID uuid.UUID `json:"warehouseId"`
	LocCode     string    `json:"locCode"`
	LocName     string    `json:"locName"`
	Zone        string    `json:"zone"`
	Status      string    `json:"status"`
}

// TaxRateInfo 税率只读摘要。
type TaxRateInfo struct {
	ID        uuid.UUID       `json:"id"`
	TaxCode   string          `json:"taxCode"`
	TaxName   string          `json:"taxName"`
	Rate      decimal.Decimal `json:"rate"`
	IsDefault bool            `json:"isDefault"`
}

// CurrencyInfo 币种只读摘要。
type CurrencyInfo struct {
	ID           uuid.UUID       `json:"id"`
	CurrencyCode string          `json:"currencyCode"`
	CurrencyName string          `json:"currencyName"`
	Symbol       string          `json:"symbol"`
	ExchangeRate decimal.Decimal `json:"exchangeRate"`
	IsBase       bool            `json:"isBase"`
}

// WarehouseScope 当前用户的仓库访问范围（L4 权限）。
type WarehouseScope struct {
	All          bool        `json:"all"`
	WarehouseIDs []uuid.UUID `json:"warehouseIds"`
}

// BomExplodeOpts BOM 展开选项（WP-08 实现）。
type BomExplodeOpts struct {
	MultiLevel   bool // true=多层展平直至采购件/原材料，false=单层直接子件
	MergeSame    bool // 多层展平时是否按 child_item_id 合并净需求
	IncludeScrap bool // 是否包含损耗率（默认 true）
}

// BomExplodeLine BOM 展开结果行（WP-08 实现）。
type BomExplodeLine struct {
	Level         int             `json:"level"`
	BomID         uuid.UUID       `json:"bomId"`
	BomItemID     uuid.UUID       `json:"bomItemId"`
	ParentItemID  uuid.UUID       `json:"parentItemId"`
	ChildItemID   uuid.UUID       `json:"childItemId"`
	ItemCode      string          `json:"itemCode"`
	ItemName      string          `json:"itemName"`
	Spec          string          `json:"spec"`
	ItemType      string          `json:"itemType"`
	SupplyType    string          `json:"supplyType"`
	CoverFileID   *uuid.UUID      `json:"coverFileId,omitempty"`
	UnitID        uuid.UUID       `json:"unitId"`
	UnitName      string          `json:"unitName"`
	Qty           decimal.Decimal `json:"qty"`
	BaseQty       decimal.Decimal `json:"baseQty"`
	ScrapRate     decimal.Decimal `json:"scrapRate"`
	NetQty        decimal.Decimal  `json:"netQty"`
	RefCost       *decimal.Decimal `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	RefAmount     *decimal.Decimal `json:"refAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	PositionNo    string          `json:"positionNo"`
	IsKey         bool            `json:"isKey"`
	IssueWhID     *uuid.UUID      `json:"issueWhId,omitempty"`
	ChildBomID    *uuid.UUID      `json:"childBomId,omitempty"`
}

// BomCompareHeader BOM 并排对比头部摘要（WP-08 实现）。
type BomCompareHeader struct {
	ID                uuid.UUID        `json:"id"`
	BomCode           string           `json:"bomCode"`
	BomName           string           `json:"bomName"`
	BomType           string           `json:"bomType"`
	Version           string           `json:"version"`
	IsDefault         bool             `json:"isDefault"`
	DocStatus         string           `json:"docStatus"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	CoverFileID       *uuid.UUID       `json:"coverFileId,omitempty"`
	ItemCount         int              `json:"itemCount"`
	EstCostExclTax    *decimal.Decimal `json:"estCostExclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstCostInclTax    *decimal.Decimal `json:"estCostInclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
}

// BomCompareCell 矩阵对比单元格。
type BomCompareCell struct {
	BomID     uuid.UUID        `json:"bomId"`
	Present   bool             `json:"present"`
	Qty       *decimal.Decimal `json:"qty,omitempty"`
	ScrapRate *decimal.Decimal `json:"scrapRate,omitempty"`
	NetQty    *decimal.Decimal `json:"netQty,omitempty"`
	EstCost   *decimal.Decimal `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	DiffType  string           `json:"diffType"` // same / added / removed / changed
}

// BomCompareRow 矩阵对比行（按子件物料并集）。
type BomCompareRow struct {
	ChildItemID uuid.UUID        `json:"childItemId"`
	ItemCode    string           `json:"itemCode"`
	ItemName    string           `json:"itemName"`
	Spec        string           `json:"spec"`
	UnitName    string           `json:"unitName"`
	CoverFileID *uuid.UUID       `json:"coverFileId,omitempty"`
	HasDiff     bool             `json:"hasDiff"`
	Cells       []BomCompareCell `json:"cells"`
}

// BomCompareResult 同一成品多 BOM 差异矩阵结果（WP-08 实现）。
type BomCompareResult struct {
	ParentItemID uuid.UUID          `json:"parentItemId"`
	Headers      []BomCompareHeader `json:"headers"`
	Rows         []BomCompareRow    `json:"rows"`
}

// BomSummary BOM 头部只读摘要（供 mfg 跨模块调用）。
type BomSummary struct {
	ID           uuid.UUID       `json:"id"`
	BomCode      string          `json:"bomCode"`
	ParentItemID uuid.UUID       `json:"parentItemId"`
	BomName      string          `json:"bomName"`
	BomType      string          `json:"bomType"`
	Version      string          `json:"version"`
	IsDefault    bool            `json:"isDefault"`
	BaseQty      decimal.Decimal `json:"baseQty"`
	DocStatus    string          `json:"docStatus"`
	CoverFileID  *uuid.UUID      `json:"coverFileId,omitempty"`
}

// BomSubstituteInfo BOM 子件替代料只读摘要（供 mfg 替代料补位调用）。
type BomSubstituteInfo struct {
	ID             uuid.UUID       `json:"id"`
	BomID          uuid.UUID       `json:"bomId"`
	BomItemID      uuid.UUID       `json:"bomItemId"`
	SubItemID      uuid.UUID       `json:"subItemId"`
	SubItemCode    string          `json:"subItemCode"`
	SubItemName    string          `json:"subItemName"`
	SubSpec        string          `json:"subSpec"`
	SubUnitID      uuid.UUID       `json:"subUnitId"`
	SubUnitName    string          `json:"subUnitName"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	Priority       int             `json:"priority"`
	Remark         string          `json:"remark"`
}

// RefEntityType 基础资料引用检查实体类型。
type RefEntityType string

const (
	RefEntityItem        RefEntityType = "item"
	RefEntitySupplier    RefEntityType = "supplier"
	RefEntityCustomer    RefEntityType = "customer"
	RefEntityWarehouse   RefEntityType = "warehouse"
	RefEntityLocation    RefEntityType = "location"
	RefEntityTaxRate     RefEntityType = "tax_rate"
	RefEntityPaymentTerm RefEntityType = "payment_term"
	RefEntityBom         RefEntityType = "bom"
)

// RefCheckResult 基础资料被业务单据/库存引用的检查结果。
type RefCheckResult struct {
	Used   bool   // 是否被任意历史业务记录/库存引用（用于拦截删除与锁定关键属性）
	Active bool   // 是否存在在途单据或现存库存 > 0（用于拦截停用/反审）
	Reason string // 面向用户的简短原因说明
}

// RefChecker 由下游业务模块（inv/pur/sal/mfg 等）注册到 mdm 的轻量引用检查回调。
type RefChecker func(ctx context.Context, entity RefEntityType, id uuid.UUID) (RefCheckResult, error)

// Service mdm 对外服务接口（供 inv/pur/sal/mfg/mcp 跨模块调用）。
type Service interface {
	// RegisterRefChecker 注册下游业务模块的基础资料引用检查回调（用于删除/停用/关键属性变更保护）。
	RegisterRefChecker(name string, fn RefChecker)
	GetItems(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ItemInfo, error)
	GetItemImages(ctx context.Context, itemIDs []uuid.UUID) (map[uuid.UUID][]ItemImageInfo, error)
	GetItemByCode(ctx context.Context, code string) (*ItemInfo, error)
	GetPartner(ctx context.Context, partnerType string, id uuid.UUID) (*PartnerInfo, error)
	GetPartners(ctx context.Context, partnerType string, ids []uuid.UUID) (map[uuid.UUID]PartnerInfo, error)
	GetPartnerDeliveryInfo(ctx context.Context, partnerType string, id uuid.UUID) (*PartnerDeliveryInfo, error)
	GetWarehouse(ctx context.Context, id uuid.UUID) (*WarehouseInfo, error)
	GetWarehouses(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]WarehouseInfo, error)
	ListActiveWarehouses(ctx context.Context) ([]WarehouseInfo, error)
	GetLocation(ctx context.Context, id uuid.UUID) (*LocationInfo, error)
	GetLocations(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]LocationInfo, error)
	GetTaxRate(ctx context.Context, id uuid.UUID) (*TaxRateInfo, error)
	GetCurrency(ctx context.Context, code string) (*CurrencyInfo, error)
	GetPaymentTerm(ctx context.Context, id uuid.UUID) (*PaymentTermOption, error)

	// 业务下拉精简只读选项（仅启用状态，字段最小化，不含联系人/银行等敏感信息）：
	// 供业务模块聚合到本模块 options 接口，避免前端为下拉选项直接调用受权限码保护的基础资料列表接口。
	ListActiveSuppliers(ctx context.Context) ([]SupplierOption, error)
	PageActiveSuppliers(ctx context.Context, keyword string, page, pageSize int) ([]SupplierOption, int64, error)
	ListActiveCustomers(ctx context.Context) ([]CustomerOption, error)
	PageActiveCustomers(ctx context.Context, keyword string, page, pageSize int) ([]CustomerOption, int64, error)
	ListActivePaymentTerms(ctx context.Context) ([]PaymentTermOption, error)
	ListActiveTaxRates(ctx context.Context) ([]TaxRateInfo, error)
	ListActiveCurrencies(ctx context.Context) ([]CurrencyInfo, error)
	ListActiveItems(ctx context.Context, keyword string, limit int) ([]ItemOption, error)
	PageActiveItems(ctx context.Context, keyword string, page, pageSize int) ([]ItemOption, int64, error)
	ListActiveCategories(ctx context.Context) ([]CategoryOption, error)
	ListActiveLocations(ctx context.Context, warehouseID *uuid.UUID) ([]LocationOption, error)

	// L4 仓库数据权限
	UserWarehouses(ctx context.Context) (WarehouseScope, error)
	AllowsWarehouse(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	ApplyWarehouseScope(ctx context.Context, db *gorm.DB, column string) (*gorm.DB, error)

	// 多单位换算：将 (itemID, unitID, qty) 折算为基本单位数量
	ConvertUom(ctx context.Context, itemID, unitID uuid.UUID, qty decimal.Decimal) (decimal.Decimal, error)

	// BOM 能力（WP-08 实现 + WP-16 扩展只读查询）
	GetBomSummary(ctx context.Context, bomID uuid.UUID) (*BomSummary, error)
	GetDefaultBom(ctx context.Context, parentItemID uuid.UUID) (*BomSummary, error)
	ListActiveBomsByParent(ctx context.Context, parentItemID uuid.UUID) ([]BomSummary, error)
	ListBomSubstitutes(ctx context.Context, bomItemIDs []uuid.UUID) (map[uuid.UUID][]BomSubstituteInfo, error)
	ExplodeBom(ctx context.Context, bomID uuid.UUID, planQty decimal.Decimal, opts BomExplodeOpts) ([]BomExplodeLine, error)
	CompareBoms(ctx context.Context, bomIDs []uuid.UUID) (*BomCompareResult, error)
}
