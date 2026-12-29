package engine

import (
	"fmt"
	"sort"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
)

// DefaultFlow 返回新建流程时的默认骨架（发起节点 -> 审批节点）。
func DefaultFlow() *model.FlowNode {
	return &model.FlowNode{
		ID:   "start",
		Type: wfapi.NodeStart,
		Name: "发起申请",
		Next: &model.FlowNode{
			ID:   "approve_1",
			Type: wfapi.NodeApprove,
			Name: "直属主管审批",
			Approver: &model.ApproverConfig{
				Type:        wfapi.ApproverDeptLeader,
				LeaderLevel: 1,
			},
			MultiMode:      wfapi.ModeAny,
			EmptyAction:    wfapi.EmptyAssignAdmin,
			RejectStrategy: wfapi.RejectToStart,
		},
	}
}

// NodeIndex 流程树扁平索引，加速查找节点、节点后继与所属容器。
type NodeIndex struct {
	Nodes       map[string]*model.FlowNode
	ParentAfter map[string]*model.FlowNode // 当某个分支链走到 nil 时，汇合后的下一个节点（条件/并行容器的 Next）
	OwnerBranch map[string]*model.FlowNode // 记录节点直接隶属的容器节点（condition 或 parallel）
}

// BuildIndex 构建整棵飞书流程树的索引。
func BuildIndex(root *model.FlowNode) *NodeIndex {
	idx := &NodeIndex{
		Nodes:       make(map[string]*model.FlowNode),
		ParentAfter: make(map[string]*model.FlowNode),
		OwnerBranch: make(map[string]*model.FlowNode),
	}
	idx.walk(root, nil, nil)
	return idx
}

func (idx *NodeIndex) walk(n *model.FlowNode, after *model.FlowNode, owner *model.FlowNode) {
	for cur := n; cur != nil; cur = cur.Next {
		idx.Nodes[cur.ID] = cur
		if cur.Next == nil && after != nil {
			idx.ParentAfter[cur.ID] = after
		}
		if owner != nil {
			idx.OwnerBranch[cur.ID] = owner
		}
		if cur.Type == wfapi.NodeCondition || cur.Type == wfapi.NodeParallel {
			// 并行子分支末尾必须先汇合（由 tryJoinParallel 推进 cur.Next），不可将 cur.Next 透传给子分支内嵌条件节点的 ParentAfter，否则汇合前后会重复执行两次。
			var joinNext *model.FlowNode
			if cur.Type == wfapi.NodeCondition {
				joinNext = cur.Next
				if joinNext == nil {
					joinNext = after
				}
			}
			for i := range cur.Branches {
				idx.walk(cur.Branches[i].Next, joinNext, cur)
			}
		}
	}
}

// FindNode 按 ID 查找节点。
func FindNode(root *model.FlowNode, nodeID string) *model.FlowNode {
	if root == nil || nodeID == "" {
		return nil
	}
	return BuildIndex(root).Nodes[nodeID]
}

// Walk 遍历流程树中所有节点。
func Walk(root *model.FlowNode, fn func(n *model.FlowNode)) {
	for cur := root; cur != nil; cur = cur.Next {
		fn(cur)
		for i := range cur.Branches {
			Walk(cur.Branches[i].Next, fn)
		}
	}
}

// MatchConditionBranch 按优先级匹配条件分支，未命中时回退到默认分支。
func MatchConditionBranch(condNode *model.FlowNode, formData map[string]any) *model.FlowBranch {
	if condNode == nil || len(condNode.Branches) == 0 {
		return nil
	}
	candidates := make([]*model.FlowBranch, 0, len(condNode.Branches))
	var defaultBr *model.FlowBranch
	for i := range condNode.Branches {
		br := &condNode.Branches[i]
		if br.IsDefault {
			defaultBr = br
			continue
		}
		candidates = append(candidates, br)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})
	for _, br := range candidates {
		if EvalConditionGroup(br.Condition, formData) {
			return br
		}
	}
	return defaultBr
}

// BranchPath 构造并行子分支的唯一路径标识。
func ChildBranchPath(parentPath, parallelNodeID, branchID string) string {
	if parentPath == "" {
		parentPath = "root"
	}
	return fmt.Sprintf("%s/%s:%s", parentPath, parallelNodeID, branchID)
}

// PredictedStep 预测路径中的单个节点步骤（供发起页/详情页预览和试跑）。
type PredictedStep struct {
	NodeID      string   `json:"nodeId"`
	NodeName    string   `json:"nodeName"`
	NodeType    string   `json:"nodeType"`
	PresetKey   string   `json:"presetKey,omitempty"`
	BranchName  string   `json:"branchName,omitempty"`
	Approver    string   `json:"approverType,omitempty"`
	MultiMode   string   `json:"multiMode,omitempty"`
	ParallelGrp string   `json:"parallelGroup,omitempty"`
	Notes       []string `json:"notes,omitempty"`
}

// PredictPath 基于给定 formData 推演从 start 开始的预期流转路径（包含命中的条件分支与并行分支）。
func PredictPath(root *model.FlowNode, formData map[string]any) []PredictedStep {
	var out []PredictedStep
	predictWalk(root, formData, "", "", &out)
	return out
}

func predictWalk(n *model.FlowNode, formData map[string]any, branchName, parallelGrp string, out *[]PredictedStep) {
	for cur := n; cur != nil; cur = cur.Next {
		switch cur.Type {
		case wfapi.NodeStart:
			*out = append(*out, PredictedStep{
				NodeID:   cur.ID,
				NodeName: cur.Name,
				NodeType: cur.Type,
			})
		case wfapi.NodeApprove, wfapi.NodeCC, wfapi.NodeService:
			step := PredictedStep{
				NodeID:      cur.ID,
				NodeName:    cur.Name,
				NodeType:    cur.Type,
				PresetKey:   cur.PresetKey,
				BranchName:  branchName,
				MultiMode:   cur.MultiMode,
				ParallelGrp: parallelGrp,
			}
			if cur.Approver != nil {
				step.Approver = cur.Approver.Type
			}
			*out = append(*out, step)
		case wfapi.NodeCondition:
			matched := MatchConditionBranch(cur, formData)
			if matched != nil && matched.Next != nil {
				predictWalk(matched.Next, formData, matched.Name, parallelGrp, out)
			}
		case wfapi.NodeParallel:
			for i := range cur.Branches {
				br := &cur.Branches[i]
				if br.Next != nil {
					predictWalk(br.Next, formData, br.Name, cur.ID, out)
				}
			}
		}
	}
}
