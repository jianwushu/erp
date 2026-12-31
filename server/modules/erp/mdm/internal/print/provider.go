package mdmprint

import (
	"context"
	"fmt"
	"strings"

	"base-admin/modules/erp/mdm/internal/service"
	printapi "base-admin/modules/print/api"

	"github.com/google/uuid"
)

const (
	BizTypeItemLabel     = "mdm.item_label"
	BizTypeLocationLabel = "mdm.location_label"
)

// Register 向打印网关注册主数据标签打印 Provider（物料标签、库位标签）。
func Register(gw any, svc *service.Service, itemPerm, whPerm string) {
	if svc == nil {
		return
	}
	printapi.RegisterProvider(gw, &itemLabelProvider{svc: svc, perm: itemPerm})
	printapi.RegisterProvider(gw, &locationLabelProvider{svc: svc, perm: whPerm})
}

// ==================== 物料标签 Provider ====================

type itemLabelProvider struct {
	svc  *service.Service
	perm string
}

func (p *itemLabelProvider) BizType() string { return BizTypeItemLabel }

func (p *itemLabelProvider) Meta() printapi.BizMeta {
	return printapi.BizMeta{
		BizType:        BizTypeItemLabel,
		Name:           "物料标签",
		Module:         "mdm",
		SupportedTypes: []string{printapi.TemplateTypeLabel, printapi.TemplateTypeDoc},
		RequiredPerm:   p.perm,
		SupportSplit:   true,
		HeaderFields: []printapi.FieldDef{
			{Key: "itemCode", Label: "物料编码", Type: printapi.FieldTypeBarcode, Example: "M-10001"},
			{Key: "itemName", Label: "物料名称", Type: printapi.FieldTypeText, Example: "304不锈钢螺栓"},
			{Key: "spec", Label: "规格型号", Type: printapi.FieldTypeText, Example: "M8*30"},
			{Key: "model", Label: "型号", Type: printapi.FieldTypeText, Example: "DIN933"},
			{Key: "barcode", Label: "主条码", Type: printapi.FieldTypeBarcode, Example: "6901234567890"},
			{Key: "categoryName", Label: "物料分类", Type: printapi.FieldTypeText, Example: "紧固件"},
			{Key: "baseUnitName", Label: "基本单位", Type: printapi.FieldTypeText, Example: "套"},
			{Key: "batchNo", Label: "批次号", Type: printapi.FieldTypeText, Example: "B20261230"},
			{Key: "packQty", Label: "本箱/本标数量", Type: printapi.FieldTypeNumber, Example: "20"},
			{Key: "packSeq", Label: "箱序号", Type: printapi.FieldTypeText, Example: "1/5"},
			{Key: "qrPayload", Label: "物料二维码", Type: printapi.FieldTypeQRCode, Example: `{"code":"M-10001","batch":"B20261230","qty":20}`},
		},
		SampleData: map[string]any{
			"itemCode":     "M-10001",
			"itemName":     "304不锈钢螺栓",
			"spec":         "M8*30",
			"model":        "DIN933",
			"barcode":      "6901234567890",
			"categoryName": "紧固件",
			"baseUnitName": "套",
			"batchNo":      "B20261230",
			"packQty":      "20",
			"packSeq":      "1/5",
			"qrPayload":    `{"code":"M-10001","batch":"B20261230","qty":20}`,
		},
	}
}

func (p *itemLabelProvider) LoadData(ctx context.Context, req printapi.DataReq) ([]printapi.DataItem, error) {
	batchNo, _ := req.Params["batchNo"].(string)
	out := make([]printapi.DataItem, 0, len(req.IDs))
	for _, rawID := range req.IDs {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			continue
		}
		item, err := p.svc.GetItemDetail(ctx, id)
		if err != nil {
			return nil, err
		}
		bc := item.Barcode
		if bc == "" {
			bc = item.ItemCode
		}
		qr := fmt.Sprintf(`{"code":%q,"name":%q,"batch":%q}`, item.ItemCode, item.ItemName, batchNo)
		out = append(out, printapi.DataItem{
			BizID: item.ID.String(),
			BizNo: item.ItemCode,
			Data: map[string]any{
				"itemCode":     item.ItemCode,
				"itemName":     item.ItemName,
				"spec":         item.Spec,
				"model":        item.Model,
				"barcode":      bc,
				"categoryName": item.CategoryName,
				"baseUnitName": item.BaseUnitName,
				"batchNo":      batchNo,
				"packQty":      "1",
				"packSeq":      "1/1",
				"qrPayload":    qr,
			},
		})
	}
	return out, nil
}

// ==================== 仓位/库位标签 Provider ====================

type locationLabelProvider struct {
	svc  *service.Service
	perm string
}

func (p *locationLabelProvider) BizType() string { return BizTypeLocationLabel }

func (p *locationLabelProvider) Meta() printapi.BizMeta {
	return printapi.BizMeta{
		BizType:        BizTypeLocationLabel,
		Name:           "仓位/库位标签",
		Module:         "mdm",
		SupportedTypes: []string{printapi.TemplateTypeLabel},
		RequiredPerm:   p.perm,
		HeaderFields: []printapi.FieldDef{
			{Key: "locCode", Label: "仓位编码", Type: printapi.FieldTypeBarcode, Example: "A-01-02"},
			{Key: "locName", Label: "仓位名称", Type: printapi.FieldTypeText, Example: "A区1排2层"},
			{Key: "zone", Label: "所属库区", Type: printapi.FieldTypeText, Example: "原料A区"},
			{Key: "qrPayload", Label: "仓位二维码", Type: printapi.FieldTypeQRCode, Example: "LOC:A-01-02"},
		},
		SampleData: map[string]any{
			"locCode":   "A-01-02",
			"locName":   "A区1排2层",
			"zone":      "原料A区",
			"qrPayload": "LOC:A-01-02",
		},
	}
}

func (p *locationLabelProvider) LoadData(ctx context.Context, req printapi.DataReq) ([]printapi.DataItem, error) {
	out := make([]printapi.DataItem, 0, len(req.IDs))
	for _, rawID := range req.IDs {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			continue
		}
		loc, err := p.svc.GetLocation(ctx, id)
		if err != nil || loc == nil {
			continue
		}
		out = append(out, printapi.DataItem{
			BizID: loc.ID.String(),
			BizNo: loc.LocCode,
			Data: map[string]any{
				"locCode":   loc.LocCode,
				"locName":   loc.LocName,
				"zone":      loc.Zone,
				"qrPayload": "LOC:" + loc.LocCode,
			},
		})
	}
	return out, nil
}
