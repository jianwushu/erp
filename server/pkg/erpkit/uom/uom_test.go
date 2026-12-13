package uom

import (
	"testing"

	"base-admin/pkg/erpkit/money"
)

func TestToBaseAndFromBase(t *testing.T) {
	// 1 箱 = 12 个，2.5 箱 = 30 个
	got, err := ToBase(money.MustParse("2.5"), money.MustParse("12"), 2)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !got.Equal(money.MustParse("30")) {
		t.Fatalf("want 30, got %s", got)
	}

	// 30 个 -> 2.5 箱
	back, err := FromBase(got, money.MustParse("12"), 4)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !back.Equal(money.MustParse("2.5")) {
		t.Fatalf("want 2.5, got %s", back)
	}

	// 非法换算率
	if _, err := ToBase(money.MustParse("1"), money.Zero, 2); err != ErrInvalidRate {
		t.Fatalf("want ErrInvalidRate, got %v", err)
	}
	if _, err := FromBase(money.MustParse("1"), money.MustParse("-1"), 2); err != ErrInvalidRate {
		t.Fatalf("want ErrInvalidRate, got %v", err)
	}
}
