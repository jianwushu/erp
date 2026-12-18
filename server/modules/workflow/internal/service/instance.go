package service

import (
	"context"
	"errors"
	"strings"
	"time"

	msgapi "base-admin/modules/platform/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type StartInstanceReq struct {
	DefinitionID   *uuid.UUID     `json:"definitionId"`
	DefinitionCode string         `json:"definitionCode"`
	BizType        string         `json:"bizType"`
	BizID          *uuid.UUID     `json:"bizId"`
	Title          string         `json:"title" binding:"required,max=200"`
	Summary        string         `json:"summary"`
	FormData       map[string]any `json:"formData"`
}

type InstanceQuery struct {
	httpx.PageQuery
	Keyword        string
	DefinitionCode string
	Status         string
	InitiatorID    *uuid.UUID
}

// ReturnableNode 实例当前可退回的历史审批节点。
type ReturnableNode struct {
	NodeID   string `json:"nodeId"`
	NodeName string `json:"nodeName"`
}

type InstanceDetail struct {
	Instance        model.WfInstance  `json:"instance"`
	Tasks           []model.WfTask    `json:"tasks"`
	History         []model.WfHistory `json:"history"`
	CCs             []model.WfCC      `json:"ccs"`
	ReturnableNodes []ReturnableNode  `json:"returnableNodes"`
}

// Submit 实现内核 ext.ApprovalGateway 契约：
// - 根据 BizType 查找启用中的流程定义；
// - 若未配置对应流程定义，默认直接通过（平滑回退直审）；
// - 若存在流程定义，则创建审批实例并自动推进 DAG。
func (s *Service) Submit(ctx context.Context, req ext.ApprovalRequest) (ext.ApprovalResult, error) {
	code := strings.TrimSpace(req.BizType)
	if code == "" {
		return ext.ApprovalResult{Status: wfapi.StatusApproved}, nil
	}
	var def model.WfDefinition
	err := pgdb.DB(ctx).Where("code = ? AND status = 1", code).First(&def).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ext.ApprovalResult{Status: wfapi.StatusApproved}, nil
		}
		return ext.ApprovalResult{}, err
	}

	var bizID *uuid.UUID
	if req.BizID != uuid.Nil {
		id := req.BizID
		bizID = &id
	}
	inst, err := s.startWithDefinition(ctx, &def, StartInstanceReq{
		BizType:  code,
		BizID:    bizID,
		Title:    req.Title,
		Summary:  req.Summary,
		FormData: req.FormData,
	})
	if err != nil {
		return ext.ApprovalResult{}, err
	}
	return ext.ApprovalResult{
		InstanceID: inst.ID,
		Status:     inst.Status,
	}, nil
}

// StartInstance 由前端“发起审批”显式发起一个流程实例。
func (s *Service) StartInstance(ctx context.Context, req StartInstanceReq) (*model.WfInstance, error) {
	var def model.WfDefinition
	var err error
	if req.DefinitionID != nil && *req.DefinitionID != uuid.Nil {
		err = pgdb.DB(ctx).Where("id = ? AND status = 1", *req.DefinitionID).First(&def).Error
	} else if code := strings.TrimSpace(req.DefinitionCode); code != "" {
		err = pgdb.DB(ctx).Where("code = ? AND status = 1", code).First(&def).Error
	} else {
		return nil, httpx.BadRequestKey("workflow.definition_not_found")
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	return s.startWithDefinition(ctx, &def, req)
}

func (s *Service) startWithDefinition(ctx context.Context, def *model.WfDefinition, req StartInstanceReq) (*model.WfInstance, error) {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	initiatorName := strings.TrimSpace(ident.Nickname)
	if initiatorName == "" {
		initiatorName = ident.Username
	}
	bizType := strings.TrimSpace(req.BizType)
	if bizType == "" {
		bizType = def.Code
	}
	formData := req.FormData
	if formData == nil {
		formData = map[string]any{}
	}

	graph := def.Graph
	if graph.IsEmpty() {
		graph = engine.LinearNodesToGraph(def.Nodes)
	}
	startNode, ok := engine.FindStartNode(graph)
	if !ok {
		return nil, httpx.BadRequestKey("workflow.graph_start_invalid")
	}
	initialTargets := make([]string, 0, 2)
	for _, e := range engine.OutgoingEdges(graph, startNode.ID) {
		initialTargets = append(initialTargets, e.To)
	}

	var inst *model.WfInstance
	err := s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		inst = &model.WfInstance{
			DefinitionID:      def.ID,
			DefinitionCode:    def.Code,
			DefinitionName:    def.Name,
			DefinitionVersion: def.Version,
			NodesSnapshot:     def.Nodes,
			GraphSnapshot:     graph,
			ActiveNodes:       model.StringList{},
			BizType:           bizType,
			BizID:             req.BizID,
			Title:             strings.TrimSpace(req.Title),
			Summary:           strings.TrimSpace(req.Summary),
			FormData:          model.JSONMap(formData),
			InitiatorID:       ident.UserID,
			InitiatorName:     initiatorName,
			InitiatorDeptID:   ident.DeptID,
			CurrentNodeIndex:  0,
			Status:            wfapi.StatusPending,
			Version:           1,
		}
		if err := pgdb.DB(txCtx).Create(inst).Error; err != nil {
			return err
		}

		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			ID:           pgdb.NewID(),
			InstanceID:   inst.ID,
			NodeKey:      startNode.ID,
			NodeName:     def.Name,
			Action:       wfapi.ActionSubmit,
			OperatorID:   &uid,
			OperatorName: initiatorName,
			Comment:      strings.TrimSpace(req.Summary),
		}); err != nil {
			return err
		}

		return s.advanceGraph(txCtx, inst, graph, initialTargets)
	})
	if err != nil {
		return nil, err
	}
	return inst, nil
}

func (s *Service) ListInstances(ctx context.Context, q InstanceQuery) (httpx.PageResult[model.WfInstance], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.WfInstance{})
	if q.InitiatorID != nil {
		db = db.Where("initiator_id = ?", *q.InitiatorID)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("title ILIKE ? OR definition_name ILIKE ? OR initiator_name ILIKE ?", like, like, like)
	}
	if code := strings.TrimSpace(q.DefinitionCode); code != "" {
		db = db.Where("definition_code = ?", code)
	}
	if status := strings.TrimSpace(q.Status); status != "" {
		db = db.Where("status = ?", status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.WfInstance]{}, err
	}
	var list []model.WfInstance
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.WfInstance]{}, err
	}
	return httpx.PageResult[model.WfInstance]{List: list, Total: total}, nil
}

func (s *Service) GetInstanceDetail(ctx context.Context, id uuid.UUID, allowAll bool) (*InstanceDetail, error) {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}

	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.instance_not_found")
		}
		return nil, err
	}

	var tasks []model.WfTask
	if err := pgdb.DB(ctx).Where("instance_id = ?", id).Order("node_index ASC, seq_order ASC, created_at ASC").Find(&tasks).Error; err != nil {
		return nil, err
	}

	var ccs []model.WfCC
	if err := pgdb.DB(ctx).Where("instance_id = ?", id).Order("created_at ASC").Find(&ccs).Error; err != nil {
		return nil, err
	}

	// 非管理员视角下，允许发起人、曾参与审批的审批人、或抄送接收人查看详情
	if !allowAll && !ident.IsAdmin && inst.InitiatorID != ident.UserID {
		participant := false
		for _, t := range tasks {
			if t.AssigneeID == ident.UserID {
				participant = true
				break
			}
		}
		if !participant {
			for _, cc := range ccs {
				if cc.UserID == ident.UserID {
					participant = true
					break
				}
			}
		}
		if !participant {
			return nil, httpx.ForbiddenKey("workflow.instance_forbidden")
		}
	}

	var history []model.WfHistory
	if err := pgdb.DB(ctx).Where("instance_id = ?", id).Order("created_at ASC").Find(&history).Error; err != nil {
		return nil, err
	}

	graph := instanceGraph(&inst)
	activeSet := make(map[string]bool, len(inst.ActiveNodes))
	for _, nid := range inst.ActiveNodes {
		activeSet[nid] = true
	}
	seenRet := make(map[string]bool)
	returnable := make([]ReturnableNode, 0)
	for _, h := range history {
		if h.Action != wfapi.ActionApprove || h.NodeKey == "" || seenRet[h.NodeKey] || activeSet[h.NodeKey] {
			continue
		}
		if n, exists := engine.FindNode(graph, h.NodeKey); exists && n.Type == engine.NodeApproval {
			seenRet[h.NodeKey] = true
			returnable = append(returnable, ReturnableNode{
				NodeID:   n.ID,
				NodeName: n.Name,
			})
		}
	}

	if tasks == nil {
		tasks = []model.WfTask{}
	}
	if history == nil {
		history = []model.WfHistory{}
	}
	if ccs == nil {
		ccs = []model.WfCC{}
	}

	return &InstanceDetail{
		Instance:        inst,
		Tasks:           tasks,
		History:         history,
		CCs:             ccs,
		ReturnableNodes: returnable,
	}, nil
}

// WithdrawInstance 发起人撤回审批中的流程实例。
func (s *Service) WithdrawInstance(ctx context.Context, id uuid.UUID, comment string) error {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	operatorName := strings.TrimSpace(ident.Nickname)
	if operatorName == "" {
		operatorName = ident.Username
	}
	comment = strings.TrimSpace(comment)

	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		var inst model.WfInstance
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&inst).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("workflow.instance_not_found")
			}
			return err
		}
		if inst.InitiatorID != ident.UserID && !ident.IsAdmin {
			return httpx.ForbiddenKey("workflow.withdraw_forbidden")
		}
		if inst.Status != wfapi.StatusPending {
			return httpx.BadRequestKey("workflow.instance_finished")
		}

		// 检查流程定义配置：首节点审批后是否允许撤回
		var def model.WfDefinition
		if err := pgdb.DB(txCtx).Where("id = ?", inst.DefinitionID).First(&def).Error; err == nil {
			if !def.Settings.AllowWithdrawAfterFirstApprove {
				var approvedCount int64
				if err := pgdb.DB(txCtx).Model(&model.WfHistory{}).
					Where("instance_id = ? AND action = ?", inst.ID, wfapi.ActionApprove).
					Count(&approvedCount).Error; err != nil {
					return err
				}
				if approvedCount > 0 {
					return httpx.BadRequestKey("workflow.withdraw_after_approve_forbidden")
				}
			}
		}

		now := time.Now()
		tx := pgdb.DB(txCtx).Model(&model.WfInstance{}).
			Where("id = ? AND version = ?", inst.ID, inst.Version).
			Updates(map[string]any{
				"status":             wfapi.StatusWithdrawn,
				"active_nodes":       model.StringList{},
				"current_node_index": -1,
				"current_node_name":  "",
				"finished_at":        now,
				"version":            inst.Version + 1,
			})
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.conflict")
		}

		var pendingTasks []model.WfTask
		if err := pgdb.DB(txCtx).
			Where("instance_id = ? AND status = ?", inst.ID, wfapi.TaskPending).
			Find(&pendingTasks).Error; err != nil {
			return err
		}

		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{
				"status":     wfapi.TaskCancelled,
				"handled_at": now,
			}).Error; err != nil {
			return err
		}

		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			ID:           pgdb.NewID(),
			InstanceID:   inst.ID,
			NodeName:     inst.CurrentNodeName,
			Action:       wfapi.ActionWithdraw,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
		}); err != nil {
			return err
		}

		// 同事务同步调用业务回调，失败则回滚整个撤回事务
		if err := s.invokeBizHandler(txCtx, &inst, wfapi.StatusWithdrawn, comment); err != nil {
			return err
		}

		// 通知尚未处理的审批人该流程已撤回，无需继续处理
		for i := range pendingTasks {
			s.enqueueNotify(txCtx, notifyEvent{
				UserIDs:   []uuid.UUID{pendingTasks[i].AssigneeID},
				Title:     "【审批撤回】" + inst.Title,
				Content:   approvalContent(&inst, pendingTasks[i].NodeName, "发起人已撤回该审批，无需继续处理"),
				ActionURL: notifyURLTodo,
				DedupKey:  "wf:withdraw:" + inst.ID.String() + ":" + pendingTasks[i].ID.String(),
				Level:     msgapi.LevelWarn,
				BizID:     instanceBizID(&inst),
			})
		}

		s.publishCompleted(txCtx, &inst, wfapi.StatusWithdrawn, comment)
		return nil
	})
}
