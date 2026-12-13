package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/pur/api"
	"base-admin/modules/pur/model"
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
// 采购订单（pur_order）+ bill.SourceProvider + inv.SupplyDemandProvider
// ============================================================================

type OrderQuery struct {
	BillNo     string
	SupplierID *uuid.UUID
	DocStatus  string
	ExecStatus string
	Closed     *bool
	Page       int
	PageSize   int
}

type OrderItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	PriceSource  string          `json:"priceSource"`
	ExpectedDate *time.Time      `json:"expectedDate"`
	WarehouseID  *uuid.UUID      `json:"warehouseId"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type SaveOrderReq struct {
	BillDate        time.Time      `json:"billDate"`
	SupplierID      uuid.UUID      `json:"supplierId" binding:"required"`
	BuyerID         *uuid.UUID     `json:"buyerId"`
	DeptID          *uuid.UUID     `json:"deptId"`
	WarehouseID     *uuid.UUID     `json:"warehouseId"`
	CurrencyCode    string         `json:"currencyCode"`
	ExchangeRate    decimal.Decimal `json:"exchangeRate"`
	TaxIncluded     *bool          `json:"taxIncluded"`
	PaymentTermID   *uuid.UUID     `json:"paymentTermId"`
	ExpectedDate    *time.Time     `json:"expectedDate"`
	SourceCompareID *uuid.UUID     `json:"sourceCompareId"`
	SourcePrID      *uuid.UUID     `json:"sourcePrId"`
	SourceChannel   string         `json:"sourceChannel"`
	ExtraFee        decimal.Decimal `json:"extraFee"`
	Remark          string         `json:"remark"`
	Items           []OrderItemReq `json:"items" binding:"required,min=1"`
}

type OrderItemView struct {
	ID                uuid.UUID        `json:"id"`
	OrderID           uuid.UUID        `json:"orderId"`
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
	ReturnedQty       decimal.Decimal  `json:"returnedQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiscountRate      decimal.Decimal  `json:"discountRate"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PriceSource       string           `json:"priceSource"`
	ExpectedDate      *time.Time       `json:"expectedDate,omitempty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
	SrcType           string           `json:"srcType,omitempty"`
	SrcID             *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID       `json:"srcLineId,omitempty"`
	Closed            bool             `json:"closed"`
	Remark            string           `json:"remark"`
}

type OrderView struct {
	ID                         uuid.UUID        `json:"id"`
	BillNo                     string           `json:"billNo"`
	BillDate                   time.Time        `json:"billDate"`
	SupplierID                 uuid.UUID        `json:"supplierId"`
	SupplierCode               string           `json:"supplierCode,omitempty"`
	SupplierName               string           `json:"supplierName,omitempty"`
	BuyerID                    *uuid.UUID       `json:"buyerId,omitempty"`
	DeptID                     *uuid.UUID       `json:"deptId,omitempty"`
	WarehouseID                *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName              string           `json:"warehouseName,omitempty"`
	CurrencyCode               string           `json:"currencyCode"`
	ExchangeRate               decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded                bool             `json:"taxIncluded"`
	PaymentTermID              *uuid.UUID       `json:"paymentTermId,omitempty"`
	ExpectedDate               *time.Time       `json:"expectedDate,omitempty"`
	SourceCompareID            *uuid.UUID       `json:"sourceCompareId,omitempty"`
	SourcePrID                 *uuid.UUID       `json:"sourcePrId,omitempty"`
	HasCompare                 bool             `json:"hasCompare"`
	SourceChannel              string           `json:"sourceChannel"`
	DocStatus                  string           `json:"docStatus"`
	ExecStatus                 string           `json:"execStatus"`
	Closed                     bool             `json:"closed"`
	CloseReason                string           `json:"closeReason,omitempty"`
	TotalQty                   decimal.Decimal  `json:"totalQty"`
	TotalAmount                *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount             *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax         *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount                 *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax          *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ExtraFee                   *decimal.Decimal `json:"extraFee,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax           *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstSaving                  *decimal.Decimal `json:"estSaving,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmount        *decimal.Decimal `json:"actualReceiptAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmountWithTax *decimal.Decimal `json:"actualReceiptAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmount         *decimal.Decimal `json:"actualReturnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmountWithTax  *decimal.Decimal `json:"actualReturnAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualNetSpendWithTax      *decimal.Decimal `json:"actualNetSpendWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark                     string           `json:"remark"`
	Version                    int              `json:"version"`
	ApprovedAt                 *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt                  time.Time        `json:"createdAt"`
	UpdatedAt                  time.Time        `json:"updatedAt"`
}

type OrderDetailResp struct {
	OrderView
	Items []OrderItemView `json:"items"`
}

type CloseOrderReq struct {
	Reason string `json:"reason"`
}

type PushPRToOrderLineReq struct {
	PrLineID     uuid.UUID       `json:"prLineId" binding:"required"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
}

type PushPRToOrderReq struct {
	SupplierID   uuid.UUID              `json:"supplierId" binding:"required"`
	WarehouseID  *uuid.UUID             `json:"warehouseId"`
	CurrencyCode string                 `json:"currencyCode"`
	ExchangeRate decimal.Decimal        `json:"exchangeRate"`
	TaxIncluded  *bool                  `json:"taxIncluded"`
	ExpectedDate *time.Time             `json:"expectedDate"`
	Remark       string                 `json:"remark"`
	Lines        []PushPRToOrderLineReq `json:"lines"`
}

func (s *Service) resolveExchangeRate(ctx context.Context, currencyCode string, inputRate decimal.Decimal) (string, decimal.Decimal) {
	code := strings.ToUpper(strings.TrimSpace(currencyCode))
	if code == "" {
		code = "CNY"
	}
	if inputRate.GreaterThan(decimal.Zero) {
		return code, inputRate
	}
	if s.mdm != nil && code != "CNY" {
		if cur, err := s.mdm.GetCurrency(ctx, code); err == nil && cur != nil && cur.ExchangeRate.GreaterThan(decimal.Zero) {
			return code, cur.ExchangeRate
		}
	}
	return code, money.One
}

func (s *Service) resolveBaseQty(ctx context.Context, itemID, unitID uuid.UUID, qty decimal.Decimal, info mdmapi.ItemInfo) decimal.Decimal {
	if qty.IsZero() {
		return decimal.Zero
	}
	if s.mdm == nil || unitID == uuid.Nil || (info.BaseUnitID != uuid.Nil && unitID == info.BaseUnitID) {
		return qty
	}
	converted, err := s.mdm.ConvertUom(ctx, itemID, unitID, qty)
	if err != nil || converted.LessThanOrEqual(decimal.Zero) {
		return qty
	}
	return converted
}

func (s *Service) toOrderView(ctx context.Context, r model.PurOrder) OrderView {
	netSpend := money.RoundAmount(r.ActualReceiptAmountWithTx.Sub(r.ActualReturnAmountWithTx))
	v := OrderView{
		ID:                         r.ID,
		BillNo:                     r.BillNo,
		BillDate:                   r.BillDate,
		SupplierID:                 r.SupplierID,
		BuyerID:                    r.BuyerID,
		DeptID:                     r.DeptID,
		WarehouseID:                r.WarehouseID,
		CurrencyCode:               r.CurrencyCode,
		ExchangeRate:               r.ExchangeRate,
		TaxIncluded:                r.TaxIncluded,
		PaymentTermID:              r.PaymentTermID,
		ExpectedDate:               r.ExpectedDate,
		SourceCompareID:            r.SourceCompareID,
		SourcePrID:                 r.SourcePrID,
		HasCompare:                 r.HasCompare,
		SourceChannel:              r.SourceChannel,
		DocStatus:                  r.DocStatus,
		ExecStatus:                 r.ExecStatus,
		Closed:                     r.Closed,
		CloseReason:                r.CloseReason,
		TotalQty:                   r.TotalQty,
		TotalAmount:                decPtr(r.TotalAmount),
		TotalTaxAmount:             decPtr(r.TotalTaxAmount),
		TotalAmountWithTax:         decPtr(r.TotalAmountWithTax),
		BaseAmount:                 decPtr(r.BaseAmount),
		BaseAmountWithTax:          decPtr(r.BaseAmountWithTax),
		ExtraFee:                   decPtr(r.ExtraFee),
		EstAmountWithTax:           decPtr(r.EstAmountWithTax),
		EstSaving:                  decPtr(r.EstSaving),
		ActualReceiptAmount:        decPtr(r.ActualReceiptAmount),
		ActualReceiptAmountWithTax: decPtr(r.ActualReceiptAmountWithTx),
		ActualReturnAmount:         decPtr(r.ActualReturnAmount),
		ActualReturnAmountWithTax:  decPtr(r.ActualReturnAmountWithTx),
		ActualNetSpendWithTax:      decPtr(netSpend),
		Remark:                     r.Remark,
		Version:                    r.Version,
		ApprovedAt:                 r.ApprovedAt,
		CreatedAt:                  r.CreatedAt,
		UpdatedAt:                  r.UpdatedAt,
	}
	if s.mdm != nil {
		if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, r.SupplierID); err == nil && sup != nil {
			v.SupplierCode = sup.Code
			v.SupplierName = sup.Name
		}
		if r.WarehouseID != nil && *r.WarehouseID != uuid.Nil {
			if wh, err := s.mdm.GetWarehouse(ctx, *r.WarehouseID); err == nil && wh != nil {
				v.WarehouseName = wh.WhName
			}
		}
	}
	return v
}

func (s *Service) ListOrders(ctx context.Context, q OrderQuery) ([]OrderView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurOrder{})
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.ExecStatus != "" {
		db = db.Where("exec_status = ?", q.ExecStatus)
	}
	if q.Closed != nil {
		db = db.Where("closed = ?", *q.Closed)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurOrder
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]OrderView, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.toOrderView(ctx, r))
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurOrder
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurOrderItem
	if err := db.Where("order_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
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

	resp := &OrderDetailResp{
		OrderView: s.toOrderView(ctx, head),
		Items:     make([]OrderItemView, 0, len(items)),
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		resp.Items = append(resp.Items, OrderItemView{
			ID:                it.ID,
			OrderID:           it.OrderID,
			LineNo:            it.LineNo,
			ItemID:            it.ItemID,
			ItemCode:          info.ItemCode,
			ItemName:          info.ItemName,
			Spec:              info.Spec,
			UnitID:            it.UnitID,
			UnitName:          info.BaseUnitName,
			Qty:               it.Qty,
			BaseQty:           it.BaseQty,
			LinkedQty:         it.LinkedQty,
			ExecutedQty:       it.ExecutedQty,
			ReturnedQty:       it.ReturnedQty,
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
			ExpectedDate:      it.ExpectedDate,
			WarehouseID:       it.WarehouseID,
			SrcType:           it.SrcType,
			SrcID:             it.SrcID,
			SrcLineID:         it.SrcLineID,
			Closed:            it.Closed,
			Remark:            it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildOrderItems(
	ctx context.Context,
	orderID uuid.UUID,
	supplierID uuid.UUID,
	billDate time.Time,
	taxIncluded bool,
	exchangeRate decimal.Decimal,
	defaultWhID *uuid.UUID,
	defaultExpected *time.Time,
	reqs []OrderItemReq,
) ([]model.PurOrderItem, decimal.Decimal, pricing.DocResult, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		var err error
		itemMap, err = s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, err
		}
	}

	out := make([]model.PurOrderItem, 0, len(reqs))
	calcs := make([]pricing.LineResult, 0, len(reqs))
	totalQty := decimal.Zero

	for idx, r := range reqs {
		if r.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest("采购数量必须大于 0")
		}
		info := itemMap[r.ItemID]
		unitID := r.UnitID
		if unitID == uuid.Nil {
			unitID = info.BaseUnitID
		}
		if unitID == uuid.Nil {
			unitID = pgdb.NewID()
		}
		baseQty := s.resolveBaseQty(ctx, r.ItemID, unitID, r.Qty, info)

		taxRate := r.TaxRate
		if taxRate.IsZero() && info.DefaultTaxRateID != nil {
			taxRate = s.resolveTaxRate(ctx, info.DefaultTaxRateID, defaultTaxRatePct)
		}
		price := r.Price
		priceWithTax := r.PriceWithTax
		priceSource := strings.TrimSpace(r.PriceSource)
		if price.IsZero() && priceWithTax.IsZero() {
			if best, err := s.LookupBestPrice(ctx, supplierID, r.ItemID, r.Qty, billDate); err == nil && best != nil {
				price = best.Price
				priceWithTax = best.PriceWithTax
				if taxRate.IsZero() {
					taxRate = best.TaxRate
				}
				if priceSource == "" {
					priceSource = best.PriceSource
				}
			}
		}
		if priceSource == "" {
			priceSource = purapi.PriceSourceManual
		}

		li := pricing.LineInput{
			Qty:          r.Qty,
			Price:        price,
			PriceWithTax: priceWithTax,
			TaxRate:      taxRate,
			DiscountRate: r.DiscountRate,
		}
		calc, err := pricing.CalcLine(li, taxIncluded, exchangeRate)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(err.Error())
		}
		calcs = append(calcs, calc)
		totalQty = totalQty.Add(r.Qty)

		whID := r.WarehouseID
		if whID == nil || *whID == uuid.Nil {
			whID = defaultWhID
		}
		expDate := r.ExpectedDate
		if expDate == nil {
			expDate = defaultExpected
		}

		out = append(out, model.PurOrderItem{
			ID:                pgdb.NewID(),
			OrderID:           orderID,
			LineNo:            idx + 1,
			ItemID:            r.ItemID,
			UnitID:            unitID,
			Qty:               r.Qty,
			BaseQty:           baseQty,
			Price:             calc.Price,
			TaxRate:           calc.TaxRate,
			PriceWithTax:      calc.PriceWithTax,
			DiscountRate:      r.DiscountRate,
			Amount:            calc.Amount,
			TaxAmount:         calc.TaxAmount,
			AmountWithTax:     calc.AmountWithTax,
			BaseAmount:        calc.AmountLocal,
			BaseAmountWithTax: calc.AmountWithTaxLocal,
			PriceSource:       priceSource,
			ExpectedDate:      expDate,
			WarehouseID:       whID,
			SrcType:           r.SrcType,
			SrcID:             r.SrcID,
			SrcLineID:         r.SrcLineID,
			Remark:            r.Remark,
		})
	}

	return out, totalQty, sumPricingLines(calcs), nil
}

func (s *Service) CreateOrder(ctx context.Context, req SaveOrderReq) (*OrderDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	} else if s.bill != nil {
		taxIncluded = s.bill.GetBool(ctx, "bill.price.tax_included", true)
	}
	currencyCode, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)
	ch := strings.TrimSpace(req.SourceChannel)
	if ch == "" {
		ch = docstate.ChannelManual
	}
	billNo, err := s.nextCode(ctx, billtype.PurOrder, "PO")
	if err != nil {
		return nil, err
	}

	head := model.PurOrder{
		BillNo:          billNo,
		BillDate:        billDate.Truncate(24 * time.Hour),
		SupplierID:      req.SupplierID,
		BuyerID:         req.BuyerID,
		DeptID:          req.DeptID,
		WarehouseID:     req.WarehouseID,
		CurrencyCode:    currencyCode,
		ExchangeRate:    exchangeRate,
		TaxIncluded:     taxIncluded,
		PaymentTermID:   req.PaymentTermID,
		ExpectedDate:    req.ExpectedDate,
		SourceCompareID: req.SourceCompareID,
		SourcePrID:      req.SourcePrID,
		HasCompare:      req.SourceCompareID != nil && *req.SourceCompareID != uuid.Nil,
		SourceChannel:   ch,
		DocStatus:       docstate.Draft,
		ExecStatus:      docstate.ExecNone,
		ExtraFee:        money.RoundAmount(req.ExtraFee),
		Remark:          req.Remark,
		Version:         1,
	}
	head.ID = pgdb.NewID()
	if head.BuyerID == nil {
		head.BuyerID = currentUserID(ctx)
	}

	items, totalQty, totals, err := s.buildOrderItems(ctx, head.ID, head.SupplierID, head.BillDate, taxIncluded, exchangeRate, head.WarehouseID, head.ExpectedDate, req.Items)
	if err != nil {
		return nil, err
	}
	head.TotalQty = totalQty
	head.TotalAmount = totals.Amount
	head.TotalTaxAmount = totals.TaxAmount
	head.TotalAmountWithTax = totals.AmountWithTax
	head.BaseAmount = totals.AmountLocal
	head.BaseAmountWithTax = totals.AmountWithTaxLocal
	head.EstAmountWithTax = money.RoundAmount(totals.AmountWithTaxLocal.Add(head.ExtraFee))

	// 构建上游单据关联（若存在 PR 来源行）
	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.SrcType == billtype.PurRequisition && it.SrcID != nil && it.SrcLineID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurRequisition,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				Qty:       it.Qty,
				RuleCode:  "pur_requisition_to_pur_order",
			})
		}
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if len(links) > 0 && s.bill != nil {
			if err := s.bill.Link(txCtx, billtype.PurOrder, head.ID, head.DocStatus, links); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return s.GetOrder(ctx, head.ID)
}

func (s *Service) UpdateOrder(ctx context.Context, id uuid.UUID, req SaveOrderReq) (*OrderDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	var head model.PurOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	if !docstate.CanEdit(head.DocStatus) {
		return nil, httpx.BadRequestKey("pur.error.doc_not_editable")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = head.BillDate
	}
	taxIncluded := head.TaxIncluded
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currencyCode, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)

	items, totalQty, totals, err := s.buildOrderItems(ctx, head.ID, req.SupplierID, billDate, taxIncluded, exchangeRate, req.WarehouseID, req.ExpectedDate, req.Items)
	if err != nil {
		return nil, err
	}

	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.SrcType == billtype.PurRequisition && it.SrcID != nil && it.SrcLineID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurRequisition,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				Qty:       it.Qty,
				RuleCode:  "pur_requisition_to_pur_order",
			})
		}
	}

	extraFee := money.RoundAmount(req.ExtraFee)
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Model(&model.PurOrder{}).Where("id = ?", id).Updates(map[string]any{
			"bill_date":             billDate.Truncate(24 * time.Hour),
			"supplier_id":           req.SupplierID,
			"buyer_id":              req.BuyerID,
			"dept_id":               req.DeptID,
			"warehouse_id":          req.WarehouseID,
			"currency_code":         currencyCode,
			"exchange_rate":         exchangeRate,
			"tax_included":          taxIncluded,
			"payment_term_id":       req.PaymentTermID,
			"expected_date":         req.ExpectedDate,
			"extra_fee":             extraFee,
			"total_qty":             totalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"est_amount_with_tax":   money.RoundAmount(totals.AmountWithTaxLocal.Add(extraFee)),
			"remark":                req.Remark,
			"version":               gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("order_id = ?", id).Delete(&model.PurOrderItem{}).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurOrder, id, head.DocStatus, links); err != nil {
					return err
				}
			} else {
				if err := s.bill.UnlinkTarget(txCtx, billtype.PurOrder, id); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) DeleteOrder(ctx context.Context, id uuid.UUID) error {
	var head model.PurOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	if !docstate.CanDelete(head.DocStatus) {
		return httpx.BadRequestKey("pur.error.doc_not_editable")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurOrder, id); err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Delete(&model.PurOrder{}, "id = ?", id).Error
	})
}

// checkCompareCompliance 检查采购订单是否满足货比三家门槛（docs/23 §3.2 & §6）。
func (s *Service) checkCompareCompliance(ctx context.Context, head *model.PurOrder, items []model.PurOrderItem) error {
	if s.bill == nil {
		return nil
	}
	enforce, _ := s.bill.GetParam(ctx, "pur.compare.enforce")
	enforce = strings.ToLower(strings.TrimSpace(enforce))
	if enforce == "" || enforce == "off" || enforce == "warn_approve" {
		return nil
	}
	if enforce != "block" {
		return nil
	}
	threshold := s.bill.GetDecimal(ctx, "pur.compare.amount_threshold", decimal.NewFromInt(10000))
	if head.BaseAmountWithTax.LessThanOrEqual(threshold) {
		return nil
	}
	if head.HasCompare && head.SourceCompareID != nil && *head.SourceCompareID != uuid.Nil {
		var cmp model.PurCompare
		if err := pgdb.DB(ctx).Where("id = ? AND doc_status = ?", *head.SourceCompareID, docstate.Approved).First(&cmp).Error; err == nil {
			return nil
		}
	}
	// 若全部明细均匹配有效采购价目表（框架协议），豁免强制比价
	allCovered := len(items) > 0
	for _, it := range items {
		if it.PriceSource != purapi.PriceSourcePriceList {
			allCovered = false
			break
		}
	}
	if allCovered {
		return nil
	}
	return httpx.BadRequestKey("pur.error.compare_required")
}

func (s *Service) AuditOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	var head model.PurOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	if !docstate.CanSubmit(head.DocStatus) {
		return nil, httpx.BadRequestKey("pur.error.doc_not_auditable")
	}
	var items []model.PurOrderItem
	if err := pgdb.DB(ctx).Where("order_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	if err := s.checkCompareCompliance(ctx, &head, items); err != nil {
		return nil, err
	}

	// 固化预览快照（est_amount_with_tax / est_saving）
	estAmountWithTax := money.RoundAmount(head.BaseAmountWithTax.Add(head.ExtraFee))
	estSaving := decimal.Zero
	prevReq := purapi.PreviewReq{
		SupplierID:   &head.SupplierID,
		WarehouseID:  head.WarehouseID,
		BillDate:     &head.BillDate,
		CurrencyCode: head.CurrencyCode,
		ExchangeRate: head.ExchangeRate,
		TaxIncluded:  head.TaxIncluded,
		ExtraFee:     head.ExtraFee,
		HasCompare:   head.HasCompare,
		Lines:        make([]purapi.PreviewLineReq, 0, len(items)),
	}
	for _, it := range items {
		prevReq.Lines = append(prevReq.Lines, purapi.PreviewLineReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			Price:        it.Price,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.PriceWithTax,
			DiscountRate: it.DiscountRate,
			PriceSource:  it.PriceSource,
			WarehouseID:  it.WarehouseID,
		})
	}
	if prev, err := s.computePreviewRaw(ctx, prevReq); err == nil && prev != nil {
		if prev.SavingVsAvg != nil {
			estSaving = *prev.SavingVsAvg
		}
	}

	now := time.Now()
	uid := currentUserID(ctx)
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.PurOrder{}).Where("id = ?", id).Updates(map[string]any{
			"doc_status":          docstate.Approved,
			"est_amount_with_tax": estAmountWithTax,
			"est_saving":          estSaving,
			"approved_by":         uid,
			"approved_at":         now,
			"version":             gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.PurOrder, id, docstate.Approved); err != nil {
				return err
			}
			_, _ = s.bill.Emit(txCtx, billapi.TopicDocApproved, map[string]any{
				"billType": billtype.PurOrder,
				"billId":   id,
				"billNo":   head.BillNo,
			})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) UnauditOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	var head model.PurOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	if !docstate.CanUnaudit(head.DocStatus) {
		return nil, httpx.BadRequestKey("pur.error.doc_not_unauditable")
	}
	if s.bill != nil {
		has, err := s.bill.HasActiveDownstream(ctx, billtype.PurOrder, id)
		if err != nil {
			return nil, err
		}
		if has {
			return nil, httpx.BadRequestKey("pur.error.has_downstream")
		}
	}
	// 兜底检查是否已有入库单直接关联
	var grnCount int64
	if err := pgdb.DB(ctx).Model(&model.PurReceiptItem{}).Where("po_id = ?", id).Count(&grnCount).Error; err != nil {
		return nil, err
	}
	if grnCount > 0 {
		return nil, httpx.BadRequestKey("pur.error.has_downstream")
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.PurOrder{}).Where("id = ?", id).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
			"version":     gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.PurOrder, id, docstate.Draft); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) CloseOrder(ctx context.Context, id uuid.UUID, reason string) (*OrderDetailResp, error) {
	now := time.Now()
	uid := currentUserID(ctx)
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Model(&model.PurOrder{}).Where("id = ?", id).Updates(map[string]any{
			"closed":       true,
			"closed_by":    uid,
			"closed_at":    now,
			"close_reason": reason,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		return db.Model(&model.PurOrderItem{}).Where("order_id = ?", id).Update("closed", true).Error
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) ReopenOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Model(&model.PurOrder{}).Where("id = ?", id).Updates(map[string]any{
			"closed":       false,
			"closed_by":    nil,
			"closed_at":    nil,
			"close_reason": "",
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		return db.Model(&model.PurOrderItem{}).Where("order_id = ?", id).Update("closed", false).Error
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// PushCompareToOrders 将已审核的比价定标单按中标供应商拆分生成多张采购订单草稿（docs/23 §3.1）。
func (s *Service) PushCompareToOrders(ctx context.Context, compareID uuid.UUID) ([]*OrderDetailResp, error) {
	db := pgdb.DB(ctx)
	var cmp model.PurCompare
	if err := db.Where("id = ?", compareID).First(&cmp).Error; err != nil {
		return nil, err
	}
	if cmp.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核的比价定标单允许下推采购订单")
	}
	var cmpItems []model.PurCompareItem
	if err := db.Where("compare_id = ?", compareID).Order("line_no ASC").Find(&cmpItems).Error; err != nil {
		return nil, err
	}
	if len(cmpItems) == 0 {
		return nil, httpx.BadRequest("比价定标单无中标明细")
	}

	// 幂等守卫：同一张比价定标单只允许下推一次（已作废的订单不计），避免重复生成订单
	var pushedOrders []model.PurOrder
	if err := db.Where("source_compare_id = ? AND doc_status <> ?", cmp.ID, docstate.Voided).
		Order("bill_no ASC").Find(&pushedOrders).Error; err != nil {
		return nil, err
	}
	if len(pushedOrders) > 0 {
		nos := make([]string, 0, len(pushedOrders))
		for _, po := range pushedOrders {
			nos = append(nos, po.BillNo)
		}
		return nil, httpx.BadRequest(fmt.Sprintf("该比价定标单已下推生成采购订单（%s），请勿重复生成；如需重做请先作废原订单",
			strings.Join(nos, "、")))
	}

	// 查询关联 RFQ 以回溯源 PR
	var rfq model.PurRFQ
	var sourcePrID *uuid.UUID
	rfqItemPRMap := make(map[uuid.UUID]*uuid.UUID)
	if err := db.Where("id = ?", cmp.RfqID).First(&rfq).Error; err == nil {
		sourcePrID = rfq.SourcePrID
		var rfqItems []model.PurRFQItem
		if err := db.Where("rfq_id = ?", rfq.ID).Find(&rfqItems).Error; err == nil {
			for _, ri := range rfqItems {
				if ri.SrcPrLineID != nil {
					rfqItemPRMap[ri.ID] = ri.SrcPrLineID
				}
			}
		}
	}

	// 按 award_supplier_id 分组拆单
	type group struct {
		supplierID uuid.UUID
		items      []OrderItemReq
	}
	groupMap := make(map[uuid.UUID]*group)
	supplierOrder := make([]uuid.UUID, 0)
	now := time.Now().Truncate(24 * time.Hour)

	for _, ci := range cmpItems {
		if ci.AwardQty.LessThanOrEqual(decimal.Zero) {
			continue
		}
		g, ok := groupMap[ci.AwardSupplierID]
		if !ok {
			g = &group{supplierID: ci.AwardSupplierID}
			groupMap[ci.AwardSupplierID] = g
			supplierOrder = append(supplierOrder, ci.AwardSupplierID)
		}
		var expDate *time.Time
		if ci.LeadTimeDays > 0 {
			d := now.AddDate(0, 0, ci.LeadTimeDays)
			expDate = &d
		}
		itemReq := OrderItemReq{
			ItemID:       ci.ItemID,
			UnitID:       ci.UnitID,
			Qty:          ci.AwardQty,
			Price:        ci.Price,
			TaxRate:      ci.TaxRate,
			PriceWithTax: ci.PriceWithTax,
			PriceSource:  purapi.PriceSourceQuote,
			ExpectedDate: expDate,
			Remark:       ci.Remark,
		}
		if prLineID := rfqItemPRMap[ci.RfqItemID]; prLineID != nil && sourcePrID != nil {
			itemReq.SrcType = billtype.PurRequisition
			itemReq.SrcID = sourcePrID
			itemReq.SrcLineID = prLineID
		} else {
			itemReq.SrcType = billtype.PurCompare
			itemReq.SrcID = &cmp.ID
			idCopy := ci.ID
			itemReq.SrcLineID = &idCopy
		}
		g.items = append(g.items, itemReq)
	}

	if len(supplierOrder) == 0 {
		return nil, httpx.BadRequest("无有效中标数量可下推采购订单")
	}

	taxIncluded := true
	results := make([]*OrderDetailResp, 0, len(supplierOrder))
	for _, supID := range supplierOrder {
		g := groupMap[supID]
		po, err := s.CreateOrder(ctx, SaveOrderReq{
			BillDate:        now,
			SupplierID:      supID,
			TaxIncluded:     &taxIncluded,
			SourceCompareID: &cmp.ID,
			SourcePrID:      sourcePrID,
			SourceChannel:   docstate.ChannelPush,
			Remark:          fmt.Sprintf("由比价定标单 %s 拆单生成", cmp.BillNo),
			Items:           g.items,
		})
		if err != nil {
			return nil, err
		}
		results = append(results, po)
	}
	return results, nil
}

// PushRequisitionToOrder 快捷路径：由已审核采购申请单直接下推采购订单（docs/23 §1）。
func (s *Service) PushRequisitionToOrder(ctx context.Context, prID uuid.UUID, req PushPRToOrderReq) (*OrderDetailResp, error) {
	db := pgdb.DB(ctx)
	var pr model.PurRequisition
	if err := db.Where("id = ?", prID).First(&pr).Error; err != nil {
		return nil, err
	}
	if pr.DocStatus != docstate.Approved || pr.Closed {
		return nil, httpx.BadRequest("仅已审核且未关闭的采购申请单允许下推采购订单")
	}
	var prItems []model.PurRequisitionItem
	if err := db.Where("requisition_id = ?", prID).Order("line_no ASC").Find(&prItems).Error; err != nil {
		return nil, err
	}
	prItemMap := make(map[uuid.UUID]model.PurRequisitionItem, len(prItems))
	for _, pi := range prItems {
		prItemMap[pi.ID] = pi
	}

	orderItems := make([]OrderItemReq, 0)
	if len(req.Lines) > 0 {
		for _, l := range req.Lines {
			pi, ok := prItemMap[l.PrLineID]
			if !ok {
				return nil, httpx.BadRequest("采购申请明细行不存在")
			}
			qty := l.Qty
			if qty.LessThanOrEqual(decimal.Zero) {
				qty = pi.Qty.Sub(pi.LinkedQty)
			}
			if qty.LessThanOrEqual(decimal.Zero) {
				continue
			}
			price := l.Price
			priceWithTax := l.PriceWithTax
			taxRate := l.TaxRate
			if price.IsZero() && priceWithTax.IsZero() {
				price = pi.EstPrice
				priceWithTax = pi.EstPriceWithTax
			}
			if taxRate.IsZero() {
				taxRate = pi.TaxRate
			}
			lineID := pi.ID
			orderItems = append(orderItems, OrderItemReq{
				ItemID:       pi.ItemID,
				UnitID:       pi.UnitID,
				Qty:          qty,
				Price:        price,
				TaxRate:      taxRate,
				PriceWithTax: priceWithTax,
				ExpectedDate: pi.RequiredDate,
				WarehouseID:  req.WarehouseID,
				SrcType:      billtype.PurRequisition,
				SrcID:        &pr.ID,
				SrcLineID:    &lineID,
				Remark:       pi.Remark,
			})
		}
	} else {
		for _, pi := range prItems {
			rem := pi.Qty.Sub(pi.LinkedQty)
			if pi.Closed || rem.LessThanOrEqual(decimal.Zero) {
				continue
			}
			lineID := pi.ID
			orderItems = append(orderItems, OrderItemReq{
				ItemID:       pi.ItemID,
				UnitID:       pi.UnitID,
				Qty:          rem,
				Price:        pi.EstPrice,
				TaxRate:      pi.TaxRate,
				PriceWithTax: pi.EstPriceWithTax,
				ExpectedDate: pi.RequiredDate,
				WarehouseID:  req.WarehouseID,
				SrcType:      billtype.PurRequisition,
				SrcID:        &pr.ID,
				SrcLineID:    &lineID,
				Remark:       pi.Remark,
			})
		}
	}

	if len(orderItems) == 0 {
		return nil, httpx.BadRequest("没有可下推的剩余采购申请明细")
	}

	remark := req.Remark
	if remark == "" {
		remark = fmt.Sprintf("由采购申请 %s 下推生成", pr.BillNo)
	}
	return s.CreateOrder(ctx, SaveOrderReq{
		BillDate:      time.Now(),
		SupplierID:    req.SupplierID,
		WarehouseID:   req.WarehouseID,
		CurrencyCode:  req.CurrencyCode,
		ExchangeRate:  req.ExchangeRate,
		TaxIncluded:   req.TaxIncluded,
		ExpectedDate:  req.ExpectedDate,
		SourcePrID:    &pr.ID,
		SourceChannel: docstate.ChannelPush,
		Remark:        remark,
		Items:         orderItems,
	})
}

// recalcOrderActuals 重算采购订单的实际入库金额、实际退料金额及行退料量（由 GRN/PRT 审核/反审核调用）。
func (s *Service) recalcOrderActuals(txCtx context.Context, poIDs []uuid.UUID) error {
	if len(poIDs) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(poIDs))
	unique := make([]uuid.UUID, 0, len(poIDs))
	for _, id := range poIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			unique = append(unique, id)
		}
	}
	db := pgdb.DB(txCtx)
	for _, poID := range unique {
		var grnAgg struct {
			BaseAmt    decimal.Decimal
			BaseAmtTax decimal.Decimal
		}
		if err := db.Table("pur_receipt_item AS i").
			Select("COALESCE(SUM(i.base_amount), 0) AS base_amt, COALESCE(SUM(i.base_amount_with_tax), 0) AS base_amt_tax").
			Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.po_id = ?", docstate.Approved, poID).
			Scan(&grnAgg).Error; err != nil {
			return err
		}

		var prtAgg struct {
			BaseAmt    decimal.Decimal
			BaseAmtTax decimal.Decimal
		}
		if err := db.Table("pur_return_item AS i").
			Select("COALESCE(SUM(i.base_amount), 0) AS base_amt, COALESCE(SUM(i.base_amount_with_tax), 0) AS base_amt_tax").
			Joins("JOIN pur_return AS h ON h.id = i.return_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.po_id = ?", docstate.Approved, poID).
			Scan(&prtAgg).Error; err != nil {
			return err
		}

		if err := db.Model(&model.PurOrder{}).Where("id = ?", poID).Updates(map[string]any{
			"actual_receipt_amount":          money.RoundAmount(grnAgg.BaseAmt),
			"actual_receipt_amount_with_tax": money.RoundAmount(grnAgg.BaseAmtTax),
			"actual_return_amount":           money.RoundAmount(prtAgg.BaseAmt),
			"actual_return_amount_with_tax":  money.RoundAmount(prtAgg.BaseAmtTax),
		}).Error; err != nil {
			return err
		}

		// 重算订单行 returned_qty
		var poLines []model.PurOrderItem
		if err := db.Where("order_id = ?", poID).Find(&poLines).Error; err != nil {
			return err
		}
		for _, pl := range poLines {
			var retQty decimal.Decimal
			if err := db.Table("pur_return_item AS i").
				Select("COALESCE(SUM(i.qty), 0)").
				Joins("JOIN pur_return AS h ON h.id = i.return_id").
				Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.po_item_id = ?", docstate.Approved, pl.ID).
				Scan(&retQty).Error; err != nil {
				return err
			}
			if err := db.Model(&model.PurOrderItem{}).Where("id = ?", pl.ID).Update("returned_qty", retQty).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ============================================================================
// bill.SourceProvider 实现：pur_order
// ============================================================================

type poSourceProvider struct{}

func (p *poSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	if len(lineIDs) == 0 {
		return map[uuid.UUID]billapi.SourceLineInfo{}, nil
	}
	var lines []model.PurOrderItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{
			SrcID:  l.OrderID,
			LineID: l.ID,
			LineNo: l.LineNo,
			Qty:    l.Qty,
			Closed: l.Closed,
		}
	}
	return out, nil
}

func (p *poSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	db := pgdb.DB(txCtx)
	orderIDs := make(map[uuid.UUID]struct{})
	for _, it := range items {
		if err := db.Model(&model.PurOrderItem{}).Where("id = ?", it.SrcLineID).Updates(map[string]any{
			"linked_qty":   it.LinkedQty,
			"executed_qty": it.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		orderIDs[it.SrcID] = struct{}{}
	}
	for oid := range orderIDs {
		var lines []model.PurOrderItem
		if err := db.Where("order_id = ?", oid).Find(&lines).Error; err != nil {
			return err
		}
		allDone := len(lines) > 0
		anyExec := false
		for _, l := range lines {
			if l.ExecutedQty.GreaterThan(decimal.Zero) {
				anyExec = true
			}
			if l.ExecutedQty.LessThan(l.Qty) {
				allDone = false
			}
		}
		status := docstate.ExecNone
		if allDone {
			status = docstate.ExecDone
		} else if anyExec {
			status = docstate.ExecPartial
		}
		if err := db.Model(&model.PurOrder{}).Where("id = ?", oid).Update("exec_status", status).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *poSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var head model.PurOrder
	err := pgdb.DB(ctx).Where("id = ?", billID).First(&head).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &billapi.DocSummary{
		BillType:      billtype.PurOrder,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		DocStatus:     head.DocStatus,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: head.BaseAmountWithTax.StringFixed(2),
	}, nil
}

// ============================================================================
// inv.SupplyDemandProvider 实现：采购订单预计入库
// ============================================================================

type poSupplyDemandProvider struct{}

func (p *poSupplyDemandProvider) Name() string { return "pur_order" }

func (p *poSupplyDemandProvider) ListSupplyDemand(ctx context.Context, filter invapi.SupplyDemandFilter) ([]invapi.SupplyDemandItem, error) {
	db := pgdb.DB(ctx)
	statuses := []string{docstate.Approved}
	if filter.IncludeDraft {
		statuses = append(statuses, docstate.Draft, docstate.Pending)
	}

	type row struct {
		OrderID      uuid.UUID
		BillNo       string
		BillDate     time.Time
		DocStatus    string
		BuyerID      *uuid.UUID
		HeadWhID     *uuid.UUID
		HeadExpDate  *time.Time
		LineID       uuid.UUID
		ItemID       uuid.UUID
		LineWhID     *uuid.UUID
		LineExpDate  *time.Time
		Qty          decimal.Decimal
		BaseQty      decimal.Decimal
		ExecutedQty  decimal.Decimal
	}

	q := db.Table("pur_order_item AS i").
		Select("h.id AS order_id, h.bill_no, h.bill_date, h.doc_status, h.buyer_id, h.warehouse_id AS head_wh_id, h.expected_date AS head_exp_date, i.id AS line_id, i.item_id, i.warehouse_id AS line_wh_id, i.expected_date AS line_exp_date, i.qty, i.base_qty, i.executed_qty").
		Joins("JOIN pur_order AS h ON h.id = i.order_id").
		Where("h.deleted_at IS NULL AND h.closed = false AND i.closed = false AND h.doc_status IN ?", statuses)

	if len(filter.ItemIDs) > 0 {
		q = q.Where("i.item_id IN ?", filter.ItemIDs)
	}

	var rows []row
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}

	whSet := make(map[uuid.UUID]struct{}, len(filter.WarehouseIDs))
	for _, wid := range filter.WarehouseIDs {
		whSet[wid] = struct{}{}
	}

	out := make([]invapi.SupplyDemandItem, 0, len(rows))
	for _, r := range rows {
		remQty := r.Qty.Sub(r.ExecutedQty)
		if remQty.LessThanOrEqual(decimal.Zero) {
			continue
		}
		// 按比例折算剩余基本单位数量
		remBase := remQty
		if r.Qty.GreaterThan(decimal.Zero) && r.BaseQty.GreaterThan(decimal.Zero) && !r.BaseQty.Equal(r.Qty) {
			remBase = remQty.Mul(r.BaseQty).Div(r.Qty).Round(6)
		}

		whID := invapi.ZeroUUID
		if r.LineWhID != nil && *r.LineWhID != uuid.Nil {
			whID = *r.LineWhID
		} else if r.HeadWhID != nil && *r.HeadWhID != uuid.Nil {
			whID = *r.HeadWhID
		}
		if len(whSet) > 0 {
			if _, ok := whSet[whID]; !ok {
				continue
			}
		}

		expDate := r.BillDate
		if r.LineExpDate != nil && !r.LineExpDate.IsZero() {
			expDate = *r.LineExpDate
		} else if r.HeadExpDate != nil && !r.HeadExpDate.IsZero() {
			expDate = *r.HeadExpDate
		}
		if filter.FromDate != nil && expDate.Before(*filter.FromDate) {
			continue
		}
		if filter.ToDate != nil && expDate.After(*filter.ToDate) {
			continue
		}

		stage := invapi.SupplyDemandStageOpenOrder
		if r.DocStatus == docstate.Draft {
			stage = invapi.SupplyDemandStageDraft
		} else if r.DocStatus == docstate.Pending {
			stage = invapi.SupplyDemandStagePendingAudit
		}

		out = append(out, invapi.SupplyDemandItem{
			Direction:    invapi.DirectionIn,
			Stage:        stage,
			BillType:     billtype.PurOrder,
			BillID:       r.OrderID,
			BillNo:       r.BillNo,
			BillLineID:   r.LineID,
			WarehouseID:  whID,
			ItemID:       r.ItemID,
			ExpectedDate: expDate,
			Qty:          remBase,
			OwnerID:      r.BuyerID,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].ExpectedDate.Equal(out[j].ExpectedDate) {
			return out[i].ExpectedDate.Before(out[j].ExpectedDate)
		}
		return out[i].BillNo < out[j].BillNo
	})
	return out, nil
}
