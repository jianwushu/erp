package service

import (
	"context"
	"testing"
	"time"

	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/plan/model"
	purapi "base-admin/modules/pur/api"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestApplyForecastConsumption(t *testing.T) {
	itemID := uuid.New()
	dec10 := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	dec20 := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	jan10 := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)

	demands := []model.PlanDemand{
		{DemandType: model.DemandTypeSalForecast, ItemID: itemID, Qty: decimal.NewFromInt(100), RequiredDate: dec20},
		{DemandType: model.DemandTypeSalOrder, ItemID: itemID, Qty: decimal.NewFromInt(60), RequiredDate: dec10},
		{DemandType: model.DemandTypeSalForecast, ItemID: itemID, Qty: decimal.NewFromInt(80), RequiredDate: jan10},
	}

	out := ApplyForecastConsumption(demands)
	// 12月预测 100 被同月 SO 60 冲减，剩余净预测 40（总净需求 = 60 + 40 = 100，而非 160）
	if !out[0].ConsumedQty.Equal(decimal.NewFromInt(60)) || !out[0].NetQty.Equal(decimal.NewFromInt(40)) {
		t.Fatalf("expected Dec forecast consumed=60 net=40, got consumed=%s net=%s", out[0].ConsumedQty, out[0].NetQty)
	}
	// SO 确定需求净量仍为 60
	if !out[1].NetQty.Equal(decimal.NewFromInt(60)) {
		t.Fatalf("expected SO net=60, got %s", out[1].NetQty)
	}
	// 跨月（次年 1 月）预测不受 12 月 SO 冲减
	if !out[2].ConsumedQty.IsZero() || !out[2].NetQty.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("expected Jan forecast untouched net=80, got consumed=%s net=%s", out[2].ConsumedQty, out[2].NetQty)
	}
}

func TestComputeLowLevelCodes(t *testing.T) {
	fg := uuid.New()
	semi := uuid.New()
	raw := uuid.New()

	// fg -> semi, fg -> raw, semi -> raw
	// raw 同时出现在第 1 层和第 2 层，低层码必须是 max = 2
	edges := []mdmapi.BomEdge{
		{ParentItemID: fg, ChildItemID: semi},
		{ParentItemID: fg, ChildItemID: raw},
		{ParentItemID: semi, ChildItemID: raw},
	}
	llc := ComputeLowLevelCodes(edges)
	if llc[fg] != 0 || llc[semi] != 1 || llc[raw] != 2 {
		t.Fatalf("expected LLC fg=0 semi=1 raw=2, got %v", llc)
	}
}

func TestApplyLotSizing(t *testing.T) {
	if got := ApplyLotSizing(decimal.NewFromInt(37), model.LotRuleLFL, decimal.NewFromInt(50), decimal.NewFromInt(10)); !got.Equal(decimal.NewFromInt(37)) {
		t.Fatalf("LFL expected 37, got %s", got)
	}
	if got := ApplyLotSizing(decimal.NewFromInt(37), model.LotRuleFixed, decimal.NewFromInt(20), decimal.Zero); !got.Equal(decimal.NewFromInt(40)) {
		t.Fatalf("FIXED(20) for 37 expected 40, got %s", got)
	}
	if got := ApplyLotSizing(decimal.NewFromInt(37), model.LotRuleMinMult, decimal.NewFromInt(50), decimal.NewFromInt(15)); !got.Equal(decimal.NewFromInt(60)) {
		t.Fatalf("MIN_MULT(min=50,mult=15) for 37 expected 60, got %s", got)
	}
}

type stubPlanMDM struct {
	mdmapi.Service
	items    map[uuid.UUID]mdmapi.ItemInfo
	boms     map[uuid.UUID]*mdmapi.BomSummary
	exploded map[uuid.UUID][]mdmapi.BomExplodeLine
	mrpWhs   []mdmapi.WarehouseInfo
}

func (m *stubPlanMDM) GetItems(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.ItemInfo, error) {
	out := make(map[uuid.UUID]mdmapi.ItemInfo, len(ids))
	for _, id := range ids {
		if it, ok := m.items[id]; ok {
			out[id] = it
		}
	}
	return out, nil
}
func (m *stubPlanMDM) GetDefaultBom(_ context.Context, parentID uuid.UUID) (*mdmapi.BomSummary, error) {
	return m.boms[parentID], nil
}
func (m *stubPlanMDM) ExplodeBom(_ context.Context, bomID uuid.UUID, planQty decimal.Decimal, _ mdmapi.BomExplodeOpts) ([]mdmapi.BomExplodeLine, error) {
	base := m.exploded[bomID]
	out := make([]mdmapi.BomExplodeLine, len(base))
	for i, ln := range base {
		ln.NetQty = ln.Qty.Mul(planQty)
		out[i] = ln
	}
	return out, nil
}
func (m *stubPlanMDM) ListMrpWarehouses(_ context.Context) ([]mdmapi.WarehouseInfo, error) {
	return m.mrpWhs, nil
}

type stubPlanInv struct {
	invapi.Service
	avail []invapi.AvailableSummary
}

func (i *stubPlanInv) QueryAvailable(_ context.Context, _ invapi.AvailableFilter) ([]invapi.AvailableSummary, error) {
	return i.avail, nil
}

type stubPlanPur struct {
	purapi.Service
	resp *purapi.PriceCandidatesResp
}

func (p *stubPlanPur) PriceCandidates(_ context.Context, _ purapi.PriceCandidatesReq) (*purapi.PriceCandidatesResp, error) {
	return p.resp, nil
}

func TestKittingCheckPrioritySharedPoolAndMasking(t *testing.T) {
	fg1 := uuid.New()
	fg2 := uuid.New()
	raw := uuid.New()
	bom1 := uuid.New()
	bom2 := uuid.New()
	whID := uuid.New()

	pExcl := decimal.NewFromInt(10)
	pIncl := decimal.NewFromFloat(11.3)

	svc := New(
		&stubPlanMDM{
			items: map[uuid.UUID]mdmapi.ItemInfo{
				fg1: {ID: fg1, ItemCode: "FG-1", ItemName: "高优成品"},
				fg2: {ID: fg2, ItemCode: "FG-2", ItemName: "低优成品"},
				raw: {ID: raw, ItemCode: "RAW-1", ItemName: "共用芯片", LeadTimeDays: 5},
			},
			boms: map[uuid.UUID]*mdmapi.BomSummary{
				fg1: {ID: bom1, ParentItemID: fg1},
				fg2: {ID: bom2, ParentItemID: fg2},
			},
			exploded: map[uuid.UUID][]mdmapi.BomExplodeLine{
				bom1: {{ChildItemID: raw, ItemCode: "RAW-1", ItemName: "共用芯片", Qty: decimal.NewFromInt(1)}},
				bom2: {{ChildItemID: raw, ItemCode: "RAW-1", ItemName: "共用芯片", Qty: decimal.NewFromInt(1)}},
			},
			mrpWhs: []mdmapi.WarehouseInfo{{ID: whID, IsMrpIncluded: true}},
		},
		nil,
		&stubPlanInv{
			avail: []invapi.AvailableSummary{
				{WarehouseID: whID, ItemID: raw, AvailableQty: decimal.NewFromInt(12)}, // 共用池只有 12 个
			},
		},
		&stubPlanPur{
			resp: &purapi.PriceCandidatesResp{
				Items: []purapi.ItemPriceCandidates{{
					ItemID:       raw,
					RecommendIdx: 0,
					Candidates: []purapi.SupplierPriceCandidate{{
						SupplierID:   uuid.New(),
						Price:        &pExcl,
						PriceWithTax: &pIncl,
					}},
				}},
			},
		},
		nil,
		nil,
	)

	resp, err := svc.computeKittingRaw(context.Background(), KittingCheckReq{
		Targets: []KittingTargetReq{
			{Label: "低优单", ItemID: fg2, PlanQty: decimal.NewFromInt(10), Priority: 5},
			{Label: "高优单", ItemID: fg1, PlanQty: decimal.NewFromInt(10), Priority: 1},
		},
	})
	if err != nil {
		t.Fatalf("KittingCheck failed: %v", err)
	}
	// 高优单排第一：100% 齐套，消耗 10 个；低优单排第二：只剩 2 个，最大可开工 2 套，缺 8 个
	if resp.Results[0].Label != "高优单" || !resp.Results[0].KittingRate.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected high priority 100%% kitting, got %+v", resp.Results[0])
	}
	if resp.Results[1].Label != "低优单" || !resp.Results[1].MaxBuildableQty.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("expected low priority maxBuildable=2, got %+v", resp.Results[1])
	}
	// 汇总缺口 8 个，采购未税 80 / 含税 90.40
	if resp.TotalShortageExclTax == nil || !resp.TotalShortageExclTax.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("expected totalShortageExclTax=80, got %v", resp.TotalShortageExclTax)
	}
	if resp.TotalShortageInclTax == nil || !resp.TotalShortageInclTax.Equal(decimal.NewFromFloat(90.4)) {
		t.Fatalf("expected totalShortageInclTax=90.4, got %v", resp.TotalShortageInclTax)
	}

	// 验证脱敏
	mask.ApplyWithChecker(resp, func(string) bool { return false }, false, mask.S3)
	if resp.TotalShortageExclTax != nil || resp.TotalShortageInclTax != nil {
		t.Fatalf("expected shortage cost masked to nil")
	}
}
