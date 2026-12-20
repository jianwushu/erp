package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	// GeneralBizTypeFilter 用于列表筛选“通用审批”（biz_type = ''）的哨兵值。
	GeneralBizTypeFilter = "__general__"

	ExportSchemaVersion = 1
	ExportKind          = "workflow.definition"
)

type DefinitionQuery struct {
	httpx.PageQuery
	Keyword  string
	Category string
	BizType  string
	Status   *int16
}

type SaveDefinitionReq struct {
	Code        string                  `json:"code" binding:"required,max=64"`
	Name        string                  `json:"name" binding:"required,max=128"`
	BizType     string                  `json:"bizType"`
	Category    string                  `json:"category"`
	Description string                  `json:"description"`
	Nodes       []model.NodeConfig      `json:"nodes"`
	Graph       *model.WorkflowGraph    `json:"graph"`
	Settings    *model.WorkflowSettings `json:"settings"`
	FormSchema  []model.FormField       `json:"formSchema"`
	Status      int16                   `json:"status"`
	Version     int                     `json:"version"`
}

// DefinitionExportBody 导出的流程定义内容（不含 id/status/version/审计字段）。
type DefinitionExportBody struct {
	Code        string                 `json:"code"`
	Name        string                 `json:"name"`
	Category    string                 `json:"category"`
	Description string                 `json:"description"`
	BizType     string                 `json:"bizType"`
	Settings    model.WorkflowSettings `json:"settings"`
	Nodes       []model.NodeConfig     `json:"nodes"`
	Graph       model.WorkflowGraph    `json:"graph"`
	FormSchema  []model.FormField      `json:"formSchema"`
}

// DefinitionExportPayload 流程定义导出 JSON 信封。
type DefinitionExportPayload struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Kind          string               `json:"kind"`
	ExportedAt    string               `json:"exportedAt"`
	Definition    DefinitionExportBody `json:"definition"`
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
	if bt := strings.TrimSpace(q.BizType); bt != "" {
		if bt == GeneralBizTypeFilter {
			db = db.Where("biz_type = ''")
		} else {
			db = db.Where("biz_type = ?", bt)
		}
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

// ListEnabledDefinitions 返回所有启用中的通用流程定义（biz_type = ''，供手工发起审批页面选择，仅最小字段集）。
func (s *Service) ListEnabledDefinitions(ctx context.Context) ([]EnabledDefinitionOption, error) {
	var list []model.WfDefinition
	err := pgdb.DB(ctx).
		Select("id", "code", "name", "category", "form_schema").
		Where("status = 1 AND biz_type = ''").Order("category ASC, name ASC").Find(&list).Error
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
	bizType := strings.TrimSpace(req.BizType)
	if bizType != "" && !s.validateBizType(bizType) {
		return nil, httpx.BadRequestKey("workflow.invalid_biz_type", bizType)
	}
	if err := model.ValidateFormSchema(req.FormSchema); err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_form_schema", err.Error())
	}
	var dupCount int64
	if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).Where("code = ?", code).Count(&dupCount).Error; err != nil {
		return nil, err
	}
	if dupCount > 0 {
		return nil, httpx.ConflictKey("workflow.definition_code_exists", code)
	}
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "general"
	}
	status := req.Status
	if status != 0 && status != 1 {
		status = 0
	}
	// 若同业务对象已有启用流程，新建强制为停用状态，避免绕过启停切换事务。
	if status == 1 && bizType != "" {
		var activeCount int64
		if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).
			Where("biz_type = ? AND status = 1", bizType).Count(&activeCount).Error; err != nil {
			return nil, err
		}
		if activeCount > 0 {
			status = 0
		}
	}
	var settings model.WorkflowSettings
	if req.Settings != nil {
		settings = *req.Settings
	}

	def := &model.WfDefinition{
		Code:        code,
		Name:        name,
		BizType:     bizType,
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
		if isUniqueViolation(err) {
			return nil, mapDefUniqueConflict(err, code)
		}
		return nil, err
	}
	return def, nil
}

func (s *Service) UpdateDefinition(ctx context.Context, id uuid.UUID, req SaveDefinitionReq) (*model.WfDefinition, error) {
	nodes, graph, err := normalizeDefinitionGraphAndNodes(req)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(req.Code)
	bizType := strings.TrimSpace(req.BizType)
	if bizType != "" && !s.validateBizType(bizType) {
		return nil, httpx.BadRequestKey("workflow.invalid_biz_type", bizType)
	}
	if err := model.ValidateFormSchema(req.FormSchema); err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_form_schema", err.Error())
	}
	var existing model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	if code != existing.Code {
		var dupCount int64
		if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).Where("code = ? AND id <> ?", code, id).Count(&dupCount).Error; err != nil {
			return nil, err
		}
		if dupCount > 0 {
			return nil, httpx.ConflictKey("workflow.definition_code_exists", code)
		}
	}
	// 编辑保存不改动启停状态；若当前为启用且变更了 bizType，校验目标业务对象无其他启用定义。
	if existing.Status == 1 && bizType != "" && bizType != existing.BizType {
		var activeCount int64
		if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).
			Where("biz_type = ? AND status = 1 AND id <> ?", bizType, id).Count(&activeCount).Error; err != nil {
			return nil, err
		}
		if activeCount > 0 {
			return nil, httpx.ConflictKey("workflow.definition_biz_active_conflict")
		}
	}
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "general"
	}
	var settings model.WorkflowSettings
	if req.Settings != nil {
		settings = *req.Settings
	}

	tx := pgdb.DB(ctx).Model(&model.WfDefinition{}).
		Where("id = ? AND version = ?", id, req.Version).
		Updates(map[string]any{
			"code":        code,
			"name":        strings.TrimSpace(req.Name),
			"biz_type":    bizType,
			"category":    cat,
			"description": strings.TrimSpace(req.Description),
			"nodes":       model.NodeList(nodes),
			"graph":       graph,
			"settings":    settings,
			"form_schema": model.FormFieldList(req.FormSchema),
			"version":     req.Version + 1,
		})
	if tx.Error != nil {
		if isUniqueViolation(tx.Error) {
			return nil, mapDefUniqueConflict(tx.Error, code)
		}
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, httpx.ConflictKey("workflow.conflict")
	}
	return s.GetDefinition(ctx, id)
}

// SetDefinitionStatus 独立切换流程定义启用/停用状态。
// 启用时若绑定业务对象（biz_type != ''），在单事务内自动停用同业务对象下其他启用定义。
func (s *Service) SetDefinitionStatus(ctx context.Context, id uuid.UUID, status int16) (*model.WfDefinition, error) {
	if status != 0 && status != 1 {
		return nil, httpx.BadRequest("status 仅支持 0 或 1")
	}
	var out *model.WfDefinition
	err := s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		var def model.WfDefinition
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&def).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("workflow.definition_not_found")
			}
			return err
		}
		if def.Status == status {
			out = &def
			return nil
		}
		if status == 1 {
			graph := def.Graph
			if graph.IsEmpty() && len(def.Nodes) > 0 {
				graph = engine.LinearNodesToGraph(def.Nodes)
			}
			if _, err := engine.ValidateAndNormalizeGraph(graph); err != nil {
				return err
			}
			if def.BizType != "" {
				if err := pgdb.DB(txCtx).Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "wf_def_biz:"+def.BizType).Error; err != nil {
					return err
				}
				if err := pgdb.DB(txCtx).Model(&model.WfDefinition{}).
					Where("biz_type = ? AND status = 1 AND id <> ?", def.BizType, def.ID).
					Updates(map[string]any{
						"status":  0,
						"version": gorm.Expr("version + 1"),
					}).Error; err != nil {
					return err
				}
			}
		}
		if err := pgdb.DB(txCtx).Model(&model.WfDefinition{}).
			Where("id = ?", def.ID).
			Updates(map[string]any{
				"status":  status,
				"version": gorm.Expr("version + 1"),
			}).Error; err != nil {
			if isUniqueViolation(err) {
				return mapDefUniqueConflict(err, def.Code)
			}
			return err
		}
		def.Status = status
		def.Version++
		out = &def
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.definition_not_found")
		}
		return err
	}
	if def.Status == 1 {
		return httpx.BadRequestKey("workflow.definition_enabled_cannot_delete")
	}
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

// ExportDefinition 导出单条流程定义为通用 JSON 信封（不含 id/status/version/审计字段）。
func (s *Service) ExportDefinition(ctx context.Context, id uuid.UUID) (*DefinitionExportPayload, error) {
	def, err := s.GetDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	nodes := []model.NodeConfig(def.Nodes)
	if nodes == nil {
		nodes = []model.NodeConfig{}
	}
	formSchema := []model.FormField(def.FormSchema)
	if formSchema == nil {
		formSchema = []model.FormField{}
	}
	return &DefinitionExportPayload{
		SchemaVersion: ExportSchemaVersion,
		Kind:          ExportKind,
		ExportedAt:    time.Now().Format(time.RFC3339),
		Definition: DefinitionExportBody{
			Code:        def.Code,
			Name:        def.Name,
			Category:    def.Category,
			Description: def.Description,
			BizType:     def.BizType,
			Settings:    def.Settings,
			Nodes:       nodes,
			Graph:       def.Graph,
			FormSchema:  formSchema,
		},
	}, nil
}

// ImportDefinition 从通用 JSON 信封导入新建流程定义（强制停用状态、version=1）。
func (s *Service) ImportDefinition(ctx context.Context, payload DefinitionExportPayload) (*model.WfDefinition, error) {
	if payload.SchemaVersion != ExportSchemaVersion {
		return nil, httpx.BadRequestKey("workflow.invalid_import_payload", fmt.Sprintf("unsupported schemaVersion: %d", payload.SchemaVersion))
	}
	if strings.TrimSpace(payload.Kind) != ExportKind {
		return nil, httpx.BadRequestKey("workflow.invalid_import_payload", fmt.Sprintf("invalid kind: %s", payload.Kind))
	}
	d := payload.Definition
	code := strings.TrimSpace(d.Code)
	name := strings.TrimSpace(d.Name)
	if code == "" || len(code) > 64 {
		return nil, httpx.BadRequestKey("workflow.invalid_import_payload", "code 必填且长度不能超过 64")
	}
	if name == "" || len(name) > 128 {
		return nil, httpx.BadRequestKey("workflow.invalid_import_payload", "name 必填且长度不能超过 128")
	}
	bizType := strings.TrimSpace(d.BizType)
	if bizType != "" && !s.validateBizType(bizType) {
		return nil, httpx.BadRequestKey("workflow.invalid_biz_type", bizType)
	}
	if err := model.ValidateFormSchema(d.FormSchema); err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_form_schema", err.Error())
	}
	var graphPtr *model.WorkflowGraph
	if !d.Graph.IsEmpty() {
		g := d.Graph
		graphPtr = &g
	}
	settings := d.Settings
	return s.CreateDefinition(ctx, SaveDefinitionReq{
		Code:        code,
		Name:        name,
		BizType:     bizType,
		Category:    d.Category,
		Description: d.Description,
		Nodes:       d.Nodes,
		Graph:       graphPtr,
		Settings:    &settings,
		FormSchema:  d.FormSchema,
		Status:      0, // 强制停用
	})
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(strings.ToLower(msg), "duplicate key")
}

func mapDefUniqueConflict(err error, code string) error {
	if strings.Contains(err.Error(), "uk_wf_definition_code") {
		return httpx.ConflictKey("workflow.definition_code_exists", code)
	}
	return httpx.ConflictKey("workflow.definition_biz_active_conflict")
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
