package service

import (
	"context"
	"testing"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestDetectBomCycle(t *testing.T) {
	itemA := uuid.New()
	itemB := uuid.New()
	itemC := uuid.New()
	itemD := uuid.New()

	// 1. 直接自引用：A -> A
	if cyc, ok := detectBomCycle(itemA, []uuid.UUID{itemA}, map[uuid.UUID][]uuid.UUID{}); !ok || len(cyc) < 2 {
		t.Fatalf("expected direct self-cycle to be detected, got ok=%v cyc=%v", ok, cyc)
	}

	// 2. 两层环：已有 B -> A，现保存 A -> B
	graph2 := map[uuid.UUID][]uuid.UUID{
		itemB: {itemA},
	}
	if cyc, ok := detectBomCycle(itemA, []uuid.UUID{itemB}, graph2); !ok {
		t.Fatalf("expected 2-node cycle A->B->A to be detected")
	} else if cyc[0] != itemA || cyc[len(cyc)-1] != itemA {
		t.Fatalf("unexpected cycle path: %v", cyc)
	}

	// 3. 多层环：已有 B -> C, C -> D, D -> A，现保存 A -> B
	graph3 := map[uuid.UUID][]uuid.UUID{
		itemB: {itemC},
		itemC: {itemD},
		itemD: {itemA},
	}
	if _, ok := detectBomCycle(itemA, []uuid.UUID{itemB}, graph3); !ok {
		t.Fatalf("expected multi-level cycle A->B->C->D->A to be detected")
	}

	// 4. 菱形 DAG（合法共用子件，无环）：A -> B, A -> C, B -> D, C -> D
	graphDAG := map[uuid.UUID][]uuid.UUID{
		itemB: {itemD},
		itemC: {itemD},
	}
	if cyc, ok := detectBomCycle(itemA, []uuid.UUID{itemB, itemC}, graphDAG); ok {
		t.Fatalf("diamond DAG should NOT be treated as cycle, got %v", cyc)
	}
}

func TestExplodeBomSingleAndMultiLevelWithMerge(t *testing.T) {
	pcsID := uuid.New()
	units := map[uuid.UUID]model.Unit{
		pcsID: {UnitCode: "PCS", UnitName: "个", Precision: 2},
	}

	fgID := uuid.New()
	semiID := uuid.New()
	screwID := uuid.New()
	steelID := uuid.New()

	items := map[uuid.UUID]model.Item{
		fgID:    {ItemCode: "FG-01", ItemName: "整机", ItemType: "finished", SupplyType: "make", BaseUnitID: pcsID},
		semiID:  {ItemCode: "SEMI-01", ItemName: "机箱组件", ItemType: "semi", SupplyType: "make", BaseUnitID: pcsID},
		screwID: {ItemCode: "RAW-SCREW", ItemName: "螺丝", ItemType: "raw", SupplyType: "buy", BaseUnitID: pcsID, StdCost: decimal.RequireFromString("0.5")},
		steelID: {ItemCode: "RAW-STEEL", ItemName: "钢板", ItemType: "raw", SupplyType: "buy", BaseUnitID: pcsID, RefPurPrice: decimal.RequireFromString("100")},
	}
	for id, it := range items {
		it.ID = id
		items[id] = it
	}

	fgBomID := uuid.New()
	semiBomID := uuid.New()
	boms := map[uuid.UUID]model.Bom{
		fgBomID:   {BomCode: "BOM-FG", ParentItemID: fgID, BaseQty: decimal.NewFromInt(1), DocStatus: "approved", IsDefault: true},
		semiBomID: {BomCode: "BOM-SEMI", ParentItemID: semiID, BaseQty: decimal.NewFromInt(1), DocStatus: "approved", IsDefault: true},
	}
	for id, b := range boms {
		b.ID = id
		boms[id] = b
	}
	defaultByParent := map[uuid.UUID]uuid.UUID{
		fgID:   fgBomID,
		semiID: semiBomID,
	}

	// FG(1) 需要：SEMI-01 x 2 (损耗 0%) + RAW-SCREW x 4 (损耗 10% -> 4.4)
	// SEMI(1) 需要：RAW-STEEL x 1 (损耗 5% -> 1.05) + RAW-SCREW x 6 (损耗 0% -> 6)
	bomItems := map[uuid.UUID][]model.BomItem{
		fgBomID: {
			{ID: uuid.New(), BomID: fgBomID, LineNo: 1, ChildItemID: semiID, UnitID: pcsID, Qty: decimal.NewFromInt(2), ScrapRate: decimal.Zero},
			{ID: uuid.New(), BomID: fgBomID, LineNo: 2, ChildItemID: screwID, UnitID: pcsID, Qty: decimal.NewFromInt(4), ScrapRate: decimal.NewFromInt(10), IsKey: true},
		},
		semiBomID: {
			{ID: uuid.New(), BomID: semiBomID, LineNo: 1, ChildItemID: steelID, UnitID: pcsID, Qty: decimal.NewFromInt(1), ScrapRate: decimal.NewFromInt(5)},
			{ID: uuid.New(), BomID: semiBomID, LineNo: 2, ChildItemID: screwID, UnitID: pcsID, Qty: decimal.NewFromInt(6), ScrapRate: decimal.Zero},
		},
	}

	// 1. 单层展开（计划生产 10 台 FG）
	single, err := explodeBomCore(fgBomID, decimal.NewFromInt(10), mdmapi.BomExplodeOpts{
		MultiLevel:   false,
		MergeSame:    false,
		IncludeScrap: true,
	}, boms, defaultByParent, bomItems, items, units, map[itemUnitKey]decimal.Decimal{})
	if err != nil {
		t.Fatalf("single level explode failed: %v", err)
	}
	if len(single) != 2 {
		t.Fatalf("expected 2 direct children, got %d", len(single))
	}
	// SEMI-01: 10 * 2 = 20
	if !single[0].NetQty.Equal(decimal.NewFromInt(20)) {
		t.Fatalf("expected semi netQty 20, got %s", single[0].NetQty)
	}
	// RAW-SCREW: 10 * 4 * 1.10 = 44
	if !single[1].NetQty.Equal(decimal.NewFromInt(44)) {
		t.Fatalf("expected screw netQty 44, got %s", single[1].NetQty)
	}

	// 2. 多层展平并合并同料净需求（计划生产 10 台 FG）
	// SEMI-01 需求 20 -> 展开得到：
	//   RAW-STEEL: 20 * 1 * 1.05 = 21 (RefCost=100, RefAmount=2100)
	//   RAW-SCREW(来自SEMI): 20 * 6 = 120
	//   RAW-SCREW(来自FG):   10 * 4 * 1.10 = 44
	// 合并后 RAW-SCREW 总净需求 = 120 + 44 = 164 (RefCost=0.5, RefAmount=82)
	merged, err := explodeBomCore(fgBomID, decimal.NewFromInt(10), mdmapi.BomExplodeOpts{
		MultiLevel:   true,
		MergeSame:    true,
		IncludeScrap: true,
	}, boms, defaultByParent, bomItems, items, units, map[itemUnitKey]decimal.Decimal{})
	if err != nil {
		t.Fatalf("multi level explode failed: %v", err)
	}
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged raw materials, got %d", len(merged))
	}
	byCode := map[string]mdmapi.BomExplodeLine{}
	for _, ln := range merged {
		byCode[ln.ItemCode] = ln
	}
	steel := byCode["RAW-STEEL"]
	if !steel.NetQty.Equal(decimal.NewFromInt(21)) || !steel.RefAmount.Equal(decimal.NewFromInt(2100)) {
		t.Fatalf("unexpected steel line: netQty=%s refAmount=%s", steel.NetQty, steel.RefAmount)
	}
	screw := byCode["RAW-SCREW"]
	if !screw.NetQty.Equal(decimal.NewFromInt(164)) || !screw.RefAmount.Equal(decimal.NewFromInt(82)) {
		t.Fatalf("unexpected merged screw line: netQty=%s refAmount=%s", screw.NetQty, screw.RefAmount)
	}
	if !screw.IsKey {
		t.Fatalf("expected merged screw to preserve IsKey=true")
	}
}

func TestCompareBomsMatrixAndMasking(t *testing.T) {
	pcsID := uuid.New()
	units := map[uuid.UUID]model.Unit{
		pcsID: {UnitCode: "PCS", UnitName: "个", Precision: 2},
	}
	tax13ID := uuid.New()
	taxRates := map[uuid.UUID]decimal.Decimal{
		tax13ID: decimal.NewFromInt(13),
	}

	fgID := uuid.New()
	matSame := uuid.New()
	matChanged := uuid.New()
	matRemoved := uuid.New()
	matAdded := uuid.New()

	items := map[uuid.UUID]model.Item{
		fgID:       {ItemCode: "FG-100", ItemName: "智能电控柜", BaseUnitID: pcsID},
		matSame:    {ItemCode: "M-01", ItemName: "电源模块", BaseUnitID: pcsID, StdCost: decimal.NewFromInt(100), DefaultTaxRateID: &tax13ID},
		matChanged: {ItemCode: "M-02", ItemName: "铜排", BaseUnitID: pcsID, StdCost: decimal.NewFromInt(50), DefaultTaxRateID: &tax13ID},
		matRemoved: {ItemCode: "M-03", ItemName: "旧款风扇", BaseUnitID: pcsID, StdCost: decimal.NewFromInt(20), DefaultTaxRateID: &tax13ID},
		matAdded:   {ItemCode: "M-04", ItemName: "静音风扇", BaseUnitID: pcsID, StdCost: decimal.NewFromInt(30), DefaultTaxRateID: &tax13ID},
	}
	for id, it := range items {
		it.ID = id
		items[id] = it
	}

	bom1ID := uuid.New()
	bom2ID := uuid.New()
	boms := map[uuid.UUID]model.Bom{
		bom1ID: {BomCode: "BOM-V1", BomName: "标准版", ParentItemID: fgID, Version: "V1.0", BaseQty: decimal.NewFromInt(1), IsDefault: true, DocStatus: "approved"},
		bom2ID: {BomCode: "BOM-V2", BomName: "高配版", ParentItemID: fgID, Version: "V2.0", BaseQty: decimal.NewFromInt(1), DocStatus: "approved"},
	}
	for id, b := range boms {
		b.ID = id
		boms[id] = b
	}

	// BOM-V1: M-01(1, 0%) = 100, M-02(2, 0%) = 100, M-03(1, 0%) = 20  => 未税=220, 含税=248.60
	// BOM-V2: M-01(1, 0%) = 100, M-02(3, 0%) = 150, M-04(2, 0%) = 60  => 未税=310, 含税=350.30
	bomItems := map[uuid.UUID][]model.BomItem{
		bom1ID: {
			{ID: uuid.New(), BomID: bom1ID, ChildItemID: matSame, UnitID: pcsID, Qty: decimal.NewFromInt(1)},
			{ID: uuid.New(), BomID: bom1ID, ChildItemID: matChanged, UnitID: pcsID, Qty: decimal.NewFromInt(2)},
			{ID: uuid.New(), BomID: bom1ID, ChildItemID: matRemoved, UnitID: pcsID, Qty: decimal.NewFromInt(1)},
		},
		bom2ID: {
			{ID: uuid.New(), BomID: bom2ID, ChildItemID: matSame, UnitID: pcsID, Qty: decimal.NewFromInt(1)},
			{ID: uuid.New(), BomID: bom2ID, ChildItemID: matChanged, UnitID: pcsID, Qty: decimal.NewFromInt(3)},
			{ID: uuid.New(), BomID: bom2ID, ChildItemID: matAdded, UnitID: pcsID, Qty: decimal.NewFromInt(2)},
		},
	}

	res, err := compareBomsCore([]uuid.UUID{bom1ID, bom2ID}, boms, bomItems, items, units, map[itemUnitKey]decimal.Decimal{}, taxRates, decimal.NewFromInt(13))
	if err != nil {
		t.Fatalf("compareBomsCore failed: %v", err)
	}
	if len(res.Headers) != 2 || len(res.Rows) != 4 {
		t.Fatalf("unexpected headers=%d rows=%d", len(res.Headers), len(res.Rows))
	}

	// 校验预计成本（未税/含税）
	if !res.Headers[0].EstCostExclTax.Equal(decimal.NewFromInt(220)) || !res.Headers[0].EstCostInclTax.Equal(decimal.RequireFromString("248.60")) {
		t.Fatalf("unexpected bom1 cost: excl=%v incl=%v", res.Headers[0].EstCostExclTax, res.Headers[0].EstCostInclTax)
	}
	if !res.Headers[1].EstCostExclTax.Equal(decimal.NewFromInt(310)) || !res.Headers[1].EstCostInclTax.Equal(decimal.RequireFromString("350.30")) {
		t.Fatalf("unexpected bom2 cost: excl=%v incl=%v", res.Headers[1].EstCostExclTax, res.Headers[1].EstCostInclTax)
	}

	rowByCode := map[string]mdmapi.BomCompareRow{}
	for _, r := range res.Rows {
		rowByCode[r.ItemCode] = r
	}

	if rowByCode["M-01"].HasDiff || rowByCode["M-01"].Cells[1].DiffType != "same" {
		t.Fatalf("M-01 should be same without diff, got %+v", rowByCode["M-01"])
	}
	if !rowByCode["M-02"].HasDiff || rowByCode["M-02"].Cells[1].DiffType != "changed" {
		t.Fatalf("M-02 should be changed, got %+v", rowByCode["M-02"])
	}
	if !rowByCode["M-03"].HasDiff || rowByCode["M-03"].Cells[1].DiffType != "removed" {
		t.Fatalf("M-03 should be removed, got %+v", rowByCode["M-03"])
	}
	if !rowByCode["M-04"].HasDiff || rowByCode["M-04"].Cells[1].DiffType != "added" {
		t.Fatalf("M-04 should be added, got %+v", rowByCode["M-04"])
	}

	// 验证 erpkit/mask 对对比结果中的成本字段脱敏
	noPermCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{},
	})
	mask.Apply(noPermCtx, res)
	if res.Headers[0].EstCostExclTax != nil || res.Headers[0].EstCostInclTax != nil {
		t.Fatalf("expected header est costs to be masked nil without inv_cost perm")
	}
	if res.Rows[0].Cells[0].EstCost != nil {
		t.Fatalf("expected cell est cost to be masked nil without inv_cost perm")
	}
}
