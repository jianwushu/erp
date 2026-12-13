package docstate

// 审批生命周期状态（erp_doc_status，对齐 91 §3.1）。
const (
	Draft    = "draft"
	Pending  = "pending"
	Rejected = "rejected"
	Approved = "approved"
	Voided   = "voided"
)

// 执行状态（erp_exec_status，对齐 91 §3.2）。
const (
	ExecNone    = "none"
	ExecPartial = "partial"
	ExecDone    = "done"
)

// 生产订单执行状态（mfg_status）。
const (
	MfgPlanned  = "planned"
	MfgReleased = "released"
	MfgStarted  = "started"
	MfgFinished = "finished"
	MfgClosed   = "closed"
)

// 来源渠道（erp_source_channel，对齐 91 §3.3）。
const (
	ChannelManual = "manual"
	ChannelPush   = "push"
	ChannelImport = "import"
	ChannelMCP    = "mcp"
	ChannelSystem = "system"
)

// 单据动作（erp_doc_action，对齐 91 §4）。
const (
	ActionSave      = "save"
	ActionSubmit    = "submit"
	ActionWithdraw  = "withdraw"
	ActionApprove   = "approve"
	ActionReject    = "reject"
	ActionAudit     = "audit"
	ActionUnaudit   = "unaudit"
	ActionVoid      = "void"
	ActionClose     = "close"
	ActionReopen    = "reopen"
	ActionPush      = "push"
	ActionImport    = "import"
	ActionConfirmAI = "confirm_ai"
)

// 库存方向与状态（对齐 91 §5）。
const (
	DirectionIn  = "in"
	DirectionOut = "out"

	StockNormal  = "normal"
	StockInspect = "inspect"
	StockFrozen  = "frozen"

	ReserveHard = "hard"
	ReserveSoft = "soft"

	ReserveActive   = "active"
	ReservePartial  = "partial"
	ReserveConsumed = "consumed"
	ReserveReleased = "released"
)

// CanEdit 判断单据是否处于可编辑状态。
func CanEdit(status string) bool {
	return status == Draft || status == Rejected
}

// CanDelete 判断单据是否允许软删除。
func CanDelete(status string) bool {
	return status == Draft || status == Rejected
}

// CanSubmit 判断单据是否允许提交审批。
func CanSubmit(status string) bool {
	return status == Draft || status == Rejected
}

// CanUnaudit 判断单据是否允许反审核。
func CanUnaudit(status string) bool {
	return status == Approved
}

// CanVoid 判断单据是否允许作废。
func CanVoid(status string) bool {
	return status == Draft || status == Rejected
}
