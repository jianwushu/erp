package service

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"context"
	"testing"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/pur/model"
	"github.com/google/uuid"
)

func TestNormalizeAndValidateReceiptMode(t *testing.T) {
	ctx := context.Background()
	activeSupID := uuid.New()
	inactiveSupID := uuid.New()
	poID := uuid.New()
	receiveID := uuid.New()

	svc := &Service{
		mdm: &stubMDM{
			partners: map[uuid.UUID]*mdmapi.PartnerInfo{
				activeSupID:   {ID: activeSupID, Code: "SUP01", Name: "正式供应商", Status: "active"},
				inactiveSupID: {ID: inactiveSupID, Code: "SUP02", Name: "冻结供应商", Status: mdmapi.PartnerStatusFrozen},
			},
		},
	}

	t.Run("default formal requires supplier", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{}
		if _, _, err := svc.normalizeAndValidateReceiptMode(ctx, &req); err == nil {
			t.Fatalf("expected error when formal receipt has no supplier")
		}
	})

	t.Run("formal with active supplier passes", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{SupplierID: &activeSupID}
		mode, supID, err := svc.normalizeAndValidateReceiptMode(ctx, &req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mode != model.PurchaseModeFormal || supID == nil || *supID != activeSupID {
			t.Fatalf("unexpected result: mode=%s supID=%v", mode, supID)
		}
	})

	t.Run("sporadic rejects direct receipt without receiveId", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{
			PurchaseMode: model.PurchaseModeSporadic,
			PlatformType: "jd",
			ShopName:     "京东自营",
		}
		if _, _, err := svc.normalizeAndValidateReceiptMode(ctx, &req); err == nil {
			t.Fatalf("expected error when sporadic receipt has no source receiveId")
		}
	})

	t.Run("sporadic rejects linked PO", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{
			PurchaseMode: model.PurchaseModeSporadic,
			ReceiveID:    &receiveID,
			OrderID:      &poID,
			PlatformType: "jd",
		}
		if _, _, err := svc.normalizeAndValidateReceiptMode(ctx, &req); err == nil {
			t.Fatalf("expected error when sporadic receipt links PO")
		}
	})

	t.Run("sporadic without supplier requires platform or shop", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{
			PurchaseMode: model.PurchaseModeSporadic,
			ReceiveID:    &receiveID,
		}
		if _, _, err := svc.normalizeAndValidateReceiptMode(ctx, &req); err == nil {
			t.Fatalf("expected error when sporadic receipt lacks supplier, platform and shop")
		}
	})

	t.Run("sporadic without supplier passes with receiveId and platform", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{
			PurchaseMode: model.PurchaseModeSporadic,
			ReceiveID:    &receiveID,
			PlatformType: "jd",
			ShopName:     "京东自营",
		}
		mode, supID, err := svc.normalizeAndValidateReceiptMode(ctx, &req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mode != model.PurchaseModeSporadic || supID != nil {
			t.Fatalf("unexpected result: mode=%s supID=%v", mode, supID)
		}
	})

	t.Run("sporadic with inactive supplier fails", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{
			PurchaseMode: model.PurchaseModeSporadic,
			ReceiveID:    &receiveID,
			SupplierID:   &inactiveSupID,
			PlatformType: "taobao",
		}
		if _, _, err := svc.normalizeAndValidateReceiptMode(ctx, &req); err == nil {
			t.Fatalf("expected error when sporadic receipt uses disabled supplier")
		}
	})

	t.Run("invalid purchase mode fails", func(t *testing.T) {
		req := purtypes.SaveReceiptReq{PurchaseMode: "unknown"}
		if _, _, err := svc.normalizeAndValidateReceiptMode(ctx, &req); err == nil {
			t.Fatalf("expected error for invalid purchaseMode")
		}
	})
}
