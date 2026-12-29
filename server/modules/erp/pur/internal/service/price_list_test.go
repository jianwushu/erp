package service

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"context"
	"testing"
	"time"

	purapi "base-admin/modules/erp/pur/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestNormalizePriceListScopeAndType(t *testing.T) {
	supID := uuid.New()

	t.Run("empty scope without supplier defaults to general purchase", func(t *testing.T) {
		sc, outSup, pt, err := normalizePriceListScopeAndType("", nil, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sc != PriceScopeGeneral || outSup != nil || pt != PriceTypePurchase {
			t.Fatalf("got (%s, %v, %s), want (%s, nil, %s)", sc, outSup, pt, PriceScopeGeneral, PriceTypePurchase)
		}
	})

	t.Run("empty scope with supplier defaults to supplier", func(t *testing.T) {
		sc, outSup, pt, err := normalizePriceListScopeAndType("", &supID, "outsource")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sc != PriceScopeSupplier || outSup == nil || *outSup != supID || pt != PriceTypeOutsource {
			t.Fatalf("got (%s, %v, %s), want supplier %s outsource", sc, outSup, pt, supID)
		}
	})

	t.Run("general scope rejects bound supplier", func(t *testing.T) {
		if _, _, _, err := normalizePriceListScopeAndType(PriceScopeGeneral, &supID, PriceTypePurchase); err == nil {
			t.Fatal("expected error when binding supplier to general price list")
		}
	})

	t.Run("supplier scope requires supplierId", func(t *testing.T) {
		if _, _, _, err := normalizePriceListScopeAndType(PriceScopeSupplier, nil, PriceTypeVMI); err == nil {
			t.Fatal("expected error when supplier scope has nil supplierId")
		}
	})

	t.Run("invalid scope and priceType fail", func(t *testing.T) {
		if _, _, _, err := normalizePriceListScopeAndType("org", &supID, PriceTypePurchase); err == nil {
			t.Fatal("expected error for invalid scope")
		}
		if _, _, _, err := normalizePriceListScopeAndType(PriceScopeSupplier, &supID, "spot"); err == nil {
			t.Fatal("expected error for invalid priceType")
		}
	})
}

func TestCalcPriceListEffectiveStatus(t *testing.T) {
	today := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	yesterday := today.AddDate(0, 0, -1)
	tomorrow := today.AddDate(0, 0, 1)

	if st := calcPriceListEffectiveStatus(docstate.Draft, false, today, nil, today); st != "" {
		t.Fatalf("draft status got %q, want empty", st)
	}
	if st := calcPriceListEffectiveStatus(docstate.Approved, true, yesterday, &tomorrow, today); st != PriceListEffClosed {
		t.Fatalf("closed approved list got %q, want %q", st, PriceListEffClosed)
	}
	if st := calcPriceListEffectiveStatus(docstate.Approved, false, tomorrow, nil, today); st != PriceListEffPending {
		t.Fatalf("future approved list got %q, want %q", st, PriceListEffPending)
	}
	if st := calcPriceListEffectiveStatus(docstate.Approved, false, yesterday.AddDate(0, 0, -10), &yesterday, today); st != PriceListEffExpired {
		t.Fatalf("expired approved list got %q, want %q", st, PriceListEffExpired)
	}
	if st := calcPriceListEffectiveStatus(docstate.Approved, false, yesterday, &tomorrow, today); st != PriceListEffActive {
		t.Fatalf("active approved list got %q, want %q", st, PriceListEffActive)
	}
	if st := calcPriceListEffectiveStatus(docstate.Approved, false, today, nil, today); st != PriceListEffActive {
		t.Fatalf("open-ended approved list got %q, want %q", st, PriceListEffActive)
	}
}

func TestBuildBestPriceFromHit(t *testing.T) {
	taxIncRes, err := buildBestPriceFromHit(priceListHitRow{
		BillNo:       "PPL-202612-001",
		Scope:        PriceScopeSupplier,
		PriceType:    PriceTypePurchase,
		CurrencyCode: "CNY",
		TaxIncluded:  true,
		Price:        decimal.Zero,
		TaxRate:      decimal.RequireFromString("13"),
		PriceWithTax: decimal.RequireFromString("113"),
		LeadTimeDays: 5,
	}, purapi.PriceSourcePriceList)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !taxIncRes.Price.Equal(decimal.RequireFromString("100")) || !taxIncRes.PriceWithTax.Equal(decimal.RequireFromString("113")) {
		t.Fatalf("tax-included calc mismatch: price=%s pwt=%s", taxIncRes.Price, taxIncRes.PriceWithTax)
	}
	if taxIncRes.PriceSource != purapi.PriceSourcePriceList || taxIncRes.PriceScope != PriceScopeSupplier || taxIncRes.SourceBillNo != "PPL-202612-001" {
		t.Fatalf("unexpected meta: %+v", taxIncRes)
	}

	genRes, err := buildBestPriceFromHit(priceListHitRow{
		BillNo:       "PPL-GEN-001",
		Scope:        PriceScopeGeneral,
		PriceType:    PriceTypeOutsource,
		CurrencyCode: "CNY",
		TaxIncluded:  false,
		Price:        decimal.RequireFromString("200"),
		TaxRate:      decimal.RequireFromString("13"),
		LeadTimeDays: 10,
	}, purapi.PriceSourceGeneralPriceList)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !genRes.PriceWithTax.Equal(decimal.RequireFromString("226")) {
		t.Fatalf("general price-list calc mismatch: price=%s pwt=%s", genRes.Price, genRes.PriceWithTax)
	}
	if genRes.PriceSource != purapi.PriceSourceGeneralPriceList || genRes.PriceScope != PriceScopeGeneral || genRes.PriceType != PriceTypeOutsource {
		t.Fatalf("unexpected general meta: %+v", genRes)
	}
}

func TestAggregatePriceCandidatesWithGeneralQuoteAndRefOnly(t *testing.T) {
	itemID := uuid.New()
	resp := AggregatePriceCandidates([]candidateItemInput{
		{
			ItemID:      itemID,
			ItemCode:    "MAT-001",
			ItemName:    "通用标准件",
			UnitName:    "PCS",
			Qty:         decimal.RequireFromString("10"),
			RefPurPrice: decimal.RequireFromString("95"),
			RefTaxRate:  decimal.RequireFromString("13"),
			GeneralQuote: &generalPriceQuote{
				BillNo:      "PPL-GEN-009",
				TaxIncluded: true,
				InputPrice:  decimal.RequireFromString("113"),
				TaxRate:     decimal.RequireFromString("13"),
			},
			Candidates: nil, // 无供应商专属报价时，不得将 refPurPrice 或通用价目表混充为某供应商候选
		},
	}, defaultWeightPrice, defaultWeightLead, defaultWeightCredit)

	if len(resp.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(resp.Items))
	}
	it := resp.Items[0]
	if len(it.Candidates) != 0 {
		t.Fatalf("expected 0 supplier candidates without supplier quotes, got %d", len(it.Candidates))
	}
	if it.RefPurPrice == nil || !it.RefPurPrice.Equal(decimal.RequireFromString("95")) {
		t.Fatalf("expected RefPurPrice 95 as read-only reference, got %v", it.RefPurPrice)
	}
	if it.GeneralBillNo != "PPL-GEN-009" || it.GeneralPrice == nil || !it.GeneralPrice.Equal(decimal.RequireFromString("100")) {
		t.Fatalf("expected GeneralQuote price=100 from PPL-GEN-009, got bill=%s price=%v", it.GeneralBillNo, it.GeneralPrice)
	}
	if resp.LowestPlan.CoveredLines != 0 || resp.RecommendedPlan.CoveredLines != 0 {
		t.Fatalf("expected 0 covered supplier lines, got lowest=%d rec=%d", resp.LowestPlan.CoveredLines, resp.RecommendedPlan.CoveredLines)
	}
}

func TestPriceListAndChangeMasking(t *testing.T) {
	noPermCtx := context.Background()
	withPermCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		Permissions: map[string]struct{}{
			mask.PermPurPrice: {},
		},
	})

	p100 := decimal.RequireFromString("100")
	p113 := decimal.RequireFromString("113")
	p95 := decimal.RequireFromString("95")

	// 1. BestPriceView 脱敏校验
	maskedBest := &purtypes.BestPriceView{
		Matched:      true,
		PriceSource:  purapi.PriceSourceGeneralPriceList,
		Price:        &p100,
		PriceWithTax: &p113,
		RefPurPrice:  &p95,
	}
	mask.Apply(noPermCtx, maskedBest)
	if maskedBest.Price != nil || maskedBest.PriceWithTax != nil || maskedBest.RefPurPrice != nil {
		t.Fatalf("expected purtypes.BestPriceView prices redacted without pur_price perm: %+v", maskedBest)
	}

	visibleBest := &purtypes.BestPriceView{
		Matched:      true,
		PriceSource:  purapi.PriceSourceGeneralPriceList,
		Price:        &p100,
		PriceWithTax: &p113,
		RefPurPrice:  &p95,
	}
	mask.Apply(withPermCtx, visibleBest)
	if visibleBest.Price == nil || visibleBest.PriceWithTax == nil || visibleBest.RefPurPrice == nil {
		t.Fatalf("expected purtypes.BestPriceView prices preserved with pur_price perm: %+v", visibleBest)
	}

	// 2. PriceChangeDetailResp 脱敏校验
	pc := &purtypes.PriceChangeDetailResp{
		Items: []purtypes.PriceChangeItemView{
			{
				OldPrice:        &p100,
				NewPrice:        &p95,
				OldPriceWithTax: &p113,
				NewPriceWithTax: &p100,
			},
		},
	}
	mask.Apply(noPermCtx, pc)
	if pc.Items[0].OldPrice != nil || pc.Items[0].NewPrice != nil || pc.Items[0].OldPriceWithTax != nil || pc.Items[0].NewPriceWithTax != nil {
		t.Fatalf("expected purtypes.PriceChangeItemView prices redacted without perm: %+v", pc.Items[0])
	}
}

func TestPriceListLineChangeSummaryAndView(t *testing.T) {
	lineID := uuid.New()
	now := time.Now()
	earlier := now.Add(-1 * time.Hour)
	oldLT, newLT := 7, 3
	minQty := decimal.RequireFromString("10")

	recs := []lineChangeRecord{
		{
			LineID:          lineID,
			ChangeID:        uuid.New(),
			ChangeBillNo:    "PPC-202612-001",
			ChangeSeq:       1,
			LineNo:          1,
			ChangeType:      LineChangeModify,
			ApprovedAt:      &earlier,
			CreatedAt:       earlier,
			OldPrice:        decimal.RequireFromString("50"),
			NewPrice:        decimal.RequireFromString("45"),
			OldPriceWithTax: decimal.RequireFromString("56.5"),
			NewPriceWithTax: decimal.RequireFromString("50.85"),
			OldTaxRate:      decimal.RequireFromString("13"),
			NewTaxRate:      decimal.RequireFromString("13"),
			MinQty:          &minQty,
			OldLeadTimeDays: &oldLT,
			NewLeadTimeDays: &newLT,
		},
		{
			LineID:          lineID,
			ChangeID:        uuid.New(),
			ChangeBillNo:    "PPC-202612-002",
			ChangeSeq:       2,
			LineNo:          1,
			ChangeType:      LineChangeCancel,
			ApprovedAt:      &now,
			CreatedAt:       now,
			OldClosed:       false,
			NewClosed:       true,
			MinQty:          &minQty,
			OldLeadTimeDays: &newLT,
			NewLeadTimeDays: &newLT,
		},
	}
	sortLineChanges(recs)

	view := recs[0].toView()
	if view.ChangeBillNo != "PPC-202612-002" || view.ChangeType != LineChangeCancel || !view.NewClosed {
		t.Fatalf("expected newest seq=2 record first, got %+v", view)
	}
	if view.MinQty == nil || !view.MinQty.Equal(minQty) || view.OldLeadTimeDays == nil || *view.OldLeadTimeDays != 3 {
		t.Fatalf("expected price-list line metadata preserved on purtypes.LineChangeItemView, got %+v", view)
	}

	sum := summarizeLineChanges(recs)
	if sum.Status != LineChangeCancel || sum.BillNo != "PPC-202612-002" || sum.Seq != 2 || sum.Count != 2 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}
