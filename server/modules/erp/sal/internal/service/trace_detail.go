package service

import (
	"context"
	"strings"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/sal/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type salDetailProvider struct {
	svc *Service
	bt  string
}

type rawSalTraceLine struct {
	LineNo int
	ItemID uuid.UUID
	Qty    decimal.Decimal
	Amount *decimal.Decimal
}

func (p *salDetailProvider) TraceDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	switch p.bt {
	case billtype.SalQuotation:
		return p.quotationDetail(ctx, billID, maxLines)
	case billtype.SalOrder:
		return p.orderDetail(ctx, billID, maxLines)
	case billtype.SalOrderChange:
		return p.orderChangeDetail(ctx, billID, maxLines)
	case billtype.SalOutbound:
		return p.outboundDetail(ctx, billID, maxLines)
	case billtype.SalShipment:
		return p.shipmentDetail(ctx, billID)
	case billtype.SalReturn:
		return p.returnDetail(ctx, billID, maxLines)
	case billtype.SalPriceList:
		return p.priceListDetail(ctx, billID, maxLines)
	case billtype.SalPriceChange:
		return p.priceChangeDetail(ctx, billID, maxLines)
	default:
		return nil, nil
	}
}

func (p *salDetailProvider) quotationDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.SalQuotation
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalQuotation, docstate.Facts{
		DocStatus:  head.DocStatus,
		ExecStatus: head.ExecStatus,
		Closed:     head.Closed,
	})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: salDecFixedPtr(head.TotalAmountWithTax),
		AmountPerm:    mask.PermSalPrice,
		TotalQty:      salTrimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if cust := p.resolveCustomer(ctx, &head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	}
	if owner := p.resolveUser(ctx, head.OwnerID); owner != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "销售员", Value: owner})
	}
	d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "有效期至", Value: head.ValidTo.Format("2006-01-02")})

	var rows []model.SalQuotationItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.SalQuotationItem{}).Where("quotation_id = ?", billID).Count(&total)
	if err := db.Where("quotation_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawSalTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.AmountWithTax
			raw = append(raw, rawSalTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *salDetailProvider) orderDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.SalOrder
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalOrder, docstate.Facts{
		DocStatus:  head.DocStatus,
		ExecStatus: head.ExecStatus,
		Closed:     head.Closed,
	})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: salDecFixedPtr(head.TotalAmountWithTax),
		AmountPerm:    mask.PermSalPrice,
		TotalQty:      salTrimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if cust := p.resolveCustomer(ctx, &head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	}
	if wh := p.resolveWarehouse(ctx, head.WarehouseID); wh != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "发货仓库", Value: wh})
	}
	if owner := p.resolveUser(ctx, head.OwnerID); owner != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "销售员", Value: owner})
	}
	if head.ExpectedDate != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "预计交期", Value: head.ExpectedDate.Format("2006-01-02")})
	}

	var rows []model.SalOrderItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.SalOrderItem{}).Where("order_id = ?", billID).Count(&total)
	if err := db.Where("order_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawSalTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.AmountWithTax
			raw = append(raw, rawSalTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *salDetailProvider) orderChangeDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.SalOrderChange
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalOrderChange, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: salDecFixedPtr(head.NewAmountTax),
		AmountPerm:    mask.PermSalPrice,
		TotalQty:      salTrimDec(head.NewTotalQty),
		Remark:        head.Remark,
	}
	if cust := p.resolveCustomer(ctx, &head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	}
	if head.OrderBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "原订单", Value: head.OrderBillNo})
	}
	if head.ChangeReason != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "变更原因", Value: head.ChangeReason})
	}

	var rows []model.SalOrderChangeItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.SalOrderChangeItem{}).Where("change_id = ?", billID).Count(&total)
	if err := db.Where("change_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawSalTraceLine, 0, len(rows))
		for _, r := range rows {
			raw = append(raw, rawSalTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.NewQty})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *salDetailProvider) outboundDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.SalOutbound
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalOutbound, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: salDecFixedPtr(head.TotalAmountWithTax),
		AmountPerm:    mask.PermSalPrice,
		TotalQty:      salTrimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if cust := p.resolveCustomer(ctx, &head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	}
	if wh := p.resolveWarehouse(ctx, &head.WarehouseID); wh != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "出库仓库", Value: wh})
	}

	var rows []model.SalOutboundItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.SalOutboundItem{}).Where("outbound_id = ?", billID).Count(&total)
	if err := db.Where("outbound_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawSalTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.AmountWithTax
			raw = append(raw, rawSalTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *salDetailProvider) shipmentDetail(ctx context.Context, billID uuid.UUID) (*billapi.TraceDetail, error) {
	var head model.SalShipment
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalShipment, docstate.Facts{ShipStatus: head.ShipStatus})
	dateStr := head.CreatedAt.Format("2006-01-02")
	if head.ShippedAt != nil {
		dateStr = head.ShippedAt.Format("2006-01-02")
	}
	d := &billapi.TraceDetail{
		BillType:    p.bt,
		BillID:      head.ID.String(),
		BillNo:      head.ShipmentNo,
		StatusLabel: proj.Label,
		StatusTag:   proj.Tag,
		BillDate:    dateStr,
		Remark:      head.Remark,
	}
	if cust := p.resolveCustomer(ctx, &head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	}
	if head.Carrier != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "承运商", Value: head.Carrier})
	}
	if head.TrackingNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "运单号", Value: head.TrackingNo})
	}
	if head.DeliveredAt != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "签收时间", Value: head.DeliveredAt.Format("2006-01-02")})
	}
	if head.FreightAmount.IsPositive() {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "运费", Value: "¥" + head.FreightAmount.StringFixed(2)})
	}
	return d, nil
}

func (p *salDetailProvider) returnDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.SalReturn
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalReturn, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: salDecFixedPtr(head.TotalAmountWithTax),
		AmountPerm:    mask.PermSalPrice,
		TotalQty:      salTrimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if cust := p.resolveCustomer(ctx, &head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	}
	if wh := p.resolveWarehouse(ctx, &head.WarehouseID); wh != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "退入仓库", Value: wh})
	}
	if head.ReturnReason != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "退货原因", Value: head.ReturnReason})
	}

	var rows []model.SalReturnItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.SalReturnItem{}).Where("return_id = ?", billID).Count(&total)
	if err := db.Where("return_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawSalTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.AmountWithTax
			raw = append(raw, rawSalTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *salDetailProvider) priceListDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.SalPriceList
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalPriceList, docstate.Facts{DocStatus: head.DocStatus, Closed: head.Closed})
	d := &billapi.TraceDetail{
		BillType:    p.bt,
		BillID:      head.ID.String(),
		BillNo:      head.BillNo,
		StatusLabel: proj.Label,
		StatusTag:   proj.Tag,
		BillDate:    head.EffectiveFrom.Format("2006-01-02"),
		AmountPerm:  mask.PermSalPrice,
		Remark:      head.Remark,
	}
	if head.Name != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "价目名称", Value: head.Name})
	}
	if cust := p.resolveCustomer(ctx, head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	} else if head.PriceLevel != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "价格等级", Value: head.PriceLevel})
	}

	var rows []model.SalPriceListItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.SalPriceListItem{}).Where("price_list_id = ?", billID).Count(&total)
	if err := db.Where("price_list_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawSalTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.PriceWithTax
			raw = append(raw, rawSalTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.MinQty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *salDetailProvider) priceChangeDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.SalPriceChange
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.SalPriceChange, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:    p.bt,
		BillID:      head.ID.String(),
		BillNo:      head.BillNo,
		StatusLabel: proj.Label,
		StatusTag:   proj.Tag,
		BillDate:    head.BillDate.Format("2006-01-02"),
		AmountPerm:  mask.PermSalPrice,
		Remark:      head.Remark,
	}
	if head.PriceListBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "原价目表", Value: head.PriceListBillNo})
	}
	if cust := p.resolveCustomer(ctx, head.CustomerID); cust != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "客户", Value: cust})
	}
	if head.ChangeReason != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "调价原因", Value: head.ChangeReason})
	}

	var rows []model.SalPriceChangeItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.SalPriceChangeItem{}).Where("change_id = ?", billID).Count(&total)
	if err := db.Where("change_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawSalTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.NewPriceWithTax
			raw = append(raw, rawSalTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.MinQty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *salDetailProvider) resolveCustomer(ctx context.Context, id *uuid.UUID) string {
	if p.svc == nil || p.svc.mdm == nil || id == nil || *id == uuid.Nil {
		return ""
	}
	if c, err := p.svc.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, *id); err == nil && c != nil {
		return c.Name
	}
	return ""
}

func (p *salDetailProvider) resolveWarehouse(ctx context.Context, id *uuid.UUID) string {
	if p.svc == nil || p.svc.mdm == nil || id == nil || *id == uuid.Nil {
		return ""
	}
	if wh, err := p.svc.mdm.GetWarehouse(ctx, *id); err == nil && wh != nil {
		return wh.WhName
	}
	return ""
}

func (p *salDetailProvider) resolveUser(ctx context.Context, id *uuid.UUID) string {
	if id == nil || *id == uuid.Nil {
		return ""
	}
	uMap, _ := auditmeta.ResolveUserDeptMaps(ctx, []uuid.UUID{*id}, nil)
	if u, ok := uMap[*id]; ok {
		return u.DisplayName()
	}
	return ""
}

func (p *salDetailProvider) hydrateLines(ctx context.Context, raw []rawSalTraceLine) []billapi.TraceDetailLine {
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
			Qty:    salTrimDec(r.Qty),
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

func salDecFixedPtr(d decimal.Decimal) *string {
	s := d.StringFixed(2)
	return &s
}

func salTrimDec(d decimal.Decimal) string {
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
