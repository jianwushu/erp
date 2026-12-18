package message

import (
	"context"

	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
)

func clampMessagePage(page, pageSize int) httpx.PageQuery {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return httpx.PageQuery{Page: page, PageSize: pageSize}
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type listInboxIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Category string `json:"category,omitempty" desc:"消息分类筛选"`
		Level    string `json:"level,omitempty" desc:"消息级别筛选：info/warn/error/urgent"`
		IsRead   *bool  `json:"isRead,omitempty" desc:"是否已读筛选"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"message_inbox_list",
		"分页查询当前用户的站内通知与业务预警消息（每页最多 50 条）",
		PermInboxList,
		ext.RiskRead,
		func(ctx context.Context, in listInboxIn) (any, error) {
			id, ok := auth.FromCtx(ctx)
			if !ok || id.UserID == uuid.Nil {
				return nil, httpx.UnauthorizedKey("appkit.unauthorized")
			}
			pq := clampMessagePage(in.Page, in.PageSize)
			return m.svc.ListMyInbox(ctx, id.UserID, pq, in.Category, in.Level, in.IsRead)
		},
	))

	type emptyIn struct{}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"message_unread_count",
		"查询当前用户的未读站内消息总数",
		PermInboxList,
		ext.RiskRead,
		func(ctx context.Context, _ emptyIn) (any, error) {
			id, ok := auth.FromCtx(ctx)
			if !ok || id.UserID == uuid.Nil {
				return nil, httpx.UnauthorizedKey("appkit.unauthorized")
			}
			cnt, err := m.svc.UnreadCount(ctx, id.UserID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"unreadCount": cnt}, nil
		},
	))
}
