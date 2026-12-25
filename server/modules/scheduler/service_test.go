package scheduler

import (
	"strings"
	"testing"
	"time"

	"base-admin/pkg/appkit/ext"
	"github.com/google/uuid"
)

func TestAdvisoryLockIDIncludesTenant(t *testing.T) {
	t1 := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	t2 := uuid.MustParse("00000000-0000-7000-8000-000000000002")
	if advisoryLockID(t1, "demo.job") == advisoryLockID(t2, "demo.job") {
		t.Fatalf("expected different lock ids for different tenants")
	}
	if advisoryLockID(t1, "demo.job") != advisoryLockID(t1, "demo.job") {
		t.Fatalf("expected deterministic lock id for same tenant and job")
	}
}

func TestNormalizeJobDefaults(t *testing.T) {
	job := normalizeJob(ext.Job{Key: "demo.job"})
	if job.Name != "demo.job" {
		t.Fatalf("expected name fallback to key, got %q", job.Name)
	}
	if job.Scope != ext.JobScopeTenant {
		t.Fatalf("expected default scope tenant, got %q", job.Scope)
	}
	if jobTimeoutSec(job) != DefaultTimeoutSec {
		t.Fatalf("expected default timeout %d, got %d", DefaultTimeoutSec, jobTimeoutSec(job))
	}
}

func TestResolveTimeoutSec(t *testing.T) {
	job := normalizeJob(ext.Job{Key: "demo.job", Timeout: 2 * time.Minute})
	sec, err := resolveTimeoutSec(job, 0)
	if err != nil || sec != 120 {
		t.Fatalf("expected job default 120, got %d err=%v", sec, err)
	}
	if _, err := resolveTimeoutSec(job, MaxTimeoutSec+1); err == nil {
		t.Fatalf("expected invalid timeout error")
	}
}

func TestNormalizeParams(t *testing.T) {
	job := normalizeJob(ext.Job{
		Key: "demo.job",
		Params: []ext.JobParam{
			{Key: "days", Label: "天数", Type: "number", Default: 7},
			{Key: "mode", Label: "模式", Type: "select", Required: true, Options: []ext.JobParamOption{
				{Label: "快速", Value: "fast"},
				{Label: "完整", Value: "full"},
			}},
			{Key: "dryRun", Label: "演练", Type: "boolean"},
		},
	})

	out, err := normalizeParams(job, map[string]any{"mode": "fast"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["days"] != float64(7) {
		t.Fatalf("expected default days=7, got %#v", out["days"])
	}
	if out["mode"] != "fast" {
		t.Fatalf("expected mode=fast, got %#v", out["mode"])
	}
	if _, exists := out["dryRun"]; exists {
		t.Fatalf("optional param without value should be omitted")
	}

	if _, err := normalizeParams(job, map[string]any{}); err == nil {
		t.Fatalf("expected required param error")
	}
	if _, err := normalizeParams(job, map[string]any{"mode": "invalid"}); err == nil {
		t.Fatalf("expected select option validation error")
	}
	if _, err := normalizeParams(job, map[string]any{"mode": "fast", "unknown": 1}); err == nil {
		t.Fatalf("expected unknown param error")
	}
	if _, err := normalizeParams(job, map[string]any{"mode": "fast", "days": "not-number"}); err == nil {
		t.Fatalf("expected number type error")
	}
	if _, err := normalizeParams(job, map[string]any{"mode": "fast", "note": strings.Repeat("x", maxParamsBytes)}); err == nil {
		t.Fatalf("expected oversized params error")
	}
}
