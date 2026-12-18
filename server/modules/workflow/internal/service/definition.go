package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DefinitionQuery struct {
	httpx.PageQuery
	Keyword  string
	Category string
	Status   *int16
}

type SaveDefinitionReq struct {
	Code        string                  `json:"code" binding:"required,max=64"`
	Name        string                  `json:"name" binding:"required,max=128"`
	Category    string                  `json:"category"`
	Description string                  `json:"description"`
	Nodes       []model.NodeConfig      `json:"nodes"`
	Graph       *model.WorkflowGraph    `json:"graph"`
	Settings    *model.WorkflowSettings `json:"settings"`
	FormSchema  []model.FormField       `json:"formSchema"`
	Status      int16                   `json:"status"`
	Version     int                     `json:"version"`
}

// SimulateReq 流程模拟试跑请求。
type SimulateReq struct {
	DefinitionID    *uuid.UUID           `json:"definitionId"`
	Graph           *model.WorkflowGraph `json:"graph"`
	FormData        map[string]any       `json:"formData"`
	InitiatorID     *uuid.UUID           `json:"initiatorId"`
	InitiatorDeptID *uuid.UUID           `json:"initiatorDeptId"`
}

// SimulateStep 模拟试跑命中的单个节点。
type SimulateStep struct {
	NodeID      string     `json:"nodeId"`
	NodeName    string     `json:"nodeName"`
	NodeType    string     `json:"nodeType"`
	ApproveMode string     `json:"approveMode,omitempty"`
	Assignees   []Assignee `json:"assignees,omitempty"`
	Skipped     bool       `json:"skipped,omitempty"`
	SkipReason  string     `json:"skipReason,omitempty"`
}

// SimulateResult 流程模拟试跑结果。
type SimulateResult struct {
	Steps        []SimulateStep `json:"steps"`
	MatchedEdges []string       `json:"matchedEdges"`
	Warnings     []string       `json:"warnings"`
}

func (s *Service) ListDefinitions(ctx context.Context, q DefinitionQuery) (httpx.PageResult[model.WfDefinition], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.WfDefinition{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("code ILIKE ? OR name ILIKE ?", like, like)
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		db = db.Where("category = ?", cat)
	}
	if q.Status != nil {
		db = db.Where("status = ?", *q.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.WfDefinition]{}, err
	}
	var list []model.WfDefinition
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.WfDefinition]{}, err
	}
	return httpx.PageResult[model.WfDefinition]{List: list, Total: total}, nil
}

// EnabledDefinitionOption 发起审批/审批代理页面可选的启用流程定义最小字段集。
// 仅暴露 id/code/name/category/formSchema，不返回节点、流转图、条件配置、版本等完整定义结构，
// 避免普通登录用户通过该接口获取流程编排细节。
type EnabledDefinitionOption struct {
	ID         uuid.UUID           `json:"id"`
	Code       string              `json:"code"`
	Name       string              `json:"name"`
	Category   string              `json:"category"`
	FormSchema model.FormFieldList `json:"formSchema"`
}

// ListEnabledDefinitions 返回所有启用中的流程定义（供发起审批页面选择，仅最小字段集）。
func (s *Service) ListEnabledDefinitions(ctx context.Context) ([]EnabledDefinitionOption, error) {
	var list []model.WfDefinition
	err := pgdb.DB(ctx).
		Select("id", "code", "name", "category", "form_schema").
		Where("status = 1").Order("category ASC, name ASC").Find(&list).Error
	if err != nil {
		return nil, err
	}
	out := make([]EnabledDefinitionOption, 0, len(list))
	for _, d := range list {
		out = append(out, EnabledDefinitionOption{
			ID:         d.ID,
			Code:       d.Code,
			Name:       d.Name,
			Category:   d.Category,
			FormSchema: d.FormSchema,
		})
	}
	return out, nil
}

func (s *Service) GetDefinition(ctx context.Context, id uuid.UUID) (*model.WfDefinition, error) {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	return &def, nil
}

func normalizeDefinitionGraphAndNodes(req SaveDefinitionReq) ([]model.NodeConfig, model.WorkflowGraph, error) {
	if req.Graph != nil && !req.Graph.IsEmpty() {
		g, err := engine.ValidateAndNormalizeGraph(*req.Graph)
		if err != nil {
			return nil, model.WorkflowGraph{}, err
		}
		nodes := req.Nodes
		if nodes == nil {
			nodes = []model.NodeConfig{}
		}
		return nodes, g, nil
	}
	if len(req.Nodes) > 0 {
		nodes, err := engine.ValidateAndNormalizeNodes(req.Nodes)
		if err != nil {
			return nil, model.WorkflowGraph{}, err
		}
		g, err := engine.ValidateAndNormalizeGraph(engine.LinearNodesToGraph(nodes))
		if err != nil {
			return nil, model.WorkflowGraph{}, err
		}
		return nodes, g, nil
	}
	return nil, model.WorkflowGraph{}, httpx.BadRequestKey("workflow.nodes_required")
}

func (s *Service) CreateDefinition(ctx context.Context, req SaveDefinitionReq) (*model.WfDefinition, error) {
	nodes, graph, err := normalizeDefinitionGraphAndNodes(req)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "general"
	}
	status := req.Status
	if status != 0 && status != 1 {
		status = 1
	}
	var settings model.WorkflowSettings
	if req.Settings != nil {
		settings = *req.Settings
	}

	def := &model.WfDefinition{
		Code:        code,
		Name:        name,
		Category:    cat,
		Description: strings.TrimSpace(req.Description),
		Nodes:       model.NodeList(nodes),
		Graph:       graph,
		Settings:    settings,
		FormSchema:  model.FormFieldList(req.FormSchema),
		Status:      status,
		Version:     1,
	}
	if err := pgdb.DB(ctx).Create(def).Error; err != nil {
		return nil, err
	}
	return def, nil
}

func (s *Service) UpdateDefinition(ctx context.Context, id uuid.UUID, req SaveDefinitionReq) (*model.WfDefinition, error) {
	nodes, graph, err := normalizeDefinitionGraphAndNodes(req)
	if err != nil {
		return nil, err
	}
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "general"
	}
	status := req.Status
	if status != 0 && status != 1 {
		status = 1
	}
	var settings model.WorkflowSettings
	if req.Settings != nil {
		settings = *req.Settings
	}

	tx := pgdb.DB(ctx).Model(&model.WfDefinition{}).
		Where("id = ? AND version = ?", id, req.Version).
		Updates(map[string]any{
			"code":        strings.TrimSpace(req.Code),
			"name":        strings.TrimSpace(req.Name),
			"category":    cat,
			"description": strings.TrimSpace(req.Description),
			"nodes":       model.NodeList(nodes),
			"graph":       graph,
			"settings":    settings,
			"form_schema": model.FormFieldList(req.FormSchema),
			"status":      status,
			"version":     req.Version + 1,
		})
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, httpx.ConflictKey("workflow.conflict")
	}
	return s.GetDefinition(ctx, id)
}

func (s *Service) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	var pendingCount int64
	if err := pgdb.DB(ctx).Model(&model.WfInstance{}).
		Where("definition_id = ? AND status = 'pending'", id).
		Count(&pendingCount).Error; err != nil {
		return err
	}
	if pendingCount > 0 {
		return httpx.BadRequestKey("workflow.definition_in_use")
	}
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&model.WfDefinition{}).Error
}

// SimulateDefinition 模拟试跑流程定义，返回命中路径、命中边、解析出的审批人与告警信息（不写数据库）。
func (s *Service) SimulateDefinition(ctx context.Context, req SimulateReq) (*SimulateResult, error) {
	var graph model.WorkflowGraph
	if req.Graph != nil && !req.Graph.IsEmpty() {
		var err error
		graph, err = engine.ValidateAndNormalizeGraph(*req.Graph)
		if err != nil {
			return nil, err
		}
	} else if req.DefinitionID != nil && *req.DefinitionID != uuid.Nil {
		def, err := s.GetDefinition(ctx, *req.DefinitionID)
		if err != nil {
			return nil, err
		}
		if !def.Graph.IsEmpty() {
			graph = def.Graph
		} else {
			graph = engine.LinearNodesToGraph(def.Nodes)
		}
	} else {
		return nil, httpx.BadRequestKey("workflow.definition_not_found")
	}

	initiatorID := uuid.Nil
	var initiatorDeptID *uuid.UUID
	if ident, ok := auth.FromCtx(ctx); ok {
		initiatorID = ident.UserID
		initiatorDeptID = ident.DeptID
	}
	if req.InitiatorID != nil && *req.InitiatorID != uuid.Nil {
		initiatorID = *req.InitiatorID
	}
	if req.InitiatorDeptID != nil && *req.InitiatorDeptID != uuid.Nil {
		initiatorDeptID = req.InitiatorDeptID
	}
	formData := req.FormData
	if formData == nil {
		formData = map[string]any{}
	}

	startNode, ok := engine.FindStartNode(graph)
	if !ok {
		return nil, httpx.BadRequestKey("workflow.graph_start_invalid")
	}

	res := &SimulateResult{
		Steps:        []SimulateStep{},
		MatchedEdges: []string{},
		Warnings:     []string{},
	}

	visited := make(map[string]bool)
	queue := []string{startNode.ID}
	stepsGuard := 0

	for len(queue) > 0 && stepsGuard < 200 {
		stepsGuard++
		nodeID := queue[0]
		queue = queue[1:]
		if visited[nodeID] {
			continue
		}
		visited[nodeID] = true

		node, found := engine.FindNode(graph, nodeID)
		if !found {
			continue
		}

		switch node.Type {
		case engine.NodeStart:
			res.Steps = append(res.Steps, SimulateStep{
				NodeID:   node.ID,
				NodeName: node.Name,
				NodeType: node.Type,
			})
			for _, e := range engine.OutgoingEdges(graph, node.ID) {
				res.MatchedEdges = append(res.MatchedEdges, e.ID)
				queue = append(queue, e.To)
			}

		case engine.NodeExclusiveGateway:
			res.Steps = append(res.Steps, SimulateStep{
				NodeID:   node.ID,
				NodeName: node.Name,
				NodeType: node.Type,
			})
			edge, err := engine.MatchExclusiveEdge(graph, node.ID, formData)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("条件网关「%s」未命中任何分支", node.Name))
				continue
			}
			res.MatchedEdges = append(res.MatchedEdges, edge.ID)
			queue = append(queue, edge.To)

		case engine.NodeParallelGateway:
			res.Steps = append(res.Steps, SimulateStep{
				NodeID:   node.ID,
				NodeName: node.Name,
				NodeType: node.Type,
			})
			for _, e := range engine.OutgoingEdges(graph, node.ID) {
				res.MatchedEdges = append(res.MatchedEdges, e.ID)
				queue = append(queue, e.To)
			}

		case engine.NodeCC:
			var customFn func(context.Context, map[string]any, uuid.UUID) ([]uuid.UUID, error)
			if node.ApproverType == engine.ApproverCustomResolver {
				customFn, _ = s.getApproverResolver(node.ResolverKey)
			}
			recipients, err := s.org.ResolveGraphNodeAssignees(ctx, *node, formData, initiatorID, initiatorDeptID, customFn)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("抄送节点「%s」解析接收人失败: %v", node.Name, err))
			}
			if len(recipients) == 0 {
				res.Warnings = append(res.Warnings, fmt.Sprintf("抄送节点「%s」未解析到接收人", node.Name))
			}
			res.Steps = append(res.Steps, SimulateStep{
				NodeID:    node.ID,
				NodeName:  node.Name,
				NodeType:  node.Type,
				Assignees: recipients,
			})
			for _, e := range engine.OutgoingEdges(graph, node.ID) {
				res.MatchedEdges = append(res.MatchedEdges, e.ID)
				queue = append(queue, e.To)
			}

		case engine.NodeApproval:
			var customFn func(context.Context, map[string]any, uuid.UUID) ([]uuid.UUID, error)
			if node.ApproverType == engine.ApproverCustomResolver {
				var exists bool
				customFn, exists = s.getApproverResolver(node.ResolverKey)
				if !exists {
					res.Warnings = append(res.Warnings, fmt.Sprintf("审批节点「%s」未注册自定义解析器 %q", node.Name, node.ResolverKey))
				}
			}
			assignees, err := s.org.ResolveGraphNodeAssignees(ctx, *node, formData, initiatorID, initiatorDeptID, customFn)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("审批节点「%s」解析审批人失败: %v", node.Name, err))
			}
			step := SimulateStep{
				NodeID:      node.ID,
				NodeName:    node.Name,
				NodeType:    node.Type,
				ApproveMode: node.ApproveMode,
				Assignees:   assignees,
			}
			if node.DedupeInitiator && initiatorID != uuid.Nil {
				filtered := filterOutAssignee(assignees, initiatorID)
				if len(assignees) > 0 && len(filtered) == 0 {
					step.Assignees = nil
					step.Skipped = true
					step.SkipReason = "dedupe_initiator"
				} else {
					step.Assignees = filtered
				}
			}
			if !step.Skipped && len(step.Assignees) == 0 {
				switch node.EmptyStrategy {
				case engine.EmptyReject:
					res.Warnings = append(res.Warnings, fmt.Sprintf("审批节点「%s」无审批人且策略为拒绝发起", node.Name))
				case engine.EmptyAssignAdmin:
					admins, _ := s.org.FindAdminUsers(ctx)
					step.Assignees = admins
					if len(admins) == 0 {
						res.Warnings = append(res.Warnings, fmt.Sprintf("审批节点「%s」无审批人且未找到系统管理员", node.Name))
					}
				default:
					step.Skipped = true
					step.SkipReason = "empty_approver"
				}
			}
			res.Steps = append(res.Steps, step)
			for _, e := range engine.OutgoingEdges(graph, node.ID) {
				res.MatchedEdges = append(res.MatchedEdges, e.ID)
				queue = append(queue, e.To)
			}

		case engine.NodeEnd:
			res.Steps = append(res.Steps, SimulateStep{
				NodeID:   node.ID,
				NodeName: node.Name,
				NodeType: node.Type,
			})
		}
	}

	return res, nil
}
