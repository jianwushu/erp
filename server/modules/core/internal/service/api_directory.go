package service

import (
	"context"

	coreapi "base-admin/modules/core/api"

	"github.com/google/uuid"
)

// 编译期断言：*Service 实现 core/api.UserDirectory（= core/api.Service）。
var _ coreapi.UserDirectory = (*Service)(nil)

func (s *Service) ResolveRoleUsers(ctx context.Context, roleCodes []string) ([]uuid.UUID, error) {
	return ResolveRoleUsers(ctx, roleCodes)
}

func (s *Service) UserIdentities(ctx context.Context, userIDs []uuid.UUID) ([]coreapi.UserIdentity, error) {
	return UserIdentities(ctx, userIDs)
}

func (s *Service) UserNames(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	return ResolveUserNamesByIDs(ctx, userIDs), nil
}
