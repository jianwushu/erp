package service

import (
	"context"
	"fmt"
	"strings"

	msgapi "base-admin/modules/platform/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/log"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// NotifyTopic 审批通知事件主题。
// 审批业务在事务内通过 PublishAfterCommit 发布，事务提交后由本模块订阅者统一调用消息中心 Sender，
// 写入站内信并按推送渠道订阅配置外推，避免事务回滚导致误通知或推送早于提交。
const NotifyTopic = "workflow.notify"

// NotifySceneCode 审批流在消息中心注册的唯一业务场景码。
const NotifySceneCode = "workflow.notify"

// 审批通知跳转的前端路由。
const (
	notifyURLTodo = "/workflow/todo"
	notifyURLCC   = "/workflow/cc"
	notifyURLMine = "/workflow/mine"
)

// notifyEvent 审批通知事件载荷（仅进程内流转，不序列化）。
type notifyEvent struct {
	UserIDs   []uuid.UUID
	Title     string
	Content   string
	ActionURL string
	DedupKey  string
	Level     string
	BizID     *uuid.UUID
}

// enqueueNotify 在事务上下文发布审批通知事件，提交后统一派发。
func (s *Service) enqueueNotify(ctx context.Context, ev notifyEvent) {
	if s == nil || s.k == nil || s.k.Events == nil {
		return
	}
	if len(ev.UserIDs) == 0 || strings.TrimSpace(ev.Title) == "" {
		return
	}
	if ev.Level == "" {
		ev.Level = msgapi.LevelWarn
	}
	ev.Title = truncateRunes(strings.TrimSpace(ev.Title), 190)
	s.k.Events.PublishAfterCommit(ctx, NotifyTopic, ev)
}

// HandleNotifyEvent 订阅审批通知事件：调用消息中心 Sender 写入站内信并异步外推。
func (s *Service) HandleNotifyEvent(ctx context.Context, payload any) error {
	ev, ok := payload.(notifyEvent)
	if !ok {
		if p, okPtr := payload.(*notifyEvent); okPtr && p != nil {
			ev = *p
		} else {
			return nil
		}
	}
	if s.msg == nil {
		return nil
	}
	err := s.msg.Send(ctx, msgapi.SendReq{
		Scene:     NotifySceneCode,
		UserIDs:   ev.UserIDs,
		Category:  msgapi.CategoryApproval,
		Level:     ev.Level,
		Title:     ev.Title,
		Content:   ev.Content,
		Vars: map[string]any{
			"title":     ev.Title,
			"content":   ev.Content,
			"actionUrl": ev.ActionURL,
		},
		BizType:   "workflow",
		BizID:     ev.BizID,
		ActionURL: ev.ActionURL,
		DedupKey:  ev.DedupKey,
	})
	if err != nil {
		log.FromCtx(ctx).Warn("workflow: send approval notification failed",
			zap.String("dedupKey", ev.DedupKey),
			zap.Error(err),
		)
	}
	return nil
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max])
}

func instanceBizID(inst *model.WfInstance) *uuid.UUID {
	if inst == nil || inst.ID == uuid.Nil {
		return nil
	}
	id := inst.ID
	return &id
}

func approvalContent(inst *model.WfInstance, nodeName, extra string) string {
	parts := make([]string, 0, 5)
	if inst.DefinitionName != "" {
		parts = append(parts, "**流程**："+inst.DefinitionName)
	}
	if nodeName != "" {
		parts = append(parts, "**节点**："+nodeName)
	}
	if inst.InitiatorName != "" {
		parts = append(parts, "**发起人**："+inst.InitiatorName)
	}
	if inst.Summary != "" {
		parts = append(parts, "**摘要**："+inst.Summary)
	}
	if extra != "" {
		parts = append(parts, extra)
	}
	return strings.Join(parts, "\n")
}

// notifyTaskAssigned 通知新产生的待办任务处理人。
func (s *Service) notifyTaskAssigned(ctx context.Context, inst *model.WfInstance, task *model.WfTask, prefix, dedupKey string) {
	if inst == nil || task == nil || task.AssigneeID == uuid.Nil {
		return
	}
	if dedupKey == "" && task.ID != uuid.Nil {
		dedupKey = "wf:todo:" + task.ID.String()
	}
	extra := ""
	if task.OriginalAssigneeID != nil && task.OriginalAssigneeName != "" {
		extra = "代理自：" + task.OriginalAssigneeName
	}
	s.enqueueNotify(ctx, notifyEvent{
		UserIDs:   []uuid.UUID{task.AssigneeID},
		Title:     prefix + inst.Title,
		Content:   approvalContent(inst, task.NodeName, extra),
		ActionURL: notifyURLTodo,
		DedupKey:  dedupKey,
		Level:     msgapi.LevelWarn,
		BizID:     instanceBizID(inst),
	})
}

// notifyCC 通知抄送接收人。
func (s *Service) notifyCC(ctx context.Context, inst *model.WfInstance, cc *model.WfCC) {
	if inst == nil || cc == nil || cc.UserID == uuid.Nil {
		return
	}
	s.enqueueNotify(ctx, notifyEvent{
		UserIDs:   []uuid.UUID{cc.UserID},
		Title:     "【抄送】" + inst.Title,
		Content:   approvalContent(inst, cc.NodeName, ""),
		ActionURL: notifyURLCC,
		DedupKey:  "wf:cc:" + cc.ID.String(),
		Level:     msgapi.LevelWarn,
		BizID:     instanceBizID(inst),
	})
}

// notifyResult 通知发起人审批终态结果。
func (s *Service) notifyResult(ctx context.Context, inst *model.WfInstance, status, operator, comment string) {
	if inst == nil || inst.InitiatorID == uuid.Nil {
		return
	}
	var prefix string
	switch status {
	case wfapi.StatusApproved:
		prefix = "【审批通过】"
	case wfapi.StatusRejected:
		prefix = "【审批驳回】"
	case wfapi.StatusWithdrawn:
		prefix = "【审批撤回】"
	default:
		return
	}
	extra := ""
	if operator != "" {
		extra = "处理人：" + operator
	}
	if comment != "" {
		if extra != "" {
			extra += "；"
		}
		extra += "意见：" + comment
	}
	s.enqueueNotify(ctx, notifyEvent{
		UserIDs:   []uuid.UUID{inst.InitiatorID},
		Title:     prefix + inst.Title,
		Content:   approvalContent(inst, "", extra),
		ActionURL: notifyURLMine,
		DedupKey:  fmt.Sprintf("wf:result:%s:%s", inst.ID.String(), status),
		Level:     msgapi.LevelWarn,
		BizID:     instanceBizID(inst),
	})
}
