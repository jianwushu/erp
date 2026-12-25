package message

import (
	coreapi "base-admin/modules/core/api"
	msgapi "base-admin/modules/platform/api"
	"base-admin/modules/platform/message/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

type Module struct {
	svc     *Service
	h       *handler
	userDir coreapi.UserDirectory
}

func New(userDir coreapi.UserDirectory) *Module {
	return &Module{svc: newService(userDir), userDir: userDir}
}

func (m *Module) Name() string { return "message" }

func (m *Module) DependsOn() []string { return []string{"core"} }

// Sender 暴露消息发送契约，供其他模块在 registry 或装配阶段注入依赖。
func (m *Module) Sender() msgapi.Sender {
	if m.svc == nil {
		m.svc = newService(m.userDir)
	}
	return m.svc
}

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	if m.svc == nil {
		m.svc = newService(m.userDir)
	}
	m.svc.setKernel(k)
	m.h = newHandler(m.svc)
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "message",
		SchemaFile: "server/modules/platform/sql/schema.sql",
		SeedFile:   "server/modules/platform/sql/seed.sql",
		TenantFile: "server/modules/platform/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "msg_inbox",
				Columns: []string{"id", "user_id", "category", "level", "title", "content", "biz_type", "biz_id", "action_url", "is_read", "read_at", "dedup_key", "created_at"},
				Tenant:  true,
			},
			{
				Name:    "msg_channel_config",
				Columns: []string{"id", "name", "channel_type", "webhook_url", "secret", "corp_id", "agent_id", "app_id", "portal_base_url", "smtp_host", "smtp_port", "smtp_user", "smtp_pass", "smtp_from", "min_level", "categories", "status", "remark"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/message")

	// 站内消息
	g.GET("/inbox", r.Perm(PermInboxList), m.h.listInbox)
	g.GET("/inbox/unread-count", m.h.unreadCount)
	g.POST("/inbox/:id/read", m.h.markRead)
	g.POST("/inbox/read-all", m.h.markAllRead)
	g.POST("/inbox/batch-delete", m.h.deleteInboxBatch)
	g.DELETE("/inbox/:id", m.h.deleteInbox)

	// 推送渠道
	g.GET("/channels", r.Perm(PermChannelList), m.h.listChannels)
	g.POST("/channels", r.Perm(PermChannelManage), r.OperLog("推送渠道", httpx.OpCreate), m.h.createChannel)
	g.PUT("/channels/:id", r.Perm(PermChannelManage), r.OperLog("推送渠道", httpx.OpUpdate), m.h.updateChannel)
	g.DELETE("/channels/:id", r.Perm(PermChannelManage), r.OperLog("推送渠道", httpx.OpDelete), m.h.deleteChannel)
	g.POST("/channels/:id/test", r.Perm(PermChannelManage), r.OperLog("推送渠道测试", httpx.OpOther), m.h.testChannel)
}
