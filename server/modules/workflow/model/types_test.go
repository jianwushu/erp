package model

import "testing"

func TestWorkflowGraphLegacyJSONCompat(t *testing.T) {
	rawGraph := `{
		"nodes": [
			{"id": "start", "type": "start", "name": "发起采购订单", "x": 80, "y": 160},
			{"id": "cond_amt", "type": "condition", "name": "金额分流", "x": 260, "y": 160},
			{"id": "n_mgr", "type": "approve", "name": "采购经理审批", "x": 460, "y": 80, "approveMode": "any", "assigneeType": "user", "assigneeIds": ["00000099-0000-7000-8000-000100020003"]}
		],
		"edges": [
			{"id": "e1", "source": "start", "target": "cond_amt"},
			{"id": "e2", "source": "cond_amt", "target": "n_mgr", "label": "<= 50000", "condition": {"field": "totalAmountWithTax", "op": "lte", "value": 50000}}
		]
	}`

	var g WorkflowGraph
	if err := g.Scan(rawGraph); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(g.Nodes) != 3 || g.Nodes[1].Type != "exclusive_gateway" || g.Nodes[2].Type != "approval" {
		t.Fatalf("unexpected normalized node types: %+v", g.Nodes)
	}
	if g.Nodes[2].ApproverType != "user" || len(g.Nodes[2].ApproverIDs) != 1 {
		t.Fatalf("expected assigneeType/Ids mapped to ApproverType/IDs, got %+v", g.Nodes[2])
	}
	if len(g.Edges) != 2 || g.Edges[1].From != "cond_amt" || g.Edges[1].To != "n_mgr" {
		t.Fatalf("expected source/target mapped to From/To, got %+v", g.Edges)
	}
	if len(g.Edges[1].Conditions) != 1 || g.Edges[1].Conditions[0].Operator != "lte" {
		t.Fatalf("expected singular condition mapped to Conditions, got %+v", g.Edges[1].Conditions)
	}

	var s WorkflowSettings
	if err := s.Scan(`{"allowWithdraw":true}`); err != nil {
		t.Fatalf("Settings.Scan failed: %v", err)
	}
	if !s.AllowWithdrawAfterFirstApprove {
		t.Fatal("expected legacy allowWithdraw to populate AllowWithdrawAfterFirstApprove")
	}
}
