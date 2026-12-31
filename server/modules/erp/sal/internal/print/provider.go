package salprint

import (
	"context"
	"fmt"
	"strings"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/sal/internal/service"
	saltypes "base-admin/modules/erp/sal/internal/types"
	printapi "base-admin/modules/print/api"
	"base-admin/pkg/erpkit/auditmeta"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const BizTypeOutbound = "sal.outbound"

// Register 向打印网关注册销售域全部单据打印 Provider。
func Register(gw any, svc *service.Service, p Perms) {
	if svc == nil {
		return
	}
	printapi.RegisterProvider(gw, &outboundProvider{svc: svc, perm: p.Outbound})
	registerExtraDocs(gw, svc, p)
}

type outboundProvider struct {
	svc  *service.Service
	perm string
}

func (p *outboundProvider) BizType() string { return BizTypeOutbound }

func (p *outboundProvider) Meta() printapi.BizMeta {
	return printapi.BizMeta{
		BizType:        BizTypeOutbound,
		Name:           "销售出库单 / 送货单",
		Module:         "sal",
		SupportedTypes: []string{printapi.TemplateTypeDoc, printapi.TemplateTypeOverlay},
		RequiredPerm:   p.perm,
		HeaderFields: []printapi.FieldDef{
			{Key: "billNo", Label: "单据编号", Type: printapi.FieldTypeBarcode, Example: "DN20261230008"},
			{Key: "billDate", Label: "日期", Type: printapi.FieldTypeDate, Example: "2026.12.30"},
			{Key: "customerCode", Label: "客户编码", Type: printapi.FieldTypeText, Example: "CUS009"},
			{Key: "customerName", Label: "客户名称", Type: printapi.FieldTypeText, Example: "开物创新"},
			{Key: "receiverName", Label: "客户联系人", Type: printapi.FieldTypeText, Example: "王银桦"},
			{Key: "receiverPhone", Label: "客户联系电话", Type: printapi.FieldTypeText, Example: "13588364479"},
			{Key: "shippingAddress", Label: "送货地址", Type: printapi.FieldTypeText, Example: "浙江省杭州市滨江区浦沿街道智造谷1幢12楼开物创新"},
			{Key: "senderCompany", Label: "送货单位", Type: printapi.FieldTypeText, Example: "紫辰微科技（苏州）有限公司"},
			{Key: "senderContact", Label: "送货联系人", Type: printapi.FieldTypeText, Example: "张明"},
			{Key: "senderPhone", Label: "送货联系电话", Type: printapi.FieldTypeText, Example: "13800138000"},
			{Key: "senderAddress", Label: "送货联系地址", Type: printapi.FieldTypeText, Example: "江苏省苏州市工业园区星湖街328号"},
			{Key: "warehouseName", Label: "发货仓库", Type: printapi.FieldTypeText, Example: "成品一仓"},
			{Key: "orderBillNo", Label: "客户订单号", Type: printapi.FieldTypeText, Example: "C0N2026120215442900003"},
			{Key: "currencyCode", Label: "币种", Type: printapi.FieldTypeText, Example: "CNY"},
			{Key: "statusLabel", Label: "单据状态", Type: printapi.FieldTypeText, Example: "已过账"},
			{Key: "totalQty", Label: "合计数量", Type: printapi.FieldTypeNumber, Example: "10"},
			{Key: "totalQtyWithUnit", Label: "合计(含单位)", Type: printapi.FieldTypeText, Example: "10 台"},
			{Key: "totalAmount", Label: "未税金额", Type: printapi.FieldTypeMoney, Example: "20000.00"},
			{Key: "totalTaxAmount", Label: "税额", Type: printapi.FieldTypeMoney, Example: "2600.00"},
			{Key: "totalAmountWithTax", Label: "含税总额", Type: printapi.FieldTypeMoney, Example: "22600.00"},
			{Key: "totalAmountUpper", Label: "含税总额大写", Type: printapi.FieldTypeText, Example: "贰万贰仟陆佰元整"},
			{Key: "qrPayload", Label: "单据二维码", Type: printapi.FieldTypeQRCode, Example: "DN20261230008"},
			{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
			{Key: "createdByName", Label: "制单人", Type: printapi.FieldTypeText, Example: ""},
		},
		Tables: []printapi.TableDef{
			{
				Key:   "items",
				Label: "送货/出库明细",
				Columns: []printapi.FieldDef{
					{Key: "lineNo", Label: "NO", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "orderBillNo", Label: "客户订单号", Type: printapi.FieldTypeText, Example: "C0N2026120215442900003"},
					{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeText, Example: "ITM-005"},
					{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "Cascade 头戴整机 (Ego-HB5)"},
					{Key: "itemDisplayName", Label: "产品物料名称", Type: printapi.FieldTypeText, Example: "Cascade 头戴整机 (Ego-HB5)\nITM-005 · Framely Sense 01"},
					{Key: "itemTypeLabel", Label: "类型", Type: printapi.FieldTypeText, Example: "成品 FG"},
					{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "仙工_HB5_ID_V1_优化散热_V1"},
					{Key: "unitName", Label: "单位", Type: printapi.FieldTypeText, Example: "台"},
					{Key: "qty", Label: "数量", Type: printapi.FieldTypeNumber, Example: "1"},
					{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261201"},
					{Key: "locationCode", Label: "货位", Type: printapi.FieldTypeText, Example: "A-01-02"},
					{Key: "priceWithTax", Label: "含税单价", Type: printapi.FieldTypeMoney, Example: "565.00"},
					{Key: "amountWithTax", Label: "含税金额", Type: printapi.FieldTypeMoney, Example: "11300.00"},
					{Key: "remark", Label: "备注", Type: printapi.FieldTypeText, Example: ""},
				},
			},
		},
		SampleData: map[string]any{
			"billNo":             "DN20261230001",
			"billDate":           "2026.12.30",
			"customerCode":       "CUS009",
			"customerName":       "开物创新",
			"receiverName":       "王银桦",
			"receiverPhone":      "13588364479",
			"shippingAddress":    "浙江省杭州市滨江区浦沿街道智造谷1幢12楼开物创新",
			"senderCompany":      "紫辰微科技（苏州）有限公司",
			"senderContact":      "张明",
			"senderPhone":        "13800138000",
			"senderAddress":      "江苏省苏州市工业园区星湖街328号",
			"warehouseName":      "成品一仓",
			"orderBillNo":        "C0N2026120215442900003",
			"currencyCode":       "CNY",
			"statusLabel":        "已过账",
			"totalQty":           "10",
			"totalQtyWithUnit":   "10 台",
			"totalAmount":        "20000.00",
			"totalTaxAmount":     "2600.00",
			"totalAmountWithTax": "22600.00",
			"totalAmountUpper":   "贰万贰仟陆佰元整",
			"qrPayload":          "DN20261230001",
			"remark":             "",
			"createdByName":      "",
			"items": []map[string]any{
				{
					"lineNo": 1, "orderBillNo": "C0N2026120215442900003",
					"itemCode": "ITM-005", "itemName": "Cascade 头戴整机 (Ego-HB5)",
					"itemDisplayName": "Cascade 头戴整机 (Ego-HB5)\nITM-005 · Framely Sense 01",
					"itemTypeLabel":   "成品 FG", "spec": "仙工_HB5_ID_V1_优化散热_V1",
					"unitName": "台", "qty": "1", "remark": "",
				},
				{
					"lineNo": 2, "orderBillNo": "C0N2026120215442900003",
					"itemCode": "ITM-005", "itemName": "Cascade 头戴整机 (Ego-HB5)",
					"itemDisplayName": "Cascade 头戴整机 (Ego-HB5)\nITM-005 · Framely Sense 01",
					"itemTypeLabel":   "成品 FG", "spec": "开物_HB5_ID_V1_优化散热_V1",
					"unitName": "台", "qty": "1", "remark": "",
				},
				{
					"lineNo": 3, "orderBillNo": "C0N2026120215442900003",
					"itemCode": "ITM-005", "itemName": "Cascade 头戴整机 (Ego-HB5)",
					"itemDisplayName": "Cascade 头戴整机 (Ego-HB5)\nITM-005 · Framely Sense 01",
					"itemTypeLabel":   "成品 FG", "spec": "仙工_HB5_ID_V2_优化散热_V1",
					"unitName": "台", "qty": "2", "remark": "",
				},
				{
					"lineNo": 4, "orderBillNo": "C0N2026120215442900003",
					"itemCode": "ITM-005", "itemName": "Cascade 头戴整机 (Ego-HB5)",
					"itemDisplayName": "Cascade 头戴整机 (Ego-HB5)\nITM-005 · Framely Sense 01",
					"itemTypeLabel":   "成品 FG", "spec": "开物_HB5_ID_V1",
					"unitName": "台", "qty": "2", "remark": "",
				},
				{
					"lineNo": 5, "orderBillNo": "C0N2026120215442900003",
					"itemCode": "ITM-005", "itemName": "Cascade 头戴整机 (Ego-HB5)",
					"itemDisplayName": "Cascade 头戴整机 (Ego-HB5)\nITM-005 · Framely Sense 01",
					"itemTypeLabel":   "成品 FG", "spec": "仙工_HB5_ID_V2",
					"unitName": "台", "qty": "2", "remark": "",
				},
				{
					"lineNo": 6, "orderBillNo": "C0N2026120215442900003",
					"itemCode": "ITM-005", "itemName": "Cascade 头戴整机 (Ego-HB5)",
					"itemDisplayName": "Cascade 头戴整机 (Ego-HB5)\nITM-005 · Framely Sense 01",
					"itemTypeLabel":   "成品 FG", "spec": "我司_HB5_ID_V1",
					"unitName": "台", "qty": "2", "remark": "",
				},
			},
		},
	}
}

func (p *outboundProvider) LoadData(ctx context.Context, req printapi.DataReq) ([]printapi.DataItem, error) {
	out := make([]printapi.DataItem, 0, len(req.IDs))
	for _, rawID := range req.IDs {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			continue
		}
		doc, err := p.svc.GetOutbound(ctx, id)
		if err != nil {
			return nil, err
		}
		whName := doc.WarehouseName
		if whName == "" && len(doc.WarehouseNames) > 0 {
			whName = strings.Join(doc.WarehouseNames, "、")
		}

		// 1. 解析客户收货联系人、电话（遵循 partner_contact 脱敏）与送货地址：
		//    优先取关联发运单，缺失项自动回退至客户主数据（默认收货地址 -> 默认联系人）。
		receiverName, receiverPhone, shippingAddress := p.resolveReceiverInfo(ctx, doc)

		// 2. 解析本方送货单位、联系人、电话与联系地址：
		//    优先取业务参数 sal.delivery.sender_*，缺失项依次回退发货仓库负责人/地址、当前租户/顶级部门信息及制单人。
		senderCompany, senderContact, senderPhone, senderAddress := p.resolveSenderInfo(ctx, doc)

		firstUnit := ""
		items := make([]map[string]any, 0, len(doc.Items))
		for _, it := range doc.Items {
			if firstUnit == "" && it.UnitName != "" {
				firstUnit = it.UnitName
			}
			dispName := it.ItemName
			if it.ItemCode != "" {
				dispName = fmt.Sprintf("%s\n%s", it.ItemName, it.ItemCode)
			}
			items = append(items, map[string]any{
				"lineNo":          it.LineNo,
				"orderBillNo":     doc.OrderBillNo,
				"itemCode":        it.ItemCode,
				"itemName":        it.ItemName,
				"itemDisplayName": dispName,
				"itemTypeLabel":   "成品 FG",
				"spec":            it.Spec,
				"unitName":        it.UnitName,
				"qty":             it.Qty.String(),
				"batchNo":         it.BatchNo,
				"locationCode":    it.LocationCode,
				"locationName":    it.LocationName,
				"price":           fmtOptDec(it.Price, 2),
				"taxRate":         it.TaxRate.String(),
				"priceWithTax":    fmtOptDec(it.PriceWithTax, 2),
				"amount":          fmtOptDec(it.Amount, 2),
				"taxAmount":       fmtOptDec(it.TaxAmount, 2),
				"amountWithTax":   fmtOptDec(it.AmountWithTax, 2),
				"remark":          it.Remark,
			})
		}

		totalQtyWithUnit := doc.TotalQty.String()
		if firstUnit != "" {
			totalQtyWithUnit = fmt.Sprintf("%s %s", doc.TotalQty.String(), firstUnit)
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
				"billDate":           doc.BillDate.Format("2006.01.02"),
				"customerCode":       doc.CustomerCode,
				"customerName":       doc.CustomerName,
				"receiverName":       receiverName,
				"receiverPhone":      receiverPhone,
				"shippingAddress":    shippingAddress,
				"senderCompany":      senderCompany,
				"senderContact":      stripPersonTitle(senderContact),
				"senderPhone":        senderPhone,
				"senderAddress":      senderAddress,
				"warehouseName":      whName,
				"orderBillNo":        doc.OrderBillNo,
				"currencyCode":       doc.CurrencyCode,
				"statusLabel":        doc.StatusLabel,
				"totalQty":           doc.TotalQty.String(),
				"totalQtyWithUnit":   totalQtyWithUnit,
				"totalAmount":        fmtOptDec(doc.TotalAmount, 2),
				"totalTaxAmount":     fmtOptDec(doc.TotalTaxAmount, 2),
				"totalAmountWithTax": fmtOptDec(doc.TotalAmountWithTax, 2),
				"totalAmountUpper":   upper,
				"qrPayload":          doc.BillNo,
				"remark":             doc.Remark,
				"createdByName":      stripPersonTitle(doc.CreatedByName),
				"items":              items,
			},
		})
	}
	return out, nil
}

func (p *outboundProvider) resolveReceiverInfo(ctx context.Context, doc *saltypes.OutboundDTO) (name, phone, addr string) {
	if ships, _, shipErr := p.svc.ListShipments(ctx, saltypes.ShipmentFilter{
		Page:       1,
		PageSize:   1,
		OutboundID: &doc.ID,
	}); shipErr == nil && len(ships) > 0 {
		if detail, dErr := p.svc.GetShipment(ctx, ships[0].ID); dErr == nil && detail != nil {
			name = strings.TrimSpace(detail.ReceiverName)
			if detail.ReceiverPhone != nil {
				phone = strings.TrimSpace(*detail.ReceiverPhone)
			}
			addr = strings.TrimSpace(detail.ShippingAddress)
		}
	}

	if (name == "" || phone == "" || addr == "") && doc.CustomerID != uuid.Nil {
		if mdmSvc := p.svc.MDM(); mdmSvc != nil {
			if deliv, err := mdmSvc.GetPartnerDeliveryInfo(ctx, mdmapi.PartnerTypeCustomer, doc.CustomerID); err == nil && deliv != nil {
				if name == "" {
					name = strings.TrimSpace(deliv.ReceiverName)
				}
				if phone == "" {
					phone = strings.TrimSpace(deliv.ReceiverPhone)
				}
				if addr == "" {
					addr = strings.TrimSpace(deliv.ShippingAddress)
				}
			}
		}
	}
	return name, phone, addr
}

func (p *outboundProvider) resolveSenderInfo(ctx context.Context, doc *saltypes.OutboundDTO) (company, contact, phone, addr string) {
	if billSvc := p.svc.Bill(); billSvc != nil {
		if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_company"); err == nil {
			company = strings.TrimSpace(v)
		}
		if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_contact"); err == nil {
			contact = strings.TrimSpace(v)
		}
		if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_phone"); err == nil {
			phone = strings.TrimSpace(v)
		}
		if v, err := billSvc.GetParam(ctx, "sal.delivery.sender_address"); err == nil {
			addr = strings.TrimSpace(v)
		}
	}

	// 缺失项回退至发货仓库信息（负责人姓名/电话、仓库地址）
	if (contact == "" || phone == "" || addr == "") && doc.WarehouseID != uuid.Nil {
		if mdmSvc := p.svc.MDM(); mdmSvc != nil {
			if wh, err := mdmSvc.GetWarehouse(ctx, doc.WarehouseID); err == nil && wh != nil {
				if addr == "" {
					addr = strings.TrimSpace(wh.Address)
				}
				if (contact == "" || phone == "") && wh.ManagerID != nil && *wh.ManagerID != uuid.Nil {
					mgr := auditmeta.ResolveUserContact(ctx, wh.ManagerID)
					if contact == "" {
						contact = mgr.Name
					}
					if phone == "" {
						phone = mgr.Phone
					}
				}
			}
		}
	}

	// 缺失项回退至当前租户或顶级部门信息
	if company == "" || contact == "" || phone == "" {
		org := auditmeta.ResolveOrgCompany(ctx)
		if company == "" {
			company = org.CompanyName
		}
		if contact == "" {
			contact = org.ContactName
		}
		if phone == "" {
			phone = org.ContactPhone
		}
	}

	// 送货联系人最后回退至制单人
	if contact == "" {
		contact = strings.TrimSpace(doc.CreatedByName)
	}
	return company, contact, phone, addr
}

// stripPersonTitle 去除姓名末尾附带的职位/角色标注（如 "钱伟（仓库主管）"、"张明 (管理员)"、"李明 - 员工" -> 纯姓名）。
func stripPersonTitle(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return ""
	}
	for _, sep := range []string{"（", "(", " - ", " / "} {
		if idx := strings.Index(s, sep); idx > 0 {
			if prefix := strings.TrimSpace(s[:idx]); prefix != "" {
				return prefix
			}
		}
	}
	return s
}

func fmtOptDec(v *decimal.Decimal, scale int32) string {
	if v == nil {
		return "***"
	}
	return v.StringFixed(scale)
}
