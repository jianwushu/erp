package service

import (
	"testing"

	"base-admin/modules/bill/api"
)

func TestSummarizeReconcileChecks_AllPassed(t *testing.T) {
	items := []api.ReconcileCheckResult{
		{Code: "I1", Module: "inv", Status: ReconcileStatusPassed, DiffCount: 0},
		{Code: "I2", Module: "inv", Status: ReconcileStatusPassed, DiffCount: 0},
		{Code: "I10", Module: "fin", Status: ReconcileStatusPassed, DiffCount: 0},
	}
	total, passed, diffs, status := SummarizeReconcileChecks(items)
	if total != 3 || passed != 3 || diffs != 0 || status != ReconcileStatusPassed {
		t.Fatalf("unexpected summary: total=%d passed=%d diffs=%d status=%s", total, passed, diffs, status)
	}
}

func TestSummarizeReconcileChecks_WithDiffsAndErrors(t *testing.T) {
	items := []api.ReconcileCheckResult{
		{Code: "I1", Module: "inv", Status: ReconcileStatusPassed, DiffCount: 0},
		{Code: "I4_PUR", Module: "pur", Status: ReconcileStatusFailed, DiffCount: 3},
		{Code: "I10", Module: "fin", Status: ReconcileStatusFailed, DiffCount: 0, Error: "db timeout"},
	}
	total, passed, diffs, status := SummarizeReconcileChecks(items)
	if total != 3 || passed != 1 || diffs != 4 || status != ReconcileStatusFailed {
		t.Fatalf("unexpected summary: total=%d passed=%d diffs=%d status=%s", total, passed, diffs, status)
	}
}
