package service

import (
	"context"
	"testing"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/pur/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 轻量测试桩（仅用于无 PG 环境的纯逻辑与编排单测）
// ============================================================================

type stubMDM struct {
	items      map[uuid.UUID]mdmapi.ItemInfo
	partners   map[uuid.UUID]*mdmapi.PartnerInfo
	currencies map[string]*mdmapi.CurrencyInfo
	allowWh    bool
	uomRatio   decimal.Decimal
}

func (m *stubMDM) GetItems(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.ItemInfo, error) {
	out := make(map[uuid.UUID]mdmapi.ItemInfo)
	for _, id := range ids {
		if info, ok := m.items[id]; ok {
			out[id] = info
		}
	}
	return out, nil
}
func (m *stubMDM) GetItemByCode(_ context.Context, _ string) (*mdmapi.ItemInfo, error) { return nil, nil }
func (m *stubMDM) GetPartner(_ context.Context, _ string, id uuid.UUID) (*mdmapi.PartnerInfo, error) {
	return m.partners[id], nil
}
func (m *stubMDM) UpdatePartnerScore(_ context.Context, _ string, id uuid.UUID, score decimal.Decimal, grade string) error {
	if p, ok := m.partners[id]; ok && p != nil {
		p.CreditScore = score
		p.Grade = grade
	}
	return nil
}
func (m *stubMDM) ListActivePartnerIDs(_ context.Context, _ string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(m.partners))
	for id := range m.partners {
		ids = append(ids, id)
	}
	return ids, nil
}
func (m *stubMDM) GetWarehouse(_ context.Context, _ uuid.UUID) (*mdmapi.WarehouseInfo, error) {
	return nil, nil
}
func (m *stubMDM) GetWarehouses(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]mdmapi.WarehouseInfo, error) {
	return nil, nil
}
func (m *stubMDM) GetLocation(_ context.Context, _ uuid.UUID) (*mdmapi.LocationInfo, error) {
	return nil, nil
}
func (m *stubMDM) GetTaxRate(_ context.Context, _ uuid.UUID) (*mdmapi.TaxRateInfo, error) {
	return nil, nil
}
func (m *stubMDM) GetCurrency(_ context.Context, code string) (*mdmapi.CurrencyInfo, error) {
	return m.currencies[code], nil
}
func (m *stubMDM) UserWarehouses(_ context.Context) (mdmapi.WarehouseScope, error) {
	return mdmapi.WarehouseScope{All: m.allowWh}, nil
}
func (m *stubMDM) AllowsWarehouse(_ context.Context, _ uuid.UUID) (bool, error) {
	return m.allowWh, nil
}
func (m *stubMDM) ApplyWarehouseScope(_ context.Context, db *gorm.DB, _ string) (*gorm.DB, error) {
	return db, nil
}
func (m *stubMDM) ConvertUom(_ context.Context, _, _ uuid.UUID, qty decimal.Decimal) (decimal.Decimal, error) {
	if m.uomRatio.GreaterThan(decimal.Zero) {
		return qty.Mul(m.uomRatio), nil
	}
	return qty, nil
}
func (m *stubMDM) ListMrpWarehouses(_ context.Context) ([]mdmapi.WarehouseInfo, error) {
	return nil, nil
}
func (m *stubMDM) GetBomSummary(_ context.Context, _ uuid.UUID) (*mdmapi.BomSummary, error) {
	return nil, nil
}
func (m *stubMDM) GetDefaultBom(_ context.Context, _ uuid.UUID) (*mdmapi.BomSummary, error) {
	return nil, nil
}
func (m *stubMDM) ListBomSubstitutes(_ context.Context, _ []uuid.UUID) (map[uuid.UUID][]mdmapi.BomSubstituteInfo, error) {
	return nil, nil
}
func (m *stubMDM) ListActiveBomEdges(_ context.Context) ([]mdmapi.BomEdge, error) {
	return nil, nil
}
func (m *stubMDM) ExplodeBom(_ context.Context, _ uuid.UUID, _ decimal.Decimal, _ mdmapi.BomExplodeOpts) ([]mdmapi.BomExplodeLine, error) {
	return nil, nil
}
func (m *stubMDM) CompareBoms(_ context.Context, _ []uuid.UUID) (*mdmapi.BomCompareResult, error) {
	return nil, nil
}

type stubBill struct {
	billapi.Service
	params map[string]string
}

func (b *stubBill) GetParam(_ context.Context, key string) (string, error) {
	return b.params[key], nil
}
func (b *stubBill) GetBool(_ context.Context, key string, def bool) bool {
	if v, ok := b.params[key]; ok {
		return v == "true"
	}
	return def
}
func (b *stubBill) GetInt(_ context.Context, _ string, def int) int { return def }
func (b *stubBill) GetDecimal(_ context.Context, key string, def decimal.Decimal) decimal.Decimal {
	if v, ok := b.params[key]; ok {
		if dec, err := decimal.NewFromString(v); err == nil {
			return dec
		}
	}
	return def
}

type stubInv struct {
	invapi.Service
	avail []invapi.AvailableSummary
}

func (i *stubInv) QueryAvailable(_ context.Context, _ invapi.AvailableFilter) ([]invapi.AvailableSummary, error) {
	return i.avail, nil
}

func TestPreviewCalculationAndMasking(t *testing.T) {
	itemID := uuid.New()
	supID := uuid.New()
	whID := uuid.New()
	unitID := uuid.New()

	mdmStub := &stubMDM{
		items: map[uuid.UUID]mdmapi.ItemInfo{
			itemID: {
				ID:           itemID,
				ItemCode:     "MAT-100",
				ItemName:     "高精度轴承",
				BaseUnitID:   unitID,
				BaseUnitName: "件",
				MaxStock:     d("120"),
			},
		},
		partners: map[uuid.UUID]*mdmapi.PartnerInfo{
			supID: {ID: supID, Code: "SUP-01", Name: "精工轴承厂", CreditDays: 45},
		},
		currencies: map[string]*mdmapi.CurrencyInfo{
			"USD": {CurrencyCode: "USD", ExchangeRate: d("7.2")},
		},
		allowWh: true,
	}
	billStub := &stubBill{
		params: map[string]string{
			"pur.compare.amount_threshold": "10000",
		},
	}
	invStub := &stubInv{
		avail: []invapi.AvailableSummary{
			{WarehouseID: whID, ItemID: itemID, AvailableQty: d("80"), InTransitQty: d("10"), ExpectedInQty: d("20")},
		},
	}

	svc := New(mdmStub, billStub, invStub, "pur:compare:override_lowest")
	billDate := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)

	req := purapi.PreviewReq{
		SupplierID:   &supID,
		WarehouseID:  &whID,
		BillDate:     &billDate,
		CurrencyCode: "USD",
		TaxIncluded:  false,
		ExtraFee:     d("500"),
		HasCompare:   false,
		Lines: []purapi.PreviewLineReq{
			{
				ItemID:  itemID,
				UnitID:  unitID,
				Qty:     d("50"),
				Price:   d("100"), // 原币未税 5000 USD * 7.2 = 36000 CNY; 含税(13%) = 40680 CNY; + 500运费 = 41180 CNY
				TaxRate: d("13"),
			},
		},
	}

	// 1. 有采购价权限时返回精确金额、超储预警、比价阈值预警及 45 天付款计划
	resp, err := svc.computePreviewRaw(context.Background(), req)
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	mask.ApplyWithChecker(resp, func(code string) bool { return code == mask.PermPurPrice }, false, mask.S3)
	if resp.TotalAmount == nil || !resp.TotalAmount.Equal(d("36000")) {
		t.Fatalf("expected totalAmount=36000, got %v", resp.TotalAmount)
	}
	if resp.TotalTax == nil || !resp.TotalTax.Equal(d("4680")) {
		t.Fatalf("expected totalTax=4680, got %v", resp.TotalTax)
	}
	if resp.TotalWithTax == nil || !resp.TotalWithTax.Equal(d("41180")) {
		t.Fatalf("expected totalWithTax=41180, got %v", resp.TotalWithTax)
	}
	if len(resp.Lines) != 1 || !resp.Lines[0].OverStock || !resp.Lines[0].ProjectedStock.Equal(d("160")) {
		t.Fatalf("expected overstock projected=160, got %+v", resp.Lines)
	}
	if len(resp.Alerts) < 2 {
		t.Fatalf("expected at least 2 alerts (overstock + compare threshold), got %+v", resp.Alerts)
	}
	if len(resp.PaymentSchedule) != 1 || resp.PaymentSchedule[0].DueDate != "2027-01-26" {
		t.Fatalf("expected 45-day payment schedule due 2027-01-26, got %+v", resp.PaymentSchedule)
	}

	// 2. 无采购价权限时金额与单价自动脱敏置空
	maskedResp, err := svc.computePreviewRaw(context.Background(), req)
	if err != nil {
		t.Fatalf("Preview masked failed: %v", err)
	}
	mask.ApplyWithChecker(maskedResp, func(string) bool { return false }, false, mask.S3)
	if maskedResp.TotalWithTax != nil || maskedResp.TotalAmount != nil || maskedResp.Lines[0].Price != nil {
		t.Fatalf("expected price/amount masked to nil without erp:field:pur_price, got %+v", maskedResp)
	}
}

func TestCompareComplianceBlockAndExempt(t *testing.T) {
	billStub := &stubBill{
		params: map[string]string{
			"pur.compare.enforce":          "block",
			"pur.compare.amount_threshold": "10000",
		},
	}
	svc := New(nil, billStub, nil, "")

	// 超阈值、无比价单、手工价 -> 拦截
	head := &model.PurOrder{BaseAmountWithTax: d("15000"), HasCompare: false}
	itemsManual := []model.PurOrderItem{{PriceSource: purapi.PriceSourceManual}}
	if err := svc.checkCompareCompliance(context.Background(), head, itemsManual); err == nil {
		t.Fatalf("expected compliance block error when exceeding threshold without compare")
	}

	// 超阈值但全部命中有效采购价目表（框架协议） -> 豁免放行
	itemsPL := []model.PurOrderItem{{PriceSource: purapi.PriceSourcePriceList}}
	if err := svc.checkCompareCompliance(context.Background(), head, itemsPL); err != nil {
		t.Fatalf("expected price_list coverage to exempt compare block, got %v", err)
	}

	// 未超阈值 -> 放行
	headSmall := &model.PurOrder{BaseAmountWithTax: d("8000"), HasCompare: false}
	if err := svc.checkCompareCompliance(context.Background(), headSmall, itemsManual); err != nil {
		t.Fatalf("expected below-threshold order to pass, got %v", err)
	}
}

func TestReceiptCostDeductibleAndWarehouseGuard(t *testing.T) {
	itemID := uuid.New()
	whID := uuid.New()
	baseUnit := uuid.New()
	boxUnit := uuid.New()

	mdmStub := &stubMDM{
		items: map[uuid.UUID]mdmapi.ItemInfo{
			itemID: {ID: itemID, ItemCode: "RAW-01", BaseUnitID: baseUnit, BaseUnitName: "kg"},
		},
		allowWh:  true,
		uomRatio: d("10"), // 1 箱 = 10 kg
	}
	svc := New(mdmStub, nil, nil, "")

	// 1. 进项税可抵扣（deductible=true）：入库成本取未税本位币金额
	// 2 箱 * 100 未税 = 200 未税，226 含税；折合 20 kg => invUnitCost = 10.000000, invAmount = 200.00
	itemsDed, totalQty, totals, err := svc.buildReceiptItems(context.Background(), uuid.New(), whID, false, d("1"), true, []ReceiptItemReq{
		{ItemID: itemID, UnitID: boxUnit, Qty: d("2"), Price: d("100"), TaxRate: d("13")},
	})
	if err != nil {
		t.Fatalf("buildReceiptItems deductible failed: %v", err)
	}
	if !totalQty.Equal(d("2")) || !totals.AmountLocal.Equal(d("200")) || !totals.AmountWithTaxLocal.Equal(d("226")) {
		t.Fatalf("unexpected totals: qty=%s base=%s baseTax=%s", totalQty, totals.AmountLocal, totals.AmountWithTaxLocal)
	}
	if !itemsDed[0].BaseQty.Equal(d("20")) || !itemsDed[0].InvAmount.Equal(d("200")) || !itemsDed[0].InvUnitCost.Equal(d("10")) {
		t.Fatalf("unexpected deductible cost: baseQty=%s invAmt=%s invUC=%s", itemsDed[0].BaseQty, itemsDed[0].InvAmount, itemsDed[0].InvUnitCost)
	}

	// 2. 进项税不可抵扣（deductible=false）：入库成本取含税本位币金额 226 / 20 = 11.3
	itemsNonDed, _, _, err := svc.buildReceiptItems(context.Background(), uuid.New(), whID, false, d("1"), false, []ReceiptItemReq{
		{ItemID: itemID, UnitID: boxUnit, Qty: d("2"), Price: d("100"), TaxRate: d("13")},
	})
	if err != nil {
		t.Fatalf("buildReceiptItems non-deductible failed: %v", err)
	}
	if !itemsNonDed[0].InvAmount.Equal(d("226")) || !itemsNonDed[0].InvUnitCost.Equal(d("11.3")) {
		t.Fatalf("unexpected non-deductible cost: invAmt=%s invUC=%s", itemsNonDed[0].InvAmount, itemsNonDed[0].InvUnitCost)
	}

	// 3. L4 仓库权限 Fail-Closed：无仓库权限时拒绝
	mdmStub.allowWh = false
	if _, _, _, err := svc.buildReceiptItems(context.Background(), uuid.New(), whID, false, d("1"), true, []ReceiptItemReq{
		{ItemID: itemID, UnitID: boxUnit, Qty: d("1"), Price: d("100"), TaxRate: d("13")},
	}); err == nil {
		t.Fatalf("expected warehouse permission denied error")
	}
}
