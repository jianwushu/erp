package engine

import (
	"fmt"
	"sort"
	"strings"

	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/httpx"

	"github.com/google/uuid"
)

// 6 类 DAG 节点类型常量。
const (
	NodeStart            = "start"
	NodeApproval         = "approval"
	NodeExclusiveGateway = "exclusive_gateway"
	NodeParallelGateway  = "parallel_gateway"
	NodeCC               = "cc"
	NodeEnd              = "end"
)

// V2 扩展审批人类型常量（V1 常量定义在 definition.go 中）。
const (
	ApproverMultiDeptLeader = "multi_dept_leader"
	ApproverFormField       = "form_field"
	ApproverCustomResolver  = "custom_resolver"
)

// V2 扩展审批模式常量。
const (
	ModePercent    = "percent"    // 比例会签
	ModeSequential = "sequential" // 依次审批
)

// V2 扩展空审批人策略常量。
const (
	EmptyAssignAdmin = "assign_admin" // 转交系统管理员
)

// LinearNodesToGraph 将 V1 线性节点数组自动转换为 V2 DAG 图结构，并保留条件分支语义。
func LinearNodesToGraph(nodes []model.NodeConfig) model.WorkflowGraph {
	graphNodes := make([]model.GraphNode, 0, len(nodes)*2+2)
	graphEdges := make([]model.GraphEdge, 0, len(nodes)*3+2)

	graphNodes = append(graphNodes, model.GraphNode{
		ID:   "start",
		Type: NodeStart,
		Name: "发起",
		X:    80,
		Y:    200,
	})

	type pendingEdge struct {
		from       string
		label      string
		priority   int
		isDefault  bool
		conditions []model.ConditionRule
	}

	pending := []pendingEdge{{from: "start"}}
	edgeSeq := 0
	addEdge := func(pe pendingEdge, to string) {
		edgeSeq++
		graphEdges = append(graphEdges, model.GraphEdge{
			ID:         fmt.Sprintf("edge_%d", edgeSeq),
			From:       pe.from,
			To:         to,
			Label:      pe.label,
			Priority:   pe.priority,
			IsDefault:  pe.isDefault,
			Conditions: pe.conditions,
		})
	}

	x := 260.0
	for i, n := range nodes {
		nodeID := strings.TrimSpace(n.Key)
		if nodeID == "" {
			nodeID = fmt.Sprintf("node_%d", i+1)
		}
		mode := n.ApproveMode
		if mode == "" {
			mode = ModeAny
		}
		emptyStrategy := n.EmptyStrategy
		if emptyStrategy == "" {
			emptyStrategy = EmptyAutoPass
		}

		appNode := model.GraphNode{
			ID:            nodeID,
			Type:          NodeApproval,
			Name:          n.Name,
			X:             x,
			Y:             200,
			ApproverType:  n.ApproverType,
			ApproverIDs:   n.ApproverIDs,
			ApproveMode:   mode,
			EmptyStrategy: emptyStrategy,
		}

		if len(n.Conditions) > 0 {
			gwID := "gw_" + nodeID
			graphNodes = append(graphNodes, model.GraphNode{
				ID:   gwID,
				Type: NodeExclusiveGateway,
				Name: n.Name + "条件",
				X:    x,
				Y:    200,
			})
			for _, pe := range pending {
				addEdge(pe, gwID)
			}
			x += 180
			appNode.X = x
			appNode.Y = 120
			graphNodes = append(graphNodes, appNode)

			addEdge(pendingEdge{
				from:       gwID,
				label:      "满足条件",
				priority:   1,
				conditions: n.Conditions,
			}, appNode.ID)

			pending = []pendingEdge{
				{from: appNode.ID},
				{from: gwID, label: "跳过", priority: 2, isDefault: true},
			}
		} else {
			graphNodes = append(graphNodes, appNode)
			for _, pe := range pending {
				addEdge(pe, appNode.ID)
			}
			pending = []pendingEdge{{from: appNode.ID}}
		}
		x += 200
	}

	graphNodes = append(graphNodes, model.GraphNode{
		ID:   "end",
		Type: NodeEnd,
		Name: "结束",
		X:    x,
		Y:    200,
	})
	for _, pe := range pending {
		addEdge(pe, "end")
	}

	return model.WorkflowGraph{
		Nodes: graphNodes,
		Edges: graphEdges,
	}
}

// ValidateAndNormalizeGraph 校验并补齐 V2 DAG 图结构默认值。
func ValidateAndNormalizeGraph(g model.WorkflowGraph) (model.WorkflowGraph, error) {
	if len(g.Nodes) == 0 {
		return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_nodes_required")
	}

	nodeMap := make(map[string]model.GraphNode, len(g.Nodes))
	outNodes := make([]model.GraphNode, len(g.Nodes))
	var startID string
	startCount := 0
	endIDs := make([]string, 0, 2)

	for i, n := range g.Nodes {
		n.ID = strings.TrimSpace(n.ID)
		if n.ID == "" {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_node_id_required", i+1)
		}
		if _, exists := nodeMap[n.ID]; exists {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.duplicate_node_key", n.ID)
		}

		n.Type = strings.TrimSpace(n.Type)
		n.Name = strings.TrimSpace(n.Name)

		switch n.Type {
		case NodeStart:
			if n.Name == "" {
				n.Name = "发起"
			}
			startCount++
			startID = n.ID
		case NodeEnd:
			if n.Name == "" {
				n.Name = "结束"
			}
			endIDs = append(endIDs, n.ID)
		case NodeApproval:
			if n.Name == "" {
				return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.node_name_required", i+1)
			}
			if err := validateApproverConfig(&n); err != nil {
				return model.WorkflowGraph{}, err
			}
			if n.ApproveMode == "" {
				n.ApproveMode = ModeAny
			}
			switch n.ApproveMode {
			case ModeAny, ModeAll, ModeSequential:
			case ModePercent:
				if n.ApprovePercent < 1 || n.ApprovePercent > 100 {
					return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.invalid_approve_percent", n.Name)
				}
			default:
				return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.invalid_approve_mode", n.Name)
			}
			if n.EmptyStrategy == "" {
				n.EmptyStrategy = EmptyAutoPass
			}
			switch n.EmptyStrategy {
			case EmptyAutoPass, EmptyReject, EmptyAssignAdmin:
			default:
				return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.invalid_empty_strategy", n.Name)
			}
		case NodeCC:
			if n.Name == "" {
				n.Name = "抄送"
			}
			if n.ApproverType == "" {
				n.ApproverType = ApproverUser
			}
			if err := validateApproverConfig(&n); err != nil {
				return model.WorkflowGraph{}, err
			}
		case NodeExclusiveGateway:
			if n.Name == "" {
				n.Name = "条件分支"
			}
		case NodeParallelGateway:
			if n.Name == "" {
				n.Name = "并行网关"
			}
		default:
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.invalid_node_type", n.ID)
		}

		nodeMap[n.ID] = n
		outNodes[i] = n
	}

	if startCount != 1 {
		return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_start_invalid")
	}
	if len(endIDs) == 0 {
		return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_end_required")
	}

	// 校验边
	outEdges := make([]model.GraphEdge, len(g.Edges))
	seenEdgeIDs := make(map[string]bool, len(g.Edges))
	inDegree := make(map[string]int, len(outNodes))
	adj := make(map[string][]string, len(outNodes))
	revAdj := make(map[string][]string, len(outNodes))
	inCount := make(map[string]int, len(outNodes))
	outCount := make(map[string]int, len(outNodes))

	for i, e := range g.Edges {
		e.ID = strings.TrimSpace(e.ID)
		if e.ID == "" {
			e.ID = fmt.Sprintf("edge_%d", i+1)
		}
		if seenEdgeIDs[e.ID] {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.duplicate_edge_id", e.ID)
		}
		seenEdgeIDs[e.ID] = true

		e.From = strings.TrimSpace(e.From)
		e.To = strings.TrimSpace(e.To)
		if _, ok := nodeMap[e.From]; !ok {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.invalid_edge_ref", e.ID)
		}
		if _, ok := nodeMap[e.To]; !ok {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.invalid_edge_ref", e.ID)
		}
		if e.From == e.To {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_has_cycle")
		}
		if err := validateEdgeConditions(e); err != nil {
			return model.WorkflowGraph{}, err
		}

		adj[e.From] = append(adj[e.From], e.To)
		revAdj[e.To] = append(revAdj[e.To], e.From)
		inDegree[e.To]++
		inCount[e.To]++
		outCount[e.From]++
		outEdges[i] = e
	}

	// 起止节点出入度校验
	if inCount[startID] > 0 || outCount[startID] == 0 {
		return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_start_invalid")
	}
	for _, endID := range endIDs {
		if inCount[endID] == 0 || outCount[endID] > 0 {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_end_invalid", endID)
		}
	}
	for _, n := range outNodes {
		if n.Type == NodeExclusiveGateway && outCount[n.ID] == 0 {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_gateway_edges_required", n.Name)
		}
		if n.Type == NodeParallelGateway && (inCount[n.ID] == 0 || outCount[n.ID] == 0) {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_gateway_edges_required", n.Name)
		}
	}

	// Kahn 拓扑排序防环
	queue := make([]string, 0, len(outNodes))
	for _, n := range outNodes {
		if inDegree[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	visitedCount := 0
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		visitedCount++
		for _, nxt := range adj[cur] {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				queue = append(queue, nxt)
			}
		}
	}
	if visitedCount != len(outNodes) {
		return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_has_cycle")
	}

	// 可达性检查：从 start 出发必须能到达全部节点
	reachableFromStart := bfsReachable(adj, []string{startID})
	for _, n := range outNodes {
		if !reachableFromStart[n.ID] {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_unreachable_node", n.Name)
		}
	}

	// 逆向可达性检查：全部节点必须能到达至少一个 end 节点（无死胡同）
	canReachEnd := bfsReachable(revAdj, endIDs)
	for _, n := range outNodes {
		if !canReachEnd[n.ID] {
			return model.WorkflowGraph{}, httpx.BadRequestKey("workflow.graph_dead_end_node", n.Name)
		}
	}

	return model.WorkflowGraph{
		Nodes: outNodes,
		Edges: outEdges,
	}, nil
}

func validateApproverConfig(n *model.GraphNode) error {
	switch n.ApproverType {
	case ApproverUser, ApproverRole:
		if len(n.ApproverIDs) == 0 {
			return httpx.BadRequestKey("workflow.node_approvers_required", n.Name)
		}
		for _, idStr := range n.ApproverIDs {
			if _, err := uuid.Parse(strings.TrimSpace(idStr)); err != nil {
				return httpx.BadRequestKey("workflow.invalid_approver_id", n.Name)
			}
		}
	case ApproverDeptLeader:
		for _, idStr := range n.ApproverIDs {
			if strings.TrimSpace(idStr) == "" {
				continue
			}
			if _, err := uuid.Parse(strings.TrimSpace(idStr)); err != nil {
				return httpx.BadRequestKey("workflow.invalid_approver_id", n.Name)
			}
		}
	case ApproverMultiDeptLeader:
		if n.LeaderLevel <= 0 {
			n.LeaderLevel = 1
		}
		if n.LeaderLevel > 10 {
			n.LeaderLevel = 10
		}
		for _, idStr := range n.ApproverIDs {
			if strings.TrimSpace(idStr) == "" {
				continue
			}
			if _, err := uuid.Parse(strings.TrimSpace(idStr)); err != nil {
				return httpx.BadRequestKey("workflow.invalid_approver_id", n.Name)
			}
		}
	case ApproverFormField:
		n.ApproverField = strings.TrimSpace(n.ApproverField)
		if n.ApproverField == "" {
			return httpx.BadRequestKey("workflow.node_approver_field_required", n.Name)
		}
	case ApproverCustomResolver:
		n.ResolverKey = strings.TrimSpace(n.ResolverKey)
		if n.ResolverKey == "" {
			return httpx.BadRequestKey("workflow.node_resolver_key_required", n.Name)
		}
	default:
		return httpx.BadRequestKey("workflow.invalid_approver_type", n.Name)
	}
	return nil
}

func validateEdgeConditions(e model.GraphEdge) error {
	for _, r := range e.Conditions {
		if err := validateRule(e.ID, r); err != nil {
			return err
		}
	}
	if e.ConditionGroup != nil {
		if err := validateConditionGroup(e.ID, *e.ConditionGroup); err != nil {
			return err
		}
	}
	return nil
}

func validateConditionGroup(owner string, g model.ConditionGroup) error {
	logic := strings.ToLower(strings.TrimSpace(g.Logic))
	if logic != "" && logic != "and" && logic != "or" {
		return httpx.BadRequestKey("workflow.invalid_condition", owner)
	}
	for _, r := range g.Rules {
		if err := validateRule(owner, r); err != nil {
			return err
		}
	}
	for _, sub := range g.Groups {
		if err := validateConditionGroup(owner, sub); err != nil {
			return err
		}
	}
	return nil
}

func validateRule(owner string, r model.ConditionRule) error {
	if strings.TrimSpace(r.Field) == "" || !validOperators[r.Operator] {
		return httpx.BadRequestKey("workflow.invalid_condition", owner)
	}
	return nil
}

func bfsReachable(adj map[string][]string, seeds []string) map[string]bool {
	visited := make(map[string]bool, len(seeds))
	queue := make([]string, 0, len(seeds))
	for _, s := range seeds {
		if !visited[s] {
			visited[s] = true
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range adj[cur] {
			if !visited[nxt] {
				visited[nxt] = true
				queue = append(queue, nxt)
			}
		}
	}
	return visited
}

// MatchExclusiveEdge 为排他网关按 priority 升序选择首条命中的出边；无命中则走 isDefault 边。
func MatchExclusiveEdge(g model.WorkflowGraph, gatewayID string, formData map[string]any) (*model.GraphEdge, error) {
	outgoing := OutgoingEdges(g, gatewayID)
	if len(outgoing) == 0 {
		return nil, httpx.BadRequestKey("workflow.no_matching_branch", gatewayID)
	}

	var candidates []model.GraphEdge
	var defaultEdge *model.GraphEdge
	for i := range outgoing {
		e := outgoing[i]
		if e.IsDefault {
			if defaultEdge == nil {
				cp := e
				defaultEdge = &cp
			}
			continue
		}
		candidates = append(candidates, e)
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})

	for i := range candidates {
		e := candidates[i]
		if EvalConditionGroup(e.ConditionGroup, e.Conditions, formData) {
			cp := e
			return &cp, nil
		}
	}
	if defaultEdge != nil {
		return defaultEdge, nil
	}
	return nil, httpx.BadRequestKey("workflow.no_matching_branch", gatewayID)
}

// FindNode 按 ID 查找节点。
func FindNode(g model.WorkflowGraph, nodeID string) (*model.GraphNode, bool) {
	for i := range g.Nodes {
		if g.Nodes[i].ID == nodeID {
			cp := g.Nodes[i]
			return &cp, true
		}
	}
	return nil, false
}

// FindStartNode 查找图中唯一的 start 节点。
func FindStartNode(g model.WorkflowGraph) (*model.GraphNode, bool) {
	for i := range g.Nodes {
		if g.Nodes[i].Type == NodeStart {
			cp := g.Nodes[i]
			return &cp, true
		}
	}
	return nil, false
}

// IncomingEdges 返回指向 nodeID 的所有入边。
func IncomingEdges(g model.WorkflowGraph, nodeID string) []model.GraphEdge {
	var out []model.GraphEdge
	for _, e := range g.Edges {
		if e.To == nodeID {
			out = append(out, e)
		}
	}
	return out
}

// OutgoingEdges 返回从 nodeID 出发的所有出边。
func OutgoingEdges(g model.WorkflowGraph, nodeID string) []model.GraphEdge {
	var out []model.GraphEdge
	for _, e := range g.Edges {
		if e.From == nodeID {
			out = append(out, e)
		}
	}
	return out
}

// CanReach 判断图中 fromID 是否存在有向路径到达 toID（包含 fromID == toID）。
func CanReach(g model.WorkflowGraph, fromID, toID string) bool {
	if fromID == toID {
		return true
	}
	visited := map[string]bool{fromID: true}
	queue := []string{fromID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range g.Edges {
			if e.From != cur {
				continue
			}
			if e.To == toID {
				return true
			}
			if !visited[e.To] {
				visited[e.To] = true
				queue = append(queue, e.To)
			}
		}
	}
	return false
}
