package service

import (
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeSerialInputs(t *testing.T) {
	longSN := strings.Repeat("A", 81)
	raw := []string{
		"SN001, SN002；SN003\nSN001",
		"  SN004\tSN002 ",
		"",
		longSN,
	}
	cleaned, dups, invalid := normalizeSerialInputs(raw)
	if len(cleaned) != 4 {
		t.Fatalf("expected 4 unique serials, got %d (%v)", len(cleaned), cleaned)
	}
	if dups != 2 {
		t.Fatalf("expected 2 duplicates, got %d", dups)
	}
	if invalid != 1 {
		t.Fatalf("expected 1 invalid, got %d", invalid)
	}
}

func TestParseSerialsFromCSVAndText(t *testing.T) {
	csvData := "\uFEFF序列号,备注\nSN-1001,ok\nSN-1002,ok\n"
	got, err := parseSerialsFromCSV(strings.NewReader(csvData))
	if err != nil {
		t.Fatalf("parseSerialsFromCSV failed: %v", err)
	}
	if len(got) != 2 || got[0] != "SN-1001" || got[1] != "SN-1002" {
		t.Fatalf("unexpected csv serials: %v", got)
	}

	txtData := "SN\nSN-2001\nSN-2002,SN-2003\n"
	rawTxt, err := parseSerialsFromText(strings.NewReader(txtData))
	if err != nil {
		t.Fatalf("parseSerialsFromText failed: %v", err)
	}
	cleaned, _, _ := normalizeSerialInputs(rawTxt)
	if len(cleaned) != 3 {
		t.Fatalf("expected 3 serials from txt, got %d (%v)", len(cleaned), cleaned)
	}
}

func TestNormalizeSerialInputsLarge100K(t *testing.T) {
	const n = 100000
	raw := make([]string, n)
	for i := 0; i < n; i++ {
		raw[i] = fmt.Sprintf("SN2026%07d", i+1)
	}
	cleaned, dups, invalid := normalizeSerialInputs(raw)
	if len(cleaned) != n || dups != 0 || invalid != 0 {
		t.Fatalf("unexpected 100k result: len=%d dups=%d invalid=%d", len(cleaned), dups, invalid)
	}
}
