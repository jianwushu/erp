package service

import (
	"context"
	"testing"
	"time"

	"base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/bill/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

func TestContractCodeRuleDefaultsAndFormat(t *testing.T) {
	if !isValidCodeRuleType(RuleCodeContract) {
		t.Fatalf("expected %s to be a valid code rule type", RuleCodeContract)
	}
	rule := defaultRuleForBillType(RuleCodeContract)
	if rule.Prefix != "ZCW" || rule.DateFmt != "yyyyMMdd" || rule.SeqLen != 3 || rule.ResetPolicy != ResetDay {
		t.Fatalf("unexpected default contract code rule: %+v", rule)
	}
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, time.Local)
	got := FormatBillCode(rule.Prefix, rule.DateFmt, rule.SeqLen, 1, now, nil)
	if got != "ZCW20261222001" {
		t.Fatalf("FormatBillCode = %q, want ZCW20261222001", got)
	}
	got1000 := FormatBillCode(rule.Prefix, rule.DateFmt, rule.SeqLen, 1000, now, nil)
	if got1000 != "ZCW202612221000" {
		t.Fatalf("FormatBillCode(1000) = %q, want ZCW202612221000", got1000)
	}
}

func TestIsTerminalStatus(t *testing.T) {
	cases := []struct {
		name      string
		status    string
		docStatus string
		closed    bool
		want      bool
	}{
		{name: "draft", status: string(docstate.StatusDraft), docStatus: docstate.Draft, want: false},
		{name: "approved", status: string(docstate.StatusApproved), docStatus: docstate.Approved, want: false},
		{name: "in_progress", status: string(docstate.StatusInProgress), docStatus: docstate.Approved, want: false},
		{name: "done", status: string(docstate.StatusDone), docStatus: docstate.Approved, want: true},
		{name: "closed_status", status: string(docstate.StatusClosed), docStatus: docstate.Approved, want: true},
		{name: "closed_flag", status: string(docstate.StatusApproved), docStatus: docstate.Approved, closed: true, want: true},
		{name: "voided_status", status: string(docstate.StatusVoided), docStatus: docstate.Voided, want: true},
		{name: "voided_doc_status", status: "", docStatus: docstate.Voided, want: true},
	}
	for _, tc := range cases {
		if got := isTerminalStatus(tc.status, tc.docStatus, tc.closed); got != tc.want {
			t.Errorf("%s: isTerminalStatus(%q, %q, %v) = %v, want %v", tc.name, tc.status, tc.docStatus, tc.closed, got, tc.want)
		}
	}
}

func TestAllowedBillTypePrefixes(t *testing.T) {
	sc := &authz.Scope{
		Permissions: map[string]struct{}{
			"pur:order:list":    {},
			"bill:voucher:list": {},
		},
	}
	got := allowedBillTypePrefixes(sc)
	if len(got) != 1 || got[0] != "pur_" {
		t.Fatalf("allowedBillTypePrefixes = %v, want [pur_]", got)
	}
}

func TestVoucherPermHierarchyAndDeleteRules(t *testing.T) {
	svc := New()
	uidA := uuid.New()
	uidB := uuid.New()

	ctxWith := func(uid uuid.UUID, isAdmin bool, perms ...string) context.Context {
		pm := make(map[string]struct{}, len(perms))
		for _, p := range perms {
			pm[p] = struct{}{}
		}
		ctx := auth.IntoCtx(context.Background(), &auth.Identity{UserID: uid, Username: "tester"})
		return authz.IntoCtx(ctx, &authz.Scope{
			UserID:      uid,
			IsAdmin:     isAdmin,
			Permissions: pm,
		})
	}

	// 1. 仅具备单据内上传权：不能在外部台账编辑，但在详情页可编辑本人可见记录，且仅可删本人待补传/未关联记录
	ctxUploadOnly := ctxWith(uidA, false, "bill:attachment:upload")
	if hasVoucherEditPerm(ctxUploadOnly) {
		t.Fatalf("expected upload-only user not to have ledger edit perm")
	}
	if !hasVoucherAnyWritePerm(ctxUploadOnly) {
		t.Fatalf("expected upload-only user to have bill write perm")
	}
	vOwnPending := &model.BillVoucher{Status: model.VoucherStatusPendingFile, UploadedBy: &uidA}
	vOtherArchived := &model.BillVoucher{Status: model.VoucherStatusArchived, UploadedBy: &uidB}
	if !svc.canDeleteVoucher(ctxUploadOnly, vOwnPending, nil, false) {
		t.Fatalf("expected uploader to delete own pending voucher")
	}
	if svc.canDeleteVoucher(ctxUploadOnly, vOtherArchived, nil, false) {
		t.Fatalf("expected upload-only user cannot delete other's archived voucher")
	}
	dtoLedger := svc.buildVoucherDTO(ctxUploadOnly, vOwnPending, nil, "", true, true)
	if dtoLedger.CanEdit || dtoLedger.CanUploadFile {
		t.Fatalf("expected upload-only user to be read-only in ledger view, got canEdit=%v canUploadFile=%v", dtoLedger.CanEdit, dtoLedger.CanUploadFile)
	}
	dtoDetail := svc.buildVoucherDTO(ctxUploadOnly, vOwnPending, nil, "pur_order", true, false)
	if !dtoDetail.CanEdit || !dtoDetail.CanUploadFile {
		t.Fatalf("expected upload-only user to edit in bill detail view when in scope")
	}
	dtoDetailOutOfScope := svc.buildVoucherDTO(ctxUploadOnly, vOtherArchived, nil, "pur_order", false, false)
	if dtoDetailOutOfScope.CanEdit || dtoDetailOutOfScope.CanDelete || dtoDetailOutOfScope.CanVoid {
		t.Fatalf("expected out-of-scope voucher in bill detail view to be strictly read-only")
	}

	// 2. 具备外部台账编辑/删除权：同时覆盖台账与单据详情页，权限高于单据内附件权限
	ctxLedgerMgr := ctxWith(uidA, false, "bill:voucher:list", "bill:voucher:edit", "bill:voucher:delete")
	if !hasVoucherEditPerm(ctxLedgerMgr) || !hasVoucherDeletePerm(ctxLedgerMgr) || !hasVoucherManagePerm(ctxLedgerMgr) {
		t.Fatalf("expected ledger manager to have edit/delete/manage perms")
	}
	dtoMgrLedger := svc.buildVoucherDTO(ctxLedgerMgr, vOtherArchived, nil, "", true, true)
	if !dtoMgrLedger.CanEdit || !dtoMgrLedger.CanDelete || !dtoMgrLedger.CanVoid {
		t.Fatalf("expected ledger manager to edit/delete/void unlocked voucher in ledger view")
	}
	// 锁定态仍需 override
	if svc.canDeleteVoucher(ctxLedgerMgr, vOtherArchived, nil, true) {
		t.Fatalf("expected locked voucher cannot be deleted without override perm")
	}
	ctxOverride := ctxWith(uidA, false, "bill:voucher:delete", "bill:voucher:override")
	if !svc.canDeleteVoucher(ctxOverride, vOtherArchived, nil, true) {
		t.Fatalf("expected override+delete user to delete locked voucher")
	}
}

type countingSourceProvider struct {
	calls int
	sum   *api.DocSummary
}

func (c *countingSourceProvider) LockLines(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]api.SourceLineInfo, error) {
	return nil, nil
}
func (c *countingSourceProvider) Writeback(_ context.Context, _ []api.WritebackItem) error {
	return nil
}
func (c *countingSourceProvider) Summary(_ context.Context, _ uuid.UUID) (*api.DocSummary, error) {
	c.calls++
	return c.sum, nil
}

func TestBuildVoucherDTOCachedDeduplicatesBillLookups(t *testing.T) {
	svc := New()
	billID := uuid.New()
	src := &countingSourceProvider{
		sum: &api.DocSummary{
			BillType:  billtype.PurOrder,
			BillID:    billID.String(),
			BillNo:    "PO-20261229-001",
			Status:    string(docstate.StatusApproved),
			DocStatus: docstate.Approved,
		},
	}
	svc.RegisterSource(billtype.PurOrder, src)

	uid := uuid.New()
	ctx := auth.IntoCtx(context.Background(), &auth.Identity{UserID: uid, Username: "u1"})
	ctx = authz.IntoCtx(ctx, &authz.Scope{
		UserID: uid,
		Permissions: map[string]struct{}{
			"bill:attachment:upload": {},
		},
	})

	refs := []model.BillVoucherRef{
		{ID: uuid.New(), BillType: billtype.PurOrder, BillID: billID, BillNo: "PO-20261229-001"},
	}
	v1 := &model.BillVoucher{Status: model.VoucherStatusArchived, UploadedBy: &uid}
	v2 := &model.BillVoucher{Status: model.VoucherStatusPendingFile, UploadedBy: &uid}

	cache := make(map[billRefKey]billLockState)
	_ = svc.buildVoucherDTOCached(ctx, v1, refs, "", true, false, cache)
	_ = svc.buildVoucherDTOCached(ctx, v2, refs, "", true, false, cache)

	if src.calls != 1 {
		t.Fatalf("expected Summary to be called exactly once with lockCache, got %d", src.calls)
	}
}
