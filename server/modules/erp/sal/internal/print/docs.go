package salprint

import (
	"context"
	"fmt"
	"strings"

	"base-admin/modules/erp/internal/printhelper"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/sal/internal/service"
	printapi "base-admin/modules/print/api"
	"base-admin/pkg/erpkit/auditmeta"

	"github.com/google/uuid"
)

const (
	BizTypePriceList   = "sal.price_list"
	BizTypePriceChange = "sal.price_change"
	BizTypeQuotation   = "sal.quotation"
	BizTypeOrder       = "sal.order"
	BizTypeOrderChange = "sal.order_change"
	BizTypeReturn      = "sal.return"
	BizTypeShipment    = "sal.shipment"
)

// Perms 销售域各单据的只读查询权限码。
type Perms struct {
	PriceList   string
	PriceChange string
	Quotation   string
	Order       string
	OrderChange string
	Outbound    string
	Return      string
	Shipment    string
	Analytics   string
}

func registerExtraDocs(gw any, svc *service.Service, p Perms) {
	// 1. 销售价目表
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypePriceList,
			Name:         "销售价目表",
			Module:       "sal",
			RequiredPerm: p.PriceList,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "价目表号", Type: printapi.FieldTypeBarcode, Example: "SPL20261230001"},
				{Key: "name", Label: "价目表名称", Type: printapi.FieldTypeText, Example: "2027标准客户目录价"},
				{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "开物创新"},
				{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
				{Key: "effectiveFrom", Label: "生效日期", Type: printapi.FieldTypeDate, Example: "2027-01-01"},
				{Key: "effectiveTo", Label: "失效日期", Type: printapi.FieldTypeDate, Example: "2027-12-31"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "SPL20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "销售价目明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "V2.1"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
					{Key: "minQty", Label: "起订量", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "price", Label: "未税单价", Type: printapi.FieldTypeMoney, Example: "500.00"},
					{Key: "taxRate", Label: "税率(%)", Type: printapi.FieldTypeNumber, Example: "13"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "565.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetPriceList(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 2. 销售价目变更单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypePriceChange,
			Name:         "销售价目变更单",
			Module:       "sal",
			RequiredPerm: p.PriceChange,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "变更单号", Type: printapi.FieldTypeBarcode, Example: "SPC20261230001"},
				{Key: "billDate", Label: "变更日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "priceListBillNo", Label: "原价目表号", Type: printapi.FieldTypeText, Example: "SPL20261230001"},
				{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "开物创新"},
				{Key: "changeReason", Label: "调价原因", Type: printapi.FieldTypeText, Example: "年度商务返利调整"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "SPC20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "销售调价明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
					{Key: "oldPriceWithTax", Label: "原含税单价", Type: printapi.FieldTypeMoney, Example: "565.00"},
					{Key: "newPriceWithTax", Label: "新含税单价", Type: printapi.FieldTypeMoney, Example: "550.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetPriceChange(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 3. 销售报价单
	printapi.RegisterProvider(gw, &quotationProvider{svc: svc, perm: p.Quotation})

	// 4. 销售订单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeOrder,
			Name:         "销售订单",
			Module:       "sal",
			RequiredPerm: p.Order,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "销售单号", Type: printapi.FieldTypeBarcode, Example: "SO20261230001"},
				{Key: "billDate", Label: "订单日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "customerCode", Label: "客户编码", Type: printapi.FieldTypeText, Example: "CUS009"},
				{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "开物创新"},
				{Key: "ownerName", Label: "销售员", Type: printapi.FieldTypeText, Example: "林经理"},
				{Key: "warehouseName", Label: "发货仓库", Type: printapi.FieldTypeText, Example: "成品一仓"},
				{Key: "expectedDate", Label: "要求交期", Type: printapi.FieldTypeDate, Example: "2027-01-15"},
				{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "20"},
				{Key: "totalAmount", Label: "未税总额", Type: printapi.FieldTypeMoney, Example: "10000.00"},
				{Key: "totalTaxAmount", Label: "税额合计", Type: printapi.FieldTypeMoney, Example: "1300.00"},
				{Key: "totalAmountWithTax", Label: "含税总额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
				{Key: "totalAmountUpper", Label: "含税总额大写", Type: printapi.FieldTypeText, Example: "壹万壹仟叁佰元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "SO20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "销售订单明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "V2.1"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
					{Key: "qty", Label: "订购数量", Type: printapi.FieldTypeNumber, Example: "20"},
					{Key: "price", Label: "未税单价", Type: printapi.FieldTypeMoney, Example: "500.00"},
					{Key: "taxRate", Label: "税率(%)", Type: printapi.FieldTypeNumber, Example: "13"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "565.00"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
					{Key: "expectedDate", Label: "交货日期", Type: printapi.FieldTypeDate, Example: "2027-01-15"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetOrder(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 5. 销售订单变更单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeOrderChange,
			Name:         "销售订单变更单",
			Module:       "sal",
			RequiredPerm: p.OrderChange,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "变更单号", Type: printapi.FieldTypeBarcode, Example: "SOC20261230001"},
				{Key: "billDate", Label: "变更日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "orderBillNo", Label: "原销售单号", Type: printapi.FieldTypeText, Example: "SO20261230001"},
				{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "开物创新"},
				{Key: "changeReason", Label: "变更原因", Type: printapi.FieldTypeText, Example: "客户追加数量"},
				{Key: "oldAmountWithTax", Label: "原含税总额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
				{Key: "newAmountWithTax", Label: "新含税总额", Type: printapi.FieldTypeMoney, Example: "16950.00"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "SOC20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "变更明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "changeType", Label: "变更类型", Type: printapi.FieldTypeText, Example: "修改"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
					{Key: "oldQty", Label: "原数量", Type: printapi.FieldTypeNumber, Example: "20"},
					{Key: "newQty", Label: "新数量", Type: printapi.FieldTypeNumber, Example: "30"},
					{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetOrderChange(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 6. 销售退货单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeReturn,
			Name:         "销售退货单",
			Module:       "sal",
			RequiredPerm: p.Return,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "退货单号", Type: printapi.FieldTypeBarcode, Example: "SRT20261230001"},
				{Key: "billDate", Label: "退货日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "开物创新"},
				{Key: "warehouseName", Label: "退入仓库", Type: printapi.FieldTypeText, Example: "成品一仓"},
				{Key: "returnReason", Label: "退货原因", Type: printapi.FieldTypeText, Example: "客户需求变更"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已过账"},
				{Key: "totalQty", Label: "合计退货数", Type: printapi.FieldTypeNumber, Example: "2"},
				{Key: "totalAmountWithTax", Label: "退货含税总额", Type: printapi.FieldTypeMoney, Example: "1130.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "壹仟壹佰叁拾元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "SRT20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "销售退货明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "V2.1"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261230"},
					{Key: "qty", Label: "退货数量", Type: printapi.FieldTypeNumber, Example: "2"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "565.00"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "1130.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetReturn(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 7. 销售发运物流单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeShipment,
			Name:         "发运物流单",
			Module:       "sal",
			RequiredPerm: p.Shipment,
			HeaderFields: []printapi.FieldDef{
				{Key: "shipmentNo", Label: "发运单号", Type: printapi.FieldTypeBarcode, Example: "SHP20261230001"},
				{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "开物创新"},
				{Key: "carrier", Label: "物流承运商", Type: printapi.FieldTypeText, Example: "顺丰速运"},
				{Key: "trackingNo", Label: "运单号", Type: printapi.FieldTypeText, Example: "SF9876543210"},
				{Key: "receiverName", Label: "收货联系人", Type: printapi.FieldTypeText, Example: "王银桦"},
				{Key: "receiverPhone", Label: "收货联系电话", Type: printapi.FieldTypeText, Example: "13588364479"},
				{Key: "shippingAddress", Label: "送货地址", Type: printapi.FieldTypeText, Example: "浙江省杭州市滨江区"},
				{Key: "freightAmount", Label: "运费金额", Type: printapi.FieldTypeMoney, Example: "80.00"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "SHP20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetShipment(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.ShipmentNo, doc, nil
		},
	))

	// 8. 客户对账单（销售分析报表打印）
	printapi.RegisterProvider(gw, &statementProvider{svc: svc, perm: p.Analytics})
}

type quotationProvider struct {
	svc  *service.Service
	perm string
}

func (p *quotationProvider) BizType() string { return BizTypeQuotation }

func (p *quotationProvider) Meta() printapi.BizMeta {
	return printapi.BizMeta{
		BizType:        BizTypeQuotation,
		Name:           "销售报价单",
		Module:         "sal",
		SupportedTypes: []string{printapi.TemplateTypeDoc, printapi.TemplateTypeOverlay},
		RequiredPerm:   p.perm,
		HeaderFields: []printapi.FieldDef{
			{Key: "billNo", Label: "报价单号", Type: printapi.FieldTypeBarcode, Example: "UP-BJ26123101"},
			{Key: "billDate", Label: "报价日期", Type: printapi.FieldTypeDate, Example: "2026-12-31"},
			{Key: "customerCode", Label: "客户编码", Type: printapi.FieldTypeText, Example: "CUS001"},
			{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "上海仙工智能科技股份有限公司"},
			{Key: "customerAddress", Label: "客户地址", Type: printapi.FieldTypeText, Example: "上海市浦东新区锦绣东路2777弄11号楼"},
			{Key: "customerContact", Label: "客户联系人", Type: printapi.FieldTypeText, Example: "黄丽萍"},
			{Key: "customerPhone", Label: "客户联系电话", Type: printapi.FieldTypeText, Example: "13800138000"},
			{Key: "senderCompany", Label: "我方公司", Type: printapi.FieldTypeText, Example: "紫辰微科技（苏州）有限公司"},
			{Key: "senderAddress", Label: "我方地址", Type: printapi.FieldTypeText, Example: "中国江苏省苏州市工业园区金鸡湖大道99号24幢"},
			{Key: "senderContact", Label: "我方联系人", Type: printapi.FieldTypeText, Example: "陈静文"},
			{Key: "senderPhone", Label: "我方联系电话", Type: printapi.FieldTypeText, Example: "13800138001"},
			{Key: "ownerName", Label: "销售员", Type: printapi.FieldTypeText, Example: "陈静文"},
			{Key: "validFrom", Label: "有效起期", Type: printapi.FieldTypeDate, Example: "2026-12-31"},
			{Key: "validTo", Label: "有效截止日期", Type: printapi.FieldTypeDate, Example: "2027-01-30"},
			{Key: "paymentTermName", Label: "付款方式", Type: printapi.FieldTypeText, Example: "月结60天，电汇"},
			{Key: "taxRateLabel", Label: "税率说明", Type: printapi.FieldTypeText, Example: "13% VAT"},
			{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
			{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
			{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "20"},
			{Key: "totalAmount", Label: "未税总额", Type: printapi.FieldTypeMoney, Example: "10000.00"},
			{Key: "totalTaxAmount", Label: "税额合计", Type: printapi.FieldTypeMoney, Example: "1300.00"},
			{Key: "totalAmountWithTax", Label: "含税总额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
			{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "壹万壹仟叁佰元整"},
			{Key: "createdByName", Label: "制单人", Type: printapi.FieldTypeText, Example: "陈静文"},
			{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "UP-BJ26123101"},
			{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
		},
		Tables: []printapi.TableDef{{
			Key:   "items",
			Label: "报价明细",
			Columns: []printapi.FieldDef{
				{Key: "lineNo", Label: "序号", Type: printapi.FieldTypeNumber, Example: "1"},
				{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
				{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
				{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "V2.1"},
				{Key: "itemDesc", Label: "物料描述", Type: printapi.FieldTypeText, Example: "智能控制器主板 V2.1"},
				{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
				{Key: "qty", Label: "数量", Type: printapi.FieldTypeNumber, Example: "20"},
				{Key: "price", Label: "单价(未税)", Type: printapi.FieldTypeMoney, Example: "500.00"},
				{Key: "taxRate", Label: "税率(%)", Type: printapi.FieldTypeNumber, Example: "13"},
				{Key: "priceWithTax", Label: "单价(含税)", Type: printapi.FieldTypeMoney, Example: "565.00"},
				{Key: "amount", Label: "未税金额", Type: printapi.FieldTypeMoney, Example: "10000.00"},
				{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
		}},
		SampleData: map[string]any{
			"billNo":             "UP-BJ26123101",
			"billDate":           "2026-12-31",
			"customerCode":       "CUS001",
			"customerName":       "上海仙工智能科技股份有限公司",
			"customerAddress":    "上海市浦东新区锦绣东路2777弄11号楼",
			"customerContact":    "黄丽萍",
			"customerPhone":      "13800138000",
			"senderCompany":      "紫辰微科技（苏州）有限公司",
			"senderAddress":      "中国江苏省苏州市工业园区金鸡湖大道99号24幢",
			"senderContact":      "陈静文",
			"senderPhone":        "13800138001",
			"ownerName":          "陈静文",
			"validFrom":          "2026-12-31",
			"validTo":            "2027-01-30",
			"paymentTermName":    "月结60天，电汇",
			"taxRateLabel":       "13% VAT",
			"currencyCode":       "CNY",
			"statusLabel":        "已审核",
			"totalQty":           "20",
			"totalAmount":        "10000.00",
			"totalTaxAmount":     "1300.00",
			"totalAmountWithTax": "11300.00",
			"totalAmountUpper":   "壹万壹仟叁佰元整",
			"createdByName":      "陈静文",
			"qrPayload":          "UP-BJ26123101",
			"remark":             "",
			"items": []map[string]any{
				{
					"lineNo": 1, "itemCode": "FG-1001", "itemName": "智能控制器主板",
					"spec": "V2.1", "itemDesc": "智能控制器主板 V2.1", "unitName": "台",
					"qty": "20", "price": "500.00", "taxRate": "13", "priceWithTax": "565.00",
					"amount": "10000.00", "amountWithTax": "11300.00", "remark": "",
				},
			},
		},
	}
}

func (p *quotationProvider) LoadData(ctx context.Context, req printapi.DataReq) ([]printapi.DataItem, error) {
	out := make([]printapi.DataItem, 0, len(req.IDs))
	for _, rawID := range req.IDs {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			continue
		}
		doc, err := p.svc.GetQuotation(ctx, id)
		if err != nil {
			return nil, err
		}

		// 客户联系人/电话/地址及默认付款方式回退
		var customerContact, customerPhone, customerAddress string
		paymentTermName := strings.TrimSpace(doc.PaymentTermName)
		if doc.CustomerID != uuid.Nil {
			if mdmSvc := p.svc.MDM(); mdmSvc != nil {
				if deliv, dErr := mdmSvc.GetPartnerDeliveryInfo(ctx, mdmapi.PartnerTypeCustomer, doc.CustomerID); dErr == nil && deliv != nil {
					customerContact = strings.TrimSpace(deliv.ReceiverName)
					customerPhone = strings.TrimSpace(deliv.ReceiverPhone)
					customerAddress = strings.TrimSpace(deliv.ShippingAddress)
				}
				if paymentTermName == "" {
					if cust, cErr := mdmSvc.GetPartner(ctx, mdmapi.PartnerTypeCustomer, doc.CustomerID); cErr == nil && cust != nil {
						if cust.PaymentTermID != nil && *cust.PaymentTermID != uuid.Nil {
							if pt, ptErr := mdmSvc.GetPaymentTerm(ctx, *cust.PaymentTermID); ptErr == nil && pt != nil {
								paymentTermName = strings.TrimSpace(pt.TermName)
							}
						}
						if paymentTermName == "" && cust.CreditDays > 0 {
							paymentTermName = fmt.Sprintf("月结%d天", cust.CreditDays)
						}
					}
				}
			}
		}

		// 本方公司/联系人/电话/地址
		var senderCompany, senderContact, senderPhone, senderAddress string
		if billSvc := p.svc.Bill(); billSvc != nil {
			if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_company"); err == nil {
				senderCompany = strings.TrimSpace(v)
			}
			if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_contact"); err == nil {
				senderContact = strings.TrimSpace(v)
			}
			if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_phone"); err == nil {
				senderPhone = strings.TrimSpace(v)
			}
			if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_address"); err == nil {
				senderAddress = strings.TrimSpace(v)
			}
		}
		// 报价单我方联系人优先取单据销售员（去职位），其次业务参数，再其次租户/顶级部门/制单人
		if owner := stripPersonTitle(doc.OwnerName); owner != "" {
			senderContact = owner
		}
		if senderCompany == "" || senderContact == "" || senderPhone == "" {
			org := auditmeta.ResolveOrgCompany(ctx)
			if senderCompany == "" {
				senderCompany = org.CompanyName
			}
			if senderContact == "" {
				senderContact = org.ContactName
			}
			if senderPhone == "" {
				senderPhone = org.ContactPhone
			}
		}
		if senderContact == "" {
			senderContact = doc.CreatedByName
		}

		taxRateLabel := "13% VAT"
		items := make([]map[string]any, 0, len(doc.Items))
		for idx, it := range doc.Items {
			if idx == 0 && !it.TaxRate.IsZero() {
				taxRateLabel = fmt.Sprintf("%s%% VAT", it.TaxRate.String())
			}
			itemDesc := strings.TrimSpace(it.ItemName)
			if spec := strings.TrimSpace(it.Spec); spec != "" {
				itemDesc = strings.TrimSpace(itemDesc + " " + spec)
			}
			items = append(items, map[string]any{
				"lineNo":        it.LineNo,
				"itemCode":      it.ItemCode,
				"itemName":      it.ItemName,
				"spec":          it.Spec,
				"itemDesc":      itemDesc,
				"unitName":      it.UnitName,
				"qty":           it.Qty.String(),
				"price":         fmtOptDec(it.Price, 2),
				"taxRate":       it.TaxRate.String(),
				"priceWithTax":  fmtOptDec(it.PriceWithTax, 2),
				"amount":        fmtOptDec(it.Amount, 2),
				"amountWithTax": fmtOptDec(it.AmountWithTax, 2),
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
				"customerCode":       doc.CustomerCode,
				"customerName":       doc.CustomerName,
				"customerAddress":    customerAddress,
				"customerContact":    customerContact,
				"customerPhone":      customerPhone,
				"senderCompany":      senderCompany,
				"senderAddress":      senderAddress,
				"senderContact":      stripPersonTitle(senderContact),
				"senderPhone":        senderPhone,
				"ownerName":          stripPersonTitle(doc.OwnerName),
				"validFrom":          doc.ValidFrom.Format("2006-01-02"),
				"validTo":            doc.ValidTo.Format("2006-01-02"),
				"paymentTermName":    paymentTermName,
				"taxRateLabel":       taxRateLabel,
				"currencyCode":       doc.CurrencyCode,
				"statusLabel":        doc.StatusLabel,
				"totalQty":           doc.TotalQty.String(),
				"totalAmount":        fmtOptDec(doc.TotalAmount, 2),
				"totalTaxAmount":     fmtOptDec(doc.TotalTaxAmount, 2),
				"totalAmountWithTax": fmtOptDec(doc.TotalAmountWithTax, 2),
				"totalAmountUpper":   upper,
				"createdByName":      stripPersonTitle(doc.CreatedByName),
				"qrPayload":          doc.BillNo,
				"remark":             doc.Remark,
				"items":              items,
			},
		})
	}
	return out, nil
}
