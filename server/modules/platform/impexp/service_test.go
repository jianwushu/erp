package impexp

import (
	"context"
	"testing"

	"base-admin/pkg/appkit/authz"
	erpimpexp "base-admin/pkg/appkit/impexp"
)

type stubProvider struct {
	key        string
	name       string
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *stubProvider) Key() string            { return p.key }
func (p *stubProvider) Name() string           { return p.name }
func (p *stubProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *stubProvider) ExportPerm() authz.Perm { return p.exportPerm }
func (p *stubProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return nil
}
func (p *stubProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	return &erpimpexp.ImportResult{}, nil
}
func (p *stubProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	return nil
}

type stubExportColsProvider struct {
	stubProvider
	exportCols []erpimpexp.ColumnDef
}

func (p *stubExportColsProvider) ExportColumns() []erpimpexp.ColumnDef {
	return p.exportCols
}

func TestExportColumnsOf(t *testing.T) {
	p1 := &stubProvider{key: "p1"}
	if got := exportColumnsOf(p1); got != nil {
		t.Fatalf("expected nil fallback to TemplateColumns, got %+v", got)
	}

	cols := []erpimpexp.ColumnDef{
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
