package invprint

import (
	"context"

	"base-admin/modules/erp/internal/printhelper"
	"base-admin/modules/erp/inv/internal/service"
	printapi "base-admin/modules/print/api"

	"github.com/google/uuid"
)

const (
	BizTypeInit        = "inv.init"
	BizTypeOtherIn     = "inv.other_in"
	BizTypeOtherOut    = "inv.other_out"
	BizTypeTransfer    = "inv.transfer"
	BizTypeRequisition = "inv.requisition"
)

// Perms 库存域各单据的只读查询权限码。
type Perms struct {
	Init        string
	OtherIn     string
	OtherOut    string
	Transfer    string
	Requisition string
}

// Register 向打印网关注册库存域全部单据打印 Provider。
func Register(gw any, svc *service.Service, p Perms) {
	if svc == nil {
		return
	}

	// 1. 期初库存单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeInit,
			Name:         "期初库存单",
			Module:       "inv",
			RequiredPerm: p.Init,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "单据编号", Type: printapi.FieldTypeBarcode, Example: "INI20261230001"},
				{Key: "billDate", Label: "单据日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "whName", Label: "仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "100"},
				{Key: "totalAmount", Label: "合计成本金额", Type: printapi.FieldTypeMoney, Example: "5000.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "伍仟元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "INI20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: "系统上线期初建账"},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "期初库存明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "locCode", Label: "库位", Type: printapi.FieldTypeText, Example: "A-01-01"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261201"},
					{Key: "qty", Label: "期初数量", Type: printapi.FieldTypeNumber, Example: "100"},
					{Key: "unitCost", Label: "单位成本", Type: printapi.FieldTypeMoney, Example: "50.00"},
					{Key: "amount", Label: "成本金额", Type: printapi.FieldTypeMoney, Example: "5000.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetInit(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 2. 其他入库单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeOtherIn,
			Name:         "其他入库单",
			Module:       "inv",
			RequiredPerm: p.OtherIn,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "单据编号", Type: printapi.FieldTypeBarcode, Example: "OIN20261230001"},
				{Key: "billDate", Label: "入库日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "whName", Label: "入库仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "reasonCode", Label: "入库原因", Type: printapi.FieldTypeText, Example: "样品入库"},
				{Key: "deptName", Label: "归属部门", Type: printapi.FieldTypeText, Example: "研发部"},
				{Key: "handlerName", Label: "经办人", Type: printapi.FieldTypeText, Example: "李华"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "50"},
				{Key: "totalAmount", Label: "未税金额", Type: printapi.FieldTypeMoney, Example: "2500.00"},
				{Key: "totalAmountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "2825.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "贰仟捌佰贰拾伍元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "OIN20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "其他入库明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "locCode", Label: "库位", Type: printapi.FieldTypeText, Example: "A-01-01"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261201"},
					{Key: "qty", Label: "入库数量", Type: printapi.FieldTypeNumber, Example: "50"},
					{Key: "unitCost", Label: "单位成本", Type: printapi.FieldTypeMoney, Example: "50.00"},
					{Key: "amount", Label: "成本金额", Type: printapi.FieldTypeMoney, Example: "2500.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetOtherIn(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 3. 其他出库单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeOtherOut,
			Name:         "其他出库单",
			Module:       "inv",
			RequiredPerm: p.OtherOut,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "单据编号", Type: printapi.FieldTypeBarcode, Example: "OOT20261230001"},
				{Key: "billDate", Label: "出库日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "whName", Label: "出库仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "reasonCode", Label: "出库原因", Type: printapi.FieldTypeText, Example: "研发领用"},
				{Key: "deptName", Label: "领用部门", Type: printapi.FieldTypeText, Example: "研发部"},
				{Key: "handlerName", Label: "经办人", Type: printapi.FieldTypeText, Example: "王强"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "20"},
				{Key: "totalAmount", Label: "出库成本总额", Type: printapi.FieldTypeMoney, Example: "1000.00"},
				{Key: "totalAmountUpper", Label: "金额大写", Type: printapi.FieldTypeText, Example: "壹仟元整"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "OOT20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: "实验测试领用"},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "其他出库明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "locCode", Label: "库位", Type: printapi.FieldTypeText, Example: "A-01-01"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261201"},
					{Key: "qty", Label: "出库数量", Type: printapi.FieldTypeNumber, Example: "20"},
					{Key: "unitCost", Label: "单位成本", Type: printapi.FieldTypeMoney, Example: "50.00"},
					{Key: "amount", Label: "成本金额", Type: printapi.FieldTypeMoney, Example: "1000.00"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetOtherOut(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 4. 库存调拨单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeTransfer,
			Name:         "库存调拨单",
			Module:       "inv",
			RequiredPerm: p.Transfer,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "调拨单号", Type: printapi.FieldTypeBarcode, Example: "TRF20261230001"},
				{Key: "billDate", Label: "调拨日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "fromWhName", Label: "调出仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "toWhName", Label: "调入仓库", Type: printapi.FieldTypeText, Example: "线边仓"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计调拨数量", Type: printapi.FieldTypeNumber, Example: "30"},
				{Key: "totalAmount", Label: "调拨成本总额", Type: printapi.FieldTypeMoney, Example: "1500.00"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "TRF20261230001"},
				{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "调拨明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "fromLocCode", Label: "调出库位", Type: printapi.FieldTypeText, Example: "A-01-01"},
					{Key: "toLocCode", Label: "调入库位", Type: printapi.FieldTypeText, Example: "B-02-01"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261201"},
					{Key: "qty", Label: "调拨数量", Type: printapi.FieldTypeNumber, Example: "30"},
					{Key: "remark", Label: "行备注", Type: printapi.FieldTypeText, Example: ""},
				},
			}},
		},
		func(ctx context.Context, id uuid.UUID) (string, any, error) {
			doc, err := svc.GetTransfer(ctx, id)
			if err != nil {
				return "", nil, err
			}
			return doc.BillNo, doc, nil
		},
	))

	// 5. 领用申请单
	printapi.RegisterProvider(gw, printhelper.NewDocProvider(
		printapi.BizMeta{
			BizType:      BizTypeRequisition,
			Name:         "领用申请单",
			Module:       "inv",
			RequiredPerm: p.Requisition,
			HeaderFields: []printapi.FieldDef{
				{Key: "billNo", Label: "申请单号", Type: printapi.FieldTypeBarcode, Example: "IRQ20261230001"},
				{Key: "billDate", Label: "申请日期", Type: printapi.FieldTypeDate, Example: "2026-12-30"},
				{Key: "deptName", Label: "申请部门", Type: printapi.FieldTypeText, Example: "研发部"},
				{Key: "applicantName", Label: "申请人", Type: printapi.FieldTypeText, Example: "张伟"},
				{Key: "whName", Label: "出库仓库", Type: printapi.FieldTypeText, Example: "一号原料仓"},
				{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已审核"},
				{Key: "totalQty", Label: "合计申请数量", Type: printapi.FieldTypeNumber, Example: "25"},
				{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "IRQ20261230001"},
				{Key: "remark", Label: "领用说明", Type: printapi.FieldTypeText, Example: ""},
			},
			Tables: []printapi.TableDef{{
				Key:   "items",
				Label: "领用申请明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "行号", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "M-10001"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "套"},
					{Key: "qty", Label: "申请数量", Type: printapi.FieldTypeNumber, Example: "25"},
					{Key: "executedQty", Label: "已发数量", Type: printapi.FieldTypeNumber, Example: "10"},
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
}
