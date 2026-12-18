package service

import (
	"context"
	"errors"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TaskQuery struct {
	httpx.PageQuery
	Keyword string
	Status  string
}

// TaskItem 聚合了流程实例基础信息的待办/已办条目，便于列表展示。
type TaskItem struct {
	ID                   uuid.UUID  `json:"id"`
	InstanceID           uuid.UUID  `json:"instanceId"`
	NodeIndex            int        `json:"nodeIndex"`
	NodeKey              string     `json:"nodeKey"`
	NodeID               string     `json:"nodeId"`
	NodeName             string     `json:"nodeName"`
	ApproveMode          string     `json:"approveMode"`
	AddSignType          string     `json:"addSignType,omitempty"`
	AssigneeID           uuid.UUID  `json:"assigneeId"`
	AssigneeName         string     `json:"assigneeName"`
	OriginalAssigneeName string     `json:"originalAssigneeName,omitempty"`
	Status               string     `json:"status"`
	Comment              string     `json:"comment"`
	DueAt                *time.Time `json:"dueAt,omitempty"`
	HandledAt            *time.Time `json:"handledAt,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	Title                string     `json:"title"`
	Summary              string     `json:"summary"`
	DefinitionCode       string     `json:"definitionCode"`
	DefinitionName       string     `json:"definitionName"`
	InitiatorName        string     `json:"initiatorName"`
	InstanceStatus       string     `json:"instanceStatus"`
}

func (s *Service) ListMyTasks(ctx context.Context, q TaskQuery, pendingOnly bool) (httpx.PageResult[TaskItem], error) {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.PageResult[TaskItem]{}, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	offset, limit := q.Normalize()

	db := pgdb.DB(ctx).Table("wf_task AS t").
		Joins("JOIN wf_instance AS i ON i.id = t.instance_id AND i.deleted_at IS NULL").
		Where("t.deleted_at IS NULL AND t.assignee_id = ?", ident.UserID)

	if pendingOnly {
		db = db.Where("t.status = ?", wfapi.TaskPending)
	} else {
		db = db.Where("t.status NOT IN ?", []string{wfapi.TaskPending, wfapi.TaskWaiting})
		if st := strings.TrimSpace(q.Status); st != "" {
			db = db.Where("t.status = ?", st)
		}
	}

	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("i.title ILIKE ? OR i.definition_name ILIKE ? OR i.initiator_name ILIKE ?", like, like, like)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[TaskItem]{}, err
	}

	orderBy := "t.created_at DESC"
	if !pendingOnly {
		orderBy = "t.handled_at DESC NULLS LAST, t.created_at DESC"
	}

	var list []TaskItem
	err := db.Select(`
		t.id, t.instance_id, t.node_index, t.node_key, t.node_id, t.node_name, t.approve_mode,
		t.add_sign_type, t.assignee_id, t.assignee_name, t.original_assignee_name,
		t.status, t.comment, t.due_at, t.handled_at, t.created_at,
		i.title, i.summary, i.definition_code, i.definition_name, i.initiator_name, i.status AS instance_status
	`).Order(orderBy).Offset(offset).Limit(limit).Scan(&list).Error
	if err != nil {
		return httpx.PageResult[TaskItem]{}, err
	}
	if list == nil {
		list = []TaskItem{}
	}
	return httpx.PageResult[TaskItem]{List: list, Total: total}, nil
}

// ApproveTask 同意审批任务（支持前/后加签、或签/会签/比例会签/依次审批及 DAG 推进）。
func (s *Service) ApproveTask(ctx context.Context, taskID uuid.UUID, comment string) error {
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
		task, inst, err := s.loadPendingTask(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}

		now := time.Now()
		tx := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
			Updates(map[string]any{
				"status":     wfapi.TaskApproved,
				"comment":    comment,
				"handled_at": now,
			})
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.task_already_handled")
		}

		nodeID := taskNodeID(task)
		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			ID:           pgdb.NewID(),
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      nodeID,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionApprove,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
		}); err != nil {
			return err
		}

		// 1. 前加签子任务：全部前加签通过后，恢复父任务 waiting -> pending
		if task.AddSignType == wfapi.AddSignBefore && task.ParentTaskID != nil {
			var remaining int64
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", *task.ParentTaskID, wfapi.AddSignBefore, wfapi.TaskPending).
				Count(&remaining).Error; err != nil {
				return err
			}
			if remaining > 0 {
				return nil
			}
			var parent model.WfTask
			if err := pgdb.DB(txCtx).Where("id = ?", *task.ParentTaskID).First(&parent).Error; err != nil {
				return err
			}
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("id = ? AND status = ?", *task.ParentTaskID, wfapi.TaskWaiting).
				Update("status", wfapi.TaskPending).Error; err != nil {
				return err
			}
			parent.Status = wfapi.TaskPending
			s.notifyTaskAssigned(txCtx, inst, &parent, "【待审批】", "wf:todo:"+parent.ID.String()+":resume")
			return nil
		}

		// 2. 后加签子任务：若同父任务还有未完成的后加签子任务则继续等待，否则按原节点逻辑判断是否通过
		if task.AddSignType == wfapi.AddSignAfter && task.ParentTaskID != nil {
			var remaining int64
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status IN ?", *task.ParentTaskID, wfapi.AddSignAfter, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
				Count(&remaining).Error; err != nil {
				return err
			}
			if remaining > 0 {
				return nil
			}
		}

		// 3. 普通任务：检查自身是否挂载了待激活/进行中的后加签子任务
		if task.AddSignType == "" {
			var waitingAfterTasks []model.WfTask
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", task.ID, wfapi.AddSignAfter, wfapi.TaskWaiting).
				Find(&waitingAfterTasks).Error; err != nil {
				return err
			}
			if len(waitingAfterTasks) > 0 {
				if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
					Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", task.ID, wfapi.AddSignAfter, wfapi.TaskWaiting).
					Update("status", wfapi.TaskPending).Error; err != nil {
					return err
				}
				for i := range waitingAfterTasks {
					s.notifyTaskAssigned(txCtx, inst, &waitingAfterTasks[i], "【待审批】", "wf:todo:"+waitingAfterTasks[i].ID.String())
				}
				return nil
			}
			var pendingAfter int64
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", task.ID, wfapi.AddSignAfter, wfapi.TaskPending).
				Count(&pendingAfter).Error; err != nil {
				return err
			}
			if pendingAfter > 0 {
				return nil
			}
		}

		// 4. 评估当前审批节点的完成条件（any / all / percent / sequential）
		completed, err := s.evaluateNodeCompletion(txCtx, inst, task, nodeID, now)
		if err != nil {
			return err
		}
		if !completed {
			return nil
		}

		// 5. 节点完成，沿 DAG 出边推进
		graph := instanceGraph(inst)
		outgoing := engine.OutgoingEdges(graph, nodeID)
		nextIDs := make([]string, 0, len(outgoing))
		for _, e := range outgoing {
			nextIDs = append(nextIDs, e.To)
		}
		return s.advanceGraph(txCtx, inst, graph, nextIDs)
	})
}

func (s *Service) evaluateNodeCompletion(txCtx context.Context, inst *model.WfInstance, task *model.WfTask, nodeID string, now time.Time) (bool, error) {
	instanceID := inst.ID
	nodeScope := func(db *gorm.DB) *gorm.DB {
		return db.Where("instance_id = ? AND (node_id = ? OR (node_id = '' AND node_key = ?))", instanceID, nodeID, nodeID)
	}

	switch task.ApproveMode {
	case engine.ModeAll:
		var remaining int64
		if err := nodeScope(pgdb.DB(txCtx).Model(&model.WfTask{})).
			Where("status IN ?", []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Count(&remaining).Error; err != nil {
			return false, err
		}
		return remaining == 0, nil

	case engine.ModeSequential:
		// 查找下一位等待中的顺序审批人并激活
		var nextTask model.WfTask
		err := nodeScope(pgdb.DB(txCtx).Model(&model.WfTask{})).
			Where("add_sign_type = '' AND status = ?", wfapi.TaskWaiting).
			Order("seq_order ASC, created_at ASC").
			First(&nextTask).Error
		if err == nil {
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("id = ? AND status = ?", nextTask.ID, wfapi.TaskWaiting).
				Update("status", wfapi.TaskPending).Error; err != nil {
				return false, err
			}
			s.notifyTaskAssigned(txCtx, inst, &nextTask, "【待审批】", "wf:todo:"+nextTask.ID.String())
			return false, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return false, err
		}
		var remaining int64
		if err := nodeScope(pgdb.DB(txCtx).Model(&model.WfTask{})).
			Where("status IN ?", []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Count(&remaining).Error; err != nil {
			return false, err
		}
		return remaining == 0, nil

	case engine.ModePercent:
		percent := task.ApprovePercent
		if percent <= 0 {
			percent = 100
		}
		// 仅统计最近一次退回之后的本轮任务，防止历史退回轮次干扰比例
		var lastReturn model.WfHistory
		hasReturn := pgdb.DB(txCtx).
			Where("instance_id = ? AND action = ?", instanceID, wfapi.ActionReturn).
			Order("created_at DESC").
			First(&lastReturn).Error == nil

		baseQuery := func() *gorm.DB {
			q := nodeScope(pgdb.DB(txCtx).Model(&model.WfTask{})).
				Where("add_sign_type = '' AND status IN ?", []string{wfapi.TaskPending, wfapi.TaskApproved, wfapi.TaskWaiting})
			if hasReturn {
				q = q.Where("created_at >= ?", lastReturn.CreatedAt)
			}
			return q
		}
		var total, approved int64
		if err := baseQuery().Count(&total).Error; err != nil {
			return false, err
		}
		if err := baseQuery().Where("status = ?", wfapi.TaskApproved).Count(&approved).Error; err != nil {
			return false, err
		}
		if total > 0 && approved*100 >= total*int64(percent) {
			if err := nodeScope(pgdb.DB(txCtx).Model(&model.WfTask{})).
				Where("status IN ?", []string{wfapi.TaskPending, wfapi.TaskWaiting}).
				Updates(map[string]any{
					"status":     wfapi.TaskCancelled,
					"handled_at": now,
				}).Error; err != nil {
				return false, err
			}
			return true, nil
		}
		return false, nil

	default:
		// ModeAny 或签：取消同节点其余待办与等待任务
		if err := nodeScope(pgdb.DB(txCtx).Model(&model.WfTask{})).
			Where("id <> ? AND status IN ?", task.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{
				"status":     wfapi.TaskCancelled,
				"handled_at": now,
			}).Error; err != nil {
			return false, err
		}
		return true, nil
	}
}

// RejectTask 驳回审批任务（整个实例直接终结为 rejected，并在同事务内同步触发 BizHandler）。
func (s *Service) RejectTask(ctx context.Context, taskID uuid.UUID, comment string) error {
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
		task, inst, err := s.loadPendingTask(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}

		now := time.Now()
		tx := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
			Updates(map[string]any{
				"status":     wfapi.TaskRejected,
				"comment":    comment,
				"handled_at": now,
			})
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.task_already_handled")
		}

		// 取消该实例其余所有待办与等待任务
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND id <> ? AND status IN ?", inst.ID, task.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{
				"status":     wfapi.TaskCancelled,
				"handled_at": now,
			}).Error; err != nil {
			return err
		}

		instTx := pgdb.DB(txCtx).Model(&model.WfInstance{}).
			Where("id = ? AND version = ?", inst.ID, inst.Version).
			Updates(map[string]any{
				"status":             wfapi.StatusRejected,
				"active_nodes":       model.StringList{},
				"current_node_index": -1,
				"current_node_name":  "",
				"finished_at":        now,
				"version":            inst.Version + 1,
			})
		if instTx.Error != nil {
			return instTx.Error
		}
		if instTx.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.conflict")
		}

		uid := ident.UserID
		if err := s.appendHistory(txCtx, model.WfHistory{
			ID:           pgdb.NewID(),
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      taskNodeID(task),
			NodeName:     task.NodeName,
			Action:       wfapi.ActionReject,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      comment,
		}); err != nil {
			return err
		}

		// 同事务同步调用业务回调，失败回滚整个驳回事务
		if err := s.invokeBizHandler(txCtx, inst, wfapi.StatusRejected, comment); err != nil {
			return err
		}

		s.notifyResult(txCtx, inst, wfapi.StatusRejected, operatorName, comment)
		s.publishCompleted(txCtx, inst, wfapi.StatusRejected, comment)
		return nil
	})
}

// ReturnTask 退回到指定历史审批节点（取消当前全部待办/等待任务并在目标节点重新生成待办）。
func (s *Service) ReturnTask(ctx context.Context, taskID uuid.UUID, targetNodeID, comment string) error {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	targetNodeID = strings.TrimSpace(targetNodeID)
	if targetNodeID == "" {
		return httpx.BadRequestKey("workflow.return_target_required")
	}
	operatorName := strings.TrimSpace(ident.Nickname)
	if operatorName == "" {
		operatorName = ident.Username
	}
	comment = strings.TrimSpace(comment)

	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		task, inst, err := s.loadPendingTask(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}

		graph := instanceGraph(inst)
		curNodeID := taskNodeID(task)
		if targetNodeID == curNodeID {
			return httpx.BadRequestKey("workflow.return_target_invalid")
		}
		targetNode, ok := engine.FindNode(graph, targetNodeID)
		if !ok || targetNode.Type != engine.NodeApproval {
			return httpx.BadRequestKey("workflow.return_target_invalid")
		}

		// 校验目标节点是否在 allowRejectTo 白名单内，或为已走过的历史审批节点
		curNode, hasCur := engine.FindNode(graph, curNodeID)
		if hasCur && len(curNode.AllowRejectTo) > 0 {
			allowed := false
			for _, id := range curNode.AllowRejectTo {
				if id == targetNodeID {
					allowed = true
					break
				}
			}
			if !allowed {
				return httpx.BadRequestKey("workflow.return_target_not_allowed")
			}
		} else {
			var histCount int64
			if err := pgdb.DB(txCtx).Model(&model.WfHistory{}).
				Where("instance_id = ? AND node_key = ? AND action = ?", inst.ID, targetNodeID, wfapi.ActionApprove).
				Count(&histCount).Error; err != nil {
				return err
			}
			if histCount == 0 {
				return httpx.BadRequestKey("workflow.return_target_not_allowed")
			}
		}

		now := time.Now()
		tx := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
			Updates(map[string]any{
				"status":     wfapi.TaskReturned,
				"comment":    comment,
				"handled_at": now,
			})
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.task_already_handled")
		}

		// 取消当前实例其余全部 pending / waiting 任务
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND id <> ? AND status IN ?", inst.ID, task.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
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
			TaskID:       &task.ID,
			NodeKey:      curNodeID,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionReturn,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      "-> " + targetNode.Name + formatTransferComment(comment),
		}); err != nil {
			return err
		}

		return s.advanceGraph(txCtx, inst, graph, []string{targetNodeID})
	})
}

// AddSignTask 前加签 / 后加签。
func (s *Service) AddSignTask(ctx context.Context, taskID uuid.UUID, mode string, targetUserIDs []uuid.UUID, comment string) error {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	mode = strings.TrimSpace(mode)
	if mode != wfapi.AddSignBefore && mode != wfapi.AddSignAfter {
		return httpx.BadRequestKey("workflow.invalid_add_sign_mode")
	}
	cleanIDs := dedupeUUIDs(targetUserIDs)
	if len(cleanIDs) == 0 {
		return httpx.BadRequestKey("workflow.add_sign_users_required")
	}
	targets, err := s.org.FindActiveUsersByIDs(ctx, cleanIDs)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return httpx.NotFoundKey("workflow.target_user_not_found")
	}

	operatorName := strings.TrimSpace(ident.Nickname)
	if operatorName == "" {
		operatorName = ident.Username
	}
	comment = strings.TrimSpace(comment)

	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		task, inst, err := s.loadPendingTask(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}

		childStatus := wfapi.TaskPending
		if mode == wfapi.AddSignBefore {
			// 前加签：原任务挂起为 waiting，加签人先处理
			tx := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
				Update("status", wfapi.TaskWaiting)
			if tx.Error != nil {
				return tx.Error
			}
			if tx.RowsAffected == 0 {
				return httpx.ConflictKey("workflow.task_already_handled")
			}
		} else {
			// 后加签：子任务先置为 waiting，待当前审批人同意后激活
			childStatus = wfapi.TaskWaiting
		}

		parentID := task.ID
		nodeID := taskNodeID(task)
		children := make([]model.WfTask, 0, len(targets))
		names := make([]string, 0, len(targets))
		for i, u := range targets {
			names = append(names, u.DisplayName())
			children = append(children, model.WfTask{
				InstanceID:     inst.ID,
				NodeIndex:      task.NodeIndex,
				NodeKey:        task.NodeKey,
				NodeID:         nodeID,
				NodeName:       task.NodeName,
				ApproveMode:    task.ApproveMode,
				ApprovePercent: task.ApprovePercent,
				SeqOrder:       i + 1,
				ParentTaskID:   &parentID,
				AddSignType:    mode,
				AssigneeID:     u.ID,
				AssigneeName:   u.DisplayName(),
				Status:         childStatus,
			})
		}
		if err := pgdb.DB(txCtx).Create(&children).Error; err != nil {
			return err
		}
		if childStatus == wfapi.TaskPending {
			for i := range children {
				s.notifyTaskAssigned(txCtx, inst, &children[i], "【加签待审批】", "wf:todo:"+children[i].ID.String())
			}
		}

		uid := ident.UserID
		return s.appendHistory(txCtx, model.WfHistory{
			ID:           pgdb.NewID(),
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      nodeID,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionAddSign,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      "[" + mode + "] " + strings.Join(names, ", ") + formatTransferComment(comment),
		})
	})
}

// TransferTask 将当前待办任务转办给其他用户。
func (s *Service) TransferTask(ctx context.Context, taskID, targetUserID uuid.UUID, comment string) error {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	if targetUserID == ident.UserID {
		return httpx.BadRequestKey("workflow.transfer_self")
	}
	operatorName := strings.TrimSpace(ident.Nickname)
	if operatorName == "" {
		operatorName = ident.Username
	}
	comment = strings.TrimSpace(comment)

	target, err := s.org.FindUserByID(ctx, targetUserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.target_user_not_found")
		}
		return err
	}

	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		task, inst, err := s.loadPendingTask(txCtx, taskID, ident.UserID)
		if err != nil {
			return err
		}

		now := time.Now()
		tx := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("id = ? AND status = ?", task.ID, wfapi.TaskPending).
			Updates(map[string]any{
				"status":     wfapi.TaskTransferred,
				"comment":    comment,
				"handled_at": now,
			})
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.task_already_handled")
		}

		nodeID := taskNodeID(task)
		newTask := &model.WfTask{
			InstanceID:     inst.ID,
			NodeIndex:      task.NodeIndex,
			NodeKey:        task.NodeKey,
			NodeID:         nodeID,
			NodeName:       task.NodeName,
			ApproveMode:    task.ApproveMode,
			ApprovePercent: task.ApprovePercent,
			SeqOrder:       task.SeqOrder,
			ParentTaskID:   task.ParentTaskID,
			AddSignType:    task.AddSignType,
			AssigneeID:     target.ID,
			AssigneeName:   target.DisplayName(),
			Status:         wfapi.TaskPending,
			DueAt:          task.DueAt,
		}
		if err := pgdb.DB(txCtx).Create(newTask).Error; err != nil {
			return err
		}
		s.notifyTaskAssigned(txCtx, inst, newTask, "【转办待审批】", "wf:todo:"+newTask.ID.String())

		uid := ident.UserID
		return s.appendHistory(txCtx, model.WfHistory{
			ID:           pgdb.NewID(),
			InstanceID:   inst.ID,
			TaskID:       &task.ID,
			NodeKey:      nodeID,
			NodeName:     task.NodeName,
			Action:       wfapi.ActionTransfer,
			OperatorID:   &uid,
			OperatorName: operatorName,
			Comment:      "-> " + target.DisplayName() + formatTransferComment(comment),
		})
	})
}

func formatTransferComment(comment string) string {
	if comment == "" {
		return ""
	}
	return ": " + comment
}

func (s *Service) loadPendingTask(ctx context.Context, taskID, userID uuid.UUID) (*model.WfTask, *model.WfInstance, error) {
	var task model.WfTask
	if err := pgdb.DB(ctx).Where("id = ?", taskID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, httpx.NotFoundKey("workflow.task_not_found")
		}
		return nil, nil, err
	}
	if task.AssigneeID != userID {
		return nil, nil, httpx.ForbiddenKey("workflow.task_forbidden")
	}
	if task.Status != wfapi.TaskPending {
		return nil, nil, httpx.ConflictKey("workflow.task_already_handled")
	}

	var inst model.WfInstance
	if err := pgdb.DB(ctx).Where("id = ?", task.InstanceID).First(&inst).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, httpx.NotFoundKey("workflow.instance_not_found")
		}
		return nil, nil, err
	}
	if inst.Status != wfapi.StatusPending {
		return nil, nil, httpx.BadRequestKey("workflow.instance_finished")
	}
	return &task, &inst, nil
}

func instanceGraph(inst *model.WfInstance) model.WorkflowGraph {
	if !inst.GraphSnapshot.IsEmpty() {
		return inst.GraphSnapshot
	}
	return engine.LinearNodesToGraph(inst.NodesSnapshot)
}

func taskNodeID(t *model.WfTask) string {
	if t.NodeID != "" {
		return t.NodeID
	}
	return t.NodeKey
}

// advanceGraph DAG 推进引擎：从一组起始节点 ID 开始执行，直到遇到需要人工审批的节点或到达 end 终结。
func (s *Service) advanceGraph(txCtx context.Context, inst *model.WfInstance, graph model.WorkflowGraph, startNodeIDs []string) error {
	queue := append([]string{}, startNodeIDs...)
	formData := map[string]any(inst.FormData)
	nodeOrderIndex := make(map[string]int, len(graph.Nodes))
	for i, n := range graph.Nodes {
		nodeOrderIndex[n.ID] = i
	}

	stepsGuard := 0
	for len(queue) > 0 && stepsGuard < 500 {
		stepsGuard++
		nodeID := queue[0]
		queue = queue[1:]

		node, ok := engine.FindNode(graph, nodeID)
		if !ok {
			continue
		}

		switch node.Type {
		case engine.NodeStart:
			for _, e := range engine.OutgoingEdges(graph, node.ID) {
				queue = append(queue, e.To)
			}

		case engine.NodeExclusiveGateway:
			edge, err := engine.MatchExclusiveEdge(graph, node.ID, formData)
			if err != nil {
				return err
			}
			queue = append(queue, edge.To)

		case engine.NodeParallelGateway:
			// 汇聚网关：检查是否仍有其他能到达本汇聚节点的活跃任务（pending / waiting）
			if len(engine.IncomingEdges(graph, node.ID)) > 1 {
				var activeTasks []model.WfTask
				if err := pgdb.DB(txCtx).
					Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
					Find(&activeTasks).Error; err != nil {
					return err
				}
				waitingOtherBranch := false
				for i := range activeTasks {
					tNodeID := taskNodeID(&activeTasks[i])
					if tNodeID != node.ID && engine.CanReach(graph, tNodeID, node.ID) {
						waitingOtherBranch = true
						break
					}
				}
				if waitingOtherBranch {
					continue
				}
			}
			for _, e := range engine.OutgoingEdges(graph, node.ID) {
				queue = append(queue, e.To)
			}

		case engine.NodeCC:
			recipients, err := s.resolveGraphAssignees(txCtx, *node, inst)
			if err != nil {
				return err
			}
			if len(recipients) > 0 {
				ccs := make([]model.WfCC, 0, len(recipients))
				names := make([]string, 0, len(recipients))
				for _, u := range recipients {
					names = append(names, u.DisplayName())
					ccs = append(ccs, model.WfCC{
						ID:         pgdb.NewID(),
						InstanceID: inst.ID,
						NodeID:     node.ID,
						NodeName:   node.Name,
						UserID:     u.ID,
						UserName:   u.DisplayName(),
						IsRead:     false,
					})
				}
				if err := pgdb.DB(txCtx).Create(&ccs).Error; err != nil {
					return err
				}
				for i := range ccs {
					s.notifyCC(txCtx, inst, &ccs[i])
				}
				if err := s.appendHistory(txCtx, model.WfHistory{
					ID:           pgdb.NewID(),
					InstanceID:   inst.ID,
					NodeKey:      node.ID,
					NodeName:     node.Name,
					Action:       wfapi.ActionCC,
					OperatorName: "system",
					Comment:      strings.Join(names, ", "),
				}); err != nil {
					return err
				}
			}
			for _, e := range engine.OutgoingEdges(graph, node.ID) {
				queue = append(queue, e.To)
			}

		case engine.NodeApproval:
			assignees, err := s.resolveGraphAssignees(txCtx, *node, inst)
			if err != nil {
				return err
			}

			// 去重：审批人与发起人相同
			if node.DedupeInitiator && len(assignees) > 0 {
				filtered := filterOutAssignee(assignees, inst.InitiatorID)
				if len(filtered) == 0 {
					if err := s.appendHistory(txCtx, model.WfHistory{
						ID:           pgdb.NewID(),
						InstanceID:   inst.ID,
						NodeKey:      node.ID,
						NodeName:     node.Name,
						Action:       wfapi.ActionAutoPass,
						OperatorName: "system",
						Comment:      "dedupe_initiator_skipped",
					}); err != nil {
						return err
					}
					for _, e := range engine.OutgoingEdges(graph, node.ID) {
						queue = append(queue, e.To)
					}
					continue
				}
				assignees = filtered
			}

			// 去重：与上一审批节点审批人相同
			if node.DedupeAdjacent && len(assignees) > 0 {
				var lastApprove model.WfHistory
				if err := pgdb.DB(txCtx).
					Where("instance_id = ? AND action = ?", inst.ID, wfapi.ActionApprove).
					Order("created_at DESC").
					First(&lastApprove).Error; err == nil && lastApprove.OperatorID != nil {
					filtered := filterOutAssignee(assignees, *lastApprove.OperatorID)
					if len(filtered) == 0 {
						if err := s.appendHistory(txCtx, model.WfHistory{
							ID:           pgdb.NewID(),
							InstanceID:   inst.ID,
							NodeKey:      node.ID,
							NodeName:     node.Name,
							Action:       wfapi.ActionAutoPass,
							OperatorName: "system",
							Comment:      "dedupe_adjacent_skipped",
						}); err != nil {
							return err
						}
						for _, e := range engine.OutgoingEdges(graph, node.ID) {
							queue = append(queue, e.To)
						}
						continue
					}
					assignees = filtered
				}
			}

			// 空审批人策略
			if len(assignees) == 0 {
				switch node.EmptyStrategy {
				case engine.EmptyReject:
					return httpx.BadRequestKey("workflow.no_approver", node.Name)
				case engine.EmptyAssignAdmin:
					admins, err := s.org.FindAdminUsers(txCtx)
					if err != nil {
						return err
					}
					if len(admins) == 0 {
						return httpx.BadRequestKey("workflow.no_approver", node.Name)
					}
					assignees = admins
				default:
					if err := s.appendHistory(txCtx, model.WfHistory{
						ID:           pgdb.NewID(),
						InstanceID:   inst.ID,
						NodeKey:      node.ID,
						NodeName:     node.Name,
						Action:       wfapi.ActionAutoPass,
						OperatorName: "system",
						Comment:      "empty_approver_skipped",
					}); err != nil {
						return err
					}
					for _, e := range engine.OutgoingEdges(graph, node.ID) {
						queue = append(queue, e.To)
					}
					continue
				}
			}

			// 创建待办任务（含委托代理路由与超时时间计算）
			mode := node.ApproveMode
			if mode == "" {
				mode = engine.ModeAny
			}
			now := time.Now()
			var dueAt *time.Time
			if node.TimeoutHours > 0 {
				d := now.Add(time.Duration(node.TimeoutHours) * time.Hour)
				dueAt = &d
			}

			tasks := make([]model.WfTask, 0, len(assignees))
			for i, a := range assignees {
				assigneeID := a.ID
				assigneeName := a.DisplayName()
				var origID *uuid.UUID
				origName := ""

				if del, err := s.resolveActiveDelegate(txCtx, a.ID, inst.BizType, now); err == nil && del != nil && del.DelegateeID != a.ID {
					oid := a.ID
					origID = &oid
					origName = a.DisplayName()
					assigneeID = del.DelegateeID
					assigneeName = del.DelegateeName
					if err := s.appendHistory(txCtx, model.WfHistory{
						ID:           pgdb.NewID(),
						InstanceID:   inst.ID,
						NodeKey:      node.ID,
						NodeName:     node.Name,
						Action:       wfapi.ActionDelegate,
						OperatorID:   &oid,
						OperatorName: origName,
						Comment:      "-> " + assigneeName,
					}); err != nil {
						return err
					}
				}

				status := wfapi.TaskPending
				if mode == engine.ModeSequential && i > 0 {
					status = wfapi.TaskWaiting
				}

				tasks = append(tasks, model.WfTask{
					InstanceID:           inst.ID,
					NodeIndex:            nodeOrderIndex[node.ID],
					NodeKey:              node.ID,
					NodeID:               node.ID,
					NodeName:             node.Name,
					ApproveMode:          mode,
					ApprovePercent:       node.ApprovePercent,
					SeqOrder:             i + 1,
					AssigneeID:           assigneeID,
					AssigneeName:         assigneeName,
					OriginalAssigneeID:   origID,
					OriginalAssigneeName: origName,
					Status:               status,
					DueAt:                dueAt,
				})
			}
			if err := pgdb.DB(txCtx).Create(&tasks).Error; err != nil {
				return err
			}
			for i := range tasks {
				if tasks[i].Status == wfapi.TaskPending {
					s.notifyTaskAssigned(txCtx, inst, &tasks[i], "【待审批】", "wf:todo:"+tasks[i].ID.String())
				}
			}

		case engine.NodeEnd:
			// 到达结束节点，继续消化队列后统一检查是否还有其他并行分支的活跃任务
		}
	}

	// 检查实例当前是否还有活跃任务（pending / waiting）
	var activeTasks []model.WfTask
	if err := pgdb.DB(txCtx).
		Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
		Order("node_index ASC, created_at ASC").
		Find(&activeTasks).Error; err != nil {
		return err
	}

	if len(activeTasks) > 0 {
		seenNode := make(map[string]bool)
		activeNodeIDs := make([]string, 0)
		activeNodeNames := make([]string, 0)
		firstIdx := activeTasks[0].NodeIndex
		for i := range activeTasks {
			nid := taskNodeID(&activeTasks[i])
			if !seenNode[nid] {
				seenNode[nid] = true
				activeNodeIDs = append(activeNodeIDs, nid)
				activeNodeNames = append(activeNodeNames, activeTasks[i].NodeName)
			}
		}
		joinedName := strings.Join(activeNodeNames, " / ")
		if len(joinedName) > 128 {
			joinedName = joinedName[:128]
		}
		tx := pgdb.DB(txCtx).Model(&model.WfInstance{}).
			Where("id = ? AND version = ?", inst.ID, inst.Version).
			Updates(map[string]any{
				"active_nodes":       model.StringList(activeNodeIDs),
				"current_node_index": firstIdx,
				"current_node_name":  joinedName,
				"status":             wfapi.StatusPending,
				"version":            inst.Version + 1,
			})
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected == 0 {
			return httpx.ConflictKey("workflow.conflict")
		}
		inst.ActiveNodes = model.StringList(activeNodeIDs)
		inst.CurrentNodeIndex = firstIdx
		inst.CurrentNodeName = joinedName
		inst.Status = wfapi.StatusPending
		inst.Version++
		return nil
	}

	// 所有分支均已完成/跳过 -> 审批通过
	now := time.Now()
	tx := pgdb.DB(txCtx).Model(&model.WfInstance{}).
		Where("id = ? AND version = ?", inst.ID, inst.Version).
		Updates(map[string]any{
			"status":             wfapi.StatusApproved,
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
	inst.Status = wfapi.StatusApproved
	inst.ActiveNodes = model.StringList{}
	inst.CurrentNodeIndex = -1
	inst.CurrentNodeName = ""
	inst.FinishedAt = &now
	inst.Version++

	// 同事务同步调用业务回调，失败则回滚整个审批事务
	if err := s.invokeBizHandler(txCtx, inst, wfapi.StatusApproved, ""); err != nil {
		return err
	}

	s.notifyResult(txCtx, inst, wfapi.StatusApproved, "", "")
	s.publishCompleted(txCtx, inst, wfapi.StatusApproved, "")
	return nil
}

func (s *Service) resolveGraphAssignees(ctx context.Context, node model.GraphNode, inst *model.WfInstance) ([]Assignee, error) {
	var customFn wfapi.ApproverResolverFunc
	if node.ApproverType == engine.ApproverCustomResolver {
		customFn, _ = s.getApproverResolver(node.ResolverKey)
	}
	return s.org.ResolveGraphNodeAssignees(ctx, node, map[string]any(inst.FormData), inst.InitiatorID, inst.InitiatorDeptID, customFn)
}

func filterOutAssignee(list []Assignee, excludeID uuid.UUID) []Assignee {
	out := make([]Assignee, 0, len(list))
	for _, a := range list {
		if a.ID != excludeID {
			out = append(out, a)
		}
	}
	return out
}

func (s *Service) appendHistory(ctx context.Context, h model.WfHistory) error {
	if h.ID == uuid.Nil {
		h.ID = pgdb.NewID()
	}
	return pgdb.DB(ctx).Create(&h).Error
}

func (s *Service) publishCompleted(ctx context.Context, inst *model.WfInstance, status, comment string) {
	if s.k == nil || s.k.Events == nil {
		return
	}
	s.k.Events.PublishAfterCommit(ctx, wfapi.TopicCompleted, wfapi.CompletedEvent{
		InstanceID: inst.ID,
		BizType:    inst.BizType,
		BizID:      inst.BizID,
		Status:     status,
		Comment:    comment,
		FormData:   map[string]any(inst.FormData),
	})
}
