package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"gorm.io/gorm"
)

const (
	PeriodOpen   = "open"
	PeriodClosed = "closed"
)

// InitPeriodsReq 批量初始化年度会计期间入参。
type InitPeriodsReq struct {
	Year int16 `json:"year"`
}

// PeriodActionReq 关账/反关账入参。
type PeriodActionReq struct {
	Domain string `json:"domain"` // inv | fin
	Remark string `json:"remark"`
}

// ListPeriods 按年份查询会计期间。
func (s *Service) ListPeriods(ctx context.Context, year int) ([]model.BillPeriod, error) {
	q := pgdb.DB(ctx).Model(&model.BillPeriod{}).Order("year DESC, month ASC")
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	var rows []model.BillPeriod
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// InitYearPeriods 初始化指定年份的 1~12 月会计期间（幂等，已存在跳过）。
func (s *Service) InitYearPeriods(ctx context.Context, year int16) ([]model.BillPeriod, error) {
	if year < 2000 || year > 2100 {
		return nil, httpx.BadRequest("年份必须在 2000~2100 之间")
	}
	db := pgdb.DB(ctx)

	for m := int16(1); m <= 12; m++ {
		var existing model.BillPeriod
		err := db.Where("year = ? AND month = ?", year, m).First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		p := model.BillPeriod{
			ID:        pgdb.NewID(),
			Year:      year,
			Month:     m,
			InvStatus: PeriodOpen,
			FinStatus: PeriodOpen,
			Version:   1,
		}
		if id, ok := auth.FromCtx(ctx); ok {
			u := id.UserID
			p.CreatedBy = &u
			p.UpdatedBy = &u
		}
		if err := db.Create(&p).Error; err != nil {
			return nil, err
		}
	}
	return s.ListPeriods(ctx, int(year))
}

// AssertPeriodOpen 校验指定业务日期所属期间是否处于开放状态。
// 若租户尚未初始化对应期间，默认放行（开放）；若存在且已关账则拒绝。
func (s *Service) AssertPeriodOpen(ctx context.Context, domain string, billDate time.Time) error {
	if domain == "" {
		return nil
	}
	if domain != api.PeriodDomainInv && domain != api.PeriodDomainFin {
		return httpx.BadRequest("未知期间域: " + domain)
	}
	year := int16(billDate.Year())
	month := int16(billDate.Month())

	var p model.BillPeriod
	err := pgdb.DB(ctx).Where("year = ? AND month = ?", year, month).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if domain == api.PeriodDomainInv && p.InvStatus == PeriodClosed {
		return httpx.BadRequest(fmt.Sprintf("库存会计期间 %04d-%02d 已关账，禁止操作", year, month))
	}
	if domain == api.PeriodDomainFin && p.FinStatus == PeriodClosed {
		return httpx.BadRequest(fmt.Sprintf("财务会计期间 %04d-%02d 已关账，禁止操作", year, month))
	}
	return nil
}

// ClosePeriod 对指定期间执行库存或财务关账（校验前置期间均已关账）。
func (s *Service) ClosePeriod(ctx context.Context, periodID string, req PeriodActionReq) (*model.BillPeriod, error) {
	if req.Domain != api.PeriodDomainInv && req.Domain != api.PeriodDomainFin {
		return nil, httpx.BadRequest("domain 仅支持 inv 或 fin")
	}
	db := pgdb.DB(ctx)
	var p model.BillPeriod
	if err := db.Where("id = ?", periodID).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("会计期间不存在")
		}
		return nil, err
	}

	statusCol := "inv_status"
	if req.Domain == api.PeriodDomainFin {
		statusCol = "fin_status"
		if p.FinStatus == PeriodClosed {
			return &p, nil
		}
	} else if p.InvStatus == PeriodClosed {
		return &p, nil
	}

	// 检查更早期间是否仍有未关账
	var openEarlier int64
	if err := db.Model(&model.BillPeriod{}).
		Where("(year < ? OR (year = ? AND month < ?)) AND "+statusCol+" <> ?", p.Year, p.Year, p.Month, PeriodClosed).
		Count(&openEarlier).Error; err != nil {
		return nil, err
	}
	if openEarlier > 0 {
		return nil, httpx.BadRequest("存在更早的未关账期间，请按时间顺序逐期关账")
	}

	// 关账前强制执行不变式对账，存在差异时禁止关账（对齐 docs/45 §2）
	if rep, err := s.RunReconcile(ctx, ReconcileTriggerPeriodClose); err != nil {
		return nil, err
	} else if rep.DiffCount > 0 || rep.Status != ReconcileStatusPassed {
		return nil, httpx.BadRequest(fmt.Sprintf("关账前对账发现 %d 项数据差异（批次 %s），请修复后再关账", rep.DiffCount, rep.RunNo))
	}

	now := time.Now()
	updates := map[string]any{
		statusCol: PeriodClosed,
		"version": p.Version + 1,
	}
	if req.Remark != "" {
		updates["remark"] = req.Remark
	}
	if id, ok := auth.FromCtx(ctx); ok {
		u := id.UserID
		updates["updated_by"] = u
		if req.Domain == api.PeriodDomainInv {
			updates["inv_closed_at"] = now
			updates["inv_closed_by"] = u
		} else {
			updates["fin_closed_at"] = now
			updates["fin_closed_by"] = u
		}
	} else {
		if req.Domain == api.PeriodDomainInv {
			updates["inv_closed_at"] = now
		} else {
			updates["fin_closed_at"] = now
		}
	}

	if err := db.Model(&model.BillPeriod{}).Where("id = ?", p.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := db.Where("id = ?", p.ID).First(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// ReopenPeriod 对指定期间执行反关账（要求后续期间均未关账）。
func (s *Service) ReopenPeriod(ctx context.Context, periodID string, req PeriodActionReq) (*model.BillPeriod, error) {
	if req.Domain != api.PeriodDomainInv && req.Domain != api.PeriodDomainFin {
		return nil, httpx.BadRequest("domain 仅支持 inv 或 fin")
	}
	db := pgdb.DB(ctx)
	var p model.BillPeriod
	if err := db.Where("id = ?", periodID).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("会计期间不存在")
		}
		return nil, err
	}

	statusCol := "inv_status"
	if req.Domain == api.PeriodDomainFin {
		statusCol = "fin_status"
		if p.FinStatus == PeriodOpen {
			return &p, nil
		}
	} else if p.InvStatus == PeriodOpen {
		return &p, nil
	}

	// 检查更晚期间是否已关账
	var closedLater int64
	if err := db.Model(&model.BillPeriod{}).
		Where("(year > ? OR (year = ? AND month > ?)) AND "+statusCol+" = ?", p.Year, p.Year, p.Month, PeriodClosed).
		Count(&closedLater).Error; err != nil {
		return nil, err
	}
	if closedLater > 0 {
		return nil, httpx.BadRequest("存在后续已关账期间，请先逆序反关账后续期间")
	}

	updates := map[string]any{
		statusCol: PeriodOpen,
		"version": p.Version + 1,
	}
	if req.Remark != "" {
		updates["remark"] = req.Remark
	}
	if req.Domain == api.PeriodDomainInv {
		updates["inv_closed_at"] = nil
		updates["inv_closed_by"] = nil
	} else {
		updates["fin_closed_at"] = nil
		updates["fin_closed_by"] = nil
	}
	if id, ok := auth.FromCtx(ctx); ok {
		updates["updated_by"] = id.UserID
	}

	if err := db.Model(&model.BillPeriod{}).Where("id = ?", p.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := db.Where("id = ?", p.ID).First(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}
