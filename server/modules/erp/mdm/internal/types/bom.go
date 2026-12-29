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

type BomListQuery struct {
	httpx.PageQuery
	Keyword      string `form:"keyword"`
	ParentItemID string `form:"parentItemId"`
	BomType      string `form:"bomType"`
	DocStatus    string `form:"docStatus"`
	IsDefault    string `form:"isDefault"`
}

type SaveBomSubstituteReq struct {
	SubItemID      uuid.UUID       `json:"subItemId" binding:"required"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	Priority       int             `json:"priority"`
	SubType        string          `json:"subType"`
	GroupNo        string          `json:"groupNo"`
	Status         string          `json:"status"`
	Remark         string          `json:"remark"`
}

type SaveBomItemReq struct {
	LineNo      int                    `json:"lineNo"`
	ChildItemID uuid.UUID              `json:"childItemId" binding:"required"`
	UnitID      uuid.UUID              `json:"unitId"`
	Qty         decimal.Decimal        `json:"qty"`
	ScrapRate   decimal.Decimal        `json:"scrapRate"`
	PositionNo  string                 `json:"positionNo"`
	IsKey       bool                   `json:"isKey"`
	ItemRole    string                 `json:"itemRole"`
	OptionGroup string                 `json:"optionGroup"`
	Sort        int                    `json:"sort"`
	IssueWhID   *uuid.UUID             `json:"issueWhId"`
	ChildBomID  *uuid.UUID             `json:"childBomId"`
	Remark      string                 `json:"remark"`
	Substitutes []SaveBomSubstituteReq `json:"substitutes"`
}

type SaveBomImageReq struct {
	FileID  uuid.UUID `json:"fileId" binding:"required"`
	Tag     string    `json:"tag"`
	Caption string    `json:"caption"`
	Version string    `json:"version"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

type SaveBomReq struct {
	BomCode       string            `json:"bomCode" binding:"required"`
	ParentItemID  uuid.UUID         `json:"parentItemId" binding:"required"`
	BomName       string            `json:"bomName" binding:"required"`
	BomType       string            `json:"bomType"`
	Version       string            `json:"version"`
	IsDefault     bool              `json:"isDefault"`
	BaseQty       decimal.Decimal   `json:"baseQty"`
	EffectiveFrom *time.Time        `json:"effectiveFrom"`
	EffectiveTo   *time.Time        `json:"effectiveTo"`
	CoverFileID   *uuid.UUID        `json:"coverFileId"`
	SourceBomID   *uuid.UUID        `json:"sourceBomId"`
	CustomAttrs   map[string]any    `json:"customAttrs"`
	Remark        string            `json:"remark"`
	Items         []SaveBomItemReq  `json:"items"`
	Images        []SaveBomImageReq `json:"images"`
}

type BomMindMapOpts struct {
	BomID              *uuid.UUID
	MaxDepth           int
	IncludeVoided      bool
	IncludeSubstitutes bool
	// ChildBomOverrides 允许前端按 childItemId 或 bomItemId 覆盖子件展开时使用的子 BOM
	ChildBomOverrides map[uuid.UUID]uuid.UUID
}

type CloneBomReq struct {
	BomCode     string         `json:"bomCode"`
	BomName     string         `json:"bomName"`
	BomType     string         `json:"bomType"`
	Version     string         `json:"version"`
	IsDefault   bool           `json:"isDefault"`
	CustomAttrs map[string]any `json:"customAttrs"`
	Remark      string         `json:"remark"`
}

type MoveBomItemReq struct {
	SourceBomID             uuid.UUID  `json:"sourceBomId" binding:"required"`
	BomItemID               uuid.UUID  `json:"bomItemId" binding:"required"`
	TargetBomID             *uuid.UUID `json:"targetBomId"`
	CreateChildBomForItemID *uuid.UUID `json:"createChildBomForItemId"`
	TargetParentBomItemID   *uuid.UUID `json:"targetParentBomItemId"`
}

// ============================================================================
// 出参（Resp / DTO）
// ============================================================================

type BomSubstituteResp struct {
	ID             uuid.UUID        `json:"id"`
	BomID          uuid.UUID        `json:"bomId"`
	BomItemID      uuid.UUID        `json:"bomItemId"`
	SubItemID      uuid.UUID        `json:"subItemId"`
	SubItemCode    string           `json:"subItemCode,omitempty"`
	SubItemName    string           `json:"subItemName,omitempty"`
	SubSpec        string           `json:"subSpec,omitempty"`
	SubUnitName    string           `json:"subUnitName,omitempty"`
	ConversionRate decimal.Decimal  `json:"conversionRate"`
	Priority       int              `json:"priority"`
	SubType        string           `json:"subType"`
	GroupNo        string           `json:"groupNo"`
	Status         string           `json:"status"`
	RefCost        *decimal.Decimal `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark         string           `json:"remark"`
}

type BomItemResp struct {
	ID               uuid.UUID           `json:"id"`
	BomID            uuid.UUID           `json:"bomId"`
	LineNo           int                 `json:"lineNo"`
	ChildItemID      uuid.UUID           `json:"childItemId"`
	ChildItemCode    string              `json:"childItemCode,omitempty"`
	ChildItemName    string              `json:"childItemName,omitempty"`
	ChildSpec        string              `json:"childSpec,omitempty"`
	ChildItemType    string              `json:"childItemType,omitempty"`
	ChildSupplyType  string              `json:"childSupplyType,omitempty"`
	ChildCoverFileID *uuid.UUID          `json:"childCoverFileId,omitempty"`
	UnitID           uuid.UUID           `json:"unitId"`
	UnitCode         string              `json:"unitCode,omitempty"`
	UnitName         string              `json:"unitName,omitempty"`
	Qty              decimal.Decimal     `json:"qty"`
	ScrapRate        decimal.Decimal     `json:"scrapRate"`
	PositionNo       string              `json:"positionNo"`
	IsKey            bool                `json:"isKey"`
	ItemRole         string              `json:"itemRole"`
	OptionGroup      string              `json:"optionGroup"`
	Sort             int                 `json:"sort"`
	IssueWhID        *uuid.UUID          `json:"issueWhId,omitempty"`
	IssueWhName      string              `json:"issueWhName,omitempty"`
	ChildBomID       *uuid.UUID          `json:"childBomId,omitempty"`
	ChildBomCode     string              `json:"childBomCode,omitempty"`
	ChildBomVersion  string              `json:"childBomVersion,omitempty"`
	RefCost          *decimal.Decimal    `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark           string              `json:"remark"`
	Substitutes      []BomSubstituteResp `json:"substitutes,omitempty"`
}

type BomImageResp struct {
	ID      uuid.UUID `json:"id"`
	BomID   uuid.UUID `json:"bomId"`
	FileID  uuid.UUID `json:"fileId"`
	Tag     string    `json:"tag"`
	Caption string    `json:"caption"`
	Version string    `json:"version"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

type BomResp struct {
	ID              uuid.UUID        `json:"id"`
	BomCode         string           `json:"bomCode"`
	ParentItemID    uuid.UUID        `json:"parentItemId"`
	ParentItemCode  string           `json:"parentItemCode,omitempty"`
	ParentItemName  string           `json:"parentItemName,omitempty"`
	ParentSpec      string           `json:"parentSpec,omitempty"`
	ParentUnitName  string           `json:"parentUnitName,omitempty"`
	BomName         string           `json:"bomName"`
	BomType         string           `json:"bomType"`
	Version         string           `json:"version"`
	IsDefault       bool             `json:"isDefault"`
	BaseQty         decimal.Decimal  `json:"baseQty"`
	EffectiveFrom   *time.Time       `json:"effectiveFrom,omitempty"`
	EffectiveTo     *time.Time       `json:"effectiveTo,omitempty"`
	DocStatus       string           `json:"docStatus"`
	CoverFileID     *uuid.UUID       `json:"coverFileId,omitempty"`
	SourceBomID     *uuid.UUID       `json:"sourceBomId,omitempty"`
	SourceBomCode   string           `json:"sourceBomCode,omitempty"`
	CustomAttrs     map[string]any   `json:"customAttrs"`
	Remark          string           `json:"remark"`
	ItemCount       int              `json:"itemCount"`
	SubstituteCount int              `json:"substituteCount"`
	ImageCount      int              `json:"imageCount"`
	EstCostExclTax  *decimal.Decimal `json:"estCostExclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstCostInclTax  *decimal.Decimal `json:"estCostInclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
	Items           []BomItemResp    `json:"items,omitempty"`
	Images          []BomImageResp   `json:"images,omitempty"`
}

type BomWhereUsedResp struct {
	BomID             uuid.UUID       `json:"bomId"`
	BomCode           string          `json:"bomCode"`
	BomName           string          `json:"bomName"`
	BomType           string          `json:"bomType"`
	Version           string          `json:"version"`
	IsDefault         bool            `json:"isDefault"`
	DocStatus         string          `json:"docStatus"`
	BaseQty           decimal.Decimal `json:"baseQty"`
	ParentItemID      uuid.UUID       `json:"parentItemId"`
	ParentItemCode    string          `json:"parentItemCode"`
	ParentItemName    string          `json:"parentItemName"`
	ParentSpec        string          `json:"parentSpec"`
	ParentCoverFileID *uuid.UUID      `json:"parentCoverFileId,omitempty"`
	Qty               decimal.Decimal `json:"qty"`
	ScrapRate         decimal.Decimal `json:"scrapRate"`
	UnitID            uuid.UUID       `json:"unitId"`
	UnitName          string          `json:"unitName"`
	PositionNo        string          `json:"positionNo"`
	IsKey             bool            `json:"isKey"`
}

type BomMindMapSubRef struct {
	ID          uuid.UUID `json:"id"`
	BomCode     string    `json:"bomCode"`
	BomName     string    `json:"bomName"`
	BomType     string    `json:"bomType"`
	Version     string    `json:"version"`
	IsDefault   bool      `json:"isDefault"`
	DocStatus   string    `json:"docStatus"`
	UsedByCount int       `json:"usedByCount"`
}

type BomMindMapSubstituteNode struct {
	ID             uuid.UUID        `json:"id"`
	SubItemID      uuid.UUID        `json:"subItemId"`
	SubItemCode    string           `json:"subItemCode"`
	SubItemName    string           `json:"subItemName"`
	SubSpec        string           `json:"subSpec"`
	SubUnitName    string           `json:"subUnitName"`
	SubCoverFileID *uuid.UUID       `json:"subCoverFileId,omitempty"`
	ConversionRate decimal.Decimal  `json:"conversionRate"`
	Priority       int              `json:"priority"`
	SubType        string           `json:"subType"`
	GroupNo        string           `json:"groupNo"`
	Status         string           `json:"status"`
	RefCost        *decimal.Decimal `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark         string           `json:"remark"`
}

type BomMindMapItemNode struct {
	ID                        uuid.UUID                  `json:"id"`
	BomID                     uuid.UUID                  `json:"bomId"`
	OwnerBomCode              string                     `json:"ownerBomCode,omitempty"`
	OwnerBomName              string                     `json:"ownerBomName,omitempty"`
	OwnerBomVersion           string                     `json:"ownerBomVersion,omitempty"`
	OwnerBomDocStatus         string                     `json:"ownerBomDocStatus,omitempty"`
	OwnerParentItemID         *uuid.UUID                 `json:"ownerParentItemId,omitempty"`
	LineNo                    int                        `json:"lineNo"`
	Level                     int                        `json:"level"`
	ChildItemID               uuid.UUID                  `json:"childItemId"`
	ItemCode                  string                     `json:"itemCode"`
	ItemName                  string                     `json:"itemName"`
	Spec                      string                     `json:"spec"`
	ItemType                  string                     `json:"itemType"`
	SupplyType                string                     `json:"supplyType"`
	CoverFileID               *uuid.UUID                 `json:"coverFileId,omitempty"`
	UnitID                    uuid.UUID                  `json:"unitId"`
	UnitName                  string                     `json:"unitName"`
	Qty                       decimal.Decimal            `json:"qty"`
	ScrapRate                 decimal.Decimal            `json:"scrapRate"`
	PositionNo                string                     `json:"positionNo"`
	IsKey                     bool                       `json:"isKey"`
	ItemRole                  string                     `json:"itemRole"`
	OptionGroup               string                     `json:"optionGroup"`
	IssueWhID                 *uuid.UUID                 `json:"issueWhId,omitempty"`
	IssueWhName               string                     `json:"issueWhName,omitempty"`
	ChildBomID                *uuid.UUID                 `json:"childBomId,omitempty"`
	ActiveChildBomID          *uuid.UUID                 `json:"activeChildBomId,omitempty"`
	ActiveChildBomCode        string                     `json:"activeChildBomCode,omitempty"`
	ActiveChildBomName        string                     `json:"activeChildBomName,omitempty"`
	ActiveChildBomVersion     string                     `json:"activeChildBomVersion,omitempty"`
	ActiveChildBomDocStatus   string                     `json:"activeChildBomDocStatus,omitempty"`
	ActiveChildBomUsedByCount int                        `json:"activeChildBomUsedByCount,omitempty"`
	AvailableChildBoms        []BomMindMapSubRef         `json:"availableChildBoms,omitempty"`
	RefCost                   *decimal.Decimal           `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark                    string                     `json:"remark"`
	CycleDetected             bool                       `json:"cycleDetected,omitempty"`
	Substitutes               []BomMindMapSubstituteNode `json:"substitutes,omitempty"`
	Children                  []BomMindMapItemNode       `json:"children,omitempty"`
}

type BomMindMapBomBranch struct {
	ID              uuid.UUID            `json:"id"`
	BomCode         string               `json:"bomCode"`
	BomName         string               `json:"bomName"`
	BomType         string               `json:"bomType"`
	Version         string               `json:"version"`
	IsDefault       bool                 `json:"isDefault"`
	DocStatus       string               `json:"docStatus"`
	BaseQty         decimal.Decimal      `json:"baseQty"`
	CoverFileID     *uuid.UUID           `json:"coverFileId,omitempty"`
	SourceBomID     *uuid.UUID           `json:"sourceBomId,omitempty"`
	SourceBomCode   string               `json:"sourceBomCode,omitempty"`
	CustomAttrs     map[string]any       `json:"customAttrs"`
	ItemCount       int                  `json:"itemCount"`
	SubstituteCount int                  `json:"substituteCount"`
	ImageCount      int                  `json:"imageCount"`
	EstCostExclTax  *decimal.Decimal     `json:"estCostExclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstCostInclTax  *decimal.Decimal     `json:"estCostInclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark          string               `json:"remark"`
	Children        []BomMindMapItemNode `json:"children"`
}

type BomMindMapResp struct {
	ItemID       uuid.UUID             `json:"itemId"`
	ItemCode     string                `json:"itemCode"`
	ItemName     string                `json:"itemName"`
	Spec         string                `json:"spec"`
	Model        string                `json:"model"`
	ItemType     string                `json:"itemType"`
	SupplyType   string                `json:"supplyType"`
	BaseUnitName string                `json:"baseUnitName"`
	CoverFileID  *uuid.UUID            `json:"coverFileId,omitempty"`
	BomCount     int                   `json:"bomCount"`
	DefaultBomID *uuid.UUID            `json:"defaultBomId,omitempty"`
	Boms         []BomMindMapBomBranch `json:"boms"`
}

type MoveBomItemResp struct {
	TargetBomID      uuid.UUID `json:"targetBomId"`
	CreatedChildBom  bool      `json:"createdChildBom"`
	CreatedChildCode string    `json:"createdChildCode,omitempty"`
}
