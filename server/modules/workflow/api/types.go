package api

import (
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// 流程实例状态常量。
const (
	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusWithdrawn = "withdrawn"
)

// 任务状态常量。
const (
	TaskPending     = "pending"
	TaskApproved    = "approved"
	TaskRejected    = "rejected"
	TaskCancelled   = "cancelled"
	TaskTransferred = "transferred"
	TaskReturned    = "returned"
	TaskWaiting     = "waiting" // 前加签等待
)

// 流转动作常量。
const (
	ActionSubmit   = "submit"
	ActionApprove  = "approve"
	ActionReject   = "reject"
	ActionWithdraw = "withdraw"
	ActionTransfer = "transfer"
	ActionAutoPass = "auto_pass"
	ActionReturn   = "return_to"
	ActionAddSign  = "add_sign"
	ActionCC       = "cc"
	ActionDelegate = "delegate"
	ActionTimeout  = "timeout"
)

// 加签模式常量。
const (
	AddSignBefore = "before" // 前加签：加签人先审批，全部同意后恢复原审批人待办
	AddSignAfter  = "after"  // 后加签：当前任务审批后，由加签人继续审批
)

// TopicCompleted 审批实例到达终态（approved / rejected / withdrawn）时在事务提交后发布的事件主题。
// 业务模块可通过 k.Events.Subscribe(api.TopicCompleted, ...) 接收审批结果回传。
const TopicCompleted = "workflow.instance.completed"

// CompletedEvent 审批完成事件载荷。
type CompletedEvent struct {
	InstanceID uuid.UUID      `json:"instanceId"`
	BizType    string         `json:"bizType"`
	BizID      *uuid.UUID     `json:"bizId,omitempty"`
	Status     string         `json:"status"` // approved | rejected | withdrawn
	Comment    string         `json:"comment,omitempty"`
	FormData   map[string]any `json:"formData,omitempty"`
}

// FormFieldOption 表单下拉选项（兼容旧字符串数组反序列化）。
type FormFieldOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// UnmarshalJSON 兼容 "选项A" 与 {"label":"选项A","value":"a"} 两种格式。
func (o *FormFieldOption) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		v := strings.TrimSpace(s)
		o.Label = v
		o.Value = v
		return nil
	}
	type alias FormFieldOption
	var obj alias
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	obj.Label = strings.TrimSpace(obj.Label)
	obj.Value = strings.TrimSpace(obj.Value)
	if obj.Label == "" {
		obj.Label = obj.Value
	}
	if obj.Value == "" {
		obj.Value = obj.Label
	}
	*o = FormFieldOption(obj)
	return nil
}

// FormField 通用表单字段定义（用于发起表单、实例展示快照与业务对象默认展示字段）。
type FormField struct {
	Key         string            `json:"key"`                   // 字段键名，与条件表达式中的 field 对应
	Label       string            `json:"label"`                 // 字段显示标签
	Type        string            `json:"type"`                  // text | textarea | number | money | date | datetime | select | dict | user | dept | switch
	Required    bool              `json:"required,omitempty"`    // 是否必填
	Placeholder string            `json:"placeholder,omitempty"` // 输入提示
	Options     []FormFieldOption `json:"options,omitempty"`     // type=select 时的可选项
	DictCode    string            `json:"dictCode,omitempty"`    // type=dict 时的系统字典编码
	Unit        string            `json:"unit,omitempty"`        // 金额/数量单位，如 ¥、%、件
	Precision   *int              `json:"precision,omitempty"`   // 小数位
	Group       string            `json:"group,omitempty"`       // 分组标题
	Span        int               `json:"span,omitempty"`        // 占列数 1/2/3
	Format      string            `json:"format,omitempty"`      // 日期时间格式
	Readonly    bool              `json:"readonly,omitempty"`    // 只读展示
	Sort        int               `json:"sort,omitempty"`        // 排序
}

// BizObjectOption 业务对象选项（由宿主/业务模块主动注册，workflow 本身不硬编码任何业务类型）。
type BizObjectOption struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	Module     string      `json:"module,omitempty"`
	FormSchema []FormField `json:"formSchema,omitempty"`
}
