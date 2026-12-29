package types

import (
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

// SubmitReq 提交审批入参（可附审批说明）。
type SubmitReq struct {
	Comment string `json:"comment"`
}

// ==================== 出参 ====================

// OrgOptions 生产域下拉选项聚合（部门/人员 + 启用物料 + L4 过滤后的启用仓库 + 启用库位）。
type OrgOptions struct {
	auditmeta.OrgOptions
	Items      []mdmapi.ItemOption     `json:"items"`
	Warehouses []mdmapi.WarehouseInfo  `json:"warehouses"`
	Locations  []mdmapi.LocationOption `json:"locations"`
}

// MfgOrderOption 生产工单精简只读选项（供领料/退料/完工入库/变更单选源工单，无需 mfg:order:list）。
type MfgOrderOption struct {
	ID           uuid.UUID       `json:"id"`
	BillNo       string          `json:"billNo"`
	ItemID       uuid.UUID       `json:"itemId"`
	ItemCode     string          `json:"itemCode"`
	ItemName     string          `json:"itemName"`
	TrackMode    string          `json:"trackMode,omitempty"`
	UnitID       uuid.UUID       `json:"unitId"`
	PlanQty      decimal.Decimal `json:"planQty"`
	CompletedQty decimal.Decimal `json:"completedQty"`
	DocStatus    string          `json:"docStatus"`
	MfgStatus    string          `json:"mfgStatus"`
	TargetWhID   *uuid.UUID      `json:"targetWhId,omitempty"`
	PlanTrackNo  string          `json:"planTrackNo,omitempty"`
}
