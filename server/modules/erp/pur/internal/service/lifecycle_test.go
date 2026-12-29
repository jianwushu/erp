package service

import (
	"testing"

	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestAllLinesFromAwardedRFQ(t *testing.T) {
	quoteID := uuid.New()
	rfqID := uuid.New()
	lineID := uuid.New()
	quote := map[uuid.UUID]rfqSourceQuote{
		quoteID: {ID: quoteID, RFQID: &rfqID},
	}
	rfq := map[uuid.UUID]rfqSourceAward{
		rfqID: {ID: rfqID, DocStatus: docstate.Approved, RFQStatus: RFQStatusAwarded},
	}
	quoteLine := map[uuid.UUID]rfqSourceQuoteLine{
		lineID: {
			ID:           lineID,
			QuoteID:      quoteID,
			Qty:          decimal.NewFromInt(10),
			WinQty:       decimal.NewFromInt(8),
			PriceWithTax: decimal.NewFromInt(113),
			IsWinner:     true,
		},
	}
	validLine := orderRfqSourceLine{
		SrcType:      billtype.PurQuote,
		SrcID:        &quoteID,
		SrcLineID:    &lineID,
		Qty:          decimal.NewFromInt(8),
		PriceWithTax: decimal.NewFromInt(113),
	}

	if !allLinesFromAwardedRFQ([]orderRfqSourceLine{validLine}, quote, rfq, quoteLine) {
		t.Fatalf("expected valid awarded quote line to simplify approval")
	}

	// 单价偏离中标价 → 走常规审批
	priceChanged := validLine
	priceChanged.PriceWithTax = decimal.NewFromInt(120)
	if allLinesFromAwardedRFQ([]orderRfqSourceLine{priceChanged}, quote, rfq, quoteLine) {
		t.Fatalf("expected price deviation to fall back to normal approval")
	}

	// 数量超过中标量 → 走常规审批
	qtyOver := validLine
	qtyOver.Qty = decimal.NewFromInt(9)
	if allLinesFromAwardedRFQ([]orderRfqSourceLine{qtyOver}, quote, rfq, quoteLine) {
		t.Fatalf("expected qty over awarded qty to fall back to normal approval")
	}

	// win_qty 未填时以报价数量为上限
	quoteLineNoWin := map[uuid.UUID]rfqSourceQuoteLine{
		lineID: {ID: lineID, QuoteID: quoteID, Qty: decimal.NewFromInt(10), PriceWithTax: decimal.NewFromInt(113), IsWinner: true},
	}
	qtyTen := validLine
	qtyTen.Qty = decimal.NewFromInt(10)
	if !allLinesFromAwardedRFQ([]orderRfqSourceLine{qtyTen}, quote, rfq, quoteLineNoWin) {
		t.Fatalf("expected qty <= quote qty to simplify when win_qty is empty")
	}
	qtyEleven := validLine
	qtyEleven.Qty = decimal.NewFromInt(11)
	if allLinesFromAwardedRFQ([]orderRfqSourceLine{qtyEleven}, quote, rfq, quoteLineNoWin) {
		t.Fatalf("expected qty > quote qty to fall back when win_qty is empty")
	}

	// 询价单未定标 / 未审核 → 走常规审批
	for _, st := range []rfqSourceAward{
		{ID: rfqID, DocStatus: docstate.Approved, RFQStatus: "evaluating"},
		{ID: rfqID, DocStatus: docstate.Pending, RFQStatus: RFQStatusAwarded},
	} {
		if allLinesFromAwardedRFQ([]orderRfqSourceLine{validLine}, quote, map[uuid.UUID]rfqSourceAward{rfqID: st}, quoteLine) {
			t.Fatalf("expected rfq state %+v to fall back to normal approval", st)
		}
	}

	// 非中标行 → 走常规审批
	notWinner := map[uuid.UUID]rfqSourceQuoteLine{
		lineID: {ID: lineID, QuoteID: quoteID, WinQty: decimal.NewFromInt(8), PriceWithTax: decimal.NewFromInt(113), IsWinner: false},
	}
	if allLinesFromAwardedRFQ([]orderRfqSourceLine{validLine}, quote, rfq, notWinner) {
		t.Fatalf("expected non-winner quote line to fall back to normal approval")
	}

	// 混合来源（存在非报价行）→ 走常规审批
	manualLine := orderRfqSourceLine{SrcType: billtype.PurRequisition, Qty: decimal.NewFromInt(1), PriceWithTax: decimal.NewFromInt(113)}
	if allLinesFromAwardedRFQ([]orderRfqSourceLine{validLine, manualLine}, quote, rfq, quoteLine) {
		t.Fatalf("expected mixed source lines to fall back to normal approval")
	}

	// 空行 → false
	if allLinesFromAwardedRFQ(nil, quote, rfq, quoteLine) {
		t.Fatalf("expected empty lines to fall back to normal approval")
	}
}

func TestEvaluateOrderPRBudget(t *testing.T) {
	prID := uuid.New()
	prLineID := uuid.New()
	rfqID := uuid.New()
	rfqItemID := uuid.New()
	quoteID := uuid.New()
	quoteLineID := uuid.New()

	prs := map[uuid.UUID]prSourceHead{
		prID: {ID: prID, DocStatus: docstate.Approved, Closed: false, EstAmountWithTax: decimal.NewFromInt(100000)},
	}
	prLines := map[uuid.UUID]prSourceLine{
		prLineID: {ID: prLineID, RequisitionID: prID, Qty: decimal.NewFromInt(100), Closed: false},
	}
	rfqs := map[uuid.UUID]rfqSourceAward{
		rfqID: {ID: rfqID, DocStatus: docstate.Approved, RFQStatus: RFQStatusAwarded},
	}
	rfqItems := map[uuid.UUID]prSourceRFQItem{
		rfqItemID: {ID: rfqItemID, RFQID: rfqID, SrcType: billtype.PurRequisition, SrcID: &prID, SrcLineID: &prLineID},
	}
	quotes := map[uuid.UUID]rfqSourceQuote{
		quoteID: {ID: quoteID, RFQID: &rfqID},
	}
	quoteLines := map[uuid.UUID]prSourceQuoteLine{
		quoteLineID: {ID: quoteLineID, QuoteID: quoteID, RFQItemID: &rfqItemID, IsWinner: true},
	}

	directLine := orderRfqSourceLine{
		SrcType:      billtype.PurRequisition,
		SrcID:        &prID,
		SrcLineID:    &prLineID,
		Qty:          decimal.NewFromInt(100),
		PriceWithTax: decimal.NewFromInt(1000),
	}
	rfqQuoteLine := orderRfqSourceLine{
		SrcType:      billtype.PurQuote,
		SrcID:        &quoteID,
		SrcLineID:    &quoteLineID,
		Qty:          decimal.NewFromInt(120), // 数量增多但单价降低，总金额未超
		PriceWithTax: decimal.NewFromInt(800),
	}

	// 1. 申请直推，未超预算
	ev := evaluateOrderPRBudget(decimal.NewFromInt(100000), []orderRfqSourceLine{directLine}, prs, prLines, nil, nil, nil, nil, decimal.Zero, nil)
	if !ev.FromApprovedPR || !ev.ExceedPct.IsZero() || !ev.AmountDiff.IsZero() || ev.QtyExceeded {
		t.Fatalf("expected direct PR order within budget, got %+v", ev)
	}

	// 2. 申请 -> 询价定标 -> 订单：数量增多但总金额未超预算，ExceedPct 仍为 0，QtyExceeded 为 true
	ev = evaluateOrderPRBudget(decimal.NewFromInt(96000), []orderRfqSourceLine{rfqQuoteLine}, prs, prLines, quotes, rfqs, quoteLines, rfqItems, decimal.Zero, nil)
	if !ev.FromApprovedPR || !ev.ExceedPct.IsZero() || !ev.AmountDiff.Equal(decimal.NewFromInt(-4000)) || !ev.QtyExceeded {
		t.Fatalf("expected RFQ-from-PR order with lower total amount to pass budget check, got %+v", ev)
	}

	// 3. 含运费或涨价导致超出 5%
	ev = evaluateOrderPRBudget(decimal.NewFromInt(105000), []orderRfqSourceLine{directLine}, prs, prLines, nil, nil, nil, nil, decimal.Zero, nil)
	if !ev.FromApprovedPR || !ev.AmountDiff.Equal(decimal.NewFromInt(5000)) || !ev.ExceedPct.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("expected 5%% budget exceed, got %+v", ev)
	}

	// 4. 一申请拆多单：其他订单已占用 60,000，本单 50,000，剩余预算 40,000，超出 25%
	ev = evaluateOrderPRBudget(decimal.NewFromInt(50000), []orderRfqSourceLine{directLine}, prs, prLines, nil, nil, nil, nil, decimal.NewFromInt(60000), nil)
	if !ev.FromApprovedPR || !ev.BudgetRemain.Equal(decimal.NewFromInt(40000)) || !ev.AmountDiff.Equal(decimal.NewFromInt(10000)) || !ev.ExceedPct.Equal(decimal.NewFromInt(25)) {
		t.Fatalf("expected split order budget exceed 25%%, got %+v", ev)
	}

	// 5. 0 元申请（未填预估价），订单 10,000 → ExceedPct 为大数 999999，防止被容差误放行
	zeroPR := map[uuid.UUID]prSourceHead{
		prID: {ID: prID, DocStatus: docstate.Approved, Closed: false, EstAmountWithTax: decimal.Zero},
	}
	ev = evaluateOrderPRBudget(decimal.NewFromInt(10000), []orderRfqSourceLine{directLine}, zeroPR, prLines, nil, nil, nil, nil, decimal.Zero, nil)
	if !ev.FromApprovedPR || !ev.ExceedPct.Equal(prZeroBudgetExceedPct) {
		t.Fatalf("expected zero-budget PR with positive order to yield max exceed pct, got %+v", ev)
	}

	// 6. 无申请手工询价单下推的订单（rfq_item 无 src_type=pur_requisition）→ FromApprovedPR=false
	manualRFQItems := map[uuid.UUID]prSourceRFQItem{
		rfqItemID: {ID: rfqItemID, RFQID: rfqID, SrcType: ""},
	}
	ev = evaluateOrderPRBudget(decimal.NewFromInt(60000), []orderRfqSourceLine{rfqQuoteLine}, prs, prLines, quotes, rfqs, quoteLines, manualRFQItems, decimal.Zero, nil)
	if ev.FromApprovedPR {
		t.Fatalf("expected manual RFQ without PR to have FromApprovedPR=false, got %+v", ev)
	}

	// 7. 混合手工行或源申请未审核/已关闭 → FromApprovedPR=false
	manualLine := orderRfqSourceLine{SrcType: "", Qty: decimal.NewFromInt(1), PriceWithTax: decimal.NewFromInt(100)}
	ev = evaluateOrderPRBudget(decimal.NewFromInt(50000), []orderRfqSourceLine{directLine, manualLine}, prs, prLines, nil, nil, nil, nil, decimal.Zero, nil)
	if ev.FromApprovedPR {
		t.Fatalf("expected mixed manual line to have FromApprovedPR=false, got %+v", ev)
	}
	closedPR := map[uuid.UUID]prSourceHead{
		prID: {ID: prID, DocStatus: docstate.Approved, Closed: true, EstAmountWithTax: decimal.NewFromInt(100000)},
	}
	ev = evaluateOrderPRBudget(decimal.NewFromInt(50000), []orderRfqSourceLine{directLine}, closedPR, prLines, nil, nil, nil, nil, decimal.Zero, nil)
	if ev.FromApprovedPR {
		t.Fatalf("expected closed PR to have FromApprovedPR=false, got %+v", ev)
	}
}

func TestCalcAdjustedPRLineQty(t *testing.T) {
	// 1. 采购申请 1000，对应已审核 PO 1000（未入库，PR.executed_qty=1000），PO 减量到 900（delta=-100）→ 应允许
	newQty, expExec, ok := calcAdjustedPRLineQty(decimal.NewFromInt(1000), decimal.NewFromInt(1000), decimal.NewFromInt(-100))
	if !ok || !newQty.Equal(decimal.NewFromInt(900)) || !expExec.Equal(decimal.NewFromInt(900)) {
		t.Fatalf("expected decrease 1000->900 to succeed, got newQty=%s expExec=%s ok=%v", newQty, expExec, ok)
	}

	// 2. 取消整行（delta=-1000）→ newQty=0, expExec=0, ok=true
	newQty, expExec, ok = calcAdjustedPRLineQty(decimal.NewFromInt(1000), decimal.NewFromInt(1000), decimal.NewFromInt(-1000))
	if !ok || !newQty.IsZero() || !expExec.IsZero() {
		t.Fatalf("expected cancel 1000->0 to succeed, got newQty=%s expExec=%s ok=%v", newQty, expExec, ok)
	}

	// 3. 增量变更（delta=+200）→ newQty=1200, expExec=1200, ok=true
	newQty, expExec, ok = calcAdjustedPRLineQty(decimal.NewFromInt(1000), decimal.NewFromInt(1000), decimal.NewFromInt(200))
	if !ok || !newQty.Equal(decimal.NewFromInt(1200)) || !expExec.Equal(decimal.NewFromInt(1200)) {
		t.Fatalf("expected increase 1000->1200 to succeed, got newQty=%s expExec=%s ok=%v", newQty, expExec, ok)
	}

	// 4. 异常超额占用场景（历史 executed > qty），减量后仍不足 → 拒绝
	_, _, ok = calcAdjustedPRLineQty(decimal.NewFromInt(1000), decimal.NewFromInt(1100), decimal.NewFromInt(-100))
	if ok {
		t.Fatalf("expected over-executed PR line to fail check")
	}
}
