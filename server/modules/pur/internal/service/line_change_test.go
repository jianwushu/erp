package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSummarizeLineChanges(t *testing.T) {
	if got := summarizeLineChanges(nil); got.Status != LineChangeNone || got.Count != 0 {
		t.Fatalf("expected none for empty history, got %+v", got)
	}

	recs := []lineChangeRecord{
		{ChangeID: uuid.New(), ChangeBillNo: "POC0002", ChangeSeq: 2, ChangeType: LineChangeCancel},
		{ChangeID: uuid.New(), ChangeBillNo: "POC0001", ChangeSeq: 1, ChangeType: LineChangeModify},
	}
	got := summarizeLineChanges(recs)
	if got.Status != LineChangeCancel || got.BillNo != "POC0002" || got.Seq != 2 || got.Count != 2 {
		t.Fatalf("unexpected summary: %+v", got)
	}
}

func TestSortLineChanges(t *testing.T) {
	now := time.Now()
	recs := []lineChangeRecord{
		{ChangeID: uuid.New(), ChangeSeq: 1, LineNo: 1, CreatedAt: now},
		{ChangeID: uuid.New(), ChangeSeq: 2, LineNo: 1, CreatedAt: now},
		{ChangeID: uuid.New(), ChangeSeq: 2, LineNo: 3, CreatedAt: now.Add(time.Second)},
		{ChangeID: uuid.New(), ChangeSeq: 2, LineNo: 2, CreatedAt: now},
	}
	sortLineChanges(recs)
	want := []int{3, 2, 1, 1}
	for i, w := range want {
		if recs[i].LineNo != w {
			t.Fatalf("index %d expected lineNo %d, got %d", i, w, recs[i].LineNo)
		}
	}
	if recs[0].ChangeSeq != 2 || recs[3].ChangeSeq != 1 {
		t.Fatalf("expected change seq desc order, got %+v", recs)
	}
}

func TestDedupeLineChanges(t *testing.T) {
	changeID := uuid.New()
	recs := []lineChangeRecord{
		{ChangeID: changeID, ChangeSeq: 2},
		{ChangeID: changeID, ChangeSeq: 2},
		{ChangeID: uuid.New(), ChangeSeq: 1},
	}
	out := dedupeLineChanges(recs)
	if len(out) != 2 {
		t.Fatalf("expected 2 records after dedupe, got %d", len(out))
	}
}

func TestLineChangeViewFormatsDates(t *testing.T) {
	oldDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newDate := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	rec := lineChangeRecord{
		ChangeType:      LineChangeModify,
		OldExpectedDate: &oldDate,
		NewExpectedDate: &newDate,
		OldPrice:        d("10"),
		NewPrice:        d("12"),
	}
	view := rec.toView()
	if view.OldExpectedDate != "2026-12-01" || view.NewExpectedDate != "2026-12-20" {
		t.Fatalf("unexpected date format: %+v", view)
	}
	if view.OldPrice == nil || !view.OldPrice.Equal(d("10")) || view.NewPrice == nil || !view.NewPrice.Equal(d("12")) {
		t.Fatalf("unexpected price mapping: %+v", view)
	}
}
