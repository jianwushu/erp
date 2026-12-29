package service

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"context"
	"testing"

	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

func TestNormalizeAndValidateReceiveMode(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	poID := uuid.New()
	supID := uuid.New()

	t.Run("default formal requires supplier", func(t *testing.T) {
		_, _, err := s.normalizeAndValidateReceiveMode(ctx, &purtypes.SaveReceiveReq{})
		if err == nil {
			t.Fatalf("expected error when formal receive has no supplier")
		}
	})

	t.Run("formal with supplier passes", func(t *testing.T) {
		mode, sid, err := s.normalizeAndValidateReceiveMode(ctx, &purtypes.SaveReceiveReq{
			PurchaseMode: model.PurchaseModeFormal,
			SupplierID:   &supID,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mode != model.PurchaseModeFormal || sid == nil || *sid != supID {
			t.Fatalf("unexpected result mode=%q sid=%v", mode, sid)
		}
	})

	t.Run("sporadic rejects linked PO", func(t *testing.T) {
		_, _, err := s.normalizeAndValidateReceiveMode(ctx, &purtypes.SaveReceiveReq{
			PurchaseMode: model.PurchaseModeSporadic,
			OrderID:      &poID,
			PlatformType: "jd",
		})
		if err == nil {
			t.Fatalf("expected error when sporadic receive links PO")
		}
	})

	t.Run("sporadic without supplier requires platform or shop", func(t *testing.T) {
		_, _, err := s.normalizeAndValidateReceiveMode(ctx, &purtypes.SaveReceiveReq{
			PurchaseMode: model.PurchaseModeSporadic,
		})
		if err == nil {
			t.Fatalf("expected error when sporadic receive lacks supplier, platform and shop")
		}
	})

	t.Run("sporadic without supplier passes with shop", func(t *testing.T) {
		mode, sid, err := s.normalizeAndValidateReceiveMode(ctx, &purtypes.SaveReceiveReq{
			PurchaseMode: model.PurchaseModeSporadic,
			ShopName:     "京东自营五金店",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mode != model.PurchaseModeSporadic || sid != nil {
			t.Fatalf("unexpected result mode=%q sid=%v", mode, sid)
		}
	})
}

func TestPurReceiveDocStateProjection(t *testing.T) {
	cases := []struct {
		name      string
		facts     docstate.Facts
		wantSt    docstate.Status
		wantLabel string
	}{
		{"草稿", docstate.Facts{DocStatus: docstate.Draft}, docstate.StatusDraft, "草稿"},
		{"已审核待入库", docstate.Facts{DocStatus: docstate.Approved, ExecStatus: docstate.ExecNone}, docstate.StatusApproved, "待入库"},
		{"部分入库", docstate.Facts{DocStatus: docstate.Approved, ExecStatus: docstate.ExecPartial}, docstate.StatusInProgress, "部分入库"},
		{"已完成", docstate.Facts{DocStatus: docstate.Approved, ExecStatus: docstate.ExecDone}, docstate.StatusDone, "已完成"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := docstate.Project(billtype.PurReceive, tc.facts)
			if p.Status != tc.wantSt || p.Label != tc.wantLabel {
				t.Fatalf("got (%s, %s), want (%s, %s)", p.Status, p.Label, tc.wantSt, tc.wantLabel)
			}
		})
	}
}

func TestValidateReceiveSourceConsistency_NoDB(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	poID := uuid.New()
	supID := uuid.New()
	itemID := uuid.New()
	unitID := uuid.New()

	t.Run("standalone receive passes without source", func(t *testing.T) {
		err := s.validateReceiveSourceConsistency(ctx, nil, &supID, []model.PurReceiveItem{
			{LineNo: 1, ItemID: itemID, UnitID: unitID},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("linked order rejects unlinked line", func(t *testing.T) {
		err := s.validateReceiveSourceConsistency(ctx, &poID, &supID, []model.PurReceiveItem{
			{LineNo: 1, PoID: &poID, ItemID: itemID, UnitID: unitID},
		})
		if err == nil {
			t.Fatalf("expected error when linked receive contains unlinked line")
		}
	})
}

func TestValidateReceiptSourceConsistency_ReceiveSourceNoDB(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	recID := uuid.New()
	itemID := uuid.New()
	unitID := uuid.New()

	t.Run("standalone receipt passes without source", func(t *testing.T) {
		err := s.validateReceiptSourceConsistency(ctx, nil, nil, nil, []model.PurReceiptItem{
			{LineNo: 1, ItemID: itemID, UnitID: unitID},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("sporadic receive linked receipt rejects unlinked line", func(t *testing.T) {
		err := s.validateReceiptSourceConsistency(ctx, nil, &recID, nil, []model.PurReceiptItem{
			{LineNo: 1, ReceiveID: &recID, ItemID: itemID, UnitID: unitID},
		})
		if err == nil {
			t.Fatalf("expected error when receive-linked receipt contains unlinked line")
		}
	})
}
