package service

import (
	"strings"
	"testing"

	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestCollectBlockingRFQsForPRClose(t *testing.T) {
	idDraft := uuid.New()
	idInquiring := uuid.New()
	idEvaluating := uuid.New()
	idAwardedNoPO := uuid.New()
	idAwardedWithPO := uuid.New()
	idClosed := uuid.New()

	rfqs := []prRelatedRFQ{
		{ID: idDraft, BillNo: "RFQ202612170002", RFQStatus: RFQStatusDraft, Closed: false},
		{ID: idInquiring, BillNo: "RFQ202612170001", RFQStatus: RFQStatusInquiring, Closed: false},
		{ID: idEvaluating, BillNo: "RFQ202612170003", RFQStatus: RFQStatusEvaluating, Closed: false},
		{ID: idAwardedNoPO, BillNo: "RFQ202612170004", RFQStatus: RFQStatusAwarded, Closed: false},
		{ID: idAwardedWithPO, BillNo: "RFQ202612170005", RFQStatus: RFQStatusAwarded, Closed: false},
		{ID: idClosed, BillNo: "RFQ202612170006", RFQStatus: RFQStatusClosed, Closed: true},
	}
	pushed := map[uuid.UUID][]string{
		idAwardedWithPO: {"PO202612170001"},
	}

	got := collectBlockingRFQsForPRClose(rfqs, pushed)
	want := []string{"RFQ202612170001", "RFQ202612170002", "RFQ202612170003", "RFQ202612170004"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("expected blocking %v, got %v", want, got)
	}

	// 仅存在已关闭或已定标转单的询价单时，应允许关闭采购申请
	allowedRFQs := []prRelatedRFQ{
		{ID: idAwardedWithPO, BillNo: "RFQ202612170005", RFQStatus: RFQStatusAwarded, Closed: false},
		{ID: idClosed, BillNo: "RFQ202612170006", RFQStatus: RFQStatusClosed, Closed: true},
	}
	if got := collectBlockingRFQsForPRClose(allowedRFQs, pushed); len(got) != 0 {
		t.Fatalf("expected no blocking rfqs, got %v", got)
	}
}

func TestValidateSourcePRsForOrderPush(t *testing.T) {
	prOpen := uuid.New()
	prClosed := uuid.New()
	prVoided := uuid.New()
	prMissing := uuid.New()

	if err := validateSourcePRsForOrderPush(nil, nil); err != nil {
		t.Fatalf("expected nil error for empty source PRs, got %v", err)
	}

	if err := validateSourcePRsForOrderPush(
		[]uuid.UUID{prOpen},
		[]sourcePRState{{ID: prOpen, BillNo: "PR001", DocStatus: docstate.Approved, Closed: false}},
	); err != nil {
		t.Fatalf("expected open PR to pass, got %v", err)
	}

	if err := validateSourcePRsForOrderPush(
		[]uuid.UUID{prOpen, prClosed},
		[]sourcePRState{
			{ID: prOpen, BillNo: "PR001", DocStatus: docstate.Approved, Closed: false},
			{ID: prClosed, BillNo: "PR002", DocStatus: docstate.Approved, Closed: true},
		},
	); err == nil || !strings.Contains(err.Error(), "PR002") || !strings.Contains(err.Error(), "已关闭") {
		t.Fatalf("expected closed PR error mentioning PR002, got %v", err)
	}

	if err := validateSourcePRsForOrderPush(
		[]uuid.UUID{prVoided},
		[]sourcePRState{{ID: prVoided, BillNo: "PR003", DocStatus: docstate.Voided, Closed: false}},
	); err == nil || !strings.Contains(err.Error(), "PR003") || !strings.Contains(err.Error(), "已作废") {
		t.Fatalf("expected voided PR error mentioning PR003, got %v", err)
	}

	if err := validateSourcePRsForOrderPush([]uuid.UUID{prMissing}, nil); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("expected missing PR error, got %v", err)
	}
}

func TestBuildRFQPRLinks(t *testing.T) {
	rfqID := uuid.New()
	prID := uuid.New()
	prLineID := uuid.New()
	rfqLineID := uuid.New()

	// 行级来源存在时优先建行级 TraceOnly 链接
	links := buildRFQPRLinks(rfqID, &prID, []model.PurRFQItem{
		{
			ID:        rfqLineID,
			Qty:       decimal.NewFromInt(10),
			SrcType:   billtype.PurRequisition,
			SrcID:     &prID,
			SrcLineID: &prLineID,
		},
	})
	if len(links) != 1 || !links[0].TraceOnly || links[0].SrcType != billtype.PurRequisition || links[0].SrcID != prID || links[0].SrcLineID != prLineID || links[0].TgtLineID != rfqLineID {
		t.Fatalf("unexpected line-level links: %+v", links)
	}

	// 明细行未携带源行但单头存在 SourcePRID 时兜底建立单头级 TraceOnly 链接
	fallback := buildRFQPRLinks(rfqID, &prID, []model.PurRFQItem{{ID: rfqLineID, Qty: decimal.NewFromInt(5)}})
	if len(fallback) != 1 || !fallback[0].TraceOnly || fallback[0].SrcID != prID || fallback[0].SrcLineID != prID || fallback[0].TgtLineID != rfqID {
		t.Fatalf("unexpected fallback links: %+v", fallback)
	}

	// 非采购申请来源返回空
	if empty := buildRFQPRLinks(rfqID, nil, []model.PurRFQItem{{ID: rfqLineID, Qty: decimal.NewFromInt(5)}}); len(empty) != 0 {
		t.Fatalf("expected empty links, got %+v", empty)
	}
}

func TestValidateRFQSupplierManageable(t *testing.T) {
	if err := validateRFQSupplierManageable(model.PurRFQ{DocStatus: docstate.Approved, RFQStatus: RFQStatusInquiring}); err != nil {
		t.Fatalf("expected inquiring RFQ manageable, got %v", err)
	}
	if err := validateRFQSupplierManageable(model.PurRFQ{DocStatus: docstate.Approved, RFQStatus: RFQStatusEvaluating}); err != nil {
		t.Fatalf("expected evaluating RFQ manageable, got %v", err)
	}
	if err := validateRFQSupplierManageable(model.PurRFQ{DocStatus: docstate.Draft, RFQStatus: RFQStatusDraft}); err == nil {
		t.Fatalf("expected draft RFQ rejected")
	}
	if err := validateRFQSupplierManageable(model.PurRFQ{DocStatus: docstate.Approved, RFQStatus: RFQStatusInquiring, Closed: true}); err == nil {
		t.Fatalf("expected closed RFQ rejected")
	}
	if err := validateRFQSupplierManageable(model.PurRFQ{DocStatus: docstate.Approved, RFQStatus: RFQStatusAwarded}); err == nil {
		t.Fatalf("expected awarded RFQ rejected")
	}
	if err := validateRFQSupplierManageable(model.PurRFQ{DocStatus: docstate.Approved, RFQStatus: RFQStatusEvaluating, AwardStatus: docstate.Pending}); err == nil {
		t.Fatalf("expected award-pending RFQ rejected")
	}
}
