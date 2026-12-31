package purprint

import (
	"context"
	"strings"

	"base-admin/modules/erp/pur/internal/service"
	printapi "base-admin/modules/print/api"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const BizTypeOrder = "pur.order"

// Register 向打印网关注册采购域全部单据打印 Provider。
func Register(gw any, svc *service.Service, p Perms) {
	if svc == nil {
		return
	}
	printapi.RegisterProvider(gw, &orderProvider{svc: svc, perm: p.Order})
	registerExtraDocs(gw, svc, p)
}

type orderProvider struct {
	svc  *service.Service
	perm string
}

func (p *orderProvider) BizType() string { return BizTypeOrder }

func (p *orderProvider) Meta() printapi.BizMeta {
	return printapi.BizMeta{
		BizType:        BizTypeOrder,
		Name:           "采购订单",
		Module:         "pur",
		SupportedTypes: []string{printapi.TemplateTypeDoc, printapi.TemplateTypeOverlay},
		RequiredPerm:   p.perm,
		HeaderFields: []printapi.FieldDef{
			{Key: "billNo", Label: "订单编号", Type: printapi.FieldTypeBarcode, Example: "PO20261230001"},
			{Key: "billDate", Label: "单据日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
			{Key: "supplierCode", Label: "供应商编码", Type: printapi.FieldTypeText, Example: "SUP001"},
			{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
			{Key: "buyerName", Label: "采购员", Type: printapi.FieldTypeText, Example: "张明"},
			{Key: "warehouseName", Label: "收货仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
			{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
			{Key: "expectedDate", Label: "预计交期", Type: printapi.FieldTypeDate, Example: "2027-01-10"},
			{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
			{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "150"},
			{Key: "totalAmount", Label: "未税总额", Type: printapi.FieldTypeMoney, Example: "10000.00"},
			{Key: "totalTaxAmount", Label: "税额合计", Type: printapi.FieldTypeMoney, Example: "1300.00"},
			{Key: "totalAmountWithTax", Label: "含税总额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
			{Key: "totalAmountUpper", Label: "含税总额大写", Type: printapi.FieldTypeText, Example: "壹万壹仟叁佰元整"},
			{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PO20261230001"},
			{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: "请按包装规范贴标发货"},
			{Key: "createdByName", Label: "制单人", Type: printapi.FieldTypeText, Example: "张明"},
		},
		Tables: []printapi.TableDef{
			{
				Key:   "items",
				Label: "采购订单明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "qty", Label: "采购数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "price", Label: "未税单价", Type: printapi.FieldTypeMoney, Example: "66.67"},
					{Key: "taxRate", Label: "税率(%)", Type: printapi.FieldTypeNumber, Example: "13"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "75.33"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "7533.00"},
					{Key: "expectedDate", Label: "交货日期", Type: printapi.FieldTypeDate, Example: "2027-01-10"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			},
		},
		SampleData: map[string]any{
			"billNo":             "PO20261230001",
			"billDate":           "2026-12-30",
			"supplierCode":       "SUP001",
			"supplierName":       "华东精密机电有限公司",
			"buyerName":          "张明",
			"warehouseName":      "一号原料仓",
			"currencyCode":       "CNY",
			"expectedDate":       "2027-01-10",
			"statusLabel":        "已审核",
			"totalQty":           "150",
			"totalAmount":        "10000.00",
			"totalTaxAmount":     "1300.00",
			"totalAmountWithTax": "11300.00",
			"totalAmountUpper":   "壹万壹仟叁佰元整",
			"qrPayload":          "PO20261230001",
			"remark":             "请附出厂检验报告随货同行",
			"createdByName":      "张明",
			"items": []map[string]any{
				{
					"lineNo": 1, "itemCode": "M-10001", "itemName": "304不锈钢螺栓", "spec": "M8*30",
					"unitName": "套", "qty": "100", "price": "66.67", "taxRate": "13",
					"priceWithTax": "75.33", "amountWithTax": "7533.00", "expectedDate": "2027-01-10", "remark": "",
				},
				{
					"lineNo": 2, "itemCode": "M-10002", "itemName": "防松垫片", "spec": "M8",
					"unitName": "盒", "qty": "50", "price": "66.67", "taxRate": "13",
					"priceWithTax": "75.34", "amountWithTax": "3767.00", "expectedDate": "2027-01-10", "remark": "加急",
				},
			},
		},
	}
}

func (p *orderProvider) LoadData(ctx context.Context, req printapi.DataReq) ([]printapi.DataItem, error) {
	out := make([]printapi.DataItem, 0, len(req.IDs))
	for _, rawID := range req.IDs {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			continue
		}
		doc, err := p.svc.GetOrder(ctx, id)
		if err != nil {
			return nil, err
		}
		expDate := ""
		if doc.ExpectedDate != nil {
			expDate = doc.ExpectedDate.Format("2006-01-02")
		}
		whName := doc.WarehouseName
		if whName == "" && len(doc.WarehouseNames) > 0 {
			whName = strings.Join(doc.WarehouseNames, "、")
		}

		items := make([]map[string]any, 0, len(doc.Items))
		for _, it := range doc.Items {
			lineExp := ""
			if it.ExpectedDate != nil {
				lineExp = it.ExpectedDate.Format("2006-01-02")
			}
			items = append(items, map[string]any{
				"lineNo":        it.LineNo,
				"itemCode":      it.ItemCode,
				"itemName":      it.ItemName,
				"spec":          it.Spec,
				"unitName":      it.UnitName,
				"qty":           it.Qty.String(),
				"price":         fmtOptDec(it.Price, 2),
				"taxRate":       it.TaxRate.String(),
				"priceWithTax":  fmtOptDec(it.PriceWithTax, 2),
				"amount":        fmtOptDec(it.Amount, 2),
				"taxAmount":     fmtOptDec(it.TaxAmount, 2),
				"amountWithTax": fmtOptDec(it.AmountWithTax, 2),
				"expectedDate":  lineExp,
				"remark":        it.Remark,
			})
		}

		upper := ""
		if doc.TotalAmountWithTax != nil {
			upper = printapi.ToChineseUpper(*doc.TotalAmountWithTax)
		}

		out = append(out, printapi.DataItem{
			BizID: doc.ID.String(),
			BizNo: doc.BillNo,
			Data: map[string]any{
				"billNo":             doc.BillNo,
				"billDate":           doc.BillDate.Format("2006-01-02"),
				"supplierCode":       doc.SupplierCode,
				"supplierName":       doc.SupplierName,
				"buyerName":          doc.BuyerName,
				"warehouseName":      whName,
				"currencyCode":       doc.CurrencyCode,
				"expectedDate":       expDate,
				"statusLabel":        doc.StatusLabel,
				"totalQty":           doc.TotalQty.String(),
				"totalAmount":        fmtOptDec(doc.TotalAmount, 2),
				"totalTaxAmount":     fmtOptDec(doc.TotalTaxAmount, 2),
				"totalAmountWithTax": fmtOptDec(doc.TotalAmountWithTax, 2),
				"totalAmountUpper":   upper,
				"qrPayload":          doc.BillNo,
				"remark":             doc.Remark,
				"createdByName":      doc.CreatedByName,
				"items":              items,
			},
		})
	}
	return out, nil
}

func fmtOptDec(v *decimal.Decimal, scale int32) string {
	if v == nil {
		return "***"
	}
	return v.StringFixed(scale)
}
