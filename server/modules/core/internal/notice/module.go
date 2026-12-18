package notice

import (
	"context"

	"base-admin/modules/core/internal/notice/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

type Module struct {
	svc *Service
	h   *handler
}

func New() *Module { return &Module{} }

func (m *Module) Name() string { return "notice" }

func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc = newService()
	m.h = newHandler(m.svc)

	type listNoticeIn struct {
		httpx.PageQuery
		Keyword string `json:"keyword,omitempty" desc:"公告标题或内容关键字"`
		Type    string `json:"type,omitempty" desc:"公告类型编码"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool[listNoticeIn](
		"notice_list",
		"按关键字或类型分页查询系统通知公告",
		PermList,
		ext.RiskRead,
		func(ctx context.Context, in listNoticeIn) (any, error) {
			return m.svc.List(ctx, in.PageQuery, in.Keyword, in.Type, nil)
		},
	))

	type createNoticeIn struct {
		Title   string `json:"title" binding:"required" desc:"公告标题"`
		Type    string `json:"type,omitempty" desc:"公告类型，默认 notice"`
		Content string `json:"content,omitempty" desc:"公告正文内容"`
		Status  int16  `json:"status,omitempty" desc:"1 发布 / 0 草稿"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool[createNoticeIn](
		"notice_create",
		"创建一条系统通知公告（写操作，需令牌开启 allowWrite）",
		PermAdd,
		ext.RiskWrite,
		func(ctx context.Context, in createNoticeIn) (any, error) {
			item := &NoticeItem{
				Title:   in.Title,
				Type:    in.Type,
				Content: in.Content,
				Status:  in.Status,
			}
			if err := m.svc.Create(ctx, item); err != nil {
				return nil, err
			}
			return item, nil
		},
	))
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "core",
		SchemaFile: "server/modules/core/sql/schema.sql",
		SeedFile:   "server/modules/core/sql/seed.sql",
		TenantFile: "server/modules/core/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "notice_item", Columns: []string{"id", "title", "type", "content", "status", "version"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/notice")
	g.GET("/latest", m.h.latest) // 登录用户首页卡片可见
	g.GET("", r.Perm(PermList), m.h.list)
	g.POST("", r.Perm(PermAdd), r.OperLog("通知公告", httpx.OpCreate), m.h.create)
	g.PUT("/:id", r.Perm(PermEdit), r.OperLog("通知公告", httpx.OpUpdate), m.h.update)
	g.DELETE("/:id", r.Perm(PermRemove), r.OperLog("通知公告", httpx.OpDelete), m.h.remove)
}
