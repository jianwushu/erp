package docstate

import (
	"reflect"
	"strings"
	"testing"

	"base-admin/pkg/erpkit/billtype"
	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal {
	v, err := decimal.NewFromString(s)
	if err != nil {
		panic(err)
	}
	return v
}

func TestProject(t *testing.T) {
	cases := []struct {
		name     string
		billType string
		facts    Facts
		want     Status
		label    string
	}{
		// 采销订单：审批 + 执行 + 关闭
		{"采购订单草稿", billtype.PurOrder, Facts{DocStatus: Draft}, StatusDraft, "草稿"},
		{"采购订单审批中", billtype.PurOrder, Facts{DocStatus: Pending}, StatusPending, "审批中"},
		{"采购订单驳回", billtype.PurOrder, Facts{DocStatus: Rejected}, StatusRejected, "已驳回"},
		{"采购订单作废优先于关闭", billtype.PurOrder, Facts{DocStatus: Voided, Closed: true}, StatusVoided, "已作废"},
		{"采购订单草稿忽略关闭", billtype.PurOrder, Facts{DocStatus: Draft, Closed: true}, StatusDraft, "草稿"},
		{"采购订单待收货", billtype.PurOrder, Facts{DocStatus: Approved, ExecStatus: ExecNone}, StatusApproved, "待收货"},
		{"采购订单部分收货", billtype.PurOrder, Facts{DocStatus: Approved, ExecStatus: ExecPartial}, StatusInProgress, "部分收货"},
		{"采购订单已收货", billtype.PurOrder, Facts{DocStatus: Approved, ExecStatus: ExecDone}, StatusDone, "已收货"},
		{"采购订单关闭优先于已收货", billtype.PurOrder, Facts{DocStatus: Approved, ExecStatus: ExecDone, Closed: true}, StatusClosed, "已关闭"},
		{"销售订单待出库", billtype.SalOrder, Facts{DocStatus: Approved, ExecStatus: ExecNone}, StatusApproved, "待出库"},
		{"销售订单部分出库", billtype.SalOrder, Facts{DocStatus: Approved, ExecStatus: ExecPartial}, StatusInProgress, "部分出库"},
		{"销售订单已出库", billtype.SalOrder, Facts{DocStatus: Approved, ExecStatus: ExecDone}, StatusDone, "已出库"},

		// 采购申请：行级数量推导
		{"采购申请有剩余待下单", billtype.PurRequisition, Facts{DocStatus: Approved, TotalQty: d("100"), LinkedQty: d("60"), RemainQty: d("40")}, StatusApproved, "待下单"},
		{"采购申请已转订单未到货", billtype.PurRequisition, Facts{DocStatus: Approved, TotalQty: d("100"), LinkedQty: d("100"), RemainQty: d("0")}, StatusInProgress, "已转订单"},
		{"采购申请部分到货仍为已转订单", billtype.PurRequisition, Facts{DocStatus: Approved, TotalQty: d("100"), LinkedQty: d("100"), ExecutedQty: d("60"), RemainQty: d("0")}, StatusInProgress, "已转订单"},
		{"采购申请全部到货", billtype.PurRequisition, Facts{DocStatus: Approved, TotalQty: d("100"), LinkedQty: d("100"), ExecutedQty: d("100"), RemainQty: d("0")}, StatusDone, "已到货"},
		{"采购申请未下推直接关闭", billtype.PurRequisition, Facts{DocStatus: Approved, Closed: true, TotalQty: d("100"), RemainQty: d("0")}, StatusClosed, "已关闭"},
		{"采购申请无剩余无转单兜底待下单", billtype.PurRequisition, Facts{DocStatus: Approved, TotalQty: d("100"), RemainQty: d("0")}, StatusApproved, "待下单"},

		// 销售报价
		{"销售报价待转订单", billtype.SalQuotation, Facts{DocStatus: Approved, ExecStatus: ExecNone}, StatusApproved, "待转订单"},
		{"销售报价部分转单", billtype.SalQuotation, Facts{DocStatus: Approved, ExecStatus: ExecPartial}, StatusInProgress, "部分转单"},
		{"销售报价已转订单", billtype.SalQuotation, Facts{DocStatus: Approved, ExecStatus: ExecDone}, StatusDone, "已转订单"},
		{"销售报价关闭", billtype.SalQuotation, Facts{DocStatus: Approved, ExecStatus: ExecDone, Closed: true}, StatusClosed, "已关闭"},

		// 生产订单：mfg_status 阶段投影
		{"生产订单待下达", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgPlanned}, StatusApproved, "待下达"},
		{"生产订单已下达", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgReleased}, StatusInProgress, "已下达"},
		{"生产订单生产中", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgStarted}, StatusInProgress, "生产中"},
		{"生产订单已完工", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgFinished}, StatusDone, "已完工"},
		{"生产订单mfg_status关闭", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgClosed}, StatusClosed, "已关闭"},
		{"生产订单closed布尔关闭", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgPlanned, Closed: true}, StatusClosed, "已关闭"},
		{"生产订单草稿", billtype.MfgOrder, Facts{DocStatus: Draft, MfgStatus: MfgPlanned}, StatusDraft, "草稿"},

		// 价目表与变更单
		{"采购价目表已生效", billtype.PurPriceList, Facts{DocStatus: Approved}, StatusApproved, "已生效"},
		{"采购价目表已截止", billtype.PurPriceList, Facts{DocStatus: Approved, Closed: true}, StatusClosed, "已截止"},
		{"销售价目表已截止", billtype.SalPriceList, Facts{DocStatus: Approved, Closed: true}, StatusClosed, "已截止"},
		{"采购价目变更单已生效", billtype.PurPriceChange, Facts{DocStatus: Approved}, StatusDone, "已生效"},
		{"采购订单变更单已生效", billtype.PurOrderChange, Facts{DocStatus: Approved}, StatusDone, "已生效"},
		{"销售订单变更单已生效", billtype.SalOrderChange, Facts{DocStatus: Approved}, StatusDone, "已生效"},
		{"生产订单变更单已生效", billtype.MfgOrderChange, Facts{DocStatus: Approved}, StatusDone, "已生效"},

		// 库存过账与执行单据
		{"采购入库审核即完成并忽略退料反写", billtype.PurReceipt, Facts{DocStatus: Approved, ExecStatus: ExecPartial}, StatusDone, "已审核"},
		{"销售出库审核即完成", billtype.SalOutbound, Facts{DocStatus: Approved, ExecStatus: ExecPartial}, StatusDone, "已审核"},
		{"期初库存已审核", billtype.InvInit, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"其他入库已审核", billtype.InvOtherIn, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"其他出库已审核", billtype.InvOtherOut, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"盘盈盘亏单已审核", billtype.InvCountDiff, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"采购退料已审核", billtype.PurReturn, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"销售退货已审核", billtype.SalReturn, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"生产领料已审核", billtype.MfgPick, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"生产退料已审核", billtype.MfgReturn, Facts{DocStatus: Approved}, StatusDone, "已审核"},
		{"生产入库已审核", billtype.MfgReceipt, Facts{DocStatus: Approved}, StatusDone, "已审核"},

		// 调拨单
		{"调拨待发运", billtype.InvTransfer, Facts{DocStatus: Approved, InStatus: TransferInNone}, StatusApproved, "待发运"},
		{"调拨在途", billtype.InvTransfer, Facts{DocStatus: Approved, InStatus: TransferInTransit}, StatusInProgress, "在途"},
		{"调拨已入库", billtype.InvTransfer, Facts{DocStatus: Approved, InStatus: TransferInReceived}, StatusDone, "已入库"},

		// 盘点方案
		{"盘点方案未启动", billtype.InvCountPlan, Facts{CountStatus: CountDraft}, StatusDraft, "未启动"},
		{"盘点方案盘点中", billtype.InvCountPlan, Facts{CountStatus: CountCounting}, StatusInProgress, "盘点中"},
		{"盘点方案已完成", billtype.InvCountPlan, Facts{CountStatus: CountCompleted}, StatusDone, "已完成"},
		{"盘点方案已关闭", billtype.InvCountPlan, Facts{CountStatus: CountClosed}, StatusClosed, "已关闭"},
		{"盘点方案已取消", billtype.InvCountPlan, Facts{CountStatus: CountCancelled}, StatusVoided, "已取消"},

		// 盘点单
		{"盘点单盘点中", billtype.InvCount, Facts{CountStatus: CountCounting}, StatusInProgress, "盘点中"},
		{"盘点单复盘中", billtype.InvCount, Facts{CountStatus: CountRecounting}, StatusInProgress, "盘点中"},
		{"盘点单已生成盈亏单", billtype.InvCount, Facts{CountStatus: CountDiffGenerated}, StatusApproved, "已生成盈亏单"},
		{"盘点单已完成", billtype.InvCount, Facts{CountStatus: CountCompleted}, StatusDone, "已完成"},
		{"盘点单已取消", billtype.InvCount, Facts{CountStatus: CountCancelled}, StatusVoided, "已取消"},

		// 发运单
		{"发运单待发运", billtype.SalShipment, Facts{ShipStatus: ShipPending}, StatusApproved, "待发运"},
		{"发运单在途", billtype.SalShipment, Facts{ShipStatus: ShipShipped}, StatusInProgress, "在途"},
		{"发运单已签收", billtype.SalShipment, Facts{ShipStatus: ShipDelivered}, StatusDone, "已签收"},
		{"发运单已取消", billtype.SalShipment, Facts{ShipStatus: ShipCancelled}, StatusVoided, "已取消"},

		// 未登记类型兜底
		{"未知类型已审核兜底", "unknown_doc", Facts{DocStatus: Approved}, StatusApproved, "已审核"},
	}
	for _, c := range cases {
		got := Project(c.billType, c.facts)
		if got.Status != c.want {
			t.Errorf("%s: status expected %s, got %s", c.name, c.want, got.Status)
		}
		if got.Label != c.label {
			t.Errorf("%s: label expected %s, got %s", c.name, c.label, got.Label)
		}
		if got.Tag == "" {
			t.Errorf("%s: tag should not be empty", c.name)
		}
	}
}

func TestAllowedActions(t *testing.T) {
	cases := []struct {
		name     string
		billType string
		facts    Facts
		want     []string
	}{
		{"采购订单草稿可编辑提交", billtype.PurOrder, Facts{DocStatus: Draft}, editableActions()},
		{"采购订单审批中可撤回", billtype.PurOrder, Facts{DocStatus: Pending}, []string{ActionWithdraw}},
		{"采购订单待收货", billtype.PurOrder, Facts{DocStatus: Approved, ExecStatus: ExecNone}, []string{ActionUnaudit, ActionClose, ActionPush}},
		{"采购订单部分收货", billtype.PurOrder, Facts{DocStatus: Approved, ExecStatus: ExecPartial}, []string{ActionUnaudit, ActionClose, ActionPush}},
		{"采购订单已收货", billtype.PurOrder, Facts{DocStatus: Approved, ExecStatus: ExecDone}, []string{ActionUnaudit, ActionClose}},
		{"采购订单已关闭可反关闭", billtype.PurOrder, Facts{DocStatus: Approved, Closed: true}, []string{ActionReopen}},
		{"采购申请已关闭可重新打开", billtype.PurRequisition, Facts{DocStatus: Approved, Closed: true}, []string{ActionReopen}},
		{"采购申请部分到货可下推", billtype.PurRequisition, Facts{DocStatus: Approved, TotalQty: d("100"), LinkedQty: d("100"), ExecutedQty: d("40"), RemainQty: d("0")}, []string{ActionUnaudit, ActionClose, ActionPush}},
		{"生产订单待下达", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgPlanned}, []string{ActionUnaudit, ActionRelease, ActionClose}},
		{"生产订单已下达可反审核", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgReleased}, []string{ActionUnaudit, ActionClose}},
		{"生产订单生产中不可反审核", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgStarted}, []string{ActionClose}},
		{"生产订单已完工仅可结案", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgFinished}, []string{ActionClose}},
		{"生产订单已关闭无动作", billtype.MfgOrder, Facts{DocStatus: Approved, MfgStatus: MfgClosed}, nil},
		{"价目表已生效可截止", billtype.PurPriceList, Facts{DocStatus: Approved}, []string{ActionClose}},
		{"价目表已截止无动作", billtype.PurPriceList, Facts{DocStatus: Approved, Closed: true}, nil},
		{"变更单已生效无动作", billtype.PurPriceChange, Facts{DocStatus: Approved}, nil},
		{"库存过账单据草稿无提交审批", billtype.InvInit, Facts{DocStatus: Draft}, []string{ActionEdit, ActionDelete, ActionAudit, ActionVoid}},
		{"库存过账单据已审核可反审核", billtype.InvInit, Facts{DocStatus: Approved}, []string{ActionUnaudit}},
		{"调拨在途可确认入库", billtype.InvTransfer, Facts{DocStatus: Approved, InStatus: TransferInTransit}, []string{ActionReceive}},
		{"盘点方案未启动可启动", billtype.InvCountPlan, Facts{CountStatus: CountDraft}, []string{ActionStart}},
		{"盘点方案盘点中", billtype.InvCountPlan, Facts{CountStatus: CountCounting}, []string{ActionComplete, ActionCancel}},
		{"盘点单已生成盈亏单", billtype.InvCount, Facts{CountStatus: CountDiffGenerated}, []string{ActionComplete, ActionCancel}},
		{"发运单待发运", billtype.SalShipment, Facts{ShipStatus: ShipPending}, []string{ActionShip, ActionCancel}},
		{"发运单在途", billtype.SalShipment, Facts{ShipStatus: ShipShipped}, []string{ActionDeliver}},
	}
	for _, c := range cases {
		got := AllowedActions(c.billType, c.facts)
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: expected %v, got %v", c.name, c.want, got)
		}
	}
}

func scmBillTypes() []string {
	out := []string{
		billtype.PurRequisition, billtype.PurPriceList, billtype.PurPriceChange,
		billtype.PurOrder, billtype.PurOrderChange, billtype.PurReceipt, billtype.PurReturn,
		billtype.SalQuotation, billtype.SalPriceList, billtype.SalOrder, billtype.SalOrderChange,
		billtype.SalOutbound, billtype.SalShipment, billtype.SalReturn,
		billtype.InvInit, billtype.InvOtherIn, billtype.InvOtherOut, billtype.InvTransfer,
		billtype.InvCountPlan, billtype.InvCount, billtype.InvCountDiff,
		billtype.MfgOrder, billtype.MfgOrderChange, billtype.MfgPick, billtype.MfgReturn, billtype.MfgReceipt,
	}
	return out
}

func TestFilterCondCoverage(t *testing.T) {
	allStatuses := []Status{
		StatusDraft, StatusPending, StatusRejected, StatusApproved,
		StatusInProgress, StatusDone, StatusClosed, StatusVoided,
	}
	for _, bt := range scmBillTypes() {
		if familyOf(bt) == famUnknown {
			t.Fatalf("bill type %s not classified", bt)
		}
		for _, s := range allStatuses {
			cond, err := FilterCond(bt, s)
			if err != nil {
				t.Fatalf("%s/%s: unexpected error %v", bt, s, err)
			}
			if strings.TrimSpace(cond) == "" {
				t.Fatalf("%s/%s: empty cond", bt, s)
			}
		}
	}
	if _, err := FilterCond(billtype.PurOrder, "donex"); err == nil {
		t.Fatalf("expected invalid status error")
	}
	if _, err := FilterCond(billtype.MdmItem, StatusDraft); err == nil {
		t.Fatalf("expected unsupported bill type error")
	}
}

func TestFilterCondRules(t *testing.T) {
	cases := []struct {
		name     string
		billType string
		status   Status
		contains []string
		exact    string
	}{
		{"采购订单已关闭", billtype.PurOrder, StatusClosed, nil, "doc_status = 'approved' AND closed = true"},
		{"采购订单部分收货", billtype.PurOrder, StatusInProgress, []string{"exec_status = 'partial'", "closed = false"}, ""},
		{"采购订单已作废", billtype.PurOrder, StatusVoided, nil, "doc_status = 'voided'"},
		{"生产订单已关闭包含mfg_status", billtype.MfgOrder, StatusClosed, []string{"mfg_status = 'closed'", "closed = true"}, ""},
		{"生产订单执行中", billtype.MfgOrder, StatusInProgress, []string{"mfg_status IN ('released', 'started')"}, ""},
		{"采购申请待下单含行级子查询", billtype.PurRequisition, StatusApproved, []string{"pur_requisition_item", "i.qty > i.linked_qty", "linked_qty"}, ""},
		{"采购申请已到货", billtype.PurRequisition, StatusDone, []string{"executed_qty", ">="}, ""},
		{"价目表已生效", billtype.PurPriceList, StatusApproved, nil, "doc_status = 'approved' AND closed = false"},
		{"变更单已生效", billtype.PurOrderChange, StatusDone, nil, "doc_status = 'approved'"},
		{"变更单不可能为待执行", billtype.PurOrderChange, StatusApproved, nil, neverMatch},
		{"库存过账单据已审核", billtype.InvInit, StatusDone, nil, "doc_status = 'approved'"},
		{"库存过账单据不可能为待执行", billtype.InvInit, StatusApproved, nil, neverMatch},
		{"调拨在途", billtype.InvTransfer, StatusInProgress, nil, "doc_status = 'approved' AND in_status = 'in_transit'"},
		{"盘点方案已关闭", billtype.InvCountPlan, StatusClosed, nil, "status = 'closed'"},
		{"盘点单已生成盈亏单", billtype.InvCount, StatusApproved, nil, "status = 'diff_generated'"},
		{"发运单在途", billtype.SalShipment, StatusInProgress, nil, "ship_status = 'shipped'"},
		{"发运单不可能为草稿", billtype.SalShipment, StatusDraft, nil, neverMatch},
	}
	for _, c := range cases {
		cond, err := FilterCond(c.billType, c.status)
		if err != nil {
			t.Fatalf("%s: unexpected error %v", c.name, err)
		}
		if c.exact != "" && cond != c.exact {
			t.Errorf("%s: expected %q, got %q", c.name, c.exact, cond)
		}
		for _, sub := range c.contains {
			if !strings.Contains(cond, sub) {
				t.Errorf("%s: cond %q should contain %q", c.name, cond, sub)
			}
		}
	}
}
