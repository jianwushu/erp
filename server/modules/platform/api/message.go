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

// 消息内容格式常量。
const (
	FormatAuto     = "auto"     // 按渠道能力自动选最优格式（卡片/Markdown/纯文本）
	FormatText     = "text"     // 纯文本
	FormatMarkdown = "markdown" // 通用轻量 Markdown
)

// 群机器人 @ 策略常量。
const (
	MentionNone       = "none"       // 不 @ 人
	MentionAll        = "all"        // @全体成员
	MentionRecipients = "recipients" // @业务接收人
	MentionCustom     = "custom"     // @规则中指定的自定义人员
)

// 自建应用投递模式常量。
const (
	DeliverPerUser = "per_user" // 按业务接收人定向推送
	DeliverBatch   = "batch"    // 批量推送（含指定角色/用户/应用全员，适合早报等）
)

// 外部推送渠道类型常量。
const (
	ChannelWeCom     = "wecom"      // 企业微信群机器人 Webhook（群内广播）
	ChannelDingTalk  = "dingtalk"   // 钉钉群机器人 Webhook（群内广播）
	ChannelFeishu    = "feishu"     // 飞书群机器人 Webhook（群内广播）
	ChannelSMTP      = "smtp"       // 邮件 SMTP
	ChannelWeComApp  = "wecom_app"  // 企业微信自建应用消息（支持定向/批量推送）
	ChannelFeishuApp = "feishu_app" // 飞书自建应用消息（支持定向/批量推送）
)

// IsPerUserChannel 判断是否支持按成员定向/批量推送的自建应用渠道（而非群机器人广播）。
func IsPerUserChannel(channelType string) bool {
	return channelType == ChannelWeComApp || channelType == ChannelFeishuApp
}

// BoolPtr 返回 bool 指针，便于填写 SceneMeta.DefaultInbox 等可选字段。
func BoolPtr(v bool) *bool { return &v }

// VarHint 声明业务场景可用的模板变量说明（供前台配置模板时参考）。
type VarHint struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// SceneMeta 业务消息场景注册元数据（启动时由业务模块声明，供前台路由配置与兜底使用）。
type SceneMeta struct {
	Code         string    `json:"code"`                   // 必填：全局唯一场景码，如 "workflow.notify"
	Module       string    `json:"module"`                 // 必填：归属模块标识，如 "workflow"
	Name         string    `json:"name"`                   // 必填：场景显示名称
	Category     string    `json:"category"`               // 必填：默认分类（approval/alert/shortage/system）
	DefaultLevel string    `json:"defaultLevel"`           // 必填：默认级别（info/warn/urgent）
	Description  string    `json:"description,omitempty"`  // 可选：触发时机说明
	DefaultInbox *bool     `json:"defaultInbox,omitempty"` // 可选：未配置路由时默认是否落站内信（nil 视为 true）
	AudienceHint string    `json:"audienceHint,omitempty"` // 可选：默认接收人来源提示
	IsBroadcast  bool      `json:"isBroadcast,omitempty"`  // 可选：是否为无特定接收人的广播/早报类场景
	VarHints     []VarHint `json:"varHints,omitempty"`     // 可选：支持的模板变量清单
}

// MessageFile 随消息投递的文件附件（二选一：传 FileID 复用 platform/file，或直接传 FileName+Content）。
type MessageFile struct {
	FileID   *uuid.UUID `json:"fileId,omitempty"`
	FileName string     `json:"fileName,omitempty"`
	MimeType string     `json:"mimeType,omitempty"`
	Content  []byte     `json:"-"`
}

// SendReq 发送站内信及外部推送的统一请求。
type SendReq struct {
	Scene       string         // 推荐：已注册的场景码（如 "workflow.notify"），用于匹配前台路由规则
	UserIDs     []uuid.UUID    // 默认业务接收人 ID
	PermCodes   []string       // 按权限码展开的业务接收人
	Category    string         // 分类（留空时自动取 SceneMeta.Category 或 system）
	Level       string         // 级别（留空时自动取 SceneMeta.DefaultLevel 或 info）
	Format      string         // 可选内容格式（auto/text/markdown）
	Title       string         // 标题
	Content     string         // 正文（支持通用轻量 Markdown）
	Vars        map[string]any // 可选结构化变量（供前台轻量模板渲染）
	Files       []MessageFile  // 可选文件附件（支持企微/飞书自建应用、企微机器人、SMTP）
	BizType     string
	BizID       *uuid.UUID
	ActionURL   string
	DedupKey    string
	DedupWindow time.Duration // 去重窗口，<=0 时默认 24h
	SkipInbox   bool          // 兼容保留：未命中场景路由时，为 true 则跳过站内信落库
}

// Sender 消息中心对外契约，供其他业务模块可选依赖。
// 拆卸消息子域后由 NoopSender 替代，业务模块无需改动。
type Sender interface {
	Send(ctx context.Context, req SendReq) error
	RegisterScene(meta SceneMeta)
}

// NoopSender 空实现：当消息子域被拆卸或未注入时安全吞掉所有注册与发送调用。
type NoopSender struct{}

func (NoopSender) Send(_ context.Context, _ SendReq) error { return nil }
func (NoopSender) RegisterScene(_ SceneMeta)               {}

// OrNoop 若传入 nil 则返回 NoopSender，避免业务模块到处判空。
func OrNoop(s Sender) Sender {
	if s == nil {
		return NoopSender{}
	}
	return s
}
