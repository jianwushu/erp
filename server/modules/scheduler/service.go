package scheduler

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	appkitTenant "base-admin/pkg/appkit/tenant"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	defaultTimezone = "Asia/Shanghai"

	// AutoProvisionAll 为所有启用租户补齐缺失任务实例（默认，兼容升级前行为）。
	AutoProvisionAll = "all"
	// AutoProvisionPlatform 仅平台租户自动补齐，其他租户由前台下拉创建。
	AutoProvisionPlatform = "platform"
	// AutoProvisionOff 不自动创建任务实例，全部由前台下拉创建。
	AutoProvisionOff = "off"

	maxParamsBytes = 8 * 1024
)

type Config struct {
	Timezone            string `mapstructure:"timezone"`
	AutoProvision       string `mapstructure:"autoProvision"`
	AutoProvisionStatus int16  `mapstructure:"autoProvisionStatus"`
}

type CreateJobReq struct {
	JobKey     string         `json:"jobKey"`
	Name       string         `json:"name"`
	CronExpr   string         `json:"cronExpr"`
	TimeoutSec int            `json:"timeoutSec"`
	Params     map[string]any `json:"params"`
	Status     int16          `json:"status"`
	Remark     string         `json:"remark"`
}

type UpdateJobReq struct {
	Name       string         `json:"name"`
	CronExpr   string         `json:"cronExpr"`
	TimeoutSec int            `json:"timeoutSec"`
	Params     map[string]any `json:"params"`
	Status     int16          `json:"status"`
	Remark     string         `json:"remark"`
	Version    int            `json:"version"`
}

type RunJobReq struct {
	Params map[string]any `json:"params"`
}

// JobTypeInfo 注册任务目录项，供前台任务下拉与参数表单渲染。
type JobTypeInfo struct {
	Key               string          `json:"key"`
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	Scope             string          `json:"scope"`
	DefaultCron       string          `json:"defaultCron"`
	DefaultTimeoutSec int             `json:"defaultTimeoutSec"`
	Params            []ext.JobParam  `json:"params"`
	Instantiated      bool            `json:"instantiated"`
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

// hashJobKey 使用 FNV-1a 64-bit 将字符串映射为 PostgreSQL Advisory Lock 所需的 int64 锁键。
func hashJobKey(jobKey string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(jobKey))
	return int64(h.Sum64())
}

// advisoryLockID 生成租户 + 任务维度的锁键，避免不同租户的同名任务互相阻塞。
func advisoryLockID(tenantID uuid.UUID, jobKey string) int64 {
	if tenantID == uuid.Nil {
		return hashJobKey("single:" + jobKey)
	}
	return hashJobKey(tenantID.String() + ":" + jobKey)
}

type scheduleKey struct {
	tenantID uuid.UUID
	jobKey   string
}

type jobLock struct {
	conn         *sql.Conn
	lockID       int64
	releaseScope func()
	once         sync.Once
}

func (l *jobLock) release(logger *zap.Logger) {
	if l == nil {
		return
	}
	l.once.Do(func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := l.conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", l.lockID); err != nil {
			if logger != nil {
				logger.Warn("scheduler: pg_advisory_unlock failed", zap.Int64("lockId", l.lockID), zap.Error(err))
			}
			// 解锁失败时丢弃该物理连接，避免带着会话级 advisory lock 回到连接池导致后续任务永久跳过。
			_ = l.conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		_ = l.conn.Close()
		if l.releaseScope != nil {
			l.releaseScope()
		}
	})
}

type Service struct {
	ext     *ext.Registry
	logger  *zap.Logger
	loc     *time.Location
	userDir coreapi.UserDirectory

	autoProvision       string
	autoProvisionStatus int16

	mu       sync.Mutex
	cron     *cron.Cron
	handlers map[string]ext.Job
	entryIDs map[scheduleKey]cron.EntryID
	baseCtx  context.Context
	cancel   context.CancelFunc
	stopping bool
	wg       sync.WaitGroup
}

func newService(k *boot.Kernel, cfg Config, userDirs ...coreapi.UserDirectory) (*Service, error) {
	var userDir coreapi.UserDirectory
	if len(userDirs) > 0 {
		userDir = userDirs[0]
	}
	tz := strings.TrimSpace(cfg.Timezone)
	if tz == "" {
		tz = defaultTimezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("scheduler: invalid timezone %q: %w", tz, err)
	}
	ap := strings.ToLower(strings.TrimSpace(cfg.AutoProvision))
	if ap == "" {
		ap = AutoProvisionAll
	}
	switch ap {
	case AutoProvisionAll, AutoProvisionPlatform, AutoProvisionOff:
	default:
		return nil, fmt.Errorf("scheduler: invalid autoProvision %q (expected all|platform|off)", cfg.AutoProvision)
	}
	if cfg.AutoProvisionStatus != StatusDisabled && cfg.AutoProvisionStatus != StatusEnabled {
		return nil, fmt.Errorf("scheduler: invalid autoProvisionStatus %d (expected 0|1)", cfg.AutoProvisionStatus)
	}
	return &Service{
		ext:                 k.Ext,
		logger:              k.Logger,
		loc:                 loc,
		userDir:             userDir,
		autoProvision:       ap,
		autoProvisionStatus: cfg.AutoProvisionStatus,
		handlers:            make(map[string]ext.Job),
		entryIDs:            make(map[scheduleKey]cron.EntryID),
	}, nil
}

// Start 同步租户任务定义并加载全部租户的启用任务挂载 Cron 调度。
func (s *Service) Start(ctx context.Context) error {
	baseCtx, cancel := context.WithCancel(ctx)
	c := cron.New(cron.WithLocation(s.loc), cron.WithParser(newCronParser()))

	s.mu.Lock()
	s.stopping = false
	s.baseCtx = baseCtx
	s.cancel = cancel
	s.cron = c
	s.handlers = make(map[string]ext.Job)
	s.entryIDs = make(map[scheduleKey]cron.EntryID)
	for _, item := range s.ext.JobRegistry.Items() {
		job := normalizeJob(item.Value)
		if job.Key == "" || job.Run == nil {
			continue
		}
		if _, dup := s.handlers[job.Key]; dup {
			s.logger.Warn("scheduler: duplicate job key ignored", zap.String("jobKey", job.Key), zap.String("owner", item.Owner))
			continue
		}
		s.handlers[job.Key] = job
	}
	s.mu.Unlock()

	syncCtx, release := s.ext.DBScope.Get().Enter(ctx)
	defer release()

	if s.autoProvision != AutoProvisionOff {
		if err := s.provisionAllTenants(syncCtx); err != nil {
			return fmt.Errorf("scheduler: provision jobs: %w", err)
		}
	}

	runner := s.ext.TenantRunner.Get()
	type scheduledDef struct {
		tenantID uuid.UUID
		def      JobDefinition
	}
	var all []scheduledDef
	err := runner.Each(syncCtx, func(tctx context.Context) error {
		tid, _ := appkitTenant.IDFromCtx(tctx)
		var defs []JobDefinition
		if err := pgdb.DB(tctx).Where("status = ?", StatusEnabled).Find(&defs).Error; err != nil {
			return err
		}
		for _, def := range defs {
			all = append(all, scheduledDef{tenantID: tid, def: def})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("scheduler: load enabled jobs: %w", err)
	}

	s.mu.Lock()
	for _, item := range all {
		def := item.def
		if _, ok := s.handlers[def.JobKey]; !ok {
			continue
		}
		if err := s.scheduleLocked(def, item.tenantID); err != nil {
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

func (s *Service) provisionAllTenants(ctx context.Context) error {
	runner := s.ext.TenantRunner.Get()
	return runner.Each(ctx, func(tctx context.Context) error {
		tid, _ := appkitTenant.IDFromCtx(tctx)
		if s.autoProvision == AutoProvisionPlatform && !s.isPlatformTenant(tid) {
			return nil
		}
		_, err := s.provisionTenant(tctx, tid)
		return err
	})
}

// InitTenant 新建租户时按配置补齐默认任务实例（实现 ext.TenantInitHook）。
func (s *Service) InitTenant(ctx context.Context, tenantID uuid.UUID, _ string) error {
	if s.autoProvision == AutoProvisionOff {
		return nil
	}
	if s.autoProvision == AutoProvisionPlatform && !s.isPlatformTenant(tenantID) {
		return nil
	}
	created, err := s.provisionTenant(ctx, tenantID)
	if err != nil {
		return err
	}
	s.scheduleDefs(tenantID, created)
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

func (s *Service) scheduleLocked(def JobDefinition, tenantID uuid.UUID) error {
	if s.cron == nil {
		return nil
	}
	key := scheduleKey{tenantID: tenantID, jobKey: def.JobKey}
	if oldID, exists := s.entryIDs[key]; exists {
		s.cron.Remove(oldID)
		delete(s.entryIDs, key)
	}
	if def.Status != StatusEnabled {
		return nil
	}
	if _, ok := s.handlers[def.JobKey]; !ok {
		return nil
	}
	defID := def.ID
	jobKey := def.JobKey
	jobName := def.Name
	timeoutSec := def.TimeoutSec
	params := def.Params.Clone()
	entryID, err := s.cron.AddFunc(def.CronExpr, func() {
		s.mu.Lock()
		parent := s.baseCtx
		s.mu.Unlock()
		if parent == nil {
			return
		}
		s.executeJob(parent, tenantID, defID, jobKey, jobName, TriggerCron, params, timeoutSec, nil, nil)
	})
	if err != nil {
		return err
	}
	s.entryIDs[key] = entryID
	return nil
}

func (s *Service) scheduleDefs(tenantID uuid.UUID, defs []JobDefinition) {
	if len(defs) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cron == nil {
		return
	}
	for _, def := range defs {
		if def.Status != StatusEnabled {
			continue
		}
		if err := s.scheduleLocked(def, tenantID); err != nil {
			s.logger.Warn("scheduler: schedule provisioned job failed",
				zap.String("jobKey", def.JobKey), zap.String("cronExpr", def.CronExpr), zap.Error(err))
		}
	}
}

func (s *Service) getHandler(jobKey string) (ext.Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.handlers[jobKey]
	return job, ok
}

func (s *Service) sortedHandlers() []ext.Job {
	s.mu.Lock()
	out := make([]ext.Job, 0, len(s.handlers))
	for _, job := range s.handlers {
		out = append(out, job)
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (s *Service) isPlatformTenant(tenantID uuid.UUID) bool {
	if tenantID == uuid.Nil {
		return true
	}
	pid := s.ext.TenantRunner.Get().PlatformTenantID()
	if pid == uuid.Nil {
		return true
	}
	return tenantID == pid
}

func (s *Service) jobAppliesToTenant(job ext.Job, tenantID uuid.UUID) bool {
	if job.Scope != ext.JobScopePlatform {
		return true
	}
	return s.isPlatformTenant(tenantID)
}

// provisionTenant 为指定租户补齐缺失的注册任务实例；已存在（含软删除）的 jobKey 不覆盖、不复活。
func (s *Service) provisionTenant(ctx context.Context, tenantID uuid.UUID) ([]JobDefinition, error) {
	jobs := s.sortedHandlers()
	applicable := make([]ext.Job, 0, len(jobs))
	keys := make([]string, 0, len(jobs))
	for _, job := range jobs {
		if !s.jobAppliesToTenant(job, tenantID) {
			continue
		}
		applicable = append(applicable, job)
		keys = append(keys, job.Key)
	}
	if len(applicable) == 0 {
		return nil, nil
	}

	var existing []JobDefinition
	if err := pgdb.DB(ctx).Unscoped().Select("job_key").Where("job_key IN ?", keys).Find(&existing).Error; err != nil {
		return nil, err
	}
	exists := make(map[string]bool, len(existing))
	for _, item := range existing {
		exists[item.JobKey] = true
	}

	created := make([]JobDefinition, 0, len(applicable))
	for _, job := range applicable {
		if exists[job.Key] {
			continue
		}
		def := JobDefinition{
			JobKey:     job.Key,
			Name:       job.Name,
			CronExpr:   strings.TrimSpace(job.DefaultCron),
			Status:     s.autoProvisionStatus,
			TimeoutSec: jobTimeoutSec(job),
			Params:     defaultParams(job),
			Version:    1,
		}
		if err := pgdb.DB(ctx).Create(&def).Error; err != nil {
			// 多实例并发启动时唯一索引冲突视为已存在，跳过即可。
			if errors.Is(pgdb.TranslateError(err), pgdb.ErrDuplicate) {
				continue
			}
			return nil, fmt.Errorf("scheduler: insert job_definition %q: %w", job.Key, err)
		}
		created = append(created, def)
	}
	return created, nil
}

func (s *Service) acquireJobLock(ctx context.Context, tenantID uuid.UUID, jobKey string) (*jobLock, bool, error) {
	sqlDB, err := pgdb.DB(ctx).DB()
	if err != nil {
		return nil, false, err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	lockID := advisoryLockID(tenantID, jobKey)
	var locked bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", lockID).Scan(&locked); err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if !locked {
		_ = conn.Close()
		return nil, false, nil
	}
	return &jobLock{conn: conn, lockID: lockID}, true, nil
}

func (s *Service) executeJob(parentCtx context.Context, tenantID uuid.UUID, defID uuid.UUID, jobKey, jobName, triggerType string, params JSONMap, timeoutSec int, triggeredBy *uuid.UUID, preLock *jobLock) {
	job, ok := s.getHandler(jobKey)
	if !ok || job.Run == nil {
		s.logger.Warn("scheduler: job handler not found", zap.String("jobKey", jobKey))
		if preLock != nil {
			preLock.release(s.logger)
		}
		return
	}

	runner := s.ext.TenantRunner.Get()
	if job.Scope == ext.JobScopePlatform {
		s.runInTenant(runner.AsPlatform(parentCtx), tenantID, defID, job, jobName, triggerType, params, timeoutSec, triggeredBy, preLock)
		return
	}
	if tenantID != uuid.Nil {
		if err := runner.With(parentCtx, tenantID, func(tctx context.Context) error {
			s.runInTenant(tctx, tenantID, defID, job, jobName, triggerType, params, timeoutSec, triggeredBy, preLock)
			return nil
		}); err != nil {
			s.logger.Error("scheduler: enter tenant context failed", zap.String("jobKey", jobKey), zap.Error(err))
			if preLock != nil {
				preLock.release(s.logger)
			}
		}
		return
	}
	s.runInTenant(parentCtx, tenantID, defID, job, jobName, triggerType, params, timeoutSec, triggeredBy, preLock)
}

func (s *Service) runInTenant(tctx context.Context, tenantID uuid.UUID, defID uuid.UUID, job ext.Job, jobName, triggerType string, params JSONMap, timeoutSec int, triggeredBy *uuid.UUID, preLock *jobLock) {
	runCtx, releaseScope := s.ext.DBScope.Get().Enter(tctx)
	defer releaseScope()

	lock := preLock
	if lock == nil {
		acquired, locked, err := s.acquireJobLock(runCtx, tenantID, job.Key)
		if err != nil {
			s.logger.Error("scheduler: acquire advisory lock failed", zap.String("jobKey", job.Key), zap.Error(err))
			return
		}
		if !locked {
			s.recordSkipped(runCtx, job.Key, jobName, triggerType, params, timeoutSec, triggeredBy)
			return
		}
		lock = acquired
	}
	defer lock.release(s.logger)

	if timeoutSec <= 0 {
		timeoutSec = jobTimeoutSec(job)
	}

	normalized, err := normalizeParams(job, params)
	if err != nil {
		s.recordFailed(runCtx, defID, job.Key, jobName, triggerType, params, timeoutSec, triggeredBy, err.Error())
		return
	}

	startedAt := time.Now()
	runLog := &JobRunLog{
		JobKey:      job.Key,
		JobName:     jobName,
		TriggerType: triggerType,
		Status:      RunStatusRunning,
		Params:      normalized,
		TimeoutSec:  timeoutSec,
		TriggeredBy: triggeredBy,
		StartedAt:   startedAt,
	}
	if err := pgdb.DB(runCtx).Create(runLog).Error; err != nil {
		s.logger.Error("scheduler: create run log failed", zap.String("jobKey", job.Key), zap.Error(err))
		return
	}

	jobCtx, cancel := context.WithTimeout(runCtx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	runErr := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return job.Run(jobCtx, map[string]any(normalized))
	}()

	finishedAt := time.Now()
	durationMs := finishedAt.Sub(startedAt).Milliseconds()
	finalStatus := RunStatusSuccess
	errMsg := ""
	if runErr != nil {
		if errors.Is(runErr, context.DeadlineExceeded) || errors.Is(jobCtx.Err(), context.DeadlineExceeded) {
			finalStatus = RunStatusTimeout
			errMsg = fmt.Sprintf("job execution timed out after %ds", timeoutSec)
		} else {
			finalStatus = RunStatusFailed
			errMsg = runErr.Error()
		}
		s.logger.Error("scheduler: job failed",
			zap.String("jobKey", job.Key),
			zap.String("triggerType", triggerType),
			zap.String("status", finalStatus),
			zap.Int64("durationMs", durationMs),
			zap.Error(runErr),
		)
	} else {
		s.logger.Info("scheduler: job succeeded",
			zap.String("jobKey", job.Key),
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
		s.logger.Warn("scheduler: update run log failed", zap.String("jobKey", job.Key), zap.Error(err))
	}
	s.updateDefinitionLast(persistDB, defID, job.Key, finalStatus, durationMs, errMsg, finishedAt)
}

func (s *Service) updateDefinitionLast(db *gorm.DB, defID uuid.UUID, jobKey, status string, durationMs int64, errMsg string, finishedAt time.Time) {
	query := db.Model(&JobDefinition{})
	if defID != uuid.Nil {
		query = query.Where("id = ?", defID)
	} else {
		query = query.Where("job_key = ?", jobKey)
	}
	if err := query.Updates(map[string]any{
		"last_run_at":      finishedAt,
		"last_status":      status,
		"last_duration_ms": durationMs,
		"last_error":       errMsg,
	}).Error; err != nil {
		s.logger.Warn("scheduler: update job_definition last run failed", zap.String("jobKey", jobKey), zap.Error(err))
	}
}

func (s *Service) recordSkipped(ctx context.Context, jobKey, jobName, triggerType string, params JSONMap, timeoutSec int, triggeredBy *uuid.UUID) {
	now := time.Now()
	skipLog := &JobRunLog{
		JobKey:      jobKey,
		JobName:     jobName,
		TriggerType: triggerType,
		Status:      RunStatusSkipped,
		Params:      params.Clone(),
		TimeoutSec:  timeoutSec,
		TriggeredBy: triggeredBy,
		StartedAt:   now,
		FinishedAt:  &now,
		DurationMs:  0,
		ErrorMsg:    "advisory lock held by another instance or running",
	}
	if err := pgdb.DB(ctx).Create(skipLog).Error; err != nil {
		s.logger.Warn("scheduler: record skipped run log failed", zap.String("jobKey", jobKey), zap.Error(err))
	}
}

func (s *Service) recordFailed(ctx context.Context, defID uuid.UUID, jobKey, jobName, triggerType string, params JSONMap, timeoutSec int, triggeredBy *uuid.UUID, errMsg string) {
	now := time.Now()
	runLog := &JobRunLog{
		JobKey:      jobKey,
		JobName:     jobName,
		TriggerType: triggerType,
		Status:      RunStatusFailed,
		Params:      params.Clone(),
		TimeoutSec:  timeoutSec,
		TriggeredBy: triggeredBy,
		StartedAt:   now,
		FinishedAt:  &now,
		DurationMs:  0,
		ErrorMsg:    errMsg,
	}
	if err := pgdb.DB(ctx).Create(runLog).Error; err != nil {
		s.logger.Warn("scheduler: record failed run log failed", zap.String("jobKey", jobKey), zap.Error(err))
	}
	s.updateDefinitionLast(pgdb.DB(ctx), defID, jobKey, RunStatusFailed, 0, errMsg, now)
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
	for i := range list {
		if list[i].Params == nil {
			list[i].Params = JSONMap{}
		}
		_, list[i].Registered = s.getHandler(list[i].JobKey)
	}
	s.fillJobAuditNames(ctx, list)
	return httpx.PageResult[JobDefinition]{List: list, Total: total}, nil
}

// fillJobAuditNames 回填任务列表的创建人 / 更新人显示名。
func (s *Service) fillJobAuditNames(ctx context.Context, list []JobDefinition) {
	if s.userDir == nil || len(list) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(list)*2)
	for i := range list {
		if list[i].CreatedBy != nil {
			ids = append(ids, *list[i].CreatedBy)
		}
		if list[i].UpdatedBy != nil {
			ids = append(ids, *list[i].UpdatedBy)
		}
	}
	names, err := s.userDir.UserNames(ctx, ids)
	if err != nil {
		return
	}
	for i := range list {
		if list[i].CreatedBy != nil {
			list[i].CreatedByName = names[*list[i].CreatedBy]
		}
		if list[i].UpdatedBy != nil {
			list[i].UpdatedByName = names[*list[i].UpdatedBy]
		}
	}
}

// ListJobTypes 返回当前租户可用的注册任务目录（前台下拉选项）。
func (s *Service) ListJobTypes(ctx context.Context) ([]JobTypeInfo, error) {
	tenantID, _ := appkitTenant.IDFromCtx(ctx)
	keys := make([]string, 0)
	if err := pgdb.DB(ctx).Model(&JobDefinition{}).Pluck("job_key", &keys).Error; err != nil {
		return nil, err
	}
	instantiated := make(map[string]bool, len(keys))
	for _, k := range keys {
		instantiated[k] = true
	}

	jobs := s.sortedHandlers()
	out := make([]JobTypeInfo, 0, len(jobs))
	for _, job := range jobs {
		if !s.jobAppliesToTenant(job, tenantID) {
			continue
		}
		params := job.Params
		if params == nil {
			params = []ext.JobParam{}
		}
		out = append(out, JobTypeInfo{
			Key:               job.Key,
			Name:              job.Name,
			Description:       job.Description,
			Scope:             job.Scope,
			DefaultCron:       job.DefaultCron,
			DefaultTimeoutSec: jobTimeoutSec(job),
			Params:            params,
			Instantiated:      instantiated[job.Key],
		})
	}
	return out, nil
}

// SyncJobs 为当前租户手动补齐缺失的注册任务实例。
func (s *Service) SyncJobs(ctx context.Context) (int, error) {
	tenantID, _ := appkitTenant.IDFromCtx(ctx)
	created, err := s.provisionTenant(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	s.scheduleDefs(tenantID, created)
	return len(created), nil
}

func (s *Service) CreateJob(ctx context.Context, req CreateJobReq) error {
	jobKey := strings.TrimSpace(req.JobKey)
	if jobKey == "" {
		return httpx.BadRequestKey("scheduler.handler_not_registered")
	}
	job, ok := s.getHandler(jobKey)
	if !ok {
		return httpx.BadRequestKey("scheduler.handler_not_registered")
	}
	tenantID, _ := appkitTenant.IDFromCtx(ctx)
	if !s.jobAppliesToTenant(job, tenantID) {
		return httpx.BadRequestKey("scheduler.job_scope_forbidden")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = job.Name
	}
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
	timeoutSec, err := resolveTimeoutSec(job, req.TimeoutSec)
	if err != nil {
		return err
	}
	base := defaultParams(job)
	for k, v := range req.Params {
		base[k] = v
	}
	params, err := normalizeParams(job, base)
	if err != nil {
		return err
	}

	var existing JobDefinition
	err = pgdb.DB(ctx).Unscoped().Where("job_key = ?", jobKey).First(&existing).Error
	switch {
	case err == nil:
		if !existing.DeletedAt.Valid {
			return httpx.ConflictKey("scheduler.job_exists")
		}
		updates := map[string]any{
			"name":             name,
			"cron_expr":        cronExpr,
			"status":           req.Status,
			"timeout_sec":      timeoutSec,
			"params":           params,
			"remark":           strings.TrimSpace(req.Remark),
			"version":          1,
			"last_run_at":      nil,
			"last_status":      "",
			"last_duration_ms": 0,
			"last_error":       "",
			"deleted_at":       nil,
		}
		res := pgdb.DB(ctx).Unscoped().Model(&JobDefinition{}).Where("id = ?", existing.ID).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		var restored JobDefinition
		if err := pgdb.DB(ctx).Where("id = ?", existing.ID).First(&restored).Error; err != nil {
			return err
		}
		s.scheduleAfterChange(restored, tenantID)
		return nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return err
	}

	def := &JobDefinition{
		JobKey:     jobKey,
		Name:       name,
		CronExpr:   cronExpr,
		Status:     req.Status,
		TimeoutSec: timeoutSec,
		Params:     params,
		Remark:     strings.TrimSpace(req.Remark),
		Version:    1,
	}
	if err := pgdb.DB(ctx).Create(def).Error; err != nil {
		if errors.Is(pgdb.TranslateError(err), pgdb.ErrDuplicate) {
			return httpx.ConflictKey("scheduler.job_exists")
		}
		return err
	}
	s.scheduleAfterChange(*def, tenantID)
	return nil
}

func (s *Service) scheduleAfterChange(def JobDefinition, tenantID uuid.UUID) {
	s.mu.Lock()
	err := s.scheduleLocked(def, tenantID)
	s.mu.Unlock()
	if err != nil {
		s.logger.Warn("scheduler: reschedule job failed", zap.String("jobKey", def.JobKey), zap.Error(err))
	}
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

	var existing JobDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("scheduler.job_not_found")
		}
		return err
	}
	job, handlerOK := s.getHandler(existing.JobKey)

	requestedTimeout := req.TimeoutSec
	if requestedTimeout <= 0 && existing.TimeoutSec > 0 {
		requestedTimeout = existing.TimeoutSec
	}
	timeoutSec := requestedTimeout
	if handlerOK {
		var err error
		timeoutSec, err = resolveTimeoutSec(job, requestedTimeout)
		if err != nil {
			return err
		}
	} else if timeoutSec < 1 || timeoutSec > MaxTimeoutSec {
		return httpx.BadRequestKey("scheduler.invalid_timeout")
	}

	params := existing.Params.Clone()
	if req.Params != nil {
		if !handlerOK {
			return httpx.BadRequestKey("scheduler.handler_not_registered")
		}
		base := defaultParams(job)
		for k, v := range req.Params {
			base[k] = v
		}
		normalized, err := normalizeParams(job, base)
		if err != nil {
			return err
		}
		params = normalized
	} else if handlerOK {
		normalized, err := normalizeParams(job, params)
		if err != nil {
			return err
		}
		params = normalized
	}

	tx := pgdb.DB(ctx).Model(&JobDefinition{}).
		Where("id = ? AND version = ?", id, req.Version).
		Updates(map[string]any{
			"name":        name,
			"cron_expr":   cronExpr,
			"status":      req.Status,
			"timeout_sec": timeoutSec,
			"params":      params,
			"remark":      strings.TrimSpace(req.Remark),
			"version":     req.Version + 1,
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
	tenantID, _ := appkitTenant.IDFromCtx(ctx)
	s.mu.Lock()
	err := s.scheduleLocked(updated, tenantID)
	s.mu.Unlock()
	if err != nil {
		return httpx.BadRequestKey("scheduler.invalid_cron")
	}
	return nil
}

// DeleteJob 软删除任务定义并移除其调度；执行日志保留。软删除后自动补齐不会复活，可通过前台新增恢复。
func (s *Service) DeleteJob(ctx context.Context, id uuid.UUID) error {
	var def JobDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("scheduler.job_not_found")
		}
		return err
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&JobDefinition{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("scheduler.job_not_found")
	}
	tenantID, _ := appkitTenant.IDFromCtx(ctx)
	s.mu.Lock()
	key := scheduleKey{tenantID: tenantID, jobKey: def.JobKey}
	if entryID, exists := s.entryIDs[key]; exists {
		if s.cron != nil {
			s.cron.Remove(entryID)
		}
		delete(s.entryIDs, key)
	}
	s.mu.Unlock()
	return nil
}

func (s *Service) TriggerJob(ctx context.Context, id uuid.UUID, inputParams map[string]any, triggeredBy *uuid.UUID) error {
	var def JobDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("scheduler.job_not_found")
		}
		return err
	}
	job, ok := s.getHandler(def.JobKey)
	if !ok {
		return httpx.BadRequestKey("scheduler.handler_not_registered")
	}
	tenantID, _ := appkitTenant.IDFromCtx(ctx)
	if !s.jobAppliesToTenant(job, tenantID) {
		return httpx.BadRequestKey("scheduler.job_scope_forbidden")
	}

	base := def.Params.Clone()
	for k, v := range inputParams {
		base[k] = v
	}
	params, err := normalizeParams(job, base)
	if err != nil {
		return err
	}
	timeoutSec := def.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = jobTimeoutSec(job)
	}

	lockBase := context.WithoutCancel(ctx)
	lockCtx, releaseLockScope := s.ext.DBScope.Get().Enter(lockBase)
	lock, locked, err := s.acquireJobLock(lockCtx, tenantID, def.JobKey)
	if err != nil {
		releaseLockScope()
		return httpx.InternalKey("scheduler.lock_failed", err)
	}
	if !locked {
		releaseLockScope()
		return httpx.ConflictKey("scheduler.job_running")
	}
	lock.releaseScope = releaseLockScope

	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		lock.release(s.logger)
		return httpx.BadRequestKey("scheduler.unavailable")
	}
	parent := s.baseCtx
	if parent == nil {
		parent = lockBase
	}
	s.wg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.wg.Done()
		s.executeJob(parent, tenantID, def.ID, def.JobKey, def.Name, TriggerManual, params, timeoutSec, triggeredBy, lock)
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
	for i := range list {
		if list[i].Params == nil {
			list[i].Params = JSONMap{}
		}
	}
	s.fillLogTriggeredNames(ctx, list)
	return httpx.PageResult[JobRunLog]{List: list, Total: total}, nil
}

func (s *Service) fillLogTriggeredNames(ctx context.Context, list []JobRunLog) {
	if s.userDir == nil || len(list) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(list))
	for i := range list {
		if list[i].TriggeredBy != nil {
			ids = append(ids, *list[i].TriggeredBy)
		}
	}
	if len(ids) == 0 {
		return
	}
	names, err := s.userDir.UserNames(ctx, ids)
	if err != nil {
		return
	}
	for i := range list {
		if list[i].TriggeredBy != nil {
			list[i].TriggeredByName = names[*list[i].TriggeredBy]
		}
	}
}

func normalizeJob(job ext.Job) ext.Job {
	job.Key = strings.TrimSpace(job.Key)
	if job.Name == "" {
		job.Name = job.Key
	}
	if job.Scope != ext.JobScopePlatform {
		job.Scope = ext.JobScopeTenant
	}
	if job.Timeout <= 0 {
		job.Timeout = time.Duration(DefaultTimeoutSec) * time.Second
	}
	if max := time.Duration(MaxTimeoutSec) * time.Second; job.Timeout > max {
		job.Timeout = max
	}
	for i := range job.Params {
		job.Params[i].Type = normalizeParamType(job.Params[i].Type)
	}
	return job
}

func normalizeParamType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "number", "boolean", "select", "datetime":
		return strings.ToLower(strings.TrimSpace(t))
	default:
		return "string"
	}
}

func jobTimeoutSec(job ext.Job) int {
	if job.Timeout <= 0 {
		return DefaultTimeoutSec
	}
	sec := int(job.Timeout / time.Second)
	if sec < 1 {
		sec = 1
	}
	if sec > MaxTimeoutSec {
		sec = MaxTimeoutSec
	}
	return sec
}

func resolveTimeoutSec(job ext.Job, requested int) (int, error) {
	if requested == 0 {
		return jobTimeoutSec(job), nil
	}
	if requested < 1 || requested > MaxTimeoutSec {
		return 0, httpx.BadRequestKey("scheduler.invalid_timeout")
	}
	return requested, nil
}

func defaultParams(job ext.Job) JSONMap {
	out := JSONMap{}
	for _, p := range job.Params {
		if p.Default != nil {
			out[p.Key] = p.Default
		}
	}
	return out
}

func normalizeParams(job ext.Job, input map[string]any) (JSONMap, error) {
	if input == nil {
		input = map[string]any{}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, httpx.BadRequestKey("scheduler.invalid_params")
	}
	if len(raw) > maxParamsBytes {
		return nil, httpx.BadRequestKey("scheduler.params_too_large")
	}

	schema := make(map[string]ext.JobParam, len(job.Params))
	for _, p := range job.Params {
		p.Type = normalizeParamType(p.Type)
		schema[p.Key] = p
	}
	for k := range input {
		if _, ok := schema[k]; !ok {
			return nil, httpx.BadRequestKey("scheduler.invalid_params")
		}
	}

	out := JSONMap{}
	for _, p := range job.Params {
		p.Type = normalizeParamType(p.Type)
		val, exists := input[p.Key]
		if !exists || val == nil {
			if p.Default != nil {
				val = p.Default
				exists = true
			} else {
				if p.Required {
					return nil, httpx.BadRequestKey("scheduler.param_required", p.Key)
				}
				continue
			}
		}
		if !exists {
			continue
		}
		norm, ok := normalizeParamValue(p, val)
		if !ok {
			return nil, httpx.BadRequestKey("scheduler.invalid_params")
		}
		if p.Required {
			if s, isStr := norm.(string); isStr && strings.TrimSpace(s) == "" {
				return nil, httpx.BadRequestKey("scheduler.param_required", p.Key)
			}
		}
		out[p.Key] = norm
	}
	return out, nil
}

func normalizeParamValue(p ext.JobParam, val any) (any, bool) {
	switch normalizeParamType(p.Type) {
	case "number":
		switch v := val.(type) {
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, false
			}
			return v, true
		case float32:
			f := float64(v)
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, false
			}
			return f, true
		case int:
			return float64(v), true
		case int8:
			return float64(v), true
		case int16:
			return float64(v), true
		case int32:
			return float64(v), true
		case int64:
			return float64(v), true
		case uint:
			return float64(v), true
		case uint8:
			return float64(v), true
		case uint16:
			return float64(v), true
		case uint32:
			return float64(v), true
		case uint64:
			return float64(v), true
		case json.Number:
			f, err := v.Float64()
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, false
			}
			return f, true
		default:
			return nil, false
		}
	case "boolean":
		v, ok := val.(bool)
		return v, ok
	case "select":
		v, ok := val.(string)
		if !ok {
			return nil, false
		}
		if len(p.Options) > 0 {
			matched := false
			for _, opt := range p.Options {
				if opt.Value == v {
					matched = true
					break
				}
			}
			if !matched {
				return nil, false
			}
		}
		return v, true
	case "datetime":
		v, ok := val.(string)
		return v, ok
	default:
		v, ok := val.(string)
		if ok {
			return v, true
		}
		if n, isNum := val.(json.Number); isNum {
			return n.String(), true
		}
		if f, isFloat := val.(float64); isFloat {
			return strconv.FormatFloat(f, 'f', -1, 64), true
		}
		return nil, false
	}
}
