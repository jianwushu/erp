package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StartInput 手工发起 / 暂存草稿入参。
type StartInput struct {
	DefID         uuid.UUID           `json:"defId"`
	DraftID       *uuid.UUID          `json:"draftId,omitempty"`
	Title         string              `json:"title"`
	Summary       string              `json:"summary"`
	FormData      map[string]any      `json:"formData"`
	SelfAssignees map[string][]string `json:"selfAssignees"`
	SaveAsDraft   bool                `json:"saveAsDraft"`
}

// HandleTaskInput 审批同意 / 驳回 / 转办 / 加签入参。
type HandleTaskInput struct {
	Action        string                `json:"action"` // approve | reject | transfer | add_sign
	Comment       string                `json:"comment"`
	Attachments   []wfapi.AttachmentRef `json:"attachments,omitempty"`
	FormDataPatch map[string]any        `json:"formDataPatch,omitempty"` // 审批节点可编辑字段补丁
	TargetNodeID  string                `json:"targetNodeId,omitempty"`  // rejectStrategy=to_any 时的目标节点
	TargetUserID  *uuid.UUID            `json:"targetUserId,omitempty"`  // transfer 目标用户
	AddSignType   string                `json:"addSignType,omitempty"`   // before | after
	AddSignUsers  []uuid.UUID           `json:"addSignUsers,omitempty"`  // 加签用户
}

// InstanceDetailDTO 审批单完整详情（含单据快照、业务数据、历史轨迹、当前用户待办、后续路径预测）。
type InstanceDetailDTO struct {
	Instance      model.WfInstance       `json:"instance"`
	Tasks         []model.WfTask         `json:"tasks"`
	Histories     []model.WfHistory      `json:"histories"`
	PredictedPath []engine.PredictedStep `json:"predictedPath"`
	CurrentTask   *model.WfTask          `json:"currentTask,omitempty"`
	CurrentPerms  map[string]string      `json:"currentFieldPerms,omitempty"`
	BizData       any                    `json:"bizData,omitempty"`
}

// TaskItemDTO 待办 / 已办列表项（联查实例信息）。
type TaskItemDTO struct {
	Task     model.WfTask     `json:"task"`
	Instance model.WfInstance `json:"instance"`
}

// CCItemDTO 抄送列表项。
type CCItemDTO struct {
	CC       model.WfCC       `json:"cc"`
	Instance model.WfInstance `json:"instance"`
}

// ==================== ApprovalGateway 实现 ====================

// Submit 供业务模块通过内核扩展点提交审批：未绑定启用流程时按“不启用审批”直审通过。
func (s *Service) Submit(ctx context.Context, req ext.ApprovalRequest) (ext.ApprovalResult, error) {
	bt := strings.TrimSpace(req.BizType)
	if bt == "" {
		return ext.ApprovalResult{Status: wfapi.StatusApproved}, nil
	}
	var def model.WfDefinition
	err := pgdb.DB(ctx).Where("biz_type = ? AND status = 1 AND published_version > 0", bt).First(&def).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ext.ApprovalResult{Status: wfapi.StatusApproved}, nil
	}
	if err != nil {
		return ext.ApprovalResult{}, err
	}
	ident, ok := auth.FromCtx(ctx)
	if !ok || ident == nil {
		return ext.ApprovalResult{}, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	inst, err := s.startForDefinition(ctx, ident, &def, nil, &req.BizID, req.Title, req.Summary, req.FormData, nil, false)
	if err != nil {
		return ext.ApprovalResult{}, err
	}
	status := "pending"
	if inst.Status == wfapi.StatusApproved {
		status = wfapi.StatusApproved
	} else if inst.Status == wfapi.StatusRejected {
		status = wfapi.StatusRejected
	}
	return ext.ApprovalResult{InstanceID: inst.ID, Status: status}, nil
}

// ==================== 发起 / 草稿 / 重提 ====================

func (s *Service) StartInstance(ctx context.Context, ident *auth.Identity, in StartInput) (*model.WfInstance, error) {
	def, err := s.GetDefinition(ctx, in.DefID)
	if err != nil {
		return nil, err
	}
	if def.Status != 1 || def.PublishedVersion <= 0 || def.PublishedFlow.Root == nil {
		return nil, httpx.BadRequest("该流程尚未发布或已停用")
	}
	if def.BizType != "" {
		return nil, httpx.BadRequest("业务单据审批请从对应业务单据页面发起")
	}
	if !s.canIdentityStart(ctx, ident, def.StartScope) {
		return nil, httpx.Forbidden("您不在该流程的发起范围内")
	}
	return s.startForDefinition(ctx, ident, def, in.DraftID, nil, in.Title, in.Summary, in.FormData, in.SelfAssignees, in.SaveAsDraft)
}

func (s *Service) ResubmitInstance(ctx context.Context, ident *auth.Identity, instID uuid.UUID, title, summary string, formData map[string]any, selfAssignees map[string][]string) (*model.WfInstance, error) {
	var out *model.WfInstance
	err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		var inst model.WfInstance
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&inst, "id = ?", instID).Error; err != nil {
			return httpx.NotFound("流程实例不存在")
		}
		if inst.InitiatorID != ident.UserID {
			return httpx.Forbidden("仅发起人可重新提交")
		}
		if inst.BizType != "" || inst.BizID != nil {
			return httpx.BadRequest("业务单据请返回原业务单据页面修改并重新提交")
		}
		if inst.Status != wfapi.StatusRejected && inst.Status != wfapi.StatusWithdrawn && inst.Status != wfapi.StatusDraft {
			return httpx.BadRequest("当前状态不允许重新提交")
		}
		recomputed, err := engine.RecomputeFormData(inst.FormSnapshot, formData)
		if err != nil {
			return httpx.BadRequest(err.Error())
		}
		if err := s.snapshotPreloadFields(txCtx, inst.InitiatorID, inst.InitiatorDeptID, inst.DefCode, inst.BizType, inst.FormSnapshot, recomputed); err != nil {
			return err
		}
		now := time.Now()
		// 清理可能残留的待办/等待任务，防止重提后出现重复待办
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
			return err
		}
		if strings.TrimSpace(title) != "" {
			inst.Title = strings.TrimSpace(title)
		}
		inst.Summary = strings.TrimSpace(summary)
		inst.FormData = recomputed
		inst.SelfAssignees = selfAssignees
		inst.Status = wfapi.StatusRunning
		inst.ActiveBranches = nil
		inst.FinishedAt = nil
		inst.StartedAt = &now
		inst.LockVersion++
		if err := pgdb.DB(txCtx).Save(&inst).Error; err != nil {
			return err
		}
		if err := s.bindFormAttachments(txCtx, inst.ID, inst.FormSnapshot, inst.FormData); err != nil {
			return err
		}
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			NodeID:       "start",
			NodeName:     "重新提交",
			Action:       wfapi.ActionResubmit,
			OperatorID:   &ident.UserID,
			OperatorName: inst.InitiatorName,
		}); err != nil {
			return err
		}
		idx := engine.BuildIndex(inst.FlowSnapshot.Root)
		if err := s.advanceFrom(txCtx, &inst, idx, "root", inst.FlowSnapshot.Root, ident.UserID, inst.InitiatorName); err != nil {
			return err
		}
		out = &inst
		return nil
	})
	return out, err
}

// DeleteDraftInstance 允许发起人删除自己暂存的草稿实例。
func (s *Service) DeleteDraftInstance(ctx context.Context, ident *auth.Identity, instID uuid.UUID) error {
	if ident == nil || ident.UserID == uuid.Nil {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		var inst model.WfInstance
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&inst, "id = ?", instID).Error; err != nil {
			return httpx.NotFound("草稿不存在")
		}
		if inst.InitiatorID != ident.UserID && !ident.IsAdmin {
			return httpx.Forbidden("仅发起人可删除该草稿")
		}
		if inst.Status != wfapi.StatusDraft {
			return httpx.BadRequest("仅草稿状态可删除")
		}
		return pgdb.DB(txCtx).Delete(&inst).Error
	})
}

func (s *Service) startForDefinition(
	ctx context.Context,
	ident *auth.Identity,
	def *model.WfDefinition,
	draftID *uuid.UUID,
	bizID *uuid.UUID,
	title, summary string,
	formData map[string]any,
	selfAssignees map[string][]string,
	saveAsDraft bool,
) (*model.WfInstance, error) {
	if ident == nil || ident.UserID == uuid.Nil {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	initName := ident.Username
	var deptID *uuid.UUID
	var deptName string
	if s.org != nil {
		if u, err := s.org.UserBriefByID(ctx, ident.UserID); err == nil && u != nil {
			if u.Nickname != "" {
				initName = u.Nickname
			}
			deptID = u.DeptID
			if deptID != nil {
				if chain, err := s.org.DeptChain(ctx, *deptID); err == nil && len(chain) > 0 {
					deptName = chain[0].Name
				}
			}
		}
	}
	if strings.TrimSpace(title) == "" {
		title = fmt.Sprintf("%s - %s", def.Name, initName)
	}

	var out *model.WfInstance
	err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		formSnapshot := s.resolveFormSchema(def.BizType, def.PublishedForm)
		if formData == nil {
			formData = map[string]any{}
		}
		if !saveAsDraft {
			var rerr error
			formData, rerr = engine.RecomputeFormData(formSnapshot, formData)
			if rerr != nil {
				return httpx.BadRequest(rerr.Error())
			}
			if err := s.snapshotPreloadFields(txCtx, ident.UserID, deptID, def.Code, def.BizType, formSnapshot, formData); err != nil {
				return err
			}
		}

		var inst model.WfInstance
		if draftID != nil && *draftID != uuid.Nil {
			if err := pgdb.DB(txCtx).First(&inst, "id = ? AND initiator_id = ? AND status = ?", *draftID, ident.UserID, wfapi.StatusDraft).Error; err != nil {
				return httpx.NotFound("草稿不存在")
			}
		} else {
			inst.InstNo = generateInstNo()
			inst.DefID = def.ID
			inst.DefCode = def.Code
			inst.DefName = def.Name
			inst.DefVersion = def.PublishedVersion
			inst.BizType = def.BizType
			inst.BizID = bizID
			inst.InitiatorID = ident.UserID
			inst.InitiatorName = initName
			inst.InitiatorDeptID = deptID
			inst.InitiatorDeptName = deptName
		}

		inst.Title = strings.TrimSpace(title)
		inst.Summary = strings.TrimSpace(summary)
		inst.FlowSnapshot = def.PublishedFlow
		inst.FormSnapshot = model.FormSchema(formSnapshot)
		inst.FormData = formData
		inst.SelfAssignees = selfAssignees

		if saveAsDraft {
			inst.Status = wfapi.StatusDraft
			if inst.ID == uuid.Nil {
				if err := pgdb.DB(txCtx).Create(&inst).Error; err != nil {
					return err
				}
			} else {
				if err := pgdb.DB(txCtx).Save(&inst).Error; err != nil {
					return err
				}
			}
			out = &inst
			return nil
		}

		now := time.Now()
		inst.Status = wfapi.StatusRunning
		inst.StartedAt = &now
		if inst.ID == uuid.Nil {
			if err := pgdb.DB(txCtx).Create(&inst).Error; err != nil {
				return err
			}
		} else {
			if err := pgdb.DB(txCtx).Save(&inst).Error; err != nil {
				return err
			}
		}
		if err := s.bindFormAttachments(txCtx, inst.ID, inst.FormSnapshot, inst.FormData); err != nil {
			return err
		}
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID:   inst.ID,
			NodeID:       "start",
			NodeName:     "发起申请",
			Action:       wfapi.ActionSubmit,
			OperatorID:   &ident.UserID,
			OperatorName: initName,
		}); err != nil {
			return err
		}
		idx := engine.BuildIndex(inst.FlowSnapshot.Root)
		if err := s.advanceFrom(txCtx, &inst, idx, "root", inst.FlowSnapshot.Root, ident.UserID, initName); err != nil {
			return err
		}
		out = &inst
		return nil
	})
	return out, err
}

// ==================== 任务处理（同意 / 驳回 / 转办 / 加签） ====================

func (s *Service) HandleTask(ctx context.Context, ident *auth.Identity, taskID uuid.UUID, in HandleTaskInput) (*model.WfInstance, error) {
	var out *model.WfInstance
	err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		var task model.WfTask
		if err := pgdb.DB(txCtx).First(&task, "id = ?", taskID).Error; err != nil {
			return httpx.NotFound("审批任务不存在")
		}
		// 先锁实例行，串行化同一实例的并发审批/撤回/并行汇合，再在锁内重读任务校验状态。
		var inst model.WfInstance
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&inst, "id = ?", task.InstanceID).Error; err != nil {
			return httpx.NotFound("流程实例不存在")
		}
		if err := pgdb.DB(txCtx).First(&task, "id = ?", taskID).Error; err != nil {
			return httpx.NotFound("审批任务不存在")
		}
		if task.Status != wfapi.TaskPending {
			return httpx.BadRequest("该任务已处理，请刷新")
		}
		if task.AssigneeID != ident.UserID && !ident.IsAdmin {
			return httpx.Forbidden("您不是该任务的当前处理人")
		}
		if inst.Status != wfapi.StatusRunning {
			return httpx.BadRequest("流程实例已结束")
		}

		idx := engine.BuildIndex(inst.FlowSnapshot.Root)
		node := idx.Nodes[task.NodeID]
		now := time.Now()
		dur := int64(now.Sub(task.CreatedAt).Seconds())
		opName := task.AssigneeName
		if opName == "" {
			opName = ident.Username
		}

		// 绑定审批意见附件
		if err := s.bindHistoryAttachments(txCtx, inst.ID, in.Attachments); err != nil {
			return err
		}

		switch in.Action {
		case wfapi.ActionTransfer:
			if in.TargetUserID == nil || *in.TargetUserID == uuid.Nil {
				return httpx.BadRequest("请选择转办目标用户")
			}
			users, err := s.hydrateUsers(txCtx, []uuid.UUID{*in.TargetUserID})
			if err != nil || len(users) == 0 {
				return httpx.BadRequest("转办目标用户无效")
			}
			target := users[0]
			origID := task.AssigneeID
			task.OriginalAssigneeID = &origID
			task.OriginalAssigneeName = task.AssigneeName
			task.AssigneeID = target.id
			task.AssigneeName = target.name
			if err := pgdb.DB(txCtx).Save(&task).Error; err != nil {
				return err
			}
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID: inst.ID, TaskID: &task.ID, NodeID: task.NodeID, NodeName: task.NodeName,
				Action: wfapi.ActionTransfer, OperatorID: &ident.UserID, OperatorName: opName,
				Comment: in.Comment, TargetInfo: target.name, Attachments: in.Attachments, DurationSec: dur,
			}); err != nil {
				return err
			}
			s.publishNotify(txCtx, notifyEvent{
				UserIDs:   []uuid.UUID{target.id},
				Title:     fmt.Sprintf("转办待办：%s", inst.Title),
				Content:   fmt.Sprintf("%s 将「%s」转办给您处理", opName, inst.DefName),
				ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
				DedupKey:  fmt.Sprintf("wf:transfer:%s:%d", task.ID, now.Unix()),
				BizID:     &inst.ID,
			})
			out = &inst
			return nil

		case wfapi.ActionAddSign:
			if len(in.AddSignUsers) == 0 {
				return httpx.BadRequest("请选择加签审批人")
			}
			addType := in.AddSignType
			if addType != wfapi.AddSignBefore && addType != wfapi.AddSignAfter {
				addType = wfapi.AddSignBefore
			}
			users, err := s.hydrateUsers(txCtx, dedupeUUIDs(in.AddSignUsers))
			if err != nil || len(users) == 0 {
				return httpx.BadRequest("加签审批人无效")
			}
			var names []string
			for _, u := range users {
				names = append(names, u.name)
				childStatus := wfapi.TaskPending
				if addType == wfapi.AddSignAfter {
					childStatus = wfapi.TaskWaiting
				}
				sub := model.WfTask{
					InstanceID:   inst.ID,
					BranchPath:   task.BranchPath,
					NodeID:       task.NodeID,
					NodeName:     task.NodeName + "（加签）",
					TaskType:     wfapi.TaskTypeAddSign,
					ApproveMode:  wfapi.ModeAll,
					ParentTaskID: &task.ID,
					AddSignType:  addType,
					AssigneeID:   u.id,
					AssigneeName: u.name,
					Status:       childStatus,
				}
				if err := pgdb.DB(txCtx).Create(&sub).Error; err != nil {
					return err
				}
				if childStatus == wfapi.TaskPending {
					s.publishNotify(txCtx, notifyEvent{
						UserIDs:   []uuid.UUID{u.id},
						Title:     fmt.Sprintf("加签待办：%s", inst.Title),
						Content:   fmt.Sprintf("%s 邀请您加签审批「%s」", opName, inst.DefName),
						ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
						DedupKey:  fmt.Sprintf("wf:addsign:%s", sub.ID),
						BizID:     &inst.ID,
					})
				}
			}
			if addType == wfapi.AddSignBefore {
				task.Status = wfapi.TaskWaiting
				if err := pgdb.DB(txCtx).Save(&task).Error; err != nil {
					return err
				}
			}
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID: inst.ID, TaskID: &task.ID, NodeID: task.NodeID, NodeName: task.NodeName,
				Action: wfapi.ActionAddSign, OperatorID: &ident.UserID, OperatorName: opName,
				Comment: in.Comment, TargetInfo: strings.Join(names, "、"), Attachments: in.Attachments,
			}); err != nil {
				return err
			}
			out = &inst
			return nil

		case wfapi.ActionReject:
			task.Status = wfapi.TaskRejected
			task.Comment = in.Comment
			task.HandledAt = &now
			if err := pgdb.DB(txCtx).Save(&task).Error; err != nil {
				return err
			}
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID: inst.ID, TaskID: &task.ID, NodeID: task.NodeID, NodeName: task.NodeName,
				Action: wfapi.ActionReject, OperatorID: &ident.UserID, OperatorName: opName,
				Comment: in.Comment, Attachments: in.Attachments, DurationSec: dur,
			}); err != nil {
				return err
			}
			if err := s.triggerNodeRejected(txCtx, &inst, node, ident.UserID, opName, in.Comment); err != nil {
				return err
			}
			// 比例会签未达否决阈值时可继续等待，其余模式直接驳回终结或退回目标节点
			if in.TargetNodeID != "" && node != nil && node.RejectStrategy == wfapi.RejectToAny {
				if target := idx.Nodes[in.TargetNodeID]; target != nil {
					if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
						Where("instance_id = ? AND status IN ?", inst.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
						Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
						return err
					}
					inst.ActiveBranches = nil
					if err := s.advanceFrom(txCtx, &inst, idx, "root", target, ident.UserID, opName); err != nil {
						return err
					}
					out = &inst
					return nil
				}
			}
			if err := s.finishInstance(txCtx, &inst, wfapi.StatusRejected, ident.UserID, opName, in.Comment); err != nil {
				return err
			}
			out = &inst
			return nil

		case wfapi.ActionApprove:
			// 按节点 fieldPerms 仅合入允许编辑的表单字段，并服务端 decimal 复算
			if len(in.FormDataPatch) > 0 && node != nil && len(node.FieldPerms) > 0 {
				if inst.FormData == nil {
					inst.FormData = model.JSONMap{}
				}
				changed := false
				for k, v := range in.FormDataPatch {
					if node.FieldPerms[k] == wfapi.FieldPermEdit {
						inst.FormData[k] = v
						changed = true
					}
				}
				if changed {
					recomputed, rerr := engine.RecomputeFormData(inst.FormSnapshot, inst.FormData)
					if rerr != nil {
						return httpx.BadRequest(rerr.Error())
					}
					inst.FormData = recomputed
					if err := pgdb.DB(txCtx).Save(&inst).Error; err != nil {
						return err
					}
					if err := s.bindFormAttachments(txCtx, inst.ID, inst.FormSnapshot, inst.FormData); err != nil {
						return err
					}
				}
			}

			task.Status = wfapi.TaskApproved
			task.Comment = in.Comment
			task.HandledAt = &now
			if err := pgdb.DB(txCtx).Save(&task).Error; err != nil {
				return err
			}
			if err := s.appendHistory(txCtx, model.WfHistory{
				InstanceID: inst.ID, TaskID: &task.ID, NodeID: task.NodeID, NodeName: task.NodeName,
				Action: wfapi.ActionApprove, OperatorID: &ident.UserID, OperatorName: opName,
				Comment: in.Comment, Attachments: in.Attachments, DurationSec: dur,
			}); err != nil {
				return err
			}

			// 1. 如果是前加签子任务：全部完成后恢复父任务并刷新超时与通知
			if task.TaskType == wfapi.TaskTypeAddSign && task.AddSignType == wfapi.AddSignBefore && task.ParentTaskID != nil {
				var pendingSubs int64
				if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
					Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", *task.ParentTaskID, wfapi.AddSignBefore, wfapi.TaskPending).
					Count(&pendingSubs).Error; err != nil {
					return err
				}
				if pendingSubs == 0 {
					var parentTask model.WfTask
					if err := pgdb.DB(txCtx).First(&parentTask, "id = ? AND status = ?", *task.ParentTaskID, wfapi.TaskWaiting).Error; err == nil {
						upd := map[string]any{"status": wfapi.TaskPending}
						if node != nil && node.TimeoutHours > 0 {
							due := now.Add(time.Duration(node.TimeoutHours) * time.Hour)
							upd["due_at"] = &due
						}
						if err := pgdb.DB(txCtx).Model(&model.WfTask{}).Where("id = ?", parentTask.ID).Updates(upd).Error; err != nil {
							return err
						}
						s.publishNotify(txCtx, notifyEvent{
							UserIDs:   []uuid.UUID{parentTask.AssigneeID},
							Title:     fmt.Sprintf("前加签已完成，待您审批：%s", inst.Title),
							Content:   fmt.Sprintf("「%s」前加签已全部通过，请继续处理「%s」", inst.DefName, parentTask.NodeName),
							ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
							DedupKey:  fmt.Sprintf("wf:addsign_resume:%s:%d", parentTask.ID, now.Unix()),
							BizID:     &inst.ID,
						})
					}
				}
				out = &inst
				return nil
			}

			// 2. 如果当前任务存在等待中的后加签子任务：激活它们
			var afterSubs []model.WfTask
			if err := pgdb.DB(txCtx).
				Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", task.ID, wfapi.AddSignAfter, wfapi.TaskWaiting).
				Find(&afterSubs).Error; err != nil {
				return err
			}
			if len(afterSubs) > 0 {
				for _, sub := range afterSubs {
					if err := pgdb.DB(txCtx).Model(&model.WfTask{}).Where("id = ?", sub.ID).Update("status", wfapi.TaskPending).Error; err != nil {
						return err
					}
					s.publishNotify(txCtx, notifyEvent{
						UserIDs:   []uuid.UUID{sub.AssigneeID},
						Title:     fmt.Sprintf("后加签待办：%s", inst.Title),
						Content:   fmt.Sprintf("「%s」已流转至您的后加签审批", inst.DefName),
						ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
						DedupKey:  fmt.Sprintf("wf:addsign:%s", sub.ID),
						BizID:     &inst.ID,
					})
				}
				out = &inst
				return nil
			}

			// 3. 如果是后加签子任务：检查同父任务的其他后加签是否全完成；完成后按父任务（原节点策略）做节点收敛判断
			convergeTask := &task
			if task.TaskType == wfapi.TaskTypeAddSign && task.AddSignType == wfapi.AddSignAfter && task.ParentTaskID != nil {
				var pendingAfter int64
				if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
					Where("parent_task_id = ? AND add_sign_type = ? AND status = ?", *task.ParentTaskID, wfapi.AddSignAfter, wfapi.TaskPending).
					Count(&pendingAfter).Error; err != nil {
					return err
				}
				if pendingAfter > 0 {
					out = &inst
					return nil
				}
				var parentTask model.WfTask
				if err := pgdb.DB(txCtx).First(&parentTask, "id = ?", *task.ParentTaskID).Error; err == nil {
					convergeTask = &parentTask
				}
			}

			// 4. 多人审批收敛判断
			completed, err := s.checkNodeConverged(txCtx, &inst, node, convergeTask, now)
			if err != nil {
				return err
			}
			if !completed {
				out = &inst
				return nil
			}

			// 5. 节点收敛完成：触发节点级 OnApproved 钩子并向下推进
			if err := s.triggerNodeApproved(txCtx, &inst, node, ident.UserID, opName, in.Comment); err != nil {
				return err
			}
			if node != nil {
				if err := s.advanceFrom(txCtx, &inst, idx, task.BranchPath, s.nextNode(idx, node), ident.UserID, opName); err != nil {
					return err
				}
			}
			out = &inst
			return nil

		default:
			return httpx.BadRequest("不支持的审批动作: " + in.Action)
		}
	})
	return out, err
}

func (s *Service) checkNodeConverged(txCtx context.Context, inst *model.WfInstance, node *model.FlowNode, task *model.WfTask, now time.Time) (bool, error) {
	var siblings []model.WfTask
	if err := pgdb.DB(txCtx).
		Where("instance_id = ? AND branch_path = ? AND node_id = ? AND task_type = ?", task.InstanceID, task.BranchPath, task.NodeID, wfapi.TaskTypeApprove).
		Order("seq_order ASC").
		Find(&siblings).Error; err != nil {
		return false, err
	}
	total := len(siblings)
	if total == 0 {
		return true, nil
	}
	approved := 0
	for _, t := range siblings {
		if t.Status == wfapi.TaskApproved {
			approved++
		}
	}

	switch task.ApproveMode {
	case wfapi.ModeAll:
		return approved >= total, nil
	case wfapi.ModePercent:
		pct := task.ApprovePercent
		if pct <= 0 {
			pct = 100
		}
		if approved*100 >= total*pct {
			if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
				Where("instance_id = ? AND branch_path = ? AND node_id = ? AND status IN ?", task.InstanceID, task.BranchPath, task.NodeID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
				Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
				return false, err
			}
			return true, nil
		}
		return false, nil
	case wfapi.ModeSequential:
		// 激活下一位 waiting 任务，刷新其超时截止时间并发送待办通知
		for _, t := range siblings {
			if t.Status == wfapi.TaskWaiting {
				upd := map[string]any{"status": wfapi.TaskPending}
				if node != nil && node.TimeoutHours > 0 {
					due := now.Add(time.Duration(node.TimeoutHours) * time.Hour)
					upd["due_at"] = &due
				}
				if err := pgdb.DB(txCtx).Model(&model.WfTask{}).Where("id = ?", t.ID).Updates(upd).Error; err != nil {
					return false, err
				}
				if inst != nil {
					s.publishNotify(txCtx, notifyEvent{
						UserIDs:   []uuid.UUID{t.AssigneeID},
						Title:     fmt.Sprintf("待您审批：%s", inst.Title),
						Content:   fmt.Sprintf("%s 发起的「%s」流转至「%s」", inst.InitiatorName, inst.DefName, t.NodeName),
						ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
						DedupKey:  fmt.Sprintf("wf:todo:%s", t.ID),
						BizID:     &inst.ID,
					})
				}
				return false, nil
			}
		}
		return approved >= total, nil
	default:
		// any 或签：取消同节点其余待办
		if err := pgdb.DB(txCtx).Model(&model.WfTask{}).
			Where("instance_id = ? AND branch_path = ? AND node_id = ? AND id <> ? AND status IN ?", task.InstanceID, task.BranchPath, task.NodeID, task.ID, []string{wfapi.TaskPending, wfapi.TaskWaiting}).
			Updates(map[string]any{"status": wfapi.TaskCancelled, "handled_at": now}).Error; err != nil {
			return false, err
		}
		return true, nil
	}
}

// ==================== 撤回 / 催办 / 强制终止 / 清理 ====================

func (s *Service) WithdrawInstance(ctx context.Context, ident *auth.Identity, instID uuid.UUID, reason string) error {
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		var inst model.WfInstance
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&inst, "id = ?", instID).Error; err != nil {
			return httpx.NotFound("流程实例不存在")
		}
		if inst.InitiatorID != ident.UserID && !ident.IsAdmin {
			return httpx.Forbidden("仅发起人可撤回")
		}
		if inst.Status != wfapi.StatusRunning {
			return httpx.BadRequest("仅审批中流程可撤回")
		}
		// 校验首节点审批通过后是否允许撤回（默认不允许，除非流程定义显式开启 allowWithdrawAfterFirstApprove）
		if !ident.IsAdmin {
			var def model.WfDefinition
			if err := pgdb.DB(txCtx).Select("settings").First(&def, "id = ?", inst.DefID).Error; err == nil {
				if !def.Settings.AllowWithdrawAfterFirstApprove {
					var approvedCnt int64
					_ = pgdb.DB(txCtx).Model(&model.WfHistory{}).
						Where("instance_id = ? AND action = ?", inst.ID, wfapi.ActionApprove).
						Count(&approvedCnt).Error
					if approvedCnt > 0 {
						return httpx.BadRequest("已有审批人处理，当前流程不允许撤回")
					}
				}
			}
		}
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID: inst.ID, NodeID: "start", NodeName: "撤回",
			Action: wfapi.ActionWithdraw, OperatorID: &ident.UserID, OperatorName: inst.InitiatorName, Comment: reason,
		}); err != nil {
			return err
		}
		return s.finishInstance(txCtx, &inst, wfapi.StatusWithdrawn, ident.UserID, inst.InitiatorName, reason)
	})
}

func (s *Service) TerminateInstance(ctx context.Context, ident *auth.Identity, instID uuid.UUID, reason string) error {
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		var inst model.WfInstance
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&inst, "id = ?", instID).Error; err != nil {
			return httpx.NotFound("流程实例不存在")
		}
		if inst.Status != wfapi.StatusRunning {
			return httpx.BadRequest("仅审批中流程可强制终止")
		}
		if err := s.appendHistory(txCtx, model.WfHistory{
			InstanceID: inst.ID, NodeName: "强制终止",
			Action: wfapi.ActionTerminate, OperatorID: &ident.UserID, OperatorName: ident.Username, Comment: reason,
		}); err != nil {
			return err
		}
		return s.finishInstance(txCtx, &inst, wfapi.StatusTerminated, ident.UserID, ident.Username, reason)
	})
}

func (s *Service) RemindInstance(ctx context.Context, ident *auth.Identity, instID uuid.UUID) error {
	var inst model.WfInstance
	if err := pgdb.DB(ctx).First(&inst, "id = ?", instID).Error; err != nil {
		return httpx.NotFound("流程实例不存在")
	}
	if inst.Status != wfapi.StatusRunning {
		return httpx.BadRequest("仅审批中流程可催办")
	}
	if inst.InitiatorID != ident.UserID && !ident.IsAdmin {
		return httpx.Forbidden("仅发起人可催办")
	}
	var tasks []model.WfTask
	if err := pgdb.DB(ctx).Where("instance_id = ? AND status = ?", instID, wfapi.TaskPending).Find(&tasks).Error; err != nil {
		return err
	}
	if len(tasks) == 0 {
		return httpx.BadRequest("当前无待处理审批人")
	}
	var uids []uuid.UUID
	for _, t := range tasks {
		uids = append(uids, t.AssigneeID)
		_ = pgdb.DB(ctx).Model(&model.WfTask{}).Where("id = ?", t.ID).Update("remind_count", gorm.Expr("remind_count + 1")).Error
	}
	_ = s.appendHistory(ctx, model.WfHistory{
		InstanceID: inst.ID, NodeName: inst.CurrentNodeNames,
		Action: wfapi.ActionRemind, OperatorID: &ident.UserID, OperatorName: ident.Username,
		Comment: "发起催办提醒",
	})
	s.publishNotify(ctx, notifyEvent{
		UserIDs:   dedupeUUIDs(uids),
		Title:     fmt.Sprintf("审批催办：%s", inst.Title),
		Content:   fmt.Sprintf("%s 催办了「%s」，请尽快处理", ident.Username, inst.DefName),
		ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
		DedupKey:  fmt.Sprintf("wf:remind:%s:%d", inst.ID, time.Now().Unix()/300),
		BizID:     &inst.ID,
	})
	return nil
}

func (s *Service) PurgeInstances(ctx context.Context, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var count int64
	err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		var running int64
		if err := pgdb.DB(txCtx).Model(&model.WfInstance{}).Where("id IN ? AND status = ?", ids, wfapi.StatusRunning).Count(&running).Error; err != nil {
			return err
		}
		if running > 0 {
			return httpx.BadRequest("包含审批中实例，请先强制终止后再清理")
		}
		s.mu.RLock()
		hooks := append([]wfapi.PurgeHookFunc(nil), s.purgeHooks...)
		s.mu.RUnlock()
		for _, fn := range hooks {
			if err := fn(txCtx, ids); err != nil {
				return err
			}
		}
		_ = pgdb.DB(txCtx).Where("instance_id IN ?", ids).Delete(&model.WfTask{}).Error
		_ = pgdb.DB(txCtx).Where("instance_id IN ?", ids).Delete(&model.WfHistory{}).Error
		_ = pgdb.DB(txCtx).Where("instance_id IN ?", ids).Delete(&model.WfCC{}).Error
		res := pgdb.DB(txCtx).Unscoped().Where("id IN ?", ids).Delete(&model.WfInstance{})
		count = res.RowsAffected
		return res.Error
	})
	return count, err
}

// ==================== 查询与导出 ====================

func (s *Service) GetInstanceDetail(ctx context.Context, ident *auth.Identity, instID uuid.UUID) (*InstanceDetailDTO, error) {
	if ident == nil || ident.UserID == uuid.Nil {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	var inst model.WfInstance
	if err := pgdb.DB(ctx).First(&inst, "id = ?", instID).Error; err != nil {
		return nil, httpx.NotFound("流程实例不存在")
	}
	var tasks []model.WfTask
	_ = pgdb.DB(ctx).Where("instance_id = ?", instID).Order("created_at ASC, seq_order ASC").Find(&tasks).Error

	// 访问控制：仅发起人、任务相关处理人、抄送人或拥有流程监控权限（workflow:instance:list）的用户可查看
	allowed := inst.InitiatorID == ident.UserID || hasWorkflowPerm(ctx, ident, "workflow:instance:list")
	if !allowed {
		for _, t := range tasks {
			if t.AssigneeID == ident.UserID || (t.OriginalAssigneeID != nil && *t.OriginalAssigneeID == ident.UserID) {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		var ccCnt int64
		_ = pgdb.DB(ctx).Model(&model.WfCC{}).Where("instance_id = ? AND user_id = ?", instID, ident.UserID).Count(&ccCnt).Error
		allowed = ccCnt > 0
	}
	if !allowed {
		return nil, httpx.Forbidden("无权查看该审批单")
	}

	var histories []model.WfHistory
	_ = pgdb.DB(ctx).Where("instance_id = ?", instID).Order("created_at ASC").Find(&histories).Error

	var currentTask *model.WfTask
	var currentPerms map[string]string
	idx := engine.BuildIndex(inst.FlowSnapshot.Root)
	if ident != nil {
		for i := range tasks {
			if tasks[i].Status == wfapi.TaskPending && tasks[i].AssigneeID == ident.UserID {
				currentTask = &tasks[i]
				if n := idx.Nodes[tasks[i].NodeID]; n != nil {
					currentPerms = n.FieldPerms
				}
				break
			}
		}
	}

	var bizData any
	if inst.BizType != "" && inst.BizID != nil {
		if loader := s.getBizDataLoader(inst.BizType); loader != nil {
			if d, err := loader(ctx, *inst.BizID); err == nil {
				bizData = d
			}
		}
	}

	if len(inst.FormSnapshot) == 0 && inst.BizType != "" {
		inst.FormSnapshot = model.FormSchema(s.resolveFormSchema(inst.BizType, inst.FormSnapshot))
	}
	// 仅补缺：历史在途实例在扩展展示字段/明细行前发起时，从实时 bizData 补齐缺失字段，不覆盖已固化快照。
	if bizMap, ok := bizData.(map[string]any); ok && len(bizMap) > 0 && len(inst.FormSnapshot) > 0 {
		if inst.FormData == nil {
			inst.FormData = map[string]any{}
		}
		for _, f := range inst.FormSnapshot {
			cur, exists := inst.FormData[f.Key]
			if !exists || cur == nil || cur == "" {
				if v, ok := bizMap[f.Key]; ok && v != nil {
					inst.FormData[f.Key] = v
				}
			}
		}
	}

	return &InstanceDetailDTO{
		Instance:      inst,
		Tasks:         tasks,
		Histories:     histories,
		PredictedPath: engine.PredictPath(inst.FlowSnapshot.Root, inst.FormData),
		CurrentTask:   currentTask,
		CurrentPerms:  currentPerms,
		BizData:       bizData,
	}, nil
}

// TaskQuery 待办 / 已办查询参数。
type TaskQuery struct {
	httpx.PageQuery
	Keyword string
	Status  string
}

func (s *Service) ListMyTasks(ctx context.Context, userID uuid.UUID, q TaskQuery, todo bool) (*httpx.PageResult[TaskItemDTO], error) {
	db := pgdb.DB(ctx).Table("wf_task t").
		Joins("JOIN wf_instance i ON i.id = t.instance_id AND i.deleted_at IS NULL").
		Where("t.assignee_id = ?", userID)
	if todo {
		db = db.Where("t.status = ?", wfapi.TaskPending)
	} else if q.Status != "" {
		db = db.Where("t.status = ?", q.Status)
	} else {
		db = db.Where("t.status IN ?", []string{wfapi.TaskApproved, wfapi.TaskRejected, wfapi.TaskTransferred})
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("i.title ILIKE ? OR i.def_name ILIKE ? OR i.inst_no ILIKE ? OR i.initiator_name ILIKE ?", like, like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var tasks []model.WfTask
	if err := db.Select("t.*").Order("t.created_at DESC").Offset(offset).Limit(limit).Find(&tasks).Error; err != nil {
		return nil, err
	}
	return s.attachInstancesToTasks(ctx, tasks, total)
}

func (s *Service) attachInstancesToTasks(ctx context.Context, tasks []model.WfTask, total int64) (*httpx.PageResult[TaskItemDTO], error) {
	if len(tasks) == 0 {
		return &httpx.PageResult[TaskItemDTO]{List: []TaskItemDTO{}, Total: total}, nil
	}
	ids := make([]uuid.UUID, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.InstanceID)
	}
	var insts []model.WfInstance
	if err := pgdb.DB(ctx).Where("id IN ?", dedupeUUIDs(ids)).Find(&insts).Error; err != nil {
		return nil, err
	}
	instMap := make(map[uuid.UUID]model.WfInstance, len(insts))
	for _, ins := range insts {
		instMap[ins.ID] = ins
	}
	list := make([]TaskItemDTO, 0, len(tasks))
	for _, t := range tasks {
		list = append(list, TaskItemDTO{Task: t, Instance: instMap[t.InstanceID]})
	}
	return &httpx.PageResult[TaskItemDTO]{List: list, Total: total}, nil
}

// InstanceQuery 实例列表查询参数。
type InstanceQuery struct {
	httpx.PageQuery
	Keyword     string
	Status      string
	DefCode     string
	InitiatorID *uuid.UUID
}

func (s *Service) ListInstances(ctx context.Context, q InstanceQuery) (*httpx.PageResult[model.WfInstance], error) {
	db := pgdb.DB(ctx).Model(&model.WfInstance{})
	if q.InitiatorID != nil && *q.InitiatorID != uuid.Nil {
		db = db.Where("initiator_id = ? AND initiator_deleted = false", *q.InitiatorID)
	} else {
		db = db.Where("status <> ?", wfapi.StatusDraft)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.DefCode != "" {
		db = db.Where("def_code = ?", q.DefCode)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("title ILIKE ? OR inst_no ILIKE ? OR def_name ILIKE ? OR initiator_name ILIKE ?", like, like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []model.WfInstance
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[model.WfInstance]{List: list, Total: total}, nil
}

func (s *Service) ExportInstancesCSV(ctx context.Context, q InstanceQuery) ([]byte, error) {
	q.Page = 1
	q.PageSize = 5000
	res, err := s.ListInstances(ctx, q)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"单号", "流程名称", "标题", "发起人", "部门", "状态", "当前节点", "发起时间", "结束时间"})
	for _, ins := range res.List {
		st, ft := "", ""
		if ins.StartedAt != nil {
			st = ins.StartedAt.Format("2006-01-02 15:04:05")
		}
		if ins.FinishedAt != nil {
			ft = ins.FinishedAt.Format("2006-01-02 15:04:05")
		}
		_ = w.Write([]string{ins.InstNo, ins.DefName, ins.Title, ins.InitiatorName, ins.InitiatorDeptName, ins.Status, ins.CurrentNodeNames, st, ft})
	}
	w.Flush()
	return buf.Bytes(), nil
}

// CenterCounts 「我的审批」顶部各页签活跃单据数量摘要。
type CenterCounts struct {
	Todo       int64 `json:"todo"`       // 待我审批
	UnreadCC   int64 `json:"unreadCC"`   // 抄送我的（未读）
	ActiveMine int64 `json:"activeMine"` // 我发起的（草稿 + 审批中）
}

func (s *Service) GetCenterCounts(ctx context.Context, userID uuid.UUID) (*CenterCounts, error) {
	var out CenterCounts
	if err := pgdb.DB(ctx).Table("wf_task t").
		Joins("JOIN wf_instance i ON i.id = t.instance_id AND i.deleted_at IS NULL").
		Where("t.assignee_id = ? AND t.status = ? AND i.status = ?", userID, wfapi.TaskPending, wfapi.StatusRunning).
		Count(&out.Todo).Error; err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Table("wf_cc c").
		Joins("JOIN wf_instance i ON i.id = c.instance_id AND i.deleted_at IS NULL").
		Where("c.user_id = ? AND c.is_read = false", userID).
		Count(&out.UnreadCC).Error; err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Model(&model.WfInstance{}).
		Where("initiator_id = ? AND initiator_deleted = false AND status IN ?", userID, []string{wfapi.StatusDraft, wfapi.StatusRunning}).
		Count(&out.ActiveMine).Error; err != nil {
		return nil, err
	}
	return &out, nil
}

// ==================== 抄送 & 审批代理 ====================

func (s *Service) ListMyCC(ctx context.Context, userID uuid.UUID, q TaskQuery, unreadOnly bool) (*httpx.PageResult[CCItemDTO], error) {
	db := pgdb.DB(ctx).Table("wf_cc c").
		Joins("JOIN wf_instance i ON i.id = c.instance_id AND i.deleted_at IS NULL").
		Where("c.user_id = ?", userID)
	if unreadOnly {
		db = db.Where("c.is_read = false")
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("i.title ILIKE ? OR i.def_name ILIKE ? OR i.inst_no ILIKE ?", like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var ccs []model.WfCC
	if err := db.Select("c.*").Order("c.created_at DESC").Offset(offset).Limit(limit).Find(&ccs).Error; err != nil {
		return nil, err
	}
	if len(ccs) == 0 {
		return &httpx.PageResult[CCItemDTO]{List: []CCItemDTO{}, Total: total}, nil
	}
	ids := make([]uuid.UUID, 0, len(ccs))
	for _, c := range ccs {
		ids = append(ids, c.InstanceID)
	}
	var insts []model.WfInstance
	_ = pgdb.DB(ctx).Where("id IN ?", dedupeUUIDs(ids)).Find(&insts).Error
	instMap := make(map[uuid.UUID]model.WfInstance, len(insts))
	for _, ins := range insts {
		instMap[ins.ID] = ins
	}
	list := make([]CCItemDTO, 0, len(ccs))
	for _, c := range ccs {
		list = append(list, CCItemDTO{CC: c, Instance: instMap[c.InstanceID]})
	}
	return &httpx.PageResult[CCItemDTO]{List: list, Total: total}, nil
}

func (s *Service) MarkCCRead(ctx context.Context, userID uuid.UUID, ccID uuid.UUID) error {
	now := time.Now()
	return pgdb.DB(ctx).Model(&model.WfCC{}).
		Where("id = ? AND user_id = ?", ccID, userID).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

// DelegateInput 审批代理配置入参。
type DelegateInput struct {
	DelegateeID uuid.UUID `json:"delegateeId"`
	DefCode     string    `json:"defCode"`
	StartAt     time.Time `json:"startAt"`
	EndAt       time.Time `json:"endAt"`
	Status      int16     `json:"status"`
	Remark      string    `json:"remark"`
}

func (s *Service) ListMyDelegates(ctx context.Context, userID uuid.UUID) ([]model.WfDelegate, error) {
	var list []model.WfDelegate
	err := pgdb.DB(ctx).Where("delegator_id = ?", userID).Order("created_at DESC").Find(&list).Error
	return list, err
}

func (s *Service) SaveDelegate(ctx context.Context, ident *auth.Identity, id *uuid.UUID, in DelegateInput) (*model.WfDelegate, error) {
	if in.DelegateeID == uuid.Nil || in.DelegateeID == ident.UserID {
		return nil, httpx.BadRequest("请选择有效的被委托人且不能为本人")
	}
	if !in.EndAt.After(in.StartAt) {
		return nil, httpx.BadRequest("结束时间必须晚于开始时间")
	}
	users, err := s.hydrateUsers(ctx, []uuid.UUID{ident.UserID, in.DelegateeID})
	if err != nil {
		return nil, err
	}
	nameMap := make(map[uuid.UUID]string, len(users))
	for _, u := range users {
		nameMap[u.id] = u.name
	}
	if id != nil && *id != uuid.Nil {
		var d model.WfDelegate
		if err := pgdb.DB(ctx).First(&d, "id = ? AND delegator_id = ?", *id, ident.UserID).Error; err != nil {
			return nil, httpx.NotFound("代理规则不存在")
		}
		d.DelegateeID = in.DelegateeID
		d.DelegateeName = nameMap[in.DelegateeID]
		d.DefCode = strings.TrimSpace(in.DefCode)
		d.StartAt = in.StartAt
		d.EndAt = in.EndAt
		d.Status = in.Status
		d.Remark = strings.TrimSpace(in.Remark)
		if err := pgdb.DB(ctx).Save(&d).Error; err != nil {
			return nil, err
		}
		return &d, nil
	}
	d := &model.WfDelegate{
		DelegatorID:   ident.UserID,
		DelegatorName: nameMap[ident.UserID],
		DelegateeID:   in.DelegateeID,
		DelegateeName: nameMap[in.DelegateeID],
		DefCode:       strings.TrimSpace(in.DefCode),
		StartAt:       in.StartAt,
		EndAt:         in.EndAt,
		Status:        1,
		Remark:        strings.TrimSpace(in.Remark),
	}
	if err := pgdb.DB(ctx).Create(d).Error; err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) DeleteDelegate(ctx context.Context, userID, id uuid.UUID) error {
	return pgdb.DB(ctx).Where("id = ? AND delegator_id = ?", id, userID).Delete(&model.WfDelegate{}).Error
}

func generateInstNo() string {
	id, _ := uuid.NewV7()
	short := strings.ToUpper(strings.ReplaceAll(id.String(), "-", ""))
	if len(short) > 6 {
		short = short[len(short)-6:]
	}
	return fmt.Sprintf("WF%s%s", time.Now().Format("20060102"), short)
}
