package service

import (
	"context"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 供应商报价单（pur_quote / pur_quote_item）
// ============================================================================

type QuoteQuery struct {
	BillNo      string
	RfqID       *uuid.UUID
	SupplierID  *uuid.UUID
	QuoteStatus string
	Page        int
	PageSize    int
}

type QuoteItemReq struct {
	RfqItemID    *uuid.UUID      `json:"rfqItemId"`
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	LeadTimeDays int             `json:"leadTimeDays"`
	Remark       string          `json:"remark"`
}

type SaveQuoteReq struct {
	BillDate      time.Time      `json:"billDate"`
	RfqID         *uuid.UUID     `json:"rfqId"`
	SupplierID    uuid.UUID      `json:"supplierId" binding:"required"`
	CurrencyCode  string         `json:"currencyCode"`
	TaxIncluded   *bool          `json:"taxIncluded"`
	ValidFrom     *time.Time     `json:"validFrom"`
	ValidTo       *time.Time     `json:"validTo"`
	PaymentTermID *uuid.UUID     `json:"paymentTermId"`
	Remark        string         `json:"remark"`
	Items         []QuoteItemReq `json:"items" binding:"required,min=1"`
}

type QuoteItemView struct {
	ID            uuid.UUID        `json:"id"`
	QuoteID       uuid.UUID        `json:"quoteId"`
	LineNo        int              `json:"lineNo"`
	RfqItemID     *uuid.UUID       `json:"rfqItemId,omitempty"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	Price         *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate       decimal.Decimal  `json:"taxRate"`
	PriceWithTax  *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount        *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount     *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays  int              `json:"leadTimeDays"`
	Remark        string           `json:"remark"`
}

type QuoteView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	RfqID              *uuid.UUID       `json:"rfqId,omitempty"`
	RfqBillNo          string           `json:"rfqBillNo,omitempty"`
	RfqTitle           string           `json:"rfqTitle,omitempty"`
	SupplierID         uuid.UUID        `json:"supplierId"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	SupplierGrade      string           `json:"supplierGrade,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	TaxIncluded        bool             `json:"taxIncluded"`
	ValidFrom          *time.Time       `json:"validFrom,omitempty"`
	ValidTo            *time.Time       `json:"validTo,omitempty"`
	PaymentTermID      *uuid.UUID       `json:"paymentTermId,omitempty"`
	LeadTimeDays       *int             `json:"leadTimeDays,omitempty"`
	ItemCount          int              `json:"itemCount"`
	QuoteStatus        string           `json:"quoteStatus"`
	ConfirmedAt        *time.Time       `json:"confirmedAt,omitempty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
}

type QuoteDetailResp struct {
	QuoteView
	Items []QuoteItemView `json:"items"`
}

func toQuoteView(q model.PurQuote) QuoteView {
	var confirmedAt *time.Time
	if q.QuoteStatus == model.QuoteStatusConfirmed && !q.UpdatedAt.IsZero() {
		t := q.UpdatedAt
		confirmedAt = &t
	}
	return QuoteView{
		ID:                 q.ID,
		BillNo:             q.BillNo,
		BillDate:           q.BillDate,
		RfqID:              q.RfqID,
		SupplierID:         q.SupplierID,
		CurrencyCode:       q.CurrencyCode,
		TaxIncluded:        q.TaxIncluded,
		ValidFrom:          q.ValidFrom,
		ValidTo:            q.ValidTo,
		PaymentTermID:      q.PaymentTermID,
		QuoteStatus:        q.QuoteStatus,
		ConfirmedAt:        confirmedAt,
		TotalAmount:        decPtr(q.TotalAmount),
		TotalTaxAmount:     decPtr(q.TotalTaxAmount),
		TotalAmountWithTax: decPtr(q.TotalAmountWithTax),
		Remark:             q.Remark,
		Version:            q.Version,
		CreatedAt:          q.CreatedAt,
		UpdatedAt:          q.UpdatedAt,
	}
}

func (s *Service) enrichQuoteViews(ctx context.Context, rows []model.PurQuote) ([]QuoteView, error) {
	if len(rows) == 0 {
		return []QuoteView{}, nil
	}
	db := pgdb.DB(ctx)
	quoteIDs := make([]uuid.UUID, 0, len(rows))
	rfqIDs := make([]uuid.UUID, 0)
	supIDs := make([]uuid.UUID, 0)
	seenSup := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		quoteIDs = append(quoteIDs, r.ID)
		if r.RfqID != nil && *r.RfqID != uuid.Nil {
			rfqIDs = append(rfqIDs, *r.RfqID)
		}
		if r.SupplierID != uuid.Nil {
			if _, ok := seenSup[r.SupplierID]; !ok {
				seenSup[r.SupplierID] = struct{}{}
				supIDs = append(supIDs, r.SupplierID)
			}
		}
	}

	rfqMap, err := s.loadRFQMap(ctx, rfqIDs)
	if err != nil {
		return nil, err
	}

	type quoteItemAgg struct {
		QuoteID      uuid.UUID `gorm:"column:quote_id"`
		ItemCount    int       `gorm:"column:item_count"`
		LeadTimeDays int       `gorm:"column:lead_time_days"`
	}
	itemAggMap := make(map[uuid.UUID]quoteItemAgg, len(quoteIDs))
	var aggs []quoteItemAgg
	if err := db.Model(&model.PurQuoteItem{}).
		Select("quote_id, COUNT(*) AS item_count, COALESCE(MAX(lead_time_days), 0) AS lead_time_days").
		Where("quote_id IN ?", quoteIDs).
		Group("quote_id").
		Scan(&aggs).Error; err != nil {
		return nil, err
	}
	for _, a := range aggs {
		itemAggMap[a.QuoteID] = a
	}

	supMap := make(map[uuid.UUID]*mdmapi.PartnerInfo, len(supIDs))
	if s.mdm != nil {
		for _, sid := range supIDs {
			if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, sid); err == nil && sup != nil {
				supMap[sid] = sup
			}
		}
	}

	out := make([]QuoteView, 0, len(rows))
	for _, r := range rows {
		v := toQuoteView(r)
		if r.RfqID != nil && *r.RfqID != uuid.Nil {
			if rfq, ok := rfqMap[*r.RfqID]; ok {
				v.RfqBillNo = rfq.BillNo
				v.RfqTitle = rfq.Title
			}
		}
		if sup, ok := supMap[r.SupplierID]; ok {
			v.SupplierCode = sup.Code
			v.SupplierName = sup.Name
			v.SupplierGrade = sup.Grade
		}
		if agg, ok := itemAggMap[r.ID]; ok {
			v.ItemCount = agg.ItemCount
			if agg.ItemCount > 0 {
				lt := agg.LeadTimeDays
				v.LeadTimeDays = &lt
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) ListQuotes(ctx context.Context, q QuoteQuery) ([]QuoteView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurQuote{})
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.RfqID != nil && *q.RfqID != uuid.Nil {
		db = db.Where("rfq_id = ?", *q.RfqID)
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.QuoteStatus != "" {
		db = db.Where("quote_status = ?", q.QuoteStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurQuote
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out, err := s.enrichQuoteViews(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetQuote(ctx context.Context, id uuid.UUID) (*QuoteDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurQuote
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurQuoteItem
	if err := db.Where("quote_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	views, err := s.enrichQuoteViews(ctx, []model.PurQuote{head})
	if err != nil {
		return nil, err
	}
	resp := &QuoteDetailResp{
		QuoteView: views[0],
		Items:     make([]QuoteItemView, 0, len(items)),
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		resp.Items = append(resp.Items, QuoteItemView{
			ID:            it.ID,
			QuoteID:       it.QuoteID,
			LineNo:        it.LineNo,
			RfqItemID:     it.RfqItemID,
			ItemID:        it.ItemID,
			ItemCode:      info.ItemCode,
			ItemName:      info.ItemName,
			Spec:          info.Spec,
			UnitID:        it.UnitID,
			UnitName:      info.BaseUnitName,
			Qty:           it.Qty,
			Price:         decPtr(it.Price),
			TaxRate:       it.TaxRate,
			PriceWithTax:  decPtr(it.PriceWithTax),
			Amount:        decPtr(it.Amount),
			TaxAmount:     decPtr(it.TaxAmount),
			AmountWithTax: decPtr(it.AmountWithTax),
			LeadTimeDays:  it.LeadTimeDays,
			Remark:        it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildQuoteItems(ctx context.Context, quoteID uuid.UUID, taxIncluded bool, reqs []QuoteItemReq) ([]model.PurQuoteItem, pricing.DocResult, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, pricing.DocResult{}, err
		}
		itemMap = m
	}

	lineInputs := make([]pricing.LineInput, 0, len(reqs))
	for _, r := range reqs {
		if !r.Qty.GreaterThan(decimal.Zero) {
			return nil, pricing.DocResult{}, httpx.BadRequest("报价数量必须大于 0")
		}
		lineInputs = append(lineInputs, pricing.LineInput{
			Qty:          r.Qty,
			Price:        r.Price,
			PriceWithTax: r.PriceWithTax,
			TaxRate:      r.TaxRate,
		})
	}

	docRes, err := pricing.CalcDoc(pricing.DocInput{
		TaxIncluded:  taxIncluded,
		ExchangeRate: money.One,
		Lines:        lineInputs,
	})
	if err != nil {
		return nil, pricing.DocResult{}, httpx.BadRequest("价税计算失败: " + err.Error())
	}

	items := make([]model.PurQuoteItem, 0, len(reqs))
	for i, r := range reqs {
		unitID := r.UnitID
		if unitID == uuid.Nil {
			if info, ok := itemMap[r.ItemID]; ok {
				unitID = info.BaseUnitID
			}
		}
		lr := docRes.Lines[i]
		items = append(items, model.PurQuoteItem{
			ID:            pgdb.NewID(),
			QuoteID:       quoteID,
			LineNo:        i + 1,
			RfqItemID:     r.RfqItemID,
			ItemID:        r.ItemID,
			UnitID:        unitID,
			Qty:           r.Qty,
			Price:         lr.Price,
			TaxRate:       lr.TaxRate,
			PriceWithTax:  lr.PriceWithTax,
			Amount:        lr.Amount,
			TaxAmount:     lr.TaxAmount,
			AmountWithTax: lr.AmountWithTax,
			LeadTimeDays:  r.LeadTimeDays,
			Remark:        strings.TrimSpace(r.Remark),
		})
	}
	return items, docRes, nil
}

func (s *Service) CreateQuote(ctx context.Context, req SaveQuoteReq) (*QuoteDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currency := strings.TrimSpace(req.CurrencyCode)
	if currency == "" {
		currency = "CNY"
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}

	var id uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.PurQuote, "QT")
		if err != nil {
			return err
		}
		qid := pgdb.NewID()
		items, docRes, err := s.buildQuoteItems(txCtx, qid, taxIncluded, req.Items)
		if err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		head := model.PurQuote{
			BaseModel: pgdb.BaseModel{
				ID:        qid,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:             billNo,
			BillDate:           billDate,
			RfqID:              req.RfqID,
			SupplierID:         req.SupplierID,
			CurrencyCode:       currency,
			TaxIncluded:        taxIncluded,
			ValidFrom:          req.ValidFrom,
			ValidTo:            req.ValidTo,
			PaymentTermID:      req.PaymentTermID,
			QuoteStatus:        model.QuoteStatusDraft,
			TotalAmount:        docRes.Amount,
			TotalTaxAmount:     docRes.TaxAmount,
			TotalAmountWithTax: docRes.AmountWithTax,
			Remark:             strings.TrimSpace(req.Remark),
			Version:            1,
		}
		db := pgdb.DB(txCtx)
		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		id = head.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuote(ctx, id)
}

func (s *Service) UpdateQuote(ctx context.Context, id uuid.UUID, req SaveQuoteReq) (*QuoteDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currency := strings.TrimSpace(req.CurrencyCode)
	if currency == "" {
		currency = "CNY"
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}

	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurQuote
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.QuoteStatus != model.QuoteStatusDraft {
			return httpx.BadRequest("仅草稿状态的报价单允许编辑")
		}
		items, docRes, err := s.buildQuoteItems(txCtx, head.ID, taxIncluded, req.Items)
		if err != nil {
			return err
		}
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":             billDate,
			"rfq_id":                req.RfqID,
			"supplier_id":           req.SupplierID,
			"currency_code":         currency,
			"tax_included":          taxIncluded,
			"valid_from":            req.ValidFrom,
			"valid_to":              req.ValidTo,
			"payment_term_id":       req.PaymentTermID,
			"total_amount":          docRes.Amount,
			"total_tax_amount":      docRes.TaxAmount,
			"total_amount_with_tax": docRes.AmountWithTax,
			"remark":                strings.TrimSpace(req.Remark),
			"updated_by":            uid,
			"updated_at":            time.Now(),
			"version":               gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("quote_id = ?", head.ID).Delete(&model.PurQuoteItem{}).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuote(ctx, id)
}

func (s *Service) DeleteQuote(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurQuote
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.QuoteStatus != model.QuoteStatusDraft {
			return httpx.BadRequest("仅草稿状态的报价单允许删除")
		}
		return db.Delete(&head).Error
	})
}

func (s *Service) ConfirmQuote(ctx context.Context, id uuid.UUID) (*QuoteDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurQuote
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.QuoteStatus != model.QuoteStatusDraft {
			return httpx.BadRequest("仅草稿状态的报价单允许确认")
		}
		if _, err := s.validateSupplierActive(txCtx, head.SupplierID); err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"quote_status": model.QuoteStatusConfirmed,
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 若关联了询价单，回填 pur_rfq_supplier.quoted = true, quote_id = head.ID
		if head.RfqID != nil && *head.RfqID != uuid.Nil {
			res := db.Model(&model.PurRFQSupplier{}).
				Where("rfq_id = ? AND supplier_id = ?", *head.RfqID, head.SupplierID).
				Updates(map[string]any{
					"quoted":   true,
					"quote_id": head.ID,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				qid := head.ID
				invAt := now
				if err := db.Create(&model.PurRFQSupplier{
					ID:         pgdb.NewID(),
					RfqID:      *head.RfqID,
					SupplierID: head.SupplierID,
					InvitedAt:  &invAt,
					Quoted:     true,
					QuoteID:    &qid,
				}).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuote(ctx, id)
}
