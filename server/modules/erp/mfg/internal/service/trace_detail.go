package service

import (
	"context"
	"fmt"
	"strings"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mfg/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type mfgDetailProvider struct {
	svc *Service
	bt  string
}

type rawMfgTraceLine struct {
	LineNo int
	ItemID uuid.UUID
	Qty    decimal.Decimal
	Amount *decimal.Decimal
}

func (p *mfgDetailProvider) TraceDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	switch p.bt {
	case billtype.MfgOrder:
		return p.orderDetail(ctx, billID, maxLines)
	case billtype.MfgOrderChange:
		return p.orderChangeDetail(ctx, billID, maxLines)
	case billtype.MfgPick:
		return p.pickDetail(ctx, billID, maxLines)
	case billtype.MfgReturn:
		return p.returnDetail(ctx, billID, maxLines)
	case billtype.MfgReceipt:
		return p.receiptDetail(ctx, billID, maxLines)
	default:
		return nil, nil
	}
}

func (p *mfgDetailProvider) orderDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.MfgOrder
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.MfgOrder, docstate.Facts{
		DocStatus:  head.DocStatus,
		ExecStatus: head.ExecStatus,
		MfgStatus:  head.MfgStatus,
		Closed:     head.Closed,
	})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: mfgDecFixedPtr(head.EstTotalCost),
		AmountPerm:    mask.PermInvCost,
		TotalQty:      mfgTrimDec(head.PlanQty),
		Remark:        head.Remark,
	}
	if prod := p.resolveItemLabel(ctx, head.ItemID); prod != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "生产产品", Value: prod})
	}
	d.Fields = append(d.Fields, billapi.TraceDetailField{
		Label: "完工进度",
		Value: fmt.Sprintf("%s / %s", mfgTrimDec(head.CompletedQty), mfgTrimDec(head.PlanQty)),
	})
	if wh := p.resolveWarehouse(ctx, head.TargetWhID); wh != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "目标仓库", Value: wh})
	}
	if head.PlanEndDate != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "计划完工", Value: head.PlanEndDate.Format("2006-01-02")})
	}

	var rows []model.MfgOrderBom
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.MfgOrderBom{}).Where("order_id = ?", billID).Count(&total)
	if err := db.Where("order_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawMfgTraceLine, 0, len(rows))
		for _, r := range rows {
			raw = append(raw, rawMfgTraceLine{LineNo: r.LineNo, ItemID: r.ChildItemID, Qty: r.RequiredQty})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *mfgDetailProvider) orderChangeDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.MfgOrderChange
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.MfgOrderChange, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:    p.bt,
		BillID:      head.ID.String(),
		BillNo:      head.BillNo,
		StatusLabel: proj.Label,
		StatusTag:   proj.Tag,
		BillDate:    head.BillDate.Format("2006-01-02"),
		TotalQty:    mfgTrimDec(head.NewPlanQty),
		Remark:      head.Remark,
	}
	if head.OrderBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "关联工单", Value: head.OrderBillNo})
	}
	if prod := p.resolveItemLabel(ctx, head.ItemID); prod != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "生产产品", Value: prod})
	}
	if head.ChangeReason != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "变更原因", Value: head.ChangeReason})
	}

	var rows []model.MfgOrderChangeItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.MfgOrderChangeItem{}).Where("change_id = ?", billID).Count(&total)
	if err := db.Where("change_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawMfgTraceLine, 0, len(rows))
		for _, r := range rows {
			raw = append(raw, rawMfgTraceLine{LineNo: r.LineNo, ItemID: r.ChildItemID, Qty: r.NewRequiredQty})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *mfgDetailProvider) pickDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.MfgPick
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.MfgPick, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: mfgDecFixedPtr(head.TotalCostAmount),
		AmountPerm:    mask.PermInvCost,
		TotalQty:      mfgTrimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if head.OrderBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "关联工单", Value: head.OrderBillNo})
	}
	if wh := p.resolveWarehouse(ctx, head.WarehouseID); wh != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "领料仓库", Value: wh})
	}

	var rows []model.MfgPickItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.MfgPickItem{}).Where("pick_id = ?", billID).Count(&total)
	if err := db.Where("pick_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawMfgTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.CostAmount
			raw = append(raw, rawMfgTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *mfgDetailProvider) returnDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.MfgReturn
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.MfgReturn, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: mfgDecFixedPtr(head.TotalCostAmount),
		AmountPerm:    mask.PermInvCost,
		TotalQty:      mfgTrimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if head.OrderBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "关联工单", Value: head.OrderBillNo})
	}
	if wh := p.resolveWarehouse(ctx, head.WarehouseID); wh != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "退入仓库", Value: wh})
	}

	var rows []model.MfgReturnItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.MfgReturnItem{}).Where("return_id = ?", billID).Count(&total)
	if err := db.Where("return_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawMfgTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.CostAmount
			raw = append(raw, rawMfgTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *mfgDetailProvider) receiptDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.MfgReceipt
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.MfgReceipt, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: mfgDecFixedPtr(head.TotalCostAmount),
		AmountPerm:    mask.PermInvCost,
		TotalQty:      mfgTrimDec(head.TotalGoodQty),
		Remark:        head.Remark,
	}
	if head.OrderBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "关联工单", Value: head.OrderBillNo})
	}
	if wh := p.resolveWarehouse(ctx, head.WarehouseID); wh != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "入库仓库", Value: wh})
	}

	var rows []model.MfgReceiptItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.MfgReceiptItem{}).Where("receipt_id = ?", billID).Count(&total)
	if err := db.Where("receipt_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawMfgTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.CostAmount
			raw = append(raw, rawMfgTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.GoodQty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *mfgDetailProvider) resolveItemLabel(ctx context.Context, itemID uuid.UUID) string {
	if p.svc == nil || p.svc.mdm == nil || itemID == uuid.Nil {
		return ""
	}
	if m, err := p.svc.mdm.GetItems(ctx, []uuid.UUID{itemID}); err == nil {
		if info, ok := m[itemID]; ok {
			if info.ItemCode != "" {
				return info.ItemCode + " " + info.ItemName
			}
			return info.ItemName
		}
	}
	return ""
}

func (p *mfgDetailProvider) resolveWarehouse(ctx context.Context, id *uuid.UUID) string {
	if p.svc == nil || p.svc.mdm == nil || id == nil || *id == uuid.Nil {
		return ""
	}
	if wh, err := p.svc.mdm.GetWarehouse(ctx, *id); err == nil && wh != nil {
		return wh.WhName
	}
	return ""
}

func (p *mfgDetailProvider) hydrateLines(ctx context.Context, raw []rawMfgTraceLine) []billapi.TraceDetailLine {
	if len(raw) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(raw))
	for _, r := range raw {
		if r.ItemID != uuid.Nil {
			ids = append(ids, r.ItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if p.svc != nil && p.svc.mdm != nil && len(ids) > 0 {
		itemMap, _ = p.svc.mdm.GetItems(ctx, ids)
	}
	out := make([]billapi.TraceDetailLine, 0, len(raw))
	for _, r := range raw {
		line := billapi.TraceDetailLine{
			LineNo: r.LineNo,
			Qty:    mfgTrimDec(r.Qty),
		}
		if info, ok := itemMap[r.ItemID]; ok {
			line.ItemCode = info.ItemCode
			line.ItemName = info.ItemName
			line.Spec = info.Spec
			line.UnitName = info.BaseUnitName
		} else {
			line.ItemName = r.ItemID.String()[:8]
		}
		if r.Amount != nil {
			s := r.Amount.StringFixed(2)
			line.Amount = &s
		}
		out = append(out, line)
	}
	return out
}

func mfgDecFixedPtr(d decimal.Decimal) *string {
	s := d.StringFixed(2)
	return &s
}

func mfgTrimDec(d decimal.Decimal) string {
	if d.IsZero() {
		return "0"
	}
	s := d.String()
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}
