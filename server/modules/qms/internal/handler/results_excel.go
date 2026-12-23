package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

const (
	iqcResultsMaxUpload = 10 << 20
	iqcResultsMaxCells  = 200_000
)

var iqcResultsFixedHeaders = [...]string{"序号", "检验单号", "类别", "检验项目", "下限", "上限", "固定值"}

type iqcResultsSpec struct {
	OrderNo         string `json:"orderNo"`
	SampleCount     int    `json:"sampleCount"`
	IncludeSerialNo bool   `json:"includeSerialNo"`
	Items           []struct {
		Category   string `json:"category"`
		ItemName   string `json:"itemName"`
		LowerLimit string `json:"lowerLimit"`
		UpperLimit string `json:"upperLimit"`
		FixedValue string `json:"fixedValue"`
	} `json:"items"`
}

type iqcResultsImportResp struct {
	SampleSerialNos []string   `json:"sampleSerialNos,omitempty"`
	MeasuredValues  [][]string `json:"measuredValues"`
}

func parseIQCResultsSpec(raw string) (iqcResultsSpec, error) {
	var spec iqcResultsSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		return spec, fmt.Errorf("检验结果模板参数无效")
	}
	if strings.TrimSpace(spec.OrderNo) == "" || spec.SampleCount < 1 || len(spec.Items) == 0 {
		return spec, fmt.Errorf("请填写实际抽检数并确认检验项明细")
	}
	totalRows := len(spec.Items) + 1
	if spec.IncludeSerialNo {
		totalRows++
	}
	if spec.SampleCount > 16384-len(iqcResultsFixedHeaders) ||
		totalRows > iqcResultsMaxCells/(spec.SampleCount+len(iqcResultsFixedHeaders)) {
		return spec, fmt.Errorf("样本列或检验项过多，超出模板支持范围")
	}
	return spec, nil
}

func (spec iqcResultsSpec) headers() []string {
	headers := append([]string(nil), iqcResultsFixedHeaders[:]...)
	for n := 1; n <= spec.SampleCount; n++ {
		headers = append(headers, strconv.Itoa(n)+"#")
	}
	return headers
}

func (spec iqcResultsSpec) serialNoCells() []string {
	return []string{"-", spec.OrderNo, "样本信息", "产品序列号", "", "", ""}
}

func (spec iqcResultsSpec) itemCells(index int) []string {
	item := spec.Items[index]
	return []string{strconv.Itoa(index + 1), spec.OrderNo, item.Category, item.ItemName, item.LowerLimit, item.UpperLimit, item.FixedValue}
}

func writeXLSX(c *gin.Context, filename, sheetName string, headers []string, rows [][]any) error {
	return writeXLSXWithHook(c, filename, sheetName, headers, rows, nil)
}

func writeXLSXWithHook(c *gin.Context, filename, sheetName string, headers []string, rows [][]any, hook func(f *excelize.File, sheet string)) error {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	defaultSheet := f.GetSheetName(0)
	if sheetName != "" && sheetName != defaultSheet {
		_ = f.SetSheetName(defaultSheet, sheetName)
	} else {
		sheetName = defaultSheet
	}

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#2563EB"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheetName, cell, h)
		_ = f.SetCellStyle(sheetName, cell, cell, headerStyle)
		colName, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheetName, colName, colName, 18)
	}
	for rIdx, row := range rows {
		for cIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue(sheetName, cell, val)
		}
	}
	if hook != nil {
		hook(f, sheetName)
	}

	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.QueryEscape(filename)))
	c.Status(http.StatusOK)
	return f.Write(c.Writer)
}

func readXLSXRows(r io.Reader) ([]map[string]string, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	rawRows, err := f.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	if len(rawRows) < 2 {
		return []map[string]string{}, nil
	}
	headers := rawRows[0]
	result := make([]map[string]string, 0, len(rawRows)-1)
	for _, raw := range rawRows[1:] {
		m := make(map[string]string, len(headers))
		allEmpty := true
		for i, h := range headers {
			key := strings.TrimSpace(h)
			if key == "" {
				continue
			}
			val := ""
			if i < len(raw) {
				val = strings.TrimSpace(raw[i])
			}
			if val != "" {
				allEmpty = false
			}
			m[key] = val
		}
		if !allEmpty {
			result = append(result, m)
		}
	}
	return result, nil
}

func (h *Handler) DownloadInspectionResultsTemplate(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, iqcResultsMaxUpload)
	spec, err := parseIQCResultsSpec(c.PostForm("spec"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rowCap := len(spec.Items)
	if spec.IncludeSerialNo {
		rowCap++
	}
	rows := make([][]any, 0, rowCap)
	if spec.IncludeSerialNo {
		snRow := make([]any, 0, len(iqcResultsFixedHeaders))
		for _, cell := range spec.serialNoCells() {
			snRow = append(snRow, cell)
		}
		rows = append(rows, snRow)
	}
	for i := range spec.Items {
		itemRow := make([]any, 0, len(iqcResultsFixedHeaders))
		for _, cell := range spec.itemCells(i) {
			itemRow = append(itemRow, cell)
		}
		rows = append(rows, itemRow)
	}
	var hook func(f *excelize.File, sheet string)
	if spec.IncludeSerialNo {
		hook = func(f *excelize.File, sheet string) {
			applySerialNoRowStyle(f, sheet, spec.SampleCount)
		}
	}
	_ = writeXLSXWithHook(c, "IQC抽样检验结果模板.xlsx", "IQC抽样检验结果", spec.headers(), rows, hook)
}

func applySerialNoRowStyle(f *excelize.File, sheet string, sampleCount int) {
	labelStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#1E3A8A"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#EFF6FF"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	inputStyle, _ := f.NewStyle(&excelize.Style{
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"#FFFBEB"}, Pattern: 1},
		NumFmt: 49, // 文本格式 "@"，避免纯数字/前导零序列号被 Excel 自动转换
	})
	fixedEnd, _ := excelize.CoordinatesToCellName(len(iqcResultsFixedHeaders), 2)
	_ = f.SetCellStyle(sheet, "A2", fixedEnd, labelStyle)
	if sampleCount > 0 {
		sampleStart, _ := excelize.CoordinatesToCellName(len(iqcResultsFixedHeaders)+1, 2)
		sampleEnd, _ := excelize.CoordinatesToCellName(len(iqcResultsFixedHeaders)+sampleCount, 2)
		_ = f.SetCellStyle(sheet, sampleStart, sampleEnd, inputStyle)
	}
}

func (h *Handler) ImportInspectionResults(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, iqcResultsMaxUpload)
	if err := c.Request.ParseMultipartForm(iqcResultsMaxUpload); err != nil {
		httpx.Fail(c, httpx.BadRequest("请上传有效的 Excel 文件（请求大小不超过 10 MB）"))
		return
	}
	defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
	spec, err := parseIQCResultsSpec(c.PostForm("spec"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("请上传 Excel 文件"))
		return
	}
	defer func() { _ = file.Close() }()
	workbook, err := excelize.OpenReader(file, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("解析文件失败，请上传 .xlsx 格式的 Excel 文件"))
		return
	}
	defer func() { _ = workbook.Close() }()
	rows, err := workbook.Rows(workbook.GetSheetName(0))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无法读取 Excel 工作表"))
		return
	}
	defer func() { _ = rows.Close() }()
	resp, err := readIQCResults(rows, spec)
	if err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	httpx.OK(c, resp)
}

func readIQCResults(rows *excelize.Rows, spec iqcResultsSpec) (*iqcResultsImportResp, error) {
	headers := spec.headers()
	if !rows.Next() {
		return nil, fmt.Errorf("Excel 文件没有表头")
	}
	actualHeaders, err := rows.Columns(excelize.Options{RawCellValue: true})
	if err != nil || len(actualHeaders) != len(headers) {
		return nil, fmt.Errorf("Excel 表头或样本列数量与当前检验单不符，请重新下载模板")
	}
	for i, header := range headers {
		if actualHeaders[i] != header {
			return nil, fmt.Errorf("Excel 第 %d 列应为「%s」，请勿修改表头", i+1, header)
		}
	}

	var sampleSerialNos []string
	hasValue := false
	rowOffset := 2
	if spec.IncludeSerialNo {
		if !rows.Next() {
			return nil, fmt.Errorf("Excel 缺少第 2 行产品序列号信息，请重新下载模板")
		}
		cells, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil || len(cells) > len(headers) {
			return nil, fmt.Errorf("Excel 第 2 行存在无法读取或多余的单元格")
		}
		for j, expected := range spec.serialNoCells() {
			actual := ""
			if j < len(cells) {
				actual = cells[j]
			}
			if actual != expected {
				return nil, fmt.Errorf("Excel 第 2 行的「%s」与当前检验单不符，请重新下载模板", headers[j])
			}
		}
		sampleSerialNos = make([]string, spec.SampleCount)
		for j := len(iqcResultsFixedHeaders); j < len(cells); j++ {
			value := strings.TrimSpace(cells[j])
			sampleSerialNos[j-len(iqcResultsFixedHeaders)] = value
			hasValue = hasValue || value != ""
		}
		rowOffset = 3
	}

	values := make([][]string, len(spec.Items))
	for i := range spec.Items {
		excelRowNo := i + rowOffset
		if !rows.Next() {
			return nil, fmt.Errorf("Excel 缺少第 %d 行检验项", excelRowNo)
		}
		cells, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil || len(cells) > len(headers) {
			return nil, fmt.Errorf("Excel 第 %d 行存在无法读取或多余的单元格", excelRowNo)
		}
		for j, expected := range spec.itemCells(i) {
			actual := ""
			if j < len(cells) {
				actual = cells[j]
			}
			if actual != expected {
				return nil, fmt.Errorf("Excel 第 %d 行的「%s」与当前检验单不符，请勿修改检验项信息", excelRowNo, headers[j])
			}
		}
		values[i] = make([]string, spec.SampleCount)
		for j := len(iqcResultsFixedHeaders); j < len(cells); j++ {
			value := strings.TrimSpace(cells[j])
			values[i][j-len(iqcResultsFixedHeaders)] = value
			hasValue = hasValue || value != ""
		}
	}
	for rows.Next() {
		cells, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, fmt.Errorf("无法读取 Excel 工作表")
		}
		for _, cell := range cells {
			if strings.TrimSpace(cell) != "" {
				return nil, fmt.Errorf("Excel 包含多余的检验项行，请使用当前检验单的模板")
			}
		}
	}
	if rows.Error() != nil {
		return nil, fmt.Errorf("无法读取 Excel 工作表")
	}
	if !hasValue {
		if spec.IncludeSerialNo {
			return nil, fmt.Errorf("请至少填写一个产品序列号或样本实测值")
		}
		return nil, fmt.Errorf("请至少填写一个样本实测值")
	}
	return &iqcResultsImportResp{
		SampleSerialNos: sampleSerialNos,
		MeasuredValues:  values,
	}, nil
}
