package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/scm/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type OrderChangeQuery struct {
	OrderID     *uuid.UUID
	OrderBillNo string
	DocStatus   string
	Status      string
	Page        int
	PageSize    int
}

type OrderChangeItemReq struct {
	ChangeType      string          `json:"changeType"` // modify | add | cancel
	OrderItemID     *uuid.UUID      `json:"orderItemId"`
	ItemID          uuid.UUID       `json:"itemId"`
	UnitID          uuid.UUID       `json:"unitId"`
	NewQty          decimal.Decimal `json:"newQty"`
	NewPrice        decimal.Decimal `json:"newPrice"`
	NewPriceWithTax decimal.Decimal `json:"newPriceWithTax"`
	NewTaxRate      decimal.Decimal `json:"newTaxRate"`
	NewExpectedDate *time.Time      `json:"newExpectedDate"`
	NewClosed       bool            `json:"newClosed"`
	Remark          string          `json:"remark"`
}

type SaveOrderChangeReq struct {
	OrderID      uuid.UUID            `json:"orderId"`
	BillDate     *time.Time           `json:"billDate"`
	ChangeReason string               `json:"changeReason"`
	Remark       string               `json:"remark"`
	Items        []OrderChangeItemReq `json:"items"`
}

type OrderChangeView struct {
	ID               uuid.UUID        `json:"id"`
	BillNo           string           `json:"billNo"`
	BillDate         string           `json:"billDate"`
	OrderID          uuid.UUID        `json:"orderId"`
	OrderBillNo      string           `json:"orderBillNo"`
	CustomerID       uuid.UUID        `json:"customerId"`
	CustomerName     string           `json:"customerName,omitempty"`
	ChangeSeq        int              `json:"changeSeq"`
	ChangeReason     string           `json:"changeReason"`
	DocStatus        string           `json:"docStatus"`
	Status           string           `json:"status"`
	StatusLabel      string           `json:"statusLabel"`
	StatusTag        string           `json:"statusTag"`
	OldTotalQty      decimal.Decimal  `json:"oldTotalQty"`
	NewTotalQty      decimal.Decimal  `json:"newTotalQty"`
	OldAmountWithTax *decimal.Decimal `json:"oldAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewAmountWithTax *decimal.Decimal `json:"newAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Remark           string           `json:"remark"`
	ApprovedAt       *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt        time.Time        `json:"createdAt"`
}

type OrderChangeItemView struct {
	ID              uuid.UUID        `json:"id"`
	LineNo          int              `json:"lineNo"`
	ChangeType      string           `json:"changeType"`
	OrderItemID     *uuid.UUID       `json:"orderItemId,omitempty"`
	ItemID          uuid.UUID        `json:"itemId"`
	ItemCode        string           `json:"itemCode,omitempty"`
	ItemName        string           `json:"itemName,omitempty"`
	Spec            string           `json:"spec,omitempty"`
	UnitID          uuid.UUID        `json:"unitId"`
	UnitName        string           `json:"unitName,omitempty"`
	OldQty          decimal.Decimal  `json:"oldQty"`
	NewQty          decimal.Decimal  `json:"newQty"`
	ExecutedQty     decimal.Decimal  `json:"executedQty"`
	OldPrice        *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPrice        *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldPriceWithTax *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPriceWithTax *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldTaxRate      decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate      decimal.Decimal  `json:"newTaxRate"`
	OldExpectedDate string           `json:"oldExpectedDate,omitempty"`
	NewExpectedDate string           `json:"newExpectedDate,omitempty"`
	OldClosed       bool             `json:"oldClosed"`
	NewClosed       bool             `json:"newClosed"`
	Remark          string           `json:"remark"`
}

type OrderChangeDetailResp struct {
	OrderChangeView
	auditmeta.Names
	UpdatedAt time.Time             `json:"updatedAt"`
	Items     []OrderChangeItemView `json:"items"`
}

func (s *Service) ListOrderChanges(ctx context.Context, q OrderChangeQuery) ([]OrderChangeView, int64, error) {
	page, size := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.SalOrderChange{})
	if q.OrderID != nil && *q.OrderID != uuid.Nil {
		db = db.Where("order_id = ?", *q.OrderID)
	}
	if kw := strings.TrimSpace(q.OrderBillNo); kw != "" {
		db = db.Where("order_bill_no ILIKE ? OR bill_no ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if st := strings.TrimSpace(q.DocStatus); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalOrderChange, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalOrderChange
	if err := db.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]OrderChangeView, 0, len(rows))
	custCache := make(map[uuid.UUID]string)
	for _, r := range rows {
		custName := custCache[r.CustomerID]
		if custName == "" && s.mdm != nil {
			if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, r.CustomerID); err == nil && p != nil {
				custName = p.Name
				custCache[r.CustomerID] = custName
			}
		}
		proj := docstate.Project(billtype.SalOrderChange, docstate.Facts{DocStatus: r.DocStatus})
		out = append(out, OrderChangeView{
			ID:               r.ID,
			BillNo:           r.BillNo,
			BillDate:         r.BillDate.Format("2006-01-02"),
			OrderID:          r.OrderID,
			OrderBillNo:      r.OrderBillNo,
			CustomerID:       r.CustomerID,
			CustomerName:     custName,
			ChangeSeq:        r.ChangeSeq,
			ChangeReason:     r.ChangeReason,
			DocStatus:        r.DocStatus,
			Status:           string(proj.Status),
			StatusLabel:      proj.Label,
			StatusTag:        proj.Tag,
			OldTotalQty:      r.OldTotalQty,
			NewTotalQty:      r.NewTotalQty,
			OldAmountWithTax: decPtr(r.OldAmountTax),
			NewAmountWithTax: decPtr(r.NewAmountTax),
			Remark:           r.Remark,
			ApprovedAt:       r.ApprovedAt,
			CreatedAt:        r.CreatedAt,
		})
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetOrderChange(ctx context.Context, id uuid.UUID) (*OrderChangeDetailResp, error) {
	var head model.SalOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, httpx.NotFound("销售订单变更单不存在")
	}
	var items []model.SalOrderChangeItem
	if err := pgdb.DB(ctx).Where("change_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	custName := ""
	if s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, head.CustomerID); err == nil && p != nil {
			custName = p.Name
		}
	}
	itemViews := make([]OrderChangeItemView, 0, len(items))
	for _, it := range items {
		info := itemMap[it.ItemID]
		oldExp, newExp := "", ""
		if it.OldExpectedDate != nil {
			oldExp = it.OldExpectedDate.Format("2006-01-02")
		}
		if it.NewExpectedDate != nil {
			newExp = it.NewExpectedDate.Format("2006-01-02")
		}
		itemViews = append(itemViews, OrderChangeItemView{
			ID:              it.ID,
			LineNo:          it.LineNo,
			ChangeType:      it.ChangeType,
			OrderItemID:     it.OrderItemID,
			ItemID:          it.ItemID,
			ItemCode:        info.ItemCode,
			ItemName:        info.ItemName,
			Spec:            info.Spec,
			UnitID:          it.UnitID,
			UnitName:        info.BaseUnitName,
			OldQty:          it.OldQty,
			NewQty:          it.NewQty,
			ExecutedQty:     it.ExecutedQty,
			OldPrice:        decPtr(it.OldPrice),
			NewPrice:        decPtr(it.NewPrice),
			OldPriceWithTax: decPtr(it.OldPriceWithTax),
			NewPriceWithTax: decPtr(it.NewPriceWithTax),
			OldTaxRate:      it.OldTaxRate,
			NewTaxRate:      it.NewTaxRate,
			OldExpectedDate: oldExp,
			NewExpectedDate: newExp,
			OldClosed:       it.OldClosed,
			NewClosed:       it.NewClosed,
			Remark:          it.Remark,
		})
	}
	proj := docstate.Project(billtype.SalOrderChange, docstate.Facts{DocStatus: head.DocStatus})
	resp := &OrderChangeDetailResp{
		OrderChangeView: OrderChangeView{
			ID:               head.ID,
			BillNo:           head.BillNo,
			BillDate:         head.BillDate.Format("2006-01-02"),
			OrderID:          head.OrderID,
			OrderBillNo:      head.OrderBillNo,
			CustomerID:       head.CustomerID,
			CustomerName:     custName,
			ChangeSeq:        head.ChangeSeq,
			ChangeReason:     head.ChangeReason,
			DocStatus:        head.DocStatus,
			Status:           string(proj.Status),
			StatusLabel:      proj.Label,
			StatusTag:        proj.Tag,
			OldTotalQty:      head.OldTotalQty,
			NewTotalQty:      head.NewTotalQty,
			OldAmountWithTax: decPtr(head.OldAmountTax),
			NewAmountWithTax: decPtr(head.NewAmountTax),
			Remark:           head.Remark,
			ApprovedAt:       head.ApprovedAt,
			CreatedAt:        head.CreatedAt,
		},
		Names:     auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt: head.UpdatedAt,
		Items:     itemViews,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) CreateOrderChange(ctx context.Context, req SaveOrderChangeReq) (*OrderChangeDetailResp, error) {
	if req.OrderID == uuid.Nil {
		return nil, httpx.BadRequest("原销售订单 ID 不能为空")
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("变更明细不能为空")
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var so model.SalOrder
		if err := db.Where("id = ?", req.OrderID).First(&so).Error; err != nil {
			return httpx.NotFound("原销售订单不存在")
		}
		if so.DocStatus != docstate.Approved || so.Closed {
			return httpx.BadRequest("仅已审核且未关闭的销售订单允许发起变更")
		}
		var origItems []model.SalOrderItem
		if err := db.Where("order_id = ?", so.ID).Order("line_no ASC").Find(&origItems).Error; err != nil {
			return err
		}
		origMap := make(map[uuid.UUID]model.SalOrderItem, len(origItems))
		for _, it := range origItems {
			origMap[it.ID] = it
		}

		var prevCount int64
		_ = db.Model(&model.SalOrderChange{}).Where("order_id = ?", so.ID).Count(&prevCount).Error

		billNo, err := s.nextCode(txCtx, billtype.SalOrderChange, "SOC")
		if err != nil {
			return err
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		chg := model.SalOrderChange{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:       billNo,
			BillDate:     billDate,
			OrderID:      so.ID,
			OrderBillNo:  so.BillNo,
			CustomerID:   so.CustomerID,
			ChangeSeq:    int(prevCount) + 1,
			ChangeReason: strings.TrimSpace(req.ChangeReason),
			DocStatus:    docstate.Draft,
			OldTotalQty:  so.TotalQty,
			OldAmountTax: so.TotalAmountWithTax,
			Remark:       strings.TrimSpace(req.Remark),
			Version:      1,
		}

		chgItems := make([]model.SalOrderChangeItem, 0, len(req.Items))
		simQtyMap := make(map[uuid.UUID]decimal.Decimal, len(origItems))
		simAmtMap := make(map[uuid.UUID]decimal.Decimal, len(origItems))
		for _, oi := range origItems {
			simQtyMap[oi.ID] = oi.Qty
			simAmtMap[oi.ID] = oi.AmountWithTax
		}
		addedQty := decimal.Zero
		addedAmt := decimal.Zero

		for i, ln := range req.Items {
			ct := strings.TrimSpace(ln.ChangeType)
			if ct == "" {
				if ln.OrderItemID != nil && *ln.OrderItemID != uuid.Nil {
					if ln.NewClosed && ln.NewQty.IsZero() {
						ct = "cancel"
					} else {
						ct = "modify"
					}
				} else {
					ct = "add"
				}
			}
			if ct == "cancel" {
				ln.NewClosed = true
			}
			if ct != "cancel" && !ln.NewQty.IsPositive() {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行变更后数量必须大于 0", i+1))
			}
			if ln.NewQty.IsNegative() {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行变更后数量不能为负数", i+1))
			}
			ci := model.SalOrderChangeItem{
				ID:              pgdb.NewID(),
				ChangeID:        chg.ID,
				LineNo:          i + 1,
				ChangeType:      ct,
				NewQty:          ln.NewQty,
				NewTaxRate:      ln.NewTaxRate,
				NewExpectedDate: ln.NewExpectedDate,
				NewClosed:       ln.NewClosed,
				Remark:          strings.TrimSpace(ln.Remark),
			}
			if ct == "modify" || ct == "cancel" {
				if ln.OrderItemID == nil || *ln.OrderItemID == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行修改/取消行必须指定原订单行 ID", i+1))
				}
				orig, ok := origMap[*ln.OrderItemID]
				if !ok {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行原订单明细不存在", i+1))
				}
				minQty := orig.ExecutedQty
				if orig.LinkedQty.GreaterThan(minQty) {
					minQty = orig.LinkedQty
				}
				if ct == "cancel" && ln.NewQty.IsZero() && minQty.IsPositive() {
					ln.NewQty = minQty
					ci.NewQty = minQty
				}
				if ln.NewQty.LessThan(minQty) {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行变更后数量 (%s) 不能小于已执行/已关联数量 (%s)", i+1, ln.NewQty.String(), minQty.String()))
				}
				taxRate := ln.NewTaxRate
				if taxRate.IsZero() && orig.TaxRate.IsPositive() {
					taxRate = orig.TaxRate
				}
				li := pricing.LineInput{Qty: ln.NewQty, TaxRate: taxRate, DiscountRate: orig.DiscountRate}
				if so.TaxIncluded {
					p := ln.NewPriceWithTax
					if p.IsZero() {
						p = orig.PriceWithTax
					}
					li.PriceWithTax = p
				} else {
					p := ln.NewPrice
					if p.IsZero() {
						p = orig.Price
					}
					li.Price = p
				}
				calc, calcErr := pricing.CalcLine(li, so.TaxIncluded, so.ExchangeRate)
				if calcErr != nil {
					return calcErr
				}
				ci.OrderItemID = ln.OrderItemID
				ci.ItemID = orig.ItemID
				ci.UnitID = orig.UnitID
				ci.OldQty = orig.Qty
				ci.ExecutedQty = orig.ExecutedQty
				ci.OldPrice = orig.Price
				ci.NewPrice = calc.Price
				ci.OldPriceWithTax = orig.PriceWithTax
				ci.NewPriceWithTax = calc.PriceWithTax
				ci.OldTaxRate = orig.TaxRate
				ci.NewTaxRate = calc.TaxRate
				ci.OldExpectedDate = orig.ExpectedDate
				ci.OldClosed = orig.Closed
				simQtyMap[orig.ID] = ln.NewQty
				simAmtMap[orig.ID] = calc.AmountWithTax
			} else {
				if ln.ItemID == uuid.Nil || ln.UnitID == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行新增行必须指定物料与单位", i+1))
				}
				li := pricing.LineInput{Qty: ln.NewQty, TaxRate: ln.NewTaxRate, Price: ln.NewPrice, PriceWithTax: ln.NewPriceWithTax}
				calc, calcErr := pricing.CalcLine(li, so.TaxIncluded, so.ExchangeRate)
				if calcErr != nil {
					return calcErr
				}
				ci.ItemID = ln.ItemID
				ci.UnitID = ln.UnitID
				ci.NewPrice = calc.Price
				ci.NewPriceWithTax = calc.PriceWithTax
				ci.NewTaxRate = calc.TaxRate
				addedQty = addedQty.Add(ln.NewQty)
				addedAmt = addedAmt.Add(calc.AmountWithTax)
			}
			chgItems = append(chgItems, ci)
		}

		newTotalQty := addedQty
		newTotalAmt := addedAmt
		for _, q := range simQtyMap {
			newTotalQty = newTotalQty.Add(q)
		}
		for _, a := range simAmtMap {
			newTotalAmt = newTotalAmt.Add(a)
		}
		chg.NewTotalQty = newTotalQty
		chg.NewAmountTax = money.RoundAmount(newTotalAmt)

		if err := db.Create(&chg).Error; err != nil {
			return err
		}
		if err := db.Create(&chgItems).Error; err != nil {
			return err
		}
		createdID = chg.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrderChange(ctx, createdID)
}

func (s *Service) DeleteOrderChange(ctx context.Context, id uuid.UUID) error {
	var chg model.SalOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&chg).Error; err != nil {
		return httpx.NotFound("销售订单变更单不存在")
	}
	if !docstate.CanEdit(chg.DocStatus) {
		return httpx.BadRequest("仅草稿或驳回状态的变更单允许删除")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.SalOrderChange, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("change_id = ?", id).Delete(&model.SalOrderChangeItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&chg).Error
	})
}

// onOrderChangeApprove 销售订单变更单审核生效的同事务业务效果：原子应用变更至原销售订单、
// 联动重算 inv.Reserve 锁库并写入追溯关系。变更单审核后不支持反审核。
func (s *Service) onOrderChangeApprove(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var chg model.SalOrderChange
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&chg).Error; err != nil {
		return httpx.NotFound("销售订单变更单不存在")
	}
	var chgItems []model.SalOrderChangeItem
	if err := db.Where("change_id = ?", id).Order("line_no ASC").Find(&chgItems).Error; err != nil {
		return err
	}

	var so model.SalOrder
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", chg.OrderID).First(&so).Error; err != nil {
		return httpx.NotFound("原销售订单不存在")
	}
	if so.DocStatus != docstate.Approved || so.Closed {
		return httpx.BadRequest("原销售订单已关闭或未审核，无法应用变更")
	}
	var soItems []model.SalOrderItem
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", so.ID).Order("line_no ASC").Find(&soItems).Error; err != nil {
		return err
	}
	soItemMap := make(map[uuid.UUID]*model.SalOrderItem, len(soItems))
	maxLineNo := 0
	for i := range soItems {
		soItemMap[soItems[i].ID] = &soItems[i]
		if soItems[i].LineNo > maxLineNo {
			maxLineNo = soItems[i].LineNo
		}
	}

	links := make([]billapi.LinkInput, 0, len(chgItems))
	for _, ci := range chgItems {
		if (ci.ChangeType == "modify" || ci.ChangeType == "cancel") && ci.OrderItemID != nil {
			orig, ok := soItemMap[*ci.OrderItemID]
			if !ok {
				return httpx.BadRequest("原销售订单行不存在")
			}
			minQty := orig.ExecutedQty
			if orig.LinkedQty.GreaterThan(minQty) {
				minQty = orig.LinkedQty
			}
			if ci.NewQty.LessThan(minQty) {
				return httpx.BadRequest(fmt.Sprintf("变更行 %d 新数量 (%s) 小于最新已执行/已关联数量 (%s)", ci.LineNo, ci.NewQty.String(), minQty.String()))
			}
			baseQty := ci.NewQty
			if s.mdm != nil {
				if bq, err := s.mdm.ConvertUom(txCtx, orig.ItemID, orig.UnitID, ci.NewQty); err == nil && bq.IsPositive() {
					baseQty = bq
				}
			}
			li := pricing.LineInput{
				Qty:          ci.NewQty,
				Price:        ci.NewPrice,
				PriceWithTax: ci.NewPriceWithTax,
				TaxRate:      ci.NewTaxRate,
				DiscountRate: orig.DiscountRate,
			}
			calc, calcErr := pricing.CalcLine(li, so.TaxIncluded, so.ExchangeRate)
			if calcErr != nil {
				return calcErr
			}
			orig.Qty = ci.NewQty
			orig.BaseQty = baseQty
			orig.Price = calc.Price
			orig.TaxRate = calc.TaxRate
			orig.PriceWithTax = calc.PriceWithTax
			orig.Amount = calc.Amount
			orig.TaxAmount = calc.TaxAmount
			orig.AmountWithTax = calc.AmountWithTax
			orig.BaseAmount = calc.AmountLocal
			orig.BaseAmountWithTax = calc.AmountWithTaxLocal
			orig.ExpectedDate = ci.NewExpectedDate
			orig.Closed = ci.NewClosed
			if err := db.Save(orig).Error; err != nil {
				return err
			}
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.SalOrder,
				SrcID:     so.ID,
				SrcLineID: orig.ID,
				TgtLineID: ci.ID,
				Qty:       ci.NewQty,
				RuleCode:  "sal_so_to_change",
				TraceOnly: true,
			})
		} else {
			maxLineNo++
			baseQty := ci.NewQty
			if s.mdm != nil {
				if bq, err := s.mdm.ConvertUom(txCtx, ci.ItemID, ci.UnitID, ci.NewQty); err == nil && bq.IsPositive() {
					baseQty = bq
				}
			}
			li := pricing.LineInput{Qty: ci.NewQty, Price: ci.NewPrice, PriceWithTax: ci.NewPriceWithTax, TaxRate: ci.NewTaxRate}
			calc, calcErr := pricing.CalcLine(li, so.TaxIncluded, so.ExchangeRate)
			if calcErr != nil {
				return calcErr
			}
			newItem := model.SalOrderItem{
				ID:                pgdb.NewID(),
				OrderID:           so.ID,
				LineNo:            maxLineNo,
				ItemID:            ci.ItemID,
				UnitID:            ci.UnitID,
				Qty:               ci.NewQty,
				BaseQty:           baseQty,
				Price:             calc.Price,
				TaxRate:           calc.TaxRate,
				PriceWithTax:      calc.PriceWithTax,
				Amount:            calc.Amount,
				TaxAmount:         calc.TaxAmount,
				AmountWithTax:     calc.AmountWithTax,
				BaseAmount:        calc.AmountLocal,
				BaseAmountWithTax: calc.AmountWithTaxLocal,
				PriceSource:       "manual",
				ExpectedDate:      ci.NewExpectedDate,
				WarehouseID:       so.WarehouseID,
				Closed:            ci.NewClosed,
				Remark:            ci.Remark,
			}
			if err := db.Create(&newItem).Error; err != nil {
				return err
			}
			if err := db.Model(&model.SalOrderChangeItem{}).Where("id = ?", ci.ID).Update("order_item_id", newItem.ID).Error; err != nil {
				return err
			}
			soItems = append(soItems, newItem)
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.SalOrder,
				SrcID:     so.ID,
				SrcLineID: newItem.ID,
				TgtLineID: ci.ID,
				Qty:       ci.NewQty,
				RuleCode:  "sal_so_to_change",
				TraceOnly: true,
			})
		}
	}

	// 锁库联动：若原销售订单已锁库，按最新剩余未出库量原子重算/调整 inv.Reserve 并回写 reserved_qty
	reserved := so.Reserved
	if so.Reserved && s.inv != nil {
		if err := s.inv.ReleaseReserve(txCtx, billtype.SalOrder, so.ID, nil); err != nil {
			return err
		}
		partialAllowed := true
		if s.bill != nil {
			partialAllowed = s.bill.GetBool(txCtx, "sal.order.reserve_partial", true)
		}
		rLines := make([]invapi.ReserveLine, 0, len(soItems))
		remainBaseMap := make(map[uuid.UUID]decimal.Decimal, len(soItems))
		for _, it := range soItems {
			if it.Closed {
				continue
			}
			remainQty := it.Qty.Sub(it.ExecutedQty)
			if !remainQty.IsPositive() {
				continue
			}
			remainBase := remainQty
			if s.mdm != nil {
				if bq, err := s.mdm.ConvertUom(txCtx, it.ItemID, it.UnitID, remainQty); err == nil && bq.IsPositive() {
					remainBase = bq
				}
			}
			whID := uuid.Nil
			if it.WarehouseID != nil && *it.WarehouseID != uuid.Nil {
				whID = *it.WarehouseID
			} else if so.WarehouseID != nil && *so.WarehouseID != uuid.Nil {
				whID = *so.WarehouseID
			}
			if whID == uuid.Nil {
				continue
			}
			remainBaseMap[it.ID] = remainBase
			rLines = append(rLines, invapi.ReserveLine{
				BillLineID:  it.ID,
				WarehouseID: whID,
				LocationID:  invapi.ZeroUUID,
				ItemID:      it.ItemID,
				BatchID:     invapi.ZeroUUID,
				StockStatus: invapi.StockStatusNormal,
				PlanTrackNo: so.PlanTrackNo,
				Qty:         remainBase,
				ReserveType: invapi.ReserveTypeHard,
			})
		}
		reserved = false
		shortMap := make(map[uuid.UUID]decimal.Decimal)
		if len(rLines) > 0 {
			res, err := s.inv.Reserve(txCtx, invapi.ReserveCmd{
				BillType:       billtype.SalOrder,
				BillID:         so.ID,
				BillNo:         so.BillNo,
				PartialAllowed: partialAllowed,
				Lines:          rLines,
			})
			if err != nil {
				return err
			}
			if res != nil && len(res.ReservedIDs) > 0 {
				reserved = true
				for _, sh := range res.Shortages {
					shortMap[sh.BillLineID] = sh.ShortageQty
				}
			}
		}
		for _, it := range soItems {
			rQty := decimal.Zero
			if reqBase, ok := remainBaseMap[it.ID]; ok {
				rQty = reqBase.Sub(shortMap[it.ID])
				if rQty.IsNegative() {
					rQty = decimal.Zero
				}
			}
			if err := db.Model(&model.SalOrderItem{}).Where("id = ?", it.ID).Update("reserved_qty", rQty).Error; err != nil {
				return err
			}
		}
	}

	// 重算原销售订单主表合计与执行状态
	totalQty, totalAmt, totalTax, totalAmtTax, baseAmt, baseAmtTax := decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	activeLines := 0
	allActiveDone, anyExec := true, false
	for _, it := range soItems {
		totalQty = totalQty.Add(it.Qty)
		totalAmt = totalAmt.Add(it.Amount)
		totalTax = totalTax.Add(it.TaxAmount)
		totalAmtTax = totalAmtTax.Add(it.AmountWithTax)
		baseAmt = baseAmt.Add(it.BaseAmount)
		baseAmtTax = baseAmtTax.Add(it.BaseAmountWithTax)
		if it.ExecutedQty.IsPositive() {
			anyExec = true
		}
		if !it.Closed {
			activeLines++
			if it.ExecutedQty.LessThan(it.Qty) {
				allActiveDone = false
			}
		}
	}
	execStatus := docstate.ExecNone
	if activeLines > 0 && allActiveDone {
		execStatus = docstate.ExecDone
	} else if anyExec {
		execStatus = docstate.ExecPartial
	}

	margin := s.calcOrderEstimateMargin(txCtx, so.WarehouseID, baseAmt, soItems)
	now := time.Now()
	uid := currentUserID(txCtx)
	if err := db.Model(&model.SalOrder{}).Where("id = ?", so.ID).Updates(map[string]any{
		"total_qty":             totalQty,
		"total_amount":          money.RoundAmount(totalAmt),
		"total_tax_amount":      money.RoundAmount(totalTax),
		"total_amount_with_tax": money.RoundAmount(totalAmtTax),
		"base_amount":           money.RoundAmount(baseAmt),
		"base_amount_with_tax":  money.RoundAmount(baseAmtTax),
		"est_revenue":           margin.EstRevenue,
		"est_cost":              margin.EstCost,
		"est_profit":            margin.EstProfit,
		"est_margin_rate":       margin.EstMarginRate,
		"low_margin":            margin.LowMargin,
		"reserved":              reserved,
		"exec_status":           execStatus,
		"updated_by":            uid,
		"updated_at":            now,
		"version":               gorm.Expr("version + 1"),
	}).Error; err != nil {
		return err
	}

	if err := db.Model(&model.SalOrderChange{}).Where("id = ?", chg.ID).Updates(map[string]any{
		"new_total_qty":       totalQty,
		"new_amount_with_tax": money.RoundAmount(totalAmtTax),
	}).Error; err != nil {
		return err
	}

	if s.bill != nil && len(links) > 0 {
		if err := s.bill.Link(txCtx, billtype.SalOrderChange, chg.ID, docstate.Approved, links); err != nil {
			return err
		}
	}
	return nil
}

