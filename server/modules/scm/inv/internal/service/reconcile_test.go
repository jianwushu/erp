package service

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestDiffDecimalMaps_ZeroDiff(t *testing.T) {
	exp := map[string]decimal.Decimal{
		"dim-a": decimal.RequireFromString("10.500000"),
		"dim-b": decimal.RequireFromString("0"),
	}
	act := map[string]decimal.Decimal{
		"dim-a": decimal.RequireFromString("10.5"),
	}
	cnt, samples := DiffDecimalMaps(exp, act, "现存量")
	if cnt != 0 || len(samples) != 0 {
		t.Fatalf("expected 0 diff, got cnt=%d samples=%+v", cnt, samples)
	}
}

func TestDiffDecimalMaps_DetectBothSides(t *testing.T) {
	exp := map[string]decimal.Decimal{
		"dim-a": decimal.RequireFromString("100"),
		"dim-b": decimal.RequireFromString("50"),
	}
	act := map[string]decimal.Decimal{
		"dim-a": decimal.RequireFromString("95"),
		"dim-c": decimal.RequireFromString("20"),
	}
	cnt, samples := DiffDecimalMaps(exp, act, "现存量")
	if cnt != 3 || len(samples) != 3 {
		t.Fatalf("expected 3 diffs, got cnt=%d samples=%+v", cnt, samples)
	}
}
