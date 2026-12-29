package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DefinitionQuery 流程定义列表查询参数。
type DefinitionQuery struct {
	httpx.PageQuery
	Keyword  string
	Category string
	BizType  string
	Status   *int16
}

// CreateDefinitionInput 新建流程定义入参。
type CreateDefinitionInput struct {
	Code        string                 `json:"code"`
	Name        string                 `json:"name"`
	BizType     string                 `json:"bizType"`
	Category    string                 `json:"category"`
	Description string                 `json:"description"`
	Icon        string                 `json:"icon"`
	Sort        int                    `json:"sort"`
	StartScope  *model.StartScope      `json:"startScope"`
	Settings    model.WorkflowSettings `json:"settings"`
	DraftFlow   *model.FlowNode        `json:"draftFlow"`
	DraftForm   []wfapi.FormField      `json:"draftForm"`
}

// UpdateDefinitionInput 更新流程基础信息入参。
type UpdateDefinitionInput struct {
	Name        string                  `json:"name"`
	BizType     string                  `json:"bizType"`
	Category    string                  `json:"category"`
	Description string                  `json:"description"`
	Icon        string                  `json:"icon"`
	Sort        int                     `json:"sort"`
	StartScope  *model.StartScope       `json:"startScope"`
	Settings    *model.WorkflowSettings `json:"settings"`
}

// SaveDesignInput 保存流程草稿（流程树 + 动态表单）。
type SaveDesignInput struct {
	Flow *model.FlowNode   `json:"flow"`
	Form []wfapi.FormField `json:"form"`
}

// DefinitionPackage 统一导入导出 JSON 包格式（schemaVersion: 2，面向 AI 生成与跨环境迁移）。
type DefinitionPackage struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Kind          string                 `json:"kind"`
	Code          string                 `json:"code"`
	Name          string                 `json:"name"`
	BizType       string                 `json:"bizType,omitempty"`
	Category      string                 `json:"category,omitempty"`
	Description   string                 `json:"description,omitempty"`
	Icon          string                 `json:"icon,omitempty"`
	StartScope    *model.StartScope      `json:"startScope,omitempty"`
	Settings      model.WorkflowSettings `json:"settings,omitempty"`
	FormSchema    []wfapi.FormField      `json:"formSchema"`
	Flow          *model.FlowNode        `json:"flow"`
}

// ImportPreviewResult 导入前校验与解析预览结果。
type ImportPreviewResult struct {
	Valid   bool                     `json:"valid"`
	Issues  []engine.ValidationIssue `json:"issues"`
	Package DefinitionPackage        `json:"package"`
}

func (s *Service) ListDefinitions(ctx context.Context, q DefinitionQuery) (*httpx.PageResult[model.WfDefinition], error) {
	db := pgdb.DB(ctx).Model(&model.WfDefinition{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("code ILIKE ? OR name ILIKE ?", like, like)
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		db = db.Where("category = ?", cat)
	}
	if bt := strings.TrimSpace(q.BizType); bt != "" {
		db = db.Where("biz_type = ?", bt)
	}
	if q.Status != nil {
		db = db.Where("status = ?", *q.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []model.WfDefinition
	if err := db.Order("sort ASC, created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[model.WfDefinition]{List: list, Total: total}, nil
}

func (s *Service) GetDefinition(ctx context.Context, id uuid.UUID) (*model.WfDefinition, error) {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).First(&def, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("流程定义不存在")
		}
		return nil, err
	}
	if def.BizType != "" {
		if len(def.DraftForm) == 0 {
			def.DraftForm = model.FormSchema(s.bizFormSchema(def.BizType))
		}
		if def.PublishedVersion > 0 && len(def.PublishedForm) == 0 {
			def.PublishedForm = model.FormSchema(s.bizFormSchema(def.BizType))
		}
	}
	return &def, nil
}

// GetDefinitionForUser 按当前用户权限读取流程定义：无流程管理权限的用户仅能读取已启用发布的定义，且不返回未发布草稿。
func (s *Service) GetDefinitionForUser(ctx context.Context, ident *auth.Identity, id uuid.UUID) (*model.WfDefinition, error) {
	def, err := s.GetDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	if hasWorkflowPerm(ctx, ident, "workflow:definition:list") {
		return def, nil
	}
	if def.Status != 1 || def.PublishedVersion <= 0 || def.PublishedFlow.Root == nil {
		return nil, httpx.Forbidden("无权查看未发布或已停用的流程定义")
	}
	if def.BizType == "" && !s.canIdentityStart(ctx, ident, def.StartScope) {
		return nil, httpx.Forbidden("您不在该流程的发起范围内")
	}
	def.DraftFlow = model.FlowTree{}
	def.DraftForm = nil
	return def, nil
}

func hasWorkflowPerm(ctx context.Context, ident *auth.Identity, permCode string) bool {
	if ident != nil && ident.IsAdmin {
		return true
	}
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		return sc.IsAdmin || sc.HasPerm(permCode)
	}
	return false
}

func (s *Service) canIdentityStart(ctx context.Context, ident *auth.Identity, scope model.StartScope) bool {
	if ident == nil || ident.IsAdmin || scope.Mode == "" || scope.Mode == "all" {
		return true
	}
	var userRoleSet map[string]bool
	var userDeptID string
	if s.org != nil {
		if roles, err := s.org.UserRoleIDs(ctx, ident.UserID); err == nil {
			userRoleSet = make(map[string]bool, len(roles))
			for _, r := range roles {
				userRoleSet[r.String()] = true
			}
		}
		if u, err := s.org.UserBriefByID(ctx, ident.UserID); err == nil && u != nil && u.DeptID != nil {
			userDeptID = u.DeptID.String()
		}
	}
	return canUserStart(scope, ident.UserID.String(), userDeptID, userRoleSet)
}

func (s *Service) CreateDefinition(ctx context.Context, in CreateDefinitionInput) (*model.WfDefinition, error) {
	code := strings.TrimSpace(in.Code)
	name := strings.TrimSpace(in.Name)
	if code == "" || name == "" {
		return nil, httpx.BadRequest("流程编码和名称不能为空")
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		cat = "general"
	}
	scope := model.StartScope{Mode: "all"}
	if in.StartScope != nil && in.StartScope.Mode != "" {
		scope = *in.StartScope
	}
	flowRoot := in.DraftFlow
	if flowRoot == nil {
		flowRoot = engine.DefaultFlow()
	}
	form := in.DraftForm
	if len(form) == 0 && strings.TrimSpace(in.BizType) != "" {
		s.mu.RLock()
		if bo, ok := s.bizObjects[strings.TrimSpace(in.BizType)]; ok && len(bo.FormSchema) > 0 {
			form = bo.FormSchema
		}
		s.mu.RUnlock()
	}

	def := &model.WfDefinition{
		Code:        code,
		Name:        name,
		BizType:     strings.TrimSpace(in.BizType),
		Category:    cat,
		Description: strings.TrimSpace(in.Description),
		Icon:        strings.TrimSpace(in.Icon),
		Sort:        in.Sort,
		Status:      0, // 新建默认停用，发布后可启用
		StartScope:  scope,
		Settings:    in.Settings,
		DraftFlow:   model.FlowTree{Root: flowRoot},
		DraftForm:   model.FormSchema(form),
	}
	if err := pgdb.DB(ctx).Create(def).Error; err != nil {
		if strings.Contains(err.Error(), "uk_wf_definition_code") {
			return nil, httpx.BadRequest("流程编码已存在: " + code)
		}
		return nil, err
	}
	return def, nil
}

func (s *Service) UpdateDefinition(ctx context.Context, id uuid.UUID, in UpdateDefinitionInput) (*model.WfDefinition, error) {
	def, err := s.GetDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	if name := strings.TrimSpace(in.Name); name != "" {
		def.Name = name
	}
	def.BizType = strings.TrimSpace(in.BizType)
	if len(def.DraftForm) == 0 && def.BizType != "" {
		def.DraftForm = model.FormSchema(s.bizFormSchema(def.BizType))
	}
	if cat := strings.TrimSpace(in.Category); cat != "" {
		def.Category = cat
	}
	def.Description = strings.TrimSpace(in.Description)
	def.Icon = strings.TrimSpace(in.Icon)
	def.Sort = in.Sort
	if in.StartScope != nil {
		def.StartScope = *in.StartScope
	}
	if in.Settings != nil {
		def.Settings = *in.Settings
	}
	def.Version++
	if err := pgdb.DB(ctx).Save(def).Error; err != nil {
		return nil, err
	}
	return def, nil
}

// SaveDesign 保存草稿流程树与动态表单，并返回实时校验问题列表（不阻断保存草稿，发布时阻断）。
func (s *Service) SaveDesign(ctx context.Context, id uuid.UUID, in SaveDesignInput) (*model.WfDefinition, []engine.ValidationIssue, error) {
	def, err := s.GetDefinition(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	def.DraftFlow = model.FlowTree{Root: in.Flow}
	def.DraftForm = model.FormSchema(in.Form)
	def.Version++
	if err := pgdb.DB(ctx).Save(def).Error; err != nil {
		return nil, nil, err
	}
	issues := engine.ValidateDefinition(def.DraftFlow.Root, def.DraftForm, s.validationCatalog())
	return def, issues, nil
}

// ValidateDesign 对当前草稿或传入设计做联合校验。
func (s *Service) ValidateDesign(ctx context.Context, id uuid.UUID, in *SaveDesignInput) ([]engine.ValidationIssue, error) {
	var flow *model.FlowNode
	var form []wfapi.FormField
	if in != nil && in.Flow != nil {
		flow = in.Flow
		form = in.Form
	} else {
		def, err := s.GetDefinition(ctx, id)
		if err != nil {
			return nil, err
		}
		flow = def.DraftFlow.Root
		form = def.DraftForm
	}
	return engine.ValidateDefinition(flow, form, s.validationCatalog()), nil
}

// PublishDefinition 将草稿发布为当前生效版（published_version + 1）；若未启用可自动启用（同 bizType 互斥）。
func (s *Service) PublishDefinition(ctx context.Context, id uuid.UUID, autoEnable bool) (*model.WfDefinition, error) {
	var out *model.WfDefinition
	err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		def, err := s.GetDefinition(txCtx, id)
		if err != nil {
			return err
		}
		issues := engine.ValidateDefinition(def.DraftFlow.Root, def.DraftForm, s.validationCatalog())
		if engine.HasErrors(issues) {
			return httpx.BadRequest("发布前校验未通过: " + firstErrorMessage(issues))
		}
		now := time.Now()
		def.PublishedFlow = def.DraftFlow
		def.PublishedForm = def.DraftForm
		def.PublishedVersion++
		def.PublishedAt = &now
		if autoEnable && def.Status == 0 {
			if def.BizType != "" {
				if err := pgdb.DB(txCtx).Model(&model.WfDefinition{}).
					Where("biz_type = ? AND status = 1 AND id <> ?", def.BizType, def.ID).
					Update("status", 0).Error; err != nil {
					return err
				}
			}
			def.Status = 1
		}
		def.Version++
		if err := pgdb.DB(txCtx).Save(def).Error; err != nil {
			return err
		}
		out = def
		return nil
	})
	return out, err
}

// SetDefinitionStatus 切换启停状态（启用要求已发布，且同 bizType 自动互斥停用旧启用定义）。
func (s *Service) SetDefinitionStatus(ctx context.Context, id uuid.UUID, status int16) error {
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		def, err := s.GetDefinition(txCtx, id)
		if err != nil {
			return err
		}
		if status == 1 {
			if def.PublishedVersion <= 0 || def.PublishedFlow.Root == nil {
				return httpx.BadRequest("请先发布流程后再启用")
			}
			if def.BizType != "" {
				if err := pgdb.DB(txCtx).Model(&model.WfDefinition{}).
					Where("biz_type = ? AND status = 1 AND id <> ?", def.BizType, def.ID).
					Update("status", 0).Error; err != nil {
					return err
				}
			}
		}
		return pgdb.DB(txCtx).Model(&model.WfDefinition{}).Where("id = ?", id).Update("status", status).Error
	})
}

// DeleteDefinition 仅允许删除停用状态且无审批中实例的流程定义。
func (s *Service) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	def, err := s.GetDefinition(ctx, id)
	if err != nil {
		return err
	}
	if def.Status == 1 {
		return httpx.BadRequest("请先停用流程后再删除")
	}
	var running int64
	if err := pgdb.DB(ctx).Model(&model.WfInstance{}).
		Where("def_id = ? AND status = ?", id, wfapi.StatusRunning).
		Count(&running).Error; err != nil {
		return err
	}
	if running > 0 {
		return httpx.BadRequest(fmt.Sprintf("该流程尚有 %d 条审批中实例，不可删除", running))
	}
	return pgdb.DB(ctx).Delete(&model.WfDefinition{}, "id = ?", id).Error
}

// ListApplyCatalog 返回当前用户有权发起的已发布且启用流程目录（仅通用流程，业务单据流程从业务页面发起）。
func (s *Service) ListApplyCatalog(ctx context.Context, ident *auth.Identity) ([]model.WfDefinition, error) {
	var defs []model.WfDefinition
	if err := pgdb.DB(ctx).
		Where("status = 1 AND published_version > 0 AND biz_type = ''").
		Order("category ASC, sort ASC, created_at ASC").
		Find(&defs).Error; err != nil {
		return nil, err
	}
	if ident == nil || ident.IsAdmin {
		return defs, nil
	}
	var userRoleSet map[string]bool
	var userDeptID string
	if s.org != nil {
		if roles, err := s.org.UserRoleIDs(ctx, ident.UserID); err == nil {
			userRoleSet = make(map[string]bool, len(roles))
			for _, r := range roles {
				userRoleSet[r.String()] = true
			}
		}
		if u, err := s.org.UserBriefByID(ctx, ident.UserID); err == nil && u != nil && u.DeptID != nil {
			userDeptID = u.DeptID.String()
		}
	}
	uid := ident.UserID.String()
	out := make([]model.WfDefinition, 0, len(defs))
	for _, d := range defs {
		if canUserStart(d.StartScope, uid, userDeptID, userRoleSet) {
			out = append(out, d)
		}
	}
	return out, nil
}

func canUserStart(scope model.StartScope, uid, deptID string, roles map[string]bool) bool {
	if scope.Mode == "" || scope.Mode == "all" {
		return true
	}
	for _, u := range scope.UserIDs {
		if u == uid {
			return true
		}
	}
	if deptID != "" {
		for _, d := range scope.DeptIDs {
			if d == deptID {
				return true
			}
		}
	}
	for _, r := range scope.RoleIDs {
		if roles[r] {
			return true
		}
	}
	return false
}

// ==================== 统一 JSON 导入导出（AI 友好） ====================

// ExportDefinition 导出流程定义（优先已发布版，未发布则导出草稿版）。
func (s *Service) ExportDefinition(ctx context.Context, id uuid.UUID) (*DefinitionPackage, error) {
	def, err := s.GetDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	flow := def.PublishedFlow.Root
	form := def.PublishedForm
	if flow == nil {
		flow = def.DraftFlow.Root
		form = def.DraftForm
	}
	form = model.FormSchema(s.resolveFormSchema(def.BizType, form))
	sc := def.StartScope
	return &DefinitionPackage{
		SchemaVersion: 2,
		Kind:          "workflow.definition",
		Code:          def.Code,
		Name:          def.Name,
		BizType:       def.BizType,
		Category:      def.Category,
		Description:   def.Description,
		Icon:          def.Icon,
		StartScope:    &sc,
		Settings:      def.Settings,
		FormSchema:    form,
		Flow:          flow,
	}, nil
}

// PreviewImport 校验并规范化待导入的 JSON 包（自动解析 roleCodes 为 roleIds，不落库）。
func (s *Service) PreviewImport(ctx context.Context, pkg DefinitionPackage) (*ImportPreviewResult, error) {
	var issues []engine.ValidationIssue
	if pkg.SchemaVersion != 2 || pkg.Kind != "workflow.definition" {
		issues = append(issues, engine.ValidationIssue{
			Level: "error", Scope: "flow",
			Message: "导入格式不匹配，要求 schemaVersion = 2 且 kind = \"workflow.definition\"",
		})
	}
	if strings.TrimSpace(pkg.Code) == "" {
		issues = append(issues, engine.ValidationIssue{Level: "error", Scope: "flow", Message: "缺少流程编码 code"})
	}
	if strings.TrimSpace(pkg.Name) == "" {
		issues = append(issues, engine.ValidationIssue{Level: "error", Scope: "flow", Message: "缺少流程名称 name"})
	}
	if pkg.Category == "" {
		pkg.Category = "general"
	}

	// 自动按 roleCodes 解析当前系统的 roleIds（方便 AI 直接写角色编码）
	if pkg.Flow != nil && s.org != nil {
		if roleOpts, err := s.org.ListRoleOptions(ctx); err == nil {
			codeToID := make(map[string]string, len(roleOpts))
			for _, r := range roleOpts {
				codeToID[r.Code] = r.ID.String()
			}
			engine.Walk(pkg.Flow, func(n *model.FlowNode) {
				if n.Approver == nil || n.Approver.Type != wfapi.ApproverRole || len(n.Approver.RoleCodes) == 0 {
					return
				}
				seen := make(map[string]bool)
				for _, rid := range n.Approver.RoleIDs {
					seen[rid] = true
				}
				for _, rc := range n.Approver.RoleCodes {
					if id, ok := codeToID[rc]; ok {
						if !seen[id] {
							seen[id] = true
							n.Approver.RoleIDs = append(n.Approver.RoleIDs, id)
						}
					} else {
						issues = append(issues, engine.ValidationIssue{
							Level: "warning", Scope: "flow", TargetID: n.ID,
							Message: fmt.Sprintf("节点「%s」引用的角色编码 %q 在当前系统中未找到，导入后请在界面手动绑定", n.Name, rc),
						})
					}
				}
			})
		}
	}

	issues = append(issues, engine.ValidateDefinition(pkg.Flow, pkg.FormSchema, s.validationCatalog())...)
	return &ImportPreviewResult{
		Valid:   !engine.HasErrors(issues),
		Issues:  issues,
		Package: pkg,
	}, nil
}

// SimulateInput 流程试跑入参（不落库，支持直接传入设计器当前未保存的 flow/form）。
type SimulateInput struct {
	InitiatorID   *uuid.UUID          `json:"initiatorId,omitempty"`
	FormData      map[string]any      `json:"formData"`
	SelfAssignees map[string][]string `json:"selfAssignees,omitempty"`
	Flow          *model.FlowNode     `json:"flow,omitempty"`
	FormSchema    []wfapi.FormField   `json:"formSchema,omitempty"`
	UseDraft      bool                `json:"useDraft"`
}

// SimulateStep 试跑推演出的单个节点与真实解析出的审批人。
type SimulateStep struct {
	engine.PredictedStep
	Assignees   []string `json:"assignees,omitempty"`
	EmptyAction string   `json:"emptyAction,omitempty"`
	Warning     string   `json:"warning,omitempty"`
}

// SimulateResult 试跑结果。
type SimulateResult struct {
	Steps      []SimulateStep `json:"steps"`
	FormData   map[string]any `json:"formData"`
	MatchedIDs []string       `json:"matchedIds"`
}

// SimulateDefinition 纯内存模拟试跑流程（不写库）：复算表单公式 -> 推演路径 -> 真实解析各节点审批人。
func (s *Service) SimulateDefinition(ctx context.Context, ident *auth.Identity, id uuid.UUID, in SimulateInput) (*SimulateResult, error) {
	def, err := s.GetDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	root := in.Flow
	schema := in.FormSchema
	if root == nil {
		if in.UseDraft || def.PublishedFlow.Root == nil {
			root = def.DraftFlow.Root
			schema = def.DraftForm
		} else {
			root = def.PublishedFlow.Root
			schema = def.PublishedForm
		}
	}
	if root == nil {
		return nil, httpx.BadRequest("流程树为空，无法试跑")
	}
	schema = s.resolveFormSchema(def.BizType, schema)

	formData := in.FormData
	if formData == nil {
		formData = map[string]any{}
	}
	if len(schema) > 0 {
		if recomputed, rerr := engine.RecomputeFormData(schema, formData); rerr == nil {
			formData = recomputed
		}
	}

	initID := uuid.Nil
	if in.InitiatorID != nil && *in.InitiatorID != uuid.Nil {
		initID = *in.InitiatorID
	} else if ident != nil {
		initID = ident.UserID
	}
	var deptID *uuid.UUID
	if initID != uuid.Nil && s.org != nil {
		if u, err := s.org.UserBriefByID(ctx, initID); err == nil && u != nil {
			deptID = u.DeptID
		}
	}

	fakeInst := &model.WfInstance{
		DefCode:         def.Code,
		BizType:         def.BizType,
		FormData:        formData,
		SelfAssignees:   in.SelfAssignees,
		InitiatorID:     initID,
		InitiatorDeptID: deptID,
	}

	rawSteps := engine.PredictPath(root, formData)
	idx := engine.BuildIndex(root)
	steps := make([]SimulateStep, 0, len(rawSteps))
	matched := make([]string, 0, len(rawSteps))

	for _, st := range rawSteps {
		matched = append(matched, st.NodeID)
		item := SimulateStep{PredictedStep: st}
		n := idx.Nodes[st.NodeID]
		if n != nil && (n.Type == wfapi.NodeApprove || n.Type == wfapi.NodeCC) {
			item.EmptyAction = n.EmptyAction
			users, uerr := s.resolveUsers(ctx, fakeInst, n)
			if uerr != nil {
				item.Warning = uerr.Error()
			} else if len(users) == 0 {
				switch n.EmptyAction {
				case wfapi.EmptyReject:
					item.Warning = "未解析到审批人，将按策略自动驳回"
				case wfapi.EmptyAssignAdmin:
					if admins, _ := s.resolveAdmins(ctx); len(admins) > 0 {
						for _, a := range admins {
							item.Assignees = append(item.Assignees, a.name+"（管理员兜底）")
						}
					} else {
						item.Warning = "未解析到审批人，且未找到管理员"
					}
				default:
					item.Warning = "未解析到审批人，将按策略自动通过"
				}
			} else {
				for _, u := range users {
					_, actualName, origID, origName := s.applyDelegate(ctx, u.id, u.name, def.Code)
					if origID != nil {
						item.Assignees = append(item.Assignees, fmt.Sprintf("%s（代理自 %s）", actualName, origName))
					} else {
						item.Assignees = append(item.Assignees, actualName)
					}
				}
			}
		}
		steps = append(steps, item)
	}

	return &SimulateResult{
		Steps:      steps,
		FormData:   formData,
		MatchedIDs: matched,
	}, nil
}

// ImportDefinition 导入 JSON 包：targetID 非空时覆盖该流程的草稿；为空时新建停用状态的流程。
func (s *Service) ImportDefinition(ctx context.Context, pkg DefinitionPackage, targetID *uuid.UUID) (*model.WfDefinition, []engine.ValidationIssue, error) {
	preview, err := s.PreviewImport(ctx, pkg)
	if err != nil {
		return nil, nil, err
	}
	if !preview.Valid {
		return nil, preview.Issues, httpx.BadRequest("导入校验未通过: " + firstErrorMessage(preview.Issues))
	}
	p := preview.Package
	if targetID != nil && *targetID != uuid.Nil {
		def, _, err := s.SaveDesign(ctx, *targetID, SaveDesignInput{Flow: p.Flow, Form: p.FormSchema})
		return def, preview.Issues, err
	}
	def, err := s.CreateDefinition(ctx, CreateDefinitionInput{
		Code:        p.Code,
		Name:        p.Name,
		BizType:     p.BizType,
		Category:    p.Category,
		Description: p.Description,
		Icon:        p.Icon,
		StartScope:  p.StartScope,
		Settings:    p.Settings,
		DraftFlow:   p.Flow,
		DraftForm:   p.FormSchema,
	})
	return def, preview.Issues, err
}

func firstErrorMessage(issues []engine.ValidationIssue) string {
	for _, it := range issues {
		if it.Level == "error" {
			return it.Message
		}
	}
	if len(issues) > 0 {
		return issues[0].Message
	}
	return "存在校验错误"
}
