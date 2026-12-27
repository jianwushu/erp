package message

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StringSlice 用于持久化 PostgreSQL jsonb 字符串数组。
type StringSlice []string

func (s StringSlice) Value() (driver.Value, error) {
	if len(s) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal([]string(s))
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (s *StringSlice) Scan(src any) error {
	if src == nil {
		*s = StringSlice{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("message.StringSlice: unsupported scan type %T", src)
	}
	if len(raw) == 0 {
		*s = StringSlice{}
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*s = StringSlice(out)
	return nil
}

// InboxMessage 站内消息实体（不含 tenant_id，注册 tenant 模块时由 GORM 全局回调隔离）。
type InboxMessage struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	UserID    uuid.UUID  `gorm:"type:uuid;not null" json:"userId"`
	Category  string     `gorm:"size:32;not null;default:system" json:"category"`
	Level     string     `gorm:"size:16;not null;default:info" json:"level"`
	Title     string     `gorm:"size:200;not null" json:"title"`
	Content   string     `gorm:"type:text;not null;default:''" json:"content"`
	BizType   string     `gorm:"size:64;not null;default:''" json:"bizType"`
	BizID     *uuid.UUID `gorm:"type:uuid" json:"bizId,omitempty"`
	ActionURL string     `gorm:"size:300;not null;default:''" json:"actionUrl"`
	IsRead    bool       `gorm:"not null;default:false" json:"isRead"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	DedupKey  string     `gorm:"size:160;not null;default:''" json:"-"`
	CreatedAt time.Time  `gorm:"autoCreateTime" json:"createdAt"`
}

func (InboxMessage) TableName() string { return "msg_inbox" }

func (m *InboxMessage) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

// ChannelConfig 外部推送渠道配置（不含 tenant_id，注册 tenant 模块时由 GORM 全局回调隔离）。
// 群机器人（wecom/dingtalk/feishu）使用 WebhookURL；自建应用（wecom_app/feishu_app）按成员逐人推送，
// 使用 CorpID/AgentID（企业微信）或 AppID（飞书），密钥统一存放在 Secret 字段。
type ChannelConfig struct {
	pgdb.BaseModel
	Name          string      `gorm:"size:128;not null" json:"name"`
	ChannelType   string      `gorm:"size:32;not null" json:"channelType"`
	WebhookURL    string      `gorm:"size:500;not null;default:''" json:"webhookUrl"`
	Secret        string      `gorm:"size:256;not null;default:''" json:"secret,omitempty"`
	CorpID        string      `gorm:"size:64;not null;default:''" json:"corpId"`
	AgentID       int         `gorm:"not null;default:0" json:"agentId"`
	AppID         string      `gorm:"size:64;not null;default:''" json:"appId"`
	PortalBaseURL string      `gorm:"size:255;not null;default:''" json:"portalBaseUrl"`
	SMTPHost      string      `gorm:"size:128;not null;default:''" json:"smtpHost"`
	SMTPPort      int         `gorm:"not null;default:587" json:"smtpPort"`
	SMTPUser      string      `gorm:"size:128;not null;default:''" json:"smtpUser"`
	SMTPPass      string      `gorm:"size:256;not null;default:''" json:"smtpPass,omitempty"`
	SMTPFrom      string      `gorm:"size:128;not null;default:''" json:"smtpFrom"`
	MinLevel      string      `gorm:"size:16;not null;default:warn" json:"minLevel"`
	Categories    StringSlice `gorm:"type:jsonb;not null;default:'[]'" json:"categories"`
	Status        int16       `gorm:"not null;default:1" json:"status"`
	Remark        string      `gorm:"size:500;not null;default:''" json:"remark"`

	HasSecret     bool   `gorm:"-" json:"hasSecret"`
	HasSMTPPass   bool   `gorm:"-" json:"hasSmtpPass"`
	CreatedByName string `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string `gorm:"-" json:"updatedByName,omitempty"`
}

func (ChannelConfig) TableName() string { return "msg_channel_config" }

func (c *ChannelConfig) sanitizeForView() {
	c.HasSecret = c.Secret != ""
	c.HasSMTPPass = c.SMTPPass != ""
	c.Secret = ""
	c.SMTPPass = ""
	if c.Categories == nil {
		c.Categories = StringSlice{}
	}
}

// RouteTarget 场景路由中的单个渠道绑定策略（一个场景可绑定 0~N 个渠道，支持切渠道与多渠道并发）。
type RouteTarget struct {
	ChannelID     uuid.UUID `json:"channelId"`
	DeliverMode   string    `json:"deliverMode,omitempty"`   // per_user | batch（仅自建应用生效）
	BatchAll      bool      `json:"batchAll,omitempty"`      // 仅 batch 模式生效：推送应用全员（如早报）
	MentionMode   string    `json:"mentionMode,omitempty"`   // none | all | recipients | custom（仅群机器人生效）
	MentionEmails []string  `json:"mentionEmails,omitempty"` // mentionMode=custom 时按邮箱指定被 @ 成员
}

// RouteTargetList 用于持久化 PostgreSQL jsonb 渠道绑定数组。
type RouteTargetList []RouteTarget

func (l RouteTargetList) Value() (driver.Value, error) {
	if len(l) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal([]RouteTarget(l))
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (l *RouteTargetList) Scan(src any) error {
	if src == nil {
		*l = RouteTargetList{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("message.RouteTargetList: unsupported scan type %T", src)
	}
	if len(raw) == 0 {
		*l = RouteTargetList{}
		return nil
	}
	var out []RouteTarget
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = RouteTargetList(out)
	return nil
}

// SceneRoute 业务场景推送路由配置（不含 tenant_id，注册 tenant 模块时由 GORM 全局回调隔离）。
type SceneRoute struct {
	pgdb.BaseModel
	SceneCode      string          `gorm:"size:64;not null" json:"sceneCode"`
	Enabled        bool            `gorm:"not null;default:true" json:"enabled"`
	InboxEnabled   bool            `gorm:"not null;default:true" json:"inboxEnabled"`
	MsgFormat      string          `gorm:"size:16;not null;default:auto" json:"msgFormat"`
	TitleTpl       string          `gorm:"size:300;not null;default:''" json:"titleTpl"`
	ContentTpl     string          `gorm:"type:text;not null;default:''" json:"contentTpl"`
	Targets        RouteTargetList `gorm:"type:jsonb;not null;default:'[]'" json:"targets"`
	ExtraEmails    StringSlice     `gorm:"type:jsonb;not null;default:'[]'" json:"extraEmails"`
	ExtraRoleCodes StringSlice     `gorm:"type:jsonb;not null;default:'[]'" json:"extraRoleCodes"`
	Remark         string          `gorm:"size:500;not null;default:''" json:"remark"`
}

func (SceneRoute) TableName() string { return "msg_scene_route" }
