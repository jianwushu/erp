package service

import (
	"context"
	"sync"

	"base-admin/modules/bill/api"
	msgapi "base-admin/modules/message/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/cache"
	"base-admin/pkg/appkit/event"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/pgdb"
	"go.uber.org/zap"
)

type outboxSub struct {
	topic    string
	consumer string
	handler  api.OutboxHandler
}

// Service bill 单据中台核心服务，实现 api.Service。
type Service struct {
	tx        *pgdb.TxManager
	cache     *cache.Client
	events    *event.Bus
	ext       *ext.Registry
	logger    *zap.Logger
	msgSender msgapi.Sender

	mu            sync.RWMutex
	specs         map[string]api.BillTypeSpec
	sources       map[string]api.SourceProvider
	executors     map[string]api.BizActionExecutor
	reconcilers   map[string]api.ReconcileChecker
	dashProviders map[string]api.DashboardProvider
	outboxSubs    map[string][]outboxSub
	paramCache  sync.Map // cacheKey -> string
	pubsubStop  func()
	notifyCh    chan struct{}
	stopCh      chan struct{}
	workerWg    sync.WaitGroup
	startedOnce sync.Once
	stoppedOnce sync.Once
}

var _ api.Service = (*Service)(nil)

// New 创建 bill 核心服务实例。
func New(msgSender msgapi.Sender) *Service {
	return &Service{
		msgSender:  msgSender,
		specs:         make(map[string]api.BillTypeSpec),
		sources:       make(map[string]api.SourceProvider),
		executors:     make(map[string]api.BizActionExecutor),
		reconcilers:   make(map[string]api.ReconcileChecker),
		dashProviders: make(map[string]api.DashboardProvider),
		outboxSubs:    make(map[string][]outboxSub),
		notifyCh:   make(chan struct{}, 16),
		stopCh:     make(chan struct{}),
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
		// 注册内置业务流程动作执行器（如 notify）
		s.registerBuiltinExecutors()
		// 注册兜底及已登记单据的 workflow 同步回调
		s.bindWorkflowHandlers()
		// 启动 Outbox 异步派发器
		s.workerWg.Add(1)
		go s.outboxLoop()
	})
	return nil
}

// Stop 优雅停止 Outbox 派发器与缓存订阅。
func (s *Service) Stop(_ context.Context) error {
	s.stoppedOnce.Do(func() {
		close(s.stopCh)
		if s.pubsubStop != nil {
			s.pubsubStop()
		}
		s.workerWg.Wait()
	})
	return nil
}
