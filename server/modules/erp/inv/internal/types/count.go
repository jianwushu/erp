package types

import (
	"base-admin/modules/erp/inv/model"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type CreateCountPlanReq struct {
	PlanName             string                  `json:"planName" binding:"required"`
	WarehouseID          uuid.UUID               `json:"warehouseId" binding:"required"`
	CountType            string                  `json:"countType" binding:"required"`
	BlindMode            bool                    `json:"blindMode"`
	FreezeStock          *bool                   `json:"freezeStock"`
	FilterConfig         model.CountFilterConfig `json:"filterConfig"`
	RecountRateThreshold *decimal.Decimal        `json:"recountRateThreshold"`
	RecountAmtThreshold  *decimal.Decimal        `json:"recountAmtThreshold"`
	Remark               string                  `json:"remark"`
}

type CountItemInput struct {
	ID           uuid.UUID        `json:"id" binding:"required"`
	FirstQty     *decimal.Decimal `json:"firstQty"`
	RecountQty   *decimal.Decimal `json:"recountQty"`
	SerialNos    []string         `json:"serialNos"`
	SerialPoolID *uuid.UUID       `json:"serialPoolId"`
	Remark       string           `json:"remark"`
}

type UpdateCountItemsReq struct {
	Items []CountItemInput `json:"items" binding:"required,min=1"`
}

// ==================== 出参 ====================

type CountLineEval struct {
	FinalQty    decimal.Decimal
	DiffQty     decimal.Decimal
	DiffRate    decimal.Decimal
	DiffAmount  decimal.Decimal
	NeedRecount bool
}

// CountItemView 盘点单明细返回视图（支持盲盘隐藏账面数与差异数）。
type CountItemView struct {
	ID            uuid.UUID        `json:"id"`
	CountID       uuid.UUID        `json:"countId"`
	LineNo        int              `json:"lineNo"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	LocationID    uuid.UUID        `json:"locationId"`
	LocCode       string           `json:"locCode,omitempty"`
	LocName       string           `json:"locName,omitempty"`
	BatchID       uuid.UUID        `json:"batchId"`
	StockStatus   string           `json:"stockStatus"`
	BookQty       *decimal.Decimal `json:"bookQty,omitempty"`
	FirstQty      *decimal.Decimal `json:"firstQty,omitempty"`
	RecountQty    *decimal.Decimal `json:"recountQty,omitempty"`
	FinalQty      *decimal.Decimal `json:"finalQty,omitempty"`
	DiffQty       *decimal.Decimal `json:"diffQty,omitempty"`
	DiffRate      *decimal.Decimal `json:"diffRate,omitempty"`
	UnitCost      *decimal.Decimal `json:"unitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	DiffAmount    *decimal.Decimal `json:"diffAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	NeedRecount   bool             `json:"needRecount"`
	SerialNos     []string         `json:"serialNos,omitempty"`
	SerialPoolID  *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount   int              `json:"serialCount"`
	SerialPreview []string         `json:"serialPreview,omitempty"`
	Remark        string           `json:"remark"`
}

// CountPlanListItem 盘点方案列表项（附带仓库名称）。
type CountPlanListItem struct {
	model.InvCountPlan
	WhName string `json:"whName,omitempty"`
}

// CountListItem 盘点单列表项（附带仓库名称）。
type CountListItem struct {
	model.InvCount
	WhName string `json:"whName,omitempty"`
}

// CountDiffListItem 盘盈盘亏单列表项（附带仓库名称）。
type CountDiffListItem struct {
	model.InvCountDiff
	WhName string `json:"whName,omitempty"`
}

type CountDetailResp struct {
	model.InvCount
	auditmeta.Names
	WhName string          `json:"whName,omitempty"`
	Items  []CountItemView `json:"items"`
}

type CountDiffDetailResp struct {
	model.InvCountDiff
	auditmeta.Names
	WhName string                   `json:"whName,omitempty"`
	Items  []model.InvCountDiffItem `json:"items"`
}
