package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	QuoteStatusDraft     = "draft"
	QuoteStatusConfirmed = "confirmed"
	QuoteStatusAwarded   = "awarded"
	QuoteStatusRejected  = "rejected"
	QuoteStatusExpired   = "expired"
)

type QuoteQuery struct {
	BillNo      string
	RFQID       *uuid.UUID
	SupplierID  *uuid.UUID
	QuoteStatus string
	DocStatus   string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
}

type QuoteItemReq struct {
	RFQItemID    *uuid.UUID      `json:"rfqItemId"`
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	MinQty       decimal.Decimal `json:"minQty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	LeadTimeDays int             `json:"leadTimeDays"`
	Remark       string          `json:"remark"`
}

type SaveQuoteReq struct {
	RFQID        *uuid.UUID      `json:"rfqId"`
	SupplierID   uuid.UUID       `json:"supplierId"`
	QuoteDate    *time.Time      `json:"quoteDate"`
	ValidFrom    *time.Time      `json:"validFrom"`
	ValidTo      *time.Time      `json:"validTo"`
	CurrencyCode string          `json:"currencyCode"`
	ExchangeRate decimal.Decimal `json:"exchangeRate"`
	TaxIncluded  *bool           `json:"taxIncluded"`
	Remark       string          `json:"remark"`
	AutoConfirm  bool            `json:"autoConfirm"`
	Items        []QuoteItemReq  `json:"items"`
}

type QuoteView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	RFQID              *uuid.UUID       `json:"rfqId,omitempty"`
	RFQBillNo          string           `json:"rfqBillNo,omitempty"`
	SupplierID         uuid.UUID        `json:"supplierId"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	QuoteDate          string           `json:"quoteDate"`
	ValidFrom          string           `json:"validFrom"`
	ValidTo            *string          `json:"validTo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	DocStatus          string           `json:"docStatus"`
	QuoteStatus        string           `json:"quoteStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	ItemCount          int              `json:"itemCount"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string           `json:"remark"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type QuoteItemView struct {
	ID            uuid.UUID        `json:"id"`
	QuoteID       uuid.UUID        `json:"quoteId"`
	RFQItemID     *uuid.UUID       `json:"rfqItemId,omitempty"`
	LineNo        int              `json:"lineNo"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	MinQty        decimal.Decimal  `json:"minQty"`
	Price         *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate       decimal.Decimal  `json:"taxRate"`
	PriceWithTax  *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount        *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount     *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays  int              `json:"leadTimeDays"`
	IsWinner      bool             `json:"isWinner"`
	WinQty        decimal.Decimal  `json:"winQty"`
	Remark        string           `json:"remark"`
}

type QuoteDetailResp struct {
	QuoteView
	auditmeta.Names
	UpdatedAt time.Time       `json:"updatedAt"`
	Items     []QuoteItemView `json:"items"`
}

func (s *Service) ListQuotes(ctx context.Context, q QuoteQuery) ([]QuoteView, int64, error) {
	page, size := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurQuote{})
	if kw := strings.TrimSpace(q.BillNo); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(bill_no ILIKE ? OR rfq_bill_no ILIKE ?)", like, like)
	}
	if q.RFQID != nil && *q.RFQID != uuid.Nil {
		db = db.Where("rfq_id = ?", *q.RFQID)
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if st := strings.TrimSpace(q.QuoteStatus); st != "" {
		db = db.Where("quote_status = ?", st)
	}
	if st := strings.TrimSpace(q.DocStatus); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurQuote, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurQuote
	if err := db.Order("quote_date DESC, created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	ids := make([]uuid.UUID, 0, len(rows))
	supIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		supIDs = append(supIDs, r.SupplierID)
	}
	itemCounts := make(map[uuid.UUID]int, len(ids))
	if len(ids) > 0 {
		var ic []struct {
			QuoteID uuid.UUID `gorm:"column:quote_id"`
			Cnt     int       `gorm:"column:cnt"`
		}
		_ = pgdb.DB(ctx).Model(&model.PurQuoteItem{}).Select("quote_id, COUNT(*) AS cnt").Where("quote_id IN ?", ids).Group("quote_id").Scan(&ic).Error
		for _, c := range ic {
			itemCounts[c.QuoteID] = c.Cnt
		}
	}
	supMap := s.prefetchSuppliers(ctx, supIDs)

	out := make([]QuoteView, 0, len(rows))
	for _, r := range rows {
		code, name := "", ""
		if p, ok := supMap[r.SupplierID]; ok {
			code, name = p.Code, p.Name
		}
		var validToStr *string
		if r.ValidTo != nil {
			s := r.ValidTo.Format("2006-01-02")
			validToStr = &s
		}
		proj := docstate.Project(billtype.PurQuote, docstate.Facts{
			DocStatus:   r.DocStatus,
			QuoteStatus: r.QuoteStatus,
		})
		out = append(out, QuoteView{
			ID:                 r.ID,
			BillNo:             r.BillNo,
			RFQID:              r.RFQID,
			RFQBillNo:          r.RFQBillNo,
			SupplierID:         r.SupplierID,
			SupplierCode:       code,
			SupplierName:       name,
			QuoteDate:          r.QuoteDate.Format("2006-01-02"),
			ValidFrom:          r.ValidFrom.Format("2006-01-02"),
			ValidTo:            validToStr,
			CurrencyCode:       r.CurrencyCode,
			ExchangeRate:       r.ExchangeRate,
			TaxIncluded:        r.TaxIncluded,
			DocStatus:          r.DocStatus,
			QuoteStatus:        r.QuoteStatus,
			Status:             string(proj.Status),
			StatusLabel:        proj.Label,
			StatusTag:          proj.Tag,
			ItemCount:          itemCounts[r.ID],
			TotalAmount:        decPtr(r.TotalAmount),
			TotalTaxAmount:     decPtr(r.TotalTaxAmount),
			TotalAmountWithTax: decPtr(r.TotalAmountWithTax),
			Remark:             r.Remark,
			ApprovedAt:         r.ApprovedAt,
			CreatedAt:          r.CreatedAt,
		})
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetQuote(ctx context.Context, id uuid.UUID) (*QuoteDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurQuote
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, httpx.NotFound("供应商报价单不存在")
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
	supMap := s.prefetchSuppliers(ctx, []uuid.UUID{head.SupplierID})
	supCode, supName := "", ""
	if p, ok := supMap[head.SupplierID]; ok {
		supCode, supName = p.Code, p.Name
	}

	var validToStr *string
	if head.ValidTo != nil {
		v := head.ValidTo.Format("2006-01-02")
		validToStr = &v
	}

	itemViews := make([]QuoteItemView, 0, len(items))
	for _, it := range items {
		info := itemMap[it.ItemID]
		itemViews = append(itemViews, QuoteItemView{
			ID:            it.ID,
			QuoteID:       it.QuoteID,
			RFQItemID:     it.RFQItemID,
			LineNo:        it.LineNo,
			ItemID:        it.ItemID,
			ItemCode:      info.ItemCode,
			ItemName:      info.ItemName,
			Spec:          info.Spec,
			UnitID:        it.UnitID,
			UnitName:      info.BaseUnitName,
			Qty:           it.Qty,
			MinQty:        it.MinQty,
			Price:         decPtr(it.Price),
			TaxRate:       it.TaxRate,
			PriceWithTax:  decPtr(it.PriceWithTax),
			Amount:        decPtr(it.Amount),
			TaxAmount:     decPtr(it.TaxAmount),
			AmountWithTax: decPtr(it.AmountWithTax),
			LeadTimeDays:  it.LeadTimeDays,
			IsWinner:      it.IsWinner,
			WinQty:        it.WinQty,
			Remark:        it.Remark,
		})
	}

	proj := docstate.Project(billtype.PurQuote, docstate.Facts{
		DocStatus:   head.DocStatus,
		QuoteStatus: head.QuoteStatus,
	})
	resp := &QuoteDetailResp{
		QuoteView: QuoteView{
			ID:                 head.ID,
			BillNo:             head.BillNo,
			RFQID:              head.RFQID,
			RFQBillNo:          head.RFQBillNo,
			SupplierID:         head.SupplierID,
			SupplierCode:       supCode,
			SupplierName:       supName,
			QuoteDate:          head.QuoteDate.Format("2006-01-02"),
			ValidFrom:          head.ValidFrom.Format("2006-01-02"),
			ValidTo:            validToStr,
			CurrencyCode:       head.CurrencyCode,
			ExchangeRate:       head.ExchangeRate,
			TaxIncluded:        head.TaxIncluded,
			DocStatus:          head.DocStatus,
			QuoteStatus:        head.QuoteStatus,
			Status:             string(proj.Status),
			StatusLabel:        proj.Label,
			StatusTag:          proj.Tag,
			ItemCount:          len(itemViews),
			TotalAmount:        decPtr(head.TotalAmount),
			TotalTaxAmount:     decPtr(head.TotalTaxAmount),
			TotalAmountWithTax: decPtr(head.TotalAmountWithTax),
			Remark:             head.Remark,
			ApprovedAt:         head.ApprovedAt,
			CreatedAt:          head.CreatedAt,
		},
		Names:     auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt: head.UpdatedAt,
		Items:     itemViews,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildQuoteItems(
	ctx context.Context,
	quoteID uuid.UUID,
	taxIncluded bool,
	exchangeRate decimal.Decimal,
	reqs []QuoteItemReq,
) ([]model.PurQuoteItem, decimal.Decimal, decimal.Decimal, decimal.Decimal, decimal.Decimal, decimal.Decimal, error) {
	if len(reqs) == 0 {
		return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, httpx.BadRequest("报价明细不能为空")
	}
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		if r.ItemID == uuid.Nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, httpx.BadRequest("报价行物料不能为空")
		}
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, err
		}
		itemMap = m
	}

	type tierCalc struct {
		minQty decimal.Decimal
		qty    decimal.Decimal
		calc   pricing.LineResult
	}
	tierSeen := make(map[string]struct{}, len(reqs))
	groupOrder := make([]string, 0, len(reqs))
	groupTiers := make(map[string][]tierCalc)

	items := make([]model.PurQuoteItem, 0, len(reqs))
	for i, r := range reqs {
		unitID := r.UnitID
		if unitID == uuid.Nil {
			if info, ok := itemMap[r.ItemID]; ok {
				unitID = info.BaseUnitID
			}
		}
		if unitID == uuid.Nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, httpx.BadRequest(fmt.Sprintf("第 %d 行缺少计量单位", i+1))
		}
		qty := r.Qty
		if !qty.IsPositive() {
			qty = money.One
		}
		minQty := r.MinQty
		if !minQty.IsPositive() {
			minQty = money.One
		}
		groupKey := fmt.Sprintf("item:%s|%s", r.ItemID.String(), unitID.String())
		if r.RFQItemID != nil && *r.RFQItemID != uuid.Nil {
			groupKey = "rfq:" + r.RFQItemID.String()
		}
		tierKey := groupKey + "|" + minQty.String()
		if _, dup := tierSeen[tierKey]; dup {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, httpx.BadRequest(
				fmt.Sprintf("第 %d 行存在重复的起订量档位（起订量 %s），同一物料请设置不同起订量以构成阶梯报价", i+1, minQty.String()),
			)
		}
		tierSeen[tierKey] = struct{}{}

		useTaxIncl := taxIncluded
		if useTaxIncl && !r.PriceWithTax.IsPositive() && r.Price.IsPositive() {
			useTaxIncl = false
		} else if !useTaxIncl && !r.Price.IsPositive() && r.PriceWithTax.IsPositive() {
			useTaxIncl = true
		}
		calc, err := pricing.CalcLine(pricing.LineInput{
			Qty:          qty,
			Price:        r.Price,
			PriceWithTax: r.PriceWithTax,
			TaxRate:      r.TaxRate,
		}, useTaxIncl, exchangeRate)
		if err != nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, httpx.BadRequest(fmt.Sprintf("第 %d 行价税计算失败: %s", i+1, err.Error()))
		}
		lead := r.LeadTimeDays
		if lead < 0 {
			lead = 0
		}
		items = append(items, model.PurQuoteItem{
			ID:            pgdb.NewID(),
			QuoteID:       quoteID,
			RFQItemID:     r.RFQItemID,
			LineNo:        i + 1,
			ItemID:        r.ItemID,
			UnitID:        unitID,
			Qty:           qty,
			MinQty:        minQty,
			Price:         calc.Price,
			TaxRate:       calc.TaxRate,
			PriceWithTax:  calc.PriceWithTax,
			Amount:        calc.Amount,
			TaxAmount:     calc.TaxAmount,
			AmountWithTax: calc.AmountWithTax,
			LeadTimeDays:  lead,
			Remark:        strings.TrimSpace(r.Remark),
		})
		if _, exists := groupTiers[groupKey]; !exists {
			groupOrder = append(groupOrder, groupKey)
		}
		groupTiers[groupKey] = append(groupTiers[groupKey], tierCalc{
			minQty: minQty,
			qty:    qty,
			calc:   calc,
		})
	}

	// 同一物料存在多档阶梯报价时，主表汇总金额仅按当前数量命中的最优阶梯（min_qty <= qty 中最大者）累加，避免重复计算
	var totAmt, totTax, totAmtTax, baseAmt, baseAmtTax decimal.Decimal
	for _, gk := range groupOrder {
		tiers := groupTiers[gk]
		chosen := tiers[0]
		hasMatched := false
		for _, t := range tiers {
			if t.minQty.LessThanOrEqual(t.qty) {
				if !hasMatched || t.minQty.GreaterThan(chosen.minQty) {
					chosen = t
					hasMatched = true
				}
			} else if !hasMatched && t.minQty.LessThan(chosen.minQty) {
				chosen = t
			}
		}
		totAmt = totAmt.Add(chosen.calc.Amount)
		totTax = totTax.Add(chosen.calc.TaxAmount)
		totAmtTax = totAmtTax.Add(chosen.calc.AmountWithTax)
		baseAmt = baseAmt.Add(chosen.calc.AmountLocal)
		baseAmtTax = baseAmtTax.Add(chosen.calc.AmountWithTaxLocal)
	}
	return items, money.RoundAmount(totAmt), money.RoundAmount(totTax), money.RoundAmount(totAmtTax), money.RoundAmount(baseAmt), money.RoundAmount(baseAmtTax), nil
}

// validateQuoteSourceConsistency 校验供应商报价单与上游询价单的物料与计量单位一致性（严格模式：允许同询价行多档阶梯，但禁止混入无源行或更换物料/单位）。
func (s *Service) validateQuoteSourceConsistency(txCtx context.Context, rfqID *uuid.UUID, items []model.PurQuoteItem) error {
	hasSource := rfqID != nil && *rfqID != uuid.Nil
	if !hasSource {
		for _, it := range items {
			if it.RFQItemID != nil && *it.RFQItemID != uuid.Nil {
				hasSource = true
				break
			}
		}
	}
	if !hasSource {
		return nil
	}

	rfqLineIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if it.RFQItemID == nil || *it.RFQItemID == uuid.Nil {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联询价明细行，关联询价单的报价单禁止追加无源明细行", it.LineNo))
		}
		if _, ok := seen[*it.RFQItemID]; !ok {
			seen[*it.RFQItemID] = struct{}{}
			rfqLineIDs = append(rfqLineIDs, *it.RFQItemID)
		}
	}
	var rows []model.PurRFQItem
	if err := pgdb.DB(txCtx).Where("id IN ?", rfqLineIDs).Find(&rows).Error; err != nil {
		return err
	}
	rfqMap := make(map[uuid.UUID]model.PurRFQItem, len(rows))
	for _, r := range rows {
		rfqMap[r.ID] = r
	}
	for _, it := range items {
		ri, ok := rfqMap[*it.RFQItemID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的询价明细行不存在", it.LineNo))
		}
		if rfqID != nil && *rfqID != uuid.Nil && ri.RFQID != *rfqID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的询价明细行不属于当前询价单", it.LineNo))
		}
		if it.ItemID != ri.ItemID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游询价单第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, ri.LineNo))
		}
		if it.UnitID != ri.UnitID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游询价单第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, ri.LineNo))
		}
	}
	return nil
}

func (s *Service) CreateQuote(ctx context.Context, req SaveQuoteReq) (*QuoteDetailResp, error) {
	if req.SupplierID == uuid.Nil {
		return nil, httpx.BadRequest("供应商不能为空")
	}
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}

	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		rfqBillNo := ""
		if req.RFQID != nil && *req.RFQID != uuid.Nil {
			var rfq model.PurRFQ
			if err := db.Where("id = ?", *req.RFQID).First(&rfq).Error; err != nil {
				return httpx.NotFound("关联询价单不存在")
			}
			if rfq.Closed {
				return httpx.BadRequest("关联询价单已关闭，不允许录入报价")
			}
			if rfq.DocStatus != docstate.Approved {
				return httpx.BadRequest("关联询价单尚未审核发布，不允许录入报价")
			}
			if rfq.RFQStatus == RFQStatusAwarded {
				return httpx.BadRequest("关联询价单已完成定标，不允许再录入报价")
			}
			if rfq.AwardStatus == docstate.Pending {
				return httpx.BadRequest("关联询价单正在定标审批中，不允许再录入报价")
			}
			var existQuote model.PurQuote
			if err := db.Where("rfq_id = ? AND supplier_id = ?", *req.RFQID, req.SupplierID).First(&existQuote).Error; err == nil {
				return httpx.BadRequest(fmt.Sprintf("该供应商在此询价单下已有报价单（%s），请直接编辑或查看", existQuote.BillNo))
			}
			rfqBillNo = rfq.BillNo
		}

		billNo, err := s.nextCode(txCtx, billtype.PurQuote, "PQ")
		if err != nil {
			return err
		}
		today := time.Now().Truncate(24 * time.Hour)
		quoteDate := today
		if req.QuoteDate != nil && !req.QuoteDate.IsZero() {
			quoteDate = req.QuoteDate.Truncate(24 * time.Hour)
		}
		validFrom := quoteDate
		if req.ValidFrom != nil && !req.ValidFrom.IsZero() {
			validFrom = req.ValidFrom.Truncate(24 * time.Hour)
		}
		cur := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
		if cur == "" {
			cur = "CNY"
		}
		rate := req.ExchangeRate
		if !rate.IsPositive() {
			rate = money.One
		}
		taxIncl := true
		if req.TaxIncluded != nil {
			taxIncl = *req.TaxIncluded
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		head := model.PurQuote{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:       billNo,
			RFQID:        req.RFQID,
			RFQBillNo:    rfqBillNo,
			SupplierID:   req.SupplierID,
			QuoteDate:    quoteDate,
			ValidFrom:    validFrom,
			ValidTo:      req.ValidTo,
			CurrencyCode: cur,
			ExchangeRate: rate,
			TaxIncluded:  taxIncl,
			DocStatus:    docstate.Draft,
			QuoteStatus:  QuoteStatusDraft,
			Remark:       strings.TrimSpace(req.Remark),
			Version:      1,
		}
		items, totAmt, totTax, totAmtTax, baseAmt, baseAmtTax, err := s.buildQuoteItems(txCtx, head.ID, taxIncl, rate, req.Items)
		if err != nil {
			return err
		}
		if err := s.validateQuoteSourceConsistency(txCtx, head.RFQID, items); err != nil {
			return err
		}
		head.TotalAmount = totAmt
		head.TotalTaxAmount = totTax
		head.TotalAmountWithTax = totAmtTax
		head.BaseAmount = baseAmt
		head.BaseAmountWithTax = baseAmtTax

		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		// 即使暂存草稿也先关联到受邀供应商行，方便在询价单内直接看到草稿并继续编辑/确认
		if head.RFQID != nil && *head.RFQID != uuid.Nil {
			_ = db.Model(&model.PurRFQSupplier{}).
				Where("rfq_id = ? AND supplier_id = ? AND quote_id IS NULL", *head.RFQID, head.SupplierID).
				Update("quote_id", head.ID).Error
		}
		if req.AutoConfirm {
			if err := s.confirmQuoteInTx(txCtx, &head); err != nil {
				return err
			}
		}
		createdID = head.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuote(ctx, createdID)
}

func (s *Service) UpdateQuote(ctx context.Context, id uuid.UUID, req SaveQuoteReq) (*QuoteDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurQuote
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("供应商报价单不存在")
		}
		if head.QuoteStatus != QuoteStatusDraft && head.QuoteStatus != QuoteStatusRejected {
			return httpx.BadRequest("仅草稿或退回状态的报价单允许修改")
		}
		if head.RFQID != nil && *head.RFQID != uuid.Nil {
			var rfq model.PurRFQ
			if err := db.Where("id = ?", *head.RFQID).First(&rfq).Error; err == nil {
				if rfq.Closed {
					return httpx.BadRequest("关联询价单已关闭，不允许修改报价")
				}
				if rfq.RFQStatus == RFQStatusAwarded {
					return httpx.BadRequest("关联询价单已完成定标，不允许修改报价")
				}
				if rfq.AwardStatus == docstate.Pending {
					return httpx.BadRequest("关联询价单正在定标审批中，不允许修改报价")
				}
			}
		}
		cur := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
		if cur == "" {
			cur = head.CurrencyCode
		}
		rate := req.ExchangeRate
		if !rate.IsPositive() {
			rate = head.ExchangeRate
		}
		taxIncl := head.TaxIncluded
		if req.TaxIncluded != nil {
			taxIncl = *req.TaxIncluded
		}
		quoteDate := head.QuoteDate
		if req.QuoteDate != nil && !req.QuoteDate.IsZero() {
			quoteDate = req.QuoteDate.Truncate(24 * time.Hour)
		}
		validFrom := head.ValidFrom
		if req.ValidFrom != nil && !req.ValidFrom.IsZero() {
			validFrom = req.ValidFrom.Truncate(24 * time.Hour)
		}

		items, totAmt, totTax, totAmtTax, baseAmt, baseAmtTax, err := s.buildQuoteItems(txCtx, head.ID, taxIncl, rate, req.Items)
		if err != nil {
			return err
		}
		if err := s.validateQuoteSourceConsistency(txCtx, head.RFQID, items); err != nil {
			return err
		}
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"quote_date":            quoteDate,
			"valid_from":            validFrom,
			"valid_to":              req.ValidTo,
			"currency_code":         cur,
			"exchange_rate":         rate,
			"tax_included":          taxIncl,
			"total_amount":          totAmt,
			"total_tax_amount":      totTax,
			"total_amount_with_tax": totAmtTax,
			"base_amount":           baseAmt,
			"base_amount_with_tax":  baseAmtTax,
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
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if req.AutoConfirm {
			return s.confirmQuoteInTx(txCtx, &head)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuote(ctx, id)
}

func (s *Service) DeleteQuote(ctx context.Context, id uuid.UUID) error {
	var head model.PurQuote
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return httpx.NotFound("供应商报价单不存在")
	}
	if head.QuoteStatus != QuoteStatusDraft && head.QuoteStatus != QuoteStatusRejected {
		return httpx.BadRequest("仅草稿或退回状态的报价单允许删除")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurQuote, id); err != nil {
				return err
			}
		}
		db := pgdb.DB(txCtx)
		if head.RFQID != nil && *head.RFQID != uuid.Nil {
			_ = db.Model(&model.PurRFQSupplier{}).
				Where("rfq_id = ? AND quote_id = ?", *head.RFQID, id).
				Updates(map[string]any{"invite_status": RFQInviteInvited, "quote_id": nil, "quoted_at": nil}).Error
		}
		if err := db.Where("quote_id = ?", id).Delete(&model.PurQuoteItem{}).Error; err != nil {
			return err
		}
		return db.Delete(&head).Error
	})
}

// ConfirmQuote 确认供应商报价单：更新报价状态并回填询价单供应商报价状态与 bill_link 追溯链。
func (s *Service) ConfirmQuote(ctx context.Context, id uuid.UUID) (*QuoteDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurQuote
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("供应商报价单不存在")
		}
		if head.QuoteStatus != QuoteStatusDraft && head.QuoteStatus != QuoteStatusRejected {
			return httpx.BadRequest("当前报价单状态不允许确认")
		}
		return s.confirmQuoteInTx(txCtx, &head)
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuote(ctx, id)
}

func (s *Service) confirmQuoteInTx(txCtx context.Context, head *model.PurQuote) error {
	db := pgdb.DB(txCtx)
	if head.RFQID != nil && *head.RFQID != uuid.Nil {
		var rfq model.PurRFQ
		if err := db.Where("id = ?", *head.RFQID).First(&rfq).Error; err != nil {
			return httpx.NotFound("关联询价单不存在")
		}
		if rfq.Closed {
			return httpx.BadRequest("关联询价单已关闭，不允许确认报价")
		}
		if rfq.DocStatus != docstate.Approved {
			return httpx.BadRequest("关联询价单尚未审核发布，不允许确认报价")
		}
		if rfq.RFQStatus == RFQStatusAwarded {
			return httpx.BadRequest("关联询价单已完成定标，不允许再确认报价")
		}
		if rfq.AwardStatus == docstate.Pending {
			return httpx.BadRequest("关联询价单正在定标审批中，不允许再确认报价")
		}
	}

	now := time.Now()
	uid := currentUserID(txCtx)
	if err := db.Model(head).Updates(map[string]any{
		"doc_status":   docstate.Approved,
		"quote_status": QuoteStatusConfirmed,
		"approved_by":  uid,
		"approved_at":  now,
		"updated_by":   uid,
		"updated_at":   now,
		"version":      gorm.Expr("version + 1"),
	}).Error; err != nil {
		return err
	}

	// 若关联询价单，回填受邀供应商状态并推进询价单进入评标中（evaluating）
	if head.RFQID != nil && *head.RFQID != uuid.Nil {
		res := db.Model(&model.PurRFQSupplier{}).
			Where("rfq_id = ? AND supplier_id = ?", *head.RFQID, head.SupplierID).
			Updates(map[string]any{
				"invite_status": RFQInviteQuoted,
				"quote_id":      head.ID,
				"quoted_at":     now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// 供应商不在原受邀名单中时自动补充记录，保证比价统计一致
			_ = db.Create(&model.PurRFQSupplier{
				ID:           pgdb.NewID(),
				RFQID:        *head.RFQID,
				SupplierID:   head.SupplierID,
				InviteStatus: RFQInviteQuoted,
				QuoteID:      &head.ID,
				QuotedAt:     &now,
			}).Error
		}
		_ = db.Model(&model.PurRFQ{}).
			Where("id = ? AND rfq_status IN ?", *head.RFQID, []string{RFQStatusDraft, RFQStatusInquiring}).
			Updates(map[string]any{"rfq_status": RFQStatusEvaluating, "updated_at": now}).Error

		if s.bill != nil {
			var items []model.PurQuoteItem
			_ = db.Where("quote_id = ?", head.ID).Find(&items).Error
			links := make([]billapi.LinkInput, 0, len(items))
			for _, it := range items {
				srcLine := *head.RFQID
				if it.RFQItemID != nil && *it.RFQItemID != uuid.Nil {
					srcLine = *it.RFQItemID
				}
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.PurRFQ,
					SrcID:     *head.RFQID,
					SrcLineID: srcLine,
					TgtLineID: it.ID,
					Qty:       it.Qty,
					RuleCode:  "pur_rfq_to_quote",
					TraceOnly: true,
				})
			}
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurQuote, head.ID, docstate.Approved, links); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Service) RejectQuote(ctx context.Context, id uuid.UUID, reason string) (*QuoteDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurQuote
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("供应商报价单不存在")
		}
		if head.QuoteStatus != QuoteStatusConfirmed {
			return httpx.BadRequest("仅已确认状态的报价单允许退回")
		}
		if head.RFQID != nil && *head.RFQID != uuid.Nil {
			var rfq model.PurRFQ
			if err := db.Where("id = ?", *head.RFQID).First(&rfq).Error; err == nil {
				if rfq.Closed || rfq.RFQStatus == RFQStatusAwarded || rfq.AwardStatus == docstate.Pending {
					return httpx.BadRequest("关联询价单已定标、定标审批中或已关闭，不允许退回报价")
				}
			}
		}
		uid := currentUserID(txCtx)
		upd := map[string]any{
			"doc_status":   docstate.Rejected,
			"quote_status": QuoteStatusRejected,
			"updated_by":   uid,
			"updated_at":   time.Now(),
			"version":      gorm.Expr("version + 1"),
		}
		if r := strings.TrimSpace(reason); r != "" {
			upd["remark"] = r
		}
		if err := db.Model(&head).Updates(upd).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.PurQuote, head.ID, docstate.Rejected); err != nil {
				return err
			}
		}
		if head.RFQID != nil && *head.RFQID != uuid.Nil {
			_ = db.Model(&model.PurRFQSupplier{}).
				Where("rfq_id = ? AND supplier_id = ?", *head.RFQID, head.SupplierID).
				Updates(map[string]any{"invite_status": RFQInviteInvited, "quoted_at": nil}).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetQuote(ctx, id)
}
