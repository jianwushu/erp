package service

import (
	"testing"
	"time"

	"base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/bill/model"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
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

func TestToReconcileLogListItem(t *testing.T) {
	id := uuid.New()
	now := time.Now()
	rec := &model.BillReconcileLog{
		BaseModel:    pgdb.BaseModel{ID: id},
		RunNo:        "REC202612290001",
		TriggerType:  ReconcileTriggerManual,
		Status:       ReconcileStatusPassed,
		TotalChecks:  10,
		PassedChecks: 10,
		DiffCount:    0,
		DurationMs:   128,
		StartedAt:    now,
		FinishedAt:   now,
	}
	item := toReconcileLogListItem(rec)
	if item.ID != id || item.RunNo != rec.RunNo || item.TotalChecks != 10 || item.DurationMs != 128 {
		t.Fatalf("unexpected list item: %+v", item)
	}
}
