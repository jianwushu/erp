package service

import (
	"strings"
	"testing"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/inv/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestEvalQtyCandidate(t *testing.T) {
	whID := uuid.New()
	itemID := uuid.New()
	item := mdmapi.ItemInfo{
		ID:          itemID,
		ItemCode:    "MAT-001",
		ItemName:    "螺丝 M4",
		NeedStock:   true,
		SafetyStock: decimal.NewFromInt(100),
		MinStock:    decimal.NewFromInt(20),
		MaxStock:    decimal.NewFromInt(500),
	}

	t.Run("below_safety_warn", func(t *testing.T) {
		rule := model.InvAlertRule{AlertType: model.AlertTypeBelowSafety}
		cand, hit := evalQtyCandidate(rule, whID, "主仓", item, decimal.NewFromInt(80), decimal.NewFromInt(10), decimal.NewFromInt(50))
		if !hit {
			t.Fatal("expected hit below_safety")
		}
		if cand.Level != model.AlertLevelWarn {
			t.Fatalf("expected warn, got %s", cand.Level)
		}
		if !cand.CurrentQty.Equal(decimal.NewFromInt(70)) {
			t.Fatalf("expected avail 70, got %s", cand.CurrentQty)
		}
		// 含在途时 70+50=120 >= 100，不应命中
		rule.IncludeInTransit = true
		if _, hit2 := evalQtyCandidate(rule, whID, "主仓", item, decimal.NewFromInt(80), decimal.NewFromInt(10), decimal.NewFromInt(50)); hit2 {
			t.Fatal("expected not hit when in_transit included")
		}
	})

	t.Run("below_safety_zero_escalates_to_urgent", func(t *testing.T) {
		rule := model.InvAlertRule{AlertType: model.AlertTypeBelowSafety}
		cand, hit := evalQtyCandidate(rule, whID, "主仓", item, decimal.NewFromInt(10), decimal.NewFromInt(10), decimal.Zero)
		if !hit || cand.Level != model.AlertLevelUrgent {
			t.Fatalf("expected urgent when avail <= 0, got hit=%v level=%s", hit, cand.Level)
		}
	})

	t.Run("below_min_urgent", func(t *testing.T) {
		rule := model.InvAlertRule{AlertType: model.AlertTypeBelowMin}
		cand, hit := evalQtyCandidate(rule, whID, "主仓", item, decimal.NewFromInt(15), decimal.Zero, decimal.Zero)
		if !hit || cand.Level != model.AlertLevelUrgent {
			t.Fatalf("expected urgent below_min, got hit=%v level=%s", hit, cand.Level)
		}
	})

	t.Run("above_max_warn", func(t *testing.T) {
		rule := model.InvAlertRule{AlertType: model.AlertTypeAboveMax}
		cand, hit := evalQtyCandidate(rule, whID, "主仓", item, decimal.NewFromInt(620), decimal.Zero, decimal.Zero)
		if !hit || cand.Level != model.AlertLevelWarn {
			t.Fatalf("expected warn above_max, got hit=%v level=%s", hit, cand.Level)
		}
		if !cand.SuggestQty.Equal(decimal.NewFromInt(120)) {
			t.Fatalf("expected excess 120, got %s", cand.SuggestQty)
		}
	})
}

func TestRuleMatches(t *testing.T) {
	whA, whB := uuid.New(), uuid.New()
	catA, catB := uuid.New(), uuid.New()
	itemA := mdmapi.ItemInfo{ID: uuid.New(), CategoryID: &catA}

	if !ruleMatches(model.InvAlertRule{}, whA, itemA) {
		t.Fatal("global rule should match")
	}
	if ruleMatches(model.InvAlertRule{WarehouseID: &whB}, whA, itemA) {
		t.Fatal("mismatched warehouse should not match")
	}
	if ruleMatches(model.InvAlertRule{CategoryID: &catB}, whA, itemA) {
		t.Fatal("mismatched category should not match")
	}
	if !ruleMatches(model.InvAlertRule{WarehouseID: &whA, CategoryID: &catA}, whA, itemA) {
		t.Fatal("exact warehouse + category should match")
	}
}

func TestBuildCandidateSummary(t *testing.T) {
	list := make([]alertCandidate, 7)
	for i := range list {
		list[i] = alertCandidate{AlertType: model.AlertTypeBelowSafety, Message: "msg"}
	}
	s := buildCandidateSummary(list, 5)
	if !strings.Contains(s, "共 7 项") {
		t.Fatalf("expected truncated summary with total count, got %s", s)
	}
}
