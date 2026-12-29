package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// advanceFrom 在同一事务内从指定分支的 node 开始沿结构化流程树向下推进，
// 直到遇到需要人工审批的节点（创建待办任务）或全部活跃分支结束（进入终态 approved）。
func (s *Service) advanceFrom(txCtx context.Context, inst *model.WfInstance, idx *engine.NodeIndex, branchPath string, node *model.FlowNode, operatorID uuid.UUID, operatorName string) error {
	cur := node
	for cur != nil {
		switch cur.Type {
		case wfapi.NodeStart:
			cur = cur.Next

		case wfapi.NodeCondition:
			br := engine.MatchConditionBranch(cur, inst.FormData)
			if br != nil && br.Next != nil {
				cur = br.Next
			} else {
				cur = s.nextNode(idx, cur)
			}

		case wfapi.NodeParallel:
			// 并行分叉：移除当前父分支，派生所有子分支
			s.removeBranch(inst, branchPath)
			for i := range cur.Branches {
				if inst.Status != wfapi.StatusRunning {
					return nil
				}
				br := &cur.Branches[i]
				childPath := engine.ChildBranchPath(branchPath, cur.ID, br.ID)
				if br.Next != nil {
					s.upsertBranch(inst, model.ActiveBranch{Path: childPath, NodeID: br.Next.ID, Status: "active"})
					if err := s.advanceFrom(txCtx, inst, idx, childPath, br.Next, operatorID, operatorName); err != nil {
						return err
					}
				} else {
					s.upsertBranch(inst, model.ActiveBranch{Path: childPath, NodeID: cur.ID, Status: "waiting_join"})
				}
			}
			if inst.Status != wfapi.StatusRunning {
				return nil
			}
			// 检查是否全部子分支已在本次推进中全部到达汇合点
			return s.tryJoinParallel(txCtx, inst, idx, branchPath, cur, operatorID, operatorName)

		case wfapi.NodeCC:
			users, err := s.resolveUsers(txCtx, inst, cur)
			if err != nil {
				return err
			}
			var ccNames []string
			for _, u := range users {
				cc := model.WfCC{
					InstanceID: inst.ID,
					NodeID:     cur.ID,
					NodeName:   cur.Name,
					UserID:     u.id,
					UserName:   u.name,
				}
				if err := pgdb.DB(txCtx).Create(&cc).Error; err != nil {
					return err
				}
				ccNames = append(ccNames, u.name)
				s.publishNotify(txCtx, notifyEvent{
					UserIDs:   []uuid.UUID{u.id},
					Title:     fmt.Sprintf("收到抄送：%s", inst.Title),
					Content:   fmt.Sprintf("%s 发起的「%s」已抄送给您", inst.InitiatorName, inst.DefName),
					ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
					DedupKey:  fmt.Sprintf("wf:cc:%s", cc.ID),
					BizID:     &inst.ID,
				})
			}
			if len(ccNames) > 0 {
				if err := s.appendHistory(txCtx, model.WfHistory{
					InstanceID:   inst.ID,
					NodeID:       cur.ID,
					NodeName:     cur.Name,
					Action:       wfapi.ActionCC,
					OperatorName: "系统",
					TargetInfo:   strings.Join(ccNames, "、"),
				}); err != nil {
					return err
				}
			}
			cur = s.nextNode(idx, cur)

		case wfapi.NodeService:
			// 自动业务节点：同事务执行已注册 NodePreset.OnEnter，然后自动流转
			if preset, ok := s.getNodePreset(cur.PresetKey); ok && preset.OnEnter != nil {
				if err := preset.OnEnter(txCtx, s.buildNodeHookEvent(inst, cur, operatorID, operatorName, "")); err != nil {
					return err
				}
			}
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID:   inst.ID,
				NodeID:       cur.ID,
				NodeName:     cur.Name,
				Action:       wfapi.ActionService,
				OperatorName: "系统",
				TargetInfo:   cur.PresetKey,
			}); err != nil {
				return err
			}
			cur = s.nextNode(idx, cur)

		case wfapi.NodeApprove:
			// 进入审批节点前触发业务节点 OnEnter 钩子
			if cur.PresetKey != "" {
				if preset, ok := s.getNodePreset(cur.PresetKey); ok && preset.OnEnter != nil {
					if err := preset.OnEnter(txCtx, s.buildNodeHookEvent(inst, cur, operatorID, operatorName, "")); err != nil {
						return err
					}
				}
			}

			users, err := s.resolveUsers(txCtx, inst, cur)
			if err != nil {
				return err
			}
			// 发起人去重 / 相邻去重
			if len(users) == 1 && cur.DedupeInitiator && users[0].id == inst.InitiatorID {
				if err := s.appendHistory(txCtx, model.WfHistory{
					InstanceID:   inst.ID,
					NodeID:       cur.ID,
					NodeName:     cur.Name,
					Action:       wfapi.ActionAutoPass,
					OperatorName: "系统",
					Comment:      "审批人与发起人相同，自动通过",
				}); err != nil {
					return err
				}
				if err := s.triggerNodeApproved(txCtx, inst, cur, operatorID, operatorName, "自动通过"); err != nil {
					return err
				}
				cur = s.nextNode(idx, cur)
				continue
			}

			if len(users) == 0 {
				switch cur.EmptyAction {
				case wfapi.EmptyReject:
					if err := s.triggerNodeRejected(txCtx, inst, cur, operatorID, "系统", "节点无可用审批人，自动驳回"); err != nil {
						return err
					}
					return s.finishInstance(txCtx, inst, wfapi.StatusRejected, operatorID, "系统", "节点无可用审批人，自动驳回")
				case wfapi.EmptyAssignAdmin:
					admins, aerr := s.resolveAdmins(txCtx)
					if aerr != nil {
						return aerr
					}
					if len(admins) == 0 {
						return httpx.BadRequest(fmt.Sprintf("审批节点「%s」未找到可用审批人或兜底管理员", cur.Name))
					}
					users = admins
				default:
					// auto_pass
					if err := s.appendHistory(txCtx, model.WfHistory{
						InstanceID:   inst.ID,
						NodeID:       cur.ID,
						NodeName:     cur.Name,
						Action:       wfapi.ActionAutoPass,
						OperatorName: "系统",
						Comment:      "无可用审批人，自动通过",
					}); err != nil {
						return err
					}
					if err := s.triggerNodeApproved(txCtx, inst, cur, operatorID, operatorName, "自动通过"); err != nil {
						return err
					}
					cur = s.nextNode(idx, cur)
					continue
				}
			}

			// 创建待办任务（含代理替换）
			mode := cur.MultiMode
			if mode == "" {
				mode = wfapi.ModeAny
			}
			var dueAt *time.Time
			if cur.TimeoutHours > 0 {
				t := time.Now().Add(time.Duration(cur.TimeoutHours) * time.Hour)
				dueAt = &t
			}
			for i, u := range users {
				actualID, actualName, origID, origName := s.applyDelegate(txCtx, u.id, u.name, inst.DefCode)
				taskStatus := wfapi.TaskPending
				taskDueAt := dueAt
				if mode == wfapi.ModeSequential && i > 0 {
					taskStatus = wfapi.TaskWaiting
					// 依次审批的等待中任务不提前起算超时，待前序通过激活时再计算 due_at
					taskDueAt = nil
				}
				task := model.WfTask{
					InstanceID:           inst.ID,
					BranchPath:           branchPath,
					NodeID:               cur.ID,
					NodeName:             cur.Name,
					NodePreset:           cur.PresetKey,
					TaskType:             wfapi.TaskTypeApprove,
					ApproveMode:          mode,
					ApprovePercent:       cur.PassThreshold,
					SeqOrder:             i + 1,
					AssigneeID:           actualID,
					AssigneeName:         actualName,
					OriginalAssigneeID:   origID,
					OriginalAssigneeName: origName,
					Status:               taskStatus,
					DueAt:                taskDueAt,
				}
				if err := pgdb.DB(txCtx).Create(&task).Error; err != nil {
					return err
				}
				if taskStatus == wfapi.TaskPending {
					s.publishNotify(txCtx, notifyEvent{
						UserIDs:   []uuid.UUID{actualID},
						Title:     fmt.Sprintf("待您审批：%s", inst.Title),
						Content:   fmt.Sprintf("%s 发起的「%s」流转至「%s」", inst.InitiatorName, inst.DefName, cur.Name),
						ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
						DedupKey:  fmt.Sprintf("wf:todo:%s", task.ID),
						BizID:     &inst.ID,
					})
				}
			}
			s.upsertBranch(inst, model.ActiveBranch{Path: branchPath, NodeID: cur.ID, Status: "active"})
			return s.syncInstanceActiveSummary(txCtx, inst, idx)

		default:
			cur = s.nextNode(idx, cur)
		}
	}

	// 当前分支已走完：如果是并行子分支，标记等待汇合并尝试汇合
	if parentPath, parallelID, ok := parseParallelBranch(branchPath); ok {
		s.upsertBranch(inst, model.ActiveBranch{Path: branchPath, NodeID: parallelID, Status: "waiting_join"})
		pNode := idx.Nodes[parallelID]
		return s.tryJoinParallel(txCtx, inst, idx, parentPath, pNode, operatorID, operatorName)
	}

	// 主干已走完，移除分支；若无其他活跃分支，流程通过
	s.removeBranch(inst, branchPath)
	if len(inst.ActiveBranches) == 0 {
		return s.finishInstance(txCtx, inst, wfapi.StatusApproved, operatorID, operatorName, "")
	}
	return s.syncInstanceActiveSummary(txCtx, inst, idx)
}

func (s *Service) nextNode(idx *engine.NodeIndex, cur *model.FlowNode) *model.FlowNode {
	if cur.Next != nil {
		return cur.Next
	}
	if owner := idx.OwnerBranch[cur.ID]; owner != nil {
		if owner.Type == wfapi.NodeParallel {
			// 并行子分支末尾返回 nil，交由 advanceFrom 末尾逻辑触发汇合
			return nil
		}
		// 条件分支末尾自动回到条件容器的后继
		return idx.ParentAfter[cur.ID]
	}
	return nil
}

func (s *Service) tryJoinParallel(txCtx context.Context, inst *model.WfInstance, idx *engine.NodeIndex, parentPath string, pNode *model.FlowNode, operatorID uuid.UUID, operatorName string) error {
	if pNode == nil {
		return nil
	}
	prefix := parentPath + "/" + pNode.ID + ":"
	waiting := 0
	for _, b := range inst.ActiveBranches {
		if strings.HasPrefix(b.Path, prefix) {
			if b.Status != "waiting_join" {
				return s.syncInstanceActiveSummary(txCtx, inst, idx)
			}
			waiting++
		}
	}
	if waiting < len(pNode.Branches) {
		return s.syncInstanceActiveSummary(txCtx, inst, idx)
	}
	// 全部子分支到齐：清理子分支，沿父分支继续推进 pNode.Next
	filtered := make(model.ActiveBranches, 0, len(inst.ActiveBranches))
	for _, b := range inst.ActiveBranches {
		if !strings.HasPrefix(b.Path, prefix) {
			filtered = append(filtered, b)
		}
	}
	inst.ActiveBranches = filtered
	return s.advanceFrom(txCtx, inst, idx, parentPath, s.nextNode(idx, pNode), operatorID, operatorName)
}

func parseParallelBranch(branchPath string) (parentPath, parallelID string, ok bool) {
	lastSlash := strings.LastIndex(branchPath, "/")
	if lastSlash <= 0 {
		return "", "", false
	}
	seg := branchPath[lastSlash+1:]
	colon := strings.Index(seg, ":")
	if colon <= 0 {
		return "", "", false
	}
	return branchPath[:lastSlash], seg[:colon], true
}

func (s *Service) upsertBranch(inst *model.WfInstance, br model.ActiveBranch) {
	for i := range inst.ActiveBranches {
		if inst.ActiveBranches[i].Path == br.Path {
			inst.ActiveBranches[i] = br
			return
		}
	}
	inst.ActiveBranches = append(inst.ActiveBranches, br)
}

func (s *Service) removeBranch(inst *model.WfInstance, path string) {
	out := make(model.ActiveBranches, 0, len(inst.ActiveBranches))
	for _, b := range inst.ActiveBranches {
		if b.Path != path {
			out = append(out, b)
		}
	}
	inst.ActiveBranches = out
}

func (s *Service) syncInstanceActiveSummary(txCtx context.Context, inst *model.WfInstance, idx *engine.NodeIndex) error {
	var names []string
	seen := make(map[string]bool)
	for _, b := range inst.ActiveBranches {
		if b.Status != "active" {
			continue
		}
		if n := idx.Nodes[b.NodeID]; n != nil && !seen[n.Name] {
			seen[n.Name] = true
			names = append(names, n.Name)
		}
	}
	inst.CurrentNodeNames = strings.Join(names, "、")
	inst.LockVersion++
	return pgdb.DB(txCtx).Save(inst).Error
}

// finishInstance 将实例推进至终态，并在同一数据库事务内同步调用 BizHandler。
func (s *Service) finishInstance(txCtx context.Context, inst *model.WfInstance, status string, operatorID uuid.UUID, operatorName, comment string) error {
	now := time.Now()
	inst.Status = status
	inst.ActiveBranches = nil
	inst.CurrentNodeNames = ""
	inst.FinishedAt = &now
	if inst.StartedAt != nil {
		inst.DurationSec = int64(now.Sub(*inst.StartedAt).Seconds())
	}
	inst.LockVersion++

	// 取消剩余未完成任务
	if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
		Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
		Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
		return err
	}
	if err := pgdb.DB(txCtx).Save(inst).Error; err != nil {
		return err
	}

	// 同事务同步回调业务模块
	if h := s.getBizHandler(inst.BizType); h != nil {
		ev := wfapi.CompletedEvent{
			InstanceID:   inst.ID,
			DefCode:      inst.DefCode,
			BizType:      inst.BizType,
			BizID:        inst.BizID,
			Status:       status,
			Comment:      comment,
			OperatorID:   operatorID,
			OperatorName: operatorName,
			FormData:     inst.FormData,
		}
		var err error
		switch status {
		case wfapi.StatusApproved:
			err = h.OnApproved(txCtx, ev)
		case wfapi.StatusRejected:
			err = h.OnRejected(txCtx, ev)
		case wfapi.StatusWithdrawn:
			err = h.OnWithdrawn(txCtx, ev)
		case wfapi.StatusTerminated:
			err = h.OnTerminated(txCtx, ev)
		}
		if err != nil {
			return err
		}
	}

	// 通知发起人结果
	if status == wfapi.StatusApproved || status == wfapi.StatusRejected {
		label := "已通过"
		if status == wfapi.StatusRejected {
			label = "已驳回"
		}
		s.publishNotify(txCtx, notifyEvent{
			UserIDs:   []uuid.UUID{inst.InitiatorID},
			Title:     fmt.Sprintf("审批%s：%s", label, inst.Title),
			Content:   fmt.Sprintf("您发起的「%s」%s", inst.DefName, label),
			ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
			DedupKey:  fmt.Sprintf("wf:result:%s:%s", inst.ID, status),
			BizID:     &inst.ID,
		})
	}
	return nil
}

func (s *Service) buildNodeHookEvent(inst *model.WfInstance, n *model.FlowNode, operatorID uuid.UUID, operatorName, comment string) wfapi.NodeHookEvent {
	return wfapi.NodeHookEvent{
		InstanceID:   inst.ID,
		DefCode:      inst.DefCode,
		BizType:      inst.BizType,
		BizID:        inst.BizID,
		NodeID:       n.ID,
		NodeName:     n.Name,
		PresetKey:    n.PresetKey,
		BizConfig:    n.BizConfig,
		FormData:     inst.FormData,
		OperatorID:   operatorID,
		OperatorName: operatorName,
		Comment:      comment,
	}
}

func (s *Service) triggerNodeApproved(txCtx context.Context, inst *model.WfInstance, n *model.FlowNode, operatorID uuid.UUID, operatorName, comment string) error {
	if n == nil || n.PresetKey == "" {
		return nil
	}
	if preset, ok := s.getNodePreset(n.PresetKey); ok && preset.OnApproved != nil {
		return preset.OnApproved(txCtx, s.buildNodeHookEvent(inst, n, operatorID, operatorName, comment))
	}
	return nil
}

func (s *Service) triggerNodeRejected(txCtx context.Context, inst *model.WfInstance, n *model.FlowNode, operatorID uuid.UUID, operatorName, comment string) error {
	if n == nil || n.PresetKey == "" {
		return nil
	}
	if preset, ok := s.getNodePreset(n.PresetKey); ok && preset.OnRejected != nil {
		return preset.OnRejected(txCtx, s.buildNodeHookEvent(inst, n, operatorID, operatorName, comment))
	}
	return nil
}

// ==================== 审批人解析与代理 ====================

type resolvedUser struct {
	id   uuid.UUID
	name string
}

func (s *Service) resolveUsers(ctx context.Context, inst *model.WfInstance, n *model.FlowNode) ([]resolvedUser, error) {
	if n.Approver == nil {
		return nil, nil
	}
	a := n.Approver
	var ids []uuid.UUID

	switch a.Type {
	case wfapi.ApproverUser:
		ids = parseUUIDs(a.UserIDs)
	case wfapi.ApproverRole:
		roleIDs := parseUUIDs(a.RoleIDs)
		if len(roleIDs) > 0 && s.org != nil {
			var err error
			ids, err = s.org.UserIDsByRoleIDs(ctx, roleIDs)
			if err != nil {
				return nil, err
			}
		}
	case wfapi.ApproverDeptLeader:
		if inst.InitiatorDeptID != nil && s.org != nil {
			chain, err := s.org.DeptChain(ctx, *inst.InitiatorDeptID)
			if err != nil {
				return nil, err
			}
			lvl := a.LeaderLevel
			if lvl <= 0 {
				lvl = 1
			}
			for i := lvl - 1; i < len(chain); i++ {
				if chain[i].LeaderUserID != nil && *chain[i].LeaderUserID != uuid.Nil {
					ids = []uuid.UUID{*chain[i].LeaderUserID}
					break
				}
			}
		}
	case wfapi.ApproverMultiDeptLeader:
		if inst.InitiatorDeptID != nil && s.org != nil {
			chain, err := s.org.DeptChain(ctx, *inst.InitiatorDeptID)
			if err != nil {
				return nil, err
			}
			lvl := a.LeaderLevel
			if lvl <= 0 {
				lvl = 1
			}
			for i := lvl - 1; i < len(chain); i++ {
				if chain[i].LeaderUserID != nil && *chain[i].LeaderUserID != uuid.Nil {
					ids = append(ids, *chain[i].LeaderUserID)
				}
			}
		}
	case wfapi.ApproverFormField:
		if v, ok := inst.FormData[a.FormField]; ok {
			ids = extractUUIDsFromAny(v)
		}
	case wfapi.ApproverCustomResolver:
		if r, ok := s.getApproverResolver(a.ResolverKey); ok && r.Resolve != nil {
			var err error
			ids, err = r.Resolve(ctx, inst.FormData, inst.InitiatorID, a.ResolverParams)
			if err != nil {
				return nil, err
			}
		}
	case wfapi.ApproverInitiatorSelf:
		if picked := inst.SelfAssignees[n.ID]; len(picked) > 0 {
			ids = parseUUIDs(picked)
		} else {
			ids = []uuid.UUID{inst.InitiatorID}
		}
	}

	return s.hydrateUsers(ctx, dedupeUUIDs(ids))
}

func (s *Service) resolveAdmins(ctx context.Context) ([]resolvedUser, error) {
	if s.org == nil {
		return nil, httpx.BadRequest("节点无审批人且未配置组织目录")
	}
	ids, err := s.org.AdminUserIDs(ctx)
	if err != nil {
		return nil, err
	}
	return s.hydrateUsers(ctx, ids)
}

func (s *Service) hydrateUsers(ctx context.Context, ids []uuid.UUID) ([]resolvedUser, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if s.org == nil {
		out := make([]resolvedUser, 0, len(ids))
		for _, id := range ids {
			out = append(out, resolvedUser{id: id, name: id.String()[:8]})
		}
		return out, nil
	}
	briefs, err := s.org.ActiveUsersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]resolvedUser, 0, len(briefs))
	for _, b := range briefs {
		name := b.Nickname
		if name == "" {
			name = b.Username
		}
		out = append(out, resolvedUser{id: b.ID, name: name})
	}
	return out, nil
}

func (s *Service) applyDelegate(ctx context.Context, uid uuid.UUID, uname, defCode string) (uuid.UUID, string, *uuid.UUID, string) {
	now := time.Now()
	var rule model.WfDelegate
	err := pgdb.DB(ctx).
		Where("delegator_id = ? AND status = 1 AND start_at <= ? AND end_at >= ? AND (def_code = '' OR def_code = ?)", uid, now, now, defCode).
		Order("def_code DESC, created_at DESC").
		First(&rule).Error
	if err != nil || rule.DelegateeID == uuid.Nil || rule.DelegateeID == uid {
		return uid, uname, nil, ""
	}
	orig := uid
	return rule.DelegateeID, rule.DelegateeName, &orig, uname
}

func (s *Service) appendHistory(txCtx context.Context, h model.WfHistory) error {
	return pgdb.DB(txCtx).Create(&h).Error
}

func parseUUIDs(raw []string) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		if id, err := uuid.Parse(strings.TrimSpace(s)); err == nil && id != uuid.Nil {
			out = append(out, id)
		}
	}
	return out
}

func extractUUIDsFromAny(v any) []uuid.UUID {
	switch x := v.(type) {
	case string:
		return parseUUIDs(strings.Split(x, ","))
	case []string:
		return parseUUIDs(x)
	case []any:
		var raw []string
		for _, item := range x {
			raw = append(raw, fmt.Sprint(item))
		}
		return parseUUIDs(raw)
	default:
		return nil
	}
}

func dedupeUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id != uuid.Nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
