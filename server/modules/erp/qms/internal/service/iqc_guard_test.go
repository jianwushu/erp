package service

import (
	"testing"

	"base-admin/modules/erp/qms/model"
	purapi "base-admin/modules/erp/pur/api"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestIsPassedIQCOrder(t *testing.T) {
	cases := []struct {
		name   string
		status string
		result string
		want   bool
	}{
		{name: "completed pass", status: "COMPLETED", result: "PASS", want: true},
		{name: "completed exempt pass", status: "COMPLETED", result: "EXEMPT_PASS", want: true},
		{name: "completed concession", status: "COMPLETED", result: "CONCESSION", want: true},
		{name: "completed fail", status: "COMPLETED", result: "FAIL", want: false},
		{name: "completed pending", status: "COMPLETED", result: "PENDING", want: false},
		{name: "pending pass", status: "PENDING", result: "PASS", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := isPassedIQCOrder(model.QmsIqcOrder{Status: tc.status, Result: tc.result})
			if got != tc.want {
				t.Fatalf("isPassedIQCOrder(%s, %s) = %v, want %v", tc.status, tc.result, got, tc.want)
			}
		})
	}
}

func TestFindMissingInspectionLines(t *testing.T) {
	itemA := uuid.New()
	itemB := uuid.New()
	itemC := uuid.New()

	lines := []purapi.ReceiptInspectLine{
		{LineNo: 1, ItemID: itemA, ItemCode: "A01", ItemName: "物料A", BatchNo: "LOT-A1", Qty: decimal.NewFromInt(10)},
		{LineNo: 2, ItemID: itemA, ItemCode: "A01", ItemName: "物料A", BatchNo: "LOT-A2", Qty: decimal.NewFromInt(5)},
		{LineNo: 3, ItemID: itemB, ItemCode: "B01", ItemName: "物料B", BatchNo: "", Qty: decimal.NewFromInt(20)},
		{LineNo: 4, ItemID: itemC, ItemCode: "C01", ItemName: "物料C", BatchNo: "LOT-C1", Qty: decimal.NewFromInt(8)},
	}

	orders := []model.QmsIqcOrder{
		// itemA LOT-A1 通过且数量足额
		{ItemID: itemA, LotNo: "LOT-A1", LotQty: decimal.NewFromInt(10), Status: "COMPLETED", Result: "PASS"},
		// itemA LOT-A2 不合格
		{ItemID: itemA, LotNo: "LOT-A2", LotQty: decimal.NewFromInt(5), Status: "COMPLETED", Result: "FAIL"},
		// itemB 无批次，检验单自动生成批次且足额特采放行
		{ItemID: itemB, LotNo: "LOT-202612230001", LotQty: decimal.NewFromInt(20), Status: "COMPLETED", Result: "CONCESSION"},
		// itemC 只有待检单
		{ItemID: itemC, LotNo: "LOT-C1", LotQty: decimal.NewFromInt(8), Status: "PENDING", Result: "PENDING"},
	}

	missing := findMissingInspectionLines(lines, orders)
	if len(missing) != 2 {
		t.Fatalf("expected 2 missing lines, got %d: %+v", len(missing), missing)
	}
	if missing[0].LineNo != 2 || missing[0].BatchNo != "LOT-A2" {
		t.Fatalf("unexpected first missing line: %+v", missing[0])
	}
	if missing[1].LineNo != 4 || missing[1].BatchNo != "LOT-C1" {
		t.Fatalf("unexpected second missing line: %+v", missing[1])
	}
}
