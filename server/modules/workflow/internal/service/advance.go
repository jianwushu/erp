package service

import (
	"context"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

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
			// 汇聚网关：检查是否仍有其他能到达本汇聚节点的活跃任务（DB）或待推进支路（queue）
			if len(engine.IncomingEdges(graph, node.ID)) > 1 {
				waitingOtherBranch := false
				for _, qID := range queue {
					if qID != node.ID && engine.CanReach(graph, qID, node.ID) {
						waitingOtherBranch = true
						break
					}
				}
				if waitingOtherBranch {
					continue
				}
				var activeTasks []model.WfTask
				if err := pgdb.DB(txCtx).
					Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
					Find(&activeTasks).Error; err != nil {
					return err
				}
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
