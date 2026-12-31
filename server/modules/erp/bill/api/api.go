package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// TopicDocStatusChanged 进程内单据状态变更事件主题（由 k.Events 派发）。
const TopicDocStatusChanged = "bill.doc.status_changed"

// CodeGenerator 单据编码发号器。
type CodeGenerator interface {
	// NextCode 生成下一个单据编号；vars 可传入自定义占位符变量（如 {WH}）。
	NextCode(ctx context.Context, billType string, vars map[string]string) (string, error)
}

// ParamReader 业务参数读取器。
type ParamReader interface {
	GetParam(ctx context.Context, key string) (string, error)
	GetBool(ctx context.Context, key string, def bool) bool
	GetInt(ctx context.Context, key string, def int) int
	GetDecimal(ctx context.Context, key string, def decimal.Decimal) decimal.Decimal
}

// SourceLineInfo 上游单据行的锁行结果。
type SourceLineInfo struct {
	SrcID         uuid.UUID
	LineID        uuid.UUID
	LineNo        int
	ItemID        uuid.UUID // 可选：上游行物料 ID（非零时用于校验下游物料一致）
	UnitID        uuid.UUID // 可选：上游行计量单位 ID（非零时用于校验下游单位一致）
	Qty           decimal.Decimal
	Closed        bool
	OverTolerance *decimal.Decimal // 可选：行/物料级覆盖容差百分比（例如 5 表示 5%）
}

// WritebackItem 反写上游单据行的最新已关联量与已执行量。
type WritebackItem struct {
	SrcID       uuid.UUID
	SrcLineID   uuid.UUID
	LinkedQty   decimal.Decimal
	ExecutedQty decimal.Decimal
}

// DocSummary 单据追溯节点摘要。
type DocSummary struct {
	BillType      string            `json:"billType"`
	BillID        string            `json:"billId"`
	BillNo        string            `json:"billNo"`
	DocStatus     string            `json:"docStatus"`
	ExecStatus    string            `json:"execStatus,omitempty"`
	Closed        bool              `json:"closed,omitempty"`
	Status        string            `json:"status,omitempty"`
	StatusLabel   string            `json:"statusLabel,omitempty"`
	StatusTag     string            `json:"statusTag,omitempty"`
	BillDate      string            `json:"billDate"`
	AmountWithTax string            `json:"amountWithTax"`
	TotalQty      string            `json:"totalQty,omitempty"`
	CompletedQty  string            `json:"completedQty,omitempty"`
	Remark        string            `json:"remark,omitempty"`
	Extra         map[string]string `json:"extra,omitempty"`
}

// SourceProvider 上游单据模块需向 bill 注册的反写与摘要提供者。
type SourceProvider interface {
	// LockLines 在当前事务内按 lineIDs 加行锁（SELECT ... FOR UPDATE）并返回行信息。
	LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]SourceLineInfo, error)
	// Writeback 更新上游行的 linked_qty / executed_qty，并由上游模块重算主表 exec_status。
	Writeback(txCtx context.Context, items []WritebackItem) error
	// Summary 返回单据摘要（用于全链路追溯图展示，未找到返回 nil, nil）。
	Summary(ctx context.Context, billID uuid.UUID) (*DocSummary, error)
}

// DetailProvider 可选的单据速览明细提供者（由业务模块按 billType 注册，供追溯浮卡按需懒加载）。
type DetailProvider interface {
	TraceDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*TraceDetail, error)
}

// TraceDetailField 追溯速览概览字段（键值对）。
type TraceDetailField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// TraceDetailLine 追溯速览明细行（仅概览字段，默认最多返回 5 行）。
type TraceDetailLine struct {
	LineNo   int     `json:"lineNo"`
	ItemCode string  `json:"itemCode,omitempty"`
	ItemName string  `json:"itemName"`
	Spec     string  `json:"spec,omitempty"`
	UnitName string  `json:"unitName,omitempty"`
	Qty      string  `json:"qty,omitempty"`
	Amount   *string `json:"amount,omitempty"`
}

// TraceDetail 单据追溯浮卡速览详情（按需懒加载）。
type TraceDetail struct {
	BillType      string             `json:"billType"`
	BillTypeName  string             `json:"billTypeName"`
	BillID        string             `json:"billId"`
	BillNo        string             `json:"billNo"`
	StatusLabel   string             `json:"statusLabel,omitempty"`
	StatusTag     string             `json:"statusTag,omitempty"`
	BillDate      string             `json:"billDate,omitempty"`
	AmountWithTax *string            `json:"amountWithTax,omitempty"`
	AmountMasked  bool               `json:"amountMasked,omitempty"`
	AmountPerm    string             `json:"-"`
	TotalQty      string             `json:"totalQty,omitempty"`
	Fields        []TraceDetailField `json:"fields,omitempty"`
	Lines         []TraceDetailLine  `json:"lines,omitempty"`
	LineCount     int                `json:"lineCount"`
	Remark        string             `json:"remark,omitempty"`
}

// LinkInput 写入一条上下游行级关系的入参。
type LinkInput struct {
	SrcType   string
	SrcID     uuid.UUID
	SrcLineID uuid.UUID
	TgtLineID uuid.UUID
	ItemID    uuid.UUID // 可选：下游行物料 ID（非零时与上游行物料做一致性校验）
	UnitID    uuid.UUID // 可选：下游行计量单位 ID（非零时与上游行单位做一致性校验）
	Qty       decimal.Decimal
	RuleCode  string
	// TraceOnly 仅用于全链路追溯的关系：不占用上游行数量、不参与超额校验，也不计入 linked_qty / executed_qty。
	// 用于“只表达流转、不消耗需求”的中间环节（如采购申请→询价单：询价不消耗申请数量）。
	TraceOnly bool
}

// TraceNode 追溯图节点。
type TraceNode struct {
	Key           string            `json:"key"`
	BillType      string            `json:"billType"`
	BillTypeName  string            `json:"billTypeName"`
	BillID        string            `json:"billId"`
	BillNo        string            `json:"billNo"`
	DocStatus     string            `json:"docStatus"`
	ExecStatus    string            `json:"execStatus,omitempty"`
	Closed        bool              `json:"closed,omitempty"`
	Status        string            `json:"status,omitempty"`
	StatusLabel   string            `json:"statusLabel,omitempty"`
	StatusTag     string            `json:"statusTag,omitempty"`
	BillDate      string            `json:"billDate"`
	AmountWithTax string            `json:"amountWithTax"`
	TotalQty      string            `json:"totalQty,omitempty"`
	CompletedQty  string            `json:"completedQty,omitempty"`
	Remark        string            `json:"remark,omitempty"`
	Extra         map[string]string `json:"extra,omitempty"`
	IsCenter      bool              `json:"isCenter"`
}

// TraceEdge 追溯图边。
type TraceEdge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Qty       string `json:"qty"`
	RuleCode  string `json:"ruleCode"`
	CountQty  bool   `json:"countQty"`
	LineCount int    `json:"lineCount"`
	TgtStatus string `json:"tgtStatus,omitempty"`
}

// TraceGraph 全链路追溯图。
type TraceGraph struct {
	Nodes []TraceNode `json:"nodes"`
	Edges []TraceEdge `json:"edges"`
}

// DownstreamLineLink 下游行级关联快照（供源模块按行聚合活跃下游数量与单据）。
type DownstreamLineLink struct {
	SrcID     uuid.UUID       `json:"srcId"`
	SrcLineID uuid.UUID       `json:"srcLineId"`
	TgtType   string          `json:"tgtType"`
	TgtID     uuid.UUID       `json:"tgtId"`
	TgtBillNo string          `json:"tgtBillNo"`
	TgtStatus string          `json:"tgtStatus"`
	Qty       decimal.Decimal `json:"qty"`
	RuleCode  string          `json:"ruleCode,omitempty"`
}

// UnlinkHook 下游单据删除或作废解除关联时的同事务回调。
type UnlinkHook func(txCtx context.Context, tgtID uuid.UUID, removed []LinkInput) error

// ConvertRuleInfo 单据转换规则只读快照（供业务模块预校验与统一容差口径）。
type ConvertRuleInfo struct {
	RuleCode           string
	Name               string
	SrcType            string
	TgtType            string
	Enabled            bool
	MergePolicy        string
	SplitPolicy        string
	OverTolerance      decimal.Decimal
	RequireSrcApproved bool
}

// TargetLineLink 目标单据当前在 bill_link 中的行级上游关联记录（用于草稿编辑保存时继承 N:1 合并行）。
type TargetLineLink struct {
	SrcType   string
	SrcID     uuid.UUID
	SrcLineID uuid.UUID
	TgtLineID uuid.UUID
	Qty       decimal.Decimal
	RuleCode  string
	TraceOnly bool
}

// LinkService BOTP 行级关系与反写服务。
type LinkService interface {
	RegisterSource(billType string, provider SourceProvider)
	// RegisterDetailProvider 注册单据追溯速览提供者（按需懒加载概览字段与前 N 行明细）。
	RegisterDetailProvider(billType string, provider DetailProvider)
	// RegisterUnlinkHook 注册下游单据解除关联时的同事务回调（在 UnlinkTarget 内触发）。
	RegisterUnlinkHook(tgtType string, hook UnlinkHook)
	// ResolveConvertRule 按 ruleCode 优先、其次 (srcType, tgtType) 解析单据转换规则（未配置返回 nil, nil）。
	ResolveConvertRule(ctx context.Context, ruleCode, srcType, tgtType string) (*ConvertRuleInfo, error)
	// ResolvePushTolerance 解析下推超额容差百分比（转换规则 OverTolerance > 全局 bill.push.over_tolerance）。
	ResolvePushTolerance(ctx context.Context, ruleCode, srcType, tgtType string) decimal.Decimal
	// Link 在下游单据保存事务内写入/更新关系并反写上游 linked_qty。
	Link(txCtx context.Context, tgtType string, tgtID uuid.UUID, tgtStatus string, links []LinkInput) error
	// UnlinkTarget 在下游单据作废/删除事务内移除关系并回退上游 linked_qty。
	UnlinkTarget(txCtx context.Context, tgtType string, tgtID uuid.UUID) error
	// Execute 在下游单据审核/反审核事务内更新 tgt_status 并重算反写上游 executed_qty。
	Execute(txCtx context.Context, tgtType string, tgtID uuid.UUID, tgtStatus string) error
	// HasActiveDownstream 检查上游单据是否存在未作废的下游关联（反审核/作废守卫）。
	HasActiveDownstream(ctx context.Context, srcType string, srcID uuid.UUID) (bool, error)
	// ListDownstreamLineLinks 批量查询上游单据的活跃下游行级关联（自动过滤已删除或已作废单据）。
	ListDownstreamLineLinks(ctx context.Context, srcType string, srcIDs []uuid.UUID, tgtTypes ...string) (map[uuid.UUID][]DownstreamLineLink, error)
	// ListTargetLinks 查询单张目标单据当前在 bill_link 中的全部上游行级关联。
	ListTargetLinks(ctx context.Context, tgtType string, tgtID uuid.UUID) ([]TargetLineLink, error)
	// Trace 沿 bill_link 双向 BFS 追溯全链路上下游单据。
	Trace(ctx context.Context, billType string, billID uuid.UUID, maxHops int) (*TraceGraph, error)
	// TraceDetail 按需查询单张单据的追溯速览概览与精简明细行（已执行字段权限脱敏）。
	TraceDetail(ctx context.Context, billType string, billID uuid.UUID, maxLines int) (*TraceDetail, error)
}

// BillState 单据头核心状态快照（由业务模块 LoadState 返回）。
type BillState struct {
	ID            uuid.UUID
	BillNo        string
	BillDate      time.Time
	DocStatus     string
	SourceChannel string
	AIConfirmed   bool
	Closed        bool
	WfInstanceID  *uuid.UUID
	Version       int
}

// StatePatch 单据状态变更补丁（由 bill 引擎传给业务模块 UpdateState）。
type StatePatch struct {
	DocStatus    *string
	WfInstanceID *uuid.UUID
	ApprovedAt   *time.Time
	ApprovedBy   *uuid.UUID
	Closed       *bool
	ClosedAt     *time.Time
	ClosedBy     *uuid.UUID
	CloseReason  *string
}

// WfFormFieldOption 工作流展示字段下拉选项。
type WfFormFieldOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// WfSubTableColumn 工作流明细子表列定义。
type WfSubTableColumn struct {
	Key       string              `json:"key"`
	Label     string              `json:"label"`
	Type      string              `json:"type"` // text | number | money | select | dict | date
	Required  bool                `json:"required,omitempty"`
	Readonly  bool                `json:"readonly,omitempty"`
	Precision *int                `json:"precision,omitempty"`
	Unit      string              `json:"unit,omitempty"`
	DictCode  string              `json:"dictCode,omitempty"`
	Options   []WfFormFieldOption `json:"options,omitempty"`
	Formula   string              `json:"formula,omitempty"`
	Width     int                 `json:"width,omitempty"`
}

// WfFormField 业务单据向审批网关声明的默认表单展示字段。
type WfFormField struct {
	Key         string              `json:"key"`
	Label       string              `json:"label"`
	Type        string              `json:"type"`
	Required    bool                `json:"required,omitempty"`
	Placeholder string              `json:"placeholder,omitempty"`
	Options     []WfFormFieldOption `json:"options,omitempty"`
	DictCode    string              `json:"dictCode,omitempty"`
	Unit        string              `json:"unit,omitempty"`
	Precision   *int                `json:"precision,omitempty"`
	Group       string              `json:"group,omitempty"`
	Span        int                 `json:"span,omitempty"`
	Format      string              `json:"format,omitempty"`
	Readonly    bool                `json:"readonly,omitempty"`
	Hidden      bool                `json:"hidden,omitempty"`
	Sort        int                 `json:"sort,omitempty"`
	Columns     []WfSubTableColumn  `json:"columns,omitempty"`
	MinRows     int                 `json:"minRows,omitempty"`
	MaxRows     int                 `json:"maxRows,omitempty"`
	SumFrom     string              `json:"sumFrom,omitempty"`
}

// BillTypeSpec 业务单据类型向 bill 注册的生命周期规格（对齐 docs/12 §5）。
type BillTypeSpec struct {
	BillType      string
	Name          string
	HasInventory  bool
	WfFormSchema  []WfFormField
	LoadState     func(ctx context.Context, billID uuid.UUID, forUpdate bool) (*BillState, error)
	UpdateState   func(txCtx context.Context, billID uuid.UUID, patch StatePatch) error
	BuildWfVars   func(ctx context.Context, billID uuid.UUID) (map[string]any, error)
	BeforeSubmit  func(ctx context.Context, billID uuid.UUID) error
	OnApprove     func(txCtx context.Context, billID uuid.UUID) error
	BeforeUnaudit func(ctx context.Context, billID uuid.UUID) error
	OnUnaudit     func(txCtx context.Context, billID uuid.UUID) error
	OnVoid        func(txCtx context.Context, billID uuid.UUID) error
	BeforeClose   func(ctx context.Context, billID uuid.UUID) error
	OnClose       func(txCtx context.Context, billID uuid.UUID) error
	OnReopen      func(txCtx context.Context, billID uuid.UUID) error
}

// ActionReq 单据生命周期动作入参。
type ActionReq struct {
	BillType      string
	BillID        uuid.UUID
	Comment       string
	SourceChannel string
	IsMCPCaller   bool
}

// ActionResult 单据生命周期动作结果。
type ActionResult struct {
	BillType     string     `json:"billType"`
	BillID       uuid.UUID  `json:"billId"`
	BillNo       string     `json:"billNo"`
	FromStatus   string     `json:"fromStatus"`
	ToStatus     string     `json:"toStatus"`
	WfInstanceID *uuid.UUID `json:"wfInstanceId,omitempty"`
}

// DocLogInput 写入单据动作日志的入参。
type DocLogInput struct {
	BillType      string
	BillID        uuid.UUID
	BillNo        string
	Action        string
	FromStatus    string
	ToStatus      string
	SourceChannel string
	Comment       string
}

// LinkAggregate 上游单据行的 bill_link 实时聚合结果（供 I4 对账校验）。
type LinkAggregate struct {
	SrcLineID   uuid.UUID
	LinkedQty   decimal.Decimal
	ExecutedQty decimal.Decimal
}

// ReconcileDiff 单条对账差异样例。
type ReconcileDiff struct {
	Key      string `json:"key"`
	Summary  string `json:"summary"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	Diff     string `json:"diff,omitempty"`
}

// ReconcileCheckResult 单项不变式检查结果（I1~I10 / WF_DOC / OUTBOX）。
type ReconcileCheckResult struct {
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Module    string          `json:"module"`
	Status    string          `json:"status"` // passed | failed
	DiffCount int             `json:"diffCount"`
	Samples   []ReconcileDiff `json:"samples,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// ReconcileReport 一次对账批次完整报告。
type ReconcileReport struct {
	ID           uuid.UUID              `json:"id"`
	RunNo        string                 `json:"runNo"`
	TriggerType  string                 `json:"triggerType"`
	Status       string                 `json:"status"`
	TotalChecks  int                    `json:"totalChecks"`
	PassedChecks int                    `json:"passedChecks"`
	DiffCount    int                    `json:"diffCount"`
	DurationMs   int64                  `json:"durationMs"`
	Items        []ReconcileCheckResult `json:"items"`
	TriggeredBy  *uuid.UUID             `json:"triggeredBy,omitempty"`
	StartedAt    time.Time              `json:"startedAt"`
	FinishedAt   time.Time              `json:"finishedAt"`
}

// ReconcileChecker 业务模块向 bill 注册的不变式对账检查器。
type ReconcileChecker interface {
	ReconcileChecks(ctx context.Context) ([]ReconcileCheckResult, error)
}

// DashboardProvider 业务模块向 bill 注册的驾驶舱指标提供函数。
type DashboardProvider func(ctx context.Context) (map[string]any, error)

// AIDraftInput 业务模块 MCP 写入工具向 AI 草稿箱登记草稿的入参。
type AIDraftInput struct {
	BillType      string
	BillID        uuid.UUID
	BillNo        string
	Title         string
	ToolName      string
	TokenName     string
	PromptSummary string
	ConfirmURL    string
}

// Service bill 单据中台对外总契约。
type Service interface {
	CodeGenerator
	ParamReader
	LinkService

	RegisterBillType(spec BillTypeSpec)
	RegisterReconcileChecker(name string, checker ReconcileChecker)
	RegisterDashboardProvider(name string, provider DashboardProvider)

	RegisterAIDraft(ctx context.Context, in AIDraftInput) error
	IsAIDraftConfirmed(ctx context.Context, billType string, billID uuid.UUID) (bool, error)

	// LatestVoucherDocNo 查询单据关联的有效附件/凭证编号（优先 category=contract，按创建时间倒序；无则返回空串）。
	LatestVoucherDocNo(ctx context.Context, billType string, billID uuid.UUID) (string, error)

	AggregateSourceLinks(ctx context.Context, srcType string) (map[uuid.UUID]LinkAggregate, error)
	RunReconcile(ctx context.Context, triggerType string) (*ReconcileReport, error)
	RunReconcileAllTenants(ctx context.Context) error

	Submit(ctx context.Context, req ActionReq) (*ActionResult, error)
	Audit(ctx context.Context, req ActionReq) (*ActionResult, error)
	Unaudit(ctx context.Context, req ActionReq) (*ActionResult, error)
	Void(ctx context.Context, req ActionReq) (*ActionResult, error)
	Close(ctx context.Context, req ActionReq) (*ActionResult, error)
	Reopen(ctx context.Context, req ActionReq) (*ActionResult, error)
	LogAction(ctx context.Context, in DocLogInput) error
}
