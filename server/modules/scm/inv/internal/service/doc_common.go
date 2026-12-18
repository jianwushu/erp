package service

import (
	"context"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// DocListQuery 库内单据通用分页查询条件。
type DocListQuery struct {
	WarehouseID *uuid.UUID
	FromWhID    *uuid.UUID
	ToWhID      *uuid.UUID
	BillNo      string
	DocStatus   string
	InStatus    string
	DateFrom    *time.Time
	DateTo      *time.Time
	Page        int
	PageSize    int
}

func currentUserID(ctx context.Context) *uuid.UUID {
	if id, ok := auth.FromCtx(ctx); ok {
		uid := id.UserID
		return &uid
	}
	return nil
}

func (s *Service) nextBillNo(ctx context.Context, bType, fallbackPrefix string) (string, error) {
	if s.bill != nil {
		no, err := s.bill.NextCode(ctx, bType, nil)
		if err == nil && strings.TrimSpace(no) != "" {
			return no, nil
		}
	}
	id := pgdb.NewID()
	raw := strings.ReplaceAll(id.String(), "-", "")
	return fallbackPrefix + time.Now().Format("20060102") + strings.ToUpper(raw[len(raw)-6:]), nil
}

func (s *Service) checkWarehousePerm(ctx context.Context, whID uuid.UUID) error {
	if s.mdm == nil {
		return nil
	}
	allowed, err := s.mdm.AllowsWarehouse(ctx, whID)
	if err != nil {
		return err
	}
	if !allowed {
		return httpx.Forbidden("当前用户无权操作指定仓库")
	}
	return nil
}

func normalizeDocStatus(st string) string {
	switch strings.TrimSpace(st) {
	case docstate.Pending:
		return docstate.Pending
	default:
		return docstate.Draft
	}
}

func normalizeSourceChannel(ch string) string {
	ch = strings.TrimSpace(ch)
	if ch == "" {
		return docstate.ChannelManual
	}
	return ch
}

// NormalizeStockStatus 规范化库存状态（默认为 normal）。
func NormalizeStockStatus(st string) string {
	st = strings.TrimSpace(st)
	if st == "" {
		return invapi.StockStatusNormal
	}
	return st
}

type invLinePricingResult struct {
	UnitCost        decimal.Decimal
	UnitCostWithTax decimal.Decimal
	TaxRate         decimal.Decimal
	Amount          decimal.Decimal
	TaxAmount       decimal.Decimal
	AmountWithTax   decimal.Decimal
}

func calcInvLinePricing(qty, unitCost, unitCostWithTax, taxRate, amount decimal.Decimal, taxIncluded bool) (invLinePricingResult, error) {
	if taxIncluded {
		res, err := pricing.CalcLine(pricing.LineInput{
			Qty:          qty,
			PriceWithTax: unitCostWithTax,
			TaxRate:      taxRate,
		}, true, money.One)
		if err != nil {
			return invLinePricingResult{}, err
		}
		return invLinePricingResult{
			UnitCost:        res.Price,
			UnitCostWithTax: res.PriceWithTax,
			TaxRate:         res.TaxRate,
			Amount:          res.Amount,
			TaxAmount:       res.TaxAmount,
			AmountWithTax:   res.AmountWithTax,
		}, nil
	}
	// 未税口径：兼容仅传 amount 或仅传 unitCost 的历史调用方
	uc, amt := calcLineCostAndAmount(qty, unitCost, amount)
	if taxRate.IsZero() && unitCostWithTax.IsZero() {
		return invLinePricingResult{
			UnitCost:        uc,
			UnitCostWithTax: uc,
			TaxRate:         decimal.Zero,
			Amount:          amt,
			TaxAmount:       decimal.Zero,
			AmountWithTax:   amt,
		}, nil
	}
	res, err := pricing.CalcLine(pricing.LineInput{
		Qty:     qty,
		Price:   uc,
		TaxRate: taxRate,
	}, false, money.One)
	if err != nil {
		return invLinePricingResult{}, err
	}
	return invLinePricingResult{
		UnitCost:        res.Price,
		UnitCostWithTax: res.PriceWithTax,
		TaxRate:         res.TaxRate,
		Amount:          res.Amount,
		TaxAmount:       res.TaxAmount,
		AmountWithTax:   res.AmountWithTax,
	}, nil
}

func calcLineCostAndAmount(qty, unitCost, amount decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	if amount.IsZero() && unitCost.IsPositive() {
		amount = money.RoundAmount(unitCost.Mul(qty))
	} else {
		amount = money.RoundAmount(amount)
	}
	if unitCost.IsZero() && amount.IsPositive() && qty.IsPositive() {
		unitCost = money.RoundPrice(amount.Div(qty))
	} else {
		unitCost = money.RoundPrice(unitCost)
	}
	return unitCost, amount
}

func (s *Service) logDocAction(ctx context.Context, bType string, billID uuid.UUID, billNo, action, fromSt, toSt, comment string) {
	if s.bill == nil {
		return
	}
	_ = s.bill.LogAction(ctx, billapi.DocLogInput{
		BillType:      bType,
		BillID:        billID,
		BillNo:        billNo,
		Action:        action,
		FromStatus:    fromSt,
		ToStatus:      toSt,
		SourceChannel: docstate.ChannelManual,
		Comment:       comment,
	})
}

func (s *Service) inTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.tx != nil {
		return s.tx.InTx(ctx, fn)
	}
	return fn(ctx)
}

// inTransitDelta 用于两步调拨更新目标仓 in_transit_qty（经 inv 核心引擎字典序加锁）。
type inTransitDelta struct {
	Dim   invapi.DimKey
	Delta decimal.Decimal
}

func (s *Service) adjustInTransit(txCtx context.Context, deltas []inTransitDelta) error {
	if len(deltas) == 0 {
		return nil
	}
	keys := make([]invapi.DimKey, 0, len(deltas))
	for _, d := range deltas {
		keys = append(keys, d.Dim.Normalize())
	}
	db := pgdb.DB(txCtx)
	stockMap, err := s.lockStocks(db, SortDimKeys(keys))
	if err != nil {
		return err
	}
	for _, d := range deltas {
		dk := d.Dim.Normalize()
		st := stockMap[dk]
		st.InTransitQty = st.InTransitQty.Add(d.Delta)
		if st.InTransitQty.IsNegative() {
			st.InTransitQty = decimal.Zero
		}
	}
	return s.saveLockedStocks(db, stockMap, time.Now())
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func uuidSet(ids []uuid.UUID) map[uuid.UUID]struct{} {
	if len(ids) == 0 {
		return nil
	}
	m := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		m[id] = struct{}{}
	}
	return m
}

func hasUUID(m map[uuid.UUID]struct{}, id uuid.UUID) bool {
	_, ok := m[id]
	return ok
}
