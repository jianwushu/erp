package service

import (
	"testing"

	mdmapi "base-admin/modules/erp/mdm/api"
	"github.com/google/uuid"
)

func TestResolveLineWarehouseStrategyA(t *testing.T) {
	lineWh := uuid.New()
	itemDefaultWh := uuid.New()
	headWh := uuid.New()

	if got := resolveLineWarehouse(&lineWh, &itemDefaultWh, headWh); got != lineWh {
		t.Fatalf("expected lineWh %s, got %s", lineWh, got)
	}
	if got := resolveLineWarehouse(nil, &itemDefaultWh, headWh); got != itemDefaultWh {
		t.Fatalf("expected itemDefaultWh %s (strategy A), got %s", itemDefaultWh, got)
	}
	if got := resolveLineWarehouse(nil, nil, headWh); got != headWh {
		t.Fatalf("expected headWh %s, got %s", headWh, got)
	}
	if got := resolveLineWarehouse(nil, nil, uuid.Nil); got != uuid.Nil {
		t.Fatalf("expected uuid.Nil, got %s", got)
	}
}

func TestResolveOrderLineWarehouseStrategyA(t *testing.T) {
	lineWh := uuid.New()
	itemDefaultWh := uuid.New()
	headWh := uuid.New()

	if got := resolveOrderLineWarehouse(&lineWh, &itemDefaultWh, &headWh); got == nil || *got != lineWh {
		t.Fatalf("expected lineWh %s, got %v", lineWh, got)
	}
	if got := resolveOrderLineWarehouse(nil, &itemDefaultWh, &headWh); got == nil || *got != itemDefaultWh {
		t.Fatalf("expected itemDefaultWh %s, got %v", itemDefaultWh, got)
	}
	if got := resolveOrderLineWarehouse(nil, nil, &headWh); got == nil || *got != headWh {
		t.Fatalf("expected headWh %s, got %v", headWh, got)
	}
	if got := resolveOrderLineWarehouse(nil, nil, nil); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
}

func TestCollectWarehouseNames(t *testing.T) {
	w1 := uuid.New()
	w2 := uuid.New()
	whMap := map[uuid.UUID]mdmapi.WarehouseInfo{
		w1: {ID: w1, WhName: "原料仓"},
		w2: {ID: w2, WhName: "包材仓"},
	}
	names := collectWarehouseNames([]uuid.UUID{w1, w2, w1}, whMap)
	if len(names) != 2 || names[0] != "原料仓" || names[1] != "包材仓" {
		t.Fatalf("unexpected names: %v", names)
	}
}
