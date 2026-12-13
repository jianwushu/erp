package api

import "github.com/google/uuid"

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
