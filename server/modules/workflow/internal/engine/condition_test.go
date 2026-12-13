package engine

import (
	"encoding/json"
	"testing"

	"base-admin/modules/workflow/model"
)

func TestEvalConditions(t *testing.T) {
	form := map[string]any{
		"days":     5,
		"amount":   "1200.5",
		"type":     "annual",
		"reason":   "Family vacation trip",
		"urgent":   true,
		"archived": false,
		"tags":     []any{"vip", "urgent"},
	}

	cases := []struct {
		name  string
		rules []model.ConditionRule
		want  bool
	}{
		{"empty rules always pass", nil, true},
		{"numeric gt true", []model.ConditionRule{{Field: "days", Operator: "gt", Value: 3}}, true},
		{"numeric gt false", []model.ConditionRule{{Field: "days", Operator: "gt", Value: 5}}, false},
		{"numeric gte true", []model.ConditionRule{{Field: "days", Operator: "gte", Value: 5}}, true},
		{"string number lt", []model.ConditionRule{{Field: "amount", Operator: "lt", Value: 2000}}, true},
		{"eq string", []model.ConditionRule{{Field: "type", Operator: "eq", Value: "annual"}}, true},
		{"ne string", []model.ConditionRule{{Field: "type", Operator: "ne", Value: "sick"}}, true},
		{"eq bool literal", []model.ConditionRule{{Field: "urgent", Operator: "eq", Value: true}}, true},
		{"eq bool string", []model.ConditionRule{{Field: "urgent", Operator: "eq", Value: "true"}}, true},
		{"ne bool", []model.ConditionRule{{Field: "archived", Operator: "ne", Value: true}}, true},
		{"in csv", []model.ConditionRule{{Field: "type", Operator: "in", Value: "annual,sick"}}, true},
		{"in slice", []model.ConditionRule{{Field: "type", Operator: "in", Value: []any{"sick", "personal"}}}, false},
		{"contains case insensitive", []model.ConditionRule{{Field: "reason", Operator: "contains", Value: "vacation"}}, true},
		{"contains array", []model.ConditionRule{{Field: "tags", Operator: "contains", Value: "vip"}}, true},
		{"multiple AND rules pass", []model.ConditionRule{
			{Field: "days", Operator: "gte", Value: 3},
			{Field: "type", Operator: "eq", Value: "annual"},
		}, true},
		{"multiple AND rules fail", []model.ConditionRule{
			{Field: "days", Operator: "gte", Value: 3},
			{Field: "type", Operator: "eq", Value: "sick"},
		}, false},
		{"missing field", []model.ConditionRule{{Field: "missing", Operator: "eq", Value: "x"}}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := EvalConditions(tc.rules, form); got != tc.want {
				t.Errorf("EvalConditions(%+v) = %v, want %v", tc.rules, got, tc.want)
			}
		})
	}
}

func TestEvalConditionGroupNested(t *testing.T) {
	form := map[string]any{
		"amount": 50000,
		"region": "CN",
		"urgent": true,
	}

	// (amount >= 100000) OR (region == "CN" AND urgent == true) -> true
	g := &model.ConditionGroup{
		Logic: "or",
		Rules: []model.ConditionRule{
			{Field: "amount", Operator: "gte", Value: 100000},
		},
		Groups: []model.ConditionGroup{
			{
				Logic: "and",
				Rules: []model.ConditionRule{
					{Field: "region", Operator: "eq", Value: "CN"},
					{Field: "urgent", Operator: "eq", Value: true},
				},
			},
		},
	}
	if !EvalConditionGroup(g, nil, form) {
		t.Fatal("expected nested OR/AND group to evaluate true")
	}

	// Same group with urgent=false -> false
	form["urgent"] = false
	if EvalConditionGroup(g, nil, form) {
		t.Fatal("expected nested OR/AND group to evaluate false")
	}
}

func TestConditionRuleUnmarshalOpAlias(t *testing.T) {
	var r1, r2 model.ConditionRule
	if err := json.Unmarshal([]byte(`{"field":"amount","op":"gte","value":100}`), &r1); err != nil {
		t.Fatal(err)
	}
	if r1.Operator != "gte" {
		t.Fatalf("expected op alias to map to Operator=gte, got %q", r1.Operator)
	}
	if err := json.Unmarshal([]byte(`{"field":"amount","operator":"lt","value":50}`), &r2); err != nil {
		t.Fatal(err)
	}
	if r2.Operator != "lt" {
		t.Fatalf("expected operator=lt, got %q", r2.Operator)
	}
}

func TestValidateAndNormalizeNodes(t *testing.T) {
	if _, err := ValidateAndNormalizeNodes(nil); err == nil {
		t.Fatal("expected error for empty nodes")
	}

	nodes, err := ValidateAndNormalizeNodes([]model.NodeConfig{
		{
			Name:         "部门主管",
			ApproverType: ApproverDeptLeader,
		},
		{
			Name:         "财务复核",
			ApproverType: ApproverUser,
			ApproverIDs:  []string{"00000000-0000-7000-8000-000000000001"},
			ApproveMode:  ModeAll,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if nodes[0].Key != "node_1" || nodes[0].ApproveMode != ModeAny || nodes[0].EmptyStrategy != EmptyAutoPass {
		t.Fatalf("unexpected normalized node[0]: %+v", nodes[0])
	}
	if nodes[1].Key != "node_2" || nodes[1].ApproveMode != ModeAll {
		t.Fatalf("unexpected normalized node[1]: %+v", nodes[1])
	}
}
