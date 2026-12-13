package service

import (
	"testing"
	"time"

	"base-admin/modules/pur/model"
	purapi "base-admin/modules/pur/api"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal {
	return decimal.RequireFromString(s)
}

func TestCalcCompositeScore(t *testing.T) {
	// 默认权重 60/20/20：最低价 100、最短交期 5 天、信誉 90 => 100*0.6 + 100*0.2 + 90*0.2 = 98.00
	s1 := CalcCompositeScore(d("100"), d("100"), 5, 5, d("90"), decimal.Zero, decimal.Zero, decimal.Zero)
	if !s1.Equal(d("98")) {
		t.Fatalf("expected 98, got %s", s1)
	}

	// 价格 125 (min=100 => 80分), 交期 10天 (min=5 => 50分), 信誉 100 => 80*0.6 + 50*0.2 + 100*0.2 = 48 + 10 + 20 = 78.00
	s2 := CalcCompositeScore(d("125"), d("100"), 10, 5, d("100"), d("60"), d("20"), d("20"))
	if !s2.Equal(d("78")) {
		t.Fatalf("expected 78, got %s", s2)
	}

	// 自定义权重：只看价格 100/0/0
	s3 := CalcCompositeScore(d("200"), d("100"), 20, 2, d("10"), d("100"), decimal.Zero, decimal.Zero)
	if !s3.Equal(d("50")) {
		t.Fatalf("expected 50, got %s", s3)
	}
}

func TestPriceCandidatesAggregation(t *testing.T) {
	item1 := uuid.New()
	item2 := uuid.New()
	supA := uuid.New()
	supB := uuid.New()

	inputs := []candidateItemInput{
		{
			ItemID:      item1,
			ItemCode:    "MAT-001",
			ItemName:    "冷轧钢板",
			Qty:         d("10"),
			RefPurPrice: d("105"),
			RefTaxRate:  d("13"),
			Candidates: []rawCandidate{
				// A: 价格最低 (100 未税)，但交期长 (20天) 信誉低 (50)
				// priceScore=100, leadScore=2/20*100=10, credit=50 => 60 + 2 + 10 = 72
				{
					SupplierID:   supA,
					SupplierCode: "SUP-A",
					SupplierName: "低价慢交供应商",
					Grade:        "C",
					CreditScore:  d("50"),
					PriceSource:  purapi.PriceSourcePriceList,
					TaxIncluded:  false,
					InputPrice:   d("100"),
					TaxRate:      d("13"),
					LeadTimeDays: 20,
					CurrencyCode: "CNY",
				},
				// B: 价格略高 (110 未税)，但交期极快 (2天) 信誉高 (95)
				// priceScore=100/110*100=90.909, leadScore=100, credit=95 => 54.545 + 20 + 19 = 93.55
				{
					SupplierID:   supB,
					SupplierCode: "SUP-B",
					SupplierName: "优质快交供应商",
					Grade:        "A",
					CreditScore:  d("95"),
					PriceSource:  purapi.PriceSourceQuote,
					TaxIncluded:  false,
					InputPrice:   d("110"),
					TaxRate:      d("13"),
					LeadTimeDays: 2,
					CurrencyCode: "CNY",
				},
			},
		},
		{
			ItemID:      item2,
			ItemCode:    "MAT-002",
			ItemName:    "不锈钢螺栓",
			Qty:         d("100"),
			RefPurPrice: d("2"),
			RefTaxRate:  d("13"),
			Candidates: []rawCandidate{
				{
					SupplierID:   supB,
					SupplierCode: "SUP-B",
					SupplierName: "优质快交供应商",
					Grade:        "A",
					CreditScore:  d("95"),
					PriceSource:  purapi.PriceSourcePriceList,
					TaxIncluded:  false,
					InputPrice:   d("1.8"),
					TaxRate:      d("13"),
					LeadTimeDays: 3,
					CurrencyCode: "CNY",
				},
			},
		},
	}

	resp := AggregatePriceCandidates(inputs, d("60"), d("20"), d("20"))
	if len(resp.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(resp.Items))
	}

	// 物料 1：A 是最低价，B 是综合推荐
	it1 := resp.Items[0]
	if it1.LowestIdx != 0 || !it1.Candidates[0].IsLowest {
		t.Fatalf("expected item1 lowest idx=0, got %d", it1.LowestIdx)
	}
	if it1.RecommendIdx != 1 || !it1.Candidates[1].IsRecommended {
		t.Fatalf("expected item1 recommend idx=1, got %d", it1.RecommendIdx)
	}

	// 最低价方案汇总：item1(10*100=1000, tax=130, total=1130) + item2(100*1.8=180, tax=23.40, total=203.40)
	// => 未税 1180.00，税额 153.40，含税 1333.40
	if !resp.LowestPlan.Amount.Equal(d("1180")) || !resp.LowestPlan.TaxAmount.Equal(d("153.4")) || !resp.LowestPlan.AmountWithTax.Equal(d("1333.4")) {
		t.Fatalf("unexpected lowest plan: amt=%s tax=%s total=%s", resp.LowestPlan.Amount, resp.LowestPlan.TaxAmount, resp.LowestPlan.AmountWithTax)
	}
	if resp.LowestPlan.CoveredLines != 2 {
		t.Fatalf("expected lowest covered=2, got %d", resp.LowestPlan.CoveredLines)
	}

	// 推荐方案汇总：item1(10*110=1100, tax=143, total=1243) + item2(180, tax=23.40, total=203.40)
	// => 未税 1280.00，税额 166.40，含税 1446.40
	if !resp.RecommendedPlan.Amount.Equal(d("1280")) || !resp.RecommendedPlan.TaxAmount.Equal(d("166.4")) || !resp.RecommendedPlan.AmountWithTax.Equal(d("1446.4")) {
		t.Fatalf("unexpected recommended plan: amt=%s tax=%s total=%s", resp.RecommendedPlan.Amount, resp.RecommendedPlan.TaxAmount, resp.RecommendedPlan.AmountWithTax)
	}

	// 参考价方案汇总：item1(10*105=1050, tax=136.50, total=1186.50) + item2(100*2=200, tax=26.00, total=226.00)
	// => 未税 1250.00，税额 162.50，含税 1412.50
	if !resp.ReferenceAvgPlan.Amount.Equal(d("1250")) || !resp.ReferenceAvgPlan.TaxAmount.Equal(d("162.5")) || !resp.ReferenceAvgPlan.AmountWithTax.Equal(d("1412.5")) {
		t.Fatalf("unexpected reference plan: amt=%s tax=%s total=%s", resp.ReferenceAvgPlan.Amount, resp.ReferenceAvgPlan.TaxAmount, resp.ReferenceAvgPlan.AmountWithTax)
	}
}

func TestEvaluateCompareMatrix(t *testing.T) {
	rfqID := uuid.New()
	rfqItemID := uuid.New()
	itemID := uuid.New()
	unitID := uuid.New()
	supA, supB, supC := uuid.New(), uuid.New(), uuid.New()
	qA, qB, qC := uuid.New(), uuid.New(), uuid.New()

	suppliers := []CompareMatrixSupplier{
		{SupplierID: supA, SupplierCode: "A", SupplierName: "供应商A", Grade: "B", CreditScore: d("70"), QuoteID: qA, QuoteBillNo: "QT-A"},
		{SupplierID: supB, SupplierCode: "B", SupplierName: "供应商B", Grade: "A", CreditScore: d("95"), QuoteID: qB, QuoteBillNo: "QT-B"},
		{SupplierID: supC, SupplierCode: "C", SupplierName: "供应商C", Grade: "C", CreditScore: d("60"), QuoteID: qC, QuoteBillNo: "QT-C"},
	}
	rows := []matrixRowInput{
		{RfqItemID: rfqItemID, LineNo: 1, ItemID: itemID, ItemCode: "M01", ItemName: "电机", UnitID: unitID, UnitName: "台", DemandQty: d("10"), RefPurPrice: d("520")},
	}
	cells := []matrixQuoteCellInput{
		// A: 最低未税价 480，但 13% 税 => 含税 542.40，交期 15 天
		{RfqItemID: rfqItemID, ItemID: itemID, SupplierID: supA, QuoteID: qA, QuoteItemID: uuid.New(), Price: d("480"), TaxRate: d("13"), PriceWithTax: d("542.4"), Amount: d("4800"), TaxAmount: d("624"), AmountWithTax: d("5424"), LeadTimeDays: 15},
		// B: 未税 500，6% 税 => 最低含税价 530.00，最短交期 3 天，信誉 95 => 综合推荐
		{RfqItemID: rfqItemID, ItemID: itemID, SupplierID: supB, QuoteID: qB, QuoteItemID: uuid.New(), Price: d("500"), TaxRate: d("6"), PriceWithTax: d("530"), Amount: d("5000"), TaxAmount: d("300"), AmountWithTax: d("5300"), LeadTimeDays: 3},
		// C 未报价
	}

	mat := EvaluateCompareMatrix(rfqID, "RFQ-001", "电机询价", suppliers, rows, cells, d("60"), d("20"), d("20"))
	if len(mat.Rows) != 1 || len(mat.Rows[0].Cells) != 3 {
		t.Fatalf("unexpected matrix shape")
	}
	row := mat.Rows[0]
	if !row.LowestPrice.Equal(d("480")) {
		t.Fatalf("expected lowestPrice 480, got %s", row.LowestPrice)
	}
	if !row.LowestPriceWithTax.Equal(d("530")) {
		t.Fatalf("expected lowestPriceWithTax 530, got %s", row.LowestPriceWithTax)
	}
	if row.ShortestLeadDays != 3 {
		t.Fatalf("expected shortestLeadDays 3, got %d", row.ShortestLeadDays)
	}
	if row.RecommendedSupplierID == nil || *row.RecommendedSupplierID != supB {
		t.Fatalf("expected recommended supplier B, got %v", row.RecommendedSupplierID)
	}
	if !row.Cells[0].IsLowestPrice || row.Cells[0].IsLowestPriceWithTax {
		t.Fatalf("cell A flags mismatch: %+v", row.Cells[0])
	}
	if !row.Cells[1].IsLowestPriceWithTax || !row.Cells[1].IsShortestLead || !row.Cells[1].IsRecommended {
		t.Fatalf("cell B flags mismatch: %+v", row.Cells[1])
	}
	if row.Cells[2].Present {
		t.Fatalf("expected cell C not present")
	}
}

func TestValidateCompareAwards(t *testing.T) {
	rfqItem1 := uuid.New()
	demandMap := map[uuid.UUID]decimal.Decimal{
		rfqItem1: d("1000"),
	}

	// 拆单中标 600 + 400 = 1000 <= 1000 -> 通过
	err := ValidateCompareAwards(demandMap, []CompareAwardCheck{
		{RfqItemID: rfqItem1, AwardQty: d("600"), IsLowest: true},
		{RfqItemID: rfqItem1, AwardQty: d("400"), IsLowest: true},
	})
	if err != nil {
		t.Fatalf("expected split awards within demand to pass, got %v", err)
	}

	// 拆单超量 600 + 401 = 1001 > 1000 -> 失败
	err = ValidateCompareAwards(demandMap, []CompareAwardCheck{
		{RfqItemID: rfqItem1, AwardQty: d("600"), IsLowest: true},
		{RfqItemID: rfqItem1, AwardQty: d("401"), IsLowest: true},
	})
	if err == nil {
		t.Fatalf("expected over-allocated split awards to fail")
	}

	// 数量为 0 -> 失败
	if err := ValidateCompareAwards(demandMap, []CompareAwardCheck{{RfqItemID: rfqItem1, AwardQty: decimal.Zero}}); err == nil {
		t.Fatalf("expected zero award qty to fail")
	}

	// 未知询价行 -> 失败
	if err := ValidateCompareAwards(demandMap, []CompareAwardCheck{{RfqItemID: uuid.New(), AwardQty: d("10")}}); err == nil {
		t.Fatalf("expected unknown rfqItemId to fail")
	}
}

func TestValidateNonLowestAwards(t *testing.T) {
	rfqItem1 := uuid.New()

	// 全最低价中标：无需理由与特批权限
	hasNon, err := ValidateNonLowestAwards([]CompareAwardCheck{
		{RfqItemID: rfqItem1, AwardQty: d("100"), IsLowest: true},
	}, "", false)
	if err != nil || hasNon {
		t.Fatalf("expected lowest award to pass without override, got hasNon=%v err=%v", hasNon, err)
	}

	// 非最低价但无理由 -> 失败
	hasNon, err = ValidateNonLowestAwards([]CompareAwardCheck{
		{RfqItemID: rfqItem1, AwardQty: d("100"), IsLowest: false, NonLowestReason: ""},
	}, "", true)
	if !hasNon || err == nil {
		t.Fatalf("expected missing reason to fail")
	}

	// 非最低价有理由但无 pur:compare:override_lowest 权限 -> 失败
	hasNon, err = ValidateNonLowestAwards([]CompareAwardCheck{
		{RfqItemID: rfqItem1, AwardQty: d("100"), IsLowest: false, NonLowestReason: "交期更短"},
	}, "", false)
	if !hasNon || err == nil {
		t.Fatalf("expected missing override_lowest permission to fail")
	}

	// 非最低价有理由且有权限 -> 通过
	hasNon, err = ValidateNonLowestAwards([]CompareAwardCheck{
		{RfqItemID: rfqItem1, AwardQty: d("100"), IsLowest: false, NonLowestReason: "交期更短且品质稳定"},
	}, "", true)
	if !hasNon || err != nil {
		t.Fatalf("expected non-lowest with reason and perm to pass, got err=%v", err)
	}
}

func TestPurPriceMasking(t *testing.T) {
	resp := &purapi.PriceCandidatesResp{
		Items: []purapi.ItemPriceCandidates{
			{
				ItemID:       uuid.New(),
				RefPurPrice:  decPtr(d("100")),
				RefAmount:    decPtr(d("1000")),
				RefAmountTax: decPtr(d("1130")),
				Candidates: []purapi.SupplierPriceCandidate{
					{
						SupplierID:    uuid.New(),
						Price:         decPtr(d("95")),
						PriceWithTax:  decPtr(d("107.35")),
						Amount:        decPtr(d("950")),
						TaxAmount:     decPtr(d("123.5")),
						AmountWithTax: decPtr(d("1073.5")),
					},
				},
			},
		},
		LowestPlan: purapi.CostPlanTotals{
			Amount:        decPtr(d("950")),
			TaxAmount:     decPtr(d("123.5")),
			AmountWithTax: decPtr(d("1073.5")),
		},
	}

	// 无 erp:field:pur_price 权限时，全部价格与金额字段必须脱敏为 nil
	mask.ApplyWithChecker(resp, func(code string) bool { return false }, false, mask.S3)
	if resp.Items[0].RefPurPrice != nil || resp.Items[0].Candidates[0].Price != nil || resp.Items[0].Candidates[0].AmountWithTax != nil || resp.LowestPlan.AmountWithTax != nil {
		t.Fatalf("expected pur price fields to be masked when lacking erp:field:pur_price")
	}

	// 有 erp:field:pur_price 权限且非 MCP 时保留价格
	mat := &CompareMatrixResp{
		Rows: []CompareMatrixRow{
			{
				LowestPrice:        decPtr(d("480")),
				LowestPriceWithTax: decPtr(d("542.4")),
				Cells: []CompareMatrixCell{
					{Present: true, Price: decPtr(d("480")), PriceWithTax: decPtr(d("542.4")), AmountWithTax: decPtr(d("5424"))},
				},
			},
		},
	}
	mask.ApplyWithChecker(mat, func(code string) bool { return code == mask.PermPurPrice }, false, mask.S3)
	if mat.Rows[0].LowestPrice == nil || !mat.Rows[0].LowestPrice.Equal(d("480")) {
		t.Fatalf("expected matrix price preserved when user has erp:field:pur_price")
	}

	// MCP S1 模式即使有字段权限，S2 商业机密价格字段也必须脱敏
	mask.ApplyWithChecker(mat, func(code string) bool { return code == mask.PermPurPrice }, true, mask.S1)
	if mat.Rows[0].LowestPrice != nil || mat.Rows[0].Cells[0].Price != nil {
		t.Fatalf("expected matrix S2 price masked under MCP S1 policy")
	}
}

func TestComputeRFQViewStats(t *testing.T) {
	now := time.Date(2026, 12, 13, 14, 35, 0, 0, time.UTC)
	rfqSent := model.PurRFQ{
		BaseModel: pgdb.BaseModel{ID: uuid.New(), UpdatedAt: now},
		BillNo:    "RFQ202612130001",
		RfqStatus: model.RFQStatusSent,
	}

	// 场景1：1条物料、3家候选供应商、3份草稿报价（尚未确认生效）
	vDraft := computeRFQViewStats(rfqSent, 1, 3, 0, nil, 3, 0)
	if vDraft.ItemCount != 1 || vDraft.SupplierCount != 3 || vDraft.QuotedCount != 3 || vDraft.ConfirmedQuoteCount != 0 {
		t.Fatalf("unexpected draft stats: %+v", vDraft)
	}
	if vDraft.SentAt == nil || !vDraft.SentAt.Equal(now) {
		t.Fatalf("expected SentAt fallback to UpdatedAt for sent RFQ, got %v", vDraft.SentAt)
	}

	// 场景2：3份报价全部确认生效且有 invited_at
	invited := now.Add(-10 * time.Minute)
	vConf := computeRFQViewStats(rfqSent, 2, 3, 3, &invited, 3, 3)
	if vConf.QuotedCount != 3 || vConf.ConfirmedQuoteCount != 3 {
		t.Fatalf("unexpected confirmed stats: %+v", vConf)
	}
	if vConf.SentAt == nil || !vConf.SentAt.Equal(invited) {
		t.Fatalf("expected SentAt=invited, got %v", vConf.SentAt)
	}

	// 场景3：草稿态询价单不应有 SentAt
	rfqDraft := model.PurRFQ{
		BaseModel: pgdb.BaseModel{ID: uuid.New(), UpdatedAt: now},
		RfqStatus: model.RFQStatusDraft,
	}
	vDraftRFQ := computeRFQViewStats(rfqDraft, 1, 3, 0, nil, 0, 0)
	if vDraftRFQ.SentAt != nil {
		t.Fatalf("expected nil SentAt for draft RFQ, got %v", vDraftRFQ.SentAt)
	}
}

func TestToQuoteViewConfirmedAt(t *testing.T) {
	now := time.Date(2026, 12, 13, 14, 40, 0, 0, time.UTC)
	draft := toQuoteView(model.PurQuote{
		BaseModel:   pgdb.BaseModel{ID: uuid.New(), UpdatedAt: now},
		QuoteStatus: model.QuoteStatusDraft,
	})
	if draft.ConfirmedAt != nil {
		t.Fatalf("expected nil ConfirmedAt for draft quote, got %v", draft.ConfirmedAt)
	}

	confirmed := toQuoteView(model.PurQuote{
		BaseModel:   pgdb.BaseModel{ID: uuid.New(), UpdatedAt: now},
		QuoteStatus: model.QuoteStatusConfirmed,
	})
	if confirmed.ConfirmedAt == nil || !confirmed.ConfirmedAt.Equal(now) {
		t.Fatalf("expected ConfirmedAt=%v, got %v", now, confirmed.ConfirmedAt)
	}
}
