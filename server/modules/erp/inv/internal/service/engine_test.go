package service

import (
	"math/rand"
	"sync"
	"testing"
	"time"

	invapi "base-admin/modules/erp/inv/api"
	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/modules/erp/inv/model"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal {
	return money.MustParse(s)
}

func TestMovingWeightedAverageCostAndZeroTail(t *testing.T) {
	// 入库 3 件，总金额 10.00 -> 单价 3.333333（存在除不尽尾差场景）
	s1 := CalcCostIn(decimal.Zero, decimal.Zero, decimal.Zero, d("3"), d("10.00"))
	if !s1.NewQty.Equal(d("3")) || !s1.NewAmount.Equal(d("10.00")) {
		t.Fatalf("step1 unexpected: %+v", s1)
	}
	if !s1.UnitCost.Equal(d("3.333333")) {
		t.Fatalf("step1 unitCost got %s, want 3.333333", s1.UnitCost)
	}

	// 出库 1 件 -> round2(1 * 10 / 3) = 3.33，余 2 件，余 6.67
	s2 := CalcCostOut(s1.NewQty, s1.NewAmount, s1.LastUnitCost, decimal.Zero, d("1"))
	if !s2.Amount.Equal(d("3.33")) || !s2.NewQty.Equal(d("2")) || !s2.NewAmount.Equal(d("6.67")) {
		t.Fatalf("step2 unexpected: %+v", s2)
	}

	// 再出库 1 件 -> round2(1 * 6.67 / 2) = 3.34，余 1 件，余 3.33
	s3 := CalcCostOut(s2.NewQty, s2.NewAmount, s2.LastUnitCost, decimal.Zero, d("1"))
	if !s3.Amount.Equal(d("3.34")) || !s3.NewQty.Equal(d("1")) || !s3.NewAmount.Equal(d("3.33")) {
		t.Fatalf("step3 unexpected: %+v", s3)
	}

	// 最后出清 1 件 -> 尾差归零：出库金额 = 3.33，余量 = 0，余金额 = 0
	s4 := CalcCostOut(s3.NewQty, s3.NewAmount, s3.LastUnitCost, decimal.Zero, d("1"))
	if !s4.Amount.Equal(d("3.33")) || !s4.NewQty.IsZero() || !s4.NewAmount.IsZero() {
		t.Fatalf("step4 zero-tail failed: %+v", s4)
	}

	// 总入库金额 == 三次出库金额之和（10.00 == 3.33 + 3.34 + 3.33）
	totalOut := s2.Amount.Add(s3.Amount).Add(s4.Amount)
	if !totalOut.Equal(d("10.00")) {
		t.Fatalf("total out amount %s != 10.00", totalOut)
	}
}

func TestCostOutNegativeFallback(t *testing.T) {
	// 零库存负出库：优先使用 lastUnitCost，其次参考成本
	s1 := CalcCostOut(decimal.Zero, decimal.Zero, d("12.50"), d("9.00"), d("4"))
	if !s1.UnitCost.Equal(d("12.50")) || !s1.Amount.Equal(d("50.00")) {
		t.Fatalf("expected lastUnitCost 12.50, got %+v", s1)
	}
	if !s1.NewQty.Equal(d("-4")) || !s1.NewAmount.Equal(d("-50.00")) {
		t.Fatalf("expected qty -4 amt -50.00, got %+v", s1)
	}

	// 无 lastUnitCost 时回退参考成本
	s2 := CalcCostOut(decimal.Zero, decimal.Zero, decimal.Zero, d("8.25"), d("2"))
	if !s2.UnitCost.Equal(d("8.25")) || !s2.Amount.Equal(d("16.50")) {
		t.Fatalf("expected refCost 8.25, got %+v", s2)
	}

	// 补入库回正到 0 时金额归零
	s3 := CalcCostIn(s2.NewQty, s2.NewAmount, s2.LastUnitCost, d("2"), d("16.50"))
	if !s3.NewQty.IsZero() || !s3.NewAmount.IsZero() {
		t.Fatalf("expected zero qty and zero amount on replenishment, got %+v", s3)
	}
}

func TestCalcCostReverse(t *testing.T) {
	// 场景：入 10 件 @ 100.00 -> 再入 10 件 @ 200.00（均价 15）-> 冲销第一笔入库（原金额 100.00）
	// 冲销后应余 10 件、金额 200.00（而非按均价 15 扣 150）
	r1 := CalcCostReverse(d("20"), d("300.00"), d("15.00"), invapi.DirectionIn, d("10"), d("100.00"), d("10.00"))
	if !r1.NewQty.Equal(d("10")) || !r1.NewAmount.Equal(d("200.00")) || !r1.LastUnitCost.Equal(d("20")) {
		t.Fatalf("reverse in failed: %+v", r1)
	}

	// 冲销出库：原出库 3 件金额 33.33，当前余 7 件金额 66.67 -> 恢复 10 件 100.00
	r2 := CalcCostReverse(d("7"), d("66.67"), d("9.524286"), invapi.DirectionOut, d("3"), d("33.33"), d("11.11"))
	if !r2.NewQty.Equal(d("10")) || !r2.NewAmount.Equal(d("100.00")) || !r2.LastUnitCost.Equal(d("10")) {
		t.Fatalf("reverse out failed: %+v", r2)
	}
}

func TestSortDimKeysAndCostKeys(t *testing.T) {
	w1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	w2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	i1 := uuid.MustParse("00000000-0000-0000-0000-000000000011")
	i2 := uuid.MustParse("00000000-0000-0000-0000-000000000012")

	keys := []invapi.DimKey{
		{WarehouseID: w2, ItemID: i1},
		{WarehouseID: w1, ItemID: i2, StockStatus: invapi.StockStatusNormal},
		{WarehouseID: w1, ItemID: i2}, // 与上一条规范化后重复
		{WarehouseID: w1, ItemID: i1, StockStatus: invapi.StockStatusFrozen},
	}
	sorted := SortDimKeys(keys)
	if len(sorted) != 3 {
		t.Fatalf("expected 3 deduplicated keys, got %d", len(sorted))
	}
	if sorted[0].WarehouseID != w1 || sorted[0].ItemID != i1 {
		t.Fatalf("unexpected sorted[0]: %+v", sorted[0])
	}
	if sorted[1].WarehouseID != w1 || sorted[1].ItemID != i2 || sorted[1].StockStatus != invapi.StockStatusNormal {
		t.Fatalf("unexpected sorted[1]: %+v", sorted[1])
	}
	if sorted[2].WarehouseID != w2 || sorted[2].ItemID != i1 {
		t.Fatalf("unexpected sorted[2]: %+v", sorted[2])
	}

	ck := SortCostKeys([]CostKey{
		{ScopeID: w2, ItemID: i1},
		{ScopeID: invapi.ZeroUUID, ItemID: i2},
		{ScopeID: invapi.ZeroUUID, ItemID: i1},
		{ScopeID: invapi.ZeroUUID, ItemID: i1}, // dup
	})
	if len(ck) != 3 || ck[0].ScopeID != invapi.ZeroUUID || ck[0].ItemID != i1 || ck[2].ScopeID != w2 {
		t.Fatalf("unexpected sorted cost keys: %+v", ck)
	}
}

func TestNegativeStockGuard(t *testing.T) {
	// 仓库不得比全局更宽松
	cases := []struct {
		globalAllow bool
		whAllow     bool
		afterQty    string
		wantErr     bool
	}{
		{false, false, "-1", true},
		{false, true, "-1", true}, // 全局禁止时，即使仓库开启也必须禁止
		{true, false, "-1", true}, // 仓库更严格时禁止
		{true, true, "-1", false}, // 双开才允许
		{false, false, "0", false},
		{false, false, "5", false},
	}
	for _, tc := range cases {
		err := CheckNegativeGuard(tc.globalAllow, tc.whAllow, d(tc.afterQty))
		if (err != nil) != tc.wantErr {
			t.Errorf("global=%v wh=%v after=%s: err=%v wantErr=%v", tc.globalAllow, tc.whAllow, tc.afterQty, err, tc.wantErr)
		}
	}

	// 可用量守卫：禁止侵占其他单据预留
	if err := CheckAvailableGuard(false, false, d("5"), d("6")); err == nil {
		t.Fatal("expected error when afterQty < reservedQty")
	}
	if err := CheckAvailableGuard(false, false, d("6"), d("6")); err != nil {
		t.Fatalf("unexpected error when afterQty == reservedQty: %v", err)
	}
}

func TestReservePlanAndStatus(t *testing.T) {
	// 充足
	alloc, short := CalcReservePlan(d("10"), d("6"), false)
	if !alloc.Equal(d("6")) || !short.IsZero() {
		t.Fatalf("sufficient failed: alloc=%s short=%s", alloc, short)
	}

	// 不足 + 严格模式（不允许部分）
	alloc, short = CalcReservePlan(d("4"), d("10"), false)
	if !alloc.IsZero() || !short.Equal(d("6")) {
		t.Fatalf("strict shortage failed: alloc=%s short=%s", alloc, short)
	}

	// 不足 + 允许部分预留
	alloc, short = CalcReservePlan(d("4"), d("10"), true)
	if !alloc.Equal(d("4")) || !short.Equal(d("6")) {
		t.Fatalf("partial shortage failed: alloc=%s short=%s", alloc, short)
	}

	// 负可用量视为 0
	alloc, short = CalcReservePlan(d("-3"), d("5"), true)
	if !alloc.IsZero() || !short.Equal(d("5")) {
		t.Fatalf("negative available failed: alloc=%s short=%s", alloc, short)
	}

	// 预留状态计算
	if st := ComputeReserveStatus(d("10"), d("0"), d("0")); st != invapi.ReserveStatusActive {
		t.Fatalf("got %s want active", st)
	}
	if st := ComputeReserveStatus(d("10"), d("4"), d("0")); st != invapi.ReserveStatusPartial {
		t.Fatalf("got %s want partial", st)
	}
	if st := ComputeReserveStatus(d("10"), d("10"), d("0")); st != invapi.ReserveStatusConsumed {
		t.Fatalf("got %s want consumed", st)
	}
	if st := ComputeReserveStatus(d("10"), d("4"), d("6")); st != invapi.ReserveStatusReleased {
		t.Fatalf("got %s want released", st)
	}
}

func TestMatchesFreezeAndCostScope(t *testing.T) {
	wh1 := uuid.New()
	wh2 := uuid.New()
	item1 := uuid.New()
	item2 := uuid.New()
	loc1 := uuid.New()

	// 整仓冻结（ItemID=Zero, LocationID=Zero）
	fullWh := model.InvFreeze{WarehouseID: wh1, ItemID: invapi.ZeroUUID, LocationID: invapi.ZeroUUID}
	if !MatchesFreeze(fullWh, wh1, item1, loc1) || MatchesFreeze(fullWh, wh2, item1, loc1) {
		t.Fatal("full warehouse freeze mismatch")
	}

	// 按物料冻结（全库位）
	byItem := model.InvFreeze{WarehouseID: wh1, ItemID: item1, LocationID: invapi.ZeroUUID}
	if !MatchesFreeze(byItem, wh1, item1, loc1) || MatchesFreeze(byItem, wh1, item2, loc1) {
		t.Fatal("by-item freeze mismatch")
	}

	// 成本范围解析
	if ResolveCostScopeID(invapi.CostScopeTenant, wh1) != invapi.ZeroUUID {
		t.Fatal("tenant scope should resolve to ZeroUUID")
	}
	if ResolveCostScopeID(invapi.CostScopeWarehouse, wh1) != wh1 {
		t.Fatal("warehouse scope should resolve to warehouseID")
	}
}

func TestCostFieldMasking(t *testing.T) {
	c := d("12.345678")
	a := d("123.46")
	rows := []invtypes.StockView{{AvgCost: &c, StockAmount: &a}}

	// 无 erp:field:inv_cost 权限时必须脱敏为 nil
	mask.ApplyWithChecker(&rows, func(string) bool { return false }, false, mask.S3)
	if rows[0].AvgCost != nil || rows[0].StockAmount != nil {
		t.Fatalf("expected cost fields masked, got %+v", rows[0])
	}

	// 有权限时保留
	c2 := d("12.345678")
	a2 := d("123.46")
	ledgers := []invtypes.LedgerView{{UnitCost: &c2, Amount: &a2}}
	mask.ApplyWithChecker(&ledgers, func(code string) bool { return code == mask.PermInvCost }, false, mask.S3)
	if ledgers[0].UnitCost == nil || !ledgers[0].UnitCost.Equal(c2) || ledgers[0].Amount == nil || !ledgers[0].Amount.Equal(a2) {
		t.Fatalf("expected cost fields preserved with perm, got %+v", ledgers[0])
	}
}

func TestConcurrentLexicographicalLockOrdering(t *testing.T) {
	// 模拟 32 个并发 goroutine 对重叠的库存维度键乱序请求加锁，经 SortDimKeys 排序后应零死锁且无数据竞争。
	type slot struct {
		mu    sync.Mutex
		count int
	}
	wh := uuid.New()
	dims := make([]invapi.DimKey, 8)
	slots := make(map[invapi.DimKey]*slot, len(dims))

	for i := range dims {
		dims[i] = invapi.DimKey{
			WarehouseID: wh,
			ItemID:      uuid.New(),
			StockStatus: invapi.StockStatusNormal,
		}
		slots[dims[i]] = &slot{}
	}

	const workers = 32
	const iters = 100
	var wg sync.WaitGroup
	wg.Add(workers)

	for w := 0; w < workers; w++ {
		seed := int64(w + 1)
		go func() {
			defer wg.Done()
			rng := rand.New(rand.NewSource(seed))
			for it := 0; it < iters; it++ {
				// 随机挑选 4 个维度并打乱顺序
				perm := rng.Perm(len(dims))
				subset := make([]invapi.DimKey, 0, 4)
				for _, idx := range perm[:4] {
					subset = append(subset, dims[idx])
				}
				sorted := SortDimKeys(subset)
				for _, dk := range sorted {
					slots[dk].mu.Lock()
				}
				for _, dk := range sorted {
					slots[dk].count++
				}
				for i := len(sorted) - 1; i >= 0; i-- {
					slots[sorted[i]].mu.Unlock()
				}
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock detected in concurrent lock ordering test")
	}

	total := 0
	for _, s := range slots {
		total += s.count
	}
	if total != workers*iters*4 {
		t.Fatalf("expected total increments %d, got %d", workers*iters*4, total)
	}
}

func TestAllocateReserveAcrossDims(t *testing.T) {
	wh := uuid.New()
	item := uuid.New()
	loc1 := uuid.MustParse("00000099-0000-7000-8000-000300070001")
	loc2 := uuid.MustParse("00000099-0000-7000-8000-000300070002")
	dk1 := invapi.DimKey{WarehouseID: wh, LocationID: loc1, ItemID: item, StockStatus: invapi.StockStatusNormal}
	dk2 := invapi.DimKey{WarehouseID: wh, LocationID: loc2, ItemID: item, StockStatus: invapi.StockStatusNormal}

	// 1. 跨库位拆分分配：loc1=6, loc2=8，需求 10 -> loc1=6, loc2=4，loc2 余 4
	availMap := map[invapi.DimKey]decimal.Decimal{
		dk1: d("6"),
		dk2: d("8"),
	}
	allocs, totalAvail, shortage := AllocateReserveAcrossDims(availMap, []invapi.DimKey{dk1, dk2}, d("10"), false)
	if !totalAvail.Equal(d("14")) || !shortage.IsZero() {
		t.Fatalf("unexpected totalAvail=%s shortage=%s", totalAvail, shortage)
	}
	if len(allocs) != 2 || allocs[0].DimKey != dk1 || !allocs[0].Qty.Equal(d("6")) || allocs[1].DimKey != dk2 || !allocs[1].Qty.Equal(d("4")) {
		t.Fatalf("unexpected allocs: %+v", allocs)
	}
	if !availMap[dk1].IsZero() || !availMap[dk2].Equal(d("4")) {
		t.Fatalf("unexpected remaining availMap: dk1=%s dk2=%s", availMap[dk1], availMap[dk2])
	}

	// 2. 同批次第二行继续消费剩余 loc2=4，partial 模式需求 7 -> 分配 4，缺口 3
	allocs2, totalAvail2, shortage2 := AllocateReserveAcrossDims(availMap, []invapi.DimKey{dk1, dk2}, d("7"), true)
	if !totalAvail2.Equal(d("4")) || !shortage2.Equal(d("3")) {
		t.Fatalf("expected totalAvail=4 shortage=3, got %s / %s", totalAvail2, shortage2)
	}
	if len(allocs2) != 1 || allocs2[0].DimKey != dk2 || !allocs2[0].Qty.Equal(d("4")) {
		t.Fatalf("unexpected partial allocs: %+v", allocs2)
	}

	// 3. 无匹配库位行时，strict 与 partial 均返回全额缺口
	allocs3, totalAvail3, shortage3 := AllocateReserveAcrossDims(availMap, nil, d("5"), true)
	if len(allocs3) != 0 || !totalAvail3.IsZero() || !shortage3.Equal(d("5")) {
		t.Fatalf("expected empty allocs and shortage=5, got %+v avail=%s short=%s", allocs3, totalAvail3, shortage3)
	}
}

func TestSelectSerialTracesToReverse(t *testing.T) {
	wh1 := uuid.New()
	wh2 := uuid.New()
	loc1 := uuid.New()
	item1 := uuid.New()
	batch1 := uuid.New()
	billID := uuid.New()
	s1 := uuid.New()
	s2 := uuid.New()
	s3 := uuid.New()

	t1 := time.Date(2026, 12, 15, 10, 0, 0, 123456000, time.UTC)
	tRev1 := t1.Add(time.Minute)
	t2 := t1.Add(2 * time.Minute)

	// 场景：同一张入库单第1次过账 SN1/SN2 -> 反审核 -> 改录 SN1/SN3 后第2次过账（t2）
	billTraces := []model.InvSerialTrace{
		{ID: uuid.New(), SerialID: s1, SerialNo: "SN1", ItemID: item1, WarehouseID: wh1, LocationID: loc1, BillID: billID, Action: invapi.DirectionIn, OccurredAt: t1},
		{ID: uuid.New(), SerialID: s2, SerialNo: "SN2", ItemID: item1, WarehouseID: wh1, LocationID: loc1, BillID: billID, Action: invapi.DirectionIn, OccurredAt: t1},
		{ID: uuid.New(), SerialID: s1, SerialNo: "SN1", ItemID: item1, WarehouseID: wh1, LocationID: loc1, BillID: billID, Action: serialActionReverseIn, OccurredAt: tRev1},
		{ID: uuid.New(), SerialID: s2, SerialNo: "SN2", ItemID: item1, WarehouseID: wh1, LocationID: loc1, BillID: billID, Action: serialActionReverseIn, OccurredAt: tRev1},
		{ID: uuid.New(), SerialID: s1, SerialNo: "SN1", ItemID: item1, WarehouseID: wh1, LocationID: loc1, BillID: billID, Action: invapi.DirectionIn, OccurredAt: t2},
		{ID: uuid.New(), SerialID: s3, SerialNo: "SN3", ItemID: item1, WarehouseID: wh1, LocationID: loc1, BillID: billID, Action: invapi.DirectionIn, OccurredAt: t2},
	}
	originals := []model.InvLedger{
		{WarehouseID: wh1, LocationID: loc1, ItemID: item1, BatchID: batch1, Direction: invapi.DirectionIn, PostedAt: t2.In(time.FixedZone("CST", 8*3600))},
	}

	targets := selectSerialTracesToReverse(originals, billTraces)
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets for postSeq 2, got %d", len(targets))
	}
	gotSNs := map[string]bool{}
	for _, tgt := range targets {
		gotSNs[tgt.trace.SerialNo] = true
		if !tgt.hasBatch || tgt.batchID != batch1 {
			t.Fatalf("expected batch1 preserved, got hasBatch=%v batch=%s", tgt.hasBatch, tgt.batchID)
		}
	}
	if !gotSNs["SN1"] || !gotSNs["SN3"] || gotSNs["SN2"] {
		t.Fatalf("unexpected reversal targets: %+v", gotSNs)
	}

	// 两步调拨同一单据号分别包含 out(t1) 和 in(t2)，反审核 ReceivePostSeq 只应选出 wh2 的 in
	trBillID := uuid.New()
	trTraces := []model.InvSerialTrace{
		{ID: uuid.New(), SerialID: s1, SerialNo: "SN1", ItemID: item1, WarehouseID: wh1, LocationID: loc1, BillID: trBillID, Action: invapi.DirectionOut, OccurredAt: t1},
		{ID: uuid.New(), SerialID: s1, SerialNo: "SN1", ItemID: item1, WarehouseID: wh2, LocationID: loc1, BillID: trBillID, Action: invapi.DirectionIn, OccurredAt: t2},
	}
	inOriginals := []model.InvLedger{
		{WarehouseID: wh2, LocationID: loc1, ItemID: item1, BatchID: batch1, Direction: invapi.DirectionIn, PostedAt: t2},
	}
	trTargets := selectSerialTracesToReverse(inOriginals, trTraces)
	if len(trTargets) != 1 || trTargets[0].trace.Action != invapi.DirectionIn || trTargets[0].trace.WarehouseID != wh2 {
		t.Fatalf("unexpected transfer in reversal targets: %+v", trTargets)
	}
}

func TestSerialTracesHaveActiveBinding(t *testing.T) {
	// 1. 仅入库且被对应反审核抵消 -> 允许改绑其他物料
	unbound := []model.InvSerialTrace{
		{Action: invapi.DirectionIn},
		{Action: serialActionReverseIn},
	}
	if serialTracesHaveActiveBinding(unbound) {
		t.Fatalf("expected fully reversed serial to be unbound")
	}

	// 2. 入库 -> 出库 -> 退货入库 -> 退货反审核：仍存在有效采购入库与销售出库记录，保持原物料绑定
	stillBound := []model.InvSerialTrace{
		{Action: invapi.DirectionIn},
		{Action: invapi.DirectionOut},
		{Action: invapi.DirectionIn},
		{Action: serialActionReverseIn},
	}
	if !serialTracesHaveActiveBinding(stillBound) {
		t.Fatalf("expected serial with active prior history to remain bound")
	}

	// 3. 入库 -> 出库 -> 出库反审核 -> 入库反审核：全部历史已冲销，解除物料绑定
	allReversed := []model.InvSerialTrace{
		{Action: invapi.DirectionIn},
		{Action: invapi.DirectionOut},
		{Action: serialActionReverseOut},
		{Action: serialActionReverseIn},
	}
	if serialTracesHaveActiveBinding(allReversed) {
		t.Fatalf("expected fully reversed lifecycle to be unbound")
	}
}
