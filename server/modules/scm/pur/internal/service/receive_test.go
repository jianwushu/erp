package service

import (
	"context"
	"testing"

	"base-admin/modules/scm/pur/model"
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
		_, _, err := s.normalizeAndValidateReceiveMode(ctx, &SaveReceiveReq{})
		if err == nil {
			t.Fatalf("expected error when formal receive has no supplier")
		}
	})

	t.Run("formal with supplier passes", func(t *testing.T) {
		mode, sid, err := s.normalizeAndValidateReceiveMode(ctx, &SaveReceiveReq{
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
		_, _, err := s.normalizeAndValidateReceiveMode(ctx, &SaveReceiveReq{
			PurchaseMode: model.PurchaseModeSporadic,
			OrderID:      &poID,
			PlatformType: "jd",
		})
		if err == nil {
			t.Fatalf("expected error when sporadic receive links PO")
		}
	})

	t.Run("sporadic without supplier requires platform or shop", func(t *testing.T) {
		_, _, err := s.normalizeAndValidateReceiveMode(ctx, &SaveReceiveReq{
			PurchaseMode: model.PurchaseModeSporadic,
		})
		if err == nil {
			t.Fatalf("expected error when sporadic receive lacks supplier, platform and shop")
		}
	})

	t.Run("sporadic without supplier passes with shop", func(t *testing.T) {
		mode, sid, err := s.normalizeAndValidateReceiveMode(ctx, &SaveReceiveReq{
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
