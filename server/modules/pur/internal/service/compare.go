package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 货比三家比价矩阵（BuildCompareMatrix + 纯函数 EvaluateCompareMatrix）
// ============================================================================

type CompareMatrixSupplier struct {
	SupplierID   uuid.UUID       `json:"supplierId"`
	SupplierCode string          `json:"supplierCode"`
	SupplierName string          `json:"supplierName"`
	Grade        string          `json:"grade"`
	CreditScore  decimal.Decimal `json:"creditScore"`
	QuoteID      uuid.UUID       `json:"quoteId"`
	QuoteBillNo  string          `json:"quoteBillNo"`
	CurrencyCode string          `json:"currencyCode"`
}

type CompareMatrixCell struct {
	SupplierID           uuid.UUID        `json:"supplierId"`
	QuoteID              uuid.UUID        `json:"quoteId"`
	QuoteItemID          uuid.UUID        `json:"quoteItemId"`
	Present              bool             `json:"present"`
	Price                *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate              decimal.Decimal  `json:"taxRate"`
	PriceWithTax         *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount               *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount            *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax        *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays         int              `json:"leadTimeDays"`
	CompositeScore       decimal.Decimal  `json:"compositeScore"`
	IsLowestPrice        bool             `json:"isLowestPrice"`
	IsLowestPriceWithTax bool             `json:"isLowestPriceWithTax"`
	IsShortestLead       bool             `json:"isShortestLead"`
	IsRecommended        bool             `json:"isRecommended"`
}

type CompareMatrixRow struct {
	RfqItemID             uuid.UUID           `json:"rfqItemId"`
	LineNo                int                 `json:"lineNo"`
	ItemID                uuid.UUID           `json:"itemId"`
	ItemCode              string              `json:"itemCode"`
	ItemName              string              `json:"itemName"`
	Spec                  string              `json:"spec"`
	UnitID                uuid.UUID           `json:"unitId"`
	UnitName              string              `json:"unitName"`
	DemandQty             decimal.Decimal     `json:"demandQty"`
	RefPurPrice           *decimal.Decimal    `json:"refPurPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LowestPrice           *decimal.Decimal    `json:"lowestPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LowestPriceWithTax    *decimal.Decimal    `json:"lowestPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ShortestLeadDays      int                 `json:"shortestLeadDays"`
	RecommendedSupplierID *uuid.UUID          `json:"recommendedSupplierId,omitempty"`
	Cells                 []CompareMatrixCell `json:"cells"`
}

type CompareMatrixResp struct {
	RfqID        uuid.UUID               `json:"rfqId"`
	RfqBillNo    string                  `json:"rfqBillNo"`
	RfqTitle     string                  `json:"rfqTitle"`
	WeightPrice  decimal.Decimal         `json:"weightPrice"`
	WeightLead   decimal.Decimal         `json:"weightLead"`
	WeightCredit decimal.Decimal         `json:"weightCredit"`
	Suppliers    []CompareMatrixSupplier `json:"suppliers"`
	Rows         []CompareMatrixRow      `json:"rows"`
}

type matrixRowInput struct {
	RfqItemID   uuid.UUID
	LineNo      int
	ItemID      uuid.UUID
	ItemCode    string
	ItemName    string
	Spec        string
	UnitID      uuid.UUID
	UnitName    string
	DemandQty   decimal.Decimal
	RefPurPrice decimal.Decimal
}

type matrixQuoteCellInput struct {
	RfqItemID     uuid.UUID
	ItemID        uuid.UUID
	SupplierID    uuid.UUID
	QuoteID       uuid.UUID
	QuoteItemID   uuid.UUID
	Price         decimal.Decimal
	TaxRate       decimal.Decimal
	PriceWithTax  decimal.Decimal
	Amount        decimal.Decimal
	TaxAmount     decimal.Decimal
	AmountWithTax decimal.Decimal
	LeadTimeDays  int
}

// EvaluateCompareMatrix 纯函数：构建货比三家横向对比矩阵，自动标出最低未税价、最低含税价、最短交期、综合推荐分与推荐中标供应商。
func EvaluateCompareMatrix(
	rfqID uuid.UUID,
	rfqBillNo, rfqTitle string,
	suppliers []CompareMatrixSupplier,
	rows []matrixRowInput,
	quoteCells []matrixQuoteCellInput,
	wPrice, wLead, wCredit decimal.Decimal,
) *CompareMatrixResp {
	if wPrice.LessThanOrEqual(decimal.Zero) && wLead.LessThanOrEqual(decimal.Zero) && wCredit.LessThanOrEqual(decimal.Zero) {
		wPrice, wLead, wCredit = defaultWeightPrice, defaultWeightLead, defaultWeightCredit
	}

	supCredit := make(map[uuid.UUID]decimal.Decimal, len(suppliers))
	for _, s := range suppliers {
		supCredit[s.SupplierID] = s.CreditScore
	}

	// 索引：(rfqItemID, supplierID) -> cell；同时也支持按 (itemID, supplierID) 兜底匹配
	byRfqItem := make(map[string]matrixQuoteCellInput, len(quoteCells))
	byItem := make(map[string]matrixQuoteCellInput, len(quoteCells))
	for _, qc := range quoteCells {
		if qc.RfqItemID != uuid.Nil {
			byRfqItem[qc.RfqItemID.String()+"|"+qc.SupplierID.String()] = qc
		}
		byItem[qc.ItemID.String()+"|"+qc.SupplierID.String()] = qc
	}

	outRows := make([]CompareMatrixRow, 0, len(rows))
	for _, r := range rows {
		var minPrice, minPriceWithTax decimal.Decimal
		minLead := -1

		matched := make([]*matrixQuoteCellInput, len(suppliers))
		for idx, sup := range suppliers {
			key := r.RfqItemID.String() + "|" + sup.SupplierID.String()
			qc, ok := byRfqItem[key]
			if !ok {
				qc, ok = byItem[r.ItemID.String()+"|"+sup.SupplierID.String()]
			}
			if !ok {
				continue
			}
			c := qc
			matched[idx] = &c
			if c.Price.GreaterThan(decimal.Zero) && (minPrice.IsZero() || c.Price.LessThan(minPrice)) {
				minPrice = c.Price
			}
			if c.PriceWithTax.GreaterThan(decimal.Zero) && (minPriceWithTax.IsZero() || c.PriceWithTax.LessThan(minPriceWithTax)) {
				minPriceWithTax = c.PriceWithTax
			}
			if c.LeadTimeDays > 0 && (minLead < 0 || c.LeadTimeDays < minLead) {
				minLead = c.LeadTimeDays
			}
		}
		if minLead < 0 {
			minLead = 0
		}

		cells := make([]CompareMatrixCell, len(suppliers))
		bestIdx := -1
		var bestScore decimal.Decimal
		for idx, sup := range suppliers {
			mc := matched[idx]
			if mc == nil {
				cells[idx] = CompareMatrixCell{
					SupplierID: sup.SupplierID,
					QuoteID:    sup.QuoteID,
					Present:    false,
				}
				continue
			}
			score := CalcCompositeScore(mc.Price, minPrice, mc.LeadTimeDays, minLead, supCredit[sup.SupplierID], wPrice, wLead, wCredit)
			isLowestPrice := !minPrice.IsZero() && mc.Price.Equal(minPrice)
			isLowestTax := !minPriceWithTax.IsZero() && mc.PriceWithTax.Equal(minPriceWithTax)
			isShortestLead := minLead > 0 && mc.LeadTimeDays == minLead

			cells[idx] = CompareMatrixCell{
				SupplierID:           sup.SupplierID,
				QuoteID:              mc.QuoteID,
				QuoteItemID:          mc.QuoteItemID,
				Present:              true,
				Price:                decPtr(mc.Price),
				TaxRate:              mc.TaxRate,
				PriceWithTax:         decPtr(mc.PriceWithTax),
				Amount:               decPtr(mc.Amount),
				TaxAmount:            decPtr(mc.TaxAmount),
				AmountWithTax:        decPtr(mc.AmountWithTax),
				LeadTimeDays:         mc.LeadTimeDays,
				CompositeScore:       score,
				IsLowestPrice:        isLowestPrice,
				IsLowestPriceWithTax: isLowestTax,
				IsShortestLead:       isShortestLead,
			}
			if bestIdx < 0 ||
				score.GreaterThan(bestScore) ||
				(score.Equal(bestScore) && mc.PriceWithTax.LessThan(*cells[bestIdx].PriceWithTax)) {
				bestIdx = idx
				bestScore = score
			}
		}

		row := CompareMatrixRow{
			RfqItemID:        r.RfqItemID,
			LineNo:           r.LineNo,
			ItemID:           r.ItemID,
			ItemCode:         r.ItemCode,
			ItemName:         r.ItemName,
			Spec:             r.Spec,
			UnitID:           r.UnitID,
			UnitName:         r.UnitName,
			DemandQty:        r.DemandQty,
			ShortestLeadDays: minLead,
			Cells:            cells,
		}
		if r.RefPurPrice.GreaterThan(decimal.Zero) {
			row.RefPurPrice = decPtr(r.RefPurPrice)
		}
		if !minPrice.IsZero() {
			row.LowestPrice = decPtr(minPrice)
		}
		if !minPriceWithTax.IsZero() {
			row.LowestPriceWithTax = decPtr(minPriceWithTax)
		}
		if bestIdx >= 0 {
			row.Cells[bestIdx].IsRecommended = true
			sid := suppliers[bestIdx].SupplierID
			row.RecommendedSupplierID = &sid
		}
		outRows = append(outRows, row)
	}

	return &CompareMatrixResp{
		RfqID:        rfqID,
		RfqBillNo:    rfqBillNo,
		RfqTitle:     rfqTitle,
		WeightPrice:  wPrice,
		WeightLead:   wLead,
		WeightCredit: wCredit,
		Suppliers:    suppliers,
		Rows:         outRows,
	}
}

// BuildCompareMatrix 聚合指定 RFQ 的全部物料与全部已确认报价，生成横向比价矩阵并脱敏返回。
func (s *Service) BuildCompareMatrix(ctx context.Context, rfqID uuid.UUID) (*CompareMatrixResp, error) {
	if rfqID == uuid.Nil {
		return nil, httpx.BadRequest("rfqId 不能为空")
	}
	db := pgdb.DB(ctx)
	var rfq model.PurRFQ
	if err := db.Where("id = ?", rfqID).First(&rfq).Error; err != nil {
		return nil, err
	}
	var rfqItems []model.PurRFQItem
	if err := db.Where("rfq_id = ?", rfqID).Order("line_no ASC").Find(&rfqItems).Error; err != nil {
		return nil, err
	}
	var quotes []model.PurQuote
	if err := db.Where("rfq_id = ? AND quote_status = ?", rfqID, model.QuoteStatusConfirmed).Order("created_at ASC").Find(&quotes).Error; err != nil {
		return nil, err
	}

	itemIDs := make([]uuid.UUID, 0, len(rfqItems))
	for _, it := range rfqItems {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}

	quoteIDs := make([]uuid.UUID, 0, len(quotes))
	suppliers := make([]CompareMatrixSupplier, 0, len(quotes))
	quoteByID := make(map[uuid.UUID]model.PurQuote, len(quotes))
	for _, q := range quotes {
		quoteIDs = append(quoteIDs, q.ID)
		quoteByID[q.ID] = q
		ms := CompareMatrixSupplier{
			SupplierID:   q.SupplierID,
			QuoteID:      q.ID,
			QuoteBillNo:  q.BillNo,
			CurrencyCode: q.CurrencyCode,
		}
		if s.mdm != nil {
			if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, q.SupplierID); err == nil && p != nil {
				ms.SupplierCode = p.Code
				ms.SupplierName = p.Name
				ms.Grade = p.Grade
				ms.CreditScore = p.CreditScore
			}
		}
		suppliers = append(suppliers, ms)
	}

	var quoteItems []model.PurQuoteItem
	if len(quoteIDs) > 0 {
		if err := db.Where("quote_id IN ?", quoteIDs).Find(&quoteItems).Error; err != nil {
			return nil, err
		}
	}

	rowInputs := make([]matrixRowInput, 0, len(rfqItems))
	for _, it := range rfqItems {
		info := itemMap[it.ItemID]
		rowInputs = append(rowInputs, matrixRowInput{
			RfqItemID:   it.ID,
			LineNo:      it.LineNo,
			ItemID:      it.ItemID,
			ItemCode:    info.ItemCode,
			ItemName:    info.ItemName,
			Spec:        info.Spec,
			UnitID:      it.UnitID,
			UnitName:    info.BaseUnitName,
			DemandQty:   it.Qty,
			RefPurPrice: info.RefPurPrice,
		})
	}

	cellInputs := make([]matrixQuoteCellInput, 0, len(quoteItems))
	for _, qi := range quoteItems {
		q := quoteByID[qi.QuoteID]
		var rfqItemID uuid.UUID
		if qi.RfqItemID != nil {
			rfqItemID = *qi.RfqItemID
		}
		cellInputs = append(cellInputs, matrixQuoteCellInput{
			RfqItemID:     rfqItemID,
			ItemID:        qi.ItemID,
			SupplierID:    q.SupplierID,
			QuoteID:       qi.QuoteID,
			QuoteItemID:   qi.ID,
			Price:         qi.Price,
			TaxRate:       qi.TaxRate,
			PriceWithTax:  qi.PriceWithTax,
			Amount:        qi.Amount,
			TaxAmount:     qi.TaxAmount,
			AmountWithTax: qi.AmountWithTax,
			LeadTimeDays:  qi.LeadTimeDays,
		})
	}

	wPrice, wLead, wCredit := s.getCompareWeights(ctx)
	resp := EvaluateCompareMatrix(rfq.ID, rfq.BillNo, rfq.Title, suppliers, rowInputs, cellInputs, wPrice, wLead, wCredit)
	mask.Apply(ctx, resp)
	return resp, nil
}

// ============================================================================
// 比价定标单（pur_compare / pur_compare_item）+ 校验纯函数 + 审核沉淀价目表
// ============================================================================

// CompareAwardCheck 拆单中标与非最低价校验入参（纯函数可独立单测）。
type CompareAwardCheck struct {
	RfqItemID       uuid.UUID
	AwardQty        decimal.Decimal
	IsLowest        bool
	NonLowestReason string
}

// ValidateCompareAwards 纯函数：校验同一物料拆单中标总量 ∑ award_qty <= demand_qty。
func ValidateCompareAwards(demandMap map[uuid.UUID]decimal.Decimal, awards []CompareAwardCheck) error {
	if len(awards) == 0 {
		return httpx.BadRequest("中标明细不能为空")
	}
	sumByRfqItem := make(map[uuid.UUID]decimal.Decimal, len(demandMap))
	for _, a := range awards {
		demand, ok := demandMap[a.RfqItemID]
		if !ok {
			return httpx.BadRequest("中标行关联的询价物料行不存在")
		}
		if !a.AwardQty.GreaterThan(decimal.Zero) {
			return httpx.BadRequest("中标数量必须大于 0")
		}
		next := sumByRfqItem[a.RfqItemID].Add(a.AwardQty)
		if next.GreaterThan(demand) {
			return httpx.BadRequestKey("pur.error.award_qty_exceeded")
		}
		sumByRfqItem[a.RfqItemID] = next
	}
	return nil
}

// ValidateNonLowestAwards 纯函数：若存在非最低价中标行，强制校验填写非空理由与 override_lowest 权限。
func ValidateNonLowestAwards(awards []CompareAwardCheck, overrideReason string, canOverride bool) (bool, error) {
	hasNonLowest := false
	for _, a := range awards {
		if !a.IsLowest {
			hasNonLowest = true
			if strings.TrimSpace(a.NonLowestReason) == "" && strings.TrimSpace(overrideReason) == "" {
				return true, httpx.BadRequestKey("pur.error.non_lowest_reason_required")
			}
		}
	}
	if hasNonLowest && !canOverride {
		return true, httpx.ForbiddenKey("pur.error.non_lowest_perm_required")
	}
	return hasNonLowest, nil
}

func (s *Service) hasOverrideLowestPerm(ctx context.Context) bool {
	if s.overrideLowestPerm == "" {
		return false
	}
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return false
	}
	return sc.HasPerm(s.overrideLowestPerm)
}

type CompareQuery struct {
	BillNo    string
	RfqID     *uuid.UUID
	DocStatus string
	Page      int
	PageSize  int
}

type CompareItemReq struct {
	RfqItemID       uuid.UUID       `json:"rfqItemId" binding:"required"`
	ItemID          uuid.UUID       `json:"itemId"`
	UnitID          uuid.UUID       `json:"unitId"`
	AwardSupplierID uuid.UUID       `json:"awardSupplierId" binding:"required"`
	QuoteID         uuid.UUID       `json:"quoteId" binding:"required"`
	QuoteItemID     uuid.UUID       `json:"quoteItemId" binding:"required"`
	AwardQty        decimal.Decimal `json:"awardQty"`
	Price           decimal.Decimal `json:"price"`
	TaxRate         decimal.Decimal `json:"taxRate"`
	PriceWithTax    decimal.Decimal `json:"priceWithTax"`
	LeadTimeDays    int             `json:"leadTimeDays"`
	NonLowestReason string          `json:"nonLowestReason"`
	Remark          string          `json:"remark"`
}

type SaveCompareReq struct {
	BillDate        time.Time        `json:"billDate"`
	RfqID           uuid.UUID        `json:"rfqId" binding:"required"`
	SyncToPriceList bool             `json:"syncToPriceList"`
	OverrideReason  string           `json:"overrideReason"`
	Remark          string           `json:"remark"`
	Items           []CompareItemReq `json:"items" binding:"required,min=1"`
}

type CompareItemView struct {
	ID                uuid.UUID        `json:"id"`
	CompareID         uuid.UUID        `json:"compareId"`
	LineNo            int              `json:"lineNo"`
	RfqItemID         uuid.UUID        `json:"rfqItemId"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	DemandQty         decimal.Decimal  `json:"demandQty"`
	AwardSupplierID   uuid.UUID        `json:"awardSupplierId"`
	AwardSupplierName string           `json:"awardSupplierName,omitempty"`
	QuoteID           uuid.UUID        `json:"quoteId"`
	QuoteItemID       uuid.UUID        `json:"quoteItemId"`
	AwardQty          decimal.Decimal  `json:"awardQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays      int              `json:"leadTimeDays"`
	IsLowest          bool             `json:"isLowest"`
	NonLowestReason   string           `json:"nonLowestReason"`
	Remark            string           `json:"remark"`
}

type CompareView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	RfqID              uuid.UUID        `json:"rfqId"`
	RfqBillNo          string           `json:"rfqBillNo,omitempty"`
	RfqTitle           string           `json:"rfqTitle,omitempty"`
	DocStatus          string           `json:"docStatus"`
	SyncToPriceList    bool             `json:"syncToPriceList"`
	HasNonLowest       bool             `json:"hasNonLowest"`
	OverrideReason     string           `json:"overrideReason"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	// 已下推订单标识：由 source_compare_id 反查未作废采购订单，供前端展示“已下推”并阻止重复生成
	PushedOrderCount   int      `json:"pushedOrderCount"`
	PushedOrderBillNos []string `json:"pushedOrderBillNos,omitempty"`
}

type CompareDetailResp struct {
	CompareView
	Items []CompareItemView `json:"items"`
}

func toCompareView(c model.PurCompare) CompareView {
	return CompareView{
		ID:                 c.ID,
		BillNo:             c.BillNo,
		BillDate:           c.BillDate,
		RfqID:              c.RfqID,
		DocStatus:          c.DocStatus,
		SyncToPriceList:    c.SyncToPriceList,
		HasNonLowest:       c.HasNonLowest,
		OverrideReason:     c.OverrideReason,
		TotalAmount:        decPtr(c.TotalAmount),
		TotalTaxAmount:     decPtr(c.TotalTaxAmount),
		TotalAmountWithTax: decPtr(c.TotalAmountWithTax),
		Remark:             c.Remark,
		Version:            c.Version,
		ApprovedAt:         c.ApprovedAt,
		CreatedAt:          c.CreatedAt,
		UpdatedAt:          c.UpdatedAt,
	}
}

func (s *Service) enrichCompareViews(ctx context.Context, rows []model.PurCompare) ([]CompareView, error) {
	if len(rows) == 0 {
		return []CompareView{}, nil
	}
	rfqIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.RfqID != uuid.Nil {
			rfqIDs = append(rfqIDs, r.RfqID)
		}
	}
	rfqMap, err := s.loadRFQMap(ctx, rfqIDs)
	if err != nil {
		return nil, err
	}

	// 批量反查已下推的采购订单（source_compare_id → 未作废订单），用于列表“已下推”标识
	compareIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		compareIDs = append(compareIDs, r.ID)
	}
	var pushedOrders []model.PurOrder
	if err := pgdb.DB(ctx).
		Select("id", "bill_no", "source_compare_id", "doc_status").
		Where("source_compare_id IN ? AND doc_status <> ?", compareIDs, docstate.Voided).
		Order("bill_no ASC").
		Find(&pushedOrders).Error; err != nil {
		return nil, err
	}
	pushedByCompare := make(map[uuid.UUID][]string, len(pushedOrders))
	for _, po := range pushedOrders {
		if po.SourceCompareID == nil {
			continue
		}
		pushedByCompare[*po.SourceCompareID] = append(pushedByCompare[*po.SourceCompareID], po.BillNo)
	}

	out := make([]CompareView, 0, len(rows))
	for _, r := range rows {
		v := toCompareView(r)
		if rfq, ok := rfqMap[r.RfqID]; ok {
			v.RfqBillNo = rfq.BillNo
			v.RfqTitle = rfq.Title
		}
		if nos, ok := pushedByCompare[r.ID]; ok {
			v.PushedOrderCount = len(nos)
			v.PushedOrderBillNos = nos
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) ListCompares(ctx context.Context, q CompareQuery) ([]CompareView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurCompare{})
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.RfqID != nil && *q.RfqID != uuid.Nil {
		db = db.Where("rfq_id = ?", *q.RfqID)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurCompare
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out, err := s.enrichCompareViews(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetCompare(ctx context.Context, id uuid.UUID) (*CompareDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurCompare
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurCompareItem
	if err := db.Where("compare_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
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

	views, err := s.enrichCompareViews(ctx, []model.PurCompare{head})
	if err != nil {
		return nil, err
	}
	resp := &CompareDetailResp{
		CompareView: views[0],
		Items:       make([]CompareItemView, 0, len(items)),
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		supName := ""
		if s.mdm != nil {
			if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, it.AwardSupplierID); err == nil && p != nil {
				supName = p.Name
			}
		}
		resp.Items = append(resp.Items, CompareItemView{
			ID:                it.ID,
			CompareID:         it.CompareID,
			LineNo:            it.LineNo,
			RfqItemID:         it.RfqItemID,
			ItemID:            it.ItemID,
			ItemCode:          info.ItemCode,
			ItemName:          info.ItemName,
			Spec:              info.Spec,
			UnitID:            it.UnitID,
			UnitName:          info.BaseUnitName,
			DemandQty:         it.DemandQty,
			AwardSupplierID:   it.AwardSupplierID,
			AwardSupplierName: supName,
			QuoteID:           it.QuoteID,
			QuoteItemID:       it.QuoteItemID,
			AwardQty:          it.AwardQty,
			Price:             decPtr(it.Price),
			TaxRate:           it.TaxRate,
			PriceWithTax:      decPtr(it.PriceWithTax),
			Amount:            decPtr(it.Amount),
			TaxAmount:         decPtr(it.TaxAmount),
			AmountWithTax:     decPtr(it.AmountWithTax),
			LeadTimeDays:      it.LeadTimeDays,
			IsLowest:          it.IsLowest,
			NonLowestReason:   it.NonLowestReason,
			Remark:            it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) prepareCompareLines(ctx context.Context, compareID uuid.UUID, req SaveCompareReq) ([]model.PurCompareItem, pricing.DocResult, bool, error) {
	db := pgdb.DB(ctx)
	var rfqItems []model.PurRFQItem
	if err := db.Where("rfq_id = ?", req.RfqID).Find(&rfqItems).Error; err != nil {
		return nil, pricing.DocResult{}, false, err
	}
	if len(rfqItems) == 0 {
		return nil, pricing.DocResult{}, false, httpx.BadRequest("询价单无明细行")
	}
	rfqItemMap := make(map[uuid.UUID]model.PurRFQItem, len(rfqItems))
	demandMap := make(map[uuid.UUID]decimal.Decimal, len(rfqItems))
	for _, ri := range rfqItems {
		rfqItemMap[ri.ID] = ri
		demandMap[ri.ID] = ri.Qty
	}

	// 查询该 RFQ 下所有已确认报价，计算每行最低未税价
	var confirmedQuotes []model.PurQuote
	if err := db.Where("rfq_id = ? AND quote_status = ?", req.RfqID, model.QuoteStatusConfirmed).Find(&confirmedQuotes).Error; err != nil {
		return nil, pricing.DocResult{}, false, err
	}
	quoteIDs := make([]uuid.UUID, 0, len(confirmedQuotes))
	for _, q := range confirmedQuotes {
		quoteIDs = append(quoteIDs, q.ID)
	}
	var quoteItems []model.PurQuoteItem
	if len(quoteIDs) > 0 {
		if err := db.Where("quote_id IN ?", quoteIDs).Find(&quoteItems).Error; err != nil {
			return nil, pricing.DocResult{}, false, err
		}
	}
	quoteItemMap := make(map[uuid.UUID]model.PurQuoteItem, len(quoteItems))
	minPriceByRfqItem := make(map[uuid.UUID]decimal.Decimal)
	minPriceByItem := make(map[uuid.UUID]decimal.Decimal)
	for _, qi := range quoteItems {
		quoteItemMap[qi.ID] = qi
		if qi.RfqItemID != nil && *qi.RfqItemID != uuid.Nil {
			if cur, ok := minPriceByRfqItem[*qi.RfqItemID]; !ok || qi.Price.LessThan(cur) {
				minPriceByRfqItem[*qi.RfqItemID] = qi.Price
			}
		}
		if cur, ok := minPriceByItem[qi.ItemID]; !ok || qi.Price.LessThan(cur) {
			minPriceByItem[qi.ItemID] = qi.Price
		}
	}

	lineInputs := make([]pricing.LineInput, 0, len(req.Items))
	resolvedPrices := make([]decimal.Decimal, len(req.Items))
	resolvedTaxRates := make([]decimal.Decimal, len(req.Items))
	resolvedLeads := make([]int, len(req.Items))

	for i, it := range req.Items {
		if _, err := s.validateSupplierActive(ctx, it.AwardSupplierID); err != nil {
			return nil, pricing.DocResult{}, false, err
		}
		p := it.Price
		tr := it.TaxRate
		lead := it.LeadTimeDays
		if qi, ok := quoteItemMap[it.QuoteItemID]; ok {
			if p.IsZero() {
				p = qi.Price
			}
			if tr.IsZero() {
				tr = qi.TaxRate
			}
			if lead == 0 {
				lead = qi.LeadTimeDays
			}
		}
		resolvedPrices[i] = p
		resolvedTaxRates[i] = tr
		resolvedLeads[i] = lead
		lineInputs = append(lineInputs, pricing.LineInput{
			Qty:     it.AwardQty,
			Price:   p,
			TaxRate: tr,
		})
	}

	docRes, err := pricing.CalcDoc(pricing.DocInput{
		TaxIncluded:  false,
		ExchangeRate: money.One,
		Lines:        lineInputs,
	})
	if err != nil {
		return nil, pricing.DocResult{}, false, httpx.BadRequest("价税计算失败: " + err.Error())
	}

	checks := make([]CompareAwardCheck, 0, len(req.Items))
	items := make([]model.PurCompareItem, 0, len(req.Items))
	for i, it := range req.Items {
		ri, ok := rfqItemMap[it.RfqItemID]
		if !ok {
			return nil, pricing.DocResult{}, false, httpx.BadRequest("中标行关联的询价物料行不存在")
		}
		lr := docRes.Lines[i]
		minP, hasMin := minPriceByRfqItem[it.RfqItemID]
		if !hasMin {
			minP, hasMin = minPriceByItem[ri.ItemID]
		}
		isLowest := true
		if hasMin && minP.GreaterThan(decimal.Zero) && lr.Price.GreaterThan(minP) {
			isLowest = false
		}
		checks = append(checks, CompareAwardCheck{
			RfqItemID:       it.RfqItemID,
			AwardQty:        it.AwardQty,
			IsLowest:        isLowest,
			NonLowestReason: it.NonLowestReason,
		})
		itemID := it.ItemID
		if itemID == uuid.Nil {
			itemID = ri.ItemID
		}
		unitID := it.UnitID
		if unitID == uuid.Nil {
			unitID = ri.UnitID
		}
		items = append(items, model.PurCompareItem{
			ID:              pgdb.NewID(),
			CompareID:       compareID,
			LineNo:          i + 1,
			RfqItemID:       it.RfqItemID,
			ItemID:          itemID,
			UnitID:          unitID,
			DemandQty:       ri.Qty,
			AwardSupplierID: it.AwardSupplierID,
			QuoteID:         it.QuoteID,
			QuoteItemID:     it.QuoteItemID,
			AwardQty:        it.AwardQty,
			Price:           lr.Price,
			TaxRate:         lr.TaxRate,
			PriceWithTax:    lr.PriceWithTax,
			Amount:          lr.Amount,
			TaxAmount:       lr.TaxAmount,
			AmountWithTax:   lr.AmountWithTax,
			LeadTimeDays:    resolvedLeads[i],
			IsLowest:        isLowest,
			NonLowestReason: strings.TrimSpace(it.NonLowestReason),
			Remark:          strings.TrimSpace(it.Remark),
		})
	}

	if err := ValidateCompareAwards(demandMap, checks); err != nil {
		return nil, pricing.DocResult{}, false, err
	}
	hasNonLowest, err := ValidateNonLowestAwards(checks, req.OverrideReason, s.hasOverrideLowestPerm(ctx))
	if err != nil {
		return nil, pricing.DocResult{}, false, err
	}
	return items, docRes, hasNonLowest, nil
}

func (s *Service) CreateCompare(ctx context.Context, req SaveCompareReq) (*CompareDetailResp, error) {
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}
	var id uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.PurCompare, "CMP")
		if err != nil {
			return err
		}
		cmpID := pgdb.NewID()
		items, docRes, hasNonLowest, err := s.prepareCompareLines(txCtx, cmpID, req)
		if err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		head := model.PurCompare{
			BaseModel: pgdb.BaseModel{
				ID:        cmpID,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:             billNo,
			BillDate:           billDate,
			RfqID:              req.RfqID,
			DocStatus:          docstate.Draft,
			SyncToPriceList:    req.SyncToPriceList,
			HasNonLowest:       hasNonLowest,
			OverrideReason:     strings.TrimSpace(req.OverrideReason),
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
	return s.GetCompare(ctx, id)
}

func (s *Service) UpdateCompare(ctx context.Context, id uuid.UUID, req SaveCompareReq) (*CompareDetailResp, error) {
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurCompare
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanEdit(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		items, docRes, hasNonLowest, err := s.prepareCompareLines(txCtx, head.ID, req)
		if err != nil {
			return err
		}
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":             billDate,
			"rfq_id":                req.RfqID,
			"sync_to_price_list":    req.SyncToPriceList,
			"has_non_lowest":        hasNonLowest,
			"override_reason":       strings.TrimSpace(req.OverrideReason),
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
		if err := db.Where("compare_id = ?", head.ID).Delete(&model.PurCompareItem{}).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetCompare(ctx, id)
}

func (s *Service) DeleteCompare(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurCompare
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		return db.Delete(&head).Error
	})
}

func (s *Service) AuditCompare(ctx context.Context, id uuid.UUID) (*CompareDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurCompare
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.DocStatus != docstate.Draft && head.DocStatus != docstate.Pending {
			return httpx.BadRequestKey("pur.error.doc_not_auditable")
		}
		var items []model.PurCompareItem
		if err := db.Where("compare_id = ?", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return err
		}

		// 审核前二次校验非最低价权限与理由
		checks := make([]CompareAwardCheck, 0, len(items))
		for _, it := range items {
			checks = append(checks, CompareAwardCheck{
				RfqItemID:       it.RfqItemID,
				AwardQty:        it.AwardQty,
				IsLowest:        it.IsLowest,
				NonLowestReason: it.NonLowestReason,
			})
		}
		if _, err := ValidateNonLowestAwards(checks, head.OverrideReason, s.hasOverrideLowestPerm(txCtx)); err != nil {
			return err
		}

		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"doc_status":  docstate.Approved,
			"approved_by": uid,
			"approved_at": &now,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 若勾选同步沉淀至采购价目表，在同事务内按中标供应商自动生成/更新已审核 pur_price_list
		if head.SyncToPriceList && len(items) > 0 {
			if err := s.syncCompareToPriceListTx(txCtx, head, items, uid, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetCompare(ctx, id)
}

func (s *Service) syncCompareToPriceListTx(txCtx context.Context, cmp model.PurCompare, items []model.PurCompareItem, uid *uuid.UUID, now time.Time) error {
	db := pgdb.DB(txCtx)
	bySup := make(map[uuid.UUID][]model.PurCompareItem)
	supOrder := make([]uuid.UUID, 0)
	for _, it := range items {
		if _, ok := bySup[it.AwardSupplierID]; !ok {
			supOrder = append(supOrder, it.AwardSupplierID)
		}
		bySup[it.AwardSupplierID] = append(bySup[it.AwardSupplierID], it)
	}
	sort.Slice(supOrder, func(i, j int) bool { return supOrder[i].String() < supOrder[j].String() })

	effFrom := cmp.BillDate.Truncate(24 * time.Hour)
	for _, supID := range supOrder {
		supItems := bySup[supID]
		// 查找同供应商已审核且生效中的价目表；若存在则更新对应物料价格，否则新建已审核价目表
		var existing model.PurPriceList
		err := db.Where("supplier_id = ? AND doc_status = ? AND effective_from <= ? AND (effective_to IS NULL OR effective_to >= ?)",
			supID, docstate.Approved, effFrom, effFrom).
			Order("effective_from DESC").
			First(&existing).Error
		if err == nil {
			var maxLine int
			db.Model(&model.PurPriceListItem{}).Where("price_list_id = ?", existing.ID).Select("COALESCE(MAX(line_no), 0)").Scan(&maxLine)
			for _, ci := range supItems {
				var pli model.PurPriceListItem
				findErr := db.Where("price_list_id = ? AND item_id = ? AND min_qty = 0", existing.ID, ci.ItemID).First(&pli).Error
				if findErr == nil {
					if err := db.Model(&pli).Updates(map[string]any{
						"price":          ci.Price,
						"tax_rate":       ci.TaxRate,
						"price_with_tax": ci.PriceWithTax,
						"lead_time_days": ci.LeadTimeDays,
						"remark":         fmt.Sprintf("比价定标 %s 沉淀更新", cmp.BillNo),
					}).Error; err != nil {
						return err
					}
				} else if findErr == gorm.ErrRecordNotFound {
					maxLine++
					if err := db.Create(&model.PurPriceListItem{
						ID:           pgdb.NewID(),
						PriceListID:  existing.ID,
						LineNo:       maxLine,
						ItemID:       ci.ItemID,
						UnitID:       ci.UnitID,
						MinQty:       decimal.Zero,
						Price:        ci.Price,
						TaxRate:      ci.TaxRate,
						PriceWithTax: ci.PriceWithTax,
						LeadTimeDays: ci.LeadTimeDays,
						Remark:       fmt.Sprintf("比价定标 %s 沉淀", cmp.BillNo),
					}).Error; err != nil {
						return err
					}
				} else {
					return findErr
				}
			}
			continue
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}

		// 新建已审核价目表
		billNo, err := s.nextCode(txCtx, billtype.PurPriceList, "PPL")
		if err != nil {
			return err
		}
		plID := pgdb.NewID()
		pl := model.PurPriceList{
			BaseModel: pgdb.BaseModel{
				ID:        plID,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:        billNo,
			SupplierID:    supID,
			CurrencyCode:  "CNY",
			TaxIncluded:   false,
			EffectiveFrom: effFrom,
			DocStatus:     docstate.Approved,
			Remark:        fmt.Sprintf("由比价定标单 %s 审核自动沉淀", cmp.BillNo),
			Version:       1,
			ApprovedBy:    uid,
			ApprovedAt:    &now,
		}
		plItems := make([]model.PurPriceListItem, 0, len(supItems))
		for idx, ci := range supItems {
			plItems = append(plItems, model.PurPriceListItem{
				ID:           pgdb.NewID(),
				PriceListID:  plID,
				LineNo:       idx + 1,
				ItemID:       ci.ItemID,
				UnitID:       ci.UnitID,
				MinQty:       decimal.Zero,
				Price:        ci.Price,
				TaxRate:      ci.TaxRate,
				PriceWithTax: ci.PriceWithTax,
				LeadTimeDays: ci.LeadTimeDays,
				Remark:       fmt.Sprintf("比价定标 %s 沉淀", cmp.BillNo),
			})
		}
		if err := db.Create(&pl).Error; err != nil {
			return err
		}
		if err := db.Create(&plItems).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) UnauditCompare(ctx context.Context, id uuid.UUID) (*CompareDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurCompare
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanUnaudit(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_unauditable")
		}
		if s.bill != nil {
			hasDown, err := s.bill.HasActiveDownstream(txCtx, billtype.PurCompare, head.ID)
			if err != nil {
				return err
			}
			if hasDown {
				return httpx.BadRequestKey("pur.error.has_downstream")
			}
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetCompare(ctx, id)
}
