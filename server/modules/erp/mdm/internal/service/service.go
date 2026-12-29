package service

import (
	"context"
	"strings"
	"sync"

	mdmapi "base-admin/modules/erp/mdm/api"
	fileapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/cache"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

// Service mdm 基础资料核心服务，实现 mdm/api.Service。
type Service struct {
	tx          *pgdb.TxManager
	cache       *cache.Client
	ext         *ext.Registry
	logger      *zap.Logger
	fileSvc     fileapi.Service
	refMu       sync.RWMutex
	refCheckers map[string]mdmapi.RefChecker
}

var _ mdmapi.Service = (*Service)(nil)

func New() *Service {
	return &Service{}
}

func (s *Service) SetFileService(svc fileapi.Service) {
	s.fileSvc = svc
}

func (s *Service) BindKernel(k *boot.Kernel) {
	s.tx = k.Tx
	s.cache = k.Cache
	s.ext = k.Ext
	s.logger = k.Logger
}

func (s *Service) InTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.tx != nil {
		return s.tx.InTx(ctx, fn)
	}
	return fn(ctx)
}

func NormalizeStatus(status string) string {
	s := strings.TrimSpace(status)
	if s == "" {
		return "active"
	}
	return s
}

func sameUUIDPtr(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func decPtr(d decimal.Decimal) *decimal.Decimal {
	v := d
	return &v
}

func UniqueUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
