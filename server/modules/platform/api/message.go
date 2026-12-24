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
	ChannelWeCom     = "wecom"      // 企业微信群机器人 Webhook（群内广播）
	ChannelDingTalk  = "dingtalk"   // 钉钉群机器人 Webhook（群内广播）
	ChannelFeishu    = "feishu"     // 飞书群机器人 Webhook（群内广播）
	ChannelSMTP      = "smtp"       // 邮件 SMTP
	ChannelWeComApp  = "wecom_app"  // 企业微信自建应用消息（按成员 UserID 专人推送）
	ChannelFeishuApp = "feishu_app" // 飞书自建应用消息（按 open_id / 邮箱专人推送）
)

// 是否按接收人逐人推送的渠道类型（而非群内广播）。
func IsPerUserChannel(channelType string) bool {
	return channelType == ChannelWeComApp || channelType == ChannelFeishuApp
}

// SendReq 发送站内信及外部推送的统一请求。
type SendReq struct {
	UserIDs     []uuid.UUID
	PermCodes   []string
	Category    string
	Level       string
	Title       string
	Content     string
	BizType     string
	BizID       *uuid.UUID
	ActionURL   string
	DedupKey    string
	DedupWindow time.Duration // 去重窗口，<=0 时默认 24h
	SkipInbox   bool          // 为 true 时跳过站内信落库，仅触发外部渠道推送
}

// Sender 消息中心对外发送契约，供其他业务模块依赖。
type Sender interface {
	Send(ctx context.Context, req SendReq) error
}
