package service

import (
	"context"
	"testing"

	"base-admin/modules/bill/api"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type stubTraceSource struct {
	summaries map[uuid.UUID]*api.DocSummary
	errs      map[uuid.UUID]error
}

func (s *stubTraceSource) LockLines(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]api.SourceLineInfo, error) {
	return nil, nil
}
func (s *stubTraceSource) Writeback(_ context.Context, _ []api.WritebackItem) error {
	return nil
}
func (s *stubTraceSource) Summary(_ context.Context, billID uuid.UUID) (*api.DocSummary, error) {
	if err, ok := s.errs[billID]; ok {
		return nil, err
	}
	return s.summaries[billID], nil
}

func TestRegisterAndGetUnlinkHooks(t *testing.T) {
	svc := New(nil)
	svc.RegisterUnlinkHook("", func(context.Context, uuid.UUID, []api.LinkInput) error { return nil })
	svc.RegisterUnlinkHook(billtype.PurRequisition, nil)
	if len(svc.getUnlinkHooks(billtype.PurRequisition)) != 0 {
		t.Fatal("expected empty hooks for ignored registrations")
	}

	order := make([]int, 0, 2)
	svc.RegisterUnlinkHook(billtype.PurRequisition, func(context.Context, uuid.UUID, []api.LinkInput) error {
		order = append(order, 1)
		return nil
	})
	svc.RegisterUnlinkHook(billtype.PurRequisition, func(context.Context, uuid.UUID, []api.LinkInput) error {
		order = append(order, 2)
		return nil
	})
	hooks := svc.getUnlinkHooks(billtype.PurRequisition)
	if len(hooks) != 2 {
		t.Fatalf("expected 2 hooks, got %d", len(hooks))
	}
	for _, h := range hooks {
		if err := h(context.Background(), uuid.New(), nil); err != nil {
			t.Fatalf("unexpected hook error: %v", err)
		}
	}
	if len(order) != 2 || order[0] != 1 || order[1] != 2 {
		t.Fatalf("unexpected hook call order: %v", order)
	}
}

func TestLoadActiveSummaryFiltersDeletedAndVoided(t *testing.T) {
	svc := New(nil)
	deletedID := uuid.New()
	notFoundID := uuid.New()
	voidedID := uuid.New()
	activeID := uuid.New()

	svc.RegisterSource(billtype.PurOrder, &stubTraceSource{
		summaries: map[uuid.UUID]*api.DocSummary{
			voidedID: {BillType: billtype.PurOrder, BillID: voidedID.String(), BillNo: "PO-VOID", DocStatus: docstate.Voided},
			activeID: {BillType: billtype.PurOrder, BillID: activeID.String(), BillNo: "PO-001", DocStatus: docstate.Draft},
		},
		errs: map[uuid.UUID]error{
			notFoundID: gorm.ErrRecordNotFound,
		},
	})

	cache := make(map[string]*api.DocSummary)
	if sum, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, deletedID, cache); active || sum != nil {
		t.Fatalf("expected soft-deleted doc inactive, got active=%v sum=%+v", active, sum)
	}
	if sum, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, notFoundID, cache); active || sum != nil {
		t.Fatalf("expected ErrRecordNotFound doc inactive, got active=%v sum=%+v", active, sum)
	}
	if _, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, voidedID, cache); active {
		t.Fatal("expected voided doc inactive")
	}
	sum, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, activeID, cache)
	if !active || sum == nil || sum.BillNo != "PO-001" {
		t.Fatalf("expected active doc PO-001, got active=%v sum=%+v", active, sum)
	}
	// Cached hit must keep deleted inactive
	if _, active := svc.loadActiveSummary(context.Background(), billtype.PurOrder, deletedID, cache); active {
		t.Fatal("expected cached deleted doc inactive")
	}
}

func TestValidateLinkQty(t *testing.T) {
	if err := validateLinkQty(api.LinkInput{Qty: decimal.Zero, TraceOnly: true}); err != nil {
		t.Fatalf("expected TraceOnly with zero qty to be valid, got %v", err)
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.NewFromInt(5), TraceOnly: true}); err != nil {
		t.Fatalf("expected TraceOnly with positive qty to be valid, got %v", err)
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.NewFromInt(-1), TraceOnly: true}); err == nil {
		t.Fatal("expected TraceOnly with negative qty to fail")
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.Zero, TraceOnly: false}); err == nil {
		t.Fatal("expected counted link with zero qty to fail")
	}
	if err := validateLinkQty(api.LinkInput{Qty: decimal.NewFromInt(1), TraceOnly: false}); err != nil {
		t.Fatalf("expected counted link with positive qty to be valid, got %v", err)
	}
}

func TestValidateLinkSourceMatch(t *testing.T) {
	srcID := uuid.New()
	otherSrcID := uuid.New()
	itemA := uuid.New()
	itemC := uuid.New()
	unitPCS := uuid.New()
	unitBOX := uuid.New()

	info := api.SourceLineInfo{
		SrcID:  srcID,
		LineID: uuid.New(),
		LineNo: 1,
		ItemID: itemA,
		UnitID: unitPCS,
	}

	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID, ItemID: itemA, UnitID: unitPCS}, info, "PO-001"); err != nil {
		t.Fatalf("expected matching source/item/unit to pass, got %v", err)
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID}, info, "PO-001"); err != nil {
		t.Fatalf("expected header-only link (nil item/unit) to pass, got %v", err)
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: otherSrcID, ItemID: itemA, UnitID: unitPCS}, info, "PO-001"); err == nil {
		t.Fatal("expected mismatched srcId to fail")
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID, ItemID: itemC, UnitID: unitPCS}, info, "PO-001"); err == nil {
		t.Fatal("expected mismatched itemId (A -> C) to fail")
	}
	if err := validateLinkSourceMatch(api.LinkInput{SrcID: srcID, ItemID: itemA, UnitID: unitBOX}, info, "PO-001"); err == nil {
		t.Fatal("expected mismatched unitId (PCS -> BOX) to fail")
	}
}
