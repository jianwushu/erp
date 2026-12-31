package salprint

import (
	"context"
	"fmt"
	"strings"
	"time"

	"base-admin/modules/erp/sal/internal/service"
	saltypes "base-admin/modules/erp/sal/internal/types"
	printapi "base-admin/modules/print/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/erpkit/auditmeta"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const BizTypeStatement = "sal.statement"

type statementProvider struct {
	svc  *service.Service
	perm string
}

func (p *statementProvider) BizType() string { return BizTypeStatement }

func (p *statementProvider) Meta() printapi.BizMeta {
	return printapi.BizMeta{
		BizType:        BizTypeStatement,
		Name:           "客户对账单",
		Module:         "sal",
		SupportedTypes: []string{printapi.TemplateTypeDoc, printapi.TemplateTypeOverlay},
		RequiredPerm:   p.perm,
		HeaderFields: []printapi.FieldDef{
			{Key: "senderCompany", Label: "供方（乙方）", Type: printapi.FieldTypeText, Example: "紫辰微科技（苏州）有限公司"},
			{Key: "statementNo", Label: "对账单编号", Type: printapi.FieldTypeBarcode, Example: "DZ20261215-0003"},
			{Key: "statementPeriod", Label: "对账期间", Type: printapi.FieldTypeText, Example: "2026-12"},
			{Key: "customerCode", Label: "客户编码", Type: printapi.FieldTypeText, Example: "CUS009"},
			{Key: "customerName", Label: "需方（甲方）", Type: printapi.FieldTypeText, Example: "开物创新"},
			{Key: "currencyCode", Label: "币种编码", Type: printapi.FieldTypeText, Example: "CNY"},
			{Key: "currencyLabel", Label: "结算币种", Type: printapi.FieldTypeText, Example: "人民币 CNY"},
			{Key: "priceBasisLabel", Label: "价格口径", Type: printapi.FieldTypeText, Example: "含税价"},
			{Key: "taxRateLabel", Label: "税率", Type: printapi.FieldTypeText, Example: "13%"},
			{Key: "paymentTermName", Label: "账期", Type: printapi.FieldTypeText, Example: "月结30天"},
			{Key: "cutoffDate", Label: "对账截止日", Type: printapi.FieldTypeDate, Example: "2026-12-31"},
			{Key: "billDate", Label: "制单日期", Type: printapi.FieldTypeDate, Example: "2026-12-15"},
			{Key: "createdByName", Label: "制单人", Type: printapi.FieldTypeText, Example: "管理员"},
			{Key: "totalQty", Label: "本期合计数量", Type: printapi.FieldTypeNumber, Example: "10.00"},
			{Key: "totalAmount", Label: "本期合计未税金额", Type: printapi.FieldTypeMoney, Example: "10000.00"},
			{Key: "totalAmountWithTax", Label: "本期合计含税金额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
			{Key: "totalAmountUpper", Label: "对账金额大写", Type: printapi.FieldTypeText, Example: "壹万壹仟叁佰元整"},
			{Key: "shipmentAmountWithTax", Label: "本期发货含税金额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
			{Key: "returnAmountWithTax", Label: "本期退货/折让（减项）", Type: printapi.FieldTypeMoney, Example: "0.00"},
			{Key: "confirmAmountWithTax", Label: "本期对账确认金额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
			{Key: "invoicedAmount", Label: "本期已开票金额", Type: printapi.FieldTypeMoney, Example: ""},
			{Key: "receivedAmount", Label: "本期已收款金额", Type: printapi.FieldTypeMoney, Example: ""},
			{Key: "payableAmount", Label: "本期尚需支付金额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
			{Key: "summaryRemarkShipment", Label: "汇总备注-本期发货", Type: printapi.FieldTypeText, Example: ""},
			{Key: "summaryRemarkReturn", Label: "汇总备注-本期退货折让", Type: printapi.FieldTypeText, Example: ""},
			{Key: "summaryRemarkConfirm", Label: "汇总备注-对账确认", Type: printapi.FieldTypeText, Example: ""},
			{Key: "summaryRemarkInvoiced", Label: "汇总备注-已开票", Type: printapi.FieldTypeText, Example: ""},
			{Key: "summaryRemarkReceived", Label: "汇总备注-已收款", Type: printapi.FieldTypeText, Example: ""},
			{Key: "summaryRemarkPayable", Label: "汇总备注-尚需支付", Type: printapi.FieldTypeText, Example: ""},
			{Key: "remark", Label: "打印备注", Type: printapi.FieldTypeText, Example: ""},
			{Key: "qrPayload", Label: "对账单二维码", Type: printapi.FieldTypeQRCode, Example: "DZ20261215-0003"},
		},
		Tables: []printapi.TableDef{
			{
				Key:   "items",
				Label: "本期交易明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "序号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "orderBillNo", Label: "订单号码", Type: printapi.FieldTypeText, Example: "SO20261201001"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "ITM-005"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "Cascade 头戴整机 (Ego-HB5)"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "V1"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
					{Key: "qty", Label: "数量", Type: printapi.FieldTypeNumber, Example: "10.00"},
					{Key: "price", Label: "未税单价(元)", Type: printapi.FieldTypeMoney, Example: "1000.00"},
					{Key: "priceWithTax", Label: "含税单价(元)", Type: printapi.FieldTypeMoney, Example: "1130.00"},
					{Key: "amount", Label: "未税金额(元)", Type: printapi.FieldTypeMoney, Example: "10000.00"},
					{Key: "amountWithTax", Label: "含税金额(元)", Type: printapi.FieldTypeMoney, Example: "11300.00"},
					{Key: "deliveryBillNo", Label: "送货单号", Type: printapi.FieldTypeText, Example: "DN20261215001"},
					{Key: "billDate", Label: "单据日期", Type: printapi.FieldTypeDate, Example: "2026-12-15"},
					{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
				},
			},
		},
		SampleData: map[string]any{
			"senderCompany":         "紫辰微科技（苏州）有限公司",
			"statementNo":           "DZ20261215-0003",
			"statementPeriod":       "2026-12",
			"customerCode":          "CUS009",
			"customerName":          "开物创新",
			"currencyCode":          "CNY",
			"currencyLabel":         "人民币 CNY",
			"priceBasisLabel":       "含税价",
			"taxRateLabel":          "13%",
			"paymentTermName":       "",
			"cutoffDate":            "2026-12-31",
			"billDate":              "2026-12-15",
			"createdByName":         "管理员",
			"totalQty":              "10.00",
			"totalAmount":           "10000.00",
			"totalAmountWithTax":    "11300.00",
			"totalAmountUpper":      "壹万壹仟叁佰元整",
			"shipmentAmountWithTax": "11300.00",
			"returnAmountWithTax":   "0.00",
			"confirmAmountWithTax":  "11300.00",
			"invoicedAmount":        "",
			"receivedAmount":        "",
			"payableAmount":         "11300.00",
			"summaryRemarkShipment": "",
			"summaryRemarkReturn":   "",
			"summaryRemarkConfirm":  "",
			"summaryRemarkInvoiced": "",
			"summaryRemarkReceived": "",
			"summaryRemarkPayable":  "",
			"qrPayload":             "DZ20261215-0003",
			"items": []map[string]any{
				{
					"lineNo": 1, "orderBillNo": "SO20261201001", "itemCode": "ITM-005",
					"itemName": "Cascade 头戴整机 (Ego-HB5)", "spec": "V1", "unitName": "台",
					"qty": "10.00", "price": "1000.00", "priceWithTax": "1130.00",
					"amount": "10000.00", "amountWithTax": "11300.00",
					"deliveryBillNo": "DN20261215001", "billDate": "2026-12-15", "remark": "",
				},
			},
		},
	}
}

func (p *statementProvider) LoadData(ctx context.Context, req printapi.DataReq) ([]printapi.DataItem, error) {
	dateFrom := parseParamDate(req.Params, "dateFrom")
	dateTo := parseParamDate(req.Params, "dateTo")
	taxIncluded := true
	if v, ok := req.Params["taxIncluded"]; ok {
		if b, ok2 := v.(bool); ok2 {
			taxIncluded = b
		}
	}
	customNo := strings.TrimSpace(paramString(req.Params, "statementNo"))
	source := strings.TrimSpace(paramString(req.Params, "source"))
	orderIDs := parseParamUUIDs(req.Params, "orderIds")
	returnIDs := parseParamUUIDs(req.Params, "returnIds")
	userRemark := strings.TrimSpace(paramString(req.Params, "remark"))

	// 解析本方公司名称
	var senderCompany string
	if billSvc := p.svc.Bill(); billSvc != nil {
		if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_company"); err == nil {
			senderCompany = strings.TrimSpace(v)
		}
	}
	if senderCompany == "" {
		senderCompany = auditmeta.ResolveOrgCompany(ctx).CompanyName
	}

	var createdByName string
	if id, ok := auth.FromCtx(ctx); ok && id != nil {
		createdByName = id.Nickname
		if createdByName == "" {
			createdByName = id.Username
		}
	}
	createdByName = stripPersonTitle(createdByName)

	now := time.Now()
	billDateStr := now.Format("2006-01-02")
	periodStr := formatStatementPeriod(dateFrom, dateTo, now)
	cutoffStr := ""
	if !dateTo.IsZero() {
		cutoffStr = dateTo.Format("2006-01-02")
	}

	priceBasisLabel := "含税价"
	if !taxIncluded {
		priceBasisLabel = "未税价"
	}

	out := make([]printapi.DataItem, 0, len(req.IDs))
	for idx, rawID := range req.IDs {
		custID, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			continue
		}
		dto, err := p.svc.GetSalCustomerStatement(ctx, saltypes.SalStatementQuery{
			CustomerID:  custID,
			DateFrom:    dateFrom,
			DateTo:      dateTo,
			TaxIncluded: taxIncluded,
			Source:      source,
			OrderIDs:    orderIDs,
			ReturnIDs:   returnIDs,
			Remark:      userRemark,
		})
		if err != nil {
			return nil, err
		}

		stmtNo := customNo
		if stmtNo == "" {
			suffix := strings.TrimSpace(dto.CustomerCode)
			if suffix == "" {
				suffix = fmt.Sprintf("%04d", idx+1)
			}
			stmtNo = fmt.Sprintf("DZ%s-%s", now.Format("20060102"), suffix)
		}

		items := make([]map[string]any, 0, len(dto.Items))
		for _, it := range dto.Items {
			items = append(items, map[string]any{
				"lineNo":         it.LineNo,
				"orderBillNo":    it.OrderBillNo,
				"itemCode":       it.ItemCode,
				"itemName":       it.ItemName,
				"spec":           it.Spec,
				"unitName":       it.UnitName,
				"qty":            it.Qty.StringFixed(2),
				"price":          fmtOptDec(it.Price, 2),
				"priceWithTax":   fmtOptDec(it.PriceWithTax, 2),
				"amount":         fmtOptDec(it.Amount, 2),
				"amountWithTax":  fmtOptDec(it.AmountWithTax, 2),
				"deliveryBillNo": it.DeliveryBillNo,
				"billDate":       it.BillDate,
				"remark":         it.Remark,
			})
		}

		upper := ""
		if dto.ConfirmAmountWithTax != nil {
			upper = printapi.ToChineseUpper(*dto.ConfirmAmountWithTax)
		}
		returnAmtStr := ""
		if dto.ReturnAmountWithTax == nil {
			returnAmtStr = "***"
		} else if !dto.ReturnAmountWithTax.IsZero() {
			returnAmtStr = dto.ReturnAmountWithTax.StringFixed(2)
		}

		taxRateLabel := fmt.Sprintf("%s%%", dto.TaxRate.String())
		if dto.TaxRate.Equal(dto.TaxRate.Truncate(0)) {
			taxRateLabel = fmt.Sprintf("%s%%", dto.TaxRate.Truncate(0).String())
		}

		out = append(out, printapi.DataItem{
			BizID: custID.String(),
			BizNo: stmtNo,
			Data: map[string]any{
				"senderCompany":         senderCompany,
				"statementNo":           stmtNo,
				"statementPeriod":       periodStr,
				"customerCode":          dto.CustomerCode,
				"customerName":          dto.CustomerName,
				"currencyCode":          dto.CurrencyCode,
				"currencyLabel":         formatCurrencyLabel(dto.CurrencyCode),
				"priceBasisLabel":       priceBasisLabel,
				"taxRateLabel":          taxRateLabel,
				"paymentTermName":       dto.PaymentTermName,
				"cutoffDate":            cutoffStr,
				"billDate":              billDateStr,
				"createdByName":         createdByName,
				"totalQty":              dto.TotalQty.StringFixed(2),
				"totalAmount":           fmtOptDec(dto.TotalAmount, 2),
				"totalAmountWithTax":    fmtOptDec(dto.TotalAmountWithTax, 2),
				"totalAmountUpper":      upper,
				"shipmentAmountWithTax": fmtOptDec(dto.ShipmentAmountWithTax, 2),
				"returnAmountWithTax":   returnAmtStr,
				"confirmAmountWithTax":  fmtOptDec(dto.ConfirmAmountWithTax, 2),
				"invoicedAmount":        "",
				"receivedAmount":        "",
				"payableAmount":         fmtOptDec(dto.PayableAmount, 2),
				"summaryRemarkShipment": "",
				"summaryRemarkReturn":   "",
				"summaryRemarkConfirm":  "",
				"summaryRemarkInvoiced": "",
				"summaryRemarkReceived": "",
				"summaryRemarkPayable":  "",
				"remark":                userRemark,
				"qrPayload":             stmtNo,
				"items":                 items,
			},
		})
	}
	return out, nil
}

func paramString(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	v, ok := params[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func parseParamDate(params map[string]any, key string) time.Time {
	s := strings.TrimSpace(paramString(params, key))
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func parseParamUUIDs(params map[string]any, key string) []uuid.UUID {
	if params == nil {
		return nil
	}
	raw, ok := params[key]
	if !ok || raw == nil {
		return nil
	}
	var out []uuid.UUID
	add := func(s string) {
		if id, err := uuid.Parse(strings.TrimSpace(s)); err == nil && id != uuid.Nil {
			out = append(out, id)
		}
	}
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, s := range v {
			add(s)
		}
	case string:
		for _, s := range strings.Split(v, ",") {
			add(s)
		}
	}
	return out
}

func formatStatementPeriod(from, to, now time.Time) string {
	if !from.IsZero() && !to.IsZero() {
		if from.Year() == to.Year() && from.Month() == to.Month() {
			return from.Format("2006-01")
		}
		return from.Format("2006-01-02") + " ~ " + to.Format("2006-01-02")
	}
	if !from.IsZero() {
		return from.Format("2006-01-02") + " 起"
	}
	if !to.IsZero() {
		return "截至 " + to.Format("2006-01-02")
	}
	return now.Format("2006-01")
}

func formatCurrencyLabel(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "", "CNY", "RMB":
		return "人民币 CNY"
	case "USD":
		return "美元 USD"
	case "EUR":
		return "欧元 EUR"
	case "HKD":
		return "港币 HKD"
	case "JPY":
		return "日元 JPY"
	default:
		return code
	}
}

// 避免未使用的 decimal import（保留供后续扩展）
var _ = decimal.Zero
