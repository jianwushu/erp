package service

import (
	"context"
	"sync"

	"base-admin/modules/bill/api"
	msgapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/cache"
	"base-admin/pkg/appkit/event"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/pgdb"
	"go.uber.org/zap"
)

// Service bill 单据中台核心服务，实现 api.Service。
type Service struct {
	tx        *pgdb.TxManager
	cache     *cache.Client
	events    *event.Bus
	ext       *ext.Registry
	logger    *zap.Logger
	msgSender msgapi.Sender
	fileSvc   msgapi.Service

	mu              sync.RWMutex
	specs           map[string]api.BillTypeSpec
	sources         map[string]api.SourceProvider
	detailProviders map[string]api.DetailProvider
	unlinkHooks     map[string][]api.UnlinkHook
	reconcilers   map[string]api.ReconcileChecker
	dashProviders map[string]api.DashboardProvider
	paramCache    sync.Map // cacheKey -> string
	pubsubStop    func()
	startedOnce   sync.Once
	stoppedOnce   sync.Once
}

var _ api.Service = (*Service)(nil)

// New 创建 bill 核心服务实例。
func New(msgSender msgapi.Sender) *Service {
	return &Service{
		msgSender:     msgSender,
		specs:           make(map[string]api.BillTypeSpec),
		sources:         make(map[string]api.SourceProvider),
		detailProviders: make(map[string]api.DetailProvider),
		unlinkHooks:     make(map[string][]api.UnlinkHook),
		reconcilers:   make(map[string]api.ReconcileChecker),
		dashProviders: make(map[string]api.DashboardProvider),
	}
}

// BindKernel 在模块 Setup 阶段绑定内核依赖。
func (s *Service) BindKernel(k *boot.Kernel) {
	s.tx = k.Tx
	s.cache = k.Cache
	s.events = k.Events
	s.ext = k.Ext
	s.logger = k.Logger
}

// Start 启动参数缓存失效订阅、Outbox 内存唤醒派发协程，以及已注册单据的 workflow BizHandler。
func (s *Service) Start(ctx context.Context) error {
	s.startedOnce.Do(func() {
		if s.cache != nil && s.cache.PubSub != nil {
			cancel, err := s.cache.PubSub.Subscribe(ctx, paramInvalidateChannel, func(_ string) {
				s.clearParamCache()
			})
			if err == nil {
				s.pubsubStop = cancel
			}
		}
		// 注册兜底及已登记单据的 workflow 同步回调
		s.bindWorkflowHandlers()
	})
	return nil
}

// Stop 优雅停止缓存订阅。
func (s *Service) Stop(_ context.Context) error {
	s.stoppedOnce.Do(func() {
		if s.pubsubStop != nil {
			s.pubsubStop()
		}
	})
	return nil
}
