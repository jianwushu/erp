package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 销售计划（sal_forecast）：按周期编制 MTS 预测与备货计划
// ============================================================================

type ForecastFilter struct {
	BillNo     string
	PeriodType string
	DocStatus  string
	Page       int
	PageSize   int
}

type ForecastItemReq struct {
	CustomerID         *uuid.UUID      `json:"customerId"`
	ItemID             uuid.UUID       `json:"itemId"`
	UnitID             uuid.UUID       `json:"unitId"`
	Qty                decimal.Decimal `json:"qty"`
	TargetPrice        decimal.Decimal `json:"targetPrice"`
	TaxRate            decimal.Decimal `json:"taxRate"`
	TargetPriceWithTax decimal.Decimal `json:"targetPriceWithTax"`
	ExpectedDate       *time.Time      `json:"expectedDate"`
	Remark             string          `json:"remark"`
}

type SaveForecastReq struct {
	BillDate     time.Time         `json:"billDate"`
	Title        string            `json:"title"`
	PeriodType   string            `json:"periodType"`
	PeriodStart  time.Time         `json:"periodStart"`
	PeriodEnd    time.Time         `json:"periodEnd"`
	CustomerID   *uuid.UUID        `json:"customerId"`
	OwnerID      *uuid.UUID        `json:"ownerId"`
	DeptID       *uuid.UUID        `json:"deptId"`
	CurrencyCode string            `json:"currencyCode"`
	ExchangeRate decimal.Decimal   `json:"exchangeRate"`
	TaxIncluded  bool              `json:"taxIncluded"`
	Remark       string            `json:"remark"`
	Items        []ForecastItemReq `json:"items"`
}

type ForecastItemDTO struct {
	ID                 uuid.UUID        `json:"id"`
	ForecastID         uuid.UUID        `json:"forecastId"`
	LineNo             int              `json:"lineNo"`
	CustomerID         *uuid.UUID       `json:"customerId,omitempty"`
	ItemID             uuid.UUID        `json:"itemId"`
	ItemCode           string           `json:"itemCode,omitempty"`
	ItemName           string           `json:"itemName,omitempty"`
	Spec               string           `json:"spec,omitempty"`
	UnitID             uuid.UUID        `json:"unitId"`
	UnitName           string           `json:"unitName,omitempty"`
	Qty                decimal.Decimal  `json:"qty"`
	BaseQty            decimal.Decimal  `json:"baseQty"`
	ConsumedQty        decimal.Decimal  `json:"consumedQty"`
	RemainingQty       decimal.Decimal  `json:"remainingQty"`
	PlannedQty         decimal.Decimal  `json:"plannedQty"`
	LinkedQty          decimal.Decimal  `json:"linkedQty"`
	ExecutedQty        decimal.Decimal  `json:"executedQty"`
	TargetPrice        *decimal.Decimal `json:"targetPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate            decimal.Decimal  `json:"taxRate"`
	TargetPriceWithTax *decimal.Decimal `json:"targetPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstAmount          *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstTaxAmount       *decimal.Decimal `json:"estTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstAmountWithTax   *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ExpectedDate       *time.Time       `json:"expectedDate,omitempty"`
	Closed             bool             `json:"closed"`
	Remark             string           `json:"remark"`
}

type ForecastDTO struct {
	ID                 uuid.UUID         `json:"id"`
	BillNo             string            `json:"billNo"`
	BillDate           time.Time         `json:"billDate"`
	Title              string            `json:"title"`
	PeriodType         string            `json:"periodType"`
	PeriodStart        time.Time         `json:"periodStart"`
	PeriodEnd          time.Time         `json:"periodEnd"`
	CustomerID         *uuid.UUID        `json:"customerId,omitempty"`
	CustomerName       string            `json:"customerName,omitempty"`
	OwnerID            *uuid.UUID        `json:"ownerId,omitempty"`
	DeptID             *uuid.UUID        `json:"deptId,omitempty"`
	CurrencyCode       string            `json:"currencyCode"`
	ExchangeRate       decimal.Decimal   `json:"exchangeRate"`
	TaxIncluded        bool              `json:"taxIncluded"`
	DocStatus          string            `json:"docStatus"`
	ExecStatus         string            `json:"execStatus"`
	Closed             bool              `json:"closed"`
	TotalQty           decimal.Decimal   `json:"totalQty"`
	TotalAmount        *decimal.Decimal  `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal  `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal  `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Remark             string            `json:"remark"`
	Version            int               `json:"version"`
	ApprovedBy         *uuid.UUID        `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time        `json:"approvedAt,omitempty"`
	CreatedAt          time.Time         `json:"createdAt"`
	Items              []ForecastItemDTO `json:"items,omitempty"`
}

func (s *Service) ListForecasts(ctx context.Context, f ForecastFilter) ([]ForecastDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.SalForecast{})
	if kw := strings.TrimSpace(f.BillNo); kw != "" {
		q = q.Where("bill_no ILIKE ? OR title ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if pt := strings.TrimSpace(f.PeriodType); pt != "" {
		q = q.Where("period_type = ?", pt)
	}
	if st := strings.TrimSpace(f.DocStatus); st != "" {
		q = q.Where("doc_status = ?", st)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalForecast
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]ForecastDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toForecastDTO(ctx, &r, false)
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetForecast(ctx context.Context, id uuid.UUID) (*ForecastDTO, error) {
	var row model.SalForecast
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售计划不存在")
		}
		return nil, err
	}
	dto := s.toForecastDTO(ctx, &row, true)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

func (s *Service) CreateForecast(ctx context.Context, req SaveForecastReq) (*ForecastDTO, error) {
	if err := validateForecastReq(req); err != nil {
		return nil, err
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.SalForecast, "SFC")
		if err != nil {
			return err
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		pt := strings.TrimSpace(req.PeriodType)
		if pt == "" {
			pt = "month"
		}
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = time.Now().Truncate(24 * time.Hour)
		}
		hdr := model.SalForecast{
			BillNo:        billNo,
			BillDate:      billDate,
			Title:         strings.TrimSpace(req.Title),
			PeriodType:    pt,
			PeriodStart:   req.PeriodStart.Truncate(24 * time.Hour),
			PeriodEnd:     req.PeriodEnd.Truncate(24 * time.Hour),
			CustomerID:    req.CustomerID,
			OwnerID:       req.OwnerID,
			DeptID:        req.DeptID,
			CurrencyCode:  cur,
			ExchangeRate:  rate,
			TaxIncluded:   req.TaxIncluded,
			DocStatus:     docstate.Draft,
			ExecStatus:    docstate.ExecNone,
			SourceChannel: docstate.ChannelManual,
			Remark:        strings.TrimSpace(req.Remark),
		}
		if hdr.OwnerID == nil {
			hdr.OwnerID = currentUserID(txCtx)
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items, totals, err := s.buildForecastItems(txCtx, hdr.ID, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
		}).Error; err != nil {
			return err
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetForecast(ctx, createdID)
}

func (s *Service) UpdateForecast(ctx context.Context, id uuid.UUID, req SaveForecastReq) (*ForecastDTO, error) {
	if err := validateForecastReq(req); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalForecast
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售计划不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的销售计划允许编辑")
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		if err := pgdb.DB(txCtx).Where("forecast_id = ?", id).Delete(&model.SalForecastItem{}).Error; err != nil {
			return err
		}
		items, totals, err := s.buildForecastItems(txCtx, id, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"bill_date":             req.BillDate,
			"title":                 strings.TrimSpace(req.Title),
			"period_type":           req.PeriodType,
			"period_start":          req.PeriodStart.Truncate(24 * time.Hour),
			"period_end":            req.PeriodEnd.Truncate(24 * time.Hour),
			"customer_id":           req.CustomerID,
			"owner_id":              req.OwnerID,
			"dept_id":               req.DeptID,
			"currency_code":         cur,
			"exchange_rate":         rate,
			"tax_included":          req.TaxIncluded,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"remark":                strings.TrimSpace(req.Remark),
			"version":               hdr.Version + 1,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetForecast(ctx, id)
}

func (s *Service) DeleteForecast(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalForecast
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售计划不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("已审核销售计划不可删除")
		}
		if err := pgdb.DB(txCtx).Where("forecast_id = ?", id).Delete(&model.SalForecastItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

func (s *Service) AuditForecast(ctx context.Context, id uuid.UUID) (*ForecastDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalForecast
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售计划不存在")
			}
			return err
		}
		if hdr.DocStatus == docstate.Approved {
			return httpx.BadRequest("该销售计划已审核")
		}
		now := time.Now()
		return pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"doc_status":  docstate.Approved,
			"approved_by": currentUserID(txCtx),
			"approved_at": &now,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetForecast(ctx, id)
}

func (s *Service) UnauditForecast(ctx context.Context, id uuid.UUID) (*ForecastDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalForecast
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售计划不存在")
			}
			return err
		}
		if hdr.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核销售计划允许反审核")
		}
		if s.bill != nil {
			if has, err := s.bill.HasActiveDownstream(txCtx, billtype.SalForecast, id); err != nil {
				return err
			} else if has {
				return httpx.BadRequest("该销售计划已下推下游单据，不可反审核")
			}
		}
		return pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetForecast(ctx, id)
}

func (s *Service) CloseForecast(ctx context.Context, id uuid.UUID, reason string) (*ForecastDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalForecast
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			return err
		}
		now := time.Now()
		return pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"closed":       true,
			"closed_by":    currentUserID(txCtx),
			"closed_at":    &now,
			"close_reason": strings.TrimSpace(reason),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetForecast(ctx, id)
}

func (s *Service) buildForecastItems(ctx context.Context, hdrID uuid.UUID, taxIncluded bool, rate decimal.Decimal, reqs []ForecastItemReq) ([]model.SalForecastItem, oppTotals, error) {
	items := make([]model.SalForecastItem, 0, len(reqs))
	lineResults := make([]pricing.LineResult, 0, len(reqs))
	totalQty := decimal.Zero
	for i, it := range reqs {
		baseQty, err := s.convertBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, oppTotals{}, err
		}
		lr := calcPricingLine(it.Qty, it.TargetPrice, it.TargetPriceWithTax, it.TaxRate, decimal.Zero, taxIncluded, rate)
		lineResults = append(lineResults, lr)
		totalQty = totalQty.Add(it.Qty)
		items = append(items, model.SalForecastItem{
			ForecastID:         hdrID,
			LineNo:             i + 1,
			CustomerID:         it.CustomerID,
			ItemID:             it.ItemID,
			UnitID:             it.UnitID,
			Qty:                it.Qty,
			BaseQty:            baseQty,
			TargetPrice:        lr.Price,
			TaxRate:            it.TaxRate,
			TargetPriceWithTax: lr.PriceWithTax,
			EstAmount:          lr.Amount,
			EstTaxAmount:       lr.TaxAmount,
			EstAmountWithTax:   lr.AmountWithTax,
			ExpectedDate:       it.ExpectedDate,
			Remark:             strings.TrimSpace(it.Remark),
		})
	}
	return items, oppTotals{TotalQty: totalQty, DocResult: sumPricingLines(lineResults)}, nil
}

func validateForecastReq(req SaveForecastReq) error {
	if req.PeriodStart.IsZero() || req.PeriodEnd.IsZero() {
		return httpx.BadRequest("计划起止日期不能为空")
	}
	if req.PeriodEnd.Before(req.PeriodStart) {
		return httpx.BadRequest("计划结束日期不能早于开始日期")
	}
	if len(req.Items) == 0 {
		return httpx.BadRequest("销售计划至少需要一条产品预测明细")
	}
	for i, it := range req.Items {
		if it.ItemID == uuid.Nil || !it.Qty.IsPositive() {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行物料与数量不能为空")
		}
	}
	return nil
}

func (s *Service) toForecastDTO(ctx context.Context, hdr *model.SalForecast, withItems bool) ForecastDTO {
	dto := ForecastDTO{
		ID:                 hdr.ID,
		BillNo:             hdr.BillNo,
		BillDate:           hdr.BillDate,
		Title:              hdr.Title,
		PeriodType:         hdr.PeriodType,
		PeriodStart:        hdr.PeriodStart,
		PeriodEnd:          hdr.PeriodEnd,
		CustomerID:         hdr.CustomerID,
		OwnerID:            hdr.OwnerID,
		DeptID:             hdr.DeptID,
		CurrencyCode:       hdr.CurrencyCode,
		ExchangeRate:       hdr.ExchangeRate,
		TaxIncluded:        hdr.TaxIncluded,
		DocStatus:          hdr.DocStatus,
		ExecStatus:         hdr.ExecStatus,
		Closed:             hdr.Closed,
		TotalQty:           hdr.TotalQty,
		TotalAmount:        decPtr(hdr.TotalAmount),
		TotalTaxAmount:     decPtr(hdr.TotalTaxAmount),
		TotalAmountWithTax: decPtr(hdr.TotalAmountWithTax),
		Remark:             hdr.Remark,
		Version:            hdr.Version,
		ApprovedBy:         hdr.ApprovedBy,
		ApprovedAt:         hdr.ApprovedAt,
		CreatedAt:          hdr.CreatedAt,
	}
	if s.mdm != nil && hdr.CustomerID != nil && *hdr.CustomerID != uuid.Nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, *hdr.CustomerID); err == nil && c != nil {
			dto.CustomerName = c.Name
		}
	}
	if withItems && len(hdr.Items) > 0 {
		ids := make([]uuid.UUID, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			ids = append(ids, it.ItemID)
		}
		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil {
			itemMap, _ = s.mdm.GetItems(ctx, ids)
		}
		dto.Items = make([]ForecastItemDTO, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			rem := it.Qty.Sub(it.ConsumedQty)
			if rem.IsNegative() {
				rem = decimal.Zero
			}
			line := ForecastItemDTO{
				ID:                 it.ID,
				ForecastID:         it.ForecastID,
				LineNo:             it.LineNo,
				CustomerID:         it.CustomerID,
				ItemID:             it.ItemID,
				UnitID:             it.UnitID,
				Qty:                it.Qty,
				BaseQty:            it.BaseQty,
				ConsumedQty:        it.ConsumedQty,
				RemainingQty:       rem,
				PlannedQty:         it.PlannedQty,
				LinkedQty:          it.LinkedQty,
				ExecutedQty:        it.ExecutedQty,
				TargetPrice:        decPtr(it.TargetPrice),
				TaxRate:            it.TaxRate,
				TargetPriceWithTax: decPtr(it.TargetPriceWithTax),
				EstAmount:          decPtr(it.EstAmount),
				EstTaxAmount:       decPtr(it.EstTaxAmount),
				EstAmountWithTax:   decPtr(it.EstAmountWithTax),
				ExpectedDate:       it.ExpectedDate,
				Closed:             it.Closed,
				Remark:             it.Remark,
			}
			if info, ok := itemMap[it.ItemID]; ok {
				line.ItemCode = info.ItemCode
				line.ItemName = info.ItemName
				line.Spec = info.Spec
				line.UnitName = info.BaseUnitName
			}
			dto.Items = append(dto.Items, line)
		}
	}
	return dto
}

// forecastSourceProvider 实现 billapi.SourceProvider。
type forecastSourceProvider struct{}

func (p *forecastSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	var lines []model.SalForecastItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{SrcID: l.ForecastID, LineID: l.ID, LineNo: l.LineNo, Qty: l.Qty, Closed: l.Closed}
	}
	return out, nil
}

func (p *forecastSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	hdrIDs := make(map[uuid.UUID]struct{})
	for _, wb := range items {
		if err := pgdb.DB(txCtx).Model(&model.SalForecastItem{}).Where("id = ?", wb.SrcLineID).Updates(map[string]any{
			"linked_qty":   wb.LinkedQty,
			"executed_qty": wb.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		hdrIDs[wb.SrcID] = struct{}{}
	}
	for hid := range hdrIDs {
		var lines []model.SalForecastItem
		if err := pgdb.DB(txCtx).Where("forecast_id = ?", hid).Find(&lines).Error; err != nil {
			return err
		}
		qtys := make([]decimal.Decimal, len(lines))
		execs := make([]decimal.Decimal, len(lines))
		for i, l := range lines {
			qtys[i] = l.Qty
			execs[i] = l.ExecutedQty
		}
		if err := pgdb.DB(txCtx).Model(&model.SalForecast{}).Where("id = ?", hid).
			Update("exec_status", computeExecStatus(qtys, execs)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *forecastSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var hdr model.SalForecast
	if err := pgdb.DB(ctx).First(&hdr, "id = ?", billID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &billapi.DocSummary{
		BillType:      billtype.SalForecast,
		BillID:        hdr.ID.String(),
		BillNo:        hdr.BillNo,
		DocStatus:     hdr.DocStatus,
		BillDate:      hdr.BillDate.Format("2006-01-02"),
		AmountWithTax: hdr.TotalAmountWithTax.StringFixed(2),
	}, nil
}
