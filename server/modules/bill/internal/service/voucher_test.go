package service

import (
	"testing"
	"time"

	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/docstate"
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
