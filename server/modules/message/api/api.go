package api

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// 消息分类常量。
const (
	CategoryApproval = "approval"
	CategoryAlert    = "alert"
	CategoryShortage = "shortage"
	CategorySystem   = "system"
)

// 消息级别常量（info < warn < urgent）。
const (
	LevelInfo   = "info"
	LevelWarn   = "warn"
	LevelUrgent = "urgent"
)

// 外部推送渠道类型常量。
const (
	ChannelWeCom    = "wecom"
	ChannelDingTalk = "dingtalk"
	ChannelFeishu   = "feishu"
	ChannelSMTP     = "smtp"
)

// SendReq 发送站内信及外部推送的统一请求。
type SendReq struct {
	UserIDs     []uuid.UUID
	RoleCodes   []string
	Category    string
	Level       string
	Title       string
	Content     string
	BizType     string
	BizID       *uuid.UUID
	ActionURL   string
	DedupKey    string
	DedupWindow time.Duration // 去重窗口，<=0 时默认 24h
}

// Sender 消息中心对外发送契约，供其他业务模块依赖。
type Sender interface {
	Send(ctx context.Context, req SendReq) error
}
