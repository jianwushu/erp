package engine

import (
	"fmt"
	"strings"

	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/httpx"

	"github.com/google/uuid"
)

const (
	ApproverUser       = "user"
	ApproverRole       = "role"
	ApproverDeptLeader = "dept_leader"

	ModeAny = "any" // 或签
	ModeAll = "all" // 会签

	EmptyAutoPass = "auto_pass"
	EmptyReject   = "reject"
)

var validOperators = map[string]bool{
	"eq":       true,
	"ne":       true,
	"gt":       true,
	"gte":      true,
	"lt":       true,
	"lte":      true,
	"in":       true,
	"contains": true,
}

// ValidateAndNormalizeNodes 校验并补齐节点默认值。
func ValidateAndNormalizeNodes(nodes []model.NodeConfig) ([]model.NodeConfig, error) {
	if len(nodes) == 0 {
		return nil, httpx.BadRequestKey("workflow.nodes_required")
	}
	seenKeys := make(map[string]bool, len(nodes))
	out := make([]model.NodeConfig, len(nodes))
	for i, n := range nodes {
		n.Key = strings.TrimSpace(n.Key)
		if n.Key == "" {
			n.Key = fmt.Sprintf("node_%d", i+1)
		}
		if seenKeys[n.Key] {
			return nil, httpx.BadRequestKey("workflow.duplicate_node_key", n.Key)
		}
		seenKeys[n.Key] = true

		n.Name = strings.TrimSpace(n.Name)
		if n.Name == "" {
			return nil, httpx.BadRequestKey("workflow.node_name_required", i+1)
		}

		switch n.ApproverType {
		case ApproverUser, ApproverRole:
			if len(n.ApproverIDs) == 0 {
				return nil, httpx.BadRequestKey("workflow.node_approvers_required", n.Name)
			}
			for _, idStr := range n.ApproverIDs {
				if _, err := uuid.Parse(strings.TrimSpace(idStr)); err != nil {
					return nil, httpx.BadRequestKey("workflow.invalid_approver_id", n.Name)
				}
			}
		case ApproverDeptLeader:
			for _, idStr := range n.ApproverIDs {
				if strings.TrimSpace(idStr) == "" {
					continue
				}
				if _, err := uuid.Parse(strings.TrimSpace(idStr)); err != nil {
					return nil, httpx.BadRequestKey("workflow.invalid_approver_id", n.Name)
				}
			}
		default:
			return nil, httpx.BadRequestKey("workflow.invalid_approver_type", n.Name)
		}

		if n.ApproveMode == "" {
			n.ApproveMode = ModeAny
		}
		if n.ApproveMode != ModeAny && n.ApproveMode != ModeAll {
			return nil, httpx.BadRequestKey("workflow.invalid_approve_mode", n.Name)
		}

		if n.EmptyStrategy == "" {
			n.EmptyStrategy = EmptyAutoPass
		}
		if n.EmptyStrategy != EmptyAutoPass && n.EmptyStrategy != EmptyReject {
			return nil, httpx.BadRequestKey("workflow.invalid_empty_strategy", n.Name)
		}

		for _, c := range n.Conditions {
			if strings.TrimSpace(c.Field) == "" {
				return nil, httpx.BadRequestKey("workflow.invalid_condition", n.Name)
			}
			if !validOperators[c.Operator] {
				return nil, httpx.BadRequestKey("workflow.invalid_condition", n.Name)
			}
		}

		out[i] = n
	}
	return out, nil
}
