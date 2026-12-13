package service

import (
	"context"
	"errors"
	"testing"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"

	"github.com/google/uuid"
)

func TestBizHandlerRegistryAndErrorPropagation(t *testing.T) {
	svc := New(nil)

	var approvedCalled, rejectedCalled, withdrawnCalled bool
	var defaultCalled bool

	if !wfapi.RegisterBizHandler(svc, "purchase_order", wfapi.BizHandlerFunc{
		Approved: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			approvedCalled = true
			if ev.BizType != "purchase_order" || ev.Status != wfapi.StatusApproved {
				t.Errorf("unexpected approved event: %+v", ev)
			}
			return nil
		},
		Rejected: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			rejectedCalled = true
			return errors.New("biz reject failed")
		},
		Withdrawn: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			withdrawnCalled = true
			return nil
		},
	}) {
		t.Fatal("expected RegisterBizHandler to return true")
	}

	if !wfapi.RegisterDefaultBizHandler(svc, wfapi.BizHandlerFunc{
		Approved: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			defaultCalled = true
			return nil
		},
	}) {
		t.Fatal("expected RegisterDefaultBizHandler to return true")
	}

	// 非 workflow 网关应安全返回 false
	if wfapi.RegisterBizHandler(struct{}{}, "x", wfapi.NoopBizHandler{}) {
		t.Fatal("expected RegisterBizHandler on non-registry to return false")
	}

	bizID := uuid.New()
	inst := &model.WfInstance{
		BizType:  "purchase_order",
		BizID:    &bizID,
		FormData: model.JSONMap{"amount": 1000},
	}

	if err := svc.invokeBizHandler(context.Background(), inst, wfapi.StatusApproved, "ok"); err != nil {
		t.Fatalf("unexpected error on approved: %v", err)
	}
	if !approvedCalled {
		t.Fatal("expected OnApproved to be called")
	}

	if err := svc.invokeBizHandler(context.Background(), inst, wfapi.StatusRejected, "no"); err == nil || err.Error() != "biz reject failed" {
		t.Fatalf("expected error propagation from OnRejected, got %v", err)
	}
	if !rejectedCalled {
		t.Fatal("expected OnRejected to be called")
	}

	if err := svc.invokeBizHandler(context.Background(), inst, wfapi.StatusWithdrawn, "cancel"); err != nil {
		t.Fatalf("unexpected error on withdrawn: %v", err)
	}
	if !withdrawnCalled {
		t.Fatal("expected OnWithdrawn to be called")
	}

	// 未单独注册的 bizType 走 default handler
	other := &model.WfInstance{BizType: "sales_order"}
	if err := svc.invokeBizHandler(context.Background(), other, wfapi.StatusApproved, ""); err != nil {
		t.Fatalf("unexpected error on default handler: %v", err)
	}
	if !defaultCalled {
		t.Fatal("expected default handler to be called")
	}
}

func TestApproverResolverRegistry(t *testing.T) {
	svc := New(nil)
	uid := uuid.New()

	if !wfapi.RegisterApproverResolver(svc, "warehouse_owner", func(ctx context.Context, formData map[string]any, initiatorID uuid.UUID) ([]uuid.UUID, error) {
		return []uuid.UUID{uid}, nil
	}) {
		t.Fatal("expected RegisterApproverResolver to return true")
	}

	fn, ok := svc.getApproverResolver("warehouse_owner")
	if !ok || fn == nil {
		t.Fatal("expected resolver to be found")
	}
	got, err := fn(context.Background(), nil, uuid.Nil)
	if err != nil || len(got) != 1 || got[0] != uid {
		t.Fatalf("unexpected resolver result: %v err=%v", got, err)
	}

	if wfapi.RegisterApproverResolver(struct{}{}, "k", fn) {
		t.Fatal("expected RegisterApproverResolver on non-registry to return false")
	}
}
