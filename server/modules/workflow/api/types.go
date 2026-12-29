package api

import "github.com/google/uuid"

// 流程实例状态。
const (
	StatusDraft      = "draft"      // 草稿（仅发起人可见）
	StatusRunning    = "running"    // 审批中
	StatusApproved   = "approved"   // 已通过（终态）
	StatusRejected   = "rejected"   // 已驳回（终态）
	StatusWithdrawn  = "withdrawn"  // 已撤回（终态）
	StatusTerminated = "terminated" // 已终止（终态）
)

// 任务状态。
const (
	TaskPending     = "pending"     // 待处理
	TaskApproved    = "approved"    // 已同意
	TaskRejected    = "rejected"    // 已驳回
	TaskCancelled   = "cancelled"   // 已取消
	TaskTransferred = "transferred" // 已转办
	TaskWaiting     = "waiting"     // 等待激活（依次审批 / 后加签）
)

// 任务类型。
const (
	TaskTypeApprove = "approve"
	TaskTypeAddSign = "add_sign"
)

// 节点类型（飞书式结构化流程树）。
const (
	NodeStart     = "start"     // 发起节点
	NodeApprove   = "approve"   // 审批节点（支持挂载业务节点模板 presetKey）
	NodeCC        = "cc"        // 抄送节点
	NodeService   = "service"   // 自动业务节点（执行已注册业务节点逻辑并自动流转）
	NodeCondition = "condition" // 条件分支容器
	NodeParallel  = "parallel"  // 并行分支容器
)

// 审批流转动作（写入 wf_history）。
const (
	ActionSubmit    = "submit"
	ActionResubmit  = "resubmit"
	ActionApprove   = "approve"
	ActionReject    = "reject"
	ActionWithdraw  = "withdraw"
	ActionTerminate = "terminate"
	ActionTransfer  = "transfer"
	ActionAddSign   = "add_sign"
	ActionCC        = "cc"
	ActionService   = "service"
	ActionAutoPass  = "auto_pass"
	ActionDelegate  = "delegate"
	ActionRemind    = "remind"
)

// 加签模式。
const (
	AddSignBefore = "before" // 前加签：加签人先审批，全部通过后恢复原审批人待办
	AddSignAfter  = "after"  // 后加签：原审批人通过后由加签人继续审批
)

// 审批人类型。
const (
	ApproverUser            = "user"
	ApproverRole            = "role"
	ApproverDeptLeader      = "dept_leader"
	ApproverMultiDeptLeader = "multi_dept_leader"
	ApproverFormField       = "form_field"
	ApproverCustomResolver  = "custom_resolver"
	ApproverInitiatorSelf   = "initiator_self"
)

// 审批模式。
const (
	ModeAny        = "any"        // 或签
	ModeAll        = "all"        // 会签
	ModePercent    = "percent"    // 比例会签
	ModeSequential = "sequential" // 依次审批
)

// 空审批人策略。
const (
	EmptyAutoPass    = "auto_pass"
	EmptyReject      = "reject"
	EmptyAssignAdmin = "assign_admin"
)

// 驳回策略。
const (
	RejectToStart   = "to_start"
	RejectToPrev    = "to_prev"
	RejectToAny     = "to_any"
	RejectEndReject = "end_reject"
)

// 字段权限。
const (
	FieldPermRead = "read"
	FieldPermEdit = "edit"
	FieldPermHide = "hide"
)

// AttachmentRef 表单与审批意见中的附件引用（对应 platform/file 中的文件元数据）。
type AttachmentRef struct {
	FileID uuid.UUID `json:"fileId"`
	Name   string    `json:"name"`
	Size   int64     `json:"size,omitempty"`
	Mime   string    `json:"mime,omitempty"`
}

// CompletedEvent 审批实例到达终态时的回调载荷（在同事务内同步传递给 BizHandler）。
type CompletedEvent struct {
	InstanceID   uuid.UUID      `json:"instanceId"`
	DefCode      string         `json:"defCode"`
	BizType      string         `json:"bizType"`
	BizID        *uuid.UUID     `json:"bizId,omitempty"`
	Status       string         `json:"status"` // approved | rejected | withdrawn | terminated
	Comment      string         `json:"comment,omitempty"`
	OperatorID   uuid.UUID      `json:"operatorId"`
	OperatorName string         `json:"operatorName,omitempty"`
	FormData     map[string]any `json:"formData,omitempty"`
}

// NodeHookEvent 业务节点级同事务钩子事件载荷。
type NodeHookEvent struct {
	InstanceID   uuid.UUID      `json:"instanceId"`
	DefCode      string         `json:"defCode"`
	BizType      string         `json:"bizType"`
	BizID        *uuid.UUID     `json:"bizId,omitempty"`
	NodeID       string         `json:"nodeId"`
	NodeName     string         `json:"nodeName"`
	PresetKey    string         `json:"presetKey"`
	BizConfig    map[string]any `json:"bizConfig,omitempty"`
	FormData     map[string]any `json:"formData,omitempty"`
	OperatorID   uuid.UUID      `json:"operatorId"`
	OperatorName string         `json:"operatorName,omitempty"`
	Comment      string         `json:"comment,omitempty"`
}

// FormFieldOption 表单下拉/单选/多选可选项。
type FormFieldOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// VisibleCondition 表单字段显隐联动条件（满足时显示，否则隐藏并跳过必填校验）。
type VisibleCondition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"` // eq | ne | gt | gte | lt | lte | in | not_in | contains
	Value    any    `json:"value"`
}

// PreloadBinding 表单字段预加载数据绑定配置（由后端已注册 DataLoader 安全供给）。
type PreloadBinding struct {
	Key              string         `json:"key"`                        // 已注册的 DataLoader Key，如 hr.annual_leave_balance
	Path             string         `json:"path,omitempty"`             // 从返回 map 中提取的字段路径（为空时取整个返回值）
	Params           map[string]any `json:"params,omitempty"`           // 静态透传参数
	TriggerFields    []string       `json:"triggerFields,omitempty"`    // 表单字段变更时触发重新拉取
	SnapshotOnSubmit bool           `json:"snapshotOnSubmit,omitempty"` // 提交时服务端二次拉取并固化快照（推荐 true）
	RequiredOnLoad   bool           `json:"requiredOnLoad,omitempty"`   // 预加载失败时是否阻止提交
}

// SubTableColumn 明细子表列定义。
type SubTableColumn struct {
	Key       string            `json:"key"`
	Label     string            `json:"label"`
	Type      string            `json:"type"` // text | number | money | select | dict | date
	Required  bool              `json:"required,omitempty"`
	Readonly  bool              `json:"readonly,omitempty"`
	Precision *int              `json:"precision,omitempty"`
	Unit      string            `json:"unit,omitempty"`
	DictCode  string            `json:"dictCode,omitempty"`
	Options   []FormFieldOption `json:"options,omitempty"`
	Formula   string            `json:"formula,omitempty"` // 受限行内算术公式，如 "qty * unitPrice"
	Width     int               `json:"width,omitempty"`
}

// FormField 通用表单字段定义（发起表单、单据展示快照、业务对象字段与节点配置 Schema 统一结构）。
type FormField struct {
	Key          string            `json:"key"`
	Label        string            `json:"label"`
	Type         string            `json:"type"` // text | textarea | number | money | metric | date | datetime | daterange | select | radio | checkbox | dict | user | dept | switch | attachment | subtable
	Required     bool              `json:"required,omitempty"`
	Placeholder  string            `json:"placeholder,omitempty"`
	DefaultValue any               `json:"defaultValue,omitempty"`
	Options      []FormFieldOption `json:"options,omitempty"`
	DictCode     string            `json:"dictCode,omitempty"`
	Unit         string            `json:"unit,omitempty"`
	Precision    *int              `json:"precision,omitempty"`
	Min          *float64          `json:"min,omitempty"`
	Max          *float64          `json:"max,omitempty"`
	Group        string            `json:"group,omitempty"`
	Span         int               `json:"span,omitempty"` // 1 | 2 | 3（占列数，默认 1）
	Format       string            `json:"format,omitempty"`
	Readonly     bool              `json:"readonly,omitempty"`
	Hidden       bool              `json:"hidden,omitempty"` // 隐藏渲染（仍保留在 Schema 中供条件分支引用）
	Sort         int               `json:"sort,omitempty"`
	// attachment 专属配置
	MaxCount  int    `json:"maxCount,omitempty"`
	MaxSizeMB int    `json:"maxSizeMB,omitempty"`
	Accept    string `json:"accept,omitempty"`
	// subtable 专属配置
	Columns []SubTableColumn `json:"columns,omitempty"`
	MinRows int              `json:"minRows,omitempty"`
	MaxRows int              `json:"maxRows,omitempty"`
	// 汇总与联动
	SumFrom     string            `json:"sumFrom,omitempty"` // 如 "items.subtotal"
	VisibleWhen *VisibleCondition `json:"visibleWhen,omitempty"`
	// 预加载绑定
	Preload *PreloadBinding `json:"preload,omitempty"`
}

// BizObjectOption 业务对象选项（由业务模块注册，workflow 本身不硬编码任何业务类型）。
type BizObjectOption struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	Module     string      `json:"module,omitempty"`
	FormSchema []FormField `json:"formSchema,omitempty"`
}

// NodePresetMeta 业务节点模板元数据（对前端设计器与 AI 规范暴露）。
type NodePresetMeta struct {
	Key          string      `json:"key"`
	Name         string      `json:"name"`
	NodeType     string      `json:"nodeType"` // approve | service（默认 approve）
	Description  string      `json:"description,omitempty"`
	Icon         string      `json:"icon,omitempty"`
	Color        string      `json:"color,omitempty"`
	BizTypes     []string    `json:"bizTypes,omitempty"`     // 为空表示所有流程可用
	ConfigSchema []FormField `json:"configSchema,omitempty"` // 节点专属配置表单项
}

// ApproverResolverMeta 自定义审批人解析器元数据（对前端与 AI 规范暴露）。
type ApproverResolverMeta struct {
	Key          string      `json:"key"`
	Name         string      `json:"name"`
	Description  string      `json:"description,omitempty"`
	BizTypes     []string    `json:"bizTypes,omitempty"`
	ParamsSchema []FormField `json:"paramsSchema,omitempty"`
}

// DataLoaderMeta 表单预加载数据源元数据（对前端与 AI 规范暴露）。
type DataLoaderMeta struct {
	Key          string      `json:"key"`
	Name         string      `json:"name"`
	Description  string      `json:"description,omitempty"`
	BizTypes     []string    `json:"bizTypes,omitempty"`
	ParamsSchema []FormField `json:"paramsSchema,omitempty"`
	OutputFields []FormField `json:"outputFields,omitempty"` // 输出字段说明，便于前端绑定 path 与 AI 生成
}
