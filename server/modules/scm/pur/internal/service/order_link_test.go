package service

import (
	"testing"

	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestBuildOrderBillLinks(t *testing.T) {
	prID := uuid.New()
	prLineID := uuid.New()
	prClosedLineID := uuid.New()
	quoteID := uuid.New()
	quoteLineID := uuid.New()

	items := []model.PurOrderItem{
		{
			ID:        uuid.New(),
			SrcType:   billtype.PurRequisition,
			SrcID:     &prID,
			SrcLineID: &prLineID,
			Qty:       decimal.NewFromInt(10),
		},
		{
			ID:        uuid.New(),
			SrcType:   billtype.PurRequisition,
			SrcID:     &prID,
			SrcLineID: &prClosedLineID,
			Qty:       decimal.NewFromInt(5),
			Closed:    true,
		},
		{
			ID:        uuid.New(),
			SrcType:   billtype.PurQuote,
			SrcID:     &quoteID,
			SrcLineID: &quoteLineID,
			Qty:       decimal.NewFromInt(8),
		},
		{
			ID:      uuid.New(),
			SrcType: "",
			Qty:     decimal.NewFromInt(3),
		},
	}

	// 普通创建/更新：PR 计入数量，Quote 始终 TraceOnly
	links := buildOrderBillLinks(items, false)
	if len(links) != 3 {
		t.Fatalf("expected 3 links, got %d", len(links))
	}
	if links[0].SrcType != billtype.PurRequisition || links[0].TraceOnly || links[0].RuleCode != "pur_req_to_po" {
		t.Fatalf("unexpected first PR link: %+v", links[0])
	}
	if links[1].SrcType != billtype.PurRequisition || links[1].TraceOnly {
		t.Fatalf("expected second PR link counted when keepClosedTraceOnly=false: %+v", links[1])
	}
	if links[2].SrcType != billtype.PurQuote || !links[2].TraceOnly || links[2].RuleCode != "pur_quote_to_po" || !links[2].Qty.Equal(decimal.NewFromInt(8)) {
		t.Fatalf("unexpected Quote link: %+v", links[2])
	}

	// 订单变更生效：已关闭 PR 行降级为 TraceOnly，Quote 行保持 TraceOnly
	changeLinks := buildOrderBillLinks(items, true)
	if len(changeLinks) != 3 {
		t.Fatalf("expected 3 change links, got %d", len(changeLinks))
	}
	if !changeLinks[1].TraceOnly {
		t.Fatalf("expected closed PR line to be TraceOnly in order change: %+v", changeLinks[1])
	}
	if !changeLinks[2].TraceOnly || changeLinks[2].SrcType != billtype.PurQuote {
		t.Fatalf("expected Quote line to remain TraceOnly in order change: %+v", changeLinks[2])
	}
}
