package impexp

import (
	"bytes"
	"strings"
	"testing"
	"time"

	erpimpexp "base-admin/pkg/appkit/impexp"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/pur/internal/service"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newDryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(
		postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x"}),
		&gorm.Config{DryRun: true, SkipDefaultTransaction: true, DisableAutomaticPing: true, Logger: logger.Discard},
	)
	if err != nil {
		t.Fatalf("open dry-run gorm failed: %v", err)
	}
	return db
}

func TestPriceListExportColumnsAndRoundTrip(t *testing.T) {
	p := &priceListProvider{}
	cols := p.ExportColumns()

	supID := uuid.MustParse("00000000-0000-7000-8000-000000000101")
	doc1ID := uuid.MustParse("00000000-0000-7000-8000-000000000201")
	doc2ID := uuid.MustParse("00000000-0000-7000-8000-000000000202")
	item1ID := uuid.MustParse("00000000-0000-7000-8000-000000000301")
	item2ID := uuid.MustParse("00000000-0000-7000-8000-000000000302")
	today := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	effTo := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	docs := []model.PurPriceList{
		{
			BaseModel:     pgdb.BaseModel{ID: doc1ID},
			BillNo:        "PPL202612140001",
			Name:          "华东年度协议价",
			Scope:         service.PriceScopeSupplier,
			SupplierID:    &supID,
			PriceType:     service.PriceTypePurchase,
			IsDefault:     true,
			CurrencyCode:  "CNY",
			TaxIncluded:   true,
			EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			EffectiveTo:   &effTo,
			DocStatus:     docstate.Approved,
		},
		{
			BaseModel:     pgdb.BaseModel{ID: doc2ID},
			BillNo:        "PPL202612140002",
			Name:          "通用采购基准价",
			Scope:         service.PriceScopeGeneral,
			PriceType:     service.PriceTypeOutsource,
			IsDefault:     false,
			CurrencyCode:  "CNY",
			TaxIncluded:   false,
			EffectiveFrom: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
			DocStatus:     docstate.Draft,
		},
	}

	items := []model.PurPriceListItem{
		{
			ID:           uuid.New(),
			PriceListID:  doc2ID, // 故意乱序输入，验证按 docs 顺序 + line_no 归组输出
			LineNo:       1,
			ItemID:       item2ID,
			MinQty:       decimal.RequireFromString("5.500000"),
			Price:        decimal.RequireFromString("200.000000"),
			TaxRate:      decimal.RequireFromString("13.0000"),
			PriceWithTax: decimal.RequireFromString("226.000000"),
			LeadTimeDays: 10,
			Remark:       "委外加工单价",
		},
		{
			ID:           uuid.New(),
			PriceListID:  doc1ID,
			LineNo:       2,
			ItemID:       item1ID,
			MinQty:       decimal.RequireFromString("100.000000"),
			Price:        decimal.RequireFromString("90.125000"),
			TaxRate:      decimal.RequireFromString("13.0000"),
			PriceWithTax: decimal.RequireFromString("101.841250"),
			LeadTimeDays: 5,
			Remark:       "阶梯价",
		},
		{
			ID:           uuid.New(),
			PriceListID:  doc1ID,
			LineNo:       1,
			ItemID:       item1ID,
			MinQty:       decimal.RequireFromString("1.000000"),
			Price:        decimal.RequireFromString("100.000000"),
			TaxRate:      decimal.RequireFromString("13.0000"),
			PriceWithTax: decimal.RequireFromString("113.000000"),
			LeadTimeDays: 7,
			Remark:       "基准价",
		},
	}

	itemMap := map[uuid.UUID]mdmapi.ItemInfo{
		item1ID: {ItemCode: "MAT-001", ItemName: "304不锈钢板", Spec: "2mm", BaseUnitName: "张"},
		item2ID: {ItemCode: "MAT-002", ItemName: "机加工壳体", Spec: "A1", BaseUnitName: "件"},
	}
	supMap := map[uuid.UUID]*mdmapi.PartnerInfo{
		supID: {ID: supID, Code: "SUP-001", Name: "华东精密材料"},
	}

	// 1. 有采购价格权限：导出完整 26 列（含未税/含税单价）并验证可被 TemplateColumns 重新解析
	rowsWithPerm := buildPriceListExportRows(docs, items, itemMap, supMap, true, today)
	if len(rowsWithPerm) != 3 {
		t.Fatalf("expected 3 exported rows, got %d", len(rowsWithPerm))
	}
	for i, r := range rowsWithPerm {
		if len(r) != len(cols) {
			t.Fatalf("row %d length %d != ExportColumns length %d", i, len(r), len(cols))
		}
	}
	if rowsWithPerm[0][0] != "PPL202612140001" || rowsWithPerm[2][0] != "PPL202612140002" {
		t.Fatalf("expected docs order preserved, got first=%v last=%v", rowsWithPerm[0][0], rowsWithPerm[2][0])
	}
	if rowsWithPerm[0][3] != "SUP-001" || rowsWithPerm[0][4] != "华东精密材料" || rowsWithPerm[0][13] != "生效中" {
		t.Fatalf("unexpected supplier/status columns: %#v", rowsWithPerm[0])
	}
	if rowsWithPerm[2][4] != "全供应商通用" || rowsWithPerm[2][12] != "草稿" || rowsWithPerm[2][13] != "" {
		t.Fatalf("unexpected general/draft columns: %#v", rowsWithPerm[2])
	}

	xlsxWithPerm, err := erpimpexp.ExportExcel(cols, rowsWithPerm, func(code string) bool {
		return code == mask.PermPurPrice
	})
	if err != nil {
		t.Fatalf("ExportExcel with perm failed: %v", err)
	}

	// 用 TemplateColumns 重新解析导出的 Excel，确保往返导入字段完整无误
	parsedRows, parseErrs, err := erpimpexp.ParseExcel(xlsxWithPerm, p.TemplateColumns())
	if err != nil {
		t.Fatalf("ParseExcel round-trip failed: %v", err)
	}
	if len(parseErrs) != 0 {
		t.Fatalf("expected 0 round-trip parse errors, got %+v", parseErrs)
	}
	if len(parsedRows) != 3 {
		t.Fatalf("expected 3 round-trip rows, got %d", len(parsedRows))
	}
	if parsedRows[0].Values["scope"] != "supplier" || parsedRows[0].Values["supplierId"] != supID.String() ||
		parsedRows[0].Values["itemCode"] != "MAT-001" || parsedRows[0].Values["price"] != "90.125" {
		t.Fatalf("unexpected round-trip row[0]: %+v", parsedRows[0].Values)
	}
	if parsedRows[2].Values["scope"] != "general" || parsedRows[2].Values["supplierId"] != "" ||
		parsedRows[2].Values["itemCode"] != "MAT-002" || parsedRows[2].Values["price"] != "200.00" {
		t.Fatalf("unexpected round-trip row[2]: %+v", parsedRows[2].Values)
	}

	// 2. 无采购价格权限：整列剔除「未税单价」与「含税单价」
	rowsNoPerm := buildPriceListExportRows(docs, items, itemMap, supMap, false, today)
	xlsxNoPerm, err := erpimpexp.ExportExcel(cols, rowsNoPerm, func(string) bool { return false })
	if err != nil {
		t.Fatalf("ExportExcel without perm failed: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxNoPerm))
	if err != nil {
		t.Fatalf("open masked excel failed: %v", err)
	}
	defer func() { _ = f.Close() }()

	sheetRows, err := f.GetRows(f.GetSheetName(0))
	if err != nil {
		t.Fatalf("read masked excel rows failed: %v", err)
	}
	if len(sheetRows) != 4 {
		t.Fatalf("expected 4 rows (header + 3 data), got %d", len(sheetRows))
	}
	if len(sheetRows[0]) != len(cols)-2 {
		t.Fatalf("expected %d columns after stripping 2 price cols, got %d", len(cols)-2, len(sheetRows[0]))
	}
	headerJoined := strings.Join(sheetRows[0], "|")
	if strings.Contains(headerJoined, "未税单价") || strings.Contains(headerJoined, "含税单价") {
		t.Fatalf("price columns must be omitted without perm, got headers: %v", sheetRows[0])
	}
}

func TestApplyPriceListExportFilters(t *testing.T) {
	db := newDryRunDB(t)
	today := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	supID := uuid.MustParse("00000000-0000-7000-8000-000000000101")
	docID := uuid.MustParse("00000000-0000-7000-8000-000000000201")

	filteredDB, includeClosed, err := applyPriceListExportFilters(db.Model(&model.PurPriceList{}), map[string]any{
		"id":            docID.String(),
		"billNo":        "PPL2026",
		"scope":         "supplier",
		"priceType":     "purchase",
		"supplierId":    supID.String(),
		"docStatus":     "approved",
		"onlyEffective": true,
		"includeClosed": "true",
	}, today)
	if err != nil {
		t.Fatalf("unexpected filter error: %v", err)
	}
	if !includeClosed {
		t.Fatal("expected includeClosed=true")
	}
	var out []model.PurPriceList
	stmt := filteredDB.Find(&out).Statement
	sql := stmt.SQL.String()
	for _, want := range []string{"id = $", "bill_no ILIKE", "scope = $", "price_type = $", "supplier_id = $", "doc_status = $", "closed = false", "effective_from <="} {
		if !strings.Contains(sql, want) {
			t.Fatalf("expected SQL to contain %q, got: %s", want, sql)
		}
	}

	// scope=general 时应忽略残留 supplierId
	genDB, _, err := applyPriceListExportFilters(db.Model(&model.PurPriceList{}), map[string]any{
		"scope":      "general",
		"supplierId": supID.String(),
	}, today)
	if err != nil {
		t.Fatalf("unexpected filter error for general scope: %v", err)
	}
	genSQL := genDB.Find(&out).Statement.SQL.String()
	if strings.Contains(genSQL, "supplier_id =") {
		t.Fatalf("general scope should not filter by supplier_id, got: %s", genSQL)
	}

	// 非法 UUID 与日期应返回参数错误
	if _, _, err := applyPriceListExportFilters(db.Model(&model.PurPriceList{}), map[string]any{"id": "bad-uuid"}, today); err == nil {
		t.Fatal("expected error for invalid id")
	}
	if _, _, err := applyPriceListExportFilters(db.Model(&model.PurPriceList{}), map[string]any{"supplierId": "bad-uuid"}, today); err == nil {
		t.Fatal("expected error for invalid supplierId")
	}
	if _, _, err := applyPriceListExportFilters(db.Model(&model.PurPriceList{}), map[string]any{"effectiveDate": "2026/12/14"}, today); err == nil {
		t.Fatal("expected error for invalid effectiveDate")
	}
}

func TestFormatDec(t *testing.T) {
	cases := []struct {
		in      string
		minFrac int
		want    string
	}{
		{"100.000000", 2, "100.00"},
		{"100.500000", 2, "100.50"},
		{"90.125000", 2, "90.125"},
		{"1.000000", 0, "1"},
		{"5.500000", 0, "5.5"},
		{"13", 0, "13"},
		{"0", 2, "0.00"},
	}
	for _, tc := range cases {
		got := formatDec(decimal.RequireFromString(tc.in), tc.minFrac)
		if got != tc.want {
			t.Errorf("formatDec(%q, %d) = %q, want %q", tc.in, tc.minFrac, got, tc.want)
		}
	}
}

func TestPriceListItemExportColumnsAndRoundTrip(t *testing.T) {
	p := &priceListItemProvider{}
	cols := p.ExportColumns()

	item1ID := uuid.MustParse("00000000-0000-7000-8000-000000000301")
	item2ID := uuid.MustParse("00000000-0000-7000-8000-000000000302")
	items := []model.PurPriceListItem{
		{
			ID:           uuid.New(),
			LineNo:       1,
			ItemID:       item1ID,
			MinQty:       decimal.RequireFromString("1"),
			Price:        decimal.RequireFromString("100.00"),
			TaxRate:      decimal.RequireFromString("13"),
			PriceWithTax: decimal.RequireFromString("113.00"),
			LeadTimeDays: 7,
			Remark:       "基准价",
		},
		{
			ID:           uuid.New(),
			LineNo:       2,
			ItemID:       item2ID,
			MinQty:       decimal.RequireFromString("10"),
			Price:        decimal.RequireFromString("88.50"),
			TaxRate:      decimal.RequireFromString("13"),
			PriceWithTax: decimal.RequireFromString("100.005"),
			LeadTimeDays: 5,
			Closed:       true,
			Remark:       "阶梯价",
		},
	}
	itemMap := map[uuid.UUID]mdmapi.ItemInfo{
		item1ID: {ItemCode: "MAT-001", ItemName: "304不锈钢板", Spec: "2mm", BaseUnitName: "张"},
		item2ID: {ItemCode: "MAT-002", ItemName: "机加工壳体", Spec: "A1", BaseUnitName: "件"},
	}

	rows := buildPriceListItemExportRows(items, itemMap, true)
	if len(rows) != 2 || len(rows[0]) != len(cols) {
		t.Fatalf("unexpected rows shape: len=%d col=%d want=%d", len(rows), len(rows[0]), len(cols))
	}
	xlsxBytes, err := erpimpexp.ExportExcel(cols, rows, func(code string) bool { return code == mask.PermPurPrice })
	if err != nil {
		t.Fatalf("ExportExcel failed: %v", err)
	}
	parsed, parseErrs, err := erpimpexp.ParseExcel(xlsxBytes, p.TemplateColumns())
	if err != nil || len(parseErrs) != 0 || len(parsed) != 2 {
		t.Fatalf("ParseExcel round-trip failed: err=%v parseErrs=%+v len=%d", err, parseErrs, len(parsed))
	}
	if parsed[0].Values["itemCode"] != "MAT-001" || parsed[0].Values["price"] != "100.00" || parsed[0].Values["priceWithTax"] != "113.00" {
		t.Fatalf("unexpected round-trip row[0]: %+v", parsed[0].Values)
	}

	// 无采购价权限时剔除价格列
	rowsNoPerm := buildPriceListItemExportRows(items, itemMap, false)
	xlsxNoPerm, err := erpimpexp.ExportExcel(cols, rowsNoPerm, func(string) bool { return false })
	if err != nil {
		t.Fatalf("ExportExcel no perm failed: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxNoPerm))
	if err != nil {
		t.Fatalf("open excel failed: %v", err)
	}
	defer func() { _ = f.Close() }()
	sheetRows, err := f.GetRows(f.GetSheetName(0))
	if err != nil {
		t.Fatalf("get rows failed: %v", err)
	}
	if len(sheetRows[0]) != len(cols)-2 {
		t.Fatalf("expected %d cols without price perm, got %d", len(cols)-2, len(sheetRows[0]))
	}
}

var (
	_ erpimpexp.Provider               = (*priceListProvider)(nil)
	_ erpimpexp.Provider               = (*priceListItemProvider)(nil)
	_ erpimpexp.ExportFileNameProvider = (*priceListItemProvider)(nil)
)
