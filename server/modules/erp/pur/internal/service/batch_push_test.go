package service

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"testing"

	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestSumBatchSourceQtyAndMergeLinks(t *testing.T) {
	src1, line1 := uuid.New(), uuid.New()
	src2, line2 := uuid.New(), uuid.New()
	tgtLine, itemID, unitID := uuid.New(), uuid.New(), uuid.New()

	// N:1 合并行：2 条源行汇总数量并生成 2 条指向同一 tgtLineID 的 bill_link
	sources := []purtypes.BatchPushSourceAlloc{
		{SrcID: src1, SrcLineID: line1, Qty: decimal.NewFromInt(100)},
		{SrcID: src2, SrcLineID: line2, Qty: decimal.NewFromInt(60)},
	}
	gotQty, err := sumBatchSourceQty(sources)
	if err != nil {
		t.Fatalf("expected valid sources, got %v", err)
	}
	if !gotQty.Equal(decimal.NewFromInt(160)) {
		t.Fatalf("expected total qty 160, got %s", gotQty.String())
	}

	links := mergeBatchSourcesLinks(billtype.PurRequisition, "pur_req_to_po", tgtLine, itemID, unitID, sources)
	if len(links) != 2 {
		t.Fatalf("expected 2 bill_link inputs for N:1 merged line, got %d", len(links))
	}
	if links[0].TgtLineID != tgtLine || links[1].TgtLineID != tgtLine {
		t.Fatal("expected all merged links to point to the same tgtLineID")
	}
	if !links[0].Qty.Equal(decimal.NewFromInt(100)) || !links[1].Qty.Equal(decimal.NewFromInt(60)) {
		t.Fatalf("expected link quantities 100 and 60, got %s and %s", links[0].Qty, links[1].Qty)
	}

	// 反向：同一明细行内重复来源行必须拦截
	if _, err := sumBatchSourceQty([]purtypes.BatchPushSourceAlloc{
		{SrcID: src1, SrcLineID: line1, Qty: decimal.NewFromInt(50)},
		{SrcID: src1, SrcLineID: line1, Qty: decimal.NewFromInt(50)},
	}); err == nil {
		t.Fatal("expected duplicate srcLineID to fail")
	}

	// 反向：非正数量必须拦截
	if _, err := sumBatchSourceQty([]purtypes.BatchPushSourceAlloc{
		{SrcID: src1, SrcLineID: line1, Qty: decimal.Zero},
	}); err == nil {
		t.Fatal("expected zero qty to fail")
	}
}
