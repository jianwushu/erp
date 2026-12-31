package mfgprint

import (
	"context"

	"base-admin/modules/erp/internal/printhelper"
	"base-admin/modules/erp/mfg/internal/service"
	printapi "base-admin/modules/print/api"

	"github.com/google/uuid"
)

const (
	BizTypeOrder       = "mfg.order"
	BizTypeOrderChange = "mfg.order_change"
	BizTypePick        = "mfg.pick"
	BizTypeReceipt     = "mfg.receipt"
	BizTypeReturn      = "mfg.return"
)

// Perms 生产域各单据的只读查询权限码。
type Perms struct {
	Order       string
	OrderChange string
	Pick        string
	Receipt     string
	Return      string
}

// Register 向打印网关注册生产域全部单据打印 Provider。
func Register(gw any, svc *service.Service, p Perms) {
	if svc == nil {
		return
	}

	// 1. 生产订单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeOrder,
			Name:         "生产订单",
			Module:       "mfg",
			RequiredPerm: p.Order,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "生产单号", Type: printapi.FieldTypeBarcode, Example: "MO20261230001"},
				{Key: "billDate", Label: "单据日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "itemCode", Label: "成品编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
				{Key: "itemName", Label: "成品名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
				{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "V2.1"},
				{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
				{Key: "planQty", Label: "计划数量", Type: printapi.FieldTypeNumber, Example: "100"},
				{Key: "completedQty", Label: "已完工数量", Type: printapi.FieldTypeNumber, Example: "40"},
				{Key: "planStartDate", Label: "计划开工日期", Type: printapi.FieldTypeDate, Example: "2027-01-02"},
				{Key: "planEndDate", Label: "计划完工日期", Type: printapi.FieldTypeDate, Example: "2027-01-12"},
				{Key: "targetWhName", Label: "入库仓库", Type: printapi.FieldTypeText, Example: "成品一仓"},
				{Key: "ownerName", Label: "负责人", Type: printapi.FieldTypeText, Example: "陈工"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "生产中"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "MO20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "boms",
				Label: "生产用料清单",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "childItemCode", Label: "子件编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "childItemName", Label: "子件名称", Type: printapi.FieldTypeText, Example: "主控芯片"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "ARM-M4"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "颗"},
					{Key: "qtyPer", Label: "单耗", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "requiredQty", Label: "需求数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "issuedQty", Label: "已领数量", Type: printapi.FieldTypeNumber, Example: "50"},
					{Key: "issueWhName", Label: "发料仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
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

	// 2. 生产订单变更单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeOrderChange,
			Name:         "生产订单变更单",
			Module:       "mfg",
			RequiredPerm: p.OrderChange,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "变更单号", Type: printapi.FieldTypeBarcode, Example: "MOC20261230001"},
				{Key: "billDate", Label: "变更日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "orderBillNo", Label: "原生产单号", Type: printapi.FieldTypeText, Example: "MO20261230001"},
				{Key: "changeSeq", Label: "变更次序", Type: printapi.FieldTypeNumber, Example: "1"},
				{Key: "oldPlanQty", Label: "原计划数量", Type: printapi.FieldTypeNumber, Example: "100"},
				{Key: "newPlanQty", Label: "新计划数量", Type: printapi.FieldTypeNumber, Example: "120"},
				{Key: "changeReason", Label: "变更原因", Type: printapi.FieldTypeText, Example: "客户追加订单数量"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "MOC20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "用料变更明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "changeType", Label: "变更类型", Type: printapi.FieldTypeText, Example: "修改"},
					{Key: "childItemCode", Label: "子件编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "childItemName", Label: "子件名称", Type: printapi.FieldTypeText, Example: "主控芯片"},
					{Key: "oldRequiredQty", Label: "原需求数", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "newRequiredQty", Label: "新需求数", Type: printapi.FieldTypeNumber, Example: "120"},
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

	// 3. 生产领料单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypePick,
			Name:         "生产领料单",
			Module:       "mfg",
			RequiredPerm: p.Pick,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "领料单号", Type: printapi.FieldTypeBarcode, Example: "MPK20261230001"},
				{Key: "billDate", Label: "领料日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "orderBillNo", Label: "关联生产单号", Type: printapi.FieldTypeText, Example: "MO20261230001"},
				{Key: "warehouseName", Label: "发料仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "pickerName", Label: "领料人", Type: printapi.FieldTypeText, Example: "周师傅"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计领料数", Type: printapi.FieldTypeNumber, Example: "100"},
				{Key: "totalCost", Label: "领料成本总额", Type: printapi.FieldTypeMoney, Example: "3000.00"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "MPK20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "领料明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "主控芯片"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "ARM-M4"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "颗"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261201"},
					{Key: "qty", Label: "领料数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetPick(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 4. 生产入库单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeReceipt,
			Name:         "生产入库单",
			Module:       "mfg",
			RequiredPerm: p.Receipt,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "完工入库单号", Type: printapi.FieldTypeBarcode, Example: "MRC20261230001"},
				{Key: "billDate", Label: "入库日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "orderBillNo", Label: "关联生产单号", Type: printapi.FieldTypeText, Example: "MO20261230001"},
				{Key: "warehouseName", Label: "入库仓库", Type: printapi.FieldTypeText, Example: "成品一仓"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计入库数", Type: printapi.FieldTypeNumber, Example: "50"},
				{Key: "totalCost", Label: "入库成本总额", Type: printapi.FieldTypeMoney, Example: "12000.00"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "MRC20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "生产入库明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "成品编码", Type: printapi.FieldTypeText, Example: "FG-1001"},
					{Key: "itemName", Label: "成品名称", Type: printapi.FieldTypeText, Example: "智能控制器主板"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "V2.1"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261230"},
					{Key: "qty", Label: "合格入库数", Type: printapi.FieldTypeNumber, Example: "50"},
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

	// 5. 生产退料单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeReturn,
			Name:         "生产退料单",
			Module:       "mfg",
			RequiredPerm: p.Return,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "退料单号", Type: printapi.FieldTypeBarcode, Example: "MRT20261230001"},
				{Key: "billDate", Label: "退料日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "orderBillNo", Label: "关联生产单号", Type: printapi.FieldTypeText, Example: "MO20261230001"},
				{Key: "warehouseName", Label: "退入仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "returnType", Label: "退料类型", Type: printapi.FieldTypeText, Example: "余料退回"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计退料数", Type: printapi.FieldTypeNumber, Example: "10"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "MRT20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "退料明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "主控芯片"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "ARM-M4"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "颗"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261201"},
					{Key: "qty", Label: "退料数量", Type: printapi.FieldTypeNumber, Example: "10"},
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
}
