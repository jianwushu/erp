package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	invapi "base-admin/modules/scm/inv/api"
)

func TestCheckDuplicateBatchLinesInDoc(t *testing.T) {
	itemA := uuid.New()
	itemB := uuid.New()

	t.Run("distinct batches and empty batches pass", func(t *testing.T) {
		lines := []invapi.BatchCheckLine{
			{LineNo: 1, ItemID: itemA, BatchNo: "B001"},
			{LineNo: 2, ItemID: itemA, BatchNo: "B002"},
			{LineNo: 3, ItemID: itemB, BatchNo: "B001"}, // 不同物料允许相同批次号
			{LineNo: 4, ItemID: itemA, BatchNo: ""},
		}
		valid, err := checkDuplicateBatchLinesInDoc(lines)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(valid) != 3 {
			t.Fatalf("expected 3 valid lines, got %d", len(valid))
		}
	})

	t.Run("duplicate batch for same item rejected", func(t *testing.T) {
		lines := []invapi.BatchCheckLine{
			{LineNo: 1, ItemID: itemA, BatchNo: " B001 "},
			{LineNo: 2, ItemID: itemB, BatchNo: "B001"},
			{LineNo: 3, ItemID: itemA, BatchNo: "B001"},
		}
		_, err := checkDuplicateBatchLinesInDoc(lines)
		if err == nil {
			t.Fatalf("expected duplicate batch error, got nil")
		}
		if !strings.Contains(err.Error(), "B001") {
			t.Fatalf("expected error to mention batch no, got: %v", err)
		}
	})
}
