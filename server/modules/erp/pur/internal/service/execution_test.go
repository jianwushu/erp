package service

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"context"
	"testing"

	billapi "base-admin/modules/erp/bill/api"
	invapi "base-admin/modules/erp/inv/api"
	mdmapi "base-admin/modules/erp/mdm/api"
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

func (m *stubMDM) RegisterRefChecker(_ string, _ mdmapi.RefChecker) {}
func (m *stubMDM) GetItems(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.ItemInfo, error) {
	out := make(map[uuid.UUID]mdmapi.ItemInfo)
	for _, id := range ids {
		if info, ok := m.items[id]; ok {
			out[id] = info
		}
	}
	return out, nil
}
func (m *stubMDM) GetItemImages(_ context.Context, _ []uuid.UUID) (map[uuid.UUID][]mdmapi.ItemImageInfo, error) {
	return map[uuid.UUID][]mdmapi.ItemImageInfo{}, nil
}
func (m *stubMDM) GetItemByCode(_ context.Context, _ string) (*mdmapi.ItemInfo, error) { return nil, nil }
func (m *stubMDM) GetPartner(_ context.Context, _ string, id uuid.UUID) (*mdmapi.PartnerInfo, error) {
	return m.partners[id], nil
}
func (m *stubMDM) GetPartners(_ context.Context, _ string, ids []uuid.UUID) (map[uuid.UUID]mdmapi.PartnerInfo, error) {
	out := make(map[uuid.UUID]mdmapi.PartnerInfo, len(ids))
	for _, id := range ids {
		if p, ok := m.partners[id]; ok && p != nil {
			out[id] = *p
		}
	}
	return out, nil
}
func (m *stubMDM) GetPartnerDeliveryInfo(_ context.Context, _ string, _ uuid.UUID) (*mdmapi.PartnerDeliveryInfo, error) {
	return &mdmapi.PartnerDeliveryInfo{}, nil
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
func (m *stubMDM) GetLocations(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]mdmapi.LocationInfo, error) {
	return map[uuid.UUID]mdmapi.LocationInfo{}, nil
}
func (m *stubMDM) GetTaxRate(_ context.Context, _ uuid.UUID) (*mdmapi.TaxRateInfo, error) {
	return nil, nil
}
func (m *stubMDM) GetCurrency(_ context.Context, code string) (*mdmapi.CurrencyInfo, error) {
	return m.currencies[code], nil
}
func (m *stubMDM) ListActiveSuppliers(_ context.Context) ([]mdmapi.SupplierOption, error) {
	out := make([]mdmapi.SupplierOption, 0, len(m.partners))
	for id, p := range m.partners {
		if p == nil {
			continue
		}
		out = append(out, mdmapi.SupplierOption{
			ID:           id,
			SupplierCode: p.Code,
			SupplierName: p.Name,
			CurrencyCode: p.CurrencyCode,
		})
	}
	return out, nil
}
func (m *stubMDM) ListActiveCustomers(_ context.Context) ([]mdmapi.CustomerOption, error) {
	return nil, nil
}
func (m *stubMDM) PageActiveSuppliers(_ context.Context, _ string, _, _ int) ([]mdmapi.SupplierOption, int64, error) {
	return nil, 0, nil
}
func (m *stubMDM) PageActiveCustomers(_ context.Context, _ string, _, _ int) ([]mdmapi.CustomerOption, int64, error) {
	return nil, 0, nil
}
func (m *stubMDM) GetPaymentTerm(_ context.Context, _ uuid.UUID) (*mdmapi.PaymentTermOption, error) {
	return nil, nil
}
func (m *stubMDM) ListActivePaymentTerms(_ context.Context) ([]mdmapi.PaymentTermOption, error) {
	return nil, nil
}
func (m *stubMDM) ListActiveItems(_ context.Context, _ string, _ int) ([]mdmapi.ItemOption, error) {
	return nil, nil
}
func (m *stubMDM) PageActiveItems(_ context.Context, _ string, _, _ int) ([]mdmapi.ItemOption, int64, error) {
	return nil, 0, nil
}
func (m *stubMDM) ListActiveCategories(_ context.Context) ([]mdmapi.CategoryOption, error) {
	return nil, nil
}
func (m *stubMDM) ListActiveLocations(_ context.Context, _ *uuid.UUID) ([]mdmapi.LocationOption, error) {
	return nil, nil
}
func (m *stubMDM) ListActiveTaxRates(_ context.Context) ([]mdmapi.TaxRateInfo, error) {
	return []mdmapi.TaxRateInfo{}, nil
}
func (m *stubMDM) ListActiveCurrencies(_ context.Context) ([]mdmapi.CurrencyInfo, error) {
	out := make([]mdmapi.CurrencyInfo, 0, len(m.currencies))
	for _, c := range m.currencies {
		if c != nil {
			out = append(out, *c)
		}
	}
	return out, nil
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
func (m *stubMDM) ListActiveWarehouses(_ context.Context) ([]mdmapi.WarehouseInfo, error) {
	return nil, nil
}
func (m *stubMDM) GetBomSummary(_ context.Context, _ uuid.UUID) (*mdmapi.BomSummary, error) {
	return nil, nil
}
func (m *stubMDM) GetDefaultBom(_ context.Context, _ uuid.UUID) (*mdmapi.BomSummary, error) {
	return nil, nil
}
func (m *stubMDM) ListActiveBomsByParent(_ context.Context, _ uuid.UUID) ([]mdmapi.BomSummary, error) {
	return nil, nil
}
func (m *stubMDM) ListBomSubstitutes(_ context.Context, _ []uuid.UUID) (map[uuid.UUID][]mdmapi.BomSubstituteInfo, error) {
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
	svc := New(mdmStub, nil, nil)

	// 1. 进项税可抵扣（deductible=true）：入库成本取未税本位币金额
	// 2 箱 * 100 未税 = 200 未税，226 含税；折合 20 kg => invUnitCost = 10.000000, invAmount = 200.00
	itemsDed, totalQty, totals, err := svc.buildReceiptItems(context.Background(), uuid.New(), whID, false, d("1"), true, []purtypes.ReceiptItemReq{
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
	itemsNonDed, _, _, err := svc.buildReceiptItems(context.Background(), uuid.New(), whID, false, d("1"), false, []purtypes.ReceiptItemReq{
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
	if _, _, _, err := svc.buildReceiptItems(context.Background(), uuid.New(), whID, false, d("1"), true, []purtypes.ReceiptItemReq{
		{ItemID: itemID, UnitID: boxUnit, Qty: d("1"), Price: d("100"), TaxRate: d("13")},
	}); err == nil {
		t.Fatalf("expected warehouse permission denied error")
	}
}
