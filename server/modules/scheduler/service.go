package scheduler

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const defaultTimezone = "Asia/Shanghai"

type Config struct {
	Timezone string `mapstructure:"timezone"`
}

type UpdateJobReq struct {
	Name     string `json:"name"`
	CronExpr string `json:"cronExpr"`
	Status   int16  `json:"status"`
	Remark   string `json:"remark"`
	Version  int    `json:"version"`
}

func newCronParser() cron.Parser {
	return cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
}

// ValidateCronExpr 校验标准 5 段 Cron 表达式（支持 @hourly 等描述符）。
func ValidateCronExpr(expr string) error {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return errors.New("empty cron expression")
	}
	_, err := newCronParser().Parse(trimmed)
	return err
}

// hashJobKey 使用 FNV-1a 64-bit 将任务 Key 映射为 PostgreSQL Advisory Lock 所需的 int64 锁键。
func hashJobKey(jobKey string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(jobKey))
	return int64(h.Sum64())
}

type Service struct {
	ext    *ext.Registry
	logger *zap.Logger
	loc    *time.Location

	mu       sync.Mutex
	cron     *cron.Cron
	handlers map[string]ext.Job
	entryIDs map[string]cron.EntryID
	baseCtx  context.Context
	cancel   context.CancelFunc
	stopping bool
	wg       sync.WaitGroup
}

func newService(k *boot.Kernel, cfg Config) (*Service, error) {
	tz := strings.TrimSpace(cfg.Timezone)
	if tz == "" {
		tz = defaultTimezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("scheduler: invalid timezone %q: %w", tz, err)
	}
	return &Service{
		ext:      k.Ext,
		logger:   k.Logger,
		loc:      loc,
		handlers: make(map[string]ext.Job),
		entryIDs: make(map[string]cron.EntryID),
	}, nil
}

// Start 从 JobRegistry 同步任务定义到 job_definition，并为已启用任务挂载 Cron 调度。
func (s *Service) Start(ctx context.Context) error {
	baseCtx, cancel := context.WithCancel(ctx)
	c := cron.New(cron.WithLocation(s.loc), cron.WithParser(newCronParser()))

	s.mu.Lock()
	s.stopping = false
	s.baseCtx = baseCtx
	s.cancel = cancel
	s.cron = c
	s.handlers = make(map[string]ext.Job)
	s.entryIDs = make(map[string]cron.EntryID)
	for _, item := range s.ext.JobRegistry.Items() {
		job := item.Value
		if strings.TrimSpace(job.Key) == "" || job.Run == nil {
			continue
		}
		s.handlers[job.Key] = job
	}
	registered := make([]ext.Job, 0, len(s.handlers))
	for _, job := range s.handlers {
		registered = append(registered, job)
	}
	s.mu.Unlock()

	syncCtx, release := s.ext.DBScope.Get().Enter(ctx)
	defer release()

	db := pgdb.DB(syncCtx)
	for _, job := range registered {
		var existing JobDefinition
		err := db.Where("job_key = ?", job.Key).First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("scheduler: query job_definition %q: %w", job.Key, err)
		}
		def := &JobDefinition{
			JobKey:   job.Key,
			Name:     job.Name,
			CronExpr: strings.TrimSpace(job.DefaultCron),
			Status:   StatusEnabled,
			Version:  1,
		}
		if def.Name == "" {
			def.Name = job.Key
		}
		if err := db.Create(def).Error; err != nil {
			return fmt.Errorf("scheduler: insert job_definition %q: %w", job.Key, err)
		}
	}

	var enabled []JobDefinition
	if err := db.Where("status = ?", StatusEnabled).Find(&enabled).Error; err != nil {
		return fmt.Errorf("scheduler: load enabled jobs: %w", err)
	}

	s.mu.Lock()
	for _, def := range enabled {
		if _, ok := s.handlers[def.JobKey]; !ok {
			continue
		}
		if err := s.scheduleLocked(def); err != nil {
			s.logger.Warn("scheduler: skip invalid cron expression",
				zap.String("jobKey", def.JobKey),
				zap.String("cronExpr", def.CronExpr),
				zap.Error(err),
			)
		}
	}
	s.mu.Unlock()

	c.Start()
	return nil
}

// Stop 停止 Cron 调度器并等待正在执行的任务结束。
func (s *Service) Stop(ctx context.Context) error {
	s.mu.Lock()
	// 置 stopping 后禁止 TriggerJob 再 Add，保证后续 wg.Wait 不会与 Add 并发。
	s.stopping = true
	s.baseCtx = nil
	c := s.cron
	cancel := s.cancel
	s.mu.Unlock()

	var cronDone <-chan struct{}
	if c != nil {
		cronDone = c.Stop().Done()
	}

	manualDone := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(manualDone)
	}()

	if cronDone != nil {
		select {
		case <-cronDone:
		case <-ctx.Done():
			if cancel != nil {
				cancel()
			}
			return ctx.Err()
		}
	}

	select {
	case <-manualDone:
	case <-ctx.Done():
		if cancel != nil {
			cancel()
		}
		return ctx.Err()
	}

	if cancel != nil {
		cancel()
	}
	return nil
}

func (s *Service) scheduleLocked(def JobDefinition) error {
	if s.cron == nil {
		return nil
	}
	if oldID, exists := s.entryIDs[def.JobKey]; exists {
		s.cron.Remove(oldID)
		delete(s.entryIDs, def.JobKey)
	}
	if def.Status != StatusEnabled {
		return nil
	}
	if _, ok := s.handlers[def.JobKey]; !ok {
		return nil
	}
	jobKey := def.JobKey
	jobName := def.Name
	entryID, err := s.cron.AddFunc(def.CronExpr, func() {
		s.mu.Lock()
		parent := s.baseCtx
		s.mu.Unlock()
		if parent == nil {
			return
		}
		s.executeJob(parent, jobKey, jobName, TriggerCron)
	})
	if err != nil {
		return err
	}
	s.entryIDs[def.JobKey] = entryID
	return nil
}

func (s *Service) getHandler(jobKey string) (ext.Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.handlers[jobKey]
	return job, ok
}

func (s *Service) executeJob(parentCtx context.Context, jobKey, jobName, triggerType string) {
	job, ok := s.getHandler(jobKey)
	if !ok || job.Run == nil {
		s.logger.Warn("scheduler: job handler not found", zap.String("jobKey", jobKey))
		return
	}

	runCtx, release := s.ext.DBScope.Get().Enter(parentCtx)
	defer release()

	sqlDB, err := pgdb.DB(runCtx).DB()
	if err != nil {
		s.logger.Error("scheduler: get sql.DB failed", zap.String("jobKey", jobKey), zap.Error(err))
		return
	}
	conn, err := sqlDB.Conn(runCtx)
	if err != nil {
		s.logger.Error("scheduler: acquire sql.Conn failed", zap.String("jobKey", jobKey), zap.Error(err))
		return
	}
	defer func() { _ = conn.Close() }()

	lockID := hashJobKey(jobKey)
	var locked bool
	if err := conn.QueryRowContext(runCtx, "SELECT pg_try_advisory_lock($1)", lockID).Scan(&locked); err != nil {
		s.logger.Error("scheduler: pg_try_advisory_lock failed", zap.String("jobKey", jobKey), zap.Error(err))
		return
	}
	if !locked {
		now := time.Now()
		skipLog := &JobRunLog{
			JobKey:      jobKey,
			JobName:     jobName,
			TriggerType: triggerType,
			Status:      RunStatusSkipped,
			StartedAt:   now,
			FinishedAt:  &now,
			DurationMs:  0,
			ErrorMsg:    "advisory lock held by another instance",
		}
		if err := pgdb.DB(runCtx).Create(skipLog).Error; err != nil {
			s.logger.Warn("scheduler: record skipped run log failed", zap.String("jobKey", jobKey), zap.Error(err))
		}
		return
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", lockID); err != nil {
			s.logger.Warn("scheduler: pg_advisory_unlock failed", zap.String("jobKey", jobKey), zap.Error(err))
			// 解锁失败时丢弃该物理连接，避免带着会话级 advisory lock 回到连接池导致后续任务永久跳过。
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()

	startedAt := time.Now()
	runLog := &JobRunLog{
		JobKey:      jobKey,
		JobName:     jobName,
		TriggerType: triggerType,
		Status:      RunStatusRunning,
		StartedAt:   startedAt,
	}
	if err := pgdb.DB(runCtx).Create(runLog).Error; err != nil {
		s.logger.Error("scheduler: create run log failed", zap.String("jobKey", jobKey), zap.Error(err))
		return
	}

	runErr := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return job.Run(runCtx)
	}()

	finishedAt := time.Now()
	durationMs := finishedAt.Sub(startedAt).Milliseconds()
	finalStatus := RunStatusSuccess
	errMsg := ""
	if runErr != nil {
		finalStatus = RunStatusFailed
		errMsg = runErr.Error()
		s.logger.Error("scheduler: job failed",
			zap.String("jobKey", jobKey),
			zap.String("triggerType", triggerType),
			zap.Int64("durationMs", durationMs),
			zap.Error(runErr),
		)
	} else {
		s.logger.Info("scheduler: job succeeded",
			zap.String("jobKey", jobKey),
			zap.String("triggerType", triggerType),
			zap.Int64("durationMs", durationMs),
		)
	}

	persistCtx, persistCancel := context.WithTimeout(context.WithoutCancel(runCtx), 5*time.Second)
	defer persistCancel()
	persistDB := pgdb.DB(persistCtx)

	if err := persistDB.Model(&JobRunLog{}).Where("id = ?", runLog.ID).Updates(map[string]any{
		"status":      finalStatus,
		"finished_at": finishedAt,
		"duration_ms": durationMs,
		"error_msg":   errMsg,
	}).Error; err != nil {
		s.logger.Warn("scheduler: update run log failed", zap.String("jobKey", jobKey), zap.Error(err))
	}

	if err := persistDB.Model(&JobDefinition{}).Where("job_key = ?", jobKey).Updates(map[string]any{
		"last_run_at":      finishedAt,
		"last_status":      finalStatus,
		"last_duration_ms": durationMs,
		"last_error":       errMsg,
	}).Error; err != nil {
		s.logger.Warn("scheduler: update job_definition last run failed", zap.String("jobKey", jobKey), zap.Error(err))
	}
}

func (s *Service) ListJobs(ctx context.Context, q httpx.PageQuery, keyword string, status *int16) (httpx.PageResult[JobDefinition], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&JobDefinition{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(job_key ILIKE ? OR name ILIKE ?)", like, like)
	}
	if status != nil {
		db = db.Where("status = ?", *status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[JobDefinition]{}, err
	}
	var list []JobDefinition
	if err := db.Order("job_key ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[JobDefinition]{}, err
	}
	return httpx.PageResult[JobDefinition]{List: list, Total: total}, nil
}

func (s *Service) UpdateJob(ctx context.Context, id uuid.UUID, req UpdateJobReq) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return httpx.BadRequestKey("scheduler.name_required")
	}
	cronExpr := strings.TrimSpace(req.CronExpr)
	if err := ValidateCronExpr(cronExpr); err != nil {
		return httpx.BadRequestKey("scheduler.invalid_cron")
	}
	if req.Status != StatusDisabled && req.Status != StatusEnabled {
		return httpx.BadRequestKey("scheduler.invalid_status")
	}

	tx := pgdb.DB(ctx).Model(&JobDefinition{}).
		Where("id = ? AND version = ?", id, req.Version).
		Updates(map[string]any{
			"name":      name,
			"cron_expr": cronExpr,
			"status":    req.Status,
			"remark":    strings.TrimSpace(req.Remark),
			"version":   req.Version + 1,
		})
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return httpx.ConflictKey("scheduler.conflict")
	}

	var updated JobDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&updated).Error; err != nil {
		return err
	}

	s.mu.Lock()
	err := s.scheduleLocked(updated)
	s.mu.Unlock()
	if err != nil {
		return httpx.BadRequestKey("scheduler.invalid_cron")
	}
	return nil
}

func (s *Service) TriggerJob(ctx context.Context, id uuid.UUID) error {
	var def JobDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("scheduler.job_not_found")
		}
		return err
	}
	if _, ok := s.getHandler(def.JobKey); !ok {
		return httpx.BadRequestKey("scheduler.handler_not_registered")
	}

	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return httpx.BadRequestKey("scheduler.unavailable")
	}
	parent := s.baseCtx
	if parent == nil {
		parent = context.WithoutCancel(ctx)
	}
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		s.executeJob(parent, def.JobKey, def.Name, TriggerManual)
	}()
	return nil
}

func (s *Service) ListLogs(ctx context.Context, q httpx.PageQuery, jobKey, status string) (httpx.PageResult[JobRunLog], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&JobRunLog{})
	if kw := strings.TrimSpace(jobKey); kw != "" {
		db = db.Where("job_key ILIKE ?", "%"+kw+"%")
	}
	if st := strings.TrimSpace(status); st != "" {
		db = db.Where("status = ?", st)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[JobRunLog]{}, err
	}
	var list []JobRunLog
	if err := db.Order("started_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[JobRunLog]{}, err
	}
	return httpx.PageResult[JobRunLog]{List: list, Total: total}, nil
}
