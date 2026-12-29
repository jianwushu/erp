package service

import (
	"context"
	"errors"
	"testing"

	mdmapi "base-admin/modules/erp/mdm/api"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/modules/erp/pur/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type stubInspectMDM struct {
	mdmapi.Service
	items map[uuid.UUID]mdmapi.ItemInfo
}

func (m *stubInspectMDM) GetItems(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.ItemInfo, error) {
	out := make(map[uuid.UUID]mdmapi.ItemInfo, len(ids))
	for _, id := range ids {
		if info, ok := m.items[id]; ok {
			out[id] = info
		}
	}
	return out, nil
}

func TestCheckReceiptInspection(t *testing.T) {
	itemNeed := uuid.New()
	itemExempt := uuid.New()
	receiptID := uuid.New()

	svc := New(&stubInspectMDM{
		items: map[uuid.UUID]mdmapi.ItemInfo{
			itemNeed:   {ID: itemNeed, ItemCode: "M-001", ItemName: "待检件", NeedInspect: true},
			itemExempt: {ID: itemExempt, ItemCode: "M-002", ItemName: "免检件", NeedInspect: false},
		},
	}, nil, nil)

	head := model.PurReceipt{BillNo: "GRN-001"}
	head.ID = receiptID

	t.Run("exempt items bypass guard", func(t *testing.T) {
		called := false
		svc.RegisterReceiptInspectGuard(func(_ context.Context, _ uuid.UUID, _ string, _ []purapi.ReceiptInspectLine) error {
			called = true
			return errors.New("should not be called")
		})
		err := svc.checkReceiptInspection(context.Background(), head, []model.PurReceiptItem{
			{LineNo: 1, ItemID: itemExempt, Qty: decimal.NewFromInt(5)},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if called {
			t.Fatalf("guard should not be called when all items are exempt")
		}
	})

	t.Run("need_inspect items forwarded to guard and error blocks approval", func(t *testing.T) {
		wantErr := errors.New("missing passed iqc order")
		var gotLines []purapi.ReceiptInspectLine
		svc.RegisterReceiptInspectGuard(func(_ context.Context, gotID uuid.UUID, gotNo string, lines []purapi.ReceiptInspectLine) error {
			if gotID != receiptID || gotNo != "GRN-001" {
				t.Fatalf("unexpected receipt id/no: %s / %s", gotID, gotNo)
			}
			gotLines = lines
			return wantErr
		})
		err := svc.checkReceiptInspection(context.Background(), head, []model.PurReceiptItem{
			{LineNo: 1, ItemID: itemExempt, Qty: decimal.NewFromInt(5)},
			{LineNo: 2, ItemID: itemNeed, BatchNo: " B-01 ", Qty: decimal.NewFromInt(12)},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected error %v, got %v", wantErr, err)
		}
		if len(gotLines) != 1 || gotLines[0].LineNo != 2 || gotLines[0].ItemID != itemNeed || gotLines[0].BatchNo != "B-01" {
			t.Fatalf("unexpected inspect lines: %+v", gotLines)
		}
	})
}
