package engine

import (
	"encoding/json"
	"testing"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
)

func TestDecimalFormulaAndRecompute(t *testing.T) {
	p2 := 2
	schema := []wfapi.FormField{
		{
			Key: "items", Label: "采购明细", Type: "subtable", MinRows: 1, MaxRows: 50,
			Columns: []wfapi.SubTableColumn{
				{Key: "qty", Label: "数量", Type: "number", Precision: &p2},
				{Key: "unitPrice", Label: "单价", Type: "money", Precision: &p2},
				{Key: "subtotal", Label: "小计", Type: "money", Readonly: true, Formula: "qty * unitPrice", Precision: &p2},
			},
		},
		{Key: "totalAmount", Label: "总金额", Type: "money", Readonly: true, SumFrom: "items.subtotal", Precision: &p2},
	}

	// 经典浮点坑：0.1 * 3 + 0.2 * 3 = 0.90，用 float64 会产生 0.8999999999999999
	data := map[string]any{
		"items": []any{
			map[string]any{"qty": "3", "unitPrice": "0.10", "subtotal": "9999"}, // 故意伪造前端小计
			map[string]any{"qty": "3", "unitPrice": "0.20"},
		},
		"totalAmount": "1.00", // 故意伪造前端总金额
	}

	out, err := RecomputeFormData(schema, data)
	if err != nil {
		t.Fatalf("RecomputeFormData error: %v", err)
	}
	gotTotal, ok := out["totalAmount"].(json.Number)
	if !ok || gotTotal.String() != "0.90" {
		t.Fatalf("expected totalAmount 0.90, got %#v", out["totalAmount"])
	}
	rows := out["items"].([]map[string]any)
	if rows[0]["subtotal"].(json.Number).String() != "0.30" {
		t.Fatalf("expected row[0].subtotal 0.30, got %#v", rows[0]["subtotal"])
	}
}

func TestConditionEvalDecimalPrecision(t *testing.T) {
	g := &model.ConditionGroup{
		Logic: "and",
		Rules: []model.ConditionRule{
			{Field: "totalAmount", Operator: "gte", Value: 50000},
			{Field: "category", Operator: "in", Value: []string{"it", "office"}},
		},
	}
	if !EvalConditionGroup(g, map[string]any{"totalAmount": "50000.00", "category": "it"}) {
		t.Fatal("expected condition to match")
	}
	if EvalConditionGroup(g, map[string]any{"totalAmount": "49999.99", "category": "it"}) {
		t.Fatal("expected condition not to match")
	}
}

func TestTreePredictAndValidate(t *testing.T) {
	p2 := 2
	form := []wfapi.FormField{
		{Key: "totalAmount", Label: "总金额", Type: "money", Precision: &p2},
		{Key: "remainingLeave", Label: "剩余年假", Type: "metric", Preload: &wfapi.PreloadBinding{Key: "hr.annual_leave"}},
	}
	root := &model.FlowNode{
		ID: "start", Type: wfapi.NodeStart, Name: "发起",
		Next: &model.FlowNode{
			ID: "cond_1", Type: wfapi.NodeCondition, Name: "金额分流",
			Branches: []model.FlowBranch{
				{
					ID: "br_high", Name: "≥5万", Priority: 1,
					Condition: &model.ConditionGroup{
						Logic: "and",
						Rules: []model.ConditionRule{{Field: "totalAmount", Operator: "gte", Value: 50000}},
					},
					Next: &model.FlowNode{
						ID: "fin_approve", Type: wfapi.NodeApprove, Name: "财务总监审批",
						PresetKey: "fin.budget_check",
						Approver:  &model.ApproverConfig{Type: wfapi.ApproverRole, RoleCodes: []string{"finance_director"}},
						MultiMode: wfapi.ModeAny,
					},
				},
				{
					ID: "br_default", Name: "默认", IsDefault: true,
					Next: &model.FlowNode{
						ID: "mgr_approve", Type: wfapi.NodeApprove, Name: "部门主管审批",
						Approver:  &model.ApproverConfig{Type: wfapi.ApproverDeptLeader, LeaderLevel: 1},
						MultiMode: wfapi.ModeAny,
					},
				},
			},
			Next: &model.FlowNode{
				ID: "cc_1", Type: wfapi.NodeCC, Name: "抄送行政",
				Approver: &model.ApproverConfig{Type: wfapi.ApproverDeptLeader, LeaderLevel: 1},
			},
		},
	}

	cat := &ValidationCatalog{
		Presets:     map[string]bool{"fin.budget_check": true},
		DataLoaders: map[string]bool{"hr.annual_leave": true},
	}
	issues := ValidateDefinition(root, form, cat)
	if len(issues) != 0 {
		t.Fatalf("expected 0 validation issues, got %+v", issues)
	}

	stepsHigh := PredictPath(root, map[string]any{"totalAmount": "60000"})
	if len(stepsHigh) != 3 || stepsHigh[1].NodeID != "fin_approve" || stepsHigh[2].NodeID != "cc_1" {
		t.Fatalf("unexpected high path: %+v", stepsHigh)
	}

	stepsLow := PredictPath(root, map[string]any{"totalAmount": "1000"})
	if len(stepsLow) != 3 || stepsLow[1].NodeID != "mgr_approve" || stepsLow[2].NodeID != "cc_1" {
		t.Fatalf("unexpected low path: %+v", stepsLow)
	}
}
