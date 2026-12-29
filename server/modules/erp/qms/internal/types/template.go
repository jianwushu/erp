package types

import (
	"time"

	"base-admin/modules/erp/qms/model"
	"github.com/google/uuid"
)

// ==================== 入参 ====================

// TemplateQuery IQC 检验项模板分页查询参数。
type TemplateQuery struct {
	ItemCode string
	Page     int
	PageSize int
}

// SaveTemplateReq 保存物料 IQC 检验项模板请求。
type SaveTemplateReq struct {
	ItemCode string                    `json:"itemCode"`
	Items    []model.IQCInspectionItem `json:"items"`
}

// ==================== 出参 ====================

// IQCTemplateView IQC 检验项模板视图（兼容 IPN 字段名）。
type IQCTemplateView struct {
	ID        uuid.UUID                 `json:"id"`
	ItemCode  string                    `json:"itemCode"`
	ItemName  string                    `json:"itemName"`
	Items     []model.IQCInspectionItem `json:"items"`
	UpdateEmp string                    `json:"updateEmp"`
	UpdatedAt time.Time                 `json:"updatedAt"`
}
