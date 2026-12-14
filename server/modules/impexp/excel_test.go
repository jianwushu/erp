package impexp

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"base-admin/modules/impexp/api"
	"base-admin/pkg/appkit/authz"
	"github.com/xuri/excelize/v2"
)

func TestGenerateTemplate(t *testing.T) {
	cols := []api.ColumnDef{
		{Key: "import_group", Title: "导入分组号", Required: true, Example: "1", Width: 14},
		{Key: "supplier_code", Title: "供应商编码", Required: true, Example: "SUP-001", IsHeader: true},
		{Key: "currency", Title: "币种", Required: false, Example: "CNY", Options: []string{"CNY", "USD", "EUR"}, IsHeader: true},
		{Key: "item_code", Title: "物料编码", Required: true, Example: "MAT-001"},
		{Key: "qty", Title: "数量", Required: true, Example: "100"},
	}

	data, err := GenerateTemplate(cols)
	if err != nil {
		t.Fatalf("GenerateTemplate failed: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("expected non-empty xlsx bytes")
	}

	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open generated template failed: %v", err)
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatalf("get rows failed: %v", err)
	}
	if len(rows) < 2 {
		t.Fatalf("expected header + example row, got %d rows", len(rows))
	}
	if rows[0][0] != "导入分组号" || rows[0][2] != "币种" {
		t.Fatalf("unexpected header row: %#v", rows[0])
	}
	if rows[1][0] != "1" || rows[1][1] != "SUP-001" || rows[1][2] != "CNY" {
		t.Fatalf("unexpected example row: %#v", rows[1])
	}

	// 验证 Options 下拉数据校验已写入币种列 (C2:C1000)
	dvs, err := f.GetDataValidations(sheet)
	if err != nil {
		t.Fatalf("GetDataValidations failed: %v", err)
	}
	foundDV := false
	for _, dv := range dvs {
		if dv.Sqref == "C2:C1000" && strings.Contains(dv.Formula1, "CNY") {
			foundDV = true
			break
		}
	}
	if !foundDV {
		t.Fatalf("expected dropdown validation on C2:C1000, got %#v", dvs)
	}

	// 验证自定义列宽生效
	w, err := f.GetColWidth(sheet, "A")
	if err != nil {
		t.Fatalf("GetColWidth failed: %v", err)
	}
	if w < 13 || w > 16 {
		t.Fatalf("expected col A width ~14, got %v", w)
	}
}

func TestParseExcel_GroupInheritanceAndConflict(t *testing.T) {
	cols := []api.ColumnDef{
		{Key: "import_group", Title: "导入分组号", Required: true},
		{Key: "supplier_code", Title: "供应商编码", Required: true, IsHeader: true},
		{Key: "order_date", Title: "单据日期", Required: true, IsHeader: true},
		{Key: "item_code", Title: "物料编码", Required: true},
		{Key: "qty", Title: "数量", Required: true},
	}

	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	dataRows := [][]any{
		{"导入分组号", "供应商编码", "单据日期", "物料编码", "数量"},
		// 分组 1：第 2 行填写主表字段，第 3 行留空应自动继承
		{"1", "SUP-001", "2026-05-01", "MAT-A", "10"},
		{"1", "", "", "MAT-B", "20"},
		// 分组 1：第 4 行主表字段填写冲突（SUP-999 != SUP-001），应报冲突错
		{"1", "SUP-999", "", "MAT-C", "5"},
		// 分组 2：第 5 行缺少必填字段 item_code
		{"2", "SUP-002", "2026-05-02", "", "8"},
	}
	for i, r := range dataRows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow(sheet, cell, &r)
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("write test excel failed: %v", err)
	}
	_ = f.Close()

	rows, errs, err := ParseExcel(buf.Bytes(), cols)
	if err != nil {
		t.Fatalf("ParseExcel failed: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected 4 data rows, got %d", len(rows))
	}

	// 验证第 3 行（rows[1]）正确继承主表字段
	if rows[1].RowNum != 3 || rows[1].GroupKey != "1" {
		t.Fatalf("unexpected row[1] meta: %+v", rows[1])
	}
	if rows[1].Values["supplier_code"] != "SUP-001" || rows[1].Values["order_date"] != "2026-05-01" {
		t.Fatalf("expected inherited header fields on row 3, got %+v", rows[1].Values)
	}

	// 验证第 4 行报主表冲突错、第 5 行报必填字段错，且第 3 行无错
	var hasConflictErr, hasRequiredErr, hasRow3Err bool
	for _, e := range errs {
		if e.RowNum == 3 {
			hasRow3Err = true
		}
		if e.RowNum == 4 && e.Field == "supplier_code" && strings.Contains(e.Message, "不一致") {
			hasConflictErr = true
		}
		if e.RowNum == 5 && e.Field == "item_code" && strings.Contains(e.Message, "不能为空") {
			hasRequiredErr = true
		}
	}
	if hasRow3Err {
		t.Fatalf("did not expect error on inherited row 3, got %+v", errs)
	}
	if !hasConflictErr {
		t.Fatalf("expected group header conflict error on row 4, got %+v", errs)
	}
	if !hasRequiredErr {
		t.Fatalf("expected required error on row 5, got %+v", errs)
	}
}

func TestGenerateErrorExcel(t *testing.T) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetSheetRow(sheet, "A1", &[]any{"物料编码", "数量"})
	_ = f.SetSheetRow(sheet, "A2", &[]any{"MAT-001", "10"})
	_ = f.SetSheetRow(sheet, "A3", &[]any{"", "-5"})
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("write orig excel failed: %v", err)
	}
	_ = f.Close()

	errs := []api.RowError{
		{RowNum: 3, Field: "item_code", Message: "必填字段[物料编码]不能为空"},
		{RowNum: 3, Field: "qty", Message: "数量必须大于 0"},
	}

	outBytes, err := GenerateErrorExcel(buf.Bytes(), errs)
	if err != nil {
		t.Fatalf("GenerateErrorExcel failed: %v", err)
	}

	out, err := excelize.OpenReader(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatalf("open error excel failed: %v", err)
	}
	defer func() { _ = out.Close() }()

	outSheet := out.GetSheetName(0)
	hVal, _ := out.GetCellValue(outSheet, "C1")
	if hVal != errorColTitle {
		t.Fatalf("expected C1=%q, got %q", errorColTitle, hVal)
	}
	r2Err, _ := out.GetCellValue(outSheet, "C2")
	if r2Err != "" {
		t.Fatalf("expected no error on row 2, got %q", r2Err)
	}
	r3Err, _ := out.GetCellValue(outSheet, "C3")
	if !strings.Contains(r3Err, "物料编码") || !strings.Contains(r3Err, "数量必须大于 0") {
		t.Fatalf("expected combined error message on C3, got %q", r3Err)
	}
	styleID, err := out.GetCellStyle(outSheet, "A3")
	if err != nil || styleID == 0 {
		t.Fatalf("expected highlighted style on A3, got styleID=%d err=%v", styleID, err)
	}
}

func TestExportExcel_MaskPermOmission(t *testing.T) {
	cols := []api.ColumnDef{
		{Key: "item_code", Title: "物料编码"},
		{Key: "item_name", Title: "物料名称"},
		{Key: "cost_price", Title: "成本价", MaskPerm: "erp:field:inv_cost"},
		{Key: "sale_price", Title: "销售价", MaskPerm: "erp:field:sal_price"},
	}
	rows := [][]any{
		{"MAT-001", "螺钉 M4", "1.25", "2.50"},
		{"MAT-002", "螺母 M4", "0.80", "1.60"},
	}

	// 仅拥有销售价权限，无成本价权限 -> 成本价列应整列剔除
	data, err := ExportExcel(cols, rows, func(code string) bool {
		return code == "erp:field:sal_price"
	})
	if err != nil {
		t.Fatalf("ExportExcel failed: %v", err)
	}

	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open exported excel failed: %v", err)
	}
	defer func() { _ = f.Close() }()

	gotRows, err := f.GetRows(f.GetSheetName(0))
	if err != nil {
		t.Fatalf("get exported rows failed: %v", err)
	}
	if len(gotRows) != 3 {
		t.Fatalf("expected 3 rows (header + 2 data), got %d", len(gotRows))
	}
	if len(gotRows[0]) != 3 {
		t.Fatalf("expected 3 columns after masking, got %d: %#v", len(gotRows[0]), gotRows[0])
	}
	if gotRows[0][0] != "物料编码" || gotRows[0][1] != "物料名称" || gotRows[0][2] != "销售价" {
		t.Fatalf("unexpected headers: %#v", gotRows[0])
	}
	if gotRows[1][2] != "2.50" || gotRows[2][2] != "1.60" {
		t.Fatalf("unexpected data rows after masking: %#v", gotRows[1:])
	}
}

type stubProvider struct {
	key        string
	name       string
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *stubProvider) Key() string                    { return p.key }
func (p *stubProvider) Name() string                   { return p.name }
func (p *stubProvider) ImportPerm() authz.Perm         { return p.importPerm }
func (p *stubProvider) ExportPerm() authz.Perm         { return p.exportPerm }
func (p *stubProvider) TemplateColumns() []api.ColumnDef { return nil }
func (p *stubProvider) ValidateAndImport(ctx context.Context, rows []api.Row, opts api.ImportOpts) (*api.ImportResult, error) {
	return &api.ImportResult{}, nil
}
func (p *stubProvider) Export(ctx context.Context, query map[string]any, w api.RowWriter) error {
	return nil
}

type stubExportColsProvider struct {
	stubProvider
	exportCols []api.ColumnDef
}

func (p *stubExportColsProvider) ExportColumns() []api.ColumnDef {
	return p.exportCols
}

func TestExportColumnsOf(t *testing.T) {
	p1 := &stubProvider{key: "p1"}
	if got := exportColumnsOf(p1); got != nil {
		t.Fatalf("expected nil fallback to TemplateColumns, got %+v", got)
	}

	cols := []api.ColumnDef{
		{Key: "billNo", Title: "编号"},
		{Key: "price", Title: "单价", MaskPerm: "erp:field:pur_price"},
	}
	p2 := &stubExportColsProvider{
		stubProvider: stubProvider{key: "p2"},
		exportCols:   cols,
	}
	got := exportColumnsOf(p2)
	if len(got) != 2 || got[0].Key != "billNo" || got[1].MaskPerm != "erp:field:pur_price" {
		t.Fatalf("expected custom ExportColumns, got %+v", got)
	}
}

func TestListProviders_PermFilter(t *testing.T) {
	mod := New()
	mod.RegisterProvider(&stubProvider{
		key:        "mdm_item",
		name:       "物料主数据",
		importPerm: authz.Perm{Code: "mdm:item:import"},
		exportPerm: authz.Perm{Code: "mdm:item:export"},
	})
	mod.RegisterProvider(&stubProvider{
		key:        "pur_order",
		name:       "采购订单",
		importPerm: authz.Perm{Code: "pur:order:import"},
		exportPerm: authz.Perm{Code: "pur:order:export"},
	})

	ctx := authz.IntoCtx(context.Background(), &authz.Scope{
		Permissions: map[string]struct{}{
			"mdm:item:export": {},
		},
	})
	list := mod.svc.ListProviders(ctx)
	if len(list) != 1 {
		t.Fatalf("expected 1 accessible provider, got %d: %+v", len(list), list)
	}
	if list[0].Key != "mdm_item" || list[0].CanImport || !list[0].CanExport {
		t.Fatalf("unexpected provider permissions: %+v", list[0])
	}
}
