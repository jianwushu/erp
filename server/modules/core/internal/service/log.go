package service

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func (s *Service) writeLoginLog(ctx context.Context, username, ip, ua string, status int16, msg string) {
	rec := model.SysLoginLog{
		ID:        pgdb.NewID(),
		Username:  username,
		IP:        ip,
		UserAgent: ua,
		Status:    status,
		Msg:       msg,
		LoginAt:   time.Now(),
	}
	_ = pgdb.DB(ctx).Create(&rec).Error
}

func (s *Service) ListLoginLogs(ctx context.Context, q httpx.PageQuery, username string, status *int16) (httpx.PageResult[model.SysLoginLog], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.SysLoginLog{})
	if kw := strings.TrimSpace(username); kw != "" {
		db = db.Where("username ILIKE ?", "%"+kw+"%")
	}
	if status != nil {
		db = db.Where("status = ?", *status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.SysLoginLog]{}, err
	}
	var list []model.SysLoginLog
	if err := db.Order("login_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.SysLoginLog]{}, err
	}
	return httpx.PageResult[model.SysLoginLog]{List: list, Total: total}, nil
}

func (s *Service) ListOperLogs(ctx context.Context, q httpx.PageQuery, keyword string, status *int16) (httpx.PageResult[model.SysOperLog], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.SysOperLog{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(title ILIKE ? OR username ILIKE ? OR path ILIKE ?)", like, like, like)
	}
	if status != nil {
		db = db.Where("status = ?", *status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.SysOperLog]{}, err
	}
	var list []model.SysOperLog
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.SysOperLog]{}, err
	}
	return httpx.PageResult[model.SysOperLog]{List: list, Total: total}, nil
}

type operLogEntry struct {
	tenantID uuid.UUID
	item     model.SysOperLog
}

// AsyncOperLogSink 异步批量写入操作日志，队列满时降级丢弃并计数告警。
type AsyncOperLogSink struct {
	db      *pgdb.Database
	logger  *zap.Logger
	runner  func() ext.TenantRunner
	ch      chan operLogEntry
	dropped atomic.Int64
	stopCh  chan struct{}
	wg      sync.WaitGroup
}

func NewAsyncOperLogSink(db *pgdb.Database, logger *zap.Logger, runner func() ext.TenantRunner) *AsyncOperLogSink {
	return &AsyncOperLogSink{
		db:     db,
		logger: logger,
		runner: runner,
		ch:     make(chan operLogEntry, 1024),
		stopCh: make(chan struct{}),
	}
}

func (s *AsyncOperLogSink) Start() {
	s.wg.Add(1)
	go s.loop()
}

func (s *AsyncOperLogSink) Stop() {
	close(s.stopCh)
	s.wg.Wait()
}

func (s *AsyncOperLogSink) Record(ctx context.Context, rec httpx.OperLogRecord) {
	tid, _ := tenant.IDFromCtx(ctx)
	entry := operLogEntry{
		tenantID: tid,
		item: model.SysOperLog{
			ID:        pgdb.NewID(),
			Title:     rec.Title,
			OpType:    rec.OpType,
			Method:    rec.Method,
			Path:      rec.Path,
			IP:        rec.IP,
			UserID:    rec.UserID,
			Username:  rec.Username,
			ReqBody:   rec.ReqBody,
			Status:    rec.Status,
			ErrMsg:    rec.ErrMsg,
			CostMs:    rec.CostMs,
			CreatedAt: rec.CreatedAt,
		},
	}
	select {
	case s.ch <- entry:
	default:
		n := s.dropped.Add(1)
		if n == 1 || n%100 == 0 {
			s.logger.Warn("oper log queue full, dropping records", zap.Int64("droppedTotal", n))
		}
	}
}

func (s *AsyncOperLogSink) loop() {
	defer s.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	batch := make([]operLogEntry, 0, 64)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		// 按 tenantID 分组落库，兼容租户 RLS 策略与单体模式
		groups := make(map[uuid.UUID][]model.SysOperLog)
		for _, e := range batch {
			groups[e.tenantID] = append(groups[e.tenantID], e.item)
		}
		baseCtx := s.db.IntoCtx(context.Background())
		if s.runner != nil {
			baseCtx = tenant.WithRunner(baseCtx, s.runner())
		}
		for tid, items := range groups {
			ctx, cancel := context.WithTimeout(baseCtx, 5*time.Second)
			writeFn := func(execCtx context.Context) error {
				return pgdb.DB(execCtx).Create(&items).Error
			}
			var err error
			if tid != uuid.Nil {
				err = tenant.With(ctx, tid, writeFn)
			} else {
				err = writeFn(ctx)
			}
			cancel()
			if err != nil {
				s.logger.Error("flush oper logs failed", zap.Int("count", len(items)), zap.Error(err))
			}
		}
		batch = batch[:0]
	}

	for {
		select {
		case item := <-s.ch:
			batch = append(batch, item)
			if len(batch) >= 64 {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-s.stopCh:
			for {
				select {
				case item := <-s.ch:
					batch = append(batch, item)
					if len(batch) >= 64 {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}
