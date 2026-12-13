package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/modules/sal/model"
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
	"gorm.io/gorm/clause"
)

// ============================================================================
// 商机管理（sal_opportunity）：阶段推进、加权预测、利润预览、赢单转化下推报价/订单
// ============================================================================

type OpportunityFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	Stage      string
	Page       int
	PageSize   int
}

type OpportunityItemReq struct {
	ItemID          uuid.UUID       `json:"itemId"`
	UnitID          uuid.UUID       `json:"unitId"`
	Qty             decimal.Decimal `json:"qty"`
	EstPrice        decimal.Decimal `json:"estPrice"`
	TaxRate         decimal.Decimal `json:"taxRate"`
	EstPriceWithTax decimal.Decimal `json:"estPriceWithTax"`
	ExpectedDate    *time.Time      `json:"expectedDate"`
	Remark          string          `json:"remark"`
}

type SaveOpportunityReq struct {
	BillDate          time.Time            `json:"billDate"`
	Title             string               `json:"title"`
	CustomerID        uuid.UUID            `json:"customerId"`
	OwnerID           *uuid.UUID           `json:"ownerId"`
	DeptID            *uuid.UUID           `json:"deptId"`
	Stage             string               `json:"stage"`
	WinProb           *decimal.Decimal     `json:"winProb"`
	ExpectedCloseDate *time.Time           `json:"expectedCloseDate"`
	CurrencyCode      string               `json:"currencyCode"`
	ExchangeRate      decimal.Decimal      `json:"exchangeRate"`
	TaxIncluded       bool                 `json:"taxIncluded"`
	Remark            string               `json:"remark"`
	Items             []OpportunityItemReq `json:"items"`
}

type AdvanceStageReq struct {
	Stage      string           `json:"stage"`
	WinProb    *decimal.Decimal `json:"winProb"`
	LossReason string           `json:"lossReason"`
}

type OpportunityItemDTO struct {
	ID               uuid.UUID        `json:"id"`
	OpportunityID    uuid.UUID        `json:"opportunityId"`
	LineNo           int              `json:"lineNo"`
	ItemID           uuid.UUID        `json:"itemId"`
	ItemCode         string           `json:"itemCode,omitempty"`
	ItemName         string           `json:"itemName,omitempty"`
	Spec             string           `json:"spec,omitempty"`
	UnitID           uuid.UUID        `json:"unitId"`
	UnitName         string           `json:"unitName,omitempty"`
	Qty              decimal.Decimal  `json:"qty"`
	BaseQty          decimal.Decimal  `json:"baseQty"`
	PlannedQty       decimal.Decimal  `json:"plannedQty"`
	LinkedQty        decimal.Decimal  `json:"linkedQty"`
	ExecutedQty      decimal.Decimal  `json:"executedQty"`
	EstPrice         *decimal.Decimal `json:"estPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate          decimal.Decimal  `json:"taxRate"`
	EstPriceWithTax  *decimal.Decimal `json:"estPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstAmount        *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstTaxAmount     *decimal.Decimal `json:"estTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstAmountWithTax *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ExpectedDate     *time.Time       `json:"expectedDate,omitempty"`
	Closed           bool             `json:"closed"`
	Remark           string           `json:"remark"`
}

type OpportunityDTO struct {
	ID                    uuid.UUID            `json:"id"`
	BillNo                string               `json:"billNo"`
	BillDate              time.Time            `json:"billDate"`
	Title                 string               `json:"title"`
	CustomerID            uuid.UUID            `json:"customerId"`
	CustomerCode          string               `json:"customerCode,omitempty"`
	CustomerName          string               `json:"customerName,omitempty"`
	OwnerID               *uuid.UUID           `json:"ownerId,omitempty"`
	DeptID                *uuid.UUID           `json:"deptId,omitempty"`
	Stage                 string               `json:"stage"`
	WinProb               decimal.Decimal      `json:"winProb"`
	CanPrePlan            bool                 `json:"canPrePlan"`
	ExpectedCloseDate     *time.Time           `json:"expectedCloseDate,omitempty"`
	CurrencyCode          string               `json:"currencyCode"`
	ExchangeRate          decimal.Decimal      `json:"exchangeRate"`
	TaxIncluded           bool                 `json:"taxIncluded"`
	PlanTrackNo           string               `json:"planTrackNo"`
	LossReason            string               `json:"lossReason"`
	TotalQty              decimal.Decimal      `json:"totalQty"`
	TotalAmount           *decimal.Decimal     `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount        *decimal.Decimal     `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax    *decimal.Decimal     `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	WeightedAmount        *decimal.Decimal     `json:"weightedAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	WeightedAmountWithTax *decimal.Decimal     `json:"weightedAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstCost               *decimal.Decimal     `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstProfit             *decimal.Decimal     `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate         *decimal.Decimal     `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	ExecStatus            string               `json:"execStatus"`
	Closed                bool                 `json:"closed"`
	Remark                string               `json:"remark"`
	Version               int                  `json:"version"`
	CreatedAt             time.Time            `json:"createdAt"`
	Items                 []OpportunityItemDTO `json:"items,omitempty"`
}

// CalcOpportunityWeighted 纯函数：根据商机总金额与赢单概率计算加权预测金额。
func CalcOpportunityWeighted(totalAmt, totalAmtWithTax, winProb decimal.Decimal) (weightedAmt, weightedAmtWithTax decimal.Decimal) {
	ratio := winProb.Div(hundred)
	return money.RoundAmount(totalAmt.Mul(ratio)), money.RoundAmount(totalAmtWithTax.Mul(ratio))
}

func validOppStage(stage string) bool {
	switch stage {
	case salapi.OppStageLead, salapi.OppStageQualified, salapi.OppStageProposal,
		salapi.OppStageNegotiation, salapi.OppStageWon, salapi.OppStageLost:
		return true
	}
	return false
}

func (s *Service) ListOpportunities(ctx context.Context, f OpportunityFilter) ([]OpportunityDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.SalOpportunity{})
	if kw := strings.TrimSpace(f.BillNo); kw != "" {
		q = q.Where("bill_no ILIKE ? OR title ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if f.CustomerID != nil && *f.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *f.CustomerID)
	}
	if st := strings.TrimSpace(f.Stage); st != "" {
		q = q.Where("stage = ?", st)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalOpportunity
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]OpportunityDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toOpportunityDTO(ctx, &r, false)
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetOpportunity(ctx context.Context, id uuid.UUID) (*OpportunityDTO, error) {
	var row model.SalOpportunity
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("商机不存在")
		}
		return nil, err
	}
	dto := s.toOpportunityDTO(ctx, &row, true)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

func (s *Service) CreateOpportunity(ctx context.Context, req SaveOpportunityReq) (*OpportunityDTO, error) {
	if err := validateOpportunityReq(req); err != nil {
		return nil, err
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.SalOpportunity, "OPP")
		if err != nil {
			return err
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		stage := strings.TrimSpace(req.Stage)
		if stage == "" {
			stage = salapi.OppStageLead
		}
		winProb := salapi.DefaultStageWinProb(stage)
		if req.WinProb != nil {
			winProb = *req.WinProb
		}
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = time.Now().Truncate(24 * time.Hour)
		}

		hdr := model.SalOpportunity{
			BillNo:            billNo,
			BillDate:          billDate,
			Title:             strings.TrimSpace(req.Title),
			CustomerID:        req.CustomerID,
			OwnerID:           req.OwnerID,
			DeptID:            req.DeptID,
			Stage:             stage,
			WinProb:           winProb,
			ExpectedCloseDate: req.ExpectedCloseDate,
			CurrencyCode:      cur,
			ExchangeRate:      rate,
			TaxIncluded:       req.TaxIncluded,
			PlanTrackNo:       billNo,
			ExecStatus:        docstate.ExecNone,
			Remark:            strings.TrimSpace(req.Remark),
		}
		if hdr.OwnerID == nil {
			hdr.OwnerID = currentUserID(txCtx)
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items, totals, err := s.buildOpportunityItems(txCtx, hdr.ID, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		wAmt, wAmtTax := CalcOpportunityWeighted(totals.AmountLocal, totals.AmountWithTaxLocal, winProb)
		estCost, estProfit, estMargin := s.estimateMarginQuick(txCtx, req.CustomerID, cur, rate, req.TaxIncluded, itemsToOppPreviewLines(items))
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"total_qty":                totals.TotalQty,
			"total_amount":             totals.Amount,
			"total_tax_amount":         totals.TaxAmount,
			"total_amount_with_tax":    totals.AmountWithTax,
			"weighted_amount":          wAmt,
			"weighted_amount_with_tax": wAmtTax,
			"est_cost":                 estCost,
			"est_profit":               estProfit,
			"est_margin_rate":          estMargin,
		}).Error; err != nil {
			return err
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOpportunity(ctx, createdID)
}

func (s *Service) UpdateOpportunity(ctx context.Context, id uuid.UUID, req SaveOpportunityReq) (*OpportunityDTO, error) {
	if err := validateOpportunityReq(req); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOpportunity
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("商机不存在")
			}
			return err
		}
		if hdr.Closed {
			return httpx.BadRequest("已关闭的商机不可编辑")
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		stage := strings.TrimSpace(req.Stage)
		if stage == "" {
			stage = hdr.Stage
		}
		winProb := hdr.WinProb
		if req.WinProb != nil {
			winProb = *req.WinProb
		} else if stage != hdr.Stage {
			winProb = salapi.DefaultStageWinProb(stage)
		}
		if err := pgdb.DB(txCtx).Where("opportunity_id = ?", id).Delete(&model.SalOpportunityItem{}).Error; err != nil {
			return err
		}
		items, totals, err := s.buildOpportunityItems(txCtx, id, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		wAmt, wAmtTax := CalcOpportunityWeighted(totals.AmountLocal, totals.AmountWithTaxLocal, winProb)
		estCost, estProfit, estMargin := s.estimateMarginQuick(txCtx, req.CustomerID, cur, rate, req.TaxIncluded, itemsToOppPreviewLines(items))
		return pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"bill_date":                req.BillDate,
			"title":                    strings.TrimSpace(req.Title),
			"customer_id":              req.CustomerID,
			"owner_id":                 req.OwnerID,
			"dept_id":                  req.DeptID,
			"stage":                    stage,
			"win_prob":                 winProb,
			"expected_close_date":      req.ExpectedCloseDate,
			"currency_code":            cur,
			"exchange_rate":            rate,
			"tax_included":             req.TaxIncluded,
			"total_qty":                totals.TotalQty,
			"total_amount":             totals.Amount,
			"total_tax_amount":         totals.TaxAmount,
			"total_amount_with_tax":    totals.AmountWithTax,
			"weighted_amount":          wAmt,
			"weighted_amount_with_tax": wAmtTax,
			"est_cost":                 estCost,
			"est_profit":               estProfit,
			"est_margin_rate":          estMargin,
			"remark":                   strings.TrimSpace(req.Remark),
			"version":                  hdr.Version + 1,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetOpportunity(ctx, id)
}

func (s *Service) DeleteOpportunity(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOpportunity
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("商机不存在")
			}
			return err
		}
		if s.bill != nil {
			if has, err := s.bill.HasActiveDownstream(txCtx, billtype.SalOpportunity, id); err != nil {
				return err
			} else if has {
				return httpx.BadRequest("该商机已关联下游报价或订单，不可删除")
			}
		}
		if err := pgdb.DB(txCtx).Where("opportunity_id = ?", id).Delete(&model.SalOpportunityItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

// AdvanceOpportunityStage 推进商机阶段并重算加权预测金额；丢单时记录丢单原因并标记关闭。
func (s *Service) AdvanceOpportunityStage(ctx context.Context, id uuid.UUID, req AdvanceStageReq) (*OpportunityDTO, error) {
	stage := strings.TrimSpace(req.Stage)
	if !validOppStage(stage) {
		return nil, httpx.BadRequest("无效的商机阶段: " + stage)
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOpportunity
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("商机不存在")
			}
			return err
		}
		winProb := salapi.DefaultStageWinProb(stage)
		if req.WinProb != nil && stage != salapi.OppStageWon && stage != salapi.OppStageLost {
			winProb = *req.WinProb
		}
		baseAmt := money.RoundAmount(hdr.TotalAmount.Mul(hdr.ExchangeRate))
		baseAmtTax := money.RoundAmount(hdr.TotalAmountWithTax.Mul(hdr.ExchangeRate))
		wAmt, wAmtTax := CalcOpportunityWeighted(baseAmt, baseAmtTax, winProb)
		updates := map[string]any{
			"stage":                    stage,
			"win_prob":                 winProb,
			"weighted_amount":          wAmt,
			"weighted_amount_with_tax": wAmtTax,
			"version":                  hdr.Version + 1,
		}
		if stage == salapi.OppStageLost {
			now := time.Now()
			updates["loss_reason"] = strings.TrimSpace(req.LossReason)
			updates["closed"] = true
			updates["closed_at"] = &now
			updates["closed_by"] = currentUserID(txCtx)
			updates["close_reason"] = "商机丢单: " + strings.TrimSpace(req.LossReason)
		}
		return pgdb.DB(txCtx).Model(&hdr).Updates(updates).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetOpportunity(ctx, id)
}

// PushOpportunityToQuotation 商机下推生成销售报价单草稿（自动建立 bill_link）。
func (s *Service) PushOpportunityToQuotation(ctx context.Context, oppID uuid.UUID) (*QuotationDTO, error) {
	var opp model.SalOpportunity
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&opp, "id = ?", oppID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("商机不存在")
		}
		return nil, err
	}
	if opp.Stage == salapi.OppStageLost || opp.Closed {
		return nil, httpx.BadRequest("已丢单或关闭的商机不可转化报价")
	}
	if len(opp.Items) == 0 {
		return nil, httpx.BadRequest("商机没有明细行")
	}
	now := time.Now().Truncate(24 * time.Hour)
	qItems := make([]QuotationItemReq, 0, len(opp.Items))
	for _, it := range opp.Items {
		if it.Closed {
			continue
		}
		srcType := billtype.SalOpportunity
		srcID := opp.ID
		srcLineID := it.ID
		qItems = append(qItems, QuotationItemReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			Price:        it.EstPrice,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.EstPriceWithTax,
			DeliveryDate: it.ExpectedDate,
			SrcType:      srcType,
			SrcID:        &srcID,
			SrcLineID:    &srcLineID,
			Remark:       it.Remark,
		})
	}
	return s.CreateQuotation(ctx, SaveQuotationReq{
		BillDate:      now,
		CustomerID:    opp.CustomerID,
		OwnerID:       opp.OwnerID,
		DeptID:        opp.DeptID,
		SourceOppID:   &opp.ID,
		ValidFrom:     now,
		ValidTo:       now.AddDate(0, 0, 30),
		CurrencyCode:  opp.CurrencyCode,
		ExchangeRate:  opp.ExchangeRate,
		TaxIncluded:   opp.TaxIncluded,
		SourceChannel: docstate.ChannelPush,
		Remark:        "由商机 " + opp.BillNo + " 转化生成",
		Items:         qItems,
	})
}

// PushOpportunityToOrder 商机赢单转化下推销售订单草稿（自动过户 plan_track_no 与建立 bill_link）。
func (s *Service) PushOpportunityToOrder(ctx context.Context, oppID uuid.UUID) (*OrderDTO, error) {
	var opp model.SalOpportunity
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&opp, "id = ?", oppID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("商机不存在")
		}
		return nil, err
	}
	if opp.Stage == salapi.OppStageLost || opp.Closed {
		return nil, httpx.BadRequest("已丢单或关闭的商机不可下推订单")
	}
	if len(opp.Items) == 0 {
		return nil, httpx.BadRequest("商机没有明细行")
	}
	now := time.Now().Truncate(24 * time.Hour)
	oItems := make([]OrderItemReq, 0, len(opp.Items))
	for _, it := range opp.Items {
		if it.Closed {
			continue
		}
		srcID := opp.ID
		srcLineID := it.ID
		oItems = append(oItems, OrderItemReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			Price:        it.EstPrice,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.EstPriceWithTax,
			ExpectedDate: it.ExpectedDate,
			SrcType:      billtype.SalOpportunity,
			SrcID:        &srcID,
			SrcLineID:    &srcLineID,
			Remark:       it.Remark,
		})
	}
	// 自动推进商机至赢单
	if opp.Stage != salapi.OppStageWon {
		_, _ = s.AdvanceOpportunityStage(ctx, opp.ID, AdvanceStageReq{Stage: salapi.OppStageWon})
	}
	return s.CreateOrder(ctx, SaveOrderReq{
		BillDate:      now,
		CustomerID:    opp.CustomerID,
		OwnerID:       opp.OwnerID,
		DeptID:        opp.DeptID,
		CurrencyCode:  opp.CurrencyCode,
		ExchangeRate:  opp.ExchangeRate,
		TaxIncluded:   opp.TaxIncluded,
		ExpectedDate:  opp.ExpectedCloseDate,
		SourceOppID:   &opp.ID,
		PlanTrackNo:   opp.PlanTrackNo,
		SourceChannel: docstate.ChannelPush,
		Remark:        "由商机 " + opp.BillNo + " 赢单转化",
		Items:         oItems,
	})
}

type oppTotals struct {
	TotalQty decimal.Decimal
	pricing.DocResult
}

func (s *Service) buildOpportunityItems(ctx context.Context, hdrID uuid.UUID, taxIncluded bool, rate decimal.Decimal, reqs []OpportunityItemReq) ([]model.SalOpportunityItem, oppTotals, error) {
	items := make([]model.SalOpportunityItem, 0, len(reqs))
	lineResults := make([]pricing.LineResult, 0, len(reqs))
	totalQty := decimal.Zero
	for i, it := range reqs {
		baseQty, err := s.convertBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, oppTotals{}, err
		}
		lr := calcPricingLine(it.Qty, it.EstPrice, it.EstPriceWithTax, it.TaxRate, decimal.Zero, taxIncluded, rate)
		lineResults = append(lineResults, lr)
		totalQty = totalQty.Add(it.Qty)
		items = append(items, model.SalOpportunityItem{
			OpportunityID:    hdrID,
			LineNo:           i + 1,
			ItemID:           it.ItemID,
			UnitID:           it.UnitID,
			Qty:              it.Qty,
			BaseQty:          baseQty,
			EstPrice:         lr.Price,
			TaxRate:          it.TaxRate,
			EstPriceWithTax:  lr.PriceWithTax,
			EstAmount:        lr.Amount,
			EstTaxAmount:     lr.TaxAmount,
			EstAmountWithTax: lr.AmountWithTax,
			ExpectedDate:     it.ExpectedDate,
			Remark:           strings.TrimSpace(it.Remark),
		})
	}
	return items, oppTotals{TotalQty: totalQty, DocResult: sumPricingLines(lineResults)}, nil
}

func itemsToOppPreviewLines(items []model.SalOpportunityItem) []salapi.PreviewLineReq {
	out := make([]salapi.PreviewLineReq, 0, len(items))
	for _, it := range items {
		out = append(out, salapi.PreviewLineReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			Price:        it.EstPrice,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.EstPriceWithTax,
		})
	}
	return out
}

func (s *Service) estimateMarginQuick(ctx context.Context, customerID uuid.UUID, cur string, rate decimal.Decimal, taxIncluded bool, lines []salapi.PreviewLineReq) (cost, profit, margin decimal.Decimal) {
	cid := customerID
	prev, err := s.computePreviewRaw(ctx, salapi.PreviewReq{
		CustomerID:   &cid,
		CurrencyCode: cur,
		ExchangeRate: rate,
		TaxIncluded:  taxIncluded,
		Lines:        lines,
	})
	if err != nil || prev == nil {
		return decimal.Zero, decimal.Zero, decimal.Zero
	}
	if prev.EstCost != nil {
		cost = *prev.EstCost
	}
	if prev.EstGrossProfit != nil {
		profit = *prev.EstGrossProfit
	}
	if prev.EstGrossMargin != nil {
		margin = *prev.EstGrossMargin
	}
	return cost, profit, margin
}

func validateOpportunityReq(req SaveOpportunityReq) error {
	if strings.TrimSpace(req.Title) == "" {
		return httpx.BadRequest("商机名称不能为空")
	}
	if req.CustomerID == uuid.Nil {
		return httpx.BadRequest("客户不能为空")
	}
	if req.Stage != "" && !validOppStage(req.Stage) {
		return httpx.BadRequest("无效的商机阶段")
	}
	if len(req.Items) == 0 {
		return httpx.BadRequest("商机至少需要一条需求物料明细")
	}
	for i, it := range req.Items {
		if it.ItemID == uuid.Nil || !it.Qty.IsPositive() {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行物料与数量不能为空")
		}
	}
	return nil
}

func (s *Service) toOpportunityDTO(ctx context.Context, hdr *model.SalOpportunity, withItems bool) OpportunityDTO {
	minPlanProb := defaultMinOppPlanProb
	if s.bill != nil {
		minPlanProb = s.bill.GetDecimal(ctx, "sal.opp.min_prob_for_plan", defaultMinOppPlanProb)
	}
	dto := OpportunityDTO{
		ID:                    hdr.ID,
		BillNo:                hdr.BillNo,
		BillDate:              hdr.BillDate,
		Title:                 hdr.Title,
		CustomerID:            hdr.CustomerID,
		OwnerID:               hdr.OwnerID,
		DeptID:                hdr.DeptID,
		Stage:                 hdr.Stage,
		WinProb:               hdr.WinProb,
		CanPrePlan:            !hdr.Closed && hdr.Stage != salapi.OppStageLost && hdr.WinProb.GreaterThanOrEqual(minPlanProb),
		ExpectedCloseDate:     hdr.ExpectedCloseDate,
		CurrencyCode:          hdr.CurrencyCode,
		ExchangeRate:          hdr.ExchangeRate,
		TaxIncluded:           hdr.TaxIncluded,
		PlanTrackNo:           hdr.PlanTrackNo,
		LossReason:            hdr.LossReason,
		TotalQty:              hdr.TotalQty,
		TotalAmount:           decPtr(hdr.TotalAmount),
		TotalTaxAmount:        decPtr(hdr.TotalTaxAmount),
		TotalAmountWithTax:    decPtr(hdr.TotalAmountWithTax),
		WeightedAmount:        decPtr(hdr.WeightedAmount),
		WeightedAmountWithTax: decPtr(hdr.WeightedAmountWithTax),
		EstCost:               decPtr(hdr.EstCost),
		EstProfit:             decPtr(hdr.EstProfit),
		EstMarginRate:         decPtr(hdr.EstMarginRate),
		ExecStatus:            hdr.ExecStatus,
		Closed:                hdr.Closed,
		Remark:                hdr.Remark,
		Version:               hdr.Version,
		CreatedAt:             hdr.CreatedAt,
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
		dto.Items = make([]OpportunityItemDTO, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			line := OpportunityItemDTO{
				ID:               it.ID,
				OpportunityID:    it.OpportunityID,
				LineNo:           it.LineNo,
				ItemID:           it.ItemID,
				UnitID:           it.UnitID,
				Qty:              it.Qty,
				BaseQty:          it.BaseQty,
				PlannedQty:       it.PlannedQty,
				LinkedQty:        it.LinkedQty,
				ExecutedQty:      it.ExecutedQty,
				EstPrice:         decPtr(it.EstPrice),
				TaxRate:          it.TaxRate,
				EstPriceWithTax:  decPtr(it.EstPriceWithTax),
				EstAmount:        decPtr(it.EstAmount),
				EstTaxAmount:     decPtr(it.EstTaxAmount),
				EstAmountWithTax: decPtr(it.EstAmountWithTax),
				ExpectedDate:     it.ExpectedDate,
				Closed:           it.Closed,
				Remark:           it.Remark,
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

// oppSourceProvider 实现 billapi.SourceProvider（商机作为上游被报价/订单/计划反写）。
type oppSourceProvider struct{}

func (p *oppSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	var lines []model.SalOpportunityItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{SrcID: l.OpportunityID, LineID: l.ID, LineNo: l.LineNo, Qty: l.Qty, Closed: l.Closed}
	}
	return out, nil
}

func (p *oppSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	hdrIDs := make(map[uuid.UUID]struct{})
	for _, wb := range items {
		if err := pgdb.DB(txCtx).Model(&model.SalOpportunityItem{}).Where("id = ?", wb.SrcLineID).Updates(map[string]any{
			"linked_qty":   wb.LinkedQty,
			"executed_qty": wb.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		hdrIDs[wb.SrcID] = struct{}{}
	}
	for hid := range hdrIDs {
		var lines []model.SalOpportunityItem
		if err := pgdb.DB(txCtx).Where("opportunity_id = ?", hid).Find(&lines).Error; err != nil {
			return err
		}
		qtys := make([]decimal.Decimal, len(lines))
		execs := make([]decimal.Decimal, len(lines))
		for i, l := range lines {
			qtys[i] = l.Qty
			execs[i] = l.ExecutedQty
		}
		if err := pgdb.DB(txCtx).Model(&model.SalOpportunity{}).Where("id = ?", hid).
			Update("exec_status", computeExecStatus(qtys, execs)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *oppSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var hdr model.SalOpportunity
	if err := pgdb.DB(ctx).First(&hdr, "id = ?", billID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &billapi.DocSummary{
		BillType:      billtype.SalOpportunity,
		BillID:        hdr.ID.String(),
		BillNo:        hdr.BillNo,
		DocStatus:     hdr.Stage,
		BillDate:      hdr.BillDate.Format("2006-01-02"),
		AmountWithTax: hdr.TotalAmountWithTax.StringFixed(2),
	}, nil
}
