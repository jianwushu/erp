package service

import (
	"testing"

	salapi "base-admin/modules/sal/api"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestCoreSalCalculations(t *testing.T) {
	// 1. 商机加权预测
	wAmt, wAmtTax := CalcOpportunityWeighted(decimal.NewFromInt(10000), decimal.NewFromInt(11300), salapi.DefaultStageWinProb(salapi.OppStageNegotiation))
	if !wAmt.Equal(decimal.NewFromInt(7500)) || !wAmtTax.Equal(decimal.NewFromInt(8475)) {
		t.Fatalf("unexpected weighted amounts: %s / %s", wAmt, wAmtTax)
	}

	// 2. 成本取价回退链（avg 缺失 → bom_rollup → price_list → latest_pur → standard → missing）
	cost, src, missing := ResolveItemCostWithFallback(salapi.CostBasisAvg, CostLookupBundle{
		PurPriceList: decimal.NewFromFloat(88.5),
		RefPurPrice:  decimal.NewFromFloat(90),
	})
	if missing || src != salapi.CostBasisPriceList || !cost.Equal(decimal.NewFromFloat(88.5)) {
		t.Fatalf("expected price_list fallback 88.5, got %s (%s, missing=%v)", cost, src, missing)
	}
	_, srcMissing, isMissing := ResolveItemCostWithFallback(salapi.CostBasisAvg, CostLookupBundle{})
	if !isMissing || srcMissing != "missing" {
		t.Fatalf("expected missing cost, got %s (%v)", srcMissing, isMissing)
	}

	// 3. 客户信用评估
	cr := EvaluateCredit(uuid.New(), "测试客户", "block", decimal.NewFromInt(50000), decimal.NewFromInt(40000), decimal.Zero, decimal.NewFromInt(15000))
	if !cr.Exceeded || !cr.ExceededAmount.Equal(decimal.NewFromInt(5000)) {
		t.Fatalf("expected credit exceeded by 5000, got exceeded=%v amt=%s", cr.Exceeded, cr.ExceededAmount)
	}
}
