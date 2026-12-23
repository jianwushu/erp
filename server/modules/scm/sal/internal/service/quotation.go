package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	salapi "base-admin/modules/scm/sal/api"
	"base-admin/modules/scm/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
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
// 销售报价单（sal_quotation）：有效期、版本、底价/毛利检查、下推销售订单
// ============================================================================

type QuotationFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	DocStatus  string
	Status     string
	Page       int
	PageSize   int
}

type QuotationItemReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	PriceSource  string          `json:"priceSource"`
	DeliveryDate *time.Time      `json:"deliveryDate"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type SaveQuotationReq struct {
	BillDate      time.Time          `json:"billDate"`
	CustomerID    uuid.UUID          `json:"customerId"`
	OwnerID       *uuid.UUID         `json:"ownerId"`
	DeptID        *uuid.UUID         `json:"deptId"`
	SourceOppID   *uuid.UUID         `json:"sourceOppId"`
	QuoteVersion  int                `json:"quoteVersion"`
	ValidFrom     time.Time          `json:"validFrom"`
	ValidTo       time.Time          `json:"validTo"`
	CurrencyCode  string             `json:"currencyCode"`
	ExchangeRate  decimal.Decimal    `json:"exchangeRate"`
	TaxIncluded   bool               `json:"taxIncluded"`
	PaymentTermID *uuid.UUID         `json:"paymentTermId"`
	SourceChannel string             `json:"sourceChannel"`
	Remark        string             `json:"remark"`
	Items         []QuotationItemReq `json:"items"`
}

type QuotationItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	QuotationID       uuid.UUID        `json:"quotationId"`
	LineNo            int              `json:"lineNo"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ExecutedQty       decimal.Decimal  `json:"executedQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	DiscountRate      decimal.Decimal  `json:"discountRate"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	PriceSource       string           `json:"priceSource"`
	FloorPrice        *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BelowFloor        bool             `json:"belowFloor"`
	DeliveryDate      *time.Time       `json:"deliveryDate,omitempty"`
	SrcType           string           `json:"srcType,omitempty"`
	SrcID             *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID       `json:"srcLineId,omitempty"`
	Closed            bool             `json:"closed"`
	Remark            string           `json:"remark"`
}

type QuotationDTO struct {
	ID                 uuid.UUID          `json:"id"`
	BillNo             string             `json:"billNo"`
	BillDate           time.Time          `json:"billDate"`
	CustomerID         uuid.UUID          `json:"customerId"`
	CustomerCode       string             `json:"customerCode,omitempty"`
	CustomerName       string             `json:"customerName,omitempty"`
	OwnerID            *uuid.UUID         `json:"ownerId,omitempty"`
	DeptID             *uuid.UUID         `json:"deptId,omitempty"`
	SourceOppID        *uuid.UUID         `json:"sourceOppId,omitempty"`
	QuoteVersion       int                `json:"quoteVersion"`
	ValidFrom          time.Time          `json:"validFrom"`
	ValidTo            time.Time          `json:"validTo"`
	CurrencyCode       string             `json:"currencyCode"`
	ExchangeRate       decimal.Decimal    `json:"exchangeRate"`
	TaxIncluded        bool               `json:"taxIncluded"`
	PaymentTermID      *uuid.UUID         `json:"paymentTermId,omitempty"`
	BelowFloorPrice    bool               `json:"belowFloorPrice"`
	LowMargin          bool               `json:"lowMargin"`
	SourceChannel      string             `json:"sourceChannel"`
	DocStatus          string             `json:"docStatus"`
	ExecStatus         string             `json:"execStatus"`
	Closed             bool               `json:"closed"`
	ClosedBy           *uuid.UUID         `json:"closedBy,omitempty"`
	ClosedAt           *time.Time         `json:"closedAt,omitempty"`
	CloseReason        string             `json:"closeReason,omitempty"`
	Status             string             `json:"status"`
	StatusLabel        string             `json:"statusLabel"`
	StatusTag          string             `json:"statusTag"`
	TotalQty           decimal.Decimal    `json:"totalQty"`
	TotalAmount        *decimal.Decimal   `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal   `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal   `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount         *decimal.Decimal   `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal   `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstCost            *decimal.Decimal   `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstProfit          *decimal.Decimal   `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate      *decimal.Decimal        `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	Remark             string           `json:"remark"`
	Version            int                     `json:"version"`
	ApprovedBy         *uuid.UUID              `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time              `json:"approvedAt,omitempty"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
	auditmeta.Names
	Items              []QuotationItemDTO      `json:"items,omitempty"`
}

func (s *Service) ListQuotations(ctx context.Context, f QuotationFilter) ([]QuotationDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := applyDataScope(ctx, pgdb.DB(ctx).Model(&model.SalQuotation{}), "dept_id", "owner_id")
	if kw := strings.TrimSpace(f.BillNo); kw != "" {
		q = q.Where("bill_no ILIKE ?", "%"+kw+"%")
	}
	if f.CustomerID != nil && *f.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *f.CustomerID)
	}
	if st := strings.TrimSpace(f.DocStatus); st != "" {
		q = q.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalQuotation, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		q = q.Where(cond)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalQuotation
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	remainMap, err := loadSalRemainQty(ctx, &model.SalQuotationItem{}, "quotation_id", ids, true)
	if err != nil {
		return nil, 0, err
	}
	out := make([]QuotationDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toQuotationDTO(ctx, &r, false)
		dto.RemainQty = remainMap[r.ID]
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetQuotation(ctx context.Context, id uuid.UUID) (*QuotationDTO, error) {
	var row model.SalQuotation
	if err := applyDataScope(ctx, pgdb.DB(ctx), "dept_id", "owner_id").Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售报价单不存在")
		}
		return nil, err
	}
	dto := s.toQuotationDTO(ctx, &row, true)
	for _, it := range row.Items {
		if !it.Closed && it.Qty.GreaterThan(it.LinkedQty) {
			dto.RemainQty = dto.RemainQty.Add(it.Qty.Sub(it.LinkedQty))
		}
	}
	dto.UpdatedAt = row.UpdatedAt
	dto.Names = auditmeta.ResolveNames(ctx, row.DeptID, row.CreatedBy, row.UpdatedBy, row.ApprovedBy)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

func (s *Service) CreateQuotation(ctx context.Context, req SaveQuotationReq) (*QuotationDTO, error) {
	if err := validateQuotationReq(req); err != nil {
		return nil, err
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.SalQuotation, "SQ")
		if err != nil {
			return err
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = time.Now().Truncate(24 * time.Hour)
		}
		qVer := req.QuoteVersion
		if qVer <= 0 {
			qVer = 1
		}
		channel := strings.TrimSpace(req.SourceChannel)
		if channel == "" {
			channel = docstate.ChannelManual
		}
		hdr := model.SalQuotation{
			BillNo:        billNo,
			BillDate:      billDate,
			CustomerID:    req.CustomerID,
			OwnerID:       req.OwnerID,
			DeptID:        req.DeptID,
			SourceOppID:   req.SourceOppID,
			QuoteVersion:  qVer,
			ValidFrom:     req.ValidFrom.Truncate(24 * time.Hour),
			ValidTo:       req.ValidTo.Truncate(24 * time.Hour),
			CurrencyCode:  cur,
			ExchangeRate:  rate,
			TaxIncluded:   req.TaxIncluded,
			PaymentTermID: req.PaymentTermID,
			SourceChannel: channel,
			DocStatus:     docstate.Draft,
			ExecStatus:    docstate.ExecNone,
			Remark:        strings.TrimSpace(req.Remark),
		}
		if hdr.OwnerID == nil {
			hdr.OwnerID = currentUserID(txCtx)
		}
		if hdr.DeptID == nil && hdr.OwnerID != nil && *hdr.OwnerID != uuid.Nil {
			hdr.DeptID = auditmeta.UserDeptID(txCtx, *hdr.OwnerID)
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items, totals, belowFloor, err := s.buildQuotationItems(txCtx, hdr.ID, req.CustomerID, billDate, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"below_floor_price":     belowFloor,
			"low_margin":            false,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"est_cost":              decimal.Zero,
			"est_profit":            decimal.Zero,
			"est_margin_rate":       decimal.Zero,
		}).Error; err != nil {
			return err
		}
		if err := s.linkQuotationSources(txCtx, hdr.ID, hdr.DocStatus, items); err != nil {
			return err
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuotation(ctx, createdID)
}

func (s *Service) UpdateQuotation(ctx context.Context, id uuid.UUID, req SaveQuotationReq) (*QuotationDTO, error) {
	if err := validateQuotationReq(req); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		hdrPtr, err := visibleQuotation(txCtx, pgdb.DB(txCtx), id)
		if err != nil {
			return err
		}
		hdr := *hdrPtr
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的报价单允许编辑")
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		if err := pgdb.DB(txCtx).Where("quotation_id = ?", id).Delete(&model.SalQuotationItem{}).Error; err != nil {
			return err
		}
		items, totals, belowFloor, err := s.buildQuotationItems(txCtx, id, req.CustomerID, req.BillDate, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		estCost, estProfit, estMargin := decimal.Zero, decimal.Zero, decimal.Zero
		lowMargin := false
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"bill_date":             req.BillDate,
			"customer_id":           req.CustomerID,
			"owner_id":              req.OwnerID,
			"dept_id":               req.DeptID,
			"valid_from":            req.ValidFrom.Truncate(24 * time.Hour),
			"valid_to":              req.ValidTo.Truncate(24 * time.Hour),
			"currency_code":         cur,
			"exchange_rate":         rate,
			"tax_included":          req.TaxIncluded,
			"payment_term_id":       req.PaymentTermID,
			"below_floor_price":     belowFloor,
			"low_margin":            lowMargin,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"est_cost":              estCost,
			"est_profit":            estProfit,
			"est_margin_rate":       estMargin,
			"remark":                strings.TrimSpace(req.Remark),
			"version":               hdr.Version + 1,
		}).Error; err != nil {
			return err
		}
		return s.linkQuotationSources(txCtx, id, hdr.DocStatus, items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuotation(ctx, id)
}

func (s *Service) DeleteQuotation(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		hdrPtr, err := visibleQuotation(txCtx, pgdb.DB(txCtx), id)
		if err != nil {
			return err
		}
		hdr := *hdrPtr
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("已审核报价单不可删除")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.SalQuotation, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("quotation_id = ?", id).Delete(&model.SalQuotationItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

// UnauditQuotation 反审核销售报价单（守卫：已审核 + 未下推销售订单）。
func (s *Service) UnauditQuotation(ctx context.Context, id uuid.UUID) (*QuotationDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := visibleQuotation(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.SalQuotation,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetQuotation(ctx, id)
}

func (s *Service) onQuotationUnaudit(txCtx context.Context, id uuid.UUID) error {
	return pgdb.DB(txCtx).Model(&model.SalQuotation{}).Where("id = ?", id).Update("approved_by", nil).Error
}

func (s *Service) quotationOpenRemainQty(ctx context.Context, id uuid.UUID) (decimal.Decimal, error) {
	rm, err := loadSalRemainQty(ctx, &model.SalQuotationItem{}, "quotation_id", []uuid.UUID{id}, true)
	if err != nil {
		return decimal.Zero, err
	}
	return rm[id], nil
}

func (s *Service) loadOpenQuotationDownstreamOrderNos(ctx context.Context, quoteID uuid.UUID) ([]string, error) {
	var nos []string
	err := pgdb.DB(ctx).Model(&model.SalOrder{}).
		Select("bill_no").
		Where("source_quote_id = ? AND doc_status IN ?", quoteID, []string{docstate.Draft, docstate.Pending, docstate.Rejected}).
		Order("bill_no ASC").
		Pluck("bill_no", &nos).Error
	return nos, err
}

func (s *Service) CloseQuotation(ctx context.Context, id uuid.UUID, reason string) (*QuotationDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleQuotation(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的销售报价单允许关闭")
		}
		if head.Closed {
			return httpx.BadRequest("销售报价单已关闭")
		}
		remain, err := s.quotationOpenRemainQty(txCtx, head.ID)
		if err != nil {
			return err
		}
		if !remain.IsPositive() {
			return httpx.BadRequest("销售报价单已无剩余可转单数量，无需关闭")
		}
		orderNos, err := s.loadOpenQuotationDownstreamOrderNos(txCtx, head.ID)
		if err != nil {
			return err
		}
		if len(orderNos) > 0 {
			return httpx.BadRequest("该销售报价单存在未审核的销售订单（" + strings.Join(orderNos, "、") + "），请先处理后再关闭")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"closed":       true,
			"closed_by":    uid,
			"closed_at":    &now,
			"close_reason": strings.TrimSpace(reason),
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			comment := strings.TrimSpace(reason)
			if comment == "" {
				comment = "手工关闭销售报价单剩余未转单数量"
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.SalQuotation,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionClose,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       comment,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuotation(ctx, id)
}

// ReopenQuotation 重新打开已手工关闭的销售报价单；仅仍有剩余可转单数量时允许。
func (s *Service) ReopenQuotation(ctx context.Context, id uuid.UUID) (*QuotationDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleQuotation(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的销售报价单允许重新打开")
		}
		if !head.Closed {
			return httpx.BadRequest("销售报价单未关闭，无需重新打开")
		}
		remain, err := s.quotationOpenRemainQty(txCtx, head.ID)
		if err != nil {
			return err
		}
		if !remain.IsPositive() {
			return httpx.BadRequest("销售报价单已无剩余可转单数量，不可重新打开")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"closed":       false,
			"closed_by":    nil,
			"closed_at":    nil,
			"close_reason": "",
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.SalQuotation,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionReopen,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       "重新打开销售报价单",
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuotation(ctx, id)
}

// PushQuotationToOrder 销售报价单下推生成销售订单草稿（校验有效期与剩余可下推量）。
func (s *Service) PushQuotationToOrder(ctx context.Context, quoteID uuid.UUID) (*OrderDTO, error) {
	var q model.SalQuotation
	if err := applyDataScope(ctx, pgdb.DB(ctx), "dept_id", "owner_id").Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&q, "id = ?", quoteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售报价单不存在")
		}
		return nil, err
	}
	if q.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核报价单允许下推销售订单")
	}
	if q.Closed {
		return nil, httpx.BadRequest("已关闭报价单不可下推")
	}
	today := time.Now().Truncate(24 * time.Hour)
	if q.ValidTo.Before(today) {
		return nil, httpx.BadRequest("该报价单已过有效期，请重新报价")
	}
	oItems := make([]OrderItemReq, 0, len(q.Items))
	for _, it := range q.Items {
		if it.Closed {
			continue
		}
		rem := it.Qty.Sub(it.LinkedQty)
		if !rem.IsPositive() {
			continue
		}
		srcID := q.ID
		srcLineID := it.ID
		oItems = append(oItems, OrderItemReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          rem,
			Price:        it.Price,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.PriceWithTax,
			DiscountRate: it.DiscountRate,
			PriceSource:  it.PriceSource,
			ExpectedDate: it.DeliveryDate,
			SrcType:      billtype.SalQuotation,
			SrcID:        &srcID,
			SrcLineID:    &srcLineID,
			Remark:       it.Remark,
		})
	}
	if len(oItems) == 0 {
		return nil, httpx.BadRequest("该报价单无剩余可下推数量")
	}
	return s.CreateOrder(ctx, SaveOrderReq{
		BillDate:      today,
		CustomerID:    q.CustomerID,
		OwnerID:       q.OwnerID,
		DeptID:        q.DeptID,
		CurrencyCode:  q.CurrencyCode,
		ExchangeRate:  q.ExchangeRate,
		TaxIncluded:   q.TaxIncluded,
		PaymentTermID: q.PaymentTermID,
		SourceQuoteID: &q.ID,
		SourceOppID:   q.SourceOppID,
		SourceChannel: docstate.ChannelPush,
		Remark:        "由销售报价单 " + q.BillNo + " 下推生成",
		Items:         oItems,
	})
}

func (s *Service) linkQuotationSources(txCtx context.Context, quoteID uuid.UUID, status string, items []model.SalQuotationItem) error {
	if s.bill == nil {
		return nil
	}
	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.SrcType != "" && it.SrcID != nil && it.SrcLineID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   it.SrcType,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				Qty:       it.Qty,
				RuleCode:  "opp_to_sq",
			})
		}
	}
	if len(links) == 0 {
		return nil
	}
	return s.bill.Link(txCtx, billtype.SalQuotation, quoteID, status, links)
}

func (s *Service) buildQuotationItems(ctx context.Context, hdrID, customerID uuid.UUID, billDate time.Time, taxIncluded bool, rate decimal.Decimal, reqs []QuotationItemReq) ([]model.SalQuotationItem, oppTotals, bool, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
	}
	floorMap := s.loadFloorPricesBatch(ctx, &customerID, itemIDs, billDate)

	items := make([]model.SalQuotationItem, 0, len(reqs))
	lineResults := make([]pricing.LineResult, 0, len(reqs))
	totalQty := decimal.Zero
	anyBelowFloor := false

	for i, it := range reqs {
		baseQty, err := s.convertBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, oppTotals{}, false, err
		}
		lr := calcPricingLine(it.Qty, it.Price, it.PriceWithTax, it.TaxRate, it.DiscountRate, taxIncluded, rate)
		lineResults = append(lineResults, lr)
		totalQty = totalQty.Add(it.Qty)

		floorPrice := floorMap[it.ItemID]
		effPrice := lr.Price
		if it.DiscountRate.IsPositive() {
			effPrice = effPrice.Mul(hundred.Sub(it.DiscountRate)).Div(hundred)
		}
		below := floorPrice.IsPositive() && effPrice.LessThan(floorPrice)
		if below {
			anyBelowFloor = true
		}
		ps := strings.TrimSpace(it.PriceSource)
		if ps == "" {
			ps = salapi.PriceSourceManual
		}
		items = append(items, model.SalQuotationItem{
			QuotationID:       hdrID,
			LineNo:            i + 1,
			ItemID:            it.ItemID,
			UnitID:            it.UnitID,
			Qty:               it.Qty,
			BaseQty:           baseQty,
			Price:             lr.Price,
			TaxRate:           it.TaxRate,
			PriceWithTax:      lr.PriceWithTax,
			DiscountRate:      it.DiscountRate,
			Amount:            lr.Amount,
			TaxAmount:         lr.TaxAmount,
			AmountWithTax:     lr.AmountWithTax,
			BaseAmount:        lr.AmountLocal,
			BaseAmountWithTax: lr.AmountWithTaxLocal,
			PriceSource:       ps,
			FloorPrice:        floorPrice,
			BelowFloor:        below,
			DeliveryDate:      it.DeliveryDate,
			SrcType:           it.SrcType,
			SrcID:             it.SrcID,
			SrcLineID:         it.SrcLineID,
			Remark:            strings.TrimSpace(it.Remark),
		})
	}
	return items, oppTotals{TotalQty: totalQty, DocResult: sumPricingLines(lineResults)}, anyBelowFloor, nil
}

func itemsToQuotePreviewLines(items []model.SalQuotationItem) []salapi.PreviewLineReq {
	out := make([]salapi.PreviewLineReq, 0, len(items))
	for _, it := range items {
		out = append(out, salapi.PreviewLineReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			Price:        it.Price,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.PriceWithTax,
			DiscountRate: it.DiscountRate,
		})
	}
	return out
}

func validateQuotationReq(req SaveQuotationReq) error {
	if req.CustomerID == uuid.Nil {
		return httpx.BadRequest("客户不能为空")
	}
	if req.ValidFrom.IsZero() || req.ValidTo.IsZero() {
		return httpx.BadRequest("报价有效期起止日期不能为空")
	}
	if req.ValidTo.Before(req.ValidFrom) {
		return httpx.BadRequest("报价有效截止日不能早于开始日")
	}
	if len(req.Items) == 0 {
		return httpx.BadRequest("销售报价单至少需要一条明细")
	}
	for i, it := range req.Items {
		if it.ItemID == uuid.Nil || !it.Qty.IsPositive() {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行物料与数量不能为空")
		}
	}
	return nil
}

func (s *Service) toQuotationDTO(ctx context.Context, hdr *model.SalQuotation, withItems bool) QuotationDTO {
	proj := docstate.Project(billtype.SalQuotation, docstate.Facts{
		DocStatus:  hdr.DocStatus,
		ExecStatus: hdr.ExecStatus,
		Closed:     hdr.Closed,
	})
	dto := QuotationDTO{
		ID:                 hdr.ID,
		BillNo:             hdr.BillNo,
		BillDate:           hdr.BillDate,
		CustomerID:         hdr.CustomerID,
		OwnerID:            hdr.OwnerID,
		DeptID:             hdr.DeptID,
		SourceOppID:        hdr.SourceOppID,
		QuoteVersion:       hdr.QuoteVersion,
		ValidFrom:          hdr.ValidFrom,
		ValidTo:            hdr.ValidTo,
		CurrencyCode:       hdr.CurrencyCode,
		ExchangeRate:       hdr.ExchangeRate,
		TaxIncluded:        hdr.TaxIncluded,
		PaymentTermID:      hdr.PaymentTermID,
		BelowFloorPrice:    hdr.BelowFloorPrice,
		LowMargin:          hdr.LowMargin,
		SourceChannel:      hdr.SourceChannel,
		DocStatus:          hdr.DocStatus,
		ExecStatus:         hdr.ExecStatus,
		Closed:             hdr.Closed,
		ClosedBy:           hdr.ClosedBy,
		ClosedAt:           hdr.ClosedAt,
		CloseReason:        hdr.CloseReason,
		Status:             string(proj.Status),
		StatusLabel:        proj.Label,
		StatusTag:          proj.Tag,
		TotalQty:           hdr.TotalQty,
		TotalAmount:        decPtr(hdr.TotalAmount),
		TotalTaxAmount:     decPtr(hdr.TotalTaxAmount),
		TotalAmountWithTax: decPtr(hdr.TotalAmountWithTax),
		BaseAmount:         decPtr(hdr.BaseAmount),
		BaseAmountWithTax:  decPtr(hdr.BaseAmountWithTax),
		EstCost:            decPtr(hdr.EstCost),
		EstProfit:          decPtr(hdr.EstProfit),
		EstMarginRate:      decPtr(hdr.EstMarginRate),
		Remark:             hdr.Remark,
		Version:            hdr.Version,
		ApprovedBy:         hdr.ApprovedBy,
		ApprovedAt:         hdr.ApprovedAt,
		CreatedAt:          hdr.CreatedAt,
	}
	if s.mdm != nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, hdr.CustomerID); err == nil && c != nil {
			dto.CustomerCode = c.Code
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
		dto.Items = make([]QuotationItemDTO, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			line := QuotationItemDTO{
				ID:                it.ID,
				QuotationID:       it.QuotationID,
				LineNo:            it.LineNo,
				ItemID:            it.ItemID,
				UnitID:            it.UnitID,
				Qty:               it.Qty,
				BaseQty:           it.BaseQty,
				LinkedQty:         it.LinkedQty,
				ExecutedQty:       it.ExecutedQty,
				Price:             decPtr(it.Price),
				TaxRate:           it.TaxRate,
				PriceWithTax:      decPtr(it.PriceWithTax),
				DiscountRate:      it.DiscountRate,
				Amount:            decPtr(it.Amount),
				TaxAmount:         decPtr(it.TaxAmount),
				AmountWithTax:     decPtr(it.AmountWithTax),
				BaseAmount:        decPtr(it.BaseAmount),
				BaseAmountWithTax: decPtr(it.BaseAmountWithTax),
				PriceSource:       it.PriceSource,
				FloorPrice:        decPtr(it.FloorPrice),
				BelowFloor:        it.BelowFloor,
				DeliveryDate:      it.DeliveryDate,
				SrcType:           it.SrcType,
				SrcID:             it.SrcID,
				SrcLineID:         it.SrcLineID,
				Closed:            it.Closed,
				Remark:            it.Remark,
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

// quotationSourceProvider 实现 billapi.SourceProvider（报价单作为上游被 SO 反写）。
type quotationSourceProvider struct{}

func (p *quotationSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	var lines []model.SalQuotationItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{SrcID: l.QuotationID, LineID: l.ID, LineNo: l.LineNo, ItemID: l.ItemID, UnitID: l.UnitID, Qty: l.Qty, Closed: l.Closed}
	}
	return out, nil
}

func (p *quotationSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	hdrIDs := make(map[uuid.UUID]struct{})
	for _, wb := range items {
		if err := pgdb.DB(txCtx).Model(&model.SalQuotationItem{}).Where("id = ?", wb.SrcLineID).Updates(map[string]any{
			"linked_qty":   wb.LinkedQty,
			"executed_qty": wb.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		hdrIDs[wb.SrcID] = struct{}{}
	}
	for hid := range hdrIDs {
		var lines []model.SalQuotationItem
		if err := pgdb.DB(txCtx).Where("quotation_id = ?", hid).Find(&lines).Error; err != nil {
			return err
		}
		qtys := make([]decimal.Decimal, len(lines))
		execs := make([]decimal.Decimal, len(lines))
		for i, l := range lines {
			qtys[i] = l.Qty
			execs[i] = l.ExecutedQty
		}
		if err := pgdb.DB(txCtx).Model(&model.SalQuotation{}).Where("id = ?", hid).
			Update("exec_status", computeExecStatus(qtys, execs)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *quotationSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var hdr model.SalQuotation
	if err := pgdb.DB(ctx).First(&hdr, "id = ?", billID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalQuotation, docstate.Facts{
		DocStatus:  hdr.DocStatus,
		ExecStatus: hdr.ExecStatus,
		Closed:     hdr.Closed,
	})
	return &billapi.DocSummary{
		BillType:      billtype.SalQuotation,
		BillID:        hdr.ID.String(),
		BillNo:        hdr.BillNo,
		DocStatus:     hdr.DocStatus,
		ExecStatus:    hdr.ExecStatus,
		Closed:        hdr.Closed,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      hdr.BillDate.Format("2006-01-02"),
		AmountWithTax: hdr.TotalAmountWithTax.StringFixed(2),
		TotalQty:      hdr.TotalQty.String(),
	}, nil
}
