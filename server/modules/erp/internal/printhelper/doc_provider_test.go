package printhelper

import (
	"context"
	"testing"
	"time"

	printapi "base-admin/modules/print/api"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestNewDocProvider(t *testing.T) {
	type item struct {
		ItemCode string `json:"itemCode"`
		Qty      string `json:"qty"`
	}
	type doc struct {
		BillNo             string          `json:"billNo"`
		BillDate           time.Time       `json:"billDate"`
		DocStatus          string          `json:"docStatus"`
		TotalAmountWithTax decimal.Decimal `json:"totalAmountWithTax"`
		Items              []item          `json:"items"`
	}

	id := uuid.New()
	p := NewDocProvider(
		printapi.BizMeta{
			BizType: "inv.other_out",
			Name:    "其他出库单",
			Module:  "inv",
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "单据编号", Type: printapi.FieldTypeBarcode, Example: "OOT20261230001"},
			},
			Tables: []printapi.TableDef{{
				Key: "items",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
				},
			}},
		},
		func(_ context.Context, gotID uuid.UUID) (string, any, error) {
			return "OOT20261230099", &doc{
				BillNo:             "OOT20261230099",
				BillDate:           time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC),
				DocStatus:          "approved",
				TotalAmountWithTax: decimal.RequireFromString("1234.56"),
				Items:              []item{{ItemCode: "M-001", Qty: "5"}},
			}, nil
		},
	)

	if p.Meta().SampleData == nil {
		t.Fatalf("expected auto-generated sampleData")
	}

	items, err := p.LoadData(context.Background(), printapi.DataReq{IDs: []string{id.String()}})
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	d := items[0].Data
	if d["billDate"] != "2026-12-30" {
		t.Fatalf("expected formatted billDate 2026-12-30, got %v", d["billDate"])
	}
	if d["qrPayload"] != "OOT20261230099" {
		t.Fatalf("expected qrPayload OOT20261230099, got %v", d["qrPayload"])
	}
	if d["totalAmountUpper"] != "壹仟贰佰叁拾肆元伍角陆分" {
		t.Fatalf("unexpected totalAmountUpper: %v", d["totalAmountUpper"])
	}
	if d["statusLabel"] != "已审核" {
		t.Fatalf("expected statusLabel 已审核, got %v", d["statusLabel"])
	}
}
