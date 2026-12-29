package service

import (
	"testing"

	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/modules/erp/sal/model"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestBuildSalPriceChangeItems(t *testing.T) {
	changeID := uuid.New()
	origLineID := uuid.New()
	itemID := uuid.New()
	unitID := uuid.New()
	origMap := map[uuid.UUID]model.SalPriceListItem{
		origLineID: {
			ID:                origLineID,
			ItemID:            itemID,
			UnitID:            unitID,
			MinQty:            decimal.NewFromInt(1),
			Price:             decimal.NewFromInt(100),
			TaxRate:           decimal.NewFromInt(13),
			PriceWithTax:      decimal.NewFromInt(113),
			FloorPrice:        decimal.NewFromInt(80),
			FloorPriceWithTax: decimal.RequireFromString("90.40"),
			Closed:            false,
		},
	}

	items, err := buildSalPriceChangeItems(changeID, true, origMap, []saltypes.PriceChangeItemReq{
		{
			ChangeType:           "modify",
			PriceListItemID:      &origLineID,
			NewPriceWithTax:      decimal.RequireFromString("124.30"),
			NewFloorPriceWithTax: decimal.RequireFromString("101.70"),
			NewTaxRate:           decimal.NewFromInt(13),
		},
		{
			ChangeType:      "cancel",
			PriceListItemID: &origLineID,
		},
		{
			ChangeType:      "add",
			ItemID:          uuid.New(),
			UnitID:          unitID,
			NewPriceWithTax: decimal.NewFromInt(226),
			NewTaxRate:      decimal.NewFromInt(13),
		},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	if !items[0].NewPrice.Equal(decimal.NewFromInt(110)) {
		t.Fatalf("expected modify NewPrice=110, got %s", items[0].NewPrice.String())
	}
	if !items[0].NewFloorPrice.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("expected modify NewFloorPrice=90, got %s", items[0].NewFloorPrice.String())
	}
	if !items[1].NewClosed {
		t.Fatalf("expected cancel line NewClosed=true")
	}
	if !items[2].NewPrice.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected add line NewPrice=200, got %s", items[2].NewPrice.String())
	}
}

func TestSalPriceChangeDocState(t *testing.T) {
	p := docstate.Project(billtype.SalPriceChange, docstate.Facts{DocStatus: docstate.Approved})
	if p.Status != docstate.StatusDone {
		t.Fatalf("expected SalPriceChange approved -> done, got %s", p.Status)
	}
	cond, err := docstate.FilterCond(billtype.SalPriceChange, docstate.StatusDone)
	if err != nil || cond == "" {
		t.Fatalf("expected valid FilterCond for SalPriceChange done, got cond=%q err=%v", cond, err)
	}
}
