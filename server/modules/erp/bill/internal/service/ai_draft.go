package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/bill/internal/types"
	"base-admin/modules/erp/bill/model"
	mcpapi "base-admin/modules/mcp/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RegisterAIDraft 登记一条由 AI/MCP 工具生成的业务草稿至 AI 草稿箱（幂等按 billType+billID 更新）。
func (s *Service) RegisterAIDraft(ctx context.Context, in api.AIDraftInput) error {
	if strings.TrimSpace(in.BillType) == "" || in.BillID == uuid.Nil {
		return httpx.BadRequest("billType 与 billId 不能为空")
	}
	tokenName := in.TokenName
	if tokenName == "" {
		tokenName = mcpapi.TokenName(ctx)
	}
	db := pgdb.DB(ctx)
	var existing model.BillAIDraft
	err := db.Where("bill_type = ? AND bill_id = ?", in.BillType, in.BillID).First(&existing).Error
	if err == nil {
		return db.Model(&existing).Updates(map[string]any{
			"bill_no":        in.BillNo,
			"title":          in.Title,
			"tool_name":      in.ToolName,
			"token_name":     tokenName,
			"prompt_summary": in.PromptSummary,
			"confirm_url":    in.ConfirmURL,
			"status":         model.AIDraftPending,
		}).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	rec := model.BillAIDraft{
		BaseModel:     pgdb.BaseModel{ID: pgdb.NewID()},
		BillType:      in.BillType,
		BillID:        in.BillID,
		BillNo:        in.BillNo,
		Title:         in.Title,
		ToolName:      in.ToolName,
		TokenName:     tokenName,
		PromptSummary: in.PromptSummary,
		ConfirmURL:    in.ConfirmURL,
		Status:        model.AIDraftPending,
	}
	if id, ok := auth.FromCtx(ctx); ok {
		u := id.UserID
		rec.CreatedBy = &u
		rec.UpdatedBy = &u
	}
	return db.Create(&rec).Error
}

// IsAIDraftConfirmed 检查指定 MCP 草稿单据是否已由人工确认（未登记或已确认返回 true，待确认/已作废返回 false）。
func (s *Service) IsAIDraftConfirmed(ctx context.Context, billType string, billID uuid.UUID) (bool, error) {
	var rec model.BillAIDraft
	err := pgdb.DB(ctx).Where("bill_type = ? AND bill_id = ?", billType, billID).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return rec.Status == model.AIDraftConfirmed && rec.ConfirmedBy != nil, nil
}

// isAIDraftOwnedByCaller 判断当前调用者是否有权操作该草稿：
// 管理员/AllData 一律放行；否则要求草稿 created_by 等于当前用户。
func isAIDraftOwnedByCaller(ctx context.Context, rec *model.BillAIDraft) bool {
	if sc, ok := authz.FromCtx(ctx); ok && (sc.IsAdmin || sc.AllData) {
		return true
	}
	if rec.CreatedBy != nil {
		if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
			return *rec.CreatedBy == id.UserID
		}
		if sc, ok := authz.FromCtx(ctx); ok && sc.UserID != uuid.Nil {
			return *rec.CreatedBy == sc.UserID
		}
	}
	return false
}

// AIDraftOwnerFilter 按当前登录用户收敛 AI 草稿归属范围，确保普通用户仅能看到本人生成的草稿。
// 管理员或拥有全部数据权限（AllData）的用户不受限，可查看租户内全部草稿。
func AIDraftOwnerFilter(ctx context.Context, q *gorm.DB) *gorm.DB {
	if sc, ok := authz.FromCtx(ctx); ok {
		if sc.IsAdmin || sc.AllData {
			return q
		}
		return q.Where("created_by = ?", sc.UserID)
	}
	// 降级：无数据权限上下文时，若存在认证身份仍按本人过滤，避免越权。
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		return q.Where("created_by = ?", id.UserID)
	}
	return q.Where("1 = 0")
}

// ListAIDrafts 分页查询 AI 草稿箱（普通用户仅可见本人创建的草稿，管理员/AllData 可见全部）。
func (s *Service) ListAIDrafts(ctx context.Context, status, billType, keyword string, page, pageSize int) ([]types.AIDraftListItem, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.BillAIDraft{})
	q = AIDraftOwnerFilter(ctx, q)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if billType != "" {
		q = q.Where("bill_type = ?", billType)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(bill_no ILIKE ? OR title ILIKE ? OR prompt_summary ILIKE ?)", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.BillAIDraft
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]types.AIDraftListItem, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		out = append(out, types.AIDraftListItem{
			ID:            r.ID,
			BillType:      r.BillType,
			BillID:        r.BillID,
			BillNo:        r.BillNo,
			Title:         r.Title,
			ToolName:      r.ToolName,
			TokenName:     r.TokenName,
			PromptSummary: r.PromptSummary,
			ConfirmURL:    r.ConfirmURL,
			Status:        r.Status,
			ConfirmedBy:   r.ConfirmedBy,
			ConfirmedAt:   r.ConfirmedAt,
			VoidedBy:      r.VoidedBy,
			VoidedAt:      r.VoidedAt,
			Remark:        r.Remark,
			CreatedAt:     r.CreatedAt,
		})
	}
	return out, total, nil
}

// ConfirmAIDraft 人工确认 AI 草稿（严禁 MCP 身份调用，写入 confirmed_by/confirmed_at 与单据动作日志）。
func (s *Service) ConfirmAIDraft(ctx context.Context, idStr, remark string) (*model.BillAIDraft, error) {
	if mcpapi.IsMCP(ctx) {
		return nil, httpx.Forbidden("MCP/AI 身份禁止自我确认草稿，必须由人工在 Web 端确认")
	}
	id, err := uuid.Parse(idStr)
	if err != nil {
		return nil, httpx.BadRequest("无效的 AI 草稿 ID")
	}
	db := pgdb.DB(ctx)
	var rec model.BillAIDraft
	if err := db.Where("id = ?", id).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("AI 草稿记录不存在")
		}
		return nil, err
	}
	// 普通用户仅可确认/作废本人生成的草稿；管理员/AllData 不受限。
	if !isAIDraftOwnedByCaller(ctx, &rec) {
		return nil, httpx.Forbidden("无权操作他人创建的 AI 草稿")
	}
	if rec.Status != model.AIDraftPending {
		return nil, httpx.BadRequest("仅待确认状态的 AI 草稿可执行确认操作")
	}
	now := time.Now()
	var uid uuid.UUID
	if me, ok := auth.FromCtx(ctx); ok {
		uid = me.UserID
	}
	updates := map[string]any{
		"status":       model.AIDraftConfirmed,
		"confirmed_at": now,
		"remark":       remark,
	}
	if uid != uuid.Nil {
		updates["confirmed_by"] = uid
		updates["updated_by"] = uid
	}
	if err := db.Model(&rec).Updates(updates).Error; err != nil {
		return nil, err
	}
	_ = s.LogAction(ctx, api.DocLogInput{
		BillType:      rec.BillType,
		BillID:        rec.BillID,
		BillNo:        rec.BillNo,
		Action:        docstate.ActionConfirmAI,
		FromStatus:    docstate.Draft,
		ToStatus:      docstate.Draft,
		SourceChannel: docstate.ChannelManual,
		Comment:       remark,
	})
	_ = db.Where("id = ?", id).First(&rec).Error
	return &rec, nil
}

// VoidAIDraft 人工在 AI 草稿箱中作废/丢弃一条 AI 草稿。
func (s *Service) VoidAIDraft(ctx context.Context, idStr, remark string) (*model.BillAIDraft, error) {
	if mcpapi.IsMCP(ctx) {
		return nil, httpx.Forbidden("MCP/AI 身份禁止作废草稿")
	}
	id, err := uuid.Parse(idStr)
	if err != nil {
		return nil, httpx.BadRequest("无效的 AI 草稿 ID")
	}
	db := pgdb.DB(ctx)
	var rec model.BillAIDraft
	if err := db.Where("id = ?", id).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("AI 草稿记录不存在")
		}
		return nil, err
	}
	// 普通用户仅可确认/作废本人生成的草稿；管理员/AllData 不受限。
	if !isAIDraftOwnedByCaller(ctx, &rec) {
		return nil, httpx.Forbidden("无权操作他人创建的 AI 草稿")
	}
	if rec.Status != model.AIDraftPending {
		return nil, httpx.BadRequest("仅待确认状态的 AI 草稿可执行作废操作")
	}
	now := time.Now()
	var uid uuid.UUID
	if me, ok := auth.FromCtx(ctx); ok {
		uid = me.UserID
	}
	updates := map[string]any{
		"status":    model.AIDraftVoided,
		"voided_at": now,
		"remark":    remark,
	}
	if uid != uuid.Nil {
		updates["voided_by"] = uid
		updates["updated_by"] = uid
	}
	if err := db.Model(&rec).Updates(updates).Error; err != nil {
		return nil, err
	}
	_ = s.LogAction(ctx, api.DocLogInput{
		BillType:      rec.BillType,
		BillID:        rec.BillID,
		BillNo:        rec.BillNo,
		Action:        docstate.ActionVoid,
		FromStatus:    docstate.Draft,
		ToStatus:      docstate.Voided,
		SourceChannel: docstate.ChannelManual,
		Comment:       remark,
	})
	_ = db.Where("id = ?", id).First(&rec).Error
	return &rec, nil
}
