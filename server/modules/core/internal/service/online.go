package service

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

func (s *Service) listAdminUserIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var adminIDs []uuid.UUID
	err := pgdb.DB(ctx).Table("sys_user_role ur").
		Distinct("ur.user_id").
		Joins("JOIN sys_role r ON r.id = ur.role_id").
		Where("ur.user_id IN ? AND r.code = ? AND r.is_builtin = true AND r.deleted_at IS NULL", userIDs, coreapi.RoleCodeSuperAdmin).
		Pluck("ur.user_id", &adminIDs).Error
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]bool, len(adminIDs))
	for _, id := range adminIDs {
		res[id] = true
	}
	return res, nil
}

func (s *Service) ListOnlineSessions(ctx context.Context, username string) ([]auth.Session, error) {
	keys, err := s.k.Cache.Keys(ctx, sessionKeyPrefix)
	if err != nil {
		return nil, err
	}
	sessions := make([]auth.Session, 0, len(keys))
	userIDSet := make(map[uuid.UUID]struct{}, len(keys))
	for _, k := range keys {
		raw, err := s.k.Cache.Get(ctx, k)
		if err != nil {
			continue
		}
		var sess auth.Session
		if err := json.Unmarshal([]byte(raw), &sess); err != nil {
			continue
		}
		if username != "" && !strings.Contains(strings.ToLower(sess.Username), strings.ToLower(username)) {
			continue
		}
		sessions = append(sessions, sess)
		if sess.UserID != uuid.Nil {
			userIDSet[sess.UserID] = struct{}{}
		}
	}

	// 非超级管理员查看在线用户时隐藏超级管理员会话，避免暴露与越权操作。
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil || !sc.IsAdmin {
		userIDs := make([]uuid.UUID, 0, len(userIDSet))
		for uid := range userIDSet {
			userIDs = append(userIDs, uid)
		}
		adminIDs, err := s.listAdminUserIDs(ctx, userIDs)
		if err != nil {
			return nil, err
		}
		filtered := sessions[:0]
		for _, sess := range sessions {
			if adminIDs[sess.UserID] {
				continue
			}
			filtered = append(filtered, sess)
		}
		sessions = filtered
	}

	sort.Slice(sessions, func(i, j int) bool { return sessions[i].LoginAt.After(sessions[j].LoginAt) })
	return sessions, nil
}

func (s *Service) ForceLogout(ctx context.Context, sessionID string) error {
	raw, err := s.k.Cache.Get(ctx, sessionKeyPrefix+sessionID)
	if err == nil {
		var rec storedSession
		if json.Unmarshal([]byte(raw), &rec) == nil {
			sc, ok := authz.FromCtx(ctx)
			operatorIsAdmin := ok && sc != nil && sc.IsAdmin
			me, hasMe := auth.FromCtx(ctx)
			isSelfLogout := hasMe && me.SessionID == sessionID
			if !operatorIsAdmin && !isSelfLogout && rec.UserID != uuid.Nil {
				targetIsAdmin, checkErr := s.isUserAdmin(ctx, rec.UserID)
				if checkErr != nil {
					return checkErr
				}
				if targetIsAdmin {
					return httpx.ForbiddenKey("core.auth.cannot_kick_admin")
				}
			}
			if rec.RefreshToken != "" {
				_ = s.k.Cache.Del(ctx, refreshKeyPrefix+rec.RefreshToken)
			}
		}
	}
	return s.k.Cache.Del(ctx, sessionKeyPrefix+sessionID)
}
