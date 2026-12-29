package types

import (
	"time"

	"base-admin/modules/erp/inv/model"
	"github.com/google/uuid"
)

// ==================== 入参 ====================

// AlertRuleReq 创建/更新预警规则请求。
type AlertRuleReq struct {
	RuleName         string     `json:"ruleName" binding:"required"`
	AlertType        string     `json:"alertType" binding:"required"`
	WarehouseID      *uuid.UUID `json:"warehouseId"`
	CategoryID       *uuid.UUID `json:"categoryId"`
	ItemID           *uuid.UUID `json:"itemId"`
	IncludeInTransit bool       `json:"includeInTransit"`
	NearExpiryDays   int        `json:"nearExpiryDays"`
	SlowMovingDays   int        `json:"slowMovingDays"`
	CooldownHours    int        `json:"cooldownHours"`
	Enabled          *bool      `json:"enabled"`
	Remark           string     `json:"remark"`
}

// AlertLogQuery 预警记录查询条件。
type AlertLogQuery struct {
	Status      string
	AlertType   string
	Level       string
	WarehouseID *uuid.UUID
	Keyword     string
	Page        int
	PageSize    int
}

// ==================== 出参 ====================

// AlertRuleView 预警规则视图（附带仓库/分类/物料名称）。
type AlertRuleView struct {
	model.InvAlertRule
	WarehouseName string `json:"warehouseName,omitempty"`
	CategoryName  string `json:"categoryName,omitempty"`
	ItemCode      string `json:"itemCode,omitempty"`
	ItemName      string `json:"itemName,omitempty"`
}

// AlertLogView 预警记录视图（附带仓库/物料/批次名称）。
type AlertLogView struct {
	model.InvAlertLog
	WarehouseName string     `json:"warehouseName,omitempty"`
	ItemCode      string     `json:"itemCode,omitempty"`
	ItemName      string     `json:"itemName,omitempty"`
	Spec          string     `json:"spec,omitempty"`
	BatchNo       string     `json:"batchNo,omitempty"`
	ExpiryDate    *time.Time `json:"expiryDate,omitempty"`
}

// ScanAlertResult 预警巡检结果汇总。
type ScanAlertResult struct {
	NewCount      int `json:"newCount"`
	UpdatedCount  int `json:"updatedCount"`
	ResolvedCount int `json:"resolvedCount"`
	ActiveCount   int `json:"activeCount"`
	UrgentCount   int `json:"urgentCount"`
}
