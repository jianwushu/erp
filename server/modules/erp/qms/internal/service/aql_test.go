package service

import (
	"testing"

	"base-admin/modules/erp/qms/internal/types"
	"base-admin/modules/erp/qms/model"
)

func TestCalculateAQLPlan(t *testing.T) {
	plan, err := CalculateAQLPlan(types.AQLCalcReq{
		LotQty:          500,
		InspectionLevel: "GII",
		AqlValue:        "1.0",
		Strictness:      "NORMAL",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.EffectiveLetter != "H" || plan.SampleSize != 50 || plan.AcQty != 1 || plan.ReQty != 2 {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	exempt, err := CalculateAQLPlan(types.AQLCalcReq{
		LotQty:          100,
		InspectionLevel: "GII",
		AqlValue:        "1.0",
		Strictness:      "EXEMPT",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exempt.SampleSize != 0 || exempt.Strictness != "EXEMPT" {
		t.Fatalf("unexpected exempt plan: %+v", exempt)
	}
}

func TestEvaluateSwitchingTransition(t *testing.T) {
	rule := &model.QmsIqcRule{
		CurrentStage:         "NORMAL",
		ExemptEnabled:        "Y",
		ExemptThreshold:      10,
		TightenedRejectLimit: 5,
		RecentResults:        []string{},
	}

	// 2 failures within 5 lots -> TIGHTENED
	EvaluateSwitchingTransition(rule, "FAIL")
	if rule.CurrentStage != "NORMAL" {
		t.Fatalf("expected NORMAL after 1 fail, got %s", rule.CurrentStage)
	}
	EvaluateSwitchingTransition(rule, "FAIL")
	if rule.CurrentStage != "TIGHTENED" {
		t.Fatalf("expected TIGHTENED after 2 fails in 5, got %s", rule.CurrentStage)
	}

	// 5 consecutive passes in TIGHTENED -> NORMAL
	for i := 0; i < 5; i++ {
		EvaluateSwitchingTransition(rule, "PASS")
	}
	if rule.CurrentStage != "NORMAL" {
		t.Fatalf("expected NORMAL after 5 consecutive passes in TIGHTENED, got %s", rule.CurrentStage)
	}
}
