package service

import (
	"context"
	"encoding/json"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// ResolveRoleUsers 返回启用角色编码对应的去重用户 ID 列表。
func ResolveRoleUsers(ctx context.Context, roleCodes []string) ([]uuid.UUID, error) {
	codes := make([]string, 0, len(roleCodes))
	for _, c := range roleCodes {
		if c = strings.TrimSpace(c); c != "" {
			codes = append(codes, c)
		}
	}
	if len(codes) == 0 {
		return nil, nil
	}
	var ids []uuid.UUID
	err := pgdb.DB(ctx).
		Table("sys_user_role ur").
		Select("DISTINCT ur.user_id").
		Joins("JOIN sys_role r ON r.id = ur.role_id").
		Where("r.code IN ? AND r.status = 1 AND r.deleted_at IS NULL", codes).
		Pluck("ur.user_id", &ids).Error
	return ids, err
}

// UserIdentities 批量查询用户的外部推送身份（sys_user.ext.wecomUserId / feishuOpenId 与 email）。
func UserIdentities(ctx context.Context, userIDs []uuid.UUID) ([]coreapi.UserIdentity, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var rows []struct {
		ID    uuid.UUID
		Email string
		Ext   []byte
	}
	if err := pgdb.DB(ctx).Table("sys_user").
		Select("id, email, ext").
		Where("id IN ? AND deleted_at IS NULL", userIDs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]coreapi.UserIdentity, 0, len(rows))
	for _, r := range rows {
		ident := coreapi.UserIdentity{
			UserID: r.ID,
			Email:  strings.TrimSpace(r.Email),
		}
		if len(r.Ext) > 0 {
			var ext map[string]any
			if err := json.Unmarshal(r.Ext, &ext); err == nil {
				ident.WeComUserID = firstExtString(ext, "wecomUserId", "wecom_userid")
				ident.FeishuOpenID = firstExtString(ext, "feishuOpenId", "feishu_open_id")
			}
		}
		out = append(out, ident)
	}
	return out, nil
}

func firstExtString(ext map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := ext[k].(string); ok {
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		}
	}
	return ""
}
