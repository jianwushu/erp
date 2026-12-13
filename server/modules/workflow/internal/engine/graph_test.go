package engine

import (
	"testing"

	"base-admin/modules/workflow/model"
)

func TestLinearNodesToGraph(t *testing.T) {
	nodes := []model.NodeConfig{
		{
			Key:          "dept",
			Name:         "部门主管",
			ApproverType: ApproverDeptLeader,
		},
		{
			Key:          "ceo",
			Name:         "总经理",
			ApproverType: ApproverUser,
			ApproverIDs:  []string{"00000000-0000-7000-8000-000000000001"},
			Conditions:   []model.ConditionRule{{Field: "amount", Operator: "gt", Value: 10000}},
		},
	}

	g := LinearNodesToGraph(nodes)
	normalized, err := ValidateAndNormalizeGraph(g)
	if err != nil {
		t.Fatalf("LinearNodesToGraph produced invalid graph: %v", err)
	}

	// 金额 > 10000 时应命中 ceo 分支
	edge, err := MatchExclusiveEdge(normalized, "gw_ceo", map[string]any{"amount": 20000})
	if err != nil {
		t.Fatalf("MatchExclusiveEdge failed: %v", err)
	}
	if edge.To != "ceo" {
		t.Fatalf("expected branch to ceo, got %s", edge.To)
	}

	// 金额 <= 10000 时应走默认跳过边直达 end
	edge, err = MatchExclusiveEdge(normalized, "gw_ceo", map[string]any{"amount": 5000})
	if err != nil {
		t.Fatalf("MatchExclusiveEdge failed: %v", err)
	}
	if edge.To != "end" {
		t.Fatalf("expected default branch to end, got %s", edge.To)
	}
}

func TestValidateAndNormalizeGraph_ValidParallelAndExclusive(t *testing.T) {
	uid := "00000000-0000-7000-8000-000000000001"
	g := model.WorkflowGraph{
		Nodes: []model.GraphNode{
			{ID: "start", Type: NodeStart, Name: "开始"},
			{ID: "fork", Type: NodeParallelGateway, Name: "并行分叉"},
			{ID: "fin", Type: NodeApproval, Name: "财务", ApproverType: ApproverUser, ApproverIDs: []string{uid}, ApproveMode: ModePercent, ApprovePercent: 60},
			{ID: "legal", Type: NodeApproval, Name: "法务", ApproverType: ApproverFormField, ApproverField: "legalUserId", ApproveMode: ModeSequential},
			{ID: "join", Type: NodeParallelGateway, Name: "并行汇聚"},
			{ID: "cc1", Type: NodeCC, Name: "抄送行政", ApproverType: ApproverCustomResolver, ResolverKey: "admin_cc"},
			{ID: "end", Type: NodeEnd, Name: "结束"},
		},
		Edges: []model.GraphEdge{
			{From: "start", To: "fork"},
			{From: "fork", To: "fin"},
			{From: "fork", To: "legal"},
			{From: "fin", To: "join"},
			{From: "legal", To: "join"},
			{From: "join", To: "cc1"},
			{From: "cc1", To: "end"},
		},
	}

	out, err := ValidateAndNormalizeGraph(g)
	if err != nil {
		t.Fatalf("expected valid graph, got error: %v", err)
	}
	if len(out.Edges) != 7 || out.Edges[0].ID == "" {
		t.Fatalf("expected auto-generated edge IDs, got %+v", out.Edges)
	}
	if !CanReach(out, "fin", "join") || !CanReach(out, "start", "end") || CanReach(out, "end", "start") {
		t.Fatal("CanReach returned unexpected result")
	}
}

func TestValidateAndNormalizeGraph_Errors(t *testing.T) {
	uid := "00000000-0000-7000-8000-000000000001"

	t.Run("cycle detected", func(t *testing.T) {
		g := model.WorkflowGraph{
			Nodes: []model.GraphNode{
				{ID: "start", Type: NodeStart},
				{ID: "a", Type: NodeApproval, Name: "A", ApproverType: ApproverUser, ApproverIDs: []string{uid}},
				{ID: "b", Type: NodeApproval, Name: "B", ApproverType: ApproverUser, ApproverIDs: []string{uid}},
				{ID: "end", Type: NodeEnd},
			},
			Edges: []model.GraphEdge{
				{From: "start", To: "a"},
				{From: "a", To: "b"},
				{From: "b", To: "a"},
				{From: "b", To: "end"},
			},
		}
		if _, err := ValidateAndNormalizeGraph(g); err == nil {
			t.Fatal("expected cycle error")
		}
	})

	t.Run("unreachable node", func(t *testing.T) {
		g := model.WorkflowGraph{
			Nodes: []model.GraphNode{
				{ID: "start", Type: NodeStart},
				{ID: "a", Type: NodeApproval, Name: "A", ApproverType: ApproverUser, ApproverIDs: []string{uid}},
				{ID: "orphan", Type: NodeApproval, Name: "Orphan", ApproverType: ApproverUser, ApproverIDs: []string{uid}},
				{ID: "end", Type: NodeEnd},
			},
			Edges: []model.GraphEdge{
				{From: "start", To: "a"},
				{From: "a", To: "end"},
				{From: "orphan", To: "end"},
			},
		}
		if _, err := ValidateAndNormalizeGraph(g); err == nil {
			t.Fatal("expected unreachable node error")
		}
	})

	t.Run("missing end node", func(t *testing.T) {
		g := model.WorkflowGraph{
			Nodes: []model.GraphNode{
				{ID: "start", Type: NodeStart},
				{ID: "a", Type: NodeApproval, Name: "A", ApproverType: ApproverUser, ApproverIDs: []string{uid}},
			},
			Edges: []model.GraphEdge{
				{From: "start", To: "a"},
			},
		}
		if _, err := ValidateAndNormalizeGraph(g); err == nil {
			t.Fatal("expected missing end error")
		}
	})

	t.Run("invalid percent", func(t *testing.T) {
		g := model.WorkflowGraph{
			Nodes: []model.GraphNode{
				{ID: "start", Type: NodeStart},
				{ID: "a", Type: NodeApproval, Name: "A", ApproverType: ApproverUser, ApproverIDs: []string{uid}, ApproveMode: ModePercent, ApprovePercent: 0},
				{ID: "end", Type: NodeEnd},
			},
			Edges: []model.GraphEdge{
				{From: "start", To: "a"},
				{From: "a", To: "end"},
			},
		}
		if _, err := ValidateAndNormalizeGraph(g); err == nil {
			t.Fatal("expected invalid approvePercent error")
		}
	})
}

func TestMatchExclusiveEdge_PriorityAndDefault(t *testing.T) {
	g := model.WorkflowGraph{
		Nodes: []model.GraphNode{
			{ID: "gw", Type: NodeExclusiveGateway, Name: "金额分流"},
		},
		Edges: []model.GraphEdge{
			{ID: "e_def", From: "gw", To: "small", IsDefault: true, Priority: 99},
			{ID: "e_high", From: "gw", To: "ceo", Priority: 1, Conditions: []model.ConditionRule{{Field: "amount", Operator: "gte", Value: 50000}}},
			{ID: "e_mid", From: "gw", To: "vp", Priority: 2, Conditions: []model.ConditionRule{{Field: "amount", Operator: "gte", Value: 10000}}},
		},
	}

	e, err := MatchExclusiveEdge(g, "gw", map[string]any{"amount": 60000})
	if err != nil || e.To != "ceo" {
		t.Fatalf("expected ceo, got %+v err=%v", e, err)
	}
	e, err = MatchExclusiveEdge(g, "gw", map[string]any{"amount": 20000})
	if err != nil || e.To != "vp" {
		t.Fatalf("expected vp, got %+v err=%v", e, err)
	}
	e, err = MatchExclusiveEdge(g, "gw", map[string]any{"amount": 500})
	if err != nil || e.To != "small" {
		t.Fatalf("expected default small, got %+v err=%v", e, err)
	}
}
