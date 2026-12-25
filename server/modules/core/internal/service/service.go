package service

import (
	"base-admin/pkg/appkit/boot"

	"github.com/google/uuid"
)

// Service 聚合 core 模块全部业务逻辑，按功能域拆分为多个文件。
type Service struct {
	k *boot.Kernel
}

func New(k *boot.Kernel) *Service {
	return &Service{k: k}
}

// BindKernel 在模块 Setup 阶段绑定内核依赖（支持 New() 阶段提前暴露 core/api.AuthService）。
func (s *Service) BindKernel(k *boot.Kernel) {
	s.k = k
}

// sameUUIDSet 判断两个 UUID 集合是否一致，忽略顺序、重复项与 uuid.Nil。
func sameUUIDSet(a, b []uuid.UUID) bool {
	sa := uuidSetOf(a)
	sb := uuidSetOf(b)
	if len(sa) != len(sb) {
		return false
	}
	for id := range sa {
		if _, ok := sb[id]; !ok {
			return false
		}
	}
	return true
}

func uuidSetOf(ids []uuid.UUID) map[uuid.UUID]struct{} {
	set := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		set[id] = struct{}{}
	}
	return set
}
