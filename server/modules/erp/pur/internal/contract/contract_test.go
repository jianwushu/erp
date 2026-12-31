package contract

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"time"
)

func extractDocumentXML(t *testing.T, docx []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatalf("open generated docx zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open word/document.xml: %v", err)
			}
			raw, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatalf("read word/document.xml: %v", err)
			}
			// 验证生成的 XML 语法合法
			dec := xml.NewDecoder(bytes.NewReader(raw))
			for {
				if _, err := dec.Token(); err != nil {
					if err == io.EOF {
						break
					}
					t.Fatalf("generated word/document.xml is invalid XML: %v", err)
				}
			}
			return string(raw)
		}
	}
	t.Fatalf("word/document.xml not found in generated docx")
	return ""
}

func TestRenderOrderContract_FullData(t *testing.T) {
	data := OrderContractData{
		ContractNo:     "HT20261230001",
		SignDate:       time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC),
		SupplierName:   "华东精密机电 & 配件有限公司",
		ProductSummary: "304不锈钢螺栓、防松垫片",
		Items: []OrderContractItem{
			{
				LineNo:        1,
				Model:         "304不锈钢螺栓",
				Spec:          "M8*30 <A级>",
				Qty:           "100套",
				PriceWithTax:  "75.33",
				AmountWithTax: "7533.00",
				ExpectedDate:  "2027-01-10",
			},
			{
				LineNo:        2,
				Model:         "防松垫片",
				Spec:          "M8",
				Qty:           "50盒",
				PriceWithTax:  "75.34",
				AmountWithTax: "3767.00",
				ExpectedDate:  "2027-01-12",
			},
		},
		TotalQty:           "150",
		TotalAmountWithTax: "11300.00",
		TotalAmountUpper:   "壹万壹仟叁佰元整",
		BankName:           "中国工商银行苏州园区支行",
		BankAccount:        "6222021001122334455",
	}

	docx, err := RenderOrderContract(data)
	if err != nil {
		t.Fatalf("RenderOrderContract failed: %v", err)
	}
	docXML := extractDocumentXML(t, docx)

	mustContain := []string{
		"HT20261230001",
		"2026",
		"12",
		"30",
		"华东精密机电 &amp; 配件有限公司",
		"304不锈钢螺栓、防松垫片",
		"M8*30 &lt;A级&gt;",
		"100套",
		"7533.00",
		"2027-01-10",
		"合计",
		"11300.00",
		"壹万壹仟叁佰元整",
		"中国工商银行苏州园区支行",
		"6222021001122334455",
		"____________  ",
		"____________________",
	}
	for _, want := range mustContain {
		if !strings.Contains(docXML, want) {
			t.Errorf("expected generated document.xml to contain %q", want)
		}
	}
	// 2 条明细 -> 表头(1) + 明细(2) + 合计(1) = 4 行
	tblStart := strings.Index(docXML, "<w:tbl>")
	tblEnd := tblStart + strings.Index(docXML[tblStart:], "</w:tbl>") + len("</w:tbl>")
	if gotRows := len(extractTopLevelTags(docXML[tblStart:tblEnd], "w:tr")); gotRows != 4 {
		t.Errorf("expected 4 rows in items table for 2 items, got %d", gotRows)
	}
}

func TestRenderOrderContract_ManyItemsAndEmptyOptional(t *testing.T) {
	items := make([]OrderContractItem, 5)
	for i := range items {
		items[i] = OrderContractItem{
			LineNo:        i + 1,
			Model:         "晶圆载具",
			Spec:          "8英寸",
			Qty:           "10个",
			PriceWithTax:  "***",
			AmountWithTax: "***",
			ExpectedDate:  "2027-02-01",
		}
	}
	docx, err := RenderOrderContract(OrderContractData{
		ContractNo:         "",
		SignDate:           time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC),
		SupplierName:       "苏州半导体材料有限公司",
		ProductSummary:     "晶圆载具",
		Items:              items,
		TotalQty:           "50",
		TotalAmountWithTax: "***",
		TotalAmountUpper:   "***",
	})
	if err != nil {
		t.Fatalf("RenderOrderContract failed: %v", err)
	}
	docXML := extractDocumentXML(t, docx)
	if strings.Count(docXML, "晶圆载具") < 6 { // 1 in summary + 5 in table rows
		t.Errorf("expected 5 item rows + 1 summary mention of 晶圆载具, got %d", strings.Count(docXML, "晶圆载具"))
	}
	// 5 条明细 -> 表头(1) + 明细(5) + 合计(1) = 7 行
	tblStart := strings.Index(docXML, "<w:tbl>")
	tblEnd := tblStart + strings.Index(docXML[tblStart:], "</w:tbl>") + len("</w:tbl>")
	if gotRows := len(extractTopLevelTags(docXML[tblStart:tblEnd], "w:tr")); gotRows != 7 {
		t.Errorf("expected 7 rows in items table for 5 items, got %d", gotRows)
	}
	// 未填写银行信息时保留原下划线占位
	if !strings.Contains(docXML, "________________________________") {
		t.Errorf("expected empty bank fields to keep underline placeholder")
	}
}
