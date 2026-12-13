package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
)

// ConditionRule 条件规则（兼容 JSON 字段 operator 与 op）。
type ConditionRule struct {
	Field    string `json:"field"`    // 表单字段名，如 days / amount / type
	Operator string `json:"operator"` // eq | ne | gt | gte | lt | lte | in | contains
	Value    any    `json:"value"`    // 比较目标值
}

// UnmarshalJSON 兼容 JSON 中的 "operator" 和 "op" 两种写法，统一归一化到 Operator。
func (r *ConditionRule) UnmarshalJSON(data []byte) error {
	var raw struct {
		Field    string `json:"field"`
		Operator string `json:"operator"`
		Op       string `json:"op"`
		Value    any    `json:"value"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	op := strings.TrimSpace(raw.Operator)
	if op == "" {
		op = strings.TrimSpace(raw.Op)
	}
	r.Field = raw.Field
	r.Operator = op
	r.Value = raw.Value
	return nil
}

// ConditionGroup 嵌套条件组（支持 AND / OR 任意层级组合）。
type ConditionGroup struct {
	Logic  string           `json:"logic,omitempty"`  // and(默认) | or
	Rules  []ConditionRule  `json:"rules,omitempty"`  // 叶子规则
	Groups []ConditionGroup `json:"groups,omitempty"` // 嵌套子条件组
}

// NodeConfig V1 线性审批节点配置（向下兼容）。
type NodeConfig struct {
	Key           string          `json:"key"`                     // 节点唯一标识，如 node_1
	Name          string          `json:"name"`                    // 节点名称，如 部门主管审批
	ApproverType  string          `json:"approverType"`            // user | role | dept_leader
	ApproverIDs   []string        `json:"approverIds,omitempty"`   // user: userId[]; role: roleId[]; dept_leader: 可选指定 deptId（空则取发起人部门）
	ApproveMode   string          `json:"approveMode"`             // any(或签) | all(会签)
	EmptyStrategy string          `json:"emptyStrategy,omitempty"` // auto_pass(默认) | reject
	Conditions    []ConditionRule `json:"conditions,omitempty"`    // 条件列表（全部满足时才进入本节点，否则自动跳过）
}

// UnmarshalJSON 兼容旧种子中的 assigneeType / assigneeIds 字段。
func (n *NodeConfig) UnmarshalJSON(data []byte) error {
	type alias NodeConfig
	var aux struct {
		alias
		AssigneeType string   `json:"assigneeType"`
		AssigneeIDs  []string `json:"assigneeIds"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*n = NodeConfig(aux.alias)
	if strings.TrimSpace(n.ApproverType) == "" && strings.TrimSpace(aux.AssigneeType) != "" {
		n.ApproverType = strings.TrimSpace(aux.AssigneeType)
	}
	if len(n.ApproverIDs) == 0 && len(aux.AssigneeIDs) > 0 {
		n.ApproverIDs = aux.AssigneeIDs
	}
	return nil
}

func normalizeGraphNodeType(t string) string {
	switch strings.TrimSpace(t) {
	case "approve":
		return "approval"
	case "condition", "exclusive":
		return "exclusive_gateway"
	case "parallel":
		return "parallel_gateway"
	default:
		return strings.TrimSpace(t)
	}
}

// GraphNode V2 DAG 流程图节点定义。
type GraphNode struct {
	ID              string   `json:"id"`
	Type            string   `json:"type"` // start | approval | exclusive_gateway | parallel_gateway | cc | end
	Name            string   `json:"name"`
	X               float64  `json:"x,omitempty"`
	Y               float64  `json:"y,omitempty"`
	ApproverType    string   `json:"approverType,omitempty"`    // user | role | dept_leader | multi_dept_leader | form_field | custom_resolver
	ApproverIDs     []string `json:"approverIds,omitempty"`     // userId[] / roleId[] / deptId[]
	ApproverField   string   `json:"approverField,omitempty"`   // form_field 时的表单字段名
	LeaderLevel     int      `json:"leaderLevel,omitempty"`     // multi_dept_leader 时的向上级数（1=直属部门，2=上级部门...）
	ResolverKey     string   `json:"resolverKey,omitempty"`     // custom_resolver 时的解析器 key
	ApproveMode     string   `json:"approveMode,omitempty"`     // any | all | percent | sequential
	ApprovePercent  int      `json:"approvePercent,omitempty"`  // percent 模式通过百分比（1~100）
	EmptyStrategy   string   `json:"emptyStrategy,omitempty"`   // auto_pass | reject | assign_admin
	AllowRejectTo   []string `json:"allowRejectTo,omitempty"`   // 允许退回的目标节点 ID 列表（空表示允许退回任意已走过的审批节点）
	TimeoutHours    int      `json:"timeoutHours,omitempty"`    // 超时小时数（0 表示不限）
	TimeoutAction   string   `json:"timeoutAction,omitempty"`   // remind | auto_pass | auto_reject
	DedupeInitiator bool     `json:"dedupeInitiator,omitempty"` // 审批人与发起人相同时自动跳过
	DedupeAdjacent  bool     `json:"dedupeAdjacent,omitempty"`  // 与上一审批节点审批人相同时自动跳过
}

// UnmarshalJSON 兼容 approve/condition 节点别名以及 assigneeType/assigneeIds 字段。
func (n *GraphNode) UnmarshalJSON(data []byte) error {
	type alias GraphNode
	var aux struct {
		alias
		AssigneeType string   `json:"assigneeType"`
		AssigneeIDs  []string `json:"assigneeIds"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*n = GraphNode(aux.alias)
	n.Type = normalizeGraphNodeType(n.Type)
	if strings.TrimSpace(n.ApproverType) == "" && strings.TrimSpace(aux.AssigneeType) != "" {
		n.ApproverType = strings.TrimSpace(aux.AssigneeType)
	}
	if len(n.ApproverIDs) == 0 && len(aux.AssigneeIDs) > 0 {
		n.ApproverIDs = aux.AssigneeIDs
	}
	return nil
}

// GraphEdge V2 DAG 流程图有向边。
type GraphEdge struct {
	ID             string          `json:"id"`
	From           string          `json:"from"`
	To             string          `json:"to"`
	Label          string          `json:"label,omitempty"`
	Priority       int             `json:"priority,omitempty"`
	IsDefault      bool            `json:"isDefault,omitempty"`
	Conditions     []ConditionRule `json:"conditions,omitempty"`
	ConditionGroup *ConditionGroup `json:"conditionGroup,omitempty"`
}

// UnmarshalJSON 兼容 source/target 以及单数 condition 字段。
func (e *GraphEdge) UnmarshalJSON(data []byte) error {
	type alias GraphEdge
	var aux struct {
		alias
		Source    string         `json:"source"`
		Target    string         `json:"target"`
		Condition *ConditionRule `json:"condition"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*e = GraphEdge(aux.alias)
	if strings.TrimSpace(e.From) == "" && strings.TrimSpace(aux.Source) != "" {
		e.From = strings.TrimSpace(aux.Source)
	}
	if strings.TrimSpace(e.To) == "" && strings.TrimSpace(aux.Target) != "" {
		e.To = strings.TrimSpace(aux.Target)
	}
	if len(e.Conditions) == 0 && aux.Condition != nil && strings.TrimSpace(aux.Condition.Field) != "" {
		e.Conditions = []ConditionRule{*aux.Condition}
	}
	return nil
}

// WorkflowGraph V2 DAG 图结构（映射 PostgreSQL jsonb 列）。
type WorkflowGraph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

func (g WorkflowGraph) IsEmpty() bool {
	return len(g.Nodes) == 0
}

func (g WorkflowGraph) Value() (driver.Value, error) {
	if len(g.Nodes) == 0 && len(g.Edges) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(g)
	return string(b), err
}

func (g *WorkflowGraph) Scan(src any) error {
	if src == nil {
		*g = WorkflowGraph{}
		return nil
	}
	b, err := asBytes(src, "WorkflowGraph")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" || string(b) == "{}" {
		*g = WorkflowGraph{}
		return nil
	}
	var out WorkflowGraph
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*g = out
	return nil
}

// WorkflowSettings 流程定义高级配置（映射 PostgreSQL jsonb 列）。
type WorkflowSettings struct {
	AllowWithdrawAfterFirstApprove bool `json:"allowWithdrawAfterFirstApprove,omitempty"` // 首个节点审批后是否仍允许发起人撤回
}

// UnmarshalJSON 兼容旧配置中的 allowWithdraw 字段。
func (s *WorkflowSettings) UnmarshalJSON(data []byte) error {
	type alias WorkflowSettings
	var aux struct {
		alias
		AllowWithdraw *bool `json:"allowWithdraw"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*s = WorkflowSettings(aux.alias)
	if !s.AllowWithdrawAfterFirstApprove && aux.AllowWithdraw != nil && *aux.AllowWithdraw {
		s.AllowWithdrawAfterFirstApprove = true
	}
	return nil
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

// StringList 映射 PostgreSQL jsonb 字符串数组列。
type StringList []string

func (s StringList) Value() (driver.Value, error) {
	if len(s) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *StringList) Scan(src any) error {
	if src == nil {
		*s = StringList{}
		return nil
	}
	b, err := asBytes(src, "StringList")
	if err != nil {
		return err
	}
	var out []string
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out == nil {
		out = []string{}
	}
	*s = out
	return nil
}

// FormField 轻量表单字段定义，用于“发起申请”页面动态填写表单数据。
type FormField struct {
	Key         string   `json:"key"`                   // 字段键名，与条件表达式中的 field 对应
	Label       string   `json:"label"`                 // 字段显示标签
	Type        string   `json:"type"`                  // text | textarea | number | select | date
	Required    bool     `json:"required,omitempty"`    // 是否必填
	Placeholder string   `json:"placeholder,omitempty"` // 输入提示
	Options     []string `json:"options,omitempty"`     // type=select 时的可选项
}

// NodeList 映射 PostgreSQL jsonb 列（NodeConfig 数组）。
type NodeList []NodeConfig

func (n NodeList) Value() (driver.Value, error) {
	if len(n) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(n)
	return string(b), err
}

func (n *NodeList) Scan(src any) error {
	if src == nil {
		*n = NodeList{}
		return nil
	}
	b, err := asBytes(src, "NodeList")
	if err != nil {
		return err
	}
	var out []NodeConfig
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out == nil {
		out = []NodeConfig{}
	}
	*n = out
	return nil
}

// FormFieldList 映射 PostgreSQL jsonb 列（FormField 数组）。
type FormFieldList []FormField

func (f FormFieldList) Value() (driver.Value, error) {
	if len(f) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(f)
	return string(b), err
}

func (f *FormFieldList) Scan(src any) error {
	if src == nil {
		*f = FormFieldList{}
		return nil
	}
	b, err := asBytes(src, "FormFieldList")
	if err != nil {
		return err
	}
	var out []FormField
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out == nil {
		out = []FormField{}
	}
	*f = out
	return nil
}

// JSONMap 映射 PostgreSQL jsonb 对象列。
type JSONMap map[string]any

func (j JSONMap) Value() (driver.Value, error) {
	if len(j) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(j)
	return string(b), err
}

func (j *JSONMap) Scan(src any) error {
	if src == nil {
		*j = JSONMap{}
		return nil
	}
	b, err := asBytes(src, "JSONMap")
	if err != nil {
		return err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out == nil {
		out = map[string]any{}
	}
	*j = out
	return nil
}

func asBytes(src any, name string) ([]byte, error) {
	switch v := src.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		return nil, fmt.Errorf("unsupported %s type: %T", name, src)
	}
}
