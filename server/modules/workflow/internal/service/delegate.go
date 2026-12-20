package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DelegateQuery struct {
	httpx.PageQuery
	Status *int16
}

type SaveDelegateReq struct {
	DelegateeID uuid.UUID `json:"delegateeId" binding:"required"`
	BizType     string    `json:"bizType"`
	StartAt     time.Time `json:"startAt" binding:"required"`
	EndAt       time.Time `json:"endAt" binding:"required"`
	Status      *int16    `json:"status"`
	Remark      string    `json:"remark"`
}

// ListMyDelegates 分页查询当前用户的审批代理规则。
func (s *Service) ListMyDelegates(ctx context.Context, q DelegateQuery) (httpx.PageResult[model.WfDelegate], error) {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.PageResult[model.WfDelegate]{}, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	offset, limit := q.Normalize()

	db := pgdb.DB(ctx).Model(&model.WfDelegate{}).Where("delegator_id = ?", ident.UserID)
	if q.Status != nil {
		db = db.Where("status = ?", *q.Status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.WfDelegate]{}, err
	}
	var list []model.WfDelegate
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.WfDelegate]{}, err
	}
	if list == nil {
		list = []model.WfDelegate{}
	}
	return httpx.PageResult[model.WfDelegate]{List: list, Total: total}, nil
}

// CreateDelegate 新增审批代理规则。
func (s *Service) CreateDelegate(ctx context.Context, req SaveDelegateReq) (*model.WfDelegate, error) {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	if req.DelegateeID == ident.UserID {
		return nil, httpx.BadRequestKey("workflow.delegate_self")
	}
	if !req.EndAt.After(req.StartAt) {
		return nil, httpx.BadRequestKey("workflow.delegate_invalid_time")
	}
	bizType := strings.TrimSpace(req.BizType)
	if bizType != "" && !s.validateBizType(bizType) {
		return nil, httpx.BadRequestKey("workflow.invalid_biz_type", bizType)
	}
	delegatee, err := s.org.FindUserByID(ctx, req.DelegateeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.target_user_not_found")
		}
		return nil, err
	}

	delegatorName := strings.TrimSpace(ident.Nickname)
	if delegatorName == "" {
		delegatorName = ident.Username
	}
	status := int16(1)
	if req.Status != nil && (*req.Status == 0 || *req.Status == 1) {
		status = *req.Status
	}

	item := &model.WfDelegate{
		DelegatorID:   ident.UserID,
		DelegatorName: delegatorName,
		DelegateeID:   delegatee.ID,
		DelegateeName: delegatee.DisplayName(),
		BizType:       bizType,
		StartAt:       req.StartAt,
		EndAt:         req.EndAt,
		Status:        status,
		Remark:        strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(item).Error; err != nil {
		return nil, err
	}
	return item, nil
}

// UpdateDelegate 修改审批代理规则。
func (s *Service) UpdateDelegate(ctx context.Context, id uuid.UUID, req SaveDelegateReq) (*model.WfDelegate, error) {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	var existing model.WfDelegate
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.delegate_not_found")
		}
		return nil, err
	}
	if existing.DelegatorID != ident.UserID && !ident.IsAdmin {
		return nil, httpx.ForbiddenKey("workflow.delegate_forbidden")
	}
	if req.DelegateeID == existing.DelegatorID {
		return nil, httpx.BadRequestKey("workflow.delegate_self")
	}
	if !req.EndAt.After(req.StartAt) {
		return nil, httpx.BadRequestKey("workflow.delegate_invalid_time")
	}
	bizType := strings.TrimSpace(req.BizType)
	if bizType != "" && !s.validateBizType(bizType) {
		return nil, httpx.BadRequestKey("workflow.invalid_biz_type", bizType)
	}
	delegatee, err := s.org.FindUserByID(ctx, req.DelegateeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.target_user_not_found")
		}
		return nil, err
	}
	status := existing.Status
	if req.Status != nil && (*req.Status == 0 || *req.Status == 1) {
		status = *req.Status
	}

	updates := map[string]any{
		"delegatee_id":   delegatee.ID,
		"delegatee_name": delegatee.DisplayName(),
		"biz_type":       bizType,
		"start_at":       req.StartAt,
		"end_at":         req.EndAt,
		"status":         status,
		"remark":         strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Model(&model.WfDelegate{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	var out model.WfDelegate
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&out).Error; err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteDelegate 删除审批代理规则。
func (s *Service) DeleteDelegate(ctx context.Context, id uuid.UUID) error {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	var existing model.WfDelegate
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.delegate_not_found")
		}
		return err
	}
	if existing.DelegatorID != ident.UserID && !ident.IsAdmin {
		return httpx.ForbiddenKey("workflow.delegate_forbidden")
	}
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&model.WfDelegate{}).Error
}

// resolveActiveDelegate 查询某审批人在当前时刻、指定业务类型下生效的代理规则（指定 bizType 优先于全局代理）。
func (s *Service) resolveActiveDelegate(ctx context.Context, delegatorID uuid.UUID, bizType string, now time.Time) (*model.WfDelegate, error) {
	var d model.WfDelegate
	err := pgdb.DB(ctx).
		Where("delegator_id = ? AND status = 1 AND start_at <= ? AND end_at >= ? AND (biz_type = ? OR biz_type = '')",
			delegatorID, now, now, bizType).
		Order("CASE WHEN biz_type = '' THEN 1 ELSE 0 END ASC, created_at DESC").
		First(&d).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}
