package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

func buildTestWorkbook(t *testing.T, rows [][]any) *excelize.File {
	t.Helper()
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	for rIdx, row := range rows {
		for cIdx, val := range row {
			cell, err := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.SetCellValue(sheet, cell, val); err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	opened, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func TestReadIQCResultsWithAndWithoutSerialNos(t *testing.T) {
	baseSpec := iqcResultsSpec{
		OrderNo:     "IQC202612230001",
		SampleCount: 2,
		Items: []struct {
			Category   string `json:"category"`
			ItemName   string `json:"itemName"`
			LowerLimit string `json:"lowerLimit"`
			UpperLimit string `json:"upperLimit"`
			FixedValue string `json:"fixedValue"`
		}{
			{Category: "尺寸", ItemName: "长度", LowerLimit: "9.8", UpperLimit: "10.2"},
		},
	}

	t.Run("without serial numbers", func(t *testing.T) {
		wb := buildTestWorkbook(t, [][]any{
			{"序号", "检验单号", "类别", "检验项目", "下限", "上限", "固定值", "1#", "2#"},
			{"1", "IQC202612230001", "尺寸", "长度", "9.8", "10.2", "", "10.0", "10.1"},
		})
		defer func() { _ = wb.Close() }()
		rows, err := wb.Rows(wb.GetSheetName(0))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()

		resp, err := readIQCResults(rows, baseSpec)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(resp.SampleSerialNos) != 0 {
			t.Fatalf("expected no serial numbers, got %v", resp.SampleSerialNos)
		}
		wantValues := [][]string{{"10.0", "10.1"}}
		if !reflect.DeepEqual(resp.MeasuredValues, wantValues) {
			t.Fatalf("got %v, want %v", resp.MeasuredValues, wantValues)
		}
	})

	t.Run("with serial numbers", func(t *testing.T) {
		spec := baseSpec
		spec.IncludeSerialNo = true

		wb := buildTestWorkbook(t, [][]any{
			{"序号", "检验单号", "类别", "检验项目", "下限", "上限", "固定值", "1#", "2#"},
			{"-", "IQC202612230001", "样本信息", "产品序列号", "", "", "", "SN-01", "SN-02"},
			{"1", "IQC202612230001", "尺寸", "长度", "9.8", "10.2", "", "9.9", "10.2"},
		})
		defer func() { _ = wb.Close() }()
		rows, err := wb.Rows(wb.GetSheetName(0))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()

		resp, err := readIQCResults(rows, spec)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantSerials := []string{"SN-01", "SN-02"}
		if !reflect.DeepEqual(resp.SampleSerialNos, wantSerials) {
			t.Fatalf("got serials %v, want %v", resp.SampleSerialNos, wantSerials)
		}
		wantValues := [][]string{{"9.9", "10.2"}}
		if !reflect.DeepEqual(resp.MeasuredValues, wantValues) {
			t.Fatalf("got values %v, want %v", resp.MeasuredValues, wantValues)
		}
	})
}

func TestDownloadInspectionResultsTemplateWithSerialNo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{}

	specBytes, err := json.Marshal(map[string]any{
		"orderNo":         "IQC202612230001",
		"sampleCount":     2,
		"includeSerialNo": true,
		"items": []map[string]string{
			{"category": "尺寸", "itemName": "长度", "lowerLimit": "9.8", "upperLimit": "10.2", "fixedValue": ""},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{}
	form.Set("spec", string(specBytes))
	req := httptest.NewRequest(http.MethodPost, "/qms/iqc/orders/inspect/excel/template", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req

	h.DownloadInspectionResultsTemplate(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	wb, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("open generated xlsx failed: %v", err)
	}
	defer func() { _ = wb.Close() }()

	sheet := wb.GetSheetName(0)
	rows, err := wb.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows (header + serial + 1 item), got %d: %+v", len(rows), rows)
	}
	wantSerialRow := []string{"-", "IQC202612230001", "样本信息", "产品序列号"}
	if !reflect.DeepEqual(rows[1][:4], wantSerialRow) {
		t.Fatalf("unexpected serial row: %v", rows[1])
	}
	wantItemRow := []string{"1", "IQC202612230001", "尺寸", "长度", "9.8", "10.2"}
	if !reflect.DeepEqual(rows[2][:6], wantItemRow) {
		t.Fatalf("unexpected item row: %v", rows[2])
	}
}
