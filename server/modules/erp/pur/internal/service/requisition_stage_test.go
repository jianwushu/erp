package service

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"encoding/json"
	"testing"

	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

func TestApplyRequisitionStage(t *testing.T) {
	cases := []struct {
		name     string
		total    string
		remain   string
		linked   string
		executed string
		want     string
	}{
		{"未转单为待下单", "100", "100", "0", "0", RequisitionStagePendingOrder},
		{"部分转单(PO草稿)为部分转单", "100", "40", "60", "0", RequisitionStagePartialOrdered},
		{"部分转单(PO已审)仍为部分转单", "100", "20", "80", "80", RequisitionStagePartialOrdered},
		{"全部转单(PO草稿)为已转订单", "100", "0", "100", "0", RequisitionStageOrdered},
		{"全部转单(PO已审)仍为已转订单而非已到货", "100", "0", "100", "100", RequisitionStageOrdered},
		{"未下推直接关闭（无转单）仍为待下单", "100", "0", "0", "0", RequisitionStagePendingOrder},
		{"部分转单后关闭剩余为已转订单", "100", "0", "40", "40", RequisitionStageOrdered},
		{"行全部归零且无转单按待下单兜底", "0", "0", "0", "0", RequisitionStagePendingOrder},
	}
	for _, c := range cases {
		var v purtypes.RequisitionView
		applyRequisitionStage(&v, requisitionAgg{
			TotalQty:    d(c.total),
			RemainQty:   d(c.remain),
			LinkedQty:   d(c.linked),
			ExecutedQty: d(c.executed),
		})
		if v.ExecStage != c.want {
			t.Fatalf("%s: expected %s, got %s", c.name, c.want, v.ExecStage)
		}
		if !v.RemainQty.Equal(d(c.remain)) || !v.OrderedQty.Equal(d(c.executed)) || !v.LinkedQty.Equal(d(c.linked)) {
			t.Fatalf("%s: expected remain/linked/ordered copied, got %s/%s/%s", c.name, v.RemainQty, v.LinkedQty, v.OrderedQty)
		}
	}
}

func TestApplyRequisitionStageUnifiedStatus(t *testing.T) {
	cases := []struct {
		name      string
		view      purtypes.RequisitionView
		agg       requisitionAgg
		want      string
		wantLabel string
	}{
		{
			name:      "未转单待下单",
			view:      purtypes.RequisitionView{DocStatus: "approved"},
			agg:       requisitionAgg{TotalQty: d("100"), RemainQty: d("100")},
			want:      "approved",
			wantLabel: "待下单",
		},
		{
			name:      "部分转单",
			view:      purtypes.RequisitionView{DocStatus: "approved"},
			agg:       requisitionAgg{TotalQty: d("100"), RemainQty: d("40"), LinkedQty: d("60")},
			want:      "in_progress",
			wantLabel: "部分转单",
		},
		{
			name:      "全部转单(下游PO已审但未收货)",
			view:      purtypes.RequisitionView{DocStatus: "approved"},
			agg:       requisitionAgg{TotalQty: d("100"), LinkedQty: d("100"), ExecutedQty: d("100")},
			want:      "done",
			wantLabel: "已转订单",
		},
		{
			name:      "未下推直接关闭",
			view:      purtypes.RequisitionView{DocStatus: "approved", Closed: true},
			agg:       requisitionAgg{TotalQty: d("100")},
			want:      "closed",
			wantLabel: "已关闭",
		},
	}
	for _, c := range cases {
		v := c.view
		applyRequisitionStage(&v, c.agg)
		if v.Status != c.want || v.StatusLabel != c.wantLabel {
			t.Errorf("%s: expected %s/%s, got %s/%s", c.name, c.want, c.wantLabel, v.Status, v.StatusLabel)
		}
		if v.StatusTag == "" {
			t.Errorf("%s: statusTag should not be empty", c.name)
		}
	}
}

func TestRequisitionStageCond(t *testing.T) {
	for _, stage := range []string{RequisitionStagePendingOrder, RequisitionStagePartialOrdered, RequisitionStageOrdered} {
		cond, err := requisitionStageCond(stage)
		if err != nil || cond == "" {
			t.Fatalf("stage %s: expected non-empty cond, got %q err=%v", stage, cond, err)
		}
	}
	if _, err := requisitionStageCond("received"); err == nil {
		t.Fatalf("expected invalid stage to be rejected")
	}
}

func TestCalcOrderExecStatus(t *testing.T) {
	cases := []struct {
		name  string
		lines []model.PurOrderItem
		want  string
	}{
		{
			name:  "全部未收货",
			lines: []model.PurOrderItem{{Qty: d("100"), ExecutedQty: d("0")}},
			want:  docstate.ExecNone,
		},
		{
			name:  "部分收货",
			lines: []model.PurOrderItem{{Qty: d("100"), ExecutedQty: d("40")}},
			want:  docstate.ExecPartial,
		},
		{
			name:  "全部收货",
			lines: []model.PurOrderItem{{Qty: d("100"), ExecutedQty: d("100")}},
			want:  docstate.ExecDone,
		},
		{
			name: "变更取消行不阻塞其余有效行全部收货完成",
			lines: []model.PurOrderItem{
				{Qty: d("100"), ExecutedQty: d("100"), Closed: false},
				{Qty: d("50"), ExecutedQty: d("0"), Closed: true},
			},
			want: docstate.ExecDone,
		},
		{
			name:  "全部行被变更取消且无收货不误判为已完成",
			lines: []model.PurOrderItem{{Qty: d("50"), ExecutedQty: d("0"), Closed: true}},
			want:  docstate.ExecNone,
		},
		{
			name:  "全部行被变更取消但曾部分收货归为部分执行",
			lines: []model.PurOrderItem{{Qty: d("50"), ExecutedQty: d("20"), Closed: true}},
			want:  docstate.ExecPartial,
		},
	}
	for _, c := range cases {
		if got := calcOrderExecStatus(c.lines); got != c.want {
			t.Errorf("%s: expected %s, got %s", c.name, c.want, got)
		}
	}
}

func TestRequesterJSONSerialization(t *testing.T) {
	deptID := uuid.New()
	appID := uuid.New()
	reqResp := purtypes.RequisitionDetailResp{
		RequisitionView: purtypes.RequisitionView{
			ID:            uuid.New(),
			BillNo:        "PR202612140001",
			DeptID:        &deptID,
			DeptName:      "生产部",
			ApplicantID:   &appID,
			ApplicantName: "周涛",
		},
		CreatedByName: "周涛",
	}
	b, err := json.Marshal(reqResp)
	if err != nil {
		t.Fatalf("marshal requisition detail: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal requisition detail: %v", err)
	}
	if m["deptName"] != "生产部" || m["applicantName"] != "周涛" || m["createdByName"] != "周涛" {
		t.Fatalf("unexpected requisition json fields: %v", m)
	}

	poResp := purtypes.OrderDetailResp{
		OrderView: purtypes.OrderView{
			ID:                uuid.New(),
			BillNo:            "PO202612140001",
			BuyerName:         "李静",
			RequesterID:       &appID,
			RequesterName:     "周涛",
			RequesterDeptID:   &deptID,
			RequesterDeptName: "生产部",
			SourcePrBillNo:    "PR202612140001",
		},
	}
	pb, err := json.Marshal(poResp)
	if err != nil {
		t.Fatalf("marshal order detail: %v", err)
	}
	var pm map[string]any
	if err := json.Unmarshal(pb, &pm); err != nil {
		t.Fatalf("unmarshal order detail: %v", err)
	}
	if pm["requesterName"] != "周涛" || pm["requesterDeptName"] != "生产部" || pm["buyerName"] != "李静" || pm["sourcePrBillNo"] != "PR202612140001" {
		t.Fatalf("unexpected order json fields: %v", pm)
	}
}
