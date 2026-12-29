package service

import (
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeSampleSerialNos(t *testing.T) {
	t.Run("disabled when empty or all blank", func(t *testing.T) {
		got, err := normalizeSampleSerialNos(nil, 3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("expected empty slice, got %v", got)
		}

		got, err = normalizeSampleSerialNos([]string{" ", ""}, 3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("expected empty slice, got %v", got)
		}
	})

	t.Run("valid trimmed serial numbers", func(t *testing.T) {
		got, err := normalizeSampleSerialNos([]string{" SN-001 ", "SN-002", "SN-003", "EXTRA"}, 3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"SN-001", "SN-002", "SN-003"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("rejects missing serial number when enabled", func(t *testing.T) {
		if _, err := normalizeSampleSerialNos([]string{"SN-001", ""}, 2); err == nil {
			t.Fatal("expected error for missing serial number")
		}
		if _, err := normalizeSampleSerialNos([]string{"SN-001"}, 2); err == nil {
			t.Fatal("expected error for insufficient serial numbers")
		}
	})

	t.Run("rejects duplicate serial numbers", func(t *testing.T) {
		_, err := normalizeSampleSerialNos([]string{"SN-001", "SN-001"}, 2)
		if err == nil || !strings.Contains(err.Error(), "重复") {
			t.Fatalf("expected duplicate error, got %v", err)
		}
	})
}
