package service

import (
	"testing"
	"time"

	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

func TestMissingHiddenEditComponents(t *testing.T) {
	menus := []model.SysMenu{
		{MenuType: "D", Path: "/pur"},
		{MenuType: "M", Component: "pur/receipt/index", Visible: true},
		{MenuType: "M", Component: "pur/order/index", Visible: true},
		{MenuType: "M", Component: "pur/order/edit/index", Visible: false},
		{MenuType: "M", Component: "pur/analytics/index", Visible: true},
	}

	got := missingHiddenEditComponents(menus)
	want := map[string]bool{
		"pur/receipt/edit/index":   true,
		"pur/analytics/edit/index": true,
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d components, got %v", len(want), got)
	}
	for _, c := range got {
		if !want[c] {
			t.Fatalf("unexpected component %q in %v", c, got)
		}
	}
}

func TestMissingParentIDsAndBuildTree(t *testing.T) {
	dirPur := uuid.New()
	pageReceipt := uuid.New()
	pageReceiptEdit := uuid.New()

	menus := []model.SysMenu{
		{BaseModel: pgdb.BaseModel{ID: pageReceipt, CreatedAt: time.Unix(20, 0)}, ParentID: &dirPur, MenuType: "M", Path: "receipt", Component: "pur/receipt/index", Sort: 9},
		{BaseModel: pgdb.BaseModel{ID: pageReceiptEdit, CreatedAt: time.Unix(30, 0)}, ParentID: &dirPur, MenuType: "M", Path: "receipt/edit", Component: "pur/receipt/edit/index", Sort: 0},
	}

	visited := map[uuid.UUID]bool{pageReceipt: true, pageReceiptEdit: true}
	missing := missingParentIDs(menus, visited)
	if len(missing) != 1 || missing[0] != dirPur {
		t.Fatalf("expected missing parent [%s], got %v", dirPur, missing)
	}

	// 补齐祖先目录并排序后组树，不应再平铺
	menus = append(menus, model.SysMenu{
		BaseModel: pgdb.BaseModel{ID: dirPur, CreatedAt: time.Unix(10, 0)},
		MenuType:  "D",
		Path:      "/pur",
		Sort:      40,
	})
	sortMenus(menus)
	tree := buildMenuTree(menus)
	if len(tree) != 1 || tree[0].ID != dirPur {
		t.Fatalf("expected single root dirPur, got %+v", tree)
	}
	if len(tree[0].Children) != 2 {
		t.Fatalf("expected 2 children under dirPur, got %d", len(tree[0].Children))
	}
	if tree[0].Children[0].ID != pageReceiptEdit || tree[0].Children[1].ID != pageReceipt {
		t.Fatalf("unexpected children order: %s, %s", tree[0].Children[0].ID, tree[0].Children[1].ID)
	}
}
