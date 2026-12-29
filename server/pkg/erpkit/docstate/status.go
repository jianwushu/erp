package docstate

import (
	"fmt"
	"strings"

	"base-admin/pkg/erpkit/billtype"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 供应链 + 生产单据统一状态（方案 1：正交事实字段之上的只读投影）
//
// 事实字段（doc_status / exec_status / closed / 业务子状态）保持原样，
// 对外只暴露一个统一的 Status；列表筛选条件与投影共用同一张规则表。
// 详见 docs/供应链单据统一状态定义.md。
// ============================================================================

// Status 统一对外状态码。
type Status string

const (
	StatusDraft      Status = "draft"
	StatusPending    Status = "pending"
	StatusRejected   Status = "rejected"
	StatusApproved   Status = "approved"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusClosed     Status = "closed"
	StatusVoided     Status = "voided"
)

// 业务子状态取值（与 inv/model、sal/model 常量保持一致，pkg 层不反向依赖业务模块）。
const (
	TransferInNone     = "none"
	TransferInTransit  = "in_transit"
	TransferInReceived = "received"

	CountDraft         = "draft"
	CountCounting      = "counting"
	CountRecounting    = "recounting"
	CountDiffGenerated = "diff_generated"
	CountCompleted     = "completed"
	CountCancelled     = "cancelled"
	CountClosed        = "closed"

	ShipPending   = "pending"
	ShipShipped   = "shipped"
	ShipDelivered = "delivered"
	ShipCancelled = "cancelled"

	RFQDraft      = "draft"
	RFQInquiring  = "inquiring"
	RFQEvaluating = "evaluating"
	RFQAwarded    = "awarded"
	RFQClosed     = "closed"

	QuoteDraft     = "draft"
	QuoteConfirmed = "confirmed"
	QuoteAwarded   = "awarded"
	QuoteRejected  = "rejected"
	QuoteExpired   = "expired"
)

// 统一动作码（在既有 Action* 之外补充业务动作）。
const (
	ActionEdit         = "edit"
	ActionDelete       = "delete"
	ActionRelease      = "release"
	ActionReceive      = "receive"
	ActionShip         = "ship"
	ActionDeliver      = "deliver"
	ActionStart        = "start"
	ActionGenerateDiff = "generate_diff"
	ActionComplete     = "complete"
	ActionCancel       = "cancel"
	ActionConfirm      = "confirm"
)

// Facts 投影输入：单据当前的事实字段与行级数量汇总。
// 有执行进度的单据由调用方从行数据汇总 TotalQty/LinkedQty/ExecutedQty/RemainQty；
// 无行级数量概念的单据可不填（零值）。
type Facts struct {
	DocStatus   string
	Closed      bool
	ExecStatus  string
	MfgStatus   string
	InStatus    string
	CountStatus string
	ShipStatus  string
	RFQStatus   string
	AwardStatus string
	QuoteStatus string

	TotalQty    decimal.Decimal
	LinkedQty   decimal.Decimal
	ExecutedQty decimal.Decimal
	RemainQty   decimal.Decimal
}

// Projection 投影结果：统一状态码 + 按单据类型生成的展示文案与标签色。
type Projection struct {
	Status Status
	Label  string
	Tag    string
}

type family int

const (
	famUnknown family = iota
	famPurOrder
	famPurReceive
	famSalOrder
	famRequisition
	famQuotation
	famMfgOrder
	famPurPriceList
	famSalPriceList
	famChangeDoc
	famInvPosting
	famInvTransfer
	famCountPlan
	famCount
	famShipment
	famPurRFQ
	famPurQuote
	famInvRequisition
)

func familyOf(billType string) family {
	switch billType {
	case billtype.PurOrder:
		return famPurOrder
	case billtype.PurReceive:
		return famPurReceive
	case billtype.SalOrder:
		return famSalOrder
	case billtype.PurRequisition:
		return famRequisition
	case billtype.SalQuotation:
		return famQuotation
	case billtype.MfgOrder:
		return famMfgOrder
	case billtype.PurPriceList:
		return famPurPriceList
	case billtype.SalPriceList:
		return famSalPriceList
	case billtype.PurPriceChange, billtype.PurOrderChange, billtype.SalPriceChange, billtype.SalOrderChange, billtype.MfgOrderChange:
		return famChangeDoc
	case billtype.InvInit, billtype.InvOtherIn, billtype.InvOtherOut, billtype.InvCountDiff,
		billtype.PurReceipt, billtype.PurReturn, billtype.SalOutbound, billtype.SalReturn,
		billtype.MfgPick, billtype.MfgReturn, billtype.MfgReceipt:
		return famInvPosting
	case billtype.InvTransfer:
		return famInvTransfer
	case billtype.InvRequisition:
		return famInvRequisition
	case billtype.InvCountPlan:
		return famCountPlan
	case billtype.InvCount:
		return famCount
	case billtype.SalShipment, billtype.PurShipment:
		return famShipment
	case billtype.PurRFQ:
		return famPurRFQ
	case billtype.PurQuote:
		return famPurQuote
	default:
		return famUnknown
	}
}

// Project 按统一规则把事实字段投影为单一状态。
func Project(billType string, f Facts) Projection {
	fam := familyOf(billType)

	// 无 doc_status、以自有业务状态为主的单据。
	switch fam {
	case famCountPlan:
		return projectCountPlan(f.CountStatus)
	case famCount:
		return projectCount(f.CountStatus)
	case famShipment:
		return projectShipment(f.ShipStatus)
	case famPurQuote:
		return projectPurQuote(f)
	}

	// 审批生命周期优先级最高（作废 > 草稿/审批中/驳回）。
	switch strings.TrimSpace(f.DocStatus) {
	case Voided:
		return Projection{Status: StatusVoided, Label: "已作废", Tag: "info"}
	case Draft:
		return Projection{Status: StatusDraft, Label: "草稿", Tag: "info"}
	case Pending:
		return Projection{Status: StatusPending, Label: "审批中", Tag: "warning"}
	case Rejected:
		return Projection{Status: StatusRejected, Label: "已驳回", Tag: "danger"}
	}

	// 关闭优先于执行结果；生产订单 closed 布尔与 mfg_status=closed 任一成立即关闭，
	// 询价单 closed 布尔与 rfq_status=closed 任一成立即关闭。
	mfgClosed := fam == famMfgOrder && strings.TrimSpace(f.MfgStatus) == MfgClosed
	rfqClosed := fam == famPurRFQ && strings.TrimSpace(f.RFQStatus) == RFQClosed
	if f.Closed || mfgClosed || rfqClosed {
		label := "已关闭"
		switch fam {
		case famPurPriceList, famSalPriceList:
			label = "已截止"
		case famPurRFQ:
			if strings.TrimSpace(f.RFQStatus) == RFQAwarded {
				label = "已完结"
			} else {
				label = "已终止"
			}
		}
		return Projection{Status: StatusClosed, Label: label, Tag: "info"}
	}

	if strings.TrimSpace(f.DocStatus) != Approved {
		return Projection{Status: StatusDraft, Label: "草稿", Tag: "info"}
	}

	switch fam {
	case famPurOrder:
		return projectExec(f.ExecStatus, "待收货", "部分收货", "已收货")
	case famPurReceive:
		return projectExec(f.ExecStatus, "待入库", "部分入库", "已完成")
	case famSalOrder:
		return projectExec(f.ExecStatus, "待出库", "部分出库", "已出库")
	case famQuotation:
		return projectExec(f.ExecStatus, "待转订单", "部分转单", "已转订单")
	case famRequisition:
		return projectRequisition(f)
	case famInvRequisition:
		return projectExec(f.ExecStatus, "待领用", "部分领用", "已领完")
	case famPurRFQ:
		return projectPurRFQ(f)
	case famMfgOrder:
		return projectMfgOrder(f)
	case famPurPriceList, famSalPriceList:
		return Projection{Status: StatusApproved, Label: "已生效", Tag: "primary"}
	case famChangeDoc:
		return Projection{Status: StatusDone, Label: "已生效", Tag: "success"}
	case famInvPosting:
		return Projection{Status: StatusDone, Label: "已审核", Tag: "success"}
	case famInvTransfer:
		switch strings.TrimSpace(f.InStatus) {
		case TransferInTransit:
			return Projection{Status: StatusInProgress, Label: "在途", Tag: "warning"}
		case TransferInReceived:
			return Projection{Status: StatusDone, Label: "已入库", Tag: "success"}
		default:
			return Projection{Status: StatusApproved, Label: "待发运", Tag: "primary"}
		}
	default:
		return Projection{Status: StatusApproved, Label: "已审核", Tag: "primary"}
	}
}

func projectExec(execStatus, pendingLabel, partialLabel, doneLabel string) Projection {
	switch strings.TrimSpace(execStatus) {
	case ExecPartial:
		return Projection{Status: StatusInProgress, Label: partialLabel, Tag: "warning"}
	case ExecDone:
		return Projection{Status: StatusDone, Label: doneLabel, Tag: "success"}
	default:
		return Projection{Status: StatusApproved, Label: pendingLabel, Tag: "primary"}
	}
}

func projectRequisition(f Facts) Projection {
	switch {
	case f.LinkedQty.IsPositive() && f.RemainQty.IsPositive():
		return Projection{Status: StatusInProgress, Label: "部分转单", Tag: "warning"}
	case f.LinkedQty.IsPositive():
		return Projection{Status: StatusDone, Label: "已转订单", Tag: "success"}
	default:
		// 未转单（含无剩余可下推量但从未转单的异常/归零数据）均为待下单。
		return Projection{Status: StatusApproved, Label: "待下单", Tag: "primary"}
	}
}

func projectPurRFQ(f Facts) Projection {
	switch strings.TrimSpace(f.RFQStatus) {
	case RFQAwarded:
		return Projection{Status: StatusDone, Label: "已定标", Tag: "success"}
	}
	switch strings.TrimSpace(f.AwardStatus) {
	case Pending:
		return Projection{Status: StatusPending, Label: "定标审批中", Tag: "warning"}
	case Rejected:
		return Projection{Status: StatusRejected, Label: "定标驳回", Tag: "danger"}
	}
	switch strings.TrimSpace(f.RFQStatus) {
	case RFQEvaluating:
		return Projection{Status: StatusInProgress, Label: "评标中", Tag: "warning"}
	default:
		return Projection{Status: StatusApproved, Label: "询价中", Tag: "primary"}
	}
}

func projectPurQuote(f Facts) Projection {
	if strings.TrimSpace(f.DocStatus) == Voided {
		return Projection{Status: StatusVoided, Label: "已作废", Tag: "info"}
	}
	switch strings.TrimSpace(f.QuoteStatus) {
	case QuoteAwarded:
		return Projection{Status: StatusDone, Label: "已中标", Tag: "success"}
	case QuoteConfirmed:
		return Projection{Status: StatusApproved, Label: "已确认", Tag: "primary"}
	case QuoteRejected:
		return Projection{Status: StatusRejected, Label: "已退回", Tag: "danger"}
	case QuoteExpired:
		return Projection{Status: StatusClosed, Label: "已过期", Tag: "info"}
	default:
		return Projection{Status: StatusDraft, Label: "草稿", Tag: "info"}
	}
}

func projectMfgOrder(f Facts) Projection {
	switch strings.TrimSpace(f.MfgStatus) {
	case MfgPlanned:
		return Projection{Status: StatusApproved, Label: "待下达", Tag: "primary"}
	case MfgReleased:
		return Projection{Status: StatusInProgress, Label: "已下达", Tag: "warning"}
	case MfgStarted:
		return Projection{Status: StatusInProgress, Label: "生产中", Tag: "warning"}
	case MfgFinished:
		return Projection{Status: StatusDone, Label: "已完工", Tag: "success"}
	default:
		return projectExec(f.ExecStatus, "待下达", "生产中", "已完工")
	}
}

func projectCountPlan(status string) Projection {
	switch strings.TrimSpace(status) {
	case CountCounting, CountRecounting:
		return Projection{Status: StatusInProgress, Label: "盘点中", Tag: "warning"}
	case CountCompleted:
		return Projection{Status: StatusDone, Label: "已完成", Tag: "success"}
	case CountClosed:
		return Projection{Status: StatusClosed, Label: "已关闭", Tag: "info"}
	case CountCancelled:
		return Projection{Status: StatusVoided, Label: "已取消", Tag: "info"}
	default:
		return Projection{Status: StatusDraft, Label: "未启动", Tag: "info"}
	}
}

func projectCount(status string) Projection {
	switch strings.TrimSpace(status) {
	case CountCounting, CountRecounting:
		return Projection{Status: StatusInProgress, Label: "盘点中", Tag: "warning"}
	case CountDiffGenerated:
		return Projection{Status: StatusApproved, Label: "已生成盈亏单", Tag: "primary"}
	case CountCompleted:
		return Projection{Status: StatusDone, Label: "已完成", Tag: "success"}
	case CountCancelled:
		return Projection{Status: StatusVoided, Label: "已取消", Tag: "info"}
	default:
		return Projection{Status: StatusDraft, Label: "草稿", Tag: "info"}
	}
}

func projectShipment(status string) Projection {
	switch strings.TrimSpace(status) {
	case ShipPending:
		return Projection{Status: StatusApproved, Label: "待发运", Tag: "primary"}
	case ShipShipped:
		return Projection{Status: StatusInProgress, Label: "在途", Tag: "warning"}
	case ShipDelivered:
		return Projection{Status: StatusDone, Label: "已签收", Tag: "success"}
	case ShipCancelled:
		return Projection{Status: StatusVoided, Label: "已取消", Tag: "info"}
	default:
		return Projection{Status: StatusDraft, Label: "草稿", Tag: "info"}
	}
}

// AllowedActions 返回当前状态下允许的动作码（不含用户权限过滤，权限由前端 v-perm / 后端校验叠加）。
func AllowedActions(billType string, f Facts) []string {
	fam := familyOf(billType)
	st := Project(billType, f).Status

	switch fam {
	case famPurOrder, famSalOrder:
		switch st {
		case StatusDraft, StatusRejected:
			return editableActions()
		case StatusPending:
			return []string{ActionWithdraw}
		case StatusApproved, StatusInProgress:
			return []string{ActionUnaudit, ActionClose, ActionPush}
		case StatusDone:
			return []string{ActionUnaudit, ActionClose}
		case StatusClosed:
			return []string{ActionReopen}
		}
	case famRequisition, famQuotation, famInvRequisition:
		switch st {
		case StatusDraft, StatusRejected:
			return editableActions()
		case StatusPending:
			return []string{ActionWithdraw}
		case StatusApproved, StatusInProgress:
			return []string{ActionUnaudit, ActionClose, ActionPush}
		case StatusDone:
			return []string{ActionUnaudit, ActionClose}
		case StatusClosed:
			return []string{ActionReopen}
		}
	case famMfgOrder:
		switch st {
		case StatusDraft, StatusRejected:
			return editableActions()
		case StatusPending:
			return []string{ActionWithdraw}
		case StatusApproved:
			return []string{ActionUnaudit, ActionRelease, ActionClose}
		case StatusInProgress:
			if strings.TrimSpace(f.MfgStatus) == MfgReleased {
				return []string{ActionUnaudit, ActionClose}
			}
			return []string{ActionClose}
		case StatusDone:
			return []string{ActionClose}
		}
	case famPurPriceList, famSalPriceList:
		switch st {
		case StatusDraft, StatusRejected:
			return editableActions()
		case StatusPending:
			return []string{ActionWithdraw}
		case StatusApproved:
			return []string{ActionClose}
		}
	case famChangeDoc:
		switch st {
		case StatusDraft, StatusRejected:
			return editableActions()
		case StatusPending:
			return []string{ActionWithdraw}
		}
	case famInvPosting:
		switch st {
		case StatusDraft, StatusRejected:
			return []string{ActionEdit, ActionDelete, ActionAudit, ActionVoid}
		case StatusDone:
			return []string{ActionUnaudit}
		}
	case famPurReceive:
		switch st {
		case StatusDraft, StatusRejected:
			return []string{ActionEdit, ActionDelete, ActionAudit, ActionVoid}
		case StatusApproved, StatusInProgress:
			return []string{ActionUnaudit, ActionPush}
		case StatusDone:
			return []string{ActionUnaudit}
		}
	case famInvTransfer:
		switch st {
		case StatusDraft, StatusRejected:
			return []string{ActionEdit, ActionDelete, ActionAudit, ActionVoid}
		case StatusInProgress:
			return []string{ActionReceive}
		case StatusDone:
			return []string{ActionUnaudit}
		}
	case famCountPlan:
		switch st {
		case StatusDraft:
			return []string{ActionStart}
		case StatusInProgress:
			return []string{ActionComplete, ActionCancel}
		}
	case famCount:
		switch st {
		case StatusInProgress:
			return []string{ActionGenerateDiff, ActionComplete, ActionCancel}
		case StatusApproved:
			return []string{ActionComplete, ActionCancel}
		}
	case famShipment:
		switch st {
		case StatusApproved:
			return []string{ActionShip, ActionCancel}
		case StatusInProgress:
			return []string{ActionDeliver}
		}
	case famPurRFQ:
		switch st {
		case StatusDraft, StatusRejected:
			return editableActions()
		case StatusPending:
			return []string{ActionWithdraw}
		case StatusApproved, StatusInProgress:
			return []string{ActionClose}
		case StatusDone:
			return []string{ActionClose, ActionPush}
		case StatusClosed:
			return []string{ActionReopen}
		}
	case famPurQuote:
		switch st {
		case StatusDraft, StatusRejected:
			return []string{ActionEdit, ActionDelete, ActionConfirm}
		case StatusApproved:
			return []string{ActionReject}
		case StatusDone:
			return []string{ActionPush}
		}
	}
	return nil
}

func editableActions() []string {
	return []string{ActionEdit, ActionDelete, ActionSubmit, ActionAudit, ActionVoid}
}

const neverMatch = "1 = 0"

// FilterCond 返回按统一状态过滤的 SQL 条件（字面量均来自枚举常量，无外部拼接）。
// 该单据类型不可能出现的状态返回 "1 = 0"；非法状态或未登记单据类型返回错误。
func FilterCond(billType string, s Status) (string, error) {
	if !validStatus(s) {
		return "", fmt.Errorf("docstate: 无效的统一状态 %q", s)
	}
	fam := familyOf(billType)
	if fam == famUnknown {
		return "", fmt.Errorf("docstate: 不支持的单据类型 %q", billType)
	}

	switch fam {
	case famCountPlan:
		return filterCountPlan(s), nil
	case famCount:
		return filterCount(s), nil
	case famShipment:
		return filterShipment(s), nil
	case famPurQuote:
		return filterPurQuote(s), nil
	}

	switch s {
	case StatusVoided:
		return "doc_status = 'voided'", nil
	case StatusDraft:
		return "doc_status = 'draft'", nil
	case StatusPending:
		if fam == famPurRFQ {
			return "(doc_status = 'pending' OR (doc_status = 'approved' AND closed = false AND rfq_status NOT IN ('awarded', 'closed') AND award_status = 'pending'))", nil
		}
		return "doc_status = 'pending'", nil
	case StatusRejected:
		if fam == famPurRFQ {
			return "(doc_status = 'rejected' OR (doc_status = 'approved' AND closed = false AND rfq_status NOT IN ('awarded', 'closed') AND award_status = 'rejected'))", nil
		}
		return "doc_status = 'rejected'", nil
	case StatusClosed:
		switch fam {
		case famPurOrder, famSalOrder, famRequisition, famQuotation, famPurPriceList, famSalPriceList, famInvRequisition:
			return "doc_status = 'approved' AND closed = true", nil
		case famMfgOrder:
			return "doc_status = 'approved' AND (closed = true OR mfg_status = 'closed')", nil
		case famPurRFQ:
			return "doc_status = 'approved' AND (closed = true OR rfq_status = 'closed')", nil
		default:
			return neverMatch, nil
		}
	}

	switch fam {
	case famPurOrder, famSalOrder, famQuotation, famInvRequisition:
		switch s {
		case StatusApproved:
			return "doc_status = 'approved' AND closed = false AND exec_status = 'none'", nil
		case StatusInProgress:
			return "doc_status = 'approved' AND closed = false AND exec_status = 'partial'", nil
		case StatusDone:
			return "doc_status = 'approved' AND closed = false AND exec_status = 'done'", nil
		}
	case famPurReceive:
		switch s {
		case StatusApproved:
			return "doc_status = 'approved' AND exec_status = 'none'", nil
		case StatusInProgress:
			return "doc_status = 'approved' AND exec_status = 'partial'", nil
		case StatusDone:
			return "doc_status = 'approved' AND exec_status = 'done'", nil
		}
	case famRequisition:
		return filterRequisition(s), nil
	case famPurRFQ:
		return filterPurRFQ(s), nil
	case famMfgOrder:
		switch s {
		case StatusApproved:
			return "doc_status = 'approved' AND closed = false AND mfg_status = 'planned'", nil
		case StatusInProgress:
			return "doc_status = 'approved' AND closed = false AND mfg_status IN ('released', 'started')", nil
		case StatusDone:
			return "doc_status = 'approved' AND closed = false AND mfg_status = 'finished'", nil
		}
	case famPurPriceList, famSalPriceList:
		if s == StatusApproved {
			return "doc_status = 'approved' AND closed = false", nil
		}
		return neverMatch, nil
	case famChangeDoc, famInvPosting:
		if s == StatusDone {
			return "doc_status = 'approved'", nil
		}
		return neverMatch, nil
	case famInvTransfer:
		switch s {
		case StatusApproved:
			return "doc_status = 'approved' AND in_status = 'none'", nil
		case StatusInProgress:
			return "doc_status = 'approved' AND in_status = 'in_transit'", nil
		case StatusDone:
			return "doc_status = 'approved' AND in_status = 'received'", nil
		}
	}
	return neverMatch, nil
}

func filterRequisition(s Status) string {
	const (
		remainSub = `(SELECT COALESCE(SUM(CASE WHEN i.closed = false AND i.qty > i.linked_qty THEN i.qty - i.linked_qty ELSE 0 END), 0) FROM pur_requisition_item i WHERE i.requisition_id = pur_requisition.id)`
		linkedSub = `(SELECT COALESCE(SUM(i.linked_qty), 0) FROM pur_requisition_item i WHERE i.requisition_id = pur_requisition.id)`
	)
	switch s {
	case StatusApproved:
		return "doc_status = 'approved' AND closed = false AND " + linkedSub + " = 0"
	case StatusInProgress:
		return "doc_status = 'approved' AND closed = false AND " + linkedSub + " > 0 AND " + remainSub + " > 0"
	case StatusDone:
		return "doc_status = 'approved' AND closed = false AND " + linkedSub + " > 0 AND " + remainSub + " = 0"
	default:
		return neverMatch
	}
}

func filterPurRFQ(s Status) string {
	switch s {
	case StatusApproved:
		return "doc_status = 'approved' AND closed = false AND rfq_status NOT IN ('evaluating', 'awarded', 'closed') AND award_status NOT IN ('pending', 'rejected')"
	case StatusInProgress:
		return "doc_status = 'approved' AND closed = false AND rfq_status = 'evaluating' AND award_status NOT IN ('pending', 'rejected')"
	case StatusDone:
		return "doc_status = 'approved' AND closed = false AND rfq_status = 'awarded'"
	default:
		return neverMatch
	}
}

func filterPurQuote(s Status) string {
	switch s {
	case StatusVoided:
		return "doc_status = 'voided'"
	case StatusDraft:
		return "doc_status <> 'voided' AND quote_status NOT IN ('confirmed', 'awarded', 'rejected', 'expired')"
	case StatusApproved:
		return "doc_status <> 'voided' AND quote_status = 'confirmed'"
	case StatusDone:
		return "doc_status <> 'voided' AND quote_status = 'awarded'"
	case StatusRejected:
		return "doc_status <> 'voided' AND quote_status = 'rejected'"
	case StatusClosed:
		return "doc_status <> 'voided' AND quote_status = 'expired'"
	default:
		return neverMatch
	}
}

func filterCountPlan(s Status) string {
	switch s {
	case StatusDraft:
		return "status = 'draft'"
	case StatusInProgress:
		return "status IN ('counting', 'recounting')"
	case StatusDone:
		return "status = 'completed'"
	case StatusClosed:
		return "status = 'closed'"
	case StatusVoided:
		return "status = 'cancelled'"
	default:
		return neverMatch
	}
}

func filterCount(s Status) string {
	switch s {
	case StatusDraft:
		return "status = 'draft'"
	case StatusInProgress:
		return "status IN ('counting', 'recounting')"
	case StatusApproved:
		return "status = 'diff_generated'"
	case StatusDone:
		return "status = 'completed'"
	case StatusVoided:
		return "status = 'cancelled'"
	default:
		return neverMatch
	}
}

func filterShipment(s Status) string {
	switch s {
	case StatusApproved:
		return "ship_status = 'pending'"
	case StatusInProgress:
		return "ship_status = 'shipped'"
	case StatusDone:
		return "ship_status = 'delivered'"
	case StatusVoided:
		return "ship_status = 'cancelled'"
	default:
		return neverMatch
	}
}

func validStatus(s Status) bool {
	switch s {
	case StatusDraft, StatusPending, StatusRejected, StatusApproved,
		StatusInProgress, StatusDone, StatusClosed, StatusVoided:
		return true
	default:
		return false
	}
}
