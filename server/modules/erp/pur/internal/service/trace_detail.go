package service

import (
	"context"
	"strings"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type purDetailProvider struct {
	svc *Service
	bt  string
}

type rawPurTraceLine struct {
	LineNo int
	ItemID uuid.UUID
	Qty    decimal.Decimal
	Amount *decimal.Decimal
}

func (p *purDetailProvider) TraceDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	switch p.bt {
	case billtype.PurRequisition:
		return p.requisitionDetail(ctx, billID, maxLines)
	case billtype.PurRFQ:
		return p.rfqDetail(ctx, billID, maxLines)
	case billtype.PurQuote:
		return p.quoteDetail(ctx, billID, maxLines)
	case billtype.PurOrder:
		return p.orderDetail(ctx, billID, maxLines)
	case billtype.PurOrderChange:
		return p.orderChangeDetail(ctx, billID, maxLines)
	case billtype.PurReceive:
		return p.receiveDetail(ctx, billID, maxLines)
	case billtype.PurReceipt:
		return p.receiptDetail(ctx, billID, maxLines)
	case billtype.PurShipment:
		return p.shipmentDetail(ctx, billID)
	case billtype.PurReturn:
		return p.returnDetail(ctx, billID, maxLines)
	case billtype.PurPriceList:
		return p.priceListDetail(ctx, billID, maxLines)
	case billtype.PurPriceChange:
		return p.priceChangeDetail(ctx, billID, maxLines)
	default:
		return nil, nil
	}
}

func (p *purDetailProvider) requisitionDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurRequisition
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	agg := requisitionAgg{}
	if aggs, err := loadRequisitionAggs(ctx, []uuid.UUID{head.ID}); err == nil {
		agg = aggs[head.ID]
	}
	proj := docstate.Project(billtype.PurRequisition, docstate.Facts{
		DocStatus:   head.DocStatus,
		Closed:      head.Closed,
		TotalQty:    agg.TotalQty,
		LinkedQty:   agg.LinkedQty,
		ExecutedQty: agg.ExecutedQty,
		RemainQty:   agg.RemainQty,
	})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: decFixedPtr(head.EstAmountWithTax),
		AmountPerm:    mask.PermPurEstPrice,
		TotalQty:      trimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	userMap, deptMap := auditmeta.ResolveUserDeptMaps(ctx, uuidPtrSlice(head.ApplicantID), uuidPtrSlice(head.DeptID))
	if head.DeptID != nil && deptMap[*head.DeptID] != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "申请部门", Value: deptMap[*head.DeptID]})
	}
	if head.ApplicantID != nil {
		if u, ok := userMap[*head.ApplicantID]; ok && u.DisplayName() != "" {
			d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "申请人", Value: u.DisplayName()})
		}
	}
	if head.RequiredDate != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "需求日期", Value: head.RequiredDate.Format("2006-01-02")})
	}

	var rows []model.PurRequisitionItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurRequisitionItem{}).Where("requisition_id = ?", billID).Count(&total)
	if err := db.Where("requisition_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.EstAmountWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) rfqDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurRFQ
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurRFQ, docstate.Facts{
		DocStatus: head.DocStatus,
		RFQStatus: head.RFQStatus,
		Closed:    head.Closed,
	})
	d := &billapi.TraceDetail{
		BillType:    p.bt,
		BillID:      head.ID.String(),
		BillNo:      head.BillNo,
		StatusLabel: proj.Label,
		StatusTag:   proj.Tag,
		BillDate:    head.BillDate.Format("2006-01-02"),
		AmountPerm:  mask.PermPurPrice,
		Remark:      head.Remark,
	}
	if head.Title != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "询价主题", Value: head.Title})
	}
	userMap, _ := auditmeta.ResolveUserDeptMaps(ctx, uuidPtrSlice(head.BuyerID), nil)
	if head.BuyerID != nil {
		if u, ok := userMap[*head.BuyerID]; ok && u.DisplayName() != "" {
			d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "采购员", Value: u.DisplayName()})
		}
	}
	if head.DeadlineAt != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "报价截止", Value: head.DeadlineAt.Format("2006-01-02")})
	}

	var rows []model.PurRFQItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurRFQItem{}).Where("rfq_id = ?", billID).Count(&total)
	if err := db.Where("rfq_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) quoteDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurQuote
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurQuote, docstate.Facts{
		DocStatus:   head.DocStatus,
		QuoteStatus: head.QuoteStatus,
	})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.QuoteDate.Format("2006-01-02"),
		AmountWithTax: decFixedPtr(head.BaseAmountWithTax),
		AmountPerm:    mask.PermPurPrice,
		Remark:        head.Remark,
	}
	if supName := p.resolveSupplier(ctx, &head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	}
	if head.RFQBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "关联询价", Value: head.RFQBillNo})
	}
	if head.ValidTo != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "有效期至", Value: head.ValidTo.Format("2006-01-02")})
	}

	var rows []model.PurQuoteItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurQuoteItem{}).Where("quote_id = ?", billID).Count(&total)
	if err := db.Where("quote_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.AmountWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) orderDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurOrder
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurOrder, docstate.Facts{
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
		AmountWithTax: decFixedPtr(head.BaseAmountWithTax),
		AmountPerm:    mask.PermPurPrice,
		TotalQty:      trimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if supName := p.resolveSupplier(ctx, &head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	}
	if whName := p.resolveWarehouse(ctx, head.WarehouseID); whName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "收货仓库", Value: whName})
	}
	userMap, _ := auditmeta.ResolveUserDeptMaps(ctx, uuidPtrSlice(head.BuyerID), nil)
	if head.BuyerID != nil {
		if u, ok := userMap[*head.BuyerID]; ok && u.DisplayName() != "" {
			d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "采购员", Value: u.DisplayName()})
		}
	}
	if head.ExpectedDate != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "预计交期", Value: head.ExpectedDate.Format("2006-01-02")})
	}

	var rows []model.PurOrderItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurOrderItem{}).Where("order_id = ?", billID).Count(&total)
	if err := db.Where("order_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.BaseAmountWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) orderChangeDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurOrderChange
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurOrderChange, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: decFixedPtr(head.NewAmountTax),
		AmountPerm:    mask.PermPurPrice,
		TotalQty:      trimDec(head.NewTotalQty),
		Remark:        head.Remark,
	}
	if supName := p.resolveSupplier(ctx, &head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	}
	if head.OrderBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "原订单", Value: head.OrderBillNo})
	}
	if head.ChangeReason != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "变更原因", Value: head.ChangeReason})
	}

	var rows []model.PurOrderChangeItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurOrderChangeItem{}).Where("change_id = ?", billID).Count(&total)
	if err := db.Where("change_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.NewQty})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) receiveDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurReceive
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurReceive, docstate.Facts{
		DocStatus:  head.DocStatus,
		ExecStatus: head.ExecStatus,
	})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: decFixedPtr(head.BaseAmountWithTax),
		AmountPerm:    mask.PermPurPrice,
		TotalQty:      trimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if supName := p.resolveSupplier(ctx, head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	} else if head.ShopName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "零散店铺", Value: head.ShopName})
	}
	if whName := p.resolveWarehouse(ctx, head.WarehouseID); whName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "仓库", Value: whName})
	}
	uid := head.ReceiverID
	if uid == nil {
		uid = head.BuyerID
	}
	userMap, _ := auditmeta.ResolveUserDeptMaps(ctx, uuidPtrSlice(uid), nil)
	if uid != nil {
		if u, ok := userMap[*uid]; ok && u.DisplayName() != "" {
			d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "收料/经办", Value: u.DisplayName()})
		}
	}

	var rows []model.PurReceiveItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurReceiveItem{}).Where("receive_id = ?", billID).Count(&total)
	if err := db.Where("receive_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.BaseAmountWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) receiptDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurReceipt
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurReceipt, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: decFixedPtr(head.BaseAmountWithTax),
		AmountPerm:    mask.PermPurPrice,
		TotalQty:      trimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if supName := p.resolveSupplier(ctx, head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	} else if head.ShopName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "零散店铺", Value: head.ShopName})
	}
	if whName := p.resolveWarehouse(ctx, &head.WarehouseID); whName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "入库仓库", Value: whName})
	}
	userMap, _ := auditmeta.ResolveUserDeptMaps(ctx, uuidPtrSlice(head.BuyerID), nil)
	if head.BuyerID != nil {
		if u, ok := userMap[*head.BuyerID]; ok && u.DisplayName() != "" {
			d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "采购员", Value: u.DisplayName()})
		}
	}

	var rows []model.PurReceiptItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurReceiptItem{}).Where("receipt_id = ?", billID).Count(&total)
	if err := db.Where("receipt_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.BaseAmountWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) returnDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurReturn
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurReturn, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:      p.bt,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: decFixedPtr(head.BaseAmountWithTax),
		AmountPerm:    mask.PermPurPrice,
		TotalQty:      trimDec(head.TotalQty),
		Remark:        head.Remark,
	}
	if supName := p.resolveSupplier(ctx, head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	}
	if whName := p.resolveWarehouse(ctx, &head.WarehouseID); whName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "退货仓库", Value: whName})
	}
	if head.ReturnReason != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "退料原因", Value: head.ReturnReason})
	}

	var rows []model.PurReturnItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurReturnItem{}).Where("return_id = ?", billID).Count(&total)
	if err := db.Where("return_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.BaseAmountWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.Qty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) shipmentDetail(ctx context.Context, billID uuid.UUID) (*billapi.TraceDetail, error) {
	var head model.PurShipment
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurShipment, docstate.Facts{ShipStatus: head.ShipStatus})
	dateStr := ""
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
	if supName := p.resolveSupplier(ctx, &head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	}
	if head.Carrier != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "承运商", Value: head.Carrier})
	}
	if head.TrackingNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "运单号", Value: head.TrackingNo})
	}
	if whName := p.resolveWarehouse(ctx, head.WarehouseID); whName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "目的仓库", Value: whName})
	}
	if head.DeliveredAt != nil {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "签收时间", Value: head.DeliveredAt.Format("2006-01-02")})
	}
	if head.FreightAmount.IsPositive() {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "运费", Value: "¥" + head.FreightAmount.StringFixed(2)})
	}
	return d, nil
}

func (p *purDetailProvider) priceListDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurPriceList
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurPriceList, docstate.Facts{DocStatus: head.DocStatus, Closed: head.Closed})
	d := &billapi.TraceDetail{
		BillType:    p.bt,
		BillID:      head.ID.String(),
		BillNo:      head.BillNo,
		StatusLabel: proj.Label,
		StatusTag:   proj.Tag,
		BillDate:    head.EffectiveFrom.Format("2006-01-02"),
		AmountPerm:  mask.PermPurPrice,
		Remark:      head.Remark,
	}
	if head.Name != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "价目名称", Value: head.Name})
	}
	if supName := p.resolveSupplier(ctx, head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	}

	var rows []model.PurPriceListItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurPriceListItem{}).Where("price_list_id = ?", billID).Count(&total)
	if err := db.Where("price_list_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.PriceWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.MinQty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) priceChangeDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	var head model.PurPriceChange
	if err := pgdb.DB(ctx).First(&head, "id = ?", billID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.PurPriceChange, docstate.Facts{DocStatus: head.DocStatus})
	d := &billapi.TraceDetail{
		BillType:    p.bt,
		BillID:      head.ID.String(),
		BillNo:      head.BillNo,
		StatusLabel: proj.Label,
		StatusTag:   proj.Tag,
		BillDate:    head.BillDate.Format("2006-01-02"),
		AmountPerm:  mask.PermPurPrice,
		Remark:      head.Remark,
	}
	if head.PriceListBillNo != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "原价目表", Value: head.PriceListBillNo})
	}
	if supName := p.resolveSupplier(ctx, head.SupplierID); supName != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "供应商", Value: supName})
	}
	if head.ChangeReason != "" {
		d.Fields = append(d.Fields, billapi.TraceDetailField{Label: "调价原因", Value: head.ChangeReason})
	}

	var rows []model.PurPriceChangeItem
	var total int64
	db := pgdb.DB(ctx)
	db.Model(&model.PurPriceChangeItem{}).Where("change_id = ?", billID).Count(&total)
	if err := db.Where("change_id = ?", billID).Order("line_no ASC").Limit(maxLines).Find(&rows).Error; err == nil {
		raw := make([]rawPurTraceLine, 0, len(rows))
		for _, r := range rows {
			amt := r.NewPriceWithTax
			raw = append(raw, rawPurTraceLine{LineNo: r.LineNo, ItemID: r.ItemID, Qty: r.MinQty, Amount: &amt})
		}
		d.Lines = p.hydrateLines(ctx, raw)
	}
	d.LineCount = int(total)
	return d, nil
}

func (p *purDetailProvider) resolveSupplier(ctx context.Context, id *uuid.UUID) string {
	if p.svc == nil || p.svc.mdm == nil || id == nil || *id == uuid.Nil {
		return ""
	}
	if sup, err := p.svc.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, *id); err == nil && sup != nil {
		return sup.Name
	}
	return ""
}

func (p *purDetailProvider) resolveWarehouse(ctx context.Context, id *uuid.UUID) string {
	if p.svc == nil || p.svc.mdm == nil || id == nil || *id == uuid.Nil {
		return ""
	}
	if wh, err := p.svc.mdm.GetWarehouse(ctx, *id); err == nil && wh != nil {
		return wh.WhName
	}
	return ""
}

func (p *purDetailProvider) hydrateLines(ctx context.Context, raw []rawPurTraceLine) []billapi.TraceDetailLine {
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
			Qty:    trimDec(r.Qty),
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

func uuidPtrSlice(id *uuid.UUID) []uuid.UUID {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	return []uuid.UUID{*id}
}

func decFixedPtr(d decimal.Decimal) *string {
	s := d.StringFixed(2)
	return &s
}

func trimDec(d decimal.Decimal) string {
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

// 消除未使用 time 包的静态检查提示（如需日期格式化可复用）
var _ = time.Date
