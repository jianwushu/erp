package service

import (
	"context"
	"testing"

	"base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/bill/internal/types"
	"base-admin/modules/erp/bill/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type stubTraceSource struct {
	summaries map[uuid.UUID]*api.DocSummary
	errs      map[uuid.UUID]error
}

func (s *stubTraceSource) LockLines(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]api.SourceLineInfo, error) {
	return nil, nil
}
func (s *stubTraceSource) Writeback(_ context.Context, _ []api.WritebackItem) error {
	return nil
}
func (s *stubTraceSource) Summary(_ context.Context, billID uuid.UUID) (*api.DocSummary, error) {
	if err, ok := s.errs[billID]; ok {
		return nil, err
	}
	return s.summaries[billID], nil
}

func TestRegisterAndGetUnlinkHooks(t *testing.T) {
	svc := New()
	svc.RegisterUnlinkHook("", func(context.Context, uuid.UUID, []api.LinkInput) error { return nil })
	svc.RegisterUnlinkHook(billtype.PurRequisition, nil)
	if len(svc.getUnlinkHooks(billtype.PurRequisition)) != 0 {
		t.Fatal("expected empty hooks for ignored registrations")
	}

	order := make([]int, 0, 2)
	svc.RegisterUnlinkHook(billtype.PurRequisition, func(context.Context, uuid.UUID, []api.LinkInput) error {
		order = append(order, 1)
		return nil
	})
	svc.RegisterUnlinkHook(billtype.PurRequisition, func(context.Context, uuid.UUID, []api.LinkInput) error {
		order = append(order, 2)
		return nil
	})
	hooks := svc.getUnlinkHooks(billtype.PurRequisition)
	if len(hooks) != 2 {
		t.Fatalf("expected 2 hooks, got %d", len(hooks))
	}
	for _, h := range hooks {
		if err := h(context.Background(), uuid.New(), nil); err != nil {
			t.Fatalf("unexpected hook error: %v", err)
		}
	}
	if len(order) != 2 || order[0] != 1 || order[1] != 2 {
		t.Fatalf("unexpected hook call order: %v", order)
	}
}

func TestLoadActiveSummaryFiltersDeletedAndVoided(t *testing.T) {
	svc := New()
	deletedID := uuid.New()
	notFoundID := uuid.New()
	voidedID := uuid.New()
	activeID := uuid.New()

	svc.RegisterSource(billtype.PurOrder, &stubTraceSource{
		summaries: map[uuid.UUID]*api.DocSummary{
			voidedID: {BillType: billtype.PurOrder, BillID: voidedID.String(), BillNo: "PO-VOID", DocStatus: docstate.Voided},
			activeID: {BillType: billtype.PurOrder, BillID: activeID.String(), BillNo: "PO-001", DocStatus: docstate.Draft},
		},
		errs: map[uuid.UUID]error{
			notFoundID: gorm.ErrRecordNotFound,
		},
	})

	cache := make(map[string]*api.DocSummary)
	if sum, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, deletedID, cache); active || sum != nil {
		t.Fatalf("expected soft-deleted doc inactive, got active=%v sum=%+v", active, sum)
	}
	if sum, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, notFoundID, cache); active || sum != nil {
		t.Fatalf("expected ErrRecordNotFound doc inactive, got active=%v sum=%+v", active, sum)
	}
	if _, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, voidedID, cache); active {
		t.Fatal("expected voided doc inactive")
	}
	sum, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, activeID, cache)
	if !active || sum == nil || sum.BillNo != "PO-001" {
		t.Fatalf("expected active doc PO-001, got active=%v sum=%+v", active, sum)
	}
	// Cached hit must keep deleted inactive
	if _, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, deletedID, cache); active {
		t.Fatal("expected cached deleted doc inactive")
	}
}

func TestPruneRedundantTraceEdges(t *testing.T) {
	edges := []api.TraceEdge{
		{From: "pur_requisition:pr1", To: "pur_rfq:rfq1", RuleCode: "pur_pr_to_rfq", CountQty: false},
		{From: "pur_rfq:rfq1", To: "pur_quote:pq1", RuleCode: "pur_rfq_to_quote", CountQty: false},
		{From: "pur_quote:pq1", To: "pur_order:po1", RuleCode: "pur_quote_to_po", CountQty: false},
		// 经询价→报价生成的订单，其反写捷径边应被隐藏
		{From: "pur_requisition:pr1", To: "pur_order:po1", RuleCode: "pur_req_to_po", CountQty: true},
		// 直接下推生成的订单（无中间询报价链路），直连边应保留
		{From: "pur_requisition:pr2", To: "pur_order:po2", RuleCode: "pur_req_to_po", CountQty: true},
	}

	got := pruneRedundantTraceEdges(edges)
	if len(got) != 4 {
		t.Fatalf("expected 4 edges after pruning, got %d: %+v", len(got), got)
	}
	for _, e := range got {
		if e.From == "pur_requisition:pr1" && e.To == "pur_order:po1" {
			t.Fatalf("expected redundant shortcut pr1->po1 to be pruned")
		}
	}
	foundDirect := false
	for _, e := range got {
		if e.From == "pur_requisition:pr2" && e.To == "pur_order:po2" && e.RuleCode == "pur_req_to_po" {
			foundDirect = true
		}
	}
	if !foundDirect {
		t.Fatalf("expected direct pr2->po2 edge to be preserved")
	}
}

func TestValidateLinkQty(t *testing.T) {
	if err := validateLinkQty(api.LinkInput{Qty: decimal.Zero, TraceOnly: true}); err != nil {
		t.Fatalf("expected TraceOnly with zero qty to be valid, got %v", err)
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.NewFromInt(5), TraceOnly: true}); err != nil {
		t.Fatalf("expected TraceOnly with positive qty to be valid, got %v", err)
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.NewFromInt(-1), TraceOnly: true}); err == nil {
		t.Fatal("expected TraceOnly with negative qty to fail")
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.Zero, TraceOnly: false}); err == nil {
		t.Fatal("expected counted link with zero qty to fail")
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.NewFromInt(1), TraceOnly: false}); err != nil {
		t.Fatalf("expected counted link with positive qty to be valid, got %v", err)
	}
}

func TestValidateLinkSourceMatch(t *testing.T) {
	srcID := uuid.New()
	otherSrcID := uuid.New()
	itemA := uuid.New()
	itemC := uuid.New()
	unitPCS := uuid.New()
	unitBOX := uuid.New()

	info := api.SourceLineInfo{
		SrcID:  srcID,
		LineID: uuid.New(),
		LineNo: 1,
		ItemID: itemA,
		UnitID: unitPCS,
	}

	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID, ItemID: itemA, UnitID: unitPCS}, info, "PO-001"); err != nil {
		t.Fatalf("expected matching source/item/unit to pass, got %v", err)
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID}, info, "PO-001"); err != nil {
		t.Fatalf("expected header-only link (nil item/unit) to pass, got %v", err)
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: otherSrcID, ItemID: itemA, UnitID: unitPCS}, info, "PO-001"); err == nil {
		t.Fatal("expected mismatched srcId to fail")
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID, ItemID: itemC, UnitID: unitPCS}, info, "PO-001"); err == nil {
		t.Fatal("expected mismatched itemId (A -> C) to fail")
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID, ItemID: itemA, UnitID: unitBOX}, info, "PO-001"); err == nil {
		t.Fatal("expected mismatched unitId (PCS -> BOX) to fail")
	}
}

type stubDetailProvider struct {
	detail *api.TraceDetail
}

func (s *stubDetailProvider) TraceDetail(_ context.Context, _ uuid.UUID, _ int) (*api.TraceDetail, error) {
	if s.detail == nil {
		return nil, nil
	}
	cp := *s.detail
	cp.Lines = append([]api.TraceDetailLine(nil), s.detail.Lines...)
	return &cp, nil
}

func TestTraceDetailMaskingAndFallback(t *testing.T) {
	svc := New()
	poID := uuid.New()
	prID := uuid.New()
	amt := "1200.00"
	lineAmt := "600.00"

	svc.RegisterDetailProvider(billtype.PurOrder, &stubDetailProvider{
		detail: &api.TraceDetail{
			BillType:      billtype.PurOrder,
			BillID:        poID.String(),
			BillNo:        "PO-001",
			AmountWithTax: &amt,
			AmountPerm:    mask.PermPurPrice,
			LineCount:     1,
			Lines: []api.TraceDetailLine{
				{LineNo: 1, ItemCode: "M01", ItemName: "电阻", Qty: "10", UnitName: "个", Amount: &lineAmt},
			},
		},
	})
	svc.RegisterSource(billtype.PurRequisition, &stubTraceSource{
		summaries: map[uuid.UUID]*api.DocSummary{
			prID: {BillType: billtype.PurRequisition, BillID: prID.String(), BillNo: "PR-001", AmountWithTax: "500.00", TotalQty: "5"},
		},
	})

	// 无价格权限用户：金额被脱敏清空，物料/数量仍保留
	noPermCtx := authz.IntoCtx(context.Background(), &authz.Scope{Permissions: map[string]struct{}{}})
	d, err := svc.TraceDetail(noPermCtx, billtype.PurOrder, poID, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !d.AmountMasked || d.AmountWithTax != nil || d.Lines[0].Amount != nil {
		t.Fatalf("expected pur_price to be masked, got %+v", d)
	}
	if d.Lines[0].ItemName != "电阻" || d.Lines[0].Qty != "10" {
		t.Fatalf("expected non-sensitive item fields preserved, got %+v", d.Lines[0])
	}

	// 有采购价格权限：金额正常返回
	withPermCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		Permissions: map[string]struct{}{mask.PermPurPrice: {}},
	})
	d2, err := svc.TraceDetail(withPermCtx, billtype.PurOrder, poID, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d2.AmountMasked || d2.AmountWithTax == nil || *d2.AmountWithTax != "1200.00" || d2.Lines[0].Amount == nil {
		t.Fatalf("expected pur_price visible with perm, got %+v", d2)
	}

	// 未注册 DetailProvider 时回退到 SourceProvider.Summary
	d3, err := svc.TraceDetail(noPermCtx, billtype.PurRequisition, prID, 5)
	if err != nil {
		t.Fatalf("unexpected fallback error: %v", err)
	}
	if d3.BillNo != "PR-001" || !d3.AmountMasked || d3.AmountWithTax != nil {
		t.Fatalf("expected fallback with pur_est_price masked, got %+v", d3)
	}
}

func TestValidateConvertRuleSource(t *testing.T) {
	// 无独立配置规则（如 C 类固定 1 对 1 流转）仍必须校验源单已审核底线
	if err := validateConvertRuleSource(nil, docstate.Draft, "PO-001"); err == nil {
		t.Fatal("expected nil rule with draft source to fail baseline approved check")
	}
	if err := validateConvertRuleSource(nil, docstate.Approved, "PO-001"); err != nil {
		t.Fatalf("expected nil rule with approved source to pass, got %v", err)
	}
	disabled := &model.BillConvertRule{RuleCode: "pur_po_to_receipt", Name: "采购订单转采购入库", Enabled: false, RequireSrcApproved: true}
	if err := validateConvertRuleSource(disabled, docstate.Approved, "PO-001"); err == nil {
		t.Fatal("expected disabled rule to fail")
	}
	strict := &model.BillConvertRule{RuleCode: "pur_po_to_receipt", Name: "采购订单转采购入库", Enabled: true, RequireSrcApproved: true}
	for _, st := range []string{docstate.Draft, docstate.Pending, docstate.Rejected, docstate.Voided} {
		if err := validateConvertRuleSource(strict, st, "PO-001"); err == nil {
			t.Fatalf("expected unapproved status %q to fail", st)
		}
	}
	if err := validateConvertRuleSource(strict, docstate.Approved, "PO-001"); err != nil {
		t.Fatalf("expected approved status to pass, got %v", err)
	}
}

func TestValidateConvertRuleUpsertWhitelist(t *testing.T) {
	falseVal := false
	trueVal := true

	// 1. 禁止关闭源单已审底线
	if err := validateConvertRuleUpsert(&types.UpsertConvertRuleReq{
		RuleCode:           "pur_po_to_receipt",
		SrcType:            billtype.PurOrder,
		TgtType:            billtype.PurReceipt,
		Enabled:            true,
		RequireSrcApproved: &falseVal,
	}); err == nil {
		t.Fatal("expected RequireSrcApproved=false to fail")
	}

	// 2. 禁止维护被精简的非白名单规则（如退货/完工/询报价）
	if err := validateConvertRuleUpsert(&types.UpsertConvertRuleReq{
		RuleCode:           "pur_receipt_to_return",
		SrcType:            billtype.PurReceipt,
		TgtType:            billtype.PurReturn,
		Enabled:            true,
		RequireSrcApproved: &trueVal,
	}); err == nil {
		t.Fatal("expected non-core C-class rule to fail upsert")
	}

	// 3. 禁止关闭必需主链路
	if err := validateConvertRuleUpsert(&types.UpsertConvertRuleReq{
		RuleCode:           "sal_order_to_outbound",
		SrcType:            billtype.SalOrder,
		TgtType:            billtype.SalOutbound,
		Enabled:            false,
		RequireSrcApproved: &trueVal,
	}); err == nil {
		t.Fatal("expected disabling mandatory rule sal_order_to_outbound to fail")
	}

	// 4. 禁止配置后台自动合单或分单策略
	if err := validateConvertRuleUpsert(&types.UpsertConvertRuleReq{
		RuleCode:           "pur_po_to_receipt",
		SrcType:            billtype.PurOrder,
		TgtType:            billtype.PurReceipt,
		Enabled:            true,
		MergePolicy:        "by_partner",
		RequireSrcApproved: &trueVal,
	}); err == nil {
		t.Fatal("expected merge_policy != none to fail")
	}

	// 5. 合法更新采购入库容差与停用采购直推入库路线
	if err := validateConvertRuleUpsert(&types.UpsertConvertRuleReq{
		RuleCode:           "pur_po_to_receipt",
		SrcType:            billtype.PurOrder,
		TgtType:            billtype.PurReceipt,
		Enabled:            false,
		MergePolicy:        "none",
		SplitPolicy:        "none",
		OverTolerance:      decimal.NewFromInt(5),
		RequireSrcApproved: &trueVal,
	}); err != nil {
		t.Fatalf("expected valid pur_po_to_receipt update to pass, got %v", err)
	}
}

func TestValidateConvertRulesForLinksAndBuiltinRules(t *testing.T) {
	svc := New()
	poDraftID := uuid.New()
	poApprovedID := uuid.New()
	missingID := uuid.New()
	svc.RegisterSource(billtype.PurOrder, &stubTraceSource{
		summaries: map[uuid.UUID]*api.DocSummary{
			poDraftID:    {BillType: billtype.PurOrder, BillID: poDraftID.String(), BillNo: "PO-DRAFT", DocStatus: docstate.Draft},
			poApprovedID: {BillType: billtype.PurOrder, BillID: poApprovedID.String(), BillNo: "PO-OK", DocStatus: docstate.Approved},
		},
	})

	rk := ruleLookupKey{ruleCode: "pur_po_to_receipt", srcType: billtype.PurOrder, tgtType: billtype.PurReceipt}
	ruleCache := map[ruleLookupKey]*model.BillConvertRule{
		rk: {RuleCode: "pur_po_to_receipt", Name: "采购订单转采购入库", SrcType: billtype.PurOrder, TgtType: billtype.PurReceipt, Enabled: true, RequireSrcApproved: true},
	}

	if err := svc.validateConvertRulesForLinks(context.Background(), billtype.PurReceipt, []api.LinkInput{
		{SrcType: billtype.PurOrder, SrcID: poApprovedID, RuleCode: "pur_po_to_receipt"},
	}, ruleCache); err != nil {
		t.Fatalf("expected approved source link to pass, got %v", err)
	}

	if err := svc.validateConvertRulesForLinks(context.Background(), billtype.PurReceipt, []api.LinkInput{
		{SrcType: billtype.PurOrder, SrcID: poDraftID, RuleCode: "pur_po_to_receipt"},
	}, ruleCache); err == nil {
		t.Fatal("expected draft source link to fail when RequireSrcApproved=true")
	}

	if err := svc.validateConvertRulesForLinks(context.Background(), billtype.PurReceipt, []api.LinkInput{
		{SrcType: billtype.PurOrder, SrcID: missingID, RuleCode: "pur_po_to_receipt"},
	}, ruleCache); err == nil {
		t.Fatal("expected missing source link to fail when RequireSrcApproved=true")
	}

	ruleCache[rk].Enabled = false
	if err := svc.validateConvertRulesForLinks(context.Background(), billtype.PurReceipt, []api.LinkInput{
		{SrcType: billtype.PurOrder, SrcID: poApprovedID, RuleCode: "pur_po_to_receipt"},
	}, ruleCache); err == nil {
		t.Fatal("expected disabled rule to block link")
	}

	// 校验预置转换规则：仅保留 4 条采购流程管控规则、无重复编码、源/目标单据类型合法且均强制 RequireSrcApproved=true
	rules := BuiltinConvertRules()
	if len(rules) != 4 {
		t.Fatalf("expected 4 core builtin convert rules, got %d", len(rules))
	}
	seen := make(map[string]struct{})
	for _, r := range rules {
		if r.RuleCode == "" || r.Name == "" || !r.RequireSrcApproved || r.MergePolicy != "none" || r.SplitPolicy != "none" {
			t.Fatalf("invalid builtin convert rule: %+v", r)
		}
		if _, dup := seen[r.RuleCode]; dup {
			t.Fatalf("duplicate builtin convert rule code: %s", r.RuleCode)
		}
		seen[r.RuleCode] = struct{}{}
		if !billtype.IsValid(r.SrcType) || !billtype.IsValid(r.TgtType) {
			t.Fatalf("invalid bill type in builtin convert rule %s: %s -> %s", r.RuleCode, r.SrcType, r.TgtType)
		}
		if _, ok := coreConvertRuleCaps[r.RuleCode]; !ok {
			t.Fatalf("builtin convert rule %s missing in coreConvertRuleCaps", r.RuleCode)
		}
	}
}

func TestNormalizeCoreConvertRuleAndToleranceScope(t *testing.T) {
	// 非白名单历史规则（含已精简的固定主链路与跨部门规则）必须被忽略
	for _, nonCore := range []string{"pur_receipt_to_return", "mfg_order_to_pick", "sal_order_to_outbound", "sal_order_to_mfg"} {
		if got := normalizeCoreConvertRule(&model.BillConvertRule{
			RuleCode:           nonCore,
			Enabled:            false,
			OverTolerance:      decimal.NewFromInt(10),
			RequireSrcApproved: false,
		}); got != nil {
			t.Fatalf("expected non-core rule %s to be ignored, got %+v", nonCore, got)
		}
	}

	// 白名单采购规则强制收敛底线：源单已审、merge/split=none、请购转采订容差=0
	norm := normalizeCoreConvertRule(&model.BillConvertRule{
		RuleCode:           "pur_req_to_po",
		Enabled:            false,
		MergePolicy:        "by_partner",
		SplitPolicy:        "by_supplier",
		OverTolerance:      decimal.NewFromInt(8),
		RequireSrcApproved: false,
	})
	if norm == nil || norm.Enabled || !norm.RequireSrcApproved || norm.MergePolicy != "none" || norm.SplitPolicy != "none" || !norm.OverTolerance.IsZero() {
		t.Fatalf("unexpected normalized core rule: %+v", norm)
	}

	// 仅收料/入库 3 条采购链路允许配置或继承超收容差；退货与非容差链路恒为 false/0
	if !allowsPushTolerance("pur_po_to_receipt", billtype.PurOrder, billtype.PurReceipt) ||
		!allowsPushTolerance("", billtype.PurOrder, billtype.PurReceive) ||
		!allowsPushTolerance("pur_receive_to_receipt", billtype.PurReceive, billtype.PurReceipt) {
		t.Fatal("expected receiving rules to allow tolerance")
	}
	for _, tc := range []struct {
		code string
		src  string
		tgt  string
	}{
		{"pur_receipt_to_return", billtype.PurReceipt, billtype.PurReturn},
		{"sal_outbound_to_return", billtype.SalOutbound, billtype.SalReturn},
		{"pur_req_to_po", billtype.PurRequisition, billtype.PurOrder},
		{"sal_order_to_outbound", billtype.SalOrder, billtype.SalOutbound},
		{"mfg_order_to_pick", billtype.MfgOrder, billtype.MfgPick},
		{"", billtype.PurReceipt, billtype.PurReturn},
	} {
		if allowsPushTolerance(tc.code, tc.src, tc.tgt) {
			t.Fatalf("expected %s (%s->%s) to disallow push tolerance", tc.code, tc.src, tc.tgt)
		}
	}

	svc := New()
	if tol := svc.ResolvePushTolerance(context.Background(), "pur_receipt_to_return", billtype.PurReceipt, billtype.PurReturn); !tol.IsZero() {
		t.Fatalf("expected zero tolerance for pur_receipt_to_return, got %s", tol.String())
	}
}
