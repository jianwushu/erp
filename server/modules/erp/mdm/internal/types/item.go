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

type ItemListQuery struct {
	httpx.PageQuery
	Keyword     string `form:"keyword"`
	CategoryID  string `form:"categoryId"`
	ItemType    string `form:"itemType"`
	SupplyType  string `form:"supplyType"`
	NeedInspect string `form:"needInspect"`
	Status      string `form:"status"`
}

type SaveItemUomReq struct {
	UnitID         uuid.UUID       `json:"unitId" binding:"required"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	Barcode        string          `json:"barcode"`
	IsPurDefault   bool            `json:"isPurDefault"`
	IsSalDefault   bool            `json:"isSalDefault"`
}

type SaveItemImageReq struct {
	FileID  uuid.UUID `json:"fileId" binding:"required"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

type SaveItemReq struct {
	ItemCode         string             `json:"itemCode"`
	ItemName         string             `json:"itemName" binding:"required"`
	Spec             string             `json:"spec"`
	Model            string             `json:"model"`
	Barcode          string             `json:"barcode"`
	CategoryID       *uuid.UUID         `json:"categoryId"`
	ItemType         string             `json:"itemType"`
	NeedStock        *bool              `json:"needStock"`
	SupplyType       string             `json:"supplyType"`
	BaseUnitID       uuid.UUID          `json:"baseUnitId" binding:"required"`
	TrackMode        string             `json:"trackMode"`
	EnableExpiry     bool               `json:"enableExpiry"`
	ShelfLifeDays    int                `json:"shelfLifeDays"`
	NeedInspect      bool               `json:"needInspect"`
	SafetyStock      decimal.Decimal    `json:"safetyStock"`
	MinStock         decimal.Decimal    `json:"minStock"`
	MaxStock         decimal.Decimal    `json:"maxStock"`
	LeadTimeDays     int                `json:"leadTimeDays"`
	RefPurPrice      decimal.Decimal    `json:"refPurPrice"`
	RefSalPrice      decimal.Decimal    `json:"refSalPrice"`
	StdCost          decimal.Decimal    `json:"stdCost"`
	StdLaborCost     decimal.Decimal    `json:"stdLaborCost"`
	StdOverheadCost  decimal.Decimal    `json:"stdOverheadCost"`
	DefaultTaxRateID *uuid.UUID         `json:"defaultTaxRateId"`
	DefaultWhID      *uuid.UUID         `json:"defaultWhId"`
	CoverFileID      *uuid.UUID         `json:"coverFileId"`
	ExtAttrs         map[string]any     `json:"extAttrs"`
	Status           string             `json:"status"`
	Remark           string             `json:"remark"`
	Uoms             []SaveItemUomReq   `json:"uoms"`
	Images           []SaveItemImageReq `json:"images"`
}

// ============================================================================
// 出参（Resp / DTO）
// ============================================================================

// ItemUomResp 物料辅助单位响应 DTO。
type ItemUomResp struct {
	ID             uuid.UUID       `json:"id"`
	ItemID         uuid.UUID       `json:"itemId"`
	UnitID         uuid.UUID       `json:"unitId"`
	UnitCode       string          `json:"unitCode,omitempty"`
	UnitName       string          `json:"unitName,omitempty"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	Barcode        string          `json:"barcode"`
	IsPurDefault   bool            `json:"isPurDefault"`
	IsSalDefault   bool            `json:"isSalDefault"`
}

// ItemImageResp 物料图片响应 DTO。
type ItemImageResp struct {
	ID      uuid.UUID `json:"id"`
	ItemID  uuid.UUID `json:"itemId"`
	FileID  uuid.UUID `json:"fileId"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

// ItemResp 物料主档响应 DTO（接入 erpkit/mask 字段脱敏）。
type ItemResp struct {
	ID                uuid.UUID        `json:"id"`
	ItemCode          string           `json:"itemCode"`
	ItemName          string           `json:"itemName"`
	Spec              string           `json:"spec"`
	Model             string           `json:"model"`
	Barcode           string           `json:"barcode"`
	CategoryID        *uuid.UUID       `json:"categoryId,omitempty"`
	CategoryName      string           `json:"categoryName,omitempty"`
	ItemType          string           `json:"itemType"`
	NeedStock         bool             `json:"needStock"`
	SupplyType        string           `json:"supplyType"`
	BaseUnitID        uuid.UUID        `json:"baseUnitId"`
	BaseUnitCode      string           `json:"baseUnitCode,omitempty"`
	BaseUnitName      string           `json:"baseUnitName,omitempty"`
	BaseUnitPrecision int16            `json:"baseUnitPrecision"`
	TrackMode         string           `json:"trackMode"`
	EnableExpiry      bool             `json:"enableExpiry"`
	ShelfLifeDays     int              `json:"shelfLifeDays"`
	NeedInspect       bool             `json:"needInspect"`
	SafetyStock       decimal.Decimal  `json:"safetyStock"`
	MinStock          decimal.Decimal  `json:"minStock"`
	MaxStock          decimal.Decimal  `json:"maxStock"`
	LeadTimeDays      int              `json:"leadTimeDays"`
	RefPurPrice       *decimal.Decimal `json:"refPurPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	RefSalPrice       *decimal.Decimal `json:"refSalPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	StdCost           *decimal.Decimal `json:"stdCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StdLaborCost      *decimal.Decimal `json:"stdLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StdOverheadCost   *decimal.Decimal `json:"stdOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	DefaultTaxRateID  *uuid.UUID       `json:"defaultTaxRateId,omitempty"`
	DefaultWhID       *uuid.UUID       `json:"defaultWhId,omitempty"`
	CoverFileID       *uuid.UUID       `json:"coverFileId,omitempty"`
	ExtAttrs          map[string]any   `json:"extAttrs"`
	Status            string           `json:"status"`
	Remark            string           `json:"remark"`
	BomCount          int              `json:"bomCount"`
	DefaultBomID      *uuid.UUID       `json:"defaultBomId,omitempty"`
	DefaultBomCode    string           `json:"defaultBomCode,omitempty"`
	DefaultBomVersion string           `json:"defaultBomVersion,omitempty"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
	Uoms              []ItemUomResp    `json:"uoms,omitempty"`
	Images            []ItemImageResp  `json:"images,omitempty"`
}
