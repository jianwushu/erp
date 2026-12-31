package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/erp/mdm/api"
	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/modules/erp/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// GetSalCustomerStatement 生成指定客户在指定时期的对账单数据。
// 当 q.Source == "customerOrders" 时，严格按下方表单查出的销售订单(OrderIDs)与销售退货单(ReturnIDs)展开明细；
// 否则按默认对账口径汇总该时期已审核的销售出库单明细及已审核销售退货单减项。
func (s *Service) GetSalCustomerStatement(ctx context.Context, q saltypes.SalStatementQuery) (*saltypes.SalStatementDTO, error) {
	if q.CustomerID == uuid.Nil {
		return nil, httpx.BadRequest("请选择客户")
	}
	if strings.EqualFold(strings.TrimSpace(q.Source), "customerOrders") {
		return s.getCustomerOrdersStatement(ctx, q)
	}

	// 1. 查询已审核销售出库单
	outDB := pgdb.DB(ctx).Model(&model.SalOutbound{}).
		Where("customer_id = ? AND doc_status = ?", q.CustomerID, docstate.Approved)
	var err error
	if outDB, err = s.applyMultiWarehouseScope(ctx, outDB, "sal_outbound", "sal_outbound_item", "outbound_id"); err != nil {
		return nil, err
	}
	if !q.DateFrom.IsZero() {
		outDB = outDB.Where("bill_date >= ?", q.DateFrom)
	}
	if !q.DateTo.IsZero() {
		outDB = outDB.Where("bill_date <= ?", q.DateTo)
	}
	var outbounds []model.SalOutbound
	if err := outDB.Preload("Items").Order("bill_date ASC, created_at ASC").Limit(1000).Find(&outbounds).Error; err != nil {
		return nil, err
	}

	// 2. 查询已审核销售退货单
	retDB := pgdb.DB(ctx).Model(&model.SalReturn{}).
		Where("customer_id = ? AND doc_status = ?", q.CustomerID, docstate.Approved)
	if retDB, err = s.applyMultiWarehouseScope(ctx, retDB, "sal_return", "sal_return_item", "return_id"); err != nil {
		return nil, err
	}
	if !q.DateFrom.IsZero() {
		retDB = retDB.Where("bill_date >= ?", q.DateFrom)
	}
	if !q.DateTo.IsZero() {
		retDB = retDB.Where("bill_date <= ?", q.DateTo)
	}
	var returns []model.SalReturn
	if err := retDB.Preload("Items").Order("bill_date ASC, created_at ASC").Limit(1000).Find(&returns).Error; err != nil {
		return nil, err
	}

	// 3. 收集关联 ID（物料、原销售订单）
	itemSet := make(map[uuid.UUID]struct{})
	orderSet := make(map[uuid.UUID]struct{})
	for _, ob := range outbounds {
		if ob.OrderID != nil && *ob.OrderID != uuid.Nil {
			orderSet[*ob.OrderID] = struct{}{}
		}
		for _, it := range ob.Items {
			itemSet[it.ItemID] = struct{}{}
			if it.SOID != nil && *it.SOID != uuid.Nil {
				orderSet[*it.SOID] = struct{}{}
			}
		}
	}
	for _, rt := range returns {
		if rt.OrderID != nil && *rt.OrderID != uuid.Nil {
			orderSet[*rt.OrderID] = struct{}{}
		}
		for _, it := range rt.Items {
			itemSet[it.ItemID] = struct{}{}
			if it.SOID != nil && *it.SOID != uuid.Nil {
				orderSet[*it.SOID] = struct{}{}
			}
		}
	}

	// 4. 解析客户、账期、物料与源单号
	var (
		custCode        string
		custName        string
		currencyCode    = "CNY"
		paymentTermName string
		itemMap         map[uuid.UUID]mdmapi.ItemInfo
	)
	if s.mdm != nil {
		if cust, cErr := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, q.CustomerID); cErr == nil && cust != nil {
			custCode = cust.Code
			custName = cust.Name
			if strings.TrimSpace(cust.CurrencyCode) != "" {
				currencyCode = strings.TrimSpace(cust.CurrencyCode)
			}
			if cust.PaymentTermID != nil && *cust.PaymentTermID != uuid.Nil {
				if pt, ptErr := s.mdm.GetPaymentTerm(ctx, *cust.PaymentTermID); ptErr == nil && pt != nil {
					paymentTermName = strings.TrimSpace(pt.TermName)
				}
			}
			if paymentTermName == "" && cust.CreditDays > 0 {
				paymentTermName = fmt.Sprintf("月结%d天", cust.CreditDays)
			}
		}
		if len(itemSet) > 0 {
			ids := make([]uuid.UUID, 0, len(itemSet))
			for id := range itemSet {
				ids = append(ids, id)
			}
			itemMap, _ = s.mdm.GetItems(ctx, ids)
		}
	}

	orderNoMap := make(map[uuid.UUID]string, len(orderSet))
	if len(orderSet) > 0 {
		ids := make([]uuid.UUID, 0, len(orderSet))
		for id := range orderSet {
			ids = append(ids, id)
		}
		var ords []struct {
			ID     uuid.UUID `gorm:"column:id"`
			BillNo string    `gorm:"column:bill_no"`
		}
		if err := pgdb.DB(ctx).Model(&model.SalOrder{}).Select("id, bill_no").Where("id IN ?", ids).Scan(&ords).Error; err == nil {
			for _, o := range ords {
				orderNoMap[o.ID] = o.BillNo
			}
		}
	}

	// 5. 组装交易明细行并按日期、单号、行号排序
	type rawLine struct {
		billDate       time.Time
		deliveryBillNo string
		origLineNo     int
		row            saltypes.SalStatementItemDTO
	}
	var lines []rawLine

	totalQty := decimal.Zero
	totalAmount := decimal.Zero
	shipmentAmountWithTax := decimal.Zero
	returnAmountWithTax := decimal.Zero
	taxRate := decimal.NewFromInt(13)
	taxRateResolved := false

	for _, ob := range outbounds {
		rate := ob.ExchangeRate
		if !rate.IsPositive() {
			rate = decimal.NewFromInt(1)
		}
		for _, it := range ob.Items {
			if !taxRateResolved {
				taxRate = it.TaxRate
				taxRateResolved = true
			}
			var orderNo string
			if it.SOID != nil && *it.SOID != uuid.Nil {
				orderNo = orderNoMap[*it.SOID]
			}
			if orderNo == "" && ob.OrderID != nil && *ob.OrderID != uuid.Nil {
				orderNo = orderNoMap[*ob.OrderID]
			}
			info := itemMap[it.ItemID]
			unitName := info.BaseUnitName

			price := money.RoundPrice(it.Price.Mul(rate))
			priceWithTax := money.RoundPrice(it.PriceWithTax.Mul(rate))
			amt := money.RoundAmount(it.BaseAmount)
			amtWithTax := money.RoundAmount(it.BaseAmountWithTax)

			totalQty = totalQty.Add(it.Qty)
			totalAmount = totalAmount.Add(amt)
			shipmentAmountWithTax = shipmentAmountWithTax.Add(amtWithTax)

			remark := strings.TrimSpace(it.Remark)
			if remark == "" {
				remark = strings.TrimSpace(ob.Remark)
			}
			lines = append(lines, rawLine{
				billDate:       ob.BillDate,
				deliveryBillNo: ob.BillNo,
				origLineNo:     it.LineNo,
				row: saltypes.SalStatementItemDTO{
					DocType:        "outbound",
					BillDate:       ob.BillDate.Format("2006-01-02"),
					OrderBillNo:    orderNo,
					ItemCode:       info.ItemCode,
					ItemName:       info.ItemName,
					Spec:           info.Spec,
					UnitName:       unitName,
					Qty:            it.Qty,
					Price:          decPtr(price),
					TaxRate:        it.TaxRate,
					PriceWithTax:   decPtr(priceWithTax),
					Amount:         decPtr(amt),
					AmountWithTax:  decPtr(amtWithTax),
					DeliveryBillNo: ob.BillNo,
					Remark:         remark,
				},
			})
		}
	}

	for _, rt := range returns {
		rate := rt.ExchangeRate
		if !rate.IsPositive() {
			rate = decimal.NewFromInt(1)
		}
		for _, it := range rt.Items {
			if !taxRateResolved {
				taxRate = it.TaxRate
				taxRateResolved = true
			}
			var orderNo string
			if it.SOID != nil && *it.SOID != uuid.Nil {
				orderNo = orderNoMap[*it.SOID]
			}
			if orderNo == "" && rt.OrderID != nil && *rt.OrderID != uuid.Nil {
				orderNo = orderNoMap[*rt.OrderID]
			}
			info := itemMap[it.ItemID]
			unitName := info.BaseUnitName

			price := money.RoundPrice(it.Price.Mul(rate))
			priceWithTax := money.RoundPrice(it.PriceWithTax.Mul(rate))
			amt := money.RoundAmount(it.BaseAmount)
			amtWithTax := money.RoundAmount(it.BaseAmountWithTax)

			totalQty = totalQty.Sub(it.Qty)
			totalAmount = totalAmount.Sub(amt)
			returnAmountWithTax = returnAmountWithTax.Add(amtWithTax)

			remark := strings.TrimSpace(it.Remark)
			if remark == "" {
				remark = strings.TrimSpace(rt.ReturnReason)
			}
			if remark == "" {
				remark = strings.TrimSpace(rt.Remark)
			}
			if remark == "" {
				remark = "退货"
			}
			lines = append(lines, rawLine{
				billDate:       rt.BillDate,
				deliveryBillNo: rt.BillNo,
				origLineNo:     it.LineNo,
				row: saltypes.SalStatementItemDTO{
					DocType:        "return",
					BillDate:       rt.BillDate.Format("2006-01-02"),
					OrderBillNo:    orderNo,
					ItemCode:       info.ItemCode,
					ItemName:       info.ItemName,
					Spec:           info.Spec,
					UnitName:       unitName,
					Qty:            it.Qty.Neg(),
					Price:          decPtr(price),
					TaxRate:        it.TaxRate,
					PriceWithTax:   decPtr(priceWithTax),
					Amount:         decPtr(amt.Neg()),
					AmountWithTax:  decPtr(amtWithTax.Neg()),
					DeliveryBillNo: rt.BillNo,
					Remark:         remark,
				},
			})
		}
	}

	sort.Slice(lines, func(i, j int) bool {
		if !lines[i].billDate.Equal(lines[j].billDate) {
			return lines[i].billDate.Before(lines[j].billDate)
		}
		if lines[i].deliveryBillNo != lines[j].deliveryBillNo {
			return lines[i].deliveryBillNo < lines[j].deliveryBillNo
		}
		return lines[i].origLineNo < lines[j].origLineNo
	})

	items := make([]saltypes.SalStatementItemDTO, 0, len(lines))
	for idx, l := range lines {
		l.row.LineNo = idx + 1
		items = append(items, l.row)
	}

	shipR := money.RoundAmount(shipmentAmountWithTax)
	retR := money.RoundAmount(returnAmountWithTax)
	confirmR := money.RoundAmount(shipR.Sub(retR))
	totalAmtR := money.RoundAmount(totalAmount)

	resp := &saltypes.SalStatementDTO{
		CustomerID:            q.CustomerID,
		CustomerCode:          custCode,
		CustomerName:          custName,
		CurrencyCode:          currencyCode,
		TaxIncluded:           q.TaxIncluded,
		TaxRate:               taxRate,
		PaymentTermName:       paymentTermName,
		TotalQty:              totalQty,
		TotalAmount:           decPtr(totalAmtR),
		TotalAmountWithTax:    decPtr(confirmR),
		ShipmentAmountWithTax: decPtr(shipR),
		ReturnAmountWithTax:   decPtr(retR),
		ConfirmAmountWithTax:  decPtr(confirmR),
		PayableAmount:         decPtr(confirmR),
		Items:                 items,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// getCustomerOrdersStatement 仅按「客户订单/退单明细」下方表单查询出的订单与退货单 ID 展开对账单明细。
func (s *Service) getCustomerOrdersStatement(ctx context.Context, q saltypes.SalStatementQuery) (*saltypes.SalStatementDTO, error) {
	var orders []model.SalOrder
	if len(q.OrderIDs) > 0 {
		ordDB := applyDataScope(ctx, pgdb.DB(ctx).Model(&model.SalOrder{}), "dept_id", "owner_id").
			Where("customer_id = ? AND id IN ?", q.CustomerID, q.OrderIDs)
		if err := ordDB.Preload("Items").Order("bill_date ASC, created_at ASC").Find(&orders).Error; err != nil {
			return nil, err
		}
	}

	var returns []model.SalReturn
	if len(q.ReturnIDs) > 0 {
		retDB := pgdb.DB(ctx).Model(&model.SalReturn{}).
			Where("customer_id = ? AND id IN ?", q.CustomerID, q.ReturnIDs)
		var err error
		if retDB, err = s.applyMultiWarehouseScope(ctx, retDB, "sal_return", "sal_return_item", "return_id"); err != nil {
			return nil, err
		}
		if err := retDB.Preload("Items").Order("bill_date ASC, created_at ASC").Find(&returns).Error; err != nil {
			return nil, err
		}
	}

	itemSet := make(map[uuid.UUID]struct{})
	orderItemIDs := make([]uuid.UUID, 0)
	srcOrderSet := make(map[uuid.UUID]struct{})
	for _, ord := range orders {
		for _, it := range ord.Items {
			itemSet[it.ItemID] = struct{}{}
			orderItemIDs = append(orderItemIDs, it.ID)
		}
	}
	for _, rt := range returns {
		if rt.OrderID != nil && *rt.OrderID != uuid.Nil {
			srcOrderSet[*rt.OrderID] = struct{}{}
		}
		for _, it := range rt.Items {
			itemSet[it.ItemID] = struct{}{}
			if it.SOID != nil && *it.SOID != uuid.Nil {
				srcOrderSet[*it.SOID] = struct{}{}
			}
		}
	}

	// 解析客户、账期与物料信息
	var (
		custCode        string
		custName        string
		currencyCode    = "CNY"
		paymentTermName string
		itemMap         map[uuid.UUID]mdmapi.ItemInfo
	)
	if s.mdm != nil {
		if cust, cErr := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, q.CustomerID); cErr == nil && cust != nil {
			custCode = cust.Code
			custName = cust.Name
			if strings.TrimSpace(cust.CurrencyCode) != "" {
				currencyCode = strings.TrimSpace(cust.CurrencyCode)
			}
			if cust.PaymentTermID != nil && *cust.PaymentTermID != uuid.Nil {
				if pt, ptErr := s.mdm.GetPaymentTerm(ctx, *cust.PaymentTermID); ptErr == nil && pt != nil {
					paymentTermName = strings.TrimSpace(pt.TermName)
				}
			}
			if paymentTermName == "" && cust.CreditDays > 0 {
				paymentTermName = fmt.Sprintf("月结%d天", cust.CreditDays)
			}
		}
		if len(itemSet) > 0 {
			ids := make([]uuid.UUID, 0, len(itemSet))
			for id := range itemSet {
				ids = append(ids, id)
			}
			itemMap, _ = s.mdm.GetItems(ctx, ids)
		}
	}

	// 查询订单行关联的已审核出库单号（送货单号）
	deliveryNoBySOItem := make(map[uuid.UUID]string)
	if len(orderItemIDs) > 0 {
		var obLinks []struct {
			SOItemID uuid.UUID `gorm:"column:so_item_id"`
			BillNo   string    `gorm:"column:bill_no"`
		}
		if err := pgdb.DB(ctx).Table("sal_outbound_item AS oi").
			Joins("JOIN sal_outbound AS o ON o.id = oi.outbound_id").
			Select("oi.so_item_id, o.bill_no").
			Where("oi.so_item_id IN ? AND o.deleted_at IS NULL AND o.doc_status = ?", orderItemIDs, docstate.Approved).
			Order("o.bill_date ASC, o.bill_no ASC").
			Scan(&obLinks).Error; err == nil {
			seen := make(map[uuid.UUID]map[string]struct{})
			for _, l := range obLinks {
				if l.BillNo == "" {
					continue
				}
				if seen[l.SOItemID] == nil {
					seen[l.SOItemID] = make(map[string]struct{})
				}
				if _, dup := seen[l.SOItemID][l.BillNo]; dup {
					continue
				}
				seen[l.SOItemID][l.BillNo] = struct{}{}
				if deliveryNoBySOItem[l.SOItemID] == "" {
					deliveryNoBySOItem[l.SOItemID] = l.BillNo
				} else {
					deliveryNoBySOItem[l.SOItemID] += "、" + l.BillNo
				}
			}
		}
	}

	// 解析退货单关联的原订单号
	srcOrderNoMap := make(map[uuid.UUID]string, len(srcOrderSet))
	if len(srcOrderSet) > 0 {
		ids := make([]uuid.UUID, 0, len(srcOrderSet))
		for id := range srcOrderSet {
			ids = append(ids, id)
		}
		var ords []struct {
			ID     uuid.UUID `gorm:"column:id"`
			BillNo string    `gorm:"column:bill_no"`
		}
		if err := pgdb.DB(ctx).Model(&model.SalOrder{}).Select("id, bill_no").Where("id IN ?", ids).Scan(&ords).Error; err == nil {
			for _, o := range ords {
				srcOrderNoMap[o.ID] = o.BillNo
			}
		}
	}

	type rawLine struct {
		billDate   time.Time
		billNo     string
		origLineNo int
		row        saltypes.SalStatementItemDTO
	}
	var lines []rawLine

	totalQty := decimal.Zero
	totalAmount := decimal.Zero
	orderAmountSum := decimal.Zero
	returnAmountSum := decimal.Zero
	taxRate := decimal.NewFromInt(13)
	taxRateResolved := false

	userRemark := strings.TrimSpace(q.Remark)

	for _, ord := range orders {
		rate := ord.ExchangeRate
		if !rate.IsPositive() {
			rate = decimal.NewFromInt(1)
		}
		for _, it := range ord.Items {
			if !taxRateResolved {
				taxRate = it.TaxRate
				taxRateResolved = true
			}
			info := itemMap[it.ItemID]
			price := money.RoundPrice(it.Price.Mul(rate))
			priceWithTax := money.RoundPrice(it.PriceWithTax.Mul(rate))
			amt := money.RoundAmount(it.BaseAmount)
			amtWithTax := money.RoundAmount(it.BaseAmountWithTax)
			effPrice := priceWithTax
			effAmt := amtWithTax
			if !q.TaxIncluded {
				effPrice = price
				effAmt = amt
			}

			totalQty = totalQty.Add(it.Qty)
			totalAmount = totalAmount.Add(amt)
			orderAmountSum = orderAmountSum.Add(effAmt)

			lines = append(lines, rawLine{
				billDate:   ord.BillDate,
				billNo:     ord.BillNo,
				origLineNo: it.LineNo,
				row: saltypes.SalStatementItemDTO{
					DocType:        "order",
					BillDate:       ord.BillDate.Format("2006-01-02"),
					OrderBillNo:    ord.BillNo,
					ItemCode:       info.ItemCode,
					ItemName:       info.ItemName,
					Spec:           info.Spec,
					UnitName:       info.BaseUnitName,
					Qty:            it.Qty,
					Price:          decPtr(price),
					TaxRate:        it.TaxRate,
					PriceWithTax:   decPtr(effPrice),
					Amount:         decPtr(amt),
					AmountWithTax:  decPtr(effAmt),
					DeliveryBillNo: deliveryNoBySOItem[it.ID],
					Remark:         userRemark,
				},
			})
		}
	}

	for _, rt := range returns {
		rate := rt.ExchangeRate
		if !rate.IsPositive() {
			rate = decimal.NewFromInt(1)
		}
		for _, it := range rt.Items {
			if !taxRateResolved {
				taxRate = it.TaxRate
				taxRateResolved = true
			}
			var orderNo string
			if it.SOID != nil && *it.SOID != uuid.Nil {
				orderNo = srcOrderNoMap[*it.SOID]
			}
			if orderNo == "" && rt.OrderID != nil && *rt.OrderID != uuid.Nil {
				orderNo = srcOrderNoMap[*rt.OrderID]
			}
			info := itemMap[it.ItemID]
			price := money.RoundPrice(it.Price.Mul(rate))
			priceWithTax := money.RoundPrice(it.PriceWithTax.Mul(rate))
			amt := money.RoundAmount(it.BaseAmount)
			amtWithTax := money.RoundAmount(it.BaseAmountWithTax)
			effPrice := priceWithTax
			effAmt := amtWithTax
			if !q.TaxIncluded {
				effPrice = price
				effAmt = amt
			}

			totalQty = totalQty.Sub(it.Qty)
			totalAmount = totalAmount.Sub(amt)
			returnAmountSum = returnAmountSum.Add(effAmt)

			lines = append(lines, rawLine{
				billDate:   rt.BillDate,
				billNo:     rt.BillNo,
				origLineNo: it.LineNo,
				row: saltypes.SalStatementItemDTO{
					DocType:        "return",
					BillDate:       rt.BillDate.Format("2006-01-02"),
					OrderBillNo:    orderNo,
					ItemCode:       info.ItemCode,
					ItemName:       info.ItemName,
					Spec:           info.Spec,
					UnitName:       info.BaseUnitName,
					Qty:            it.Qty.Neg(),
					Price:          decPtr(price),
					TaxRate:        it.TaxRate,
					PriceWithTax:   decPtr(effPrice),
					Amount:         decPtr(amt.Neg()),
					AmountWithTax:  decPtr(effAmt.Neg()),
					DeliveryBillNo: rt.BillNo,
					Remark:         userRemark,
				},
			})
		}
	}

	sort.Slice(lines, func(i, j int) bool {
		if !lines[i].billDate.Equal(lines[j].billDate) {
			return lines[i].billDate.Before(lines[j].billDate)
		}
		if lines[i].billNo != lines[j].billNo {
			return lines[i].billNo < lines[j].billNo
		}
		return lines[i].origLineNo < lines[j].origLineNo
	})

	items := make([]saltypes.SalStatementItemDTO, 0, len(lines))
	for idx, l := range lines {
		l.row.LineNo = idx + 1
		items = append(items, l.row)
	}

	ordR := money.RoundAmount(orderAmountSum)
	retR := money.RoundAmount(returnAmountSum)
	confirmR := money.RoundAmount(ordR.Sub(retR))
	totalAmtR := money.RoundAmount(totalAmount)

	resp := &saltypes.SalStatementDTO{
		CustomerID:            q.CustomerID,
		CustomerCode:          custCode,
		CustomerName:          custName,
		CurrencyCode:          currencyCode,
		TaxIncluded:           q.TaxIncluded,
		TaxRate:               taxRate,
		PaymentTermName:       paymentTermName,
		TotalQty:              totalQty,
		TotalAmount:           decPtr(totalAmtR),
		TotalAmountWithTax:    decPtr(confirmR),
		ShipmentAmountWithTax: decPtr(ordR),
		ReturnAmountWithTax:   decPtr(retR),
		ConfirmAmountWithTax:  decPtr(confirmR),
		PayableAmount:         decPtr(confirmR),
		Items:                 items,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}
