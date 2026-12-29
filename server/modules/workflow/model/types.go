package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	wfapi "base-admin/modules/workflow/api"
)

// ConditionRule 条件规则（叶子节点）。
type ConditionRule struct {
	Field    string `json:"field"`
	Operator string `json:"operator"` // eq | ne | gt | gte | lt | lte | in | not_in | contains | exists
	Value    any    `json:"value"`
}

// ConditionGroup 嵌套条件组（logic: and(默认) | or）。
type ConditionGroup struct {
	Logic  string           `json:"logic,omitempty"`
	Rules  []ConditionRule  `json:"rules,omitempty"`
	Groups []ConditionGroup `json:"groups,omitempty"`
}

// ApproverConfig 节点审批人 / 抄送人配置。
type ApproverConfig struct {
	Type           string         `json:"type"`                     // user | role | dept_leader | multi_dept_leader | form_field | custom_resolver | initiator_self
	UserIDs        []string       `json:"userIds,omitempty"`        // 指定用户 ID
	RoleIDs        []string       `json:"roleIds,omitempty"`        // 指定角色 ID
	RoleCodes      []string       `json:"roleCodes,omitempty"`      // 供 AI 导入使用的角色编码（导入时解析为 RoleIDs）
	DeptIDs        []string       `json:"deptIds,omitempty"`        // 指定部门 ID
	FormField      string         `json:"formField,omitempty"`      // form_field 时的表单字段 key
	LeaderLevel    int            `json:"leaderLevel,omitempty"`    // dept_leader / multi_dept_leader 层级（默认 1）
	ResolverKey    string         `json:"resolverKey,omitempty"`    // custom_resolver 时已注册的解析器 key
	ResolverParams map[string]any `json:"resolverParams,omitempty"` // 传递给自定义解析器的参数
}

// FlowBranch 条件分支或并行分支中的一个子分支。
type FlowBranch struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Priority  int             `json:"priority,omitempty"`  // 条件分支求值优先级（升序）
	IsDefault bool            `json:"isDefault,omitempty"` // 是否为默认兜底分支（仅 condition 有效）
	Condition *ConditionGroup `json:"condition,omitempty"` // 分支条件（仅 condition 非默认分支有效）
	Next      *FlowNode       `json:"next,omitempty"`      // 该分支内的节点链（可为 nil 表示空分支）
}

// FlowNode 飞书式结构化审批流树节点。
type FlowNode struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"` // start | approve | cc | service | condition | parallel
	Name     string         `json:"name"`
	Next     *FlowNode      `json:"next,omitempty"`
	Branches []FlowBranch   `json:"branches,omitempty"` // 仅 condition / parallel 节点有效
	// approve / cc / service 配置
	PresetKey       string            `json:"presetKey,omitempty"`       // 已注册业务节点模板 key
	BizConfig       map[string]any    `json:"bizConfig,omitempty"`       // 业务节点自定义配置项
	Approver        *ApproverConfig   `json:"approver,omitempty"`        // 审批人 / 抄送人配置
	MultiMode       string            `json:"multiMode,omitempty"`       // any | all | percent | sequential
	PassThreshold   int               `json:"passThreshold,omitempty"`   // percent 模式通过百分比 1~100
	EmptyAction     string            `json:"emptyAction,omitempty"`     // auto_pass | reject | assign_admin
	RejectStrategy  string            `json:"rejectStrategy,omitempty"`  // to_start | to_prev | to_any | end_reject
	TimeoutHours    int               `json:"timeoutHours,omitempty"`    // 超时小时数（0 不限）
	TimeoutAction   string            `json:"timeoutAction,omitempty"`   // remind | auto_pass | auto_reject
	DedupeInitiator bool              `json:"dedupeInitiator,omitempty"` // 审批人与发起人相同时自动跳过
	DedupeAdjacent  bool              `json:"dedupeAdjacent,omitempty"`  // 与上一节点审批人相同时自动跳过
	FieldPerms      map[string]string `json:"fieldPerms,omitempty"`      // 审批时字段权限：edit | read | hide
}

// FlowTree 包装顶层 *FlowNode，实现 PostgreSQL jsonb 扫描与序列化。
type FlowTree struct {
	Root *FlowNode
}

func (f FlowTree) MarshalJSON() ([]byte, error) {
	if f.Root == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(f.Root)
}

func (f *FlowTree) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" || string(data) == "{}" {
		f.Root = nil
		return nil
	}
	var n FlowNode
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	if n.ID == "" && n.Type == "" {
		f.Root = nil
		return nil
	}
	f.Root = &n
	return nil
}

func (f FlowTree) Value() (driver.Value, error) {
	b, err := f.MarshalJSON()
	return string(b), err
}

func (f *FlowTree) Scan(src any) error {
	if src == nil {
		f.Root = nil
		return nil
	}
	b, err := asBytes(src, "FlowTree")
	if err != nil {
		return err
	}
	return f.UnmarshalJSON(b)
}

// StartScope 流程发起范围配置（轻量 JSON，替代独立 scope 表）。
type StartScope struct {
	Mode    string   `json:"mode"`              // all | custom
	RoleIDs []string `json:"roleIds,omitempty"` // 允许的角色 ID
	DeptIDs []string `json:"deptIds,omitempty"` // 允许的部门 ID
	UserIDs []string `json:"userIds,omitempty"` // 允许的用户 ID
}

func (s StartScope) Value() (driver.Value, error) {
	if s.Mode == "" {
		s.Mode = "all"
	}
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *StartScope) Scan(src any) error {
	if src == nil {
		*s = StartScope{Mode: "all"}
		return nil
	}
	b, err := asBytes(src, "StartScope")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" || string(b) == "{}" {
		*s = StartScope{Mode: "all"}
		return nil
	}
	var out StartScope
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out.Mode == "" {
		out.Mode = "all"
	}
	*s = out
	return nil
}

// WorkflowSettings 流程定义高级配置。
type WorkflowSettings struct {
	AllowWithdrawAfterFirstApprove bool `json:"allowWithdrawAfterFirstApprove,omitempty"`
}

func (s WorkflowSettings) Value() (driver.Value, error) {
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *WorkflowSettings) Scan(src any) error {
	if src == nil {
		*s = WorkflowSettings{}
		return nil
	}
	b, err := asBytes(src, "WorkflowSettings")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" {
		*s = WorkflowSettings{}
		return nil
	}
	var out WorkflowSettings
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*s = out
	return nil
}

// ActiveBranch 实例当前活跃分支记录（替代 wf_execution 表）。
type ActiveBranch struct {
	Path   string `json:"path"`   // 如 "root"、"root/p1:b1"
	NodeID string `json:"nodeId"` // 当前停留的节点 ID（waiting_join 时为所属 parallel 节点 ID）
	Status string `json:"status"` // active | waiting_join
}

// ActiveBranches 活跃分支列表 JSONB 映射。
type ActiveBranches []ActiveBranch

func (a ActiveBranches) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(a)
	return string(b), err
}

func (a *ActiveBranches) Scan(src any) error {
	if src == nil {
		*a = nil
		return nil
	}
	b, err := asBytes(src, "ActiveBranches")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" {
		*a = nil
		return nil
	}
	var out ActiveBranches
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*a = out
	return nil
}

// FormSchema 表单字段列表 JSONB 映射。
type FormSchema []wfapi.FormField

func (f FormSchema) Value() (driver.Value, error) {
	if len(f) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(f)
	return string(b), err
}

func (f *FormSchema) Scan(src any) error {
	if src == nil {
		*f = nil
		return nil
	}
	b, err := asBytes(src, "FormSchema")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" {
		*f = nil
		return nil
	}
	var out FormSchema
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*f = out
	return nil
}

// JSONMap 通用 JSON 对象映射。
type JSONMap map[string]any

func (m JSONMap) Value() (driver.Value, error) {
	if len(m) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func (m *JSONMap) Scan(src any) error {
	if src == nil {
		*m = JSONMap{}
		return nil
	}
	b, err := asBytes(src, "JSONMap")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" {
		*m = JSONMap{}
		return nil
	}
	var out JSONMap
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out == nil {
		out = JSONMap{}
	}
	*m = out
	return nil
}

// SelfAssignees 运行期发起人自选审批人映射：nodeId -> []userId。
type SelfAssignees map[string][]string

func (m SelfAssignees) Value() (driver.Value, error) {
	if len(m) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func (m *SelfAssignees) Scan(src any) error {
	if src == nil {
		*m = SelfAssignees{}
		return nil
	}
	b, err := asBytes(src, "SelfAssignees")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" {
		*m = SelfAssignees{}
		return nil
	}
	var out SelfAssignees
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out == nil {
		out = SelfAssignees{}
	}
	*m = out
	return nil
}

// AttachmentsJSON 审批附件引用数组 JSONB 映射。
type AttachmentsJSON []wfapi.AttachmentRef

func (a AttachmentsJSON) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(a)
	return string(b), err
}

func (a *AttachmentsJSON) Scan(src any) error {
	if src == nil {
		*a = nil
		return nil
	}
	b, err := asBytes(src, "AttachmentsJSON")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" {
		*a = nil
		return nil
	}
	var out AttachmentsJSON
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*a = out
	return nil
}

func asBytes(src any, name string) ([]byte, error) {
	switch v := src.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		return nil, fmt.Errorf("workflow: unsupported %s scan type %T", name, src)
	}
}
