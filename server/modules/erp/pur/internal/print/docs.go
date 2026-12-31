package purprint

import (
	"context"

	"base-admin/modules/erp/internal/printhelper"
	"base-admin/modules/erp/pur/internal/service"
	printapi "base-admin/modules/print/api"

	"github.com/google/uuid"
)

const (
	BizTypeRequisition = "pur.requisition"
	BizTypePriceList   = "pur.price_list"
	BizTypePriceChange = "pur.price_change"
	BizTypeRFQ         = "pur.rfq"
	BizTypeQuote       = "pur.quote"
	BizTypeOrderChange = "pur.order_change"
	BizTypeReceive     = "pur.receive"
	BizTypeReceipt     = "pur.receipt"
	BizTypeReturn      = "pur.return"
	BizTypeShipment    = "pur.shipment"
)

// Perms 采购域各单据的只读查询权限码。
type Perms struct {
	Requisition string
	PriceList   string
	PriceChange string
	RFQ         string
	Quote       string
	Order       string
	OrderChange string
	Receive     string
	Receipt     string
	Return      string
	Shipment    string
}

func registerExtraDocs(gw any, svc *service.Service, p Perms) {
	// 1. 采购申请单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeRequisition,
			Name:         "采购申请单",
			Module:       "pur",
			RequiredPerm: p.Requisition,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "申请单号", Type: printapi.FieldTypeBarcode, Example: "PR20261230001"},
				{Key: "billDate", Label: "单据日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "deptName", Label: "申请部门", Type: printapi.FieldTypeText, Example: "生产部"},
				{Key: "applicantName", Label: "申请人", Type: printapi.FieldTypeText, Example: "陈明"},
				{Key: "requiredDate", Label: "需求日期", Type: printapi.FieldTypeDate, Example: "2027-01-10"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "100"},
				{Key: "estAmountWithTax", Label: "预估含税总额", Type: printapi.FieldTypeMoney, Example: "5650.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "伍仟陆佰伍拾元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PR20261230001"},
				{Key: "remark", Label: "申请说明", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "采购申请明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "qty", Label: "申请数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "estPriceWithTax", Label: "预估含税单价", Type: printapi.FieldTypeMoney, Example: "56.50"},
					{Key: "estAmountWithTax", Label: "预估含税金额", Type: printapi.FieldTypeMoney, Example: "5650.00"},
					{Key: "requiredDate", Label: "需求日期", Type: printapi.FieldTypeDate, Example: "2027-01-10"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetRequisition(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 2. 采购价目表
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypePriceList,
			Name:         "采购价目表",
			Module:       "pur",
			RequiredPerm: p.PriceList,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "价目表号", Type: printapi.FieldTypeBarcode, Example: "PPL20261230001"},
				{Key: "name", Label: "价目表名称", Type: printapi.FieldTypeText, Example: "2027年度华东供应商框架价"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
				{Key: "effectiveFrom", Label: "生效日期", Type: printapi.FieldTypeDate, Example: "2027-01-01"},
				{Key: "effectiveTo", Label: "失效日期", Type: printapi.FieldTypeDate, Example: "2027-12-31"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PPL20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "价目明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "minQty", Label: "起订量", Type: printapi.FieldTypeNumber, Example: "10"},
					{Key: "price", Label: "未税单价", Type: printapi.FieldTypeMoney, Example: "50.00"},
					{Key: "taxRate", Label: "税率(%)", Type: printapi.FieldTypeNumber, Example: "13"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "56.50"},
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

	// 3. 采购价目变更单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypePriceChange,
			Name:         "采购价目变更单",
			Module:       "pur",
			RequiredPerm: p.PriceChange,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "变更单号", Type: printapi.FieldTypeBarcode, Example: "PPC20261230001"},
				{Key: "billDate", Label: "变更日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "priceListBillNo", Label: "原价目表号", Type: printapi.FieldTypeText, Example: "PPL20261230001"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "changeReason", Label: "调价原因", Type: printapi.FieldTypeText, Example: "原材料价格波动"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PPC20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "调价明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "oldPriceWithTax", Label: "原含税单价", Type: printapi.FieldTypeMoney, Example: "56.50"},
					{Key: "newPriceWithTax", Label: "新含税单价", Type: printapi.FieldTypeMoney, Example: "54.00"},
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

	// 4. 采购询价单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeRFQ,
			Name:         "采购询价单",
			Module:       "pur",
			RequiredPerm: p.RFQ,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "询价单号", Type: printapi.FieldTypeBarcode, Example: "RFQ20261230001"},
				{Key: "title", Label: "询价主题", Type: printapi.FieldTypeText, Example: "Q1紧固件年度询价"},
				{Key: "billDate", Label: "询价日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "buyerName", Label: "采购员", Type: printapi.FieldTypeText, Example: "张明"},
				{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "询价中"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "RFQ20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "询价物料明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "qty", Label: "询价数量", Type: printapi.FieldTypeNumber, Example: "500"},
					{Key: "requiredDate", Label: "需求日期", Type: printapi.FieldTypeDate, Example: "2027-01-15"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetRFQ(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 5. 供应商报价单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeQuote,
			Name:         "供应商报价单",
			Module:       "pur",
			RequiredPerm: p.Quote,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "报价单号", Type: printapi.FieldTypeBarcode, Example: "PQ20261230001"},
				{Key: "rfqBillNo", Label: "关联询价单", Type: printapi.FieldTypeText, Example: "RFQ20261230001"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "quoteDate", Label: "报价日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
				{Key: "totalAmountWithTax", Label: "含税总额", Type: printapi.FieldTypeMoney, Example: "28250.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "贰万捌仟贰佰伍拾元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PQ20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "报价明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "qty", Label: "报价数量", Type: printapi.FieldTypeNumber, Example: "500"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "56.50"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "28250.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetQuote(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 6. 采购订单变更单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeOrderChange,
			Name:         "采购订单变更单",
			Module:       "pur",
			RequiredPerm: p.OrderChange,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "变更单号", Type: printapi.FieldTypeBarcode, Example: "POC20261230001"},
				{Key: "billDate", Label: "变更日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "orderBillNo", Label: "原订单号", Type: printapi.FieldTypeText, Example: "PO20261230001"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "changeReason", Label: "变更原因", Type: printapi.FieldTypeText, Example: "交期与数量调整"},
				{Key: "oldAmountWithTax", Label: "原含税总额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
				{Key: "newAmountWithTax", Label: "新含税总额", Type: printapi.FieldTypeMoney, Example: "13560.00"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "POC20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "变更明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "changeType", Label: "变更类型", Type: printapi.FieldTypeText, Example: "修改"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "oldQty", Label: "原数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "newQty", Label: "新数量", Type: printapi.FieldTypeNumber, Example: "120"},
					{Key: "oldPriceWithTax", Label: "原含税单价", Type: printapi.FieldTypeMoney, Example: "75.33"},
					{Key: "newPriceWithTax", Label: "新含税单价", Type: printapi.FieldTypeMoney, Example: "75.33"},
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

	// 7. 采购收料单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeReceive,
			Name:         "采购收料单",
			Module:       "pur",
			RequiredPerm: p.Receive,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "收料单号", Type: printapi.FieldTypeBarcode, Example: "PRV20261230001"},
				{Key: "billDate", Label: "收料日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "orderBillNo", Label: "采购订单号", Type: printapi.FieldTypeText, Example: "PO20261230001"},
				{Key: "warehouseName", Label: "收货仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "receiverName", Label: "收料人", Type: printapi.FieldTypeText, Example: "李仓管"},
				{Key: "trackingNo", Label: "快递/运单号", Type: printapi.FieldTypeText, Example: "SF1234567890"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "100"},
				{Key: "totalAmountWithTax", Label: "含税总额", Type: printapi.FieldTypeMoney, Example: "7533.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "柒仟伍佰叁拾叁元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PRV20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "收料明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "qty", Label: "收料数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "75.33"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "7533.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetReceive(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 8. 采购入库单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeReceipt,
			Name:         "采购入库单",
			Module:       "pur",
			RequiredPerm: p.Receipt,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "入库单号", Type: printapi.FieldTypeBarcode, Example: "GRN20261230001"},
				{Key: "billDate", Label: "入库日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "orderBillNo", Label: "采购订单号", Type: printapi.FieldTypeText, Example: "PO20261230001"},
				{Key: "warehouseName", Label: "入库仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "buyerName", Label: "采购员", Type: printapi.FieldTypeText, Example: "张明"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已过账"},
				{Key: "totalQty", Label: "合计入库数", Type: printapi.FieldTypeNumber, Example: "100"},
				{Key: "totalAmount", Label: "未税总额", Type: printapi.FieldTypeMoney, Example: "6666.37"},
				{Key: "totalAmountWithTax", Label: "含税总额", Type: printapi.FieldTypeMoney, Example: "7533.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "柒仟伍佰叁拾叁元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "GRN20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "采购入库明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "locationCode", Label: "库位", Type: printapi.FieldTypeText, Example: "A-01-01"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261230"},
					{Key: "qty", Label: "入库数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "75.33"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "7533.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetReceipt(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 9. 采购退料单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeReturn,
			Name:         "采购退料单",
			Module:       "pur",
			RequiredPerm: p.Return,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "退料单号", Type: printapi.FieldTypeBarcode, Example: "PRT20261230001"},
				{Key: "billDate", Label: "退料日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "warehouseName", Label: "退料仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "returnReason", Label: "退料原因", Type: printapi.FieldTypeText, Example: "外观检验不合格"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已过账"},
				{Key: "totalQty", Label: "合计退料数", Type: printapi.FieldTypeNumber, Example: "10"},
				{Key: "totalAmountWithTax", Label: "退料含税总额", Type: printapi.FieldTypeMoney, Example: "753.30"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "柒佰伍拾叁元叁角整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PRT20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "采购退料明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261230"},
					{Key: "qty", Label: "退料数量", Type: printapi.FieldTypeNumber, Example: "10"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "75.33"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "753.30"},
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

	// 10. 采购发运单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeShipment,
			Name:         "采购发运单",
			Module:       "pur",
			RequiredPerm: p.Shipment,
			HeaderFields: []printapi.FieldDef{
				{Key: "shipmentNo", Label: "发运单号", Type: printapi.FieldTypeBarcode, Example: "PSH20261230001"},
				{Key: "supplierName", Label: "供应商名称", Type: printapi.FieldTypeText, Example: "华东精密机电有限公司"},
				{Key: "warehouseName", Label: "目的仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "carrier", Label: "物流承运商", Type: printapi.FieldTypeText, Example: "顺丰速运"},
				{Key: "trackingNo", Label: "运单号", Type: printapi.FieldTypeText, Example: "SF1234567890"},
				{Key: "senderName", Label: "发货人", Type: printapi.FieldTypeText, Example: "赵六"},
				{Key: "senderPhone", Label: "发货电话", Type: printapi.FieldTypeText, Example: "13800138000"},
				{Key: "shippingAddress", Label: "收货地址", Type: printapi.FieldTypeText, Example: "浙江省杭州市滨江区"},
				{Key: "freightAmount", Label: "运费金额", Type: printapi.FieldTypeMoney, Example: "120.00"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "PSH20261230001"},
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
}
