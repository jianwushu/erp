package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	platapi "base-admin/modules/platform/api"
	printapi "base-admin/modules/print/api"
	"base-admin/modules/print/internal/types"
	"base-admin/modules/print/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Service 打印模板、渲染取数与打印审计日志服务。
type Service struct {
	tx    *pgdb.TxManager
	reg   printapi.Registry
	files platapi.Service
}

func New(tx *pgdb.TxManager, reg printapi.Registry, files platapi.Service) *Service {
	return &Service{
		tx:    tx,
		reg:   reg,
		files: files,
	}
}

// ListBizTypes 返回所有已注册的打印业务类型元数据，并回填当前租户是否存在启用状态的可用模板。
func (s *Service) ListBizTypes(ctx context.Context) []printapi.BizMeta {
	if s.reg == nil {
		return []printapi.BizMeta{}
	}
	list := s.reg.List()
	if len(list) == 0 {
		return list
	}
	type tplStat struct {
		BizType string
		Cnt     int64
	}
	var stats []tplStat
	if err := pgdb.DB(ctx).Model(&model.PrintTemplate{}).
		Select("biz_type, COUNT(*) AS cnt").
		Where("status = 1").
		Group("biz_type").
		Scan(&stats).Error; err == nil {
		hasMap := make(map[string]bool, len(stats))
		for _, st := range stats {
			if st.Cnt > 0 {
				hasMap[st.BizType] = true
			}
		}
		for i := range list {
			list[i].HasTemplate = hasMap[list[i].BizType]
		}
	}
	return list
}

// GetBizSchema 返回指定业务类型的字段树与示例数据。
func (s *Service) GetBizSchema(bizType string) (*printapi.BizMeta, error) {
	if s.reg == nil {
		return nil, httpx.NotFoundKey("print.template.invalid_biz_type")
	}
	p, ok := s.reg.Get(bizType)
	if !ok {
		return nil, httpx.NotFoundKey("print.template.invalid_biz_type")
	}
	meta := p.Meta()
	return &meta, nil
}

func (s *Service) bizNameMap() map[string]string {
	m := make(map[string]string)
	if s.reg == nil {
		return m
	}
	for _, b := range s.reg.List() {
		m[b.BizType] = b.Name
	}
	return m
}

func (s *Service) ListTemplates(ctx context.Context, q types.TemplateQuery) (*httpx.PageResult[types.TemplateListItem], error) {
	pq := httpx.PageQuery{Page: q.Page, PageSize: q.PageSize}
	offset, limit := pq.Normalize()

	db := pgdb.DB(ctx).Model(&model.PrintTemplate{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("code ILIKE ? OR name ILIKE ?", like, like)
	}
	if q.BizType != "" {
		db = db.Where("biz_type = ?", q.BizType)
	}
	if q.TemplateType != "" {
		db = db.Where("template_type = ?", q.TemplateType)
	}
	if q.Status != nil {
		db = db.Where("status = ?", *q.Status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	var rows []model.PrintTemplate
	if err := db.Order("is_default DESC, updated_at DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}

	bizNames := s.bizNameMap()
	items := make([]types.TemplateListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toListItem(r, bizNames[r.BizType]))
	}
	return &httpx.PageResult[types.TemplateListItem]{
		List:  items,
		Total: total,
	}, nil
}

func (s *Service) GetTemplate(ctx context.Context, id uuid.UUID) (*types.TemplateDetail, error) {
	var rec model.PrintTemplate
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("print.template.not_found")
		}
		return nil, err
	}
	bizNames := s.bizNameMap()
	return toDetail(rec, bizNames[rec.BizType]), nil
}

func (s *Service) CreateTemplate(ctx context.Context, req types.CreateTemplateReq) (*types.TemplateDetail, error) {
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	bizType := strings.TrimSpace(req.BizType)

	if err := s.validateTemplateType(req.TemplateType); err != nil {
		return nil, err
	}
	w, h, err := normalizePaper(req.TemplateType, req.PaperWidthMM, req.PaperHeightMM)
	if err != nil {
		return nil, err
	}
	schemaRaw, err := normalizeJSON(req.SchemaJSON, defaultSchemaJSON(req.TemplateType, w, h))
	if err != nil {
		return nil, httpx.BadRequestKey("print.template.invalid_schema")
	}
	labelRaw, err := normalizeJSON(req.LabelConfig, []byte(`{"cols":1,"gapXMm":2,"gapYMm":2,"marginLeftMm":0,"marginTopMm":0}`))
	if err != nil {
		return nil, httpx.BadRequestKey("print.template.invalid_schema")
	}

	engine := strings.TrimSpace(req.Engine)
	if engine == "" {
		engine = "hiprint"
	}
	orient := normalizeOrientation(req.Orientation)
	bgOpacity := 45
	if req.BgOpacity != nil {
		bgOpacity = clampOpacity(*req.BgOpacity)
	}
	status := int16(1)
	if req.Status != nil {
		status = *req.Status
	}

	var created model.PrintTemplate
	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var cnt int64
		if err := db.Model(&model.PrintTemplate{}).Where("code = ?", code).Count(&cnt).Error; err != nil {
			return err
		}
		if cnt > 0 {
			return httpx.ConflictKey("print.template.code_exists")
		}

		if req.IsDefault {
			if err := db.Model(&model.PrintTemplate{}).
				Where("biz_type = ? AND is_default = ?", bizType, true).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		created = model.PrintTemplate{
			Code:          code,
			Name:          name,
			BizType:       bizType,
			TemplateType:  req.TemplateType,
			Engine:        engine,
			PaperWidthMM:  w,
			PaperHeightMM: h,
			Orientation:   orient,
			BgFileID:      req.BgFileID,
			BgOpacity:     bgOpacity,
			OffsetXMM:     req.OffsetXMM,
			OffsetYMM:     req.OffsetYMM,
			LabelConfig:   labelRaw,
			SchemaJSON:    schemaRaw,
			IsDefault:     req.IsDefault,
			IsSystem:      false,
			Status:        status,
			Version:       1,
			Remark:        strings.TrimSpace(req.Remark),
		}
		if err := db.Create(&created).Error; err != nil {
			return err
		}
		if s.files != nil && created.BgFileID != nil {
			_ = s.files.Bind(txCtx, "print_template", created.ID, []uuid.UUID{*created.BgFileID})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toDetail(created, s.bizNameMap()[created.BizType]), nil
}

func (s *Service) UpdateTemplate(ctx context.Context, id uuid.UUID, req types.UpdateTemplateReq) (*types.TemplateDetail, error) {
	var updated model.PrintTemplate
	err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var rec model.PrintTemplate
		if err := db.Where("id = ?", id).First(&rec).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("print.template.not_found")
			}
			return err
		}
		if req.Version > 0 && rec.Version != req.Version {
			return httpx.ConflictKey("print.template.version_conflict")
		}

		tplType := rec.TemplateType
		if req.TemplateType != "" {
			if err := s.validateTemplateType(req.TemplateType); err != nil {
				return err
			}
			tplType = req.TemplateType
		}
		w, h := rec.PaperWidthMM, rec.PaperHeightMM
		if req.PaperWidthMM.IsPositive() {
			w = req.PaperWidthMM
		}
		if req.PaperHeightMM.IsPositive() {
			h = req.PaperHeightMM
		}

		updates := map[string]any{
			"name":            strings.TrimSpace(req.Name),
			"template_type":   tplType,
			"paper_width_mm":  w,
			"paper_height_mm": h,
			"orientation":     normalizeOrientation(req.Orientation),
			"bg_file_id":      req.BgFileID,
			"offset_x_mm":     req.OffsetXMM,
			"offset_y_mm":     req.OffsetYMM,
			"remark":          strings.TrimSpace(req.Remark),
			"version":         rec.Version + 1,
		}
		if req.BgOpacity != nil {
			updates["bg_opacity"] = clampOpacity(*req.BgOpacity)
		}
		if req.Status != nil {
			updates["status"] = *req.Status
		}
		if len(req.LabelConfig) > 0 {
			raw, err := normalizeJSON(req.LabelConfig, nil)
			if err != nil {
				return httpx.BadRequestKey("print.template.invalid_schema")
			}
			updates["label_config"] = raw
		}
		if len(req.SchemaJSON) > 0 {
			raw, err := normalizeJSON(req.SchemaJSON, nil)
			if err != nil {
				return httpx.BadRequestKey("print.template.invalid_schema")
			}
			updates["schema_json"] = raw
		}

		res := db.Model(&model.PrintTemplate{}).
			Where("id = ? AND version = ?", id, rec.Version).
			Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return httpx.ConflictKey("print.template.version_conflict")
		}
		if s.files != nil && req.BgFileID != nil {
			_ = s.files.Bind(txCtx, "print_template", id, []uuid.UUID{*req.BgFileID})
		}
		return db.Where("id = ?", id).First(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return toDetail(updated, s.bizNameMap()[updated.BizType]), nil
}

func (s *Service) SaveDesign(ctx context.Context, id uuid.UUID, req types.SaveDesignReq) (*types.TemplateDetail, error) {
	rawSchema, err := normalizeJSON(req.SchemaJSON, nil)
	if err != nil {
		return nil, httpx.BadRequestKey("print.template.invalid_schema")
	}

	var updated model.PrintTemplate
	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var rec model.PrintTemplate
		if err := db.Where("id = ?", id).First(&rec).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("print.template.not_found")
			}
			return err
		}
		if req.Version > 0 && rec.Version != req.Version {
			return httpx.ConflictKey("print.template.version_conflict")
		}

		updates := map[string]any{
			"schema_json": rawSchema,
			"bg_file_id":  req.BgFileID,
			"offset_x_mm": req.OffsetXMM,
			"offset_y_mm": req.OffsetYMM,
			"version":     rec.Version + 1,
		}
		if req.PaperWidthMM.IsPositive() {
			updates["paper_width_mm"] = req.PaperWidthMM
		}
		if req.PaperHeightMM.IsPositive() {
			updates["paper_height_mm"] = req.PaperHeightMM
		}
		if req.Orientation != "" {
			updates["orientation"] = normalizeOrientation(req.Orientation)
		}
		if req.BgOpacity != nil {
			updates["bg_opacity"] = clampOpacity(*req.BgOpacity)
		}
		if len(req.LabelConfig) > 0 {
			rawLabel, err := normalizeJSON(req.LabelConfig, nil)
			if err != nil {
				return httpx.BadRequestKey("print.template.invalid_schema")
			}
			updates["label_config"] = rawLabel
		}

		res := db.Model(&model.PrintTemplate{}).
			Where("id = ? AND version = ?", id, rec.Version).
			Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return httpx.ConflictKey("print.template.version_conflict")
		}
		if s.files != nil && req.BgFileID != nil {
			_ = s.files.Bind(txCtx, "print_template", id, []uuid.UUID{*req.BgFileID})
		}
		return db.Where("id = ?", id).First(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return toDetail(updated, s.bizNameMap()[updated.BizType]), nil
}

func (s *Service) DeleteTemplate(ctx context.Context, id uuid.UUID) error {
	var rec model.PrintTemplate
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("print.template.not_found")
		}
		return err
	}
	if rec.IsSystem {
		return httpx.BadRequestKey("print.template.cannot_delete_system")
	}
	return pgdb.DB(ctx).Delete(&rec).Error
}

func (s *Service) CopyTemplate(ctx context.Context, id uuid.UUID, req types.CopyTemplateReq) (*types.TemplateDetail, error) {
	var src model.PrintTemplate
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&src).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("print.template.not_found")
		}
		return nil, err
	}
	status := int16(1)
	opacity := src.BgOpacity
	return s.CreateTemplate(ctx, types.CreateTemplateReq{
		Code:          req.Code,
		Name:          req.Name,
		BizType:       src.BizType,
		TemplateType:  src.TemplateType,
		Engine:        src.Engine,
		PaperWidthMM:  src.PaperWidthMM,
		PaperHeightMM: src.PaperHeightMM,
		Orientation:   src.Orientation,
		BgFileID:      src.BgFileID,
		BgOpacity:     &opacity,
		OffsetXMM:     src.OffsetXMM,
		OffsetYMM:     src.OffsetYMM,
		LabelConfig:   src.LabelConfig,
		SchemaJSON:    src.SchemaJSON,
		IsDefault:     false,
		Status:        &status,
		Remark:        src.Remark,
	})
}

func (s *Service) SetDefaultTemplate(ctx context.Context, id uuid.UUID) error {
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var rec model.PrintTemplate
		if err := db.Where("id = ?", id).First(&rec).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("print.template.not_found")
			}
			return err
		}
		if err := db.Model(&model.PrintTemplate{}).
			Where("biz_type = ? AND is_default = ?", rec.BizType, true).
			Update("is_default", false).Error; err != nil {
			return err
		}
		return db.Model(&model.PrintTemplate{}).
			Where("id = ?", id).
			Updates(map[string]any{"is_default": true, "status": 1}).Error
	})
}

func (s *Service) ExportTemplate(ctx context.Context, id uuid.UUID) (*types.ImportTemplateReq, error) {
	detail, err := s.GetTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	return &types.ImportTemplateReq{
		Code:          detail.Code,
		Name:          detail.Name,
		BizType:       detail.BizType,
		TemplateType:  detail.TemplateType,
		Engine:        detail.Engine,
		PaperWidthMM:  detail.PaperWidthMM,
		PaperHeightMM: detail.PaperHeightMM,
		Orientation:   detail.Orientation,
		BgOpacity:     detail.BgOpacity,
		OffsetXMM:     detail.OffsetXMM,
		OffsetYMM:     detail.OffsetYMM,
		LabelConfig:   detail.LabelConfig,
		SchemaJSON:    detail.SchemaJSON,
		Remark:        detail.Remark,
	}, nil
}

func (s *Service) ImportTemplate(ctx context.Context, req types.ImportTemplateReq) (*types.TemplateDetail, error) {
	status := int16(1)
	opacity := req.BgOpacity
	return s.CreateTemplate(ctx, types.CreateTemplateReq{
		Code:          req.Code,
		Name:          req.Name,
		BizType:       req.BizType,
		TemplateType:  req.TemplateType,
		Engine:        req.Engine,
		PaperWidthMM:  req.PaperWidthMM,
		PaperHeightMM: req.PaperHeightMM,
		Orientation:   req.Orientation,
		BgOpacity:     &opacity,
		OffsetXMM:     req.OffsetXMM,
		OffsetYMM:     req.OffsetYMM,
		LabelConfig:   req.LabelConfig,
		SchemaJSON:    req.SchemaJSON,
		Status:        &status,
		Remark:        req.Remark,
	})
}

// ReadBgFile 读取套打底图二进制数据（供设计器与预览内联渲染）。
func (s *Service) ReadBgFile(ctx context.Context, fileID uuid.UUID) ([]byte, *platapi.FileMeta, error) {
	if s.files == nil {
		return nil, nil, httpx.BadRequestKey("print.template.file_service_disabled")
	}
	data, meta, err := s.files.ReadBytes(ctx, fileID)
	if err != nil {
		return nil, nil, httpx.NotFoundKey("print.template.bg_file_not_found")
	}
	return data, meta, nil
}

// ListOptions 供业务页面下拉的启用模板精简只读选项（无需模板管理权限）。
func (s *Service) ListOptions(ctx context.Context, bizType string) ([]types.TemplateOption, error) {
	db := pgdb.DB(ctx).Model(&model.PrintTemplate{}).Where("status = 1")
	if bizType != "" {
		db = db.Where("biz_type = ?", bizType)
	}
	var rows []model.PrintTemplate
	if err := db.Order("is_default DESC, updated_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]types.TemplateOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, toOption(r))
	}
	return out, nil
}

// RenderData 批量拉取已权限校验、已脱敏的业务打印数据，并附带各单据的历史打印次数。
func (s *Service) RenderData(ctx context.Context, req types.RenderDataReq) (*types.RenderDataResp, error) {
	if len(req.IDs) == 0 {
		return nil, httpx.BadRequestKey("print.render.ids_required")
	}
	if len(req.IDs) > 200 {
		return nil, httpx.BadRequestKey("print.render.too_many_ids")
	}
	if s.reg == nil {
		return nil, httpx.NotFoundKey("print.render.provider_not_found")
	}
	provider, ok := s.reg.Get(req.BizType)
	if !ok {
		return nil, httpx.NotFoundKey("print.render.provider_not_found")
	}

	// 校验调用者是否具备该业务类型的查看权限
	meta := provider.Meta()
	if meta.RequiredPerm != "" {
		sc, ok := authz.FromCtx(ctx)
		if !ok || sc == nil || !sc.HasPerm(meta.RequiredPerm) {
			return nil, httpx.ForbiddenKey("print.render.no_permission")
		}
	}

	// 可选解析模板
	var tplOpt *types.TemplateOption
	if req.TemplateID != nil {
		var tpl model.PrintTemplate
		if err := pgdb.DB(ctx).Where("id = ? AND status = 1", *req.TemplateID).First(&tpl).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFoundKey("print.template.not_found")
			}
			return nil, err
		}
		if tpl.BizType != req.BizType {
			return nil, httpx.BadRequestKey("print.render.template_mismatch")
		}
		opt := toOption(tpl)
		tplOpt = &opt
	}

	rawItems, err := provider.LoadData(ctx, printapi.DataReq{
		IDs:    req.IDs,
		Params: req.Params,
	})
	if err != nil {
		return nil, err
	}

	// 查询历史打印统计
	bizIDs := make([]string, 0, len(rawItems))
	for _, it := range rawItems {
		bizIDs = append(bizIDs, it.BizID)
	}
	statsMap, err := s.QueryBizStats(ctx, req.BizType, bizIDs)
	if err != nil {
		return nil, err
	}

	// 注入通用系统变量（打印人、打印时间、打印次数）
	nowStr := time.Now().Format("2006-01-02 15:04:05")
	printerUser := ""
	if id, ok := auth.FromCtx(ctx); ok && id != nil {
		printerUser = id.Nickname
		if printerUser == "" {
			printerUser = id.Username
		}
	}

	items := make([]types.RenderDataItem, 0, len(rawItems))
	for _, it := range rawItems {
		st := statsMap[it.BizID]
		data := it.Data
		if data == nil {
			data = make(map[string]any)
		}
		data["_printTime"] = nowStr
		data["_printUser"] = printerUser
		data["_printCount"] = st.PrintCount + 1
		items = append(items, types.RenderDataItem{
			BizID:         it.BizID,
			BizNo:         it.BizNo,
			PrintCount:    st.PrintCount,
			LastPrintedAt: st.LastPrintedAt,
			LastPrintedBy: st.LastPrintedBy,
			Data:          data,
		})
	}

	return &types.RenderDataResp{
		BizType:  req.BizType,
		Template: tplOpt,
		Items:    items,
	}, nil
}

// QueryBizStats 批量查询单据打印次数与最近一次打印信息。
func (s *Service) QueryBizStats(ctx context.Context, bizType string, bizIDs []string) (map[string]types.BizPrintStat, error) {
	out := make(map[string]types.BizPrintStat)
	if len(bizIDs) == 0 {
		return out, nil
	}

	type aggRow struct {
		BizID      string `gorm:"column:biz_id"`
		PrintCount int64  `gorm:"column:print_count"`
	}
	var aggs []aggRow
	if err := pgdb.DB(ctx).Model(&model.PrintLog{}).
		Select("biz_id, COALESCE(SUM(copies), 0) AS print_count").
		Where("biz_type = ? AND biz_id IN ?", bizType, bizIDs).
		Group("biz_id").
		Scan(&aggs).Error; err != nil {
		return nil, err
	}
	for _, a := range aggs {
		out[a.BizID] = types.BizPrintStat{
			BizID:      a.BizID,
			PrintCount: a.PrintCount,
		}
	}

	// 查询每条记录最近一次打印
	var latest []model.PrintLog
	if err := pgdb.DB(ctx).Model(&model.PrintLog{}).
		Where("biz_type = ? AND biz_id IN ?", bizType, bizIDs).
		Order("printed_at DESC").
		Limit(len(bizIDs) * 2).
		Find(&latest).Error; err != nil {
		return nil, err
	}
	for _, l := range latest {
		st := out[l.BizID]
		if st.LastPrintedAt == nil {
			t := l.PrintedAt
			st.BizID = l.BizID
			st.LastPrintedAt = &t
			st.LastPrintedBy = l.OperatorName
			out[l.BizID] = st
		}
	}
	return out, nil
}

// RecordLogs 写入打印审计日志。
func (s *Service) RecordLogs(ctx context.Context, req types.RecordLogReq) error {
	var tpl model.PrintTemplate
	if err := pgdb.DB(ctx).Where("id = ?", req.TemplateID).First(&tpl).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("print.template.not_found")
		}
		return err
	}
	copies := req.Copies
	if copies <= 0 {
		copies = 1
	}
	mode := strings.TrimSpace(req.PrintMode)
	if mode != printapi.PrintModeBrowser && mode != printapi.PrintModeClient && mode != printapi.PrintModePDF {
		mode = printapi.PrintModeBrowser
	}
	var opID uuid.UUID
	var opName string
	if id, ok := auth.FromCtx(ctx); ok && id != nil {
		opID = id.UserID
		opName = id.Nickname
		if opName == "" {
			opName = id.Username
		}
	}

	now := time.Now()
	logs := make([]model.PrintLog, 0, len(req.Items))
	for _, item := range req.Items {
		uid, _ := uuid.NewV7()
		logs = append(logs, model.PrintLog{
			ID:              uid,
			TemplateID:      tpl.ID,
			TemplateName:    tpl.Name,
			TemplateVersion: tpl.Version,
			BizType:         req.BizType,
			BizID:           item.BizID,
			BizNo:           item.BizNo,
			Copies:          copies,
			PrintMode:       mode,
			PrinterName:     strings.TrimSpace(req.PrinterName),
			OperatorID:      opID,
			OperatorName:    opName,
			PrintedAt:       now,
		})
	}
	return pgdb.DB(ctx).Create(&logs).Error
}

func (s *Service) ListLogs(ctx context.Context, q types.LogQuery) (*httpx.PageResult[types.PrintLogView], error) {
	pq := httpx.PageQuery{Page: q.Page, PageSize: q.PageSize}
	offset, limit := pq.Normalize()

	db := pgdb.DB(ctx).Model(&model.PrintLog{})
	if q.BizType != "" {
		db = db.Where("biz_type = ?", q.BizType)
	}
	if q.BizID != "" {
		db = db.Where("biz_id = ?", q.BizID)
	}
	if kw := strings.TrimSpace(q.BizNo); kw != "" {
		db = db.Where("biz_no ILIKE ?", "%"+kw+"%")
	}
	if q.PrintMode != "" {
		db = db.Where("print_mode = ?", q.PrintMode)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	var rows []model.PrintLog
	if err := db.Order("printed_at DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}

	bizNames := s.bizNameMap()
	items := make([]types.PrintLogView, 0, len(rows))
	for _, r := range rows {
		items = append(items, types.PrintLogView{
			ID:              r.ID,
			TemplateID:      r.TemplateID,
			TemplateName:    r.TemplateName,
			TemplateVersion: r.TemplateVersion,
			BizType:         r.BizType,
			BizName:         bizNames[r.BizType],
			BizID:           r.BizID,
			BizNo:           r.BizNo,
			Copies:          r.Copies,
			PrintMode:       r.PrintMode,
			PrinterName:     r.PrinterName,
			OperatorID:      r.OperatorID,
			OperatorName:    r.OperatorName,
			PrintedAt:       r.PrintedAt,
		})
	}
	return &httpx.PageResult[types.PrintLogView]{
		List:  items,
		Total: total,
	}, nil
}

// ==================== 辅助函数 ====================

func (s *Service) validateTemplateType(t string) error {
	if t != printapi.TemplateTypeDoc && t != printapi.TemplateTypeOverlay && t != printapi.TemplateTypeLabel {
		return httpx.BadRequestKey("print.template.invalid_type")
	}
	return nil
}

func normalizePaper(tplType string, w, h decimal.Decimal) (decimal.Decimal, decimal.Decimal, error) {
	if w.IsZero() && h.IsZero() {
		switch tplType {
		case printapi.TemplateTypeLabel:
			return decimal.NewFromInt(60), decimal.NewFromInt(40), nil
		case printapi.TemplateTypeOverlay:
			return decimal.NewFromInt(241), decimal.NewFromInt(140), nil
		default:
			return decimal.NewFromInt(210), decimal.NewFromInt(297), nil
		}
	}
	if !w.IsPositive() || !h.IsPositive() {
		return decimal.Zero, decimal.Zero, httpx.BadRequestKey("print.template.invalid_paper")
	}
	return w.Round(2), h.Round(2), nil
}

func normalizeOrientation(v string) string {
	if v == "landscape" {
		return "landscape"
	}
	return "portrait"
}

func clampOpacity(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func normalizeJSON(raw json.RawMessage, fallback []byte) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		if fallback != nil {
			return json.RawMessage(fallback), nil
		}
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid([]byte(trimmed)) {
		return nil, errors.New("invalid json")
	}
	return json.RawMessage(trimmed), nil
}

func defaultSchemaJSON(tplType string, w, h decimal.Decimal) []byte {
	wf, _ := w.Float64()
	hf, _ := h.Float64()
	panel := map[string]any{
		"panels": []map[string]any{
			{
				"index":             0,
				"name":              1,
				"height":            hf,
				"width":             wf,
				"paperHeader":       0,
				"paperFooter":       hf * 2.8346,
				"printElements":     []any{},
				"paperNumberLeft":   wf*2.8346 - 40,
				"paperNumberTop":    hf*2.8346 - 20,
				"paperNumberContinue": true,
				"watermarkOptions":  map[string]any{"content": ""},
			},
		},
	}
	b, _ := json.Marshal(panel)
	return b
}

func toListItem(r model.PrintTemplate, bizName string) types.TemplateListItem {
	return types.TemplateListItem{
		ID:            r.ID,
		Code:          r.Code,
		Name:          r.Name,
		BizType:       r.BizType,
		BizName:       bizName,
		TemplateType:  r.TemplateType,
		Engine:        r.Engine,
		PaperWidthMM:  r.PaperWidthMM,
		PaperHeightMM: r.PaperHeightMM,
		Orientation:   r.Orientation,
		BgFileID:      r.BgFileID,
		OffsetXMM:     r.OffsetXMM,
		OffsetYMM:     r.OffsetYMM,
		IsDefault:     r.IsDefault,
		IsSystem:      r.IsSystem,
		Status:        r.Status,
		Version:       r.Version,
		Remark:        r.Remark,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func toDetail(r model.PrintTemplate, bizName string) *types.TemplateDetail {
	return &types.TemplateDetail{
		TemplateListItem: toListItem(r, bizName),
		BgOpacity:        r.BgOpacity,
		LabelConfig:      r.LabelConfig,
		SchemaJSON:       r.SchemaJSON,
	}
}

func toOption(r model.PrintTemplate) types.TemplateOption {
	return types.TemplateOption{
		ID:            r.ID,
		Code:          r.Code,
		Name:          r.Name,
		BizType:       r.BizType,
		TemplateType:  r.TemplateType,
		PaperWidthMM:  r.PaperWidthMM,
		PaperHeightMM: r.PaperHeightMM,
		Orientation:   r.Orientation,
		BgFileID:      r.BgFileID,
		BgOpacity:     r.BgOpacity,
		OffsetXMM:     r.OffsetXMM,
		OffsetYMM:     r.OffsetYMM,
		LabelConfig:   r.LabelConfig,
		SchemaJSON:    r.SchemaJSON,
		IsDefault:     r.IsDefault,
		Version:       r.Version,
	}
}
