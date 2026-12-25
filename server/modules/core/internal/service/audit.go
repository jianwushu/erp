package service

import (
	"context"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// ResolveUserNames 批量解析用户显示名（昵称优先，昵称为空时回退用户名）。
// 已删除用户仍会返回姓名，保证历史审计信息可读。
func ResolveUserNames(ctx context.Context, ids ...*uuid.UUID) map[uuid.UUID]string {
	uniq := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if id == nil || *id == uuid.Nil || seen[*id] {
			continue
		}
		seen[*id] = true
		uniq = append(uniq, *id)
	}
	out := make(map[uuid.UUID]string, len(uniq))
	if len(uniq) == 0 {
		return out
	}
	var rows []struct {
		ID       uuid.UUID
		Username string
		Nickname string
	}
	if err := pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname").
		Where("id IN ?", uniq).
		Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		if r.Nickname != "" {
			out[r.ID] = r.Nickname
		} else {
			out[r.ID] = r.Username
		}
	}
	return out
}

// ResolveUserNamesByIDs 按用户 ID 列表解析显示名（供 core/api.UserDirectory 实现调用）。
func ResolveUserNamesByIDs(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]string {
	ptrs := make([]*uuid.UUID, 0, len(ids))
	for i := range ids {
		ptrs = append(ptrs, &ids[i])
	}
	return ResolveUserNames(ctx, ptrs...)
}

// AuditName 从姓名映射中取出指定用户 ID 的显示名。
func AuditName(names map[uuid.UUID]string, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return names[*id]
}

// fillAuditNames 批量回填列表项的创建人 / 更新人显示名。
func fillAuditNames[T any](
	ctx context.Context,
	list []T,
	auditIDs func(*T) (*uuid.UUID, *uuid.UUID),
	setNames func(*T, string, string),
) {
	if len(list) == 0 {
		return
	}
	ids := make([]*uuid.UUID, 0, len(list)*2)
	for i := range list {
		created, updated := auditIDs(&list[i])
		ids = append(ids, created, updated)
	}
	names := ResolveUserNames(ctx, ids...)
	for i := range list {
		created, updated := auditIDs(&list[i])
		setNames(&list[i], AuditName(names, created), AuditName(names, updated))
	}
}
