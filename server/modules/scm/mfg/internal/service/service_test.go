package service

import (
	"context"
	"errors"
	"testing"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	msgapi "base-admin/modules/platform/api"
	invapi "base-admin/modules/scm/inv/api"
	mfgapi "base-admin/modules/scm/mfg/api"
	"base-admin/modules/scm/mfg/model"
	purapi "base-admin/modules/scm/pur/api"
	"base-admin/pkg/erpkit/billtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type stubMfgMDM struct {
	mdmapi.Service
	items    map[uuid.UUID]mdmapi.ItemInfo
	bomSum   *mdmapi.BomSummary
	exploded []mdmapi.BomExplodeLine
	activeWhs []mdmapi.WarehouseInfo
}

func (m *stubMfgMDM) GetItems(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.ItemInfo, error) {
	out := make(map[uuid.UUID]mdmapi.ItemInfo, len(ids))
	for _, id := range ids {
		if it, ok := m.items[id]; ok {
			out[id] = it
		}
	}
	return out, nil
}
func (m *stubMfgMDM) GetDefaultBom(_ context.Context, _ uuid.UUID) (*mdmapi.BomSummary, error) {
	return m.bomSum, nil
}
func (m *stubMfgMDM) GetBomSummary(_ context.Context, _ uuid.UUID) (*mdmapi.BomSummary, error) {
	return m.bomSum, nil
}
func (m *stubMfgMDM) ExplodeBom(_ context.Context, _ uuid.UUID, _ decimal.Decimal, _ mdmapi.BomExplodeOpts) ([]mdmapi.BomExplodeLine, error) {
	return m.exploded, nil
}
func (m *stubMfgMDM) ListActiveWarehouses(_ context.Context) ([]mdmapi.WarehouseInfo, error) {
	return m.activeWhs, nil
}

type stubMfgInv struct {
	invapi.Service
	avail      []invapi.AvailableSummary
	avgCosts   map[uuid.UUID]decimal.Decimal
	reserveCmd *invapi.ReserveCmd
	reserveRes *invapi.ReserveResult
}

func (i *stubMfgInv) QueryAvailable(_ context.Context, _ invapi.AvailableFilter) ([]invapi.AvailableSummary, error) {
	return i.avail, nil
}
func (i *stubMfgInv) GetAvgCost(_ context.Context, _, itemID uuid.UUID) (decimal.Decimal, error) {
	return i.avgCosts[itemID], nil
}
func (i *stubMfgInv) Reserve(_ context.Context, cmd invapi.ReserveCmd) (*invapi.ReserveResult, error) {
	i.reserveCmd = &cmd
	if i.reserveRes != nil {
		return i.reserveRes, nil
	}
	return &invapi.ReserveResult{Success: true}, nil
}

type stubMfgPur struct {
	purapi.Service
	resp *purapi.PriceCandidatesResp
}

func (p *stubMfgPur) PriceCandidates(_ context.Context, _ purapi.PriceCandidatesReq) (*purapi.PriceCandidatesResp, error) {
	return p.resp, nil
}

func TestReserveBomLinesPartialAndStrict(t *testing.T) {
	whID := uuid.New()
	rawA := uuid.New()
	rawB := uuid.New()
	bomA := uuid.New()
	bomB := uuid.New()

	invStub := &stubMfgInv{
		avail: []invapi.AvailableSummary{
			{WarehouseID: whID, ItemID: rawA, AvailableQty: decimal.NewFromInt(10)},
			{WarehouseID: whID, ItemID: rawB, AvailableQty: decimal.NewFromInt(3)},
		},
	}
	svc := New(nil, nil, invStub, nil, nil)
	head := model.MfgOrder{BillNo: "MO202612120001", PlanTrackNo: "TRK-SO001"}
	head.ID = uuid.New()
	boms := []model.MfgOrderBom{
		{ID: bomA, ChildItemID: rawA, RequiredQty: decimal.NewFromInt(10), IssueWhID: &whID},
		{ID: bomB, ChildItemID: rawB, RequiredQty: decimal.NewFromInt(10), IssueWhID: &whID},
	}

	// 1. strict 模式拒绝下达并返回结构化缺口
	_, shortages, err := svc.reserveBomLines(context.Background(), head, boms, []uuid.UUID{whID}, false)
	var shErr *invapi.ShortageError
	if !errors.As(err, &shErr) {
		t.Fatalf("expected ShortageError in strict mode, got %v", err)
	}
	if len(shortages) != 1 || !shortages[0].ShortageQty.Equal(decimal.NewFromInt(7)) {
		t.Fatalf("expected 1 shortage of 7, got %+v", shortages)
	}

	// 2. partial 模式有多少扣多少（A 扣 10，B 扣 3，缺口 7）
	reserved, shortages, err := svc.reserveBomLines(context.Background(), head, boms, []uuid.UUID{whID}, true)
	if err != nil {
		t.Fatalf("partial reserve failed: %v", err)
	}
	if !reserved[bomA].Equal(decimal.NewFromInt(10)) || !reserved[bomB].Equal(decimal.NewFromInt(3)) {
		t.Fatalf("unexpected reserved map: %+v", reserved)
	}
	if len(shortages) != 1 || !shortages[0].ShortageQty.Equal(decimal.NewFromInt(7)) {
		t.Fatalf("expected 1 shortage of 7, got %+v", shortages)
	}
	if invStub.reserveCmd == nil || len(invStub.reserveCmd.Lines) != 2 {
		t.Fatalf("expected inv.Reserve called with 2 lines")
	}
}

func TestShortageIncrementalFilterPrLinesAndLogMerge(t *testing.T) {
	orderID := uuid.New()
	bom1 := uuid.New()
	bom2 := uuid.New()
	item1 := uuid.New()
	item2 := uuid.New()
	unitID := uuid.New()

	// 1. FilterIncrementalShortageBoms 只保留 shortage_qty > pr_qty 的净增量缺口
	boms := []model.MfgOrderBom{
		{ID: bom1, OrderID: orderID, ChildItemID: item1, UnitID: unitID, RequiredQty: decimal.NewFromInt(10), ShortageQty: decimal.NewFromInt(10), PrQty: decimal.NewFromInt(10)},
		{ID: bom2, OrderID: orderID, ChildItemID: item2, UnitID: unitID, RequiredQty: decimal.NewFromInt(20), ShortageQty: decimal.NewFromInt(20), PrQty: decimal.Zero},
	}
	inc := FilterIncrementalShortageBoms(boms)
	if len(inc) != 1 || inc[0].Bom.ID != bom2 {
		t.Fatalf("expected only bom2 as incremental shortage, got %+v", inc)
	}

	// 2. BuildShortagePrLines 必须使用 TraceOnly=true 与各自 BOM 行 ID，避免超出计划产量被 bill_link 拦截
	head := model.MfgOrder{BillNo: "MO202612130001", PlanQty: decimal.NewFromInt(10)}
	head.ID = orderID
	deltas := map[uuid.UUID]decimal.Decimal{
		bom2: decimal.NewFromInt(20),
	}
	prLines := BuildShortagePrLines(head, inc, deltas, time.Now(), nil)
	if len(prLines) != 1 {
		t.Fatalf("expected 1 pr line, got %d", len(prLines))
	}
	if !prLines[0].TraceOnly {
		t.Fatalf("expected TraceOnly=true on mfg_shortage_to_pr link")
	}
	if prLines[0].SrcType != billtype.MfgOrder || prLines[0].SrcID != orderID || prLines[0].SrcLineID != bom2 {
		t.Fatalf("unexpected source link on pr line: %+v", prLines[0])
	}

	// 3. BuildMergedShortageLog 原地合并先前未触发 PR（pr_qty=0）记录，不翻倍预估金额且保留当时可用量
	pr1ID := uuid.New()
	existingZero := model.MfgShortageLog{
		ID:               uuid.New(),
		OrderID:          orderID,
		OrderBomID:       bom2,
		OrderBillNo:      head.BillNo,
		ItemID:           item2,
		RequiredQty:      decimal.NewFromInt(20),
		AvailableQty:     decimal.NewFromInt(5),
		ShortageQty:      decimal.NewFromInt(20),
		PrQty:            decimal.Zero,
		ActionTaken:      "draft_pr",
		EstAmount:        decimal.NewFromInt(720),
		EstAmountWithTax: decimal.NewFromFloat(813.6),
		Remark:           "自动触发补采失败: err",
	}
	merged1 := BuildMergedShortageLog(
		&existingZero, head, inc[0], decimal.NewFromInt(20),
		"draft_pr", &pr1ID, "PR202612130001",
		decimal.NewFromInt(720), decimal.NewFromFloat(813.6),
	)
	if !merged1.PrQty.Equal(decimal.NewFromInt(20)) || merged1.PrBillNo != "PR202612130001" {
		t.Fatalf("unexpected merged pr qty/billNo: %+v", merged1)
	}
	if !merged1.EstAmount.Equal(decimal.NewFromInt(720)) || !merged1.AvailableQty.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("expected EstAmount=720 (not doubled) and AvailableQty=5 preserved, got amt=%s avail=%s", merged1.EstAmount, merged1.AvailableQty)
	}
	if merged1.Remark != "" {
		t.Fatalf("expected old failure remark cleared, got %q", merged1.Remark)
	}

	// 4. 增量二次补采时（existing.PrQty > 0）累加 PrQty、金额并拼接 PrBillNo
	pr2ID := uuid.New()
	inc2 := shortageCalcItem{
		Bom: model.MfgOrderBom{
			ID:          bom2,
			OrderID:     orderID,
			ChildItemID: item2,
			UnitID:      unitID,
			RequiredQty: decimal.NewFromInt(25),
			PrQty:       decimal.NewFromInt(20),
		},
		ShortageQty: decimal.NewFromInt(25),
		FromTrigger: true,
	}
	merged2 := BuildMergedShortageLog(
		&merged1, head, inc2, decimal.NewFromInt(5),
		"draft_pr", &pr2ID, "PR202612130002",
		decimal.NewFromInt(180), decimal.NewFromFloat(203.4),
	)
	if !merged2.PrQty.Equal(decimal.NewFromInt(25)) || merged2.PrBillNo != "PR202612130001,PR202612130002" {
		t.Fatalf("unexpected incremental merge: qty=%s pr=%s", merged2.PrQty, merged2.PrBillNo)
	}
	if !merged2.EstAmount.Equal(decimal.NewFromInt(900)) {
		t.Fatalf("expected accumulated EstAmount=900, got %s", merged2.EstAmount)
	}
}

func TestReserveBomLinesSyncsExtraReserveShortages(t *testing.T) {
	whID := uuid.New()
	rawA := uuid.New()
	rawB := uuid.New()
	bomA := uuid.New()
	bomB := uuid.New()

	invStub := &stubMfgInv{
		avail: []invapi.AvailableSummary{
			{WarehouseID: whID, ItemID: rawA, AvailableQty: decimal.NewFromInt(10)},
			{WarehouseID: whID, ItemID: rawB, AvailableQty: decimal.NewFromInt(6)},
		},
		reserveRes: &invapi.ReserveResult{
			Success: false,
			Shortages: []invapi.Shortage{
				{BillLineID: bomA, WarehouseID: whID, ItemID: rawA, RequiredQty: decimal.NewFromInt(10), AvailableQty: decimal.Zero, ShortageQty: decimal.NewFromInt(10)},
				{BillLineID: bomB, WarehouseID: whID, ItemID: rawB, RequiredQty: decimal.NewFromInt(6), AvailableQty: decimal.NewFromInt(2), ShortageQty: decimal.NewFromInt(4)},
			},
		},
	}
	svc := New(nil, nil, invStub, nil, nil)
	head := model.MfgOrder{BillNo: "MO202612130099"}
	head.ID = uuid.New()
	boms := []model.MfgOrderBom{
		{ID: bomA, ChildItemID: rawA, RequiredQty: decimal.NewFromInt(10), IssueWhID: &whID},
		{ID: bomB, ChildItemID: rawB, RequiredQty: decimal.NewFromInt(10), IssueWhID: &whID},
	}

	reserved, shortages, err := svc.reserveBomLines(context.Background(), head, boms, []uuid.UUID{whID}, true)
	if err != nil {
		t.Fatalf("partial reserve failed: %v", err)
	}
	if !reserved[bomA].IsZero() || !reserved[bomB].Equal(decimal.NewFromInt(2)) {
		t.Fatalf("expected reserved bomA=0 bomB=2, got %+v", reserved)
	}
	if len(shortages) != 2 {
		t.Fatalf("expected 2 shortage items synced from inv.Reserve, got %d (%+v)", len(shortages), shortages)
	}
	shortByBom := make(map[uuid.UUID]decimal.Decimal, len(shortages))
	for _, s := range shortages {
		shortByBom[s.Bom.ID] = s.ShortageQty
	}
	if !shortByBom[bomA].Equal(decimal.NewFromInt(10)) || !shortByBom[bomB].Equal(decimal.NewFromInt(8)) {
		t.Fatalf("expected shortages bomA=10 bomB=8, got %+v", shortByBom)
	}
}

func TestBuildPickLinesMultiBatchSplit(t *testing.T) {
	svc := New(nil, nil, nil, nil, nil)
	order := model.MfgOrder{}
	order.ID = uuid.New()
	bomID := uuid.New()
	itemID := uuid.New()
	unitID := uuid.New()
	whID := uuid.New()
	bomByID := map[uuid.UUID]model.MfgOrderBom{
		bomID: {
			ID:          bomID,
			OrderID:     order.ID,
			ChildItemID: itemID,
			UnitID:      unitID,
			RequiredQty: decimal.NewFromInt(10),
		},
	}

	// 1. 拆成两批（6 + 4 = 10）不应触发超领
	lines, total, isOver, pickType, err := svc.buildPickLines(context.Background(), order, SavePickReq{
		OrderID: order.ID,
		Items: []PickItemReq{
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(6), WarehouseID: whID, BatchNo: "B1"},
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(4), WarehouseID: whID, BatchNo: "B2"},
		},
	}, bomByID, true)
	if err != nil {
		t.Fatalf("split pick failed: %v", err)
	}
	if isOver || pickType != model.PickTypeKit || !total.Equal(decimal.NewFromInt(10)) || len(lines) != 2 {
		t.Fatalf("unexpected split result: isOver=%v type=%s total=%s len=%d", isOver, pickType, total, len(lines))
	}

	// 2. 拆批总量超领（6 + 7 = 13 > 10）正确累加计算第二行超领 3
	lines2, total2, isOver2, pickType2, err := svc.buildPickLines(context.Background(), order, SavePickReq{
		OrderID:    order.ID,
		OverReason: "余料不足补领",
		Items: []PickItemReq{
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(6), WarehouseID: whID, BatchNo: "B1"},
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(7), WarehouseID: whID, BatchNo: "B2"},
		},
	}, bomByID, true)
	if err != nil {
		t.Fatalf("split over-pick failed: %v", err)
	}
	if !isOver2 || pickType2 != model.PickTypeOver || !total2.Equal(decimal.NewFromInt(13)) {
		t.Fatalf("expected over pick 13, got isOver=%v type=%s total=%s", isOver2, pickType2, total2)
	}
	if !lines2[0].OverQty.IsZero() || !lines2[1].OverQty.Equal(decimal.NewFromInt(3)) {
		t.Fatalf("expected line overQty 0 and 3, got %s and %s", lines2[0].OverQty, lines2[1].OverQty)
	}
}

func TestBuildReturnAndReceiptLines(t *testing.T) {
	svc := New(nil, nil, nil, nil, nil)
	order := model.MfgOrder{ItemID: uuid.New(), UnitID: uuid.New()}
	order.ID = uuid.New()
	bomID := uuid.New()
	itemID := uuid.New()
	unitID := uuid.New()
	whID := uuid.New()
	bomByID := map[uuid.UUID]model.MfgOrderBom{
		bomID: {
			ID:          bomID,
			OrderID:     order.ID,
			ChildItemID: itemID,
			UnitID:      unitID,
			IssuedQty:   decimal.NewFromInt(10),
			ReturnedQty: decimal.NewFromInt(2),
		},
	}

	// 1. 退料拆两批（5 + 3 = 8 <= 可退 8）应通过
	retLines, retTotal, err := svc.buildReturnLines(context.Background(), order, SaveReturnReq{
		OrderID: order.ID,
		Items: []ReturnItemReq{
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(5), WarehouseID: whID, BatchNo: "B1"},
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(3), WarehouseID: whID, BatchNo: "B2"},
		},
	}, bomByID)
	if err != nil || len(retLines) != 2 || !retTotal.Equal(decimal.NewFromInt(8)) {
		t.Fatalf("expected split return 8, got len=%d total=%s err=%v", len(retLines), retTotal, err)
	}

	// 2. 退料累计超过可退（5 + 4 = 9 > 8）应拒绝
	if _, _, err := svc.buildReturnLines(context.Background(), order, SaveReturnReq{
		OrderID: order.ID,
		Items: []ReturnItemReq{
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(5), WarehouseID: whID, BatchNo: "B1"},
			{OrderBomID: &bomID, ItemID: itemID, UnitID: unitID, Qty: decimal.NewFromInt(4), WarehouseID: whID, BatchNo: "B2"},
		},
	}, bomByID); err == nil {
		t.Fatal("expected error when split return exceeds returnable qty")
	}

	// 3. 入库拆两行汇总合格量与不良量
	recLines, good, scrap, err := svc.buildReceiptLines(context.Background(), order, SaveReceiptReq{
		OrderID: order.ID,
		Items: []ReceiptItemReq{
			{GoodQty: decimal.NewFromInt(6), ScrapQty: decimal.Zero, WarehouseID: whID, BatchNo: "FG-B1"},
			{GoodQty: decimal.NewFromInt(3), ScrapQty: decimal.NewFromInt(1), WarehouseID: whID, BatchNo: "FG-B2"},
		},
	})
	if err != nil || len(recLines) != 2 || !good.Equal(decimal.NewFromInt(9)) || !scrap.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("unexpected receipt build: len=%d good=%s scrap=%s err=%v", len(recLines), good, scrap, err)
	}
}

func TestBuildOrderDraftSourceLinkShortageSubMOIsTraceOnly(t *testing.T) {
	parentMO := uuid.New()
	bomLine := uuid.New()
	subMO := uuid.New()

	// 1. 缺料自制补产（mfg_order -> mfg_order）必须 TraceOnly=true，即使调用方未显式传入也不得计入父工单完工量
	linkIn, ok := BuildOrderDraftSourceLink(mfgapi.CreateOrderDraftReq{
		PlanQty:   decimal.NewFromInt(40),
		SrcType:   billtype.MfgOrder,
		SrcID:     &parentMO,
		SrcLineID: &bomLine,
		RuleCode:  "mfg_shortage_to_mo",
	}, subMO)
	if !ok {
		t.Fatal("expected source link to be built")
	}
	if !linkIn.TraceOnly {
		t.Fatal("expected mfg_shortage_to_mo link to have TraceOnly=true")
	}
	if linkIn.SrcID != parentMO || linkIn.SrcLineID != bomLine || linkIn.TgtLineID != subMO {
		t.Fatalf("unexpected link ids: %+v", linkIn)
	}

	// 2. 其他上游单据（如 sal_order -> mfg_order）默认保持 count_qty=true（TraceOnly=false）
	salID := uuid.New()
	salLink, ok := BuildOrderDraftSourceLink(mfgapi.CreateOrderDraftReq{
		PlanQty:  decimal.NewFromInt(10),
		SrcType:  billtype.SalOrder,
		SrcID:    &salID,
		RuleCode: "sal_to_mfg",
	}, subMO)
	if !ok || salLink.TraceOnly || salLink.RuleCode != "sal_to_mfg" {
		t.Fatalf("unexpected sal order link: ok=%v link=%+v", ok, salLink)
	}
}

func TestMoSourceProviderWritebackIsNoOp(t *testing.T) {
	prov := &moSourceProvider{}
	// 传入无 DB 的 context，确保 Writeback 不会读取或覆盖 mfg_order.completed_qty / exec_status
	err := prov.Writeback(context.Background(), []billapi.WritebackItem{{
		SrcID:       uuid.New(),
		SrcLineID:   uuid.New(),
		LinkedQty:   decimal.NewFromInt(40),
		ExecutedQty: decimal.NewFromInt(40),
	}})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestCalcOrderRemainPickMap(t *testing.T) {
	ordA := uuid.New()
	ordB := uuid.New()
	bom1 := uuid.New()
	bom2 := uuid.New()
	bom3 := uuid.New()

	boms := []model.MfgOrderBom{
		// bom1: 需求 10，已领 0，未审草稿领料 10 -> 0
		{ID: bom1, OrderID: ordA, RequiredQty: decimal.NewFromInt(10)},
		// bom2: 单据变更需求增加至 15，已领 10，未审草稿 2 -> 3
		{ID: bom2, OrderID: ordA, RequiredQty: decimal.NewFromInt(15), IssuedQty: decimal.NewFromInt(10)},
		// bom3: 退料 4 后可继续领 4
		{ID: bom3, OrderID: ordB, RequiredQty: decimal.NewFromInt(8), IssuedQty: decimal.NewFromInt(8), ReturnedQty: decimal.NewFromInt(4)},
	}
	unapproved := map[uuid.UUID]decimal.Decimal{
		bom1: decimal.NewFromInt(10),
		bom2: decimal.NewFromInt(2),
	}
	got := calcOrderRemainPickMap(boms, unapproved)
	if !got[ordA].Equal(decimal.NewFromInt(3)) {
		t.Fatalf("expected ordA remainPick=3, got %s", got[ordA])
	}
	if !got[ordB].Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected ordB remainPick=4, got %s", got[ordB])
	}
}

func TestCalcShortageLogSync(t *testing.T) {
	pr1 := uuid.New()
	pr2 := uuid.New()

	// 1. 删除或作废全部补料单后，同步清零 prId/prBillNo/prQty 并退回 notify
	id, no, _, act, qty := calcShortageLogSync(nil, decimal.Zero)
	if id != nil || no != "" || act != "notify" || !qty.IsZero() {
		t.Fatalf("expected cleared shortage sync, got id=%v no=%q act=%s qty=%s", id, no, act, qty)
	}

	// 2. 删除其中一个补料单但仍有另一活跃补料单时，保留剩余活跃补料单
	docs := []BomRelatedDoc{
		{DocType: billtype.PurRequisition, DocID: pr1, BillNo: "PR-001", DocStatus: "draft", Qty: decimal.NewFromInt(5), Active: true},
		{DocType: billtype.PurRequisition, DocID: pr2, BillNo: "PR-002", DocStatus: "closed", Qty: decimal.NewFromInt(3), Active: false},
	}
	id2, no2, _, act2, qty2 := calcShortageLogSync(docs, decimal.NewFromInt(5))
	if id2 == nil || *id2 != pr1 || no2 != "PR-001" || act2 != "draft_pr" || !qty2.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("unexpected active shortage sync: id=%v no=%q act=%s qty=%s", id2, no2, act2, qty2)
	}
}

func TestCalcOrderStockLinesStockReadiness(t *testing.T) {
	whID := uuid.New()
	itemA := uuid.New()
	itemB := uuid.New()
	orderID := uuid.New()
	bomA := uuid.New()
	bomB := uuid.New()

	invStub := &stubMfgInv{avail: []invapi.AvailableSummary{
		{WarehouseID: whID, ItemID: itemA, AvailableQty: decimal.NewFromInt(4)},
		{WarehouseID: whID, ItemID: itemB, AvailableQty: decimal.NewFromInt(10)},
	}}
	svc := New(nil, nil, invStub, nil, nil)
	order := model.MfgOrder{TargetWhID: &whID}
	order.ID = orderID
	rows := []model.MfgOrder{order}
	bomsByOrder := map[uuid.UUID][]model.MfgOrderBom{
		orderID: {
			// 草稿行：需求 10，可用 4 -> 缺料 6（前台按 需求 − 可用 − 已预扣 计算）
			{ID: bomA, OrderID: orderID, ChildItemID: itemA, RequiredQty: decimal.NewFromInt(10), IssueWhID: &whID},
			// 已领 2 + 已退 1：剩余需求 9，可用 10 -> 齐备
			{ID: bomB, OrderID: orderID, ChildItemID: itemB, RequiredQty: decimal.NewFromInt(10), IssuedQty: decimal.NewFromInt(2), ReturnedQty: decimal.NewFromInt(1), IssueWhID: &whID},
		},
	}
	got := svc.calcOrderStockLines(context.Background(), rows, bomsByOrder)
	lines := got[orderID]
	if len(lines) != 2 {
		t.Fatalf("expected 2 stock lines, got %d", len(lines))
	}
	if !lines[0].NeedQty.Equal(decimal.NewFromInt(10)) || !lines[0].AvailableQty.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("unexpected draft stock line: %+v", lines[0])
	}
	if !lines[1].NeedQty.Equal(decimal.NewFromInt(9)) || !lines[1].AvailableQty.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("unexpected issued stock line: %+v", lines[1])
	}
}

type stubMsgSender struct {
	reqs []msgapi.SendReq
}

func (s *stubMsgSender) Send(_ context.Context, req msgapi.SendReq) error {
	s.reqs = append(s.reqs, req)
	return nil
}

func TestSendShortageNotifySkipsInbox(t *testing.T) {
	sender := &stubMsgSender{}
	svc := New(nil, nil, nil, nil, sender)
	ownerID := uuid.New()
	orderID := uuid.New()
	head := model.MfgOrder{
		BillNo:  "MO202612240001",
		OwnerID: &ownerID,
	}
	head.ID = orderID

	svc.sendShortageNotify(context.Background(), &shortageNotifyInfo{
		Head:         head,
		ItemCount:    2,
		TotalEstExcl: decimal.NewFromInt(100),
		TotalEstIncl: decimal.NewFromInt(113),
	})

	if len(sender.reqs) != 1 {
		t.Fatalf("expected 1 send request, got %d", len(sender.reqs))
	}
	req := sender.reqs[0]
	if !req.SkipInbox {
		t.Fatalf("expected SkipInbox=true for shortage alert")
	}
	if req.Category != msgapi.CategoryShortage || req.Level != msgapi.LevelWarn {
		t.Fatalf("unexpected category/level: %s/%s", req.Category, req.Level)
	}
	if len(req.UserIDs) != 1 || req.UserIDs[0] != ownerID {
		t.Fatalf("unexpected userIDs: %+v", req.UserIDs)
	}
	if len(req.PermCodes) != 3 {
		t.Fatalf("expected 3 perm codes, got %+v", req.PermCodes)
	}
}
