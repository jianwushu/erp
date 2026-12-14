package impexp

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	fileapi "base-admin/modules/file/api"
	"base-admin/modules/impexp/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	SyncImportMaxRows = 500
	SyncExportMaxRows = 2000
	DefaultFileTTL    = 7 * 24 * time.Hour
	xlsxMimeType      = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

// ProviderInfo 返回给前端的已注册导入导出提供者信息。
type ProviderInfo struct {
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	CanImport  bool            `json:"canImport"`
	CanExport  bool            `json:"canExport"`
	ImportPerm string          `json:"importPerm"`
	ExportPerm string          `json:"exportPerm"`
	Columns    []api.ColumnDef `json:"columns"`
}

// PreviewResponse Stage 1 预检返回结构。
type PreviewResponse struct {
	Job         *ImpexpJob     `json:"job"`
	TotalRows   int            `json:"totalRows"`
	TotalDocs   int            `json:"totalDocs"`
	SuccessRows int            `json:"successRows"`
	FailedRows  int            `json:"failedRows"`
	Errors      []api.RowError `json:"errors,omitempty"`
	FileID      *uuid.UUID     `json:"fileId,omitempty"`
	ErrorFileID *uuid.UUID     `json:"errorFileId,omitempty"`
	Summary     map[string]any `json:"summary,omitempty"`
}

// CommitResponse Stage 2 确认落库返回结构。
type CommitResponse struct {
	Async       bool           `json:"async"`
	Job         *ImpexpJob     `json:"job"`
	TotalRows   int            `json:"totalRows"`
	TotalDocs   int            `json:"totalDocs"`
	SuccessRows int            `json:"successRows"`
	FailedRows  int            `json:"failedRows"`
	Errors      []api.RowError `json:"errors,omitempty"`
	ErrorFileID *uuid.UUID     `json:"errorFileId,omitempty"`
	Summary     map[string]any `json:"summary,omitempty"`
}

// ExportResponse 导出返回结构（同步时携带 Data 流；异步时仅返回 Job）。
type ExportResponse struct {
	Async    bool       `json:"async"`
	Job      *ImpexpJob `json:"job"`
	FileName string     `json:"fileName,omitempty"`
	Data     []byte     `json:"-"`
}

// Service 导入导出核心服务。
type Service struct {
	mu        sync.RWMutex
	providers map[string]api.Provider
	order     []string
	fileSvc   fileapi.Service
}

func newService(fileSvc fileapi.Service) *Service {
	return &Service{
		providers: make(map[string]api.Provider),
		fileSvc:   fileSvc,
	}
}

// RegisterProvider 注册一个业务模块的导入导出 Provider（实现 api.Registry）。
func (s *Service) RegisterProvider(p api.Provider) {
	if p == nil || strings.TrimSpace(p.Key()) == "" {
		return
	}
	key := strings.TrimSpace(p.Key())
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.providers[key]; !exists {
		s.order = append(s.order, key)
	}
	s.providers[key] = p
}

func (s *Service) getProvider(key string) (api.Provider, error) {
	s.mu.RLock()
	p, ok := s.providers[key]
	s.mu.RUnlock()
	if !ok {
		return nil, httpx.NotFoundKey("impexp.provider_not_found")
	}
	return p, nil
}

// ListProviders 返回当前登录用户有导入或导出权限的已注册 Provider 清单。
func (s *Service) ListProviders(ctx context.Context) []ProviderInfo {
	s.mu.RLock()
	keys := make([]string, len(s.order))
	copy(keys, s.order)
	snap := make([]api.Provider, 0, len(keys))
	for _, k := range keys {
		if p, ok := s.providers[k]; ok {
			snap = append(snap, p)
		}
	}
	s.mu.RUnlock()

	out := make([]ProviderInfo, 0, len(snap))
	for _, p := range snap {
		canImp := hasPerm(ctx, p.ImportPerm())
		canExp := hasPerm(ctx, p.ExportPerm())
		if !canImp && !canExp {
			continue
		}
		out = append(out, ProviderInfo{
			Key:        p.Key(),
			Name:       p.Name(),
			CanImport:  canImp,
			CanExport:  canExp,
			ImportPerm: p.ImportPerm().Code,
			ExportPerm: p.ExportPerm().Code,
			Columns:    p.TemplateColumns(),
		})
	}
	return out
}

// GenerateTemplate 生成指定 Provider 的 .xlsx 导入模板。
func (s *Service) GenerateTemplate(ctx context.Context, providerKey string) (string, []byte, error) {
	p, err := s.getProvider(providerKey)
	if err != nil {
		return "", nil, err
	}
	if !hasPerm(ctx, p.ImportPerm()) {
		return "", nil, httpx.ForbiddenKey("impexp.provider_no_perm")
	}
	data, err := GenerateTemplate(p.TemplateColumns())
	if err != nil {
		return "", nil, httpx.InternalKey("impexp.export_failed", err)
	}
	name := fmt.Sprintf("%s_template.xlsx", p.Key())
	return name, data, nil
}

// PreviewImport Stage 1 预检（DryRun=true）：解析 Excel、主子表分组键合并、调用 Provider 校验，若有错则生成错误回执并持久化任务。
func (s *Service) PreviewImport(ctx context.Context, providerKey, origName string, fileBytes []byte, opts api.ImportOpts) (*PreviewResponse, error) {
	p, err := s.getProvider(providerKey)
	if err != nil {
		return nil, err
	}
	if !hasPerm(ctx, p.ImportPerm()) {
		return nil, httpx.ForbiddenKey("impexp.provider_no_perm")
	}
	if len(fileBytes) == 0 {
		return nil, httpx.BadRequestKey("impexp.file_required")
	}

	opts.DryRun = true
	if opts.Mode == "" {
		opts.Mode = ImportModeAtomic
	}

	rows, parseErrs, err := ParseExcel(fileBytes, p.TemplateColumns())
	if err != nil {
		return nil, httpx.BadRequestKey("impexp.invalid_excel")
	}
	if len(rows) == 0 {
		return nil, httpx.BadRequestKey("impexp.empty_excel")
	}

	jobID := pgdb.NewID()
	if strings.TrimSpace(origName) == "" {
		origName = fmt.Sprintf("%s_import.xlsx", p.Key())
	}
	fileID := s.saveTempFile(ctx, &jobID, "import_source", origName, fileBytes)

	res, valErr := p.ValidateAndImport(ctx, rows, opts)
	if valErr != nil {
		return nil, valErr
	}
	if res == nil {
		res = &api.ImportResult{}
	}

	allErrors := mergeRowErrors(parseErrs, res.Errors)
	totalRows := len(rows)
	failedRows := countFailedRows(allErrors)
	successRows := totalRows - failedRows
	if successRows < 0 {
		successRows = 0
	}
	totalDocs := res.TotalDocs
	if totalDocs == 0 {
		totalDocs = countDocs(rows)
	}

	var errFileID *uuid.UUID
	if len(allErrors) > 0 {
		if errBytes, gErr := GenerateErrorExcel(fileBytes, allErrors); gErr == nil {
			errFileID = s.saveTempFile(ctx, &jobID, "import_error", fmt.Sprintf("%s_preview_errors.xlsx", p.Key()), errBytes)
		}
	}

	status := StatusSuccess
	if failedRows > 0 {
		if successRows > 0 {
			status = StatusPartialFailed
		} else {
			status = StatusFailed
		}
	}

	summary := copySummary(res.Summary)
	summary["dryRun"] = true
	summary["totalDocs"] = totalDocs
	summary["mode"] = opts.Mode
	summary["dedupByExtNo"] = opts.DedupByExtNo

	now := time.Now()
	job := &ImpexpJob{
		BaseModel:    pgdb.BaseModel{ID: jobID},
		JobType:      JobTypeImport,
		ProviderKey:  p.Key(),
		ProviderName: p.Name(),
		Status:       status,
		FileID:       fileID,
		ErrorFileID:  errFileID,
		TotalRows:    totalRows,
		SuccessRows:  successRows,
		FailedRows:   failedRows,
		Summary:      summary,
		FinishedAt:   &now,
	}
	if err := pgdb.DB(ctx).Create(job).Error; err != nil {
		return nil, err
	}

	return &PreviewResponse{
		Job:         job,
		TotalRows:   totalRows,
		TotalDocs:   totalDocs,
		SuccessRows: successRows,
		FailedRows:  failedRows,
		Errors:      allErrors,
		FileID:      fileID,
		ErrorFileID: errFileID,
		Summary:     summary,
	}, nil
}

// CommitImport Stage 2 确认落库（DryRun=false）：支持 atomic / partial 与按外部单号去重，超过 500 行自动转异步。
func (s *Service) CommitImport(ctx context.Context, providerKey, origName string, fileBytes []byte, fileID *uuid.UUID, opts api.ImportOpts) (*CommitResponse, error) {
	p, err := s.getProvider(providerKey)
	if err != nil {
		return nil, err
	}
	if !hasPerm(ctx, p.ImportPerm()) {
		return nil, httpx.ForbiddenKey("impexp.provider_no_perm")
	}

	opts.DryRun = false
	if opts.Mode == "" {
		opts.Mode = ImportModeAtomic
	}
	if opts.Mode != ImportModeAtomic && opts.Mode != ImportModePartial {
		return nil, httpx.BadRequestKey("impexp.invalid_mode")
	}

	if len(fileBytes) == 0 {
		if fileID == nil {
			return nil, httpx.BadRequestKey("impexp.file_or_id_required")
		}
		if s.fileSvc == nil {
			return nil, httpx.BadRequestKey("impexp.file_service_unavailable")
		}
		data, meta, rErr := s.fileSvc.ReadBytes(ctx, *fileID)
		if rErr != nil {
			return nil, rErr
		}
		fileBytes = data
		if origName == "" && meta != nil {
			origName = meta.OrigName
		}
	}

	rows, parseErrs, err := ParseExcel(fileBytes, p.TemplateColumns())
	if err != nil {
		return nil, httpx.BadRequestKey("impexp.invalid_excel")
	}
	if len(rows) == 0 {
		return nil, httpx.BadRequestKey("impexp.empty_excel")
	}

	jobID := pgdb.NewID()
	if strings.TrimSpace(origName) == "" {
		origName = fmt.Sprintf("%s_import.xlsx", p.Key())
	}
	if fileID == nil {
		fileID = s.saveTempFile(ctx, &jobID, "import_source", origName, fileBytes)
	}

	totalDocs := countDocs(rows)
	initSummary := JSONMap{
		"dryRun":       false,
		"mode":         opts.Mode,
		"dedupByExtNo": opts.DedupByExtNo,
		"totalDocs":    totalDocs,
	}

	// 超过阈值转异步执行
	if len(rows) > SyncImportMaxRows {
		job := &ImpexpJob{
			BaseModel:    pgdb.BaseModel{ID: jobID},
			JobType:      JobTypeImport,
			ProviderKey:  p.Key(),
			ProviderName: p.Name(),
			Status:       StatusQueued,
			FileID:       fileID,
			TotalRows:    len(rows),
			Summary:      initSummary,
		}
		if err := pgdb.DB(ctx).Create(job).Error; err != nil {
			return nil, err
		}

		bgCtx := context.WithoutCancel(ctx)
		go s.runImportAsync(bgCtx, jobID, p, fileBytes, rows, parseErrs, opts)

		return &CommitResponse{
			Async:     true,
			Job:       job,
			TotalRows: len(rows),
			TotalDocs: totalDocs,
			Summary:   initSummary,
		}, nil
	}

	// 同步执行
	job := &ImpexpJob{
		BaseModel:    pgdb.BaseModel{ID: jobID},
		JobType:      JobTypeImport,
		ProviderKey:  p.Key(),
		ProviderName: p.Name(),
		Status:       StatusRunning,
		FileID:       fileID,
		TotalRows:    len(rows),
		Summary:      initSummary,
	}
	if err := pgdb.DB(ctx).Create(job).Error; err != nil {
		return nil, err
	}

	res, allErrors, errFileID, status := s.executeImport(ctx, jobID, p, fileBytes, rows, parseErrs, opts)
	now := time.Now()
	job.Status = status
	job.SuccessRows = res.SuccessRows
	job.FailedRows = res.FailedRows
	job.ErrorFileID = errFileID
	job.FinishedAt = &now
	job.Summary = mergeSummary(initSummary, res.Summary, res.TotalDocs)

	if err := pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", job.ID).Updates(map[string]any{
		"status":        job.Status,
		"success_rows":  job.SuccessRows,
		"failed_rows":   job.FailedRows,
		"error_file_id": job.ErrorFileID,
		"summary":       job.Summary,
		"finished_at":   job.FinishedAt,
	}).Error; err != nil {
		return nil, err
	}

	return &CommitResponse{
		Async:       false,
		Job:         job,
		TotalRows:   job.TotalRows,
		TotalDocs:   res.TotalDocs,
		SuccessRows: job.SuccessRows,
		FailedRows:  job.FailedRows,
		Errors:      allErrors,
		ErrorFileID: errFileID,
		Summary:     job.Summary,
	}, nil
}

func (s *Service) runImportAsync(ctx context.Context, jobID uuid.UUID, p api.Provider, fileBytes []byte, rows []api.Row, parseErrs []api.RowError, opts api.ImportOpts) {
	defer func() {
		if r := recover(); r != nil {
			log.FromCtx(ctx).Error("impexp async import panic", zap.Any("panic", r), zap.String("jobId", jobID.String()))
			now := time.Now()
			_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Updates(map[string]any{
				"status":      StatusFailed,
				"summary":     JSONMap{"error": fmt.Sprintf("panic: %v", r)},
				"finished_at": &now,
			}).Error
		}
	}()

	_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Update("status", StatusRunning).Error
	res, _, errFileID, status := s.executeImport(ctx, jobID, p, fileBytes, rows, parseErrs, opts)
	now := time.Now()
	summary := mergeSummary(JSONMap{
		"dryRun":       false,
		"mode":         opts.Mode,
		"dedupByExtNo": opts.DedupByExtNo,
	}, res.Summary, res.TotalDocs)

	_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Updates(map[string]any{
		"status":        status,
		"success_rows":  res.SuccessRows,
		"failed_rows":   res.FailedRows,
		"error_file_id": errFileID,
		"summary":       summary,
		"finished_at":   &now,
	}).Error
}

func (s *Service) executeImport(
	ctx context.Context,
	jobID uuid.UUID,
	p api.Provider,
	fileBytes []byte,
	rows []api.Row,
	parseErrs []api.RowError,
	opts api.ImportOpts,
) (*api.ImportResult, []api.RowError, *uuid.UUID, string) {
	totalRows := len(rows)
	totalDocs := countDocs(rows)

	var (
		res       *api.ImportResult
		allErrors []api.RowError
	)

	if len(parseErrs) > 0 && opts.Mode == ImportModeAtomic {
		allErrors = mergeRowErrors(parseErrs, nil)
		res = &api.ImportResult{
			TotalRows:   totalRows,
			TotalDocs:   totalDocs,
			SuccessRows: 0,
			FailedRows:  totalRows,
			Errors:      allErrors,
		}
	} else {
		targetRows := rows
		if len(parseErrs) > 0 && opts.Mode == ImportModePartial {
			badSet := make(map[int]struct{}, len(parseErrs))
			for _, e := range parseErrs {
				badSet[e.RowNum] = struct{}{}
			}
			filtered := make([]api.Row, 0, len(rows))
			for _, r := range rows {
				if _, bad := badSet[r.RowNum]; !bad {
					filtered = append(filtered, r)
				}
			}
			targetRows = filtered
		}

		var err error
		if len(targetRows) > 0 {
			res, err = p.ValidateAndImport(ctx, targetRows, opts)
		}
		if err != nil {
			allErrors = mergeRowErrors(parseErrs, []api.RowError{{RowNum: 1, Message: err.Error()}})
			res = &api.ImportResult{
				TotalRows:   totalRows,
				TotalDocs:   totalDocs,
				SuccessRows: 0,
				FailedRows:  totalRows,
				Errors:      allErrors,
				Summary:     map[string]any{"error": err.Error()},
			}
		} else {
			if res == nil {
				res = &api.ImportResult{}
			}
			allErrors = mergeRowErrors(parseErrs, res.Errors)
			if res.TotalDocs == 0 {
				res.TotalDocs = totalDocs
			}
			res.TotalRows = totalRows
			if opts.Mode == ImportModeAtomic && len(allErrors) > 0 {
				res.SuccessRows = 0
				res.FailedRows = totalRows
			} else {
				failed := countFailedRows(allErrors)
				if res.FailedRows < failed {
					res.FailedRows = failed
				}
				if res.SuccessRows == 0 && totalRows >= res.FailedRows {
					res.SuccessRows = totalRows - res.FailedRows
				}
			}
			res.Errors = allErrors
		}
	}

	var errFileID *uuid.UUID
	if len(allErrors) > 0 {
		if errBytes, gErr := GenerateErrorExcel(fileBytes, allErrors); gErr == nil {
			errFileID = s.saveTempFile(ctx, &jobID, "import_error", fmt.Sprintf("%s_errors.xlsx", p.Key()), errBytes)
		}
	}

	status := StatusSuccess
	if res.FailedRows > 0 || len(allErrors) > 0 {
		if res.SuccessRows > 0 {
			status = StatusPartialFailed
		} else {
			status = StatusFailed
		}
	}
	return res, allErrors, errFileID, status
}

type sliceRowWriter struct {
	rows [][]any
}

func (w *sliceRowWriter) WriteRow(values []any) error {
	cp := make([]any, len(values))
	copy(cp, values)
	w.rows = append(w.rows, cp)
	return nil
}

// Export 导出业务数据：按 MaskPerm 剔除无权限敏感列；<= 2000 行同步返回，否则或指定 async=true 时转异步任务。
func (s *Service) Export(ctx context.Context, providerKey string, query map[string]any, forceAsync bool) (*ExportResponse, error) {
	p, err := s.getProvider(providerKey)
	if err != nil {
		return nil, err
	}
	if !hasPerm(ctx, p.ExportPerm()) {
		return nil, httpx.ForbiddenKey("impexp.provider_no_perm")
	}

	permCheck := permChecker(ctx)
	fileName := fmt.Sprintf("%s_%s.xlsx", p.Key(), time.Now().Format("20060102_150405"))
	jobID := pgdb.NewID()

	if forceAsync {
		job := &ImpexpJob{
			BaseModel:    pgdb.BaseModel{ID: jobID},
			JobType:      JobTypeExport,
			ProviderKey:  p.Key(),
			ProviderName: p.Name(),
			Status:       StatusQueued,
			Summary:      JSONMap{"async": true},
		}
		if err := pgdb.DB(ctx).Create(job).Error; err != nil {
			return nil, err
		}
		bgCtx := context.WithoutCancel(ctx)
		go s.runExportAsync(bgCtx, jobID, p, query, fileName, permCheck, nil)
		return &ExportResponse{Async: true, Job: job, FileName: fileName}, nil
	}

	var w sliceRowWriter
	if err := p.Export(ctx, query, &w); err != nil {
		return nil, err
	}

	if len(w.rows) > SyncExportMaxRows {
		job := &ImpexpJob{
			BaseModel:    pgdb.BaseModel{ID: jobID},
			JobType:      JobTypeExport,
			ProviderKey:  p.Key(),
			ProviderName: p.Name(),
			Status:       StatusQueued,
			TotalRows:    len(w.rows),
			Summary:      JSONMap{"async": true, "reason": "exceed_sync_limit"},
		}
		if err := pgdb.DB(ctx).Create(job).Error; err != nil {
			return nil, err
		}
		bgCtx := context.WithoutCancel(ctx)
		go s.runExportAsync(bgCtx, jobID, p, query, fileName, permCheck, w.rows)
		return &ExportResponse{Async: true, Job: job, FileName: fileName}, nil
	}

	xlsxBytes, err := ExportExcel(exportColumnsOf(p), w.rows, permCheck)
	if err != nil {
		return nil, httpx.InternalKey("impexp.export_failed", err)
	}

	fileID := s.saveTempFile(ctx, &jobID, "export_result", fileName, xlsxBytes)
	now := time.Now()
	job := &ImpexpJob{
		BaseModel:    pgdb.BaseModel{ID: jobID},
		JobType:      JobTypeExport,
		ProviderKey:  p.Key(),
		ProviderName: p.Name(),
		Status:       StatusSuccess,
		FileID:       fileID,
		TotalRows:    len(w.rows),
		SuccessRows:  len(w.rows),
		FailedRows:   0,
		Summary:      JSONMap{"async": false, "fileName": fileName},
		FinishedAt:   &now,
	}
	if err := pgdb.DB(ctx).Create(job).Error; err != nil {
		return nil, err
	}

	return &ExportResponse{
		Async:    false,
		Job:      job,
		FileName: fileName,
		Data:     xlsxBytes,
	}, nil
}

func (s *Service) runExportAsync(ctx context.Context, jobID uuid.UUID, p api.Provider, query map[string]any, fileName string, permCheck func(string) bool, preloadedRows [][]any) {
	defer func() {
		if r := recover(); r != nil {
			log.FromCtx(ctx).Error("impexp async export panic", zap.Any("panic", r), zap.String("jobId", jobID.String()))
			now := time.Now()
			_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Updates(map[string]any{
				"status":      StatusFailed,
				"summary":     JSONMap{"error": fmt.Sprintf("panic: %v", r)},
				"finished_at": &now,
			}).Error
		}
	}()

	_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Update("status", StatusRunning).Error

	rows := preloadedRows
	if rows == nil {
		var w sliceRowWriter
		if err := p.Export(ctx, query, &w); err != nil {
			now := time.Now()
			_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Updates(map[string]any{
				"status":      StatusFailed,
				"summary":     JSONMap{"error": err.Error()},
				"finished_at": &now,
			}).Error
			return
		}
		rows = w.rows
	}

	xlsxBytes, err := ExportExcel(exportColumnsOf(p), rows, permCheck)
	if err != nil {
		now := time.Now()
		_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Updates(map[string]any{
			"status":      StatusFailed,
			"summary":     JSONMap{"error": err.Error()},
			"finished_at": &now,
		}).Error
		return
	}

	fileID := s.saveTempFile(ctx, &jobID, "export_result", fileName, xlsxBytes)
	now := time.Now()
	_ = pgdb.DB(ctx).Model(&ImpexpJob{}).Where("id = ?", jobID).Updates(map[string]any{
		"status":       StatusSuccess,
		"file_id":      fileID,
		"total_rows":   len(rows),
		"success_rows": len(rows),
		"failed_rows":  0,
		"summary":      JSONMap{"async": true, "fileName": fileName},
		"finished_at":  &now,
	}).Error
}

// ListJobs 分页查询导入导出任务记录。
func (s *Service) ListJobs(ctx context.Context, q httpx.PageQuery, jobType, providerKey, status string) (httpx.PageResult[ImpexpJob], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&ImpexpJob{})
	if jobType != "" {
		db = db.Where("job_type = ?", jobType)
	}
	if providerKey != "" {
		db = db.Where("provider_key = ?", providerKey)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[ImpexpJob]{}, err
	}
	var list []ImpexpJob
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[ImpexpJob]{}, err
	}
	return httpx.PageResult[ImpexpJob]{List: list, Total: total}, nil
}

// GetJob 查询单个任务详情（用于前端轮询进度）。
func (s *Service) GetJob(ctx context.Context, id uuid.UUID) (*ImpexpJob, error) {
	var job ImpexpJob
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&job).Error; err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *Service) saveTempFile(ctx context.Context, bizID *uuid.UUID, tag, origName string, data []byte) *uuid.UUID {
	if s.fileSvc == nil || len(data) == 0 {
		return nil
	}
	exp := time.Now().Add(DefaultFileTTL)
	meta, err := s.fileSvc.SaveBytes(ctx, data, fileapi.SaveOpts{
		BizType:   "impexp_job",
		BizID:     bizID,
		Tag:       tag,
		OrigName:  origName,
		MimeType:  xlsxMimeType,
		IsTemp:    false,
		ExpiresAt: &exp,
	})
	if err != nil {
		log.FromCtx(ctx).Warn("impexp save file failed", zap.String("tag", tag), zap.Error(err))
		return nil
	}
	id := meta.ID
	return &id
}

func exportColumnsOf(p api.Provider) []api.ColumnDef {
	if ep, ok := p.(api.ExportColumnProvider); ok {
		if cols := ep.ExportColumns(); len(cols) > 0 {
			return cols
		}
	}
	return p.TemplateColumns()
}

func hasPerm(ctx context.Context, perm authz.Perm) bool {
	if strings.TrimSpace(perm.Code) == "" {
		return true
	}
	sc, ok := authz.FromCtx(ctx)
	return ok && sc.HasPerm(perm.Code)
}

func permChecker(ctx context.Context) func(string) bool {
	sc, ok := authz.FromCtx(ctx)
	return func(code string) bool {
		if strings.TrimSpace(code) == "" {
			return true
		}
		return ok && sc.HasPerm(code)
	}
}

func mergeRowErrors(a, b []api.RowError) []api.RowError {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make([]api.RowError, 0, len(a)+len(b))
	out = append(out, a...)
	out = append(out, b...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].RowNum < out[j].RowNum
	})
	return out
}

func countFailedRows(errs []api.RowError) int {
	if len(errs) == 0 {
		return 0
	}
	seen := make(map[int]struct{}, len(errs))
	for _, e := range errs {
		seen[e.RowNum] = struct{}{}
	}
	return len(seen)
}

func countDocs(rows []api.Row) int {
	groups := make(map[string]struct{})
	ungrouped := 0
	for _, r := range rows {
		if r.GroupKey != "" {
			groups[r.GroupKey] = struct{}{}
		} else {
			ungrouped++
		}
	}
	return len(groups) + ungrouped
}

func copySummary(in map[string]any) JSONMap {
	out := make(JSONMap, len(in)+4)
	for k, v := range in {
		out[k] = v
	}
	return out
}

func mergeSummary(base JSONMap, extra map[string]any, totalDocs int) JSONMap {
	out := copySummary(base)
	for k, v := range extra {
		out[k] = v
	}
	if totalDocs > 0 {
		out["totalDocs"] = totalDocs
	}
	return out
}
