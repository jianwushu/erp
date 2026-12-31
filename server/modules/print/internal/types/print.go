package types

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 Query / Req ====================

type TemplateQuery struct {
	Page         int    `form:"page"`
	PageSize     int    `form:"pageSize"`
	Keyword      string `form:"keyword"`
	BizType      string `form:"bizType"`
	TemplateType string `form:"templateType"`
	Status       *int16 `form:"status"`
}

type LabelConfig struct {
	Cols         int             `json:"cols"`         // 每排标签列数（默认 1）
	GapXMM       decimal.Decimal `json:"gapXMm"`       // 横向列间距（mm）
	GapYMM       decimal.Decimal `json:"gapYMm"`       // 纵向行间距（mm）
	MarginLeftMM decimal.Decimal `json:"marginLeftMm"` // 纸张左边距（mm）
	MarginTopMM  decimal.Decimal `json:"marginTopMm"`  // 纸张上边距（mm）
}

type CreateTemplateReq struct {
	Code          string          `json:"code" binding:"required,max=64"`
	Name          string          `json:"name" binding:"required,max=128"`
	BizType       string          `json:"bizType" binding:"required,max=64"`
	TemplateType  string          `json:"templateType" binding:"required,oneof=doc overlay label"`
	Engine        string          `json:"engine"`
	PaperWidthMM  decimal.Decimal `json:"paperWidthMm"`
	PaperHeightMM decimal.Decimal `json:"paperHeightMm"`
	Orientation   string          `json:"orientation"`
	BgFileID      *uuid.UUID      `json:"bgFileId"`
	BgOpacity     *int            `json:"bgOpacity"`
	OffsetXMM     decimal.Decimal `json:"offsetXMm"`
	OffsetYMM     decimal.Decimal `json:"offsetYMm"`
	LabelConfig   json.RawMessage `json:"labelConfig"`
	SchemaJSON    json.RawMessage `json:"schemaJson"`
	IsDefault     bool            `json:"isDefault"`
	Status        *int16          `json:"status"`
	Remark        string          `json:"remark"`
}

type UpdateTemplateReq struct {
	Name          string          `json:"name" binding:"required,max=128"`
	TemplateType  string          `json:"templateType" binding:"omitempty,oneof=doc overlay label"`
	PaperWidthMM  decimal.Decimal `json:"paperWidthMm"`
	PaperHeightMM decimal.Decimal `json:"paperHeightMm"`
	Orientation   string          `json:"orientation"`
	BgFileID      *uuid.UUID      `json:"bgFileId"`
	BgOpacity     *int            `json:"bgOpacity"`
	OffsetXMM     decimal.Decimal `json:"offsetXMm"`
	OffsetYMM     decimal.Decimal `json:"offsetYMm"`
	LabelConfig   json.RawMessage `json:"labelConfig"`
	SchemaJSON    json.RawMessage `json:"schemaJson"`
	Status        *int16          `json:"status"`
	Version       int             `json:"version"`
	Remark        string          `json:"remark"`
}

type SaveDesignReq struct {
	PaperWidthMM  decimal.Decimal `json:"paperWidthMm"`
	PaperHeightMM decimal.Decimal `json:"paperHeightMm"`
	Orientation   string          `json:"orientation"`
	BgFileID      *uuid.UUID      `json:"bgFileId"`
	BgOpacity     *int            `json:"bgOpacity"`
	OffsetXMM     decimal.Decimal `json:"offsetXMm"`
	OffsetYMM     decimal.Decimal `json:"offsetYMm"`
	LabelConfig   json.RawMessage `json:"labelConfig"`
	SchemaJSON    json.RawMessage `json:"schemaJson" binding:"required"`
	Version       int             `json:"version"`
}

type CopyTemplateReq struct {
	Code string `json:"code" binding:"required,max=64"`
	Name string `json:"name" binding:"required,max=128"`
}

type ImportTemplateReq struct {
	Code          string          `json:"code" binding:"required,max=64"`
	Name          string          `json:"name" binding:"required,max=128"`
	BizType       string          `json:"bizType" binding:"required,max=64"`
	TemplateType  string          `json:"templateType" binding:"required,oneof=doc overlay label"`
	Engine        string          `json:"engine"`
	PaperWidthMM  decimal.Decimal `json:"paperWidthMm"`
	PaperHeightMM decimal.Decimal `json:"paperHeightMm"`
	Orientation   string          `json:"orientation"`
	BgOpacity     int             `json:"bgOpacity"`
	OffsetXMM     decimal.Decimal `json:"offsetXMm"`
	OffsetYMM     decimal.Decimal `json:"offsetYMm"`
	LabelConfig   json.RawMessage `json:"labelConfig"`
	SchemaJSON    json.RawMessage `json:"schemaJson" binding:"required"`
	Remark        string          `json:"remark"`
}

type RenderDataReq struct {
	BizType    string         `json:"bizType" binding:"required"`
	TemplateID *uuid.UUID     `json:"templateId"`
	IDs        []string       `json:"ids" binding:"required,min=1"`
	Params     map[string]any `json:"params"`
}

type RecordLogReq struct {
	TemplateID  uuid.UUID        `json:"templateId" binding:"required"`
	BizType     string           `json:"bizType" binding:"required"`
	Items       []RecordLogEntry `json:"items" binding:"required,min=1"`
	Copies      int              `json:"copies"`
	PrintMode   string           `json:"printMode"`
	PrinterName string           `json:"printerName"`
}

type RecordLogEntry struct {
	BizID string `json:"bizId" binding:"required"`
	BizNo string `json:"bizNo"`
}

type LogQuery struct {
	Page      int    `form:"page"`
	PageSize  int    `form:"pageSize"`
	BizType   string `form:"bizType"`
	BizID     string `form:"bizId"`
	BizNo     string `form:"bizNo"`
	PrintMode string `form:"printMode"`
}

// ==================== 出参 View / Resp ====================

type TemplateListItem struct {
	ID            uuid.UUID       `json:"id"`
	Code          string          `json:"code"`
	Name          string          `json:"name"`
	BizType       string          `json:"bizType"`
	BizName       string          `json:"bizName"`
	TemplateType  string          `json:"templateType"`
	Engine        string          `json:"engine"`
	PaperWidthMM  decimal.Decimal `json:"paperWidthMm"`
	PaperHeightMM decimal.Decimal `json:"paperHeightMm"`
	Orientation   string          `json:"orientation"`
	BgFileID      *uuid.UUID      `json:"bgFileId,omitempty"`
	OffsetXMM     decimal.Decimal `json:"offsetXMm"`
	OffsetYMM     decimal.Decimal `json:"offsetYMm"`
	IsDefault     bool            `json:"isDefault"`
	IsSystem      bool            `json:"isSystem"`
	Status        int16           `json:"status"`
	Version       int             `json:"version"`
	Remark        string          `json:"remark"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

type TemplateDetail struct {
	TemplateListItem
	BgOpacity   int             `json:"bgOpacity"`
	LabelConfig json.RawMessage `json:"labelConfig"`
	SchemaJSON  json.RawMessage `json:"schemaJson"`
}

// TemplateOption 供业务页面下拉选择的精简只读模板选项（无需模板管理权限）。
type TemplateOption struct {
	ID            uuid.UUID       `json:"id"`
	Code          string          `json:"code"`
	Name          string          `json:"name"`
	BizType       string          `json:"bizType"`
	TemplateType  string          `json:"templateType"`
	PaperWidthMM  decimal.Decimal `json:"paperWidthMm"`
	PaperHeightMM decimal.Decimal `json:"paperHeightMm"`
	Orientation   string          `json:"orientation"`
	BgFileID      *uuid.UUID      `json:"bgFileId,omitempty"`
	BgOpacity     int             `json:"bgOpacity"`
	OffsetXMM     decimal.Decimal `json:"offsetXMm"`
	OffsetYMM     decimal.Decimal `json:"offsetYMm"`
	LabelConfig   json.RawMessage `json:"labelConfig"`
	SchemaJSON    json.RawMessage `json:"schemaJson"`
	IsDefault     bool            `json:"isDefault"`
	Version       int             `json:"version"`
}

type RenderDataItem struct {
	BizID          string         `json:"bizId"`
	BizNo          string         `json:"bizNo"`
	PrintCount     int64          `json:"printCount"`
	LastPrintedAt  *time.Time     `json:"lastPrintedAt,omitempty"`
	LastPrintedBy  string         `json:"lastPrintedBy,omitempty"`
	Data           map[string]any `json:"data"`
}

type RenderDataResp struct {
	BizType  string           `json:"bizType"`
	Template *TemplateOption  `json:"template,omitempty"`
	Items    []RenderDataItem `json:"items"`
}

type PrintLogView struct {
	ID              uuid.UUID `json:"id"`
	TemplateID      uuid.UUID `json:"templateId"`
	TemplateName    string    `json:"templateName"`
	TemplateVersion int       `json:"templateVersion"`
	BizType         string    `json:"bizType"`
	BizName         string    `json:"bizName"`
	BizID           string    `json:"bizId"`
	BizNo           string    `json:"bizNo"`
	Copies          int       `json:"copies"`
	PrintMode       string    `json:"printMode"`
	PrinterName     string    `json:"printerName"`
	OperatorID      uuid.UUID `json:"operatorId"`
	OperatorName    string    `json:"operatorName"`
	PrintedAt       time.Time `json:"printedAt"`
}

type BizPrintStat struct {
	BizID         string     `json:"bizId"`
	PrintCount    int64      `json:"printCount"`
	LastPrintedAt *time.Time `json:"lastPrintedAt,omitempty"`
	LastPrintedBy string     `json:"lastPrintedBy,omitempty"`
}
