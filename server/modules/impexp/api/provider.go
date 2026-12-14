package api

import (
	"context"

	"base-admin/pkg/appkit/authz"
)

// ColumnDef 导入导出模板列定义。
type ColumnDef struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Required bool     `json:"required,omitempty"`
	Example  string   `json:"example,omitempty"`
	Options  []string `json:"options,omitempty"`
	Width    float64  `json:"width,omitempty"`
	IsHeader bool     `json:"isHeader,omitempty"` // 标记主表列，用于分组键合并继承与一致性校验
	MaskPerm string   `json:"maskPerm,omitempty"` // 导出时若调用者无此权限码则直接从导出列中剔除
}

// Row 解析后的单行导入数据。
type Row struct {
	RowNum   int               `json:"rowNum"`
	GroupKey string            `json:"groupKey,omitempty"`
	Values   map[string]string `json:"values"`
}

// RowError 单行校验或导入错误。
type RowError struct {
	RowNum  int    `json:"rowNum"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// ImportOpts 导入执行选项。
type ImportOpts struct {
	DryRun       bool           `json:"dryRun"`
	Mode         string         `json:"mode"` // "atomic" | "partial"
	DedupByExtNo bool           `json:"dedupByExtNo"`
	Extra        map[string]any `json:"extra,omitempty"`
}

// ImportResult 导入校验或落库结果。
type ImportResult struct {
	TotalRows   int            `json:"totalRows"`
	TotalDocs   int            `json:"totalDocs"`
	SuccessRows int            `json:"successRows"`
	FailedRows  int            `json:"failedRows"`
	Errors      []RowError     `json:"errors,omitempty"`
	Summary     map[string]any `json:"summary,omitempty"`
}

// RowWriter 导出行写入器。
type RowWriter interface {
	WriteRow(values []any) error
}

// Provider 业务模块向 impexp 引擎注册的导入导出提供者契约。
type Provider interface {
	Key() string
	Name() string
	ImportPerm() authz.Perm
	ExportPerm() authz.Perm
	TemplateColumns() []ColumnDef
	ValidateAndImport(ctx context.Context, rows []Row, opts ImportOpts) (*ImportResult, error)
	Export(ctx context.Context, query map[string]any, w RowWriter) error
}

// ExportColumnProvider 可选扩展接口：当导出列集合需要与导入模板列区分（如补充单据编号、名称、含税价、状态等展示列）时实现；
// 未实现该接口的 Provider 默认复用 TemplateColumns()。
type ExportColumnProvider interface {
	ExportColumns() []ColumnDef
}

// Registry 导入导出提供者注册中心接口。
type Registry interface {
	RegisterProvider(p Provider)
}
