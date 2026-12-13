package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Outbox 常见主题常量（对齐 docs/90-附录/91-术语与编码字典.md §8）。
const (
	TopicDocStatusChanged = "bill.doc.status_changed"
	TopicDocApproved      = "bill.doc.approved"
	TopicDocUnaudited     = "bill.doc.unaudited"
	TopicDocClosed        = "bill.doc.closed"
)

// 业务流程编排触发事件常量。
const (
	TriggerOnApprove  = "on_approve"
	TriggerOnUnaudit  = "on_unaudit"
	TriggerOnClose    = "on_close"
	TriggerOnShortage = "on_shortage"
)

// 会计期间域常量。
const (
	PeriodDomainInv = "inv"
	PeriodDomainFin = "fin"
)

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

// PeriodChecker 会计期间守卫。
type PeriodChecker interface {
	AssertPeriodOpen(ctx context.Context, domain string, billDate time.Time) error
}

// SourceLineInfo 上游单据行的锁行结果。
type SourceLineInfo struct {
	SrcID         uuid.UUID
	LineID        uuid.UUID
	LineNo        int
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
	BillType      string `json:"billType"`
	BillID        string `json:"billId"`
	BillNo        string `json:"billNo"`
	DocStatus     string `json:"docStatus"`
	BillDate      string `json:"billDate"`
	AmountWithTax string `json:"amountWithTax"`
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

// LinkInput 写入一条上下游行级关系的入参。
type LinkInput struct {
	SrcType   string
	SrcID     uuid.UUID
	SrcLineID uuid.UUID
	TgtLineID uuid.UUID
	Qty       decimal.Decimal
	RuleCode  string
	// TraceOnly 仅用于全链路追溯的关系：不占用上游行数量、不参与超额校验，也不计入 linked_qty / executed_qty。
	// 用于“只表达流转、不消耗需求”的中间环节（如采购申请→询价单：询价不消耗申请数量）。
	TraceOnly bool
}

// TraceNode 追溯图节点。
type TraceNode struct {
	Key           string `json:"key"`
	BillType      string `json:"billType"`
	BillTypeName  string `json:"billTypeName"`
	BillID        string `json:"billId"`
	BillNo        string `json:"billNo"`
	DocStatus     string `json:"docStatus"`
	BillDate      string `json:"billDate"`
	AmountWithTax string `json:"amountWithTax"`
	IsCenter      bool   `json:"isCenter"`
}

// TraceEdge 追溯图边。
type TraceEdge struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Qty      string `json:"qty"`
	RuleCode string `json:"ruleCode"`
}

// TraceGraph 全链路追溯图。
type TraceGraph struct {
	Nodes []TraceNode `json:"nodes"`
	Edges []TraceEdge `json:"edges"`
}

// LinkService BOTP 行级关系与反写服务。
type LinkService interface {
	RegisterSource(billType string, provider SourceProvider)
	// Link 在下游单据保存事务内写入/更新关系并反写上游 linked_qty。
	Link(txCtx context.Context, tgtType string, tgtID uuid.UUID, tgtStatus string, links []LinkInput) error
	// UnlinkTarget 在下游单据作废/删除事务内移除关系并回退上游 linked_qty。
	UnlinkTarget(txCtx context.Context, tgtType string, tgtID uuid.UUID) error
	// Execute 在下游单据审核/反审核事务内更新 tgt_status 并重算反写上游 executed_qty。
	Execute(txCtx context.Context, tgtType string, tgtID uuid.UUID, tgtStatus string) error
	// HasActiveDownstream 检查上游单据是否存在未作废的下游关联（反审核/作废守卫）。
	HasActiveDownstream(ctx context.Context, srcType string, srcID uuid.UUID) (bool, error)
	// Trace 沿 bill_link 双向 BFS 追溯全链路上下游单据。
	Trace(ctx context.Context, billType string, billID uuid.UUID, maxHops int) (*TraceGraph, error)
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

// BillTypeSpec 业务单据类型向 bill 注册的生命周期规格（对齐 docs/12 §5）。
type BillTypeSpec struct {
	BillType      string
	Name          string
	HasInventory  bool
	PeriodDomain  string // "inv" | "fin" | ""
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

// BizAction 业务流程编排单个动作定义。
type BizAction struct {
	Type       string         `json:"type"` // auto_push | auto_reserve | auto_draft_pr | notify | emit_fin
	RuleCode   string         `json:"ruleCode,omitempty"`
	BestEffort bool           `json:"bestEffort,omitempty"`
	Condition  string         `json:"condition,omitempty"`
	Params     map[string]any `json:"params,omitempty"`
}

// BizActionExecutor 业务动作执行器（各业务模块按需注册 auto_push/auto_reserve 等）。
type BizActionExecutor func(ctx context.Context, billType string, billID uuid.UUID, action BizAction, vars map[string]any) error

// OutboxHandler 可靠事件消费者函数。
type OutboxHandler func(ctx context.Context, eventID uuid.UUID, topic string, payload []byte) error

// OutboxService 可靠事件发件箱契约。
type OutboxService interface {
	Emit(txCtx context.Context, topic string, payload any) (uuid.UUID, error)
	Subscribe(topic, consumer string, handler OutboxHandler)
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
	PeriodChecker
	LinkService
	OutboxService

	RegisterBillType(spec BillTypeSpec)
	RegisterActionExecutor(actionType string, fn BizActionExecutor)
	RegisterReconcileChecker(name string, checker ReconcileChecker)
	RegisterDashboardProvider(name string, provider DashboardProvider)

	RegisterAIDraft(ctx context.Context, in AIDraftInput) error
	IsAIDraftConfirmed(ctx context.Context, billType string, billID uuid.UUID) (bool, error)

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
	RunPostActions(ctx context.Context, billType string, billID uuid.UUID, triggerEvent string, vars map[string]any) error
}
