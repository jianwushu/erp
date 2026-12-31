package contract

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"
)

//go:embed template.docx
var templateDocx []byte

// OrderContractItem 采购合同明细行数据。
type OrderContractItem struct {
	LineNo       int
	Model        string // 型号（优先物料名称/型号）
	Spec         string // 规格
	Qty          string // 数量（含单位）
	PriceWithTax string // 单价（含税）
	AmountWithTax string // 总额（含税）
	ExpectedDate string // 双方约定交期（YYYY-MM-DD）
}

// OrderContractData 采购合同渲染上下文。
type OrderContractData struct {
	ContractNo         string
	SignDate           time.Time
	SupplierName       string
	ProductSummary     string
	Items              []OrderContractItem
	TotalQty           string
	TotalAmountWithTax string
	TotalAmountUpper   string
	BankName           string
	BankAccount        string
	ContactName        string
	ContactPhone       string
}

const (
	cellRunProps     = `<w:rPr><w:rFonts w:ascii="Times New Roman" w:eastAsia="宋体" w:hAnsi="Times New Roman"/><w:color w:val="1A1A1A"/><w:sz w:val="19"/><w:lang w:eastAsia="zh-CN"/></w:rPr>`
	cellBoldRunProps = `<w:rPr><w:rFonts w:ascii="Times New Roman" w:eastAsia="宋体" w:hAnsi="Times New Roman"/><w:b/><w:color w:val="1A1A1A"/><w:sz w:val="19"/><w:lang w:eastAsia="zh-CN"/></w:rPr>`
)

// RenderOrderContract 基于内嵌的「紫辰微-采购合同模板.docx」填充采购订单数据，返回生成的 .docx 字节流。
func RenderOrderContract(data OrderContractData) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(templateDocx), int64(len(templateDocx)))
	if err != nil {
		return nil, fmt.Errorf("open contract template zip: %w", err)
	}

	var out bytes.Buffer
	zw := zip.NewWriter(&out)

	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			_ = zw.Close()
			return nil, fmt.Errorf("read template entry %s: %w", f.Name, err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			_ = zw.Close()
			return nil, fmt.Errorf("read template entry %s body: %w", f.Name, err)
		}

		if f.Name == "word/document.xml" {
			raw, err = renderDocumentXML(string(raw), data)
			if err != nil {
				_ = zw.Close()
				return nil, err
			}
		}

		hdr := f.FileHeader
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			_ = zw.Close()
			return nil, fmt.Errorf("write zip entry %s: %w", f.Name, err)
		}
		if _, err := w.Write(raw); err != nil {
			_ = zw.Close()
			return nil, fmt.Errorf("write zip entry %s body: %w", f.Name, err)
		}
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("finalize contract docx: %w", err)
	}
	return out.Bytes(), nil
}

func renderDocumentXML(doc string, data OrderContractData) ([]byte, error) {
	var err error

	// 1. 合同编号（P[4], paraId=74680B79，来自单据附件中生成的合同/票据编号）
	if contractNo := strings.TrimSpace(data.ContractNo); contractNo != "" {
		doc, err = replaceInParagraph(doc, "74680B79", func(p string) string {
			return strings.Replace(p, `<w:t xml:space="preserve"> </w:t>`, `<w:t>`+escapeXML(contractNo)+`</w:t>`, 1)
		})
		if err != nil {
			return nil, err
		}
	}

	// 2. 签署日期（P[5], paraId=568D292D，默认为当天）
	signDate := data.SignDate
	if signDate.IsZero() {
		signDate = time.Now()
	}
	doc, err = replaceInParagraph(doc, "568D292D", func(p string) string {
		p = strings.Replace(p, `<w:t xml:space="preserve">    </w:t>`, `<w:t>`+fmt.Sprintf("%04d", signDate.Year())+`</w:t>`, 1)
		p = strings.Replace(p, `<w:t xml:space="preserve">    </w:t>`, `<w:t>`+fmt.Sprintf("%02d", int(signDate.Month()))+`</w:t>`, 1)
		p = strings.Replace(p, `<w:t xml:space="preserve">    </w:t>`, `<w:t>`+fmt.Sprintf("%02d", signDate.Day())+`</w:t>`, 1)
		return p
	})
	if err != nil {
		return nil, err
	}

	// 3. 乙方（卖方）（P[8], paraId=471442E1）
	if sup := strings.TrimSpace(data.SupplierName); sup != "" {
		doc, err = replaceInParagraph(doc, "471442E1", func(p string) string {
			p = strings.Replace(p, `<w:t>紫辰微科技</w:t>`, `<w:t>`+escapeXML(sup)+`</w:t>`, 1)
			p = strings.Replace(p, `<w:t>（苏州）有限公司</w:t>`, `<w:t></w:t>`, 1)
			return p
		})
		if err != nil {
			return nil, err
		}
	}

	// 4. 订购产品摘要（P[9], paraId=6F56908F）
	if summary := strings.TrimSpace(data.ProductSummary); summary != "" {
		doc, err = replaceInParagraph(doc, "6F56908F", func(p string) string {
			return strings.Replace(p, `<w:t>________________</w:t>`, `<w:t xml:space="preserve"> `+escapeXML(summary)+` </w:t>`, 1)
		})
		if err != nil {
			return nil, err
		}
	}

	// 5. 货物明细表（第一个 <w:tbl>）
	doc, err = renderItemsTable(doc, data)
	if err != nil {
		return nil, err
	}

	// 6. 合计金额小写与大写（P[12], paraId=057D7C4B）
	doc, err = replaceInParagraph(doc, "057D7C4B", func(p string) string {
		if amt := strings.TrimSpace(data.TotalAmountWithTax); amt != "" {
			p = strings.Replace(p, `<w:t xml:space="preserve">¥____________ </w:t>`, `<w:t xml:space="preserve">¥`+escapeXML(amt)+` </w:t>`, 1)
		}
		if upper := strings.TrimSpace(data.TotalAmountUpper); upper != "" {
			p = strings.Replace(p, `<w:t>______________________</w:t>`, `<w:t>`+escapeXML(upper)+`</w:t>`, 1)
		}
		return p
	})
	if err != nil {
		return nil, err
	}

	// 7. 乙方指定对公账户（P[18..20]）
	if sup := strings.TrimSpace(data.SupplierName); sup != "" {
		doc, err = replaceInParagraph(doc, "77F75546", func(p string) string {
			return strings.Replace(p, `<w:t>________________________________</w:t>`, `<w:t>`+escapeXML(sup)+`</w:t>`, 1)
		})
		if err != nil {
			return nil, err
		}
	}
	if bank := strings.TrimSpace(data.BankName); bank != "" {
		doc, err = replaceInParagraph(doc, "668F4AC6", func(p string) string {
			return strings.Replace(p, `<w:t>________________________________</w:t>`, `<w:t>`+escapeXML(bank)+`</w:t>`, 1)
		})
		if err != nil {
			return nil, err
		}
	}
	if acct := strings.TrimSpace(data.BankAccount); acct != "" {
		doc, err = replaceInParagraph(doc, "223480F2", func(p string) string {
			return strings.Replace(p, `<w:t>________________________________</w:t>`, `<w:t>`+escapeXML(acct)+`</w:t>`, 1)
		})
		if err != nil {
			return nil, err
		}
	}

	// 8. 甲方指定收货联系人与电话（P[30], paraId=05FEABB4）
	doc, err = replaceInParagraph(doc, "05FEABB4", func(p string) string {
		if name := strings.TrimSpace(data.ContactName); name != "" {
			p = strings.Replace(p, `<w:t xml:space="preserve">____________  </w:t>`, `<w:t xml:space="preserve">`+escapeXML(name)+`    </w:t>`, 1)
		}
		if phone := strings.TrimSpace(data.ContactPhone); phone != "" {
			p = strings.Replace(p, `<w:t>____________________</w:t>`, `<w:t>`+escapeXML(phone)+`</w:t>`, 1)
		}
		return p
	})
	if err != nil {
		return nil, err
	}

	// 9. 签章区乙方（卖方）（TBL[39] R[1] Col 2, paraId=11083968）
	if sup := strings.TrimSpace(data.SupplierName); sup != "" {
		doc, err = replaceInParagraph(doc, "11083968", func(p string) string {
			return strings.Replace(p, `<w:t>________________________</w:t>`, `<w:t>`+escapeXML(sup)+`</w:t>`, 1)
		})
		if err != nil {
			return nil, err
		}
	}

	return []byte(doc), nil
}

// replaceInParagraph 定位指定 w14:paraId 的完整 <w:p>...</w:p> 片段并对其执行转换。
func replaceInParagraph(doc, paraID string, fn func(string) string) (string, error) {
	marker := `w14:paraId="` + paraID + `"`
	idx := strings.Index(doc, marker)
	if idx < 0 {
		return doc, fmt.Errorf("contract template paragraph %s not found", paraID)
	}
	start := strings.LastIndex(doc[:idx], "<w:p ")
	if start < 0 {
		return doc, fmt.Errorf("contract template paragraph %s start tag not found", paraID)
	}
	endRel := strings.Index(doc[idx:], "</w:p>")
	if endRel < 0 {
		return doc, fmt.Errorf("contract template paragraph %s end tag not found", paraID)
	}
	end := idx + endRel + len("</w:p>")
	orig := doc[start:end]
	updated := fn(orig)
	return doc[:start] + updated + doc[end:], nil
}

// renderItemsTable 替换第一个表格中的数据行与合计行。
func renderItemsTable(doc string, data OrderContractData) (string, error) {
	tblStart := strings.Index(doc, "<w:tbl>")
	if tblStart < 0 {
		return doc, fmt.Errorf("contract template items table not found")
	}
	tblEndRel := strings.Index(doc[tblStart:], "</w:tbl>")
	if tblEndRel < 0 {
		return doc, fmt.Errorf("contract template items table end tag not found")
	}
	tblEnd := tblStart + tblEndRel + len("</w:tbl>")
	tbl := doc[tblStart:tblEnd]

	rows := extractTopLevelTags(tbl, "w:tr")
	if len(rows) < 3 {
		return doc, fmt.Errorf("contract template items table has unexpected row count: %d", len(rows))
	}

	// Row 0 = 表头，Row 1..len-2 = 空白明细行模板，Row len-1 = 合计行
	firstDataRowStart := rows[1].start
	lastRow := rows[len(rows)-1]
	dataRowTemplate := tbl[rows[1].start:rows[1].end]
	summaryRowTemplate := tbl[lastRow.start:lastRow.end]

	// 第一大类明细表：有几条订单明细带出几条（无明细时保留 1 行空行以维持表格完整）
	var rowsBuilder strings.Builder
	if len(data.Items) == 0 {
		rowsBuilder.WriteString(dataRowTemplate)
	} else {
		for i, it := range data.Items {
			lineNo := it.LineNo
			if lineNo <= 0 {
				lineNo = i + 1
			}
			vals := []string{
				fmt.Sprintf("%d", lineNo),
				it.Model,
				it.Spec,
				it.Qty,
				it.PriceWithTax,
				it.AmountWithTax,
				it.ExpectedDate,
			}
			rowsBuilder.WriteString(fillRowCells(dataRowTemplate, vals, false))
		}
	}

	// 合计行（5 个单元格：前 3 列合并为 "合计" | 数量 | 单价(空) | 总额 | 交期(空)）
	summaryVals := []string{
		"合计",
		data.TotalQty,
		"",
		data.TotalAmountWithTax,
		"",
	}
	rowsBuilder.WriteString(fillRowCells(summaryRowTemplate, summaryVals, true))

	newTbl := tbl[:firstDataRowStart] + rowsBuilder.String() + tbl[lastRow.end:]
	return doc[:tblStart] + newTbl + doc[tblEnd:], nil
}

type xmlSpan struct {
	start int
	end   int
}

func extractTopLevelTags(s, tag string) []xmlSpan {
	openPrefix := "<" + tag
	closeTag := "</" + tag + ">"
	var spans []xmlSpan
	pos := 0
	for pos < len(s) {
		idx := strings.Index(s[pos:], openPrefix)
		if idx < 0 {
			break
		}
		start := pos + idx
		after := start + len(openPrefix)
		if after >= len(s) || (s[after] != '>' && s[after] != ' ' && s[after] != '/') {
			pos = after
			continue
		}
		endIdx := strings.Index(s[after:], closeTag)
		if endIdx < 0 {
			break
		}
		end := after + endIdx + len(closeTag)
		spans = append(spans, xmlSpan{start: start, end: end})
		pos = end
	}
	return spans
}

func fillRowCells(rowXML string, values []string, bold bool) string {
	cells := extractTopLevelTags(rowXML, "w:tc")
	if len(cells) == 0 {
		return rowXML
	}
	rPr := cellRunProps
	if bold {
		rPr = cellBoldRunProps
	}
	var out strings.Builder
	cursor := 0
	for i, c := range cells {
		out.WriteString(rowXML[cursor:c.start])
		cell := rowXML[c.start:c.end]
		if i < len(values) && strings.TrimSpace(values[i]) != "" {
			run := `<w:r>` + rPr + `<w:t>` + escapeXML(values[i]) + `</w:t></w:r>`
			if pEnd := strings.LastIndex(cell, "</w:p>"); pEnd >= 0 {
				cell = cell[:pEnd] + run + cell[pEnd:]
			}
		}
		out.WriteString(cell)
		cursor = c.end
	}
	out.WriteString(rowXML[cursor:])
	return out.String()
}

func escapeXML(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
