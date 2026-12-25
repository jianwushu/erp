package impexp

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	defaultSheetName = "Sheet1"
	importGroupKey   = "import_group"
	errorColTitle    = "错误信息"
	// maxParseRows 限制单次解析的最大数据行数，避免超大表格耗尽内存。
	maxParseRows = 5000
	// 限制 xlsx 解压后的总大小与单工作表 XML 大小，防范 zip bomb。
	maxUnzipBytes    = 128 << 20
	maxUnzipXMLBytes = 32 << 20
)

// GenerateTemplate 根据列定义生成标准 .xlsx 导入模板：
// 必填列红色粗体标题 + 示例行 + Options 下拉数据验证 + 自动列宽。
func GenerateTemplate(cols []ColumnDef) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	if sheet == "" {
		sheet = defaultSheetName
	}

	reqHeaderStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#DC2626", Size: 11},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#FEF2F2"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
			WrapText:   true,
		},
		Border: thinBorders(),
	})
	if err != nil {
		return nil, err
	}

	optHeaderStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#1F2937", Size: 11},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#F3F4F6"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
			WrapText:   true,
		},
		Border: thinBorders(),
	})
	if err != nil {
		return nil, err
	}

	exampleStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Italic: true, Color: "#6B7280", Size: 10},
		Alignment: &excelize.Alignment{
			Vertical: "center",
		},
	})
	if err != nil {
		return nil, err
	}

	hasExample := false
	for _, col := range cols {
		if strings.TrimSpace(col.Example) != "" {
			hasExample = true
			break
		}
	}

	_ = f.SetRowHeight(sheet, 1, 24)
	for i, col := range cols {
		colName, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		headerCell := fmt.Sprintf("%s1", colName)
		title := colDisplayName(col)
		if err := f.SetCellValue(sheet, headerCell, title); err != nil {
			return nil, err
		}
		if col.Required {
			_ = f.SetCellStyle(sheet, headerCell, headerCell, reqHeaderStyle)
		} else {
			_ = f.SetCellStyle(sheet, headerCell, headerCell, optHeaderStyle)
		}

		if hasExample {
			exCell := fmt.Sprintf("%s2", colName)
			_ = f.SetCellValue(sheet, exCell, col.Example)
			_ = f.SetCellStyle(sheet, exCell, exCell, exampleStyle)
		}

		if len(col.Options) > 0 {
			dv := excelize.NewDataValidation(true)
			dv.Sqref = fmt.Sprintf("%s2:%s1000", colName, colName)
			if err := dv.SetDropList(col.Options); err == nil {
				_ = f.AddDataValidation(sheet, dv)
			}
		}

		width := col.Width
		if width <= 0 {
			width = calcAutoWidth(title, col.Example)
		}
		_ = f.SetColWidth(sheet, colName, colName, width)
	}

	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ParseExcel 解析上传的 .xlsx 文件：
// 1. 按表头标题/Key 映射列；
// 2. 支持主子表分组键合并（import_group）：同分组首行之后的主表列（IsHeader=true）留空自动继承，填写不一致则报错；
// 3. 校验 Required 必填字段。
func ParseExcel(data []byte, cols []ColumnDef) ([]Row, []RowError, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		UnzipSizeLimit:    maxUnzipBytes,
		UnzipXMLSizeLimit: maxUnzipXMLBytes,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("open excel: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	if sheet == "" {
		return nil, nil, fmt.Errorf("excel has no sheets")
	}

	rawRows, err := f.GetRows(sheet)
	if err != nil {
		return nil, nil, fmt.Errorf("read rows: %w", err)
	}
	if len(rawRows) == 0 {
		return nil, nil, nil
	}
	if len(rawRows)-1 > maxParseRows {
		return nil, nil, fmt.Errorf("excel rows exceed limit %d", maxParseRows)
	}

	// 建立表头名称/Key 到 ColumnDef.Key 的映射
	headerLookup := make(map[string]string, len(cols)*2)
	colTitleByKey := make(map[string]string, len(cols))
	var headerKeys []string
	hasGroupSupport := false

	for _, col := range cols {
		colTitleByKey[col.Key] = colDisplayName(col)
		if t := normalizeHeader(col.Title); t != "" {
			headerLookup[t] = col.Key
		}
		if k := normalizeHeader(col.Key); k != "" {
			headerLookup[k] = col.Key
		}
		if col.Key == importGroupKey {
			hasGroupSupport = true
		}
		if col.IsHeader {
			hasGroupSupport = true
			headerKeys = append(headerKeys, col.Key)
		}
	}

	// 映射第 1 行表头索引
	colIndexToKey := make(map[int]string)
	for j, cell := range rawRows[0] {
		if key, ok := headerLookup[normalizeHeader(cell)]; ok {
			colIndexToKey[j] = key
		}
	}

	var (
		rows         []Row
		rowErrors    []RowError
		groupHeaders = make(map[string]map[string]string)
	)

	for i := 1; i < len(rawRows); i++ {
		raw := rawRows[i]
		rowNum := i + 1 // Excel 1-based 行号

		values := make(map[string]string, len(cols))
		allEmpty := true
		for j, key := range colIndexToKey {
			var v string
			if j < len(raw) {
				v = strings.TrimSpace(raw[j])
			}
			values[key] = v
			if v != "" {
				allEmpty = false
			}
		}
		if allEmpty {
			continue
		}

		groupKey := values[importGroupKey]

		// 主子表分组键合并继承与一致性校验
		if hasGroupSupport && groupKey != "" && len(headerKeys) > 0 {
			if first, exists := groupHeaders[groupKey]; !exists {
				snapshot := make(map[string]string, len(headerKeys))
				for _, hk := range headerKeys {
					snapshot[hk] = values[hk]
				}
				groupHeaders[groupKey] = snapshot
			} else {
				for _, hk := range headerKeys {
					cur := values[hk]
					base := first[hk]
					switch {
					case cur == "" && base != "":
						values[hk] = base
					case cur != "" && base != "" && cur != base:
						rowErrors = append(rowErrors, RowError{
							RowNum:  rowNum,
							Field:   hk,
							Message: fmt.Sprintf("分组[%s]主表字段[%s]与首行不一致（首行=%q，当前=%q）", groupKey, colTitleByKey[hk], base, cur),
						})
					case cur != "" && base == "":
						rowErrors = append(rowErrors, RowError{
							RowNum:  rowNum,
							Field:   hk,
							Message: fmt.Sprintf("分组[%s]主表字段[%s]首行为空，但当前行填写了%q", groupKey, colTitleByKey[hk], cur),
						})
					}
				}
			}
		}

		// 必填校验（在主表列继承之后执行）
		for _, col := range cols {
			if col.Required && strings.TrimSpace(values[col.Key]) == "" {
				rowErrors = append(rowErrors, RowError{
					RowNum:  rowNum,
					Field:   col.Key,
					Message: fmt.Sprintf("必填字段[%s]不能为空", colDisplayName(col)),
				})
			}
		}

		rows = append(rows, Row{
			RowNum:   rowNum,
			GroupKey: groupKey,
			Values:   values,
		})
	}

	return rows, rowErrors, nil
}

// GenerateErrorExcel 在原 Excel 最后追加「错误信息」列，汇总每行错误并标红底色。
func GenerateErrorExcel(origData []byte, errs []RowError) ([]byte, error) {
	f, err := excelize.OpenReader(bytes.NewReader(origData))
	if err != nil {
		return nil, fmt.Errorf("open orig excel: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	if sheet == "" {
		return nil, fmt.Errorf("excel has no sheets")
	}

	rawRows, err := f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}
	maxCols := 0
	for _, r := range rawRows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	if maxCols == 0 {
		maxCols = 1
	}

	errColIdx := maxCols + 1
	errColName, err := excelize.ColumnNumberToName(errColIdx)
	if err != nil {
		return nil, err
	}

	errHeaderStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#FFFFFF", Size: 11},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#DC2626"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
		},
		Border: thinBorders(),
	})
	if err != nil {
		return nil, err
	}

	errRowStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Color: "#991B1B", Size: 10},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#FEE2E2"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Vertical: "center",
			WrapText: true,
		},
		Border: thinBorders(),
	})
	if err != nil {
		return nil, err
	}

	headerCell := fmt.Sprintf("%s1", errColName)
	if err := f.SetCellValue(sheet, headerCell, errorColTitle); err != nil {
		return nil, err
	}
	_ = f.SetCellStyle(sheet, headerCell, headerCell, errHeaderStyle)
	_ = f.SetColWidth(sheet, errColName, errColName, 45)

	// 按行号汇总错误信息
	grouped := make(map[int][]string)
	var rowNums []int
	for _, e := range errs {
		if e.RowNum <= 0 {
			continue
		}
		if _, ok := grouped[e.RowNum]; !ok {
			rowNums = append(rowNums, e.RowNum)
		}
		msg := strings.TrimSpace(e.Message)
		if msg == "" {
			continue
		}
		grouped[e.RowNum] = append(grouped[e.RowNum], msg)
	}
	sort.Ints(rowNums)

	for _, rn := range rowNums {
		cell := fmt.Sprintf("%s%d", errColName, rn)
		_ = f.SetCellValue(sheet, cell, strings.Join(grouped[rn], "；"))
		startCell := fmt.Sprintf("A%d", rn)
		_ = f.SetCellStyle(sheet, startCell, cell, errRowStyle)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type keptColumn struct {
	origIdx int
	def     ColumnDef
}

// filterExportColumns 按 MaskPerm 过滤掉调用者无权限的敏感列。
func filterExportColumns(cols []ColumnDef, hasPerm func(string) bool) []keptColumn {
	kept := make([]keptColumn, 0, len(cols))
	for i, col := range cols {
		if col.MaskPerm != "" && (hasPerm == nil || !hasPerm(col.MaskPerm)) {
			continue
		}
		kept = append(kept, keptColumn{origIdx: i, def: col})
	}
	return kept
}

// ExportWriter 流式导出写入器：Provider 每产生一行即写入 Excel 流式写入器，
// 不再在内存中堆积完整 [][]any，避免大数据量导出 OOM。
type ExportWriter struct {
	f        *excelize.File
	sw       *excelize.StreamWriter
	kept     []keptColumn
	nextRow  int
	count    int
	maxRows  int // <=0 不限制；超过时停止写入并置 Exceeded
	Exceeded bool
	closed   bool
}

// NewExportWriter 创建流式导出写入器；maxRows > 0 时超过该行数将置 Exceeded 并停止写入后续行。
func NewExportWriter(cols []ColumnDef, hasPerm func(string) bool, maxRows int) (*ExportWriter, error) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	if sheet == "" {
		sheet = defaultSheetName
	}
	kept := filterExportColumns(cols, hasPerm)

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#1F2937", Size: 11},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#F3F4F6"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
		},
		Border: thinBorders(),
	})
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		_ = f.Close()
		return nil, err
	}

	// 流式写入要求先设置列宽与窗格，再写入行数据。
	for outIdx, kc := range kept {
		width := kc.def.Width
		if width <= 0 {
			width = calcAutoWidth(colDisplayName(kc.def), "")
		}
		_ = sw.SetColWidth(outIdx+1, outIdx+1, width)
	}
	_ = sw.SetPanes(&excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})
	if len(kept) > 0 {
		header := make([]any, len(kept))
		for i, kc := range kept {
			header[i] = colDisplayName(kc.def)
		}
		if err := sw.SetRow("A1", header, excelize.RowOpts{Height: 24, StyleID: headerStyle}); err != nil {
			_ = f.Close()
			return nil, err
		}
	}
	return &ExportWriter{
		f:       f,
		sw:      sw,
		kept:    kept,
		nextRow: 2,
		maxRows: maxRows,
	}, nil
}

// WriteRow 实现 RowWriter。超过 maxRows 后不再写入并标记 Exceeded。
func (w *ExportWriter) WriteRow(values []any) error {
	if w.closed || w.Exceeded || len(w.kept) == 0 {
		return nil
	}
	if w.maxRows > 0 && w.count >= w.maxRows {
		w.Exceeded = true
		return nil
	}
	row := make([]any, len(w.kept))
	for i, kc := range w.kept {
		if kc.origIdx < len(values) {
			row[i] = values[kc.origIdx]
		}
	}
	cell := fmt.Sprintf("A%d", w.nextRow)
	if err := w.sw.SetRow(cell, row); err != nil {
		return err
	}
	w.nextRow++
	w.count++
	return nil
}

// Count 已写入的数据行数。
func (w *ExportWriter) Count() int { return w.count }

// Bytes 刷出流式缓冲并返回 .xlsx 字节。
func (w *ExportWriter) Bytes() ([]byte, error) {
	if err := w.sw.Flush(); err != nil {
		return nil, err
	}
	buf, err := w.f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Close 释放底层 excelize 文件资源。
func (w *ExportWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	return w.f.Close()
}

// ExportExcel 将数据行导出为 .xlsx，自动剔除调用者无 MaskPerm 权限的敏感列（整列不输出）。
func ExportExcel(cols []ColumnDef, rows [][]any, hasPerm func(string) bool) ([]byte, error) {
	w, err := NewExportWriter(cols, hasPerm, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = w.Close() }()
	for _, row := range rows {
		if err := w.WriteRow(row); err != nil {
			return nil, err
		}
	}
	return w.Bytes()
}

func thinBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "#D1D5DB", Style: 1},
		{Type: "top", Color: "#D1D5DB", Style: 1},
		{Type: "right", Color: "#D1D5DB", Style: 1},
		{Type: "bottom", Color: "#D1D5DB", Style: 1},
	}
}

func colDisplayName(col ColumnDef) string {
	if strings.TrimSpace(col.Title) != "" {
		return strings.TrimSpace(col.Title)
	}
	return strings.TrimSpace(col.Key)
}

func normalizeHeader(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "*＊ ")
	return strings.ToLower(s)
}

func calcAutoWidth(a, b string) float64 {
	w := maxDisplayWidth(a)
	if wb := maxDisplayWidth(b); wb > w {
		w = wb
	}
	w += 4
	if w < 12 {
		return 12
	}
	if w > 42 {
		return 42
	}
	return w
}

func maxDisplayWidth(s string) float64 {
	var w float64
	for _, r := range s {
		if utf8.RuneLen(r) > 1 {
			w += 2
		} else {
			w += 1
		}
	}
	return w
}
