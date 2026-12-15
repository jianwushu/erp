package service

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestApplyRequisitionStage(t *testing.T) {
	cases := []struct {
		name     string
		total    string
		remain   string
		received string
		want     string
	}{
		{"有剩余可下推量则为待下单", "100", "40", "0", RequisitionStagePendingOrder},
		{"部分到货但仍有剩余仍为待下单", "100", "20", "80", RequisitionStagePendingOrder},
		{"全部转单未到货为已转订单", "100", "0", "0", RequisitionStageOrdered},
		{"全部转单部分到货仍为已转订单", "100", "0", "60", RequisitionStageOrdered},
		{"全部到货为已到货", "100", "0", "100", RequisitionStageReceived},
		{"超收按已到货处理", "100", "0", "120", RequisitionStageReceived},
		{"行全部归零按已转订单兜底", "0", "0", "0", RequisitionStageOrdered},
	}
	for _, c := range cases {
		var v RequisitionView
		applyRequisitionStage(&v, requisitionAgg{
			TotalQty:    d(c.total),
			RemainQty:   d(c.remain),
			ReceivedQty: d(c.received),
		})
		if v.ExecStage != c.want {
			t.Fatalf("%s: expected %s, got %s", c.name, c.want, v.ExecStage)
		}
		if !v.RemainQty.Equal(d(c.remain)) || !v.ReceivedQty.Equal(d(c.received)) {
			t.Fatalf("%s: expected remain/received copied, got %s/%s", c.name, v.RemainQty, v.ReceivedQty)
		}
	}
}

func TestRequisitionStageCond(t *testing.T) {
	for _, stage := range []string{RequisitionStagePendingOrder, RequisitionStageOrdered, RequisitionStageReceived} {
		cond, err := requisitionStageCond(stage)
		if err != nil || cond == "" {
			t.Fatalf("stage %s: expected non-empty cond, got %q err=%v", stage, cond, err)
		}
	}
	if _, err := requisitionStageCond("done"); err == nil {
		t.Fatalf("expected invalid stage to be rejected")
	}
}

func TestRequesterJSONSerialization(t *testing.T) {
	deptID := uuid.New()
	appID := uuid.New()
	reqResp := RequisitionDetailResp{
		RequisitionView: RequisitionView{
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

	poResp := OrderDetailResp{
		OrderView: OrderView{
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
