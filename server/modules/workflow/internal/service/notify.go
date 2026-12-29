package service

import (
	"context"
	"fmt"
	"time"

	platapi "base-admin/modules/platform/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

const (
	// NotifySceneCode 审批流在消息中心注册的业务场景码。
	NotifySceneCode = "workflow.notify"
	topicNotify     = "workflow.v3.notify"
)

type notifyEvent struct {
	UserIDs   []uuid.UUID
	Title     string
	Content   string
	ActionURL string
	DedupKey  string
	BizID     *uuid.UUID
}

// SubscribeNotify 订阅工作流内部通知事件，事务提交后通过 platform Sender 投递。
func (s *Service) SubscribeNotify() {
	if s.bus == nil || s.sender == nil {
		return
	}
	s.bus.Subscribe(topicNotify, func(ctx context.Context, payload any) error {
		n, ok := payload.(notifyEvent)
		if !ok || len(n.UserIDs) == 0 {
			return nil
		}
		return s.sender.Send(ctx, platapi.SendReq{
			Scene:    NotifySceneCode,
			UserIDs:  n.UserIDs,
			Category: platapi.CategoryApproval,
			Level:    platapi.LevelWarn,
			Title:    n.Title,
			Content:  n.Content,
			Vars: map[string]any{
				"title":     n.Title,
				"content":   n.Content,
				"actionUrl": n.ActionURL,
			},
			BizType:   "workflow",
			BizID:     n.BizID,
			ActionURL: n.ActionURL,
			DedupKey:  n.DedupKey,
		})
	})
}

func (s *Service) publishNotify(ctx context.Context, ev notifyEvent) {
	if s.bus == nil || s.sender == nil || len(ev.UserIDs) == 0 {
		return
	}
	s.bus.PublishAfterCommit(ctx, topicNotify, ev)
}

// RunTimeoutScan 扫描超时的待办任务，按节点 timeoutAction 执行提醒 / 自动通过 / 自动驳回。
func (s *Service) RunTimeoutScan(ctx context.Context) error {
	now := time.Now()
	var tasks []model.WfTask
	if err := pgdb.DB(ctx).Table("wf_task t").
		Joins("JOIN wf_instance i ON i.id = t.instance_id AND i.deleted_at IS NULL AND i.status = ?", wfapi.StatusRunning).
		Where("t.status = ? AND t.due_at IS NOT NULL AND t.due_at <= ?", wfapi.TaskPending, now).
		Order("t.due_at ASC").
		Select("t.*").
		Limit(200).
		Find(&tasks).Error; err != nil {
		return err
	}
	for _, t := range tasks {
		var inst model.WfInstance
		if err := pgdb.DB(ctx).First(&inst, "id = ?", t.InstanceID).Error; err != nil || inst.Status != wfapi.StatusRunning {
			continue
		}
		n := engine.FindNode(inst.FlowSnapshot.Root, t.NodeID)
		if n == nil {
			continue
		}
		switch n.TimeoutAction {
		case "auto_pass":
			sysIdent := &auth.Identity{UserID: t.AssigneeID, Username: "系统超时处理", IsAdmin: true}
			sysCtx := auth.IntoCtx(ctx, sysIdent)
			if _, err := s.HandleTask(sysCtx, sysIdent, t.ID, HandleTaskInput{Action: wfapi.ActionApprove, Comment: "超时自动通过"}); err != nil {
				// 失败时顺延 15 分钟再试，避免单条失败任务占满队列导致后续任务饥饿
				nextTry := now.Add(15 * time.Minute)
				_ = pgdb.DB(ctx).Model(&model.WfTask{}).Where("id = ?", t.ID).Update("due_at", &nextTry).Error
			}
		case "auto_reject":
			sysIdent := &auth.Identity{UserID: t.AssigneeID, Username: "系统超时处理", IsAdmin: true}
			sysCtx := auth.IntoCtx(ctx, sysIdent)
			if _, err := s.HandleTask(sysCtx, sysIdent, t.ID, HandleTaskInput{Action: wfapi.ActionReject, Comment: "超时自动驳回"}); err != nil {
				nextTry := now.Add(15 * time.Minute)
				_ = pgdb.DB(ctx).Model(&model.WfTask{}).Where("id = ?", t.ID).Update("due_at", &nextTry).Error
			}
		default:
			// remind：发送提醒并将下次提醒时间顺延 1 小时，防止固定 Limit(200) 重复扫同一批任务造成饥饿
			nextRemind := now.Add(time.Hour)
			_ = pgdb.DB(ctx).Model(&model.WfTask{}).Where("id = ?", t.ID).Update("due_at", &nextRemind).Error
			s.publishNotify(ctx, notifyEvent{
				UserIDs:   []uuid.UUID{t.AssigneeID},
				Title:     fmt.Sprintf("审批超时提醒：%s", inst.Title),
				Content:   fmt.Sprintf("「%s」节点「%s」已超时，请尽快处理", inst.DefName, t.NodeName),
				ActionURL: fmt.Sprintf("/workflow/instances/detail?id=%s", inst.ID),
				DedupKey:  fmt.Sprintf("wf:timeout:%s:%s", t.ID, now.Format("2006010215")),
				BizID:     &inst.ID,
			})
		}
	}
	return nil
}
