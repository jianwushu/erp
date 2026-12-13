package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/model"
	msgapi "base-admin/modules/message/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	ReconcileTriggerScheduled   = "scheduled"
	ReconcileTriggerManual      = "manual"
	ReconcileTriggerPeriodClose = "period_close"

	ReconcileStatusPassed = "passed"
	ReconcileStatusFailed = "failed"
)

// RegisterReconcileChecker 注册模块级不变式对账检查器（幂等覆盖同名检查器）。
func (s *Service) RegisterReconcileChecker(name string, checker api.ReconcileChecker) {
	if strings.TrimSpace(name) == "" || checker == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reconcilers == nil {
		s.reconcilers = make(map[string]api.ReconcileChecker)
	}
	s.reconcilers[name] = checker
}

// AggregateSourceLinks 按上游单据类型实时聚合 bill_link 中每个上游行的已关联量与已执行量（供各模块 I4 对账使用）。
func (s *Service) AggregateSourceLinks(ctx context.Context, srcType string) (map[uuid.UUID]api.LinkAggregate, error) {
	type aggRow struct {
		SrcLineID   uuid.UUID       `gorm:"column:src_line_id"`
		LinkedQty   decimal.Decimal `gorm:"column:linked_qty"`
		ExecutedQty decimal.Decimal `gorm:"column:executed_qty"`
	}
	var rows []aggRow
	err := pgdb.DB(ctx).Model(&model.BillLink{}).
		Select("src_line_id, COALESCE(SUM(CASE WHEN tgt_status <> ? THEN qty ELSE 0 END), 0) AS linked_qty, COALESCE(SUM(CASE WHEN tgt_status = ? THEN qty ELSE 0 END), 0) AS executed_qty",
			docstate.Voided, docstate.Approved).
		Where("src_type = ? AND count_qty = ?", srcType, true).
		Group("src_line_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]api.LinkAggregate, len(rows))
	for _, r := range rows {
		res[r.SrcLineID] = api.LinkAggregate{
			SrcLineID:   r.SrcLineID,
			LinkedQty:   r.LinkedQty,
			ExecutedQty: r.ExecutedQty,
		}
	}
	return res, nil
}

// SummarizeReconcileChecks 汇总各项检查结果为总检查数、通过数、差异总数与整体状态（纯函数，便于单测）。
func SummarizeReconcileChecks(items []api.ReconcileCheckResult) (total, passed, diffTotal int, status string) {
	total = len(items)
	status = ReconcileStatusPassed
	for _, it := range items {
		if it.Status == ReconcileStatusPassed && it.DiffCount == 0 && it.Error == "" {
			passed++
		} else {
			status = ReconcileStatusFailed
			if it.DiffCount > 0 {
				diffTotal += it.DiffCount
			} else {
				diffTotal++
			}
		}
	}
	return total, passed, diffTotal, status
}

// RunReconcile 执行全量不变式对账（I1~I10 + 审批单据一致性），持久化至 bill_reconcile_log 并在存在差异时发送告警。
func (s *Service) RunReconcile(ctx context.Context, triggerType string) (*api.ReconcileReport, error) {
	if triggerType == "" {
		triggerType = ReconcileTriggerManual
	}
	startedAt := time.Now()

	s.mu.RLock()
	names := make([]string, 0, len(s.reconcilers))
	for name := range s.reconcilers {
		names = append(names, name)
	}
	sort.Strings(names)
	checkers := make([]struct {
		name    string
		checker api.ReconcileChecker
	}, 0, len(names))
	for _, name := range names {
		checkers = append(checkers, struct {
			name    string
			checker api.ReconcileChecker
		}{name: name, checker: s.reconcilers[name]})
	}
	s.mu.RUnlock()

	results := make([]api.ReconcileCheckResult, 0, 16)
	for _, item := range checkers {
		res, err := item.checker.ReconcileChecks(ctx)
		if err != nil {
			results = append(results, api.ReconcileCheckResult{
				Code:      strings.ToUpper(item.name) + "_ERR",
				Name:      fmt.Sprintf("%s 模块对账执行失败", item.name),
				Module:    item.name,
				Status:    ReconcileStatusFailed,
				DiffCount: 1,
				Error:     err.Error(),
			})
			continue
		}
		for _, r := range res {
			if r.Module == "" {
				r.Module = item.name
			}
			if r.Status == "" {
				if r.DiffCount == 0 && r.Error == "" {
					r.Status = ReconcileStatusPassed
				} else {
					r.Status = ReconcileStatusFailed
				}
			}
			results = append(results, r)
		}
	}

	// 内置 bill 自身基础一致性检查：bill_outbox 死信事件巡检
	results = append(results, s.checkOutboxDead(ctx))

	finishedAt := time.Now()
	durationMs := finishedAt.Sub(startedAt).Milliseconds()
	totalChecks, passedChecks, diffTotal, status := SummarizeReconcileChecks(results)

	runNo := fmt.Sprintf("REC%s%04d", startedAt.Format("20060102150405"), startedAt.Nanosecond()/1e5%10000)
	logRec := model.BillReconcileLog{
		BaseModel:    pgdb.BaseModel{ID: pgdb.NewID()},
		RunNo:        runNo,
		TriggerType:  triggerType,
		Status:       status,
		TotalChecks:  totalChecks,
		PassedChecks: passedChecks,
		DiffCount:    diffTotal,
		DurationMs:   durationMs,
		Items:        model.ReconcileCheckList(results),
		StartedAt:    startedAt,
		FinishedAt:   finishedAt,
	}
	if id, ok := auth.FromCtx(ctx); ok {
		u := id.UserID
		logRec.TriggeredBy = &u
		logRec.CreatedBy = &u
		logRec.UpdatedBy = &u
	}

	if err := pgdb.DB(ctx).Create(&logRec).Error; err != nil {
		return nil, err
	}

	if status == ReconcileStatusFailed {
		s.notifyReconcileFailure(ctx, &logRec)
	}

	return toReconcileReport(&logRec), nil
}

func (s *Service) checkOutboxDead(ctx context.Context) api.ReconcileCheckResult {
	var deadCount int64
	err := pgdb.DB(ctx).Model(&model.BillOutbox{}).Where("status = ?", model.OutboxDead).Count(&deadCount).Error
	if err != nil {
		return api.ReconcileCheckResult{
			Code:      "OUTBOX",
			Name:      "可靠事件死信检查",
			Module:    "bill",
			Status:    ReconcileStatusFailed,
			DiffCount: 1,
			Error:     err.Error(),
		}
	}
	res := api.ReconcileCheckResult{
		Code:      "OUTBOX",
		Name:      "可靠事件死信检查",
		Module:    "bill",
		Status:    ReconcileStatusPassed,
		DiffCount: int(deadCount),
	}
	if deadCount > 0 {
		res.Status = ReconcileStatusFailed
		var deadRows []model.BillOutbox
		_ = pgdb.DB(ctx).Where("status = ?", model.OutboxDead).Order("created_at DESC").Limit(10).Find(&deadRows).Error
		for _, r := range deadRows {
			res.Samples = append(res.Samples, api.ReconcileDiff{
				Key:     r.ID.String(),
				Summary: fmt.Sprintf("主题 %s 投递失败（重试 %d 次）：%s", r.Topic, r.RetryCount, r.LastError),
			})
		}
	}
	return res
}

func (s *Service) notifyReconcileFailure(ctx context.Context, logRec *model.BillReconcileLog) {
	if s.msgSender == nil {
		return
	}
	var recipients []uuid.UUID
	if logRec.TriggeredBy != nil {
		recipients = append(recipients, *logRec.TriggeredBy)
	}
	// 若定时任务无触发人，查询当前租户超级管理员或跳过
	if len(recipients) == 0 {
		var adminIDs []uuid.UUID
		_ = pgdb.DB(ctx).Table("sys_user").Select("id").Where("status = 1 AND deleted_at IS NULL").Limit(5).Pluck("id", &adminIDs).Error
		recipients = adminIDs
	}
	if len(recipients) == 0 {
		return
	}
	failedCodes := make([]string, 0)
	for _, it := range logRec.Items {
		if it.Status != ReconcileStatusPassed {
			failedCodes = append(failedCodes, fmt.Sprintf("%s(%d)", it.Code, it.DiffCount))
		}
	}
	bizID := logRec.ID
	_ = s.msgSender.Send(ctx, msgapi.SendReq{
		UserIDs:   recipients,
		Category:  msgapi.CategoryAlert,
		Level:     msgapi.LevelUrgent,
		BizType:   "reconcile_alert",
		BizID:     &bizID,
		Title:     fmt.Sprintf("【紧急】每日对账发现 %d 项数据差异（%s）", logRec.DiffCount, logRec.RunNo),
		Content:   fmt.Sprintf("触发方式：%s；异常项：%s。请前往「每日对账报告」排查修复后再执行关账。", logRec.TriggerType, strings.Join(failedCodes, ", ")),
		ActionURL: "/bill/reconcile",
		DedupKey:  "reconcile:" + logRec.RunNo,
	})
}

// RunReconcileAllTenants 遍历全部活跃租户执行每日对账任务（供 inv.reconcile.daily 定时任务调用）。
func (s *Service) RunReconcileAllTenants(ctx context.Context) error {
	return tenant.Each(ctx, func(tCtx context.Context) error {
		tid, _ := tenant.IDFromCtx(tCtx)
		rep, err := s.RunReconcile(tCtx, ReconcileTriggerScheduled)
		if err != nil {
			if s.logger != nil {
				s.logger.Error("daily reconcile failed", zap.String("tenantId", tid.String()), zap.Error(err))
			}
			return err
		}
		if rep.Status != ReconcileStatusPassed && s.logger != nil {
			s.logger.Warn("daily reconcile detected diffs",
				zap.String("tenantId", tid.String()),
				zap.String("runNo", rep.RunNo),
				zap.Int("diffCount", rep.DiffCount))
		}
		return nil
	})
}

// LatestReconcile 获取当前租户最新一次对账报告（无记录返回 nil, nil）。
func (s *Service) LatestReconcile(ctx context.Context) (*api.ReconcileReport, error) {
	var rec model.BillReconcileLog
	err := pgdb.DB(ctx).Order("started_at DESC").First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toReconcileReport(&rec), nil
}

// ListReconcileLogs 分页查询历史对账记录。
func (s *Service) ListReconcileLogs(ctx context.Context, status, triggerType string, page, pageSize int) ([]api.ReconcileReport, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.BillReconcileLog{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if triggerType != "" {
		q = q.Where("trigger_type = ?", triggerType)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.BillReconcileLog
	if err := q.Order("started_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	res := make([]api.ReconcileReport, 0, len(rows))
	for i := range rows {
		res = append(res, *toReconcileReport(&rows[i]))
	}
	return res, total, nil
}

// GetReconcileLog 查询单次对账报告详情。
func (s *Service) GetReconcileLog(ctx context.Context, id string) (*api.ReconcileReport, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, httpx.BadRequest("无效的对账记录 ID")
	}
	var rec model.BillReconcileLog
	if err := pgdb.DB(ctx).Where("id = ?", uid).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("对账记录不存在")
		}
		return nil, err
	}
	return toReconcileReport(&rec), nil
}

func toReconcileReport(rec *model.BillReconcileLog) *api.ReconcileReport {
	return &api.ReconcileReport{
		ID:           rec.ID,
		RunNo:        rec.RunNo,
		TriggerType:  rec.TriggerType,
		Status:       rec.Status,
		TotalChecks:  rec.TotalChecks,
		PassedChecks: rec.PassedChecks,
		DiffCount:    rec.DiffCount,
		DurationMs:   rec.DurationMs,
		Items:        []api.ReconcileCheckResult(rec.Items),
		TriggeredBy:  rec.TriggeredBy,
		StartedAt:    rec.StartedAt,
		FinishedAt:   rec.FinishedAt,
	}
}
