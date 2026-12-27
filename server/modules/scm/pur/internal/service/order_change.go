package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/pur/model"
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
	ChangeType      string          `json:"changeType"` // modify | add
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
	SupplierID       uuid.UUID        `json:"supplierId"`
	SupplierName     string           `json:"supplierName,omitempty"`
	ChangeSeq        int              `json:"changeSeq"`
	ChangeReason     string           `json:"changeReason"`
	DocStatus        string           `json:"docStatus"`
	Status           string           `json:"status"`
	StatusLabel      string           `json:"statusLabel"`
	StatusTag        string           `json:"statusTag"`
	OldTotalQty      decimal.Decimal  `json:"oldTotalQty"`
	NewTotalQty      decimal.Decimal  `json:"newTotalQty"`
	OldAmountWithTax *decimal.Decimal `json:"oldAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewAmountWithTax *decimal.Decimal `json:"newAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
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
	OldPrice        *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPrice        *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OldPriceWithTax *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPriceWithTax *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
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
	db := pgdb.DB(ctx).Model(&model.PurOrderChange{})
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
		cond, err := docstate.FilterCond(billtype.PurOrderChange, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurOrderChange
	if err := db.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	supplierIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		supplierIDs = append(supplierIDs, r.SupplierID)
	}
	supMap := s.prefetchSuppliers(ctx, supplierIDs)

	out := make([]OrderChangeView, 0, len(rows))
	for _, r := range rows {
		supName := ""
		if p, ok := supMap[r.SupplierID]; ok {
			supName = p.Name
		}
		proj := docstate.Project(billtype.PurOrderChange, docstate.Facts{DocStatus: r.DocStatus})
		out = append(out, OrderChangeView{
			ID:               r.ID,
			BillNo:           r.BillNo,
			BillDate:         r.BillDate.Format("2006-01-02"),
			OrderID:          r.OrderID,
			OrderBillNo:      r.OrderBillNo,
			SupplierID:       r.SupplierID,
			SupplierName:     supName,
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
	var head model.PurOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, httpx.NotFound("采购订单变更单不存在")
	}
	var items []model.PurOrderChangeItem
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
	supName := ""
	if s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, head.SupplierID); err == nil && p != nil {
			supName = p.Name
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
	proj := docstate.Project(billtype.PurOrderChange, docstate.Facts{DocStatus: head.DocStatus})
	resp := &OrderChangeDetailResp{
		OrderChangeView: OrderChangeView{
			ID:               head.ID,
			BillNo:           head.BillNo,
			BillDate:         head.BillDate.Format("2006-01-02"),
			OrderID:          head.OrderID,
			OrderBillNo:      head.OrderBillNo,
			SupplierID:       head.SupplierID,
			SupplierName:     supName,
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
		return nil, httpx.BadRequest("原采购订单 ID 不能为空")
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("变更明细不能为空")
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var po model.PurOrder
		if err := db.Where("id = ?", req.OrderID).First(&po).Error; err != nil {
			return httpx.NotFound("原采购订单不存在")
		}
		if po.DocStatus != docstate.Approved || po.Closed {
			return httpx.BadRequest("仅已审核且未关闭的采购订单允许发起变更")
		}
		var origItems []model.PurOrderItem
		if err := db.Where("order_id = ?", po.ID).Order("line_no ASC").Find(&origItems).Error; err != nil {
			return err
		}
		origMap := make(map[uuid.UUID]model.PurOrderItem, len(origItems))
		for _, it := range origItems {
			origMap[it.ID] = it
		}

		var prevCount int64
		_ = db.Model(&model.PurOrderChange{}).Where("order_id = ?", po.ID).Count(&prevCount).Error

		billNo, err := s.nextCode(txCtx, billtype.PurOrderChange, "POC")
		if err != nil {
			return err
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		chg := model.PurOrderChange{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:       billNo,
			BillDate:     billDate,
			OrderID:      po.ID,
			OrderBillNo:  po.BillNo,
			SupplierID:   po.SupplierID,
			ChangeSeq:    int(prevCount) + 1,
			ChangeReason: strings.TrimSpace(req.ChangeReason),
			DocStatus:    docstate.Draft,
			OldTotalQty:  po.TotalQty,
			OldAmountTax: po.TotalAmountWithTax,
			Remark:       strings.TrimSpace(req.Remark),
			Version:      1,
		}

		chgItems := make([]model.PurOrderChangeItem, 0, len(req.Items))
		// 用于预览变更后的总数量与含税总额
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
					ct = "modify"
				} else {
					ct = "add"
				}
			}
			if ct != "add" && ct != "modify" && ct != "cancel" {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行不支持的变更类型: %s（仅支持 add/modify/cancel）", i+1, ct))
			}
			if ct != "cancel" && !ln.NewQty.IsPositive() {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行变更后数量必须大于 0", i+1))
			}
			ci := model.PurOrderChangeItem{
				ID:              pgdb.NewID(),
				ChangeID:        chg.ID,
				LineNo:          i + 1,
				ChangeType:      ct,
				NewQty:          ln.NewQty,
				NewTaxRate:      ln.NewTaxRate,
				NewExpectedDate: ln.NewExpectedDate,
				NewClosed:       ln.NewClosed || ct == "cancel",
				Remark:          strings.TrimSpace(ln.Remark),
			}
			if ct == "cancel" {
				if ln.OrderItemID == nil || *ln.OrderItemID == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行取消行必须指定原订单行 ID", i+1))
				}
				orig, ok := origMap[*ln.OrderItemID]
				if !ok {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行原订单明细不存在", i+1))
				}
				if orig.LinkedQty.IsPositive() || orig.ExecutedQty.IsPositive() {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行已存在下游收货/关联单据（已关联 %s，已入库 %s），不允许选择取消", i+1, orig.LinkedQty.String(), orig.ExecutedQty.String()))
				}
				if orig.Closed {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行已终止，无需重复取消", i+1))
				}
				ci.OrderItemID = ln.OrderItemID
				ci.ItemID = orig.ItemID
				ci.UnitID = orig.UnitID
				ci.OldQty = orig.Qty
				ci.NewQty = decimal.Zero
				ci.ExecutedQty = orig.ExecutedQty
				ci.OldPrice = orig.Price
				ci.NewPrice = orig.Price
				ci.OldPriceWithTax = orig.PriceWithTax
				ci.NewPriceWithTax = orig.PriceWithTax
				ci.OldTaxRate = orig.TaxRate
				ci.NewTaxRate = orig.TaxRate
				ci.OldExpectedDate = orig.ExpectedDate
				ci.NewExpectedDate = orig.ExpectedDate
				ci.OldClosed = orig.Closed
				ci.NewClosed = true
				simQtyMap[orig.ID] = decimal.Zero
				simAmtMap[orig.ID] = decimal.Zero
			} else if ct == "modify" {
				if ln.OrderItemID == nil || *ln.OrderItemID == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行修改行必须指定原订单行 ID", i+1))
				}
				orig, ok := origMap[*ln.OrderItemID]
				if !ok {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行原订单明细不存在", i+1))
				}
				minQty := orig.ExecutedQty
				if orig.LinkedQty.GreaterThan(minQty) {
					minQty = orig.LinkedQty
				}
				if ln.NewQty.LessThan(minQty) {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行变更后数量 (%s) 不能小于已执行/已关联数量 (%s)", i+1, ln.NewQty.String(), minQty.String()))
				}
				taxRate := ln.NewTaxRate
				if taxRate.IsZero() && orig.TaxRate.IsPositive() {
					taxRate = orig.TaxRate
				}
				li := pricing.LineInput{Qty: ln.NewQty, TaxRate: taxRate, DiscountRate: orig.DiscountRate}
				if po.TaxIncluded {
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
				calc, calcErr := pricing.CalcLine(li, po.TaxIncluded, po.ExchangeRate)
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
				// 未发生任何实质字段变化的行跳过不写入变更明细，避免未改动行被误标为「变更」
				sameDate := (orig.ExpectedDate == nil && ci.NewExpectedDate == nil) ||
					(orig.ExpectedDate != nil && ci.NewExpectedDate != nil && orig.ExpectedDate.Truncate(24*time.Hour).Equal(ci.NewExpectedDate.Truncate(24*time.Hour)))
				if ci.NewQty.Equal(orig.Qty) &&
					ci.NewPrice.Equal(orig.Price) &&
					ci.NewPriceWithTax.Equal(orig.PriceWithTax) &&
					ci.NewTaxRate.Equal(orig.TaxRate) &&
					ci.NewClosed == orig.Closed &&
					sameDate {
					continue
				}
			} else {
				if ln.ItemID == uuid.Nil || ln.UnitID == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行新增行必须指定物料与单位", i+1))
				}
				li := pricing.LineInput{Qty: ln.NewQty, TaxRate: ln.NewTaxRate, Price: ln.NewPrice, PriceWithTax: ln.NewPriceWithTax}
				calc, calcErr := pricing.CalcLine(li, po.TaxIncluded, po.ExchangeRate)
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
		if len(chgItems) == 0 {
			return httpx.BadRequest("请至少修改一项明细内容后再提交变更单")
		}
		for idx := range chgItems {
			chgItems[idx].LineNo = idx + 1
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
	var chg model.PurOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&chg).Error; err != nil {
		return httpx.NotFound("采购订单变更单不存在")
	}
	if !docstate.CanEdit(chg.DocStatus) {
		return httpx.BadRequest("仅草稿或驳回状态的变更单允许删除")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurOrderChange, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("change_id = ?", id).Delete(&model.PurOrderChangeItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&chg).Error
	})
}

// SubmitOrderChange 提交采购订单变更单审批：命中启用审批流则进入 pending，否则同事务直审。
func (s *Service) SubmitOrderChange(ctx context.Context, id uuid.UUID, comment string) (*OrderChangeDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.PurOrderChange,
		BillID:   id,
		Comment:  comment,
	}); err != nil {
		return nil, err
	}
	return s.GetOrderChange(ctx, id)
}

// onOrderChangeApprove 变更单审核生效的同事务业务效果：原子应用变更至原采购订单行、
// 反写上游采购申请单行明细与主表合计，并写入/保留上下游追溯关系。
// 变更单审核后不支持反审核（无 OnUnaudit），需要恢复时由用户新增一张反向变更单。
func (s *Service) onOrderChangeApprove(txCtx context.Context, id uuid.UUID) error {
	return s.inTx(txCtx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var chg model.PurOrderChange
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&chg).Error; err != nil {
			return httpx.NotFound("采购订单变更单不存在")
		}
		var chgItems []model.PurOrderChangeItem
		if err := db.Where("change_id = ?", id).Order("line_no ASC").Find(&chgItems).Error; err != nil {
			return err
		}

		var po model.PurOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", chg.OrderID).First(&po).Error; err != nil {
			return httpx.NotFound("原采购订单不存在")
		}
		if po.DocStatus != docstate.Approved || po.Closed {
			return httpx.BadRequest("原采购订单已关闭或未审核，无法应用变更")
		}
		var poItems []model.PurOrderItem
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", po.ID).Order("line_no ASC").Find(&poItems).Error; err != nil {
			return err
		}
		poItemMap := make(map[uuid.UUID]*model.PurOrderItem, len(poItems))
		maxLineNo := 0
		for i := range poItems {
			poItemMap[poItems[i].ID] = &poItems[i]
			if poItems[i].LineNo > maxLineNo {
				maxLineNo = poItems[i].LineNo
			}
		}

		links := make([]billapi.LinkInput, 0, len(chgItems))
		// 上游采购申请行数量增量（变更后反写申请单明细，保持申请单与订单一致）
		prAdjust := make(map[uuid.UUID]*prLineAdjust)
		for _, ci := range chgItems {
			switch ci.ChangeType {
			case "cancel":
				if ci.OrderItemID == nil {
					return httpx.BadRequest("取消行缺少原采购订单行 ID")
				}
				orig, ok := poItemMap[*ci.OrderItemID]
				if !ok {
					return httpx.BadRequest("原采购订单行不存在")
				}
				if orig.LinkedQty.IsPositive() || orig.ExecutedQty.IsPositive() {
					return httpx.BadRequest(fmt.Sprintf("变更行 %d 已存在下游单据（已关联 %s，已入库 %s），不允许取消", ci.LineNo, orig.LinkedQty.String(), orig.ExecutedQty.String()))
				}
				if orig.Closed {
					return httpx.BadRequest(fmt.Sprintf("变更行 %d 已终止，无需重复取消", ci.LineNo))
				}
				orig.Closed = true
				if err := db.Save(orig).Error; err != nil {
					return err
				}
				if orig.SrcType == billtype.PurRequisition && orig.SrcLineID != nil {
					addPRLineDelta(prAdjust, *orig.SrcLineID, orig.Qty.Neg(), false)
				}
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.PurOrder,
					SrcID:     po.ID,
					SrcLineID: orig.ID,
					TgtLineID: ci.ID,
					Qty:       orig.Qty,
					RuleCode:  "pur_po_to_change",
					TraceOnly: true,
				})
			case "modify":
				if ci.OrderItemID == nil {
					return httpx.BadRequest("修改行缺少原采购订单行 ID")
				}
				orig, ok := poItemMap[*ci.OrderItemID]
				if !ok {
					return httpx.BadRequest("原采购订单行不存在")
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
				calc, calcErr := pricing.CalcLine(li, po.TaxIncluded, po.ExchangeRate)
				if calcErr != nil {
					return calcErr
				}
				// 申请单需求按“有效数量”（终止行为 0）取增量：新增/减量/终止/终止后恢复均可对称反写
				oldEff, newEff := orig.Qty, ci.NewQty
				if orig.Closed {
					oldEff = decimal.Zero
				}
				if ci.NewClosed {
					newEff = decimal.Zero
				}
				reopen := orig.Closed && !ci.NewClosed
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
				if orig.SrcType == billtype.PurRequisition && orig.SrcLineID != nil {
					addPRLineDelta(prAdjust, *orig.SrcLineID, newEff.Sub(oldEff), reopen)
				}
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.PurOrder,
					SrcID:     po.ID,
					SrcLineID: orig.ID,
					TgtLineID: ci.ID,
					Qty:       ci.NewQty,
					RuleCode:  "pur_po_to_change",
					TraceOnly: true,
				})
			default: // "add"
				maxLineNo++
				baseQty := ci.NewQty
				if s.mdm != nil {
					if bq, err := s.mdm.ConvertUom(txCtx, ci.ItemID, ci.UnitID, ci.NewQty); err == nil && bq.IsPositive() {
						baseQty = bq
					}
				}
				li := pricing.LineInput{Qty: ci.NewQty, Price: ci.NewPrice, PriceWithTax: ci.NewPriceWithTax, TaxRate: ci.NewTaxRate}
				calc, calcErr := pricing.CalcLine(li, po.TaxIncluded, po.ExchangeRate)
				if calcErr != nil {
					return calcErr
				}
				addWhID := po.WarehouseID
				if (addWhID == nil || *addWhID == uuid.Nil) && s.mdm != nil {
					if itemsMap, err := s.mdm.GetItems(txCtx, []uuid.UUID{ci.ItemID}); err == nil {
						if info, ok := itemsMap[ci.ItemID]; ok && info.DefaultWhID != nil && *info.DefaultWhID != uuid.Nil {
							addWhID = info.DefaultWhID
						}
					}
				}
				newItem := model.PurOrderItem{
					ID:                pgdb.NewID(),
					OrderID:           po.ID,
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
					WarehouseID:       addWhID,
					Closed:            ci.NewClosed,
					Remark:            ci.Remark,
				}
				if err := db.Create(&newItem).Error; err != nil {
					return err
				}
				if err := db.Model(&model.PurOrderChangeItem{}).Where("id = ?", ci.ID).Update("order_item_id", newItem.ID).Error; err != nil {
					return err
				}
				poItems = append(poItems, newItem)
				links = append(links, billapi.LinkInput{
					SrcType:   billtype.PurOrder,
					SrcID:     po.ID,
					SrcLineID: newItem.ID,
					TgtLineID: ci.ID,
					Qty:       ci.NewQty,
					RuleCode:  "pur_po_to_change",
					TraceOnly: true,
				})
			}
		}

		// 反写上游采购申请单行明细（数量/预计金额/关闭），保证申请单与变更后的订单行一致
		if err := s.applyPRLineAdjust(txCtx, prAdjust); err != nil {
			return err
		}

		// 重算原采购订单主表合计与执行状态（已取消且未执行的行不计入有效订单总量与金额）
		totalQty, totalAmt, totalTax, totalAmtTax, baseAmt, baseAmtTax := decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
		activeLines := 0
		allActiveDone, anyExec := true, false
		for _, it := range poItems {
			if it.ExecutedQty.IsPositive() {
				anyExec = true
			}
			if it.Closed && it.ExecutedQty.IsZero() {
				continue
			}
			totalQty = totalQty.Add(it.Qty)
			totalAmt = totalAmt.Add(it.Amount)
			totalTax = totalTax.Add(it.TaxAmount)
			totalAmtTax = totalAmtTax.Add(it.AmountWithTax)
			baseAmt = baseAmt.Add(it.BaseAmount)
			baseAmtTax = baseAmtTax.Add(it.BaseAmountWithTax)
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

		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&model.PurOrder{}).Where("id = ?", po.ID).Updates(map[string]any{
			"total_qty":             totalQty,
			"total_amount":          money.RoundAmount(totalAmt),
			"total_tax_amount":      money.RoundAmount(totalTax),
			"total_amount_with_tax": money.RoundAmount(totalAmtTax),
			"base_amount":           money.RoundAmount(baseAmt),
			"base_amount_with_tax":  money.RoundAmount(baseAmtTax),
			"exec_status":           execStatus,
			"updated_by":            uid,
			"updated_at":            now,
			"version":               gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 重建上游单据 bill_link：采购申请行按新数量计入关联量并受超额容差校验（关闭行转为仅追溯）；
		// 供应商报价来源行保留仅追溯关系，避免变更后丢失询比价链路。
		if s.bill != nil {
			orderLinks := buildOrderBillLinks(poItems, true)
			if len(orderLinks) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurOrder, po.ID, po.DocStatus, orderLinks); err != nil {
					return err
				}
			}
		}

		if err := db.Model(&model.PurOrderChange{}).Where("id = ?", chg.ID).Updates(map[string]any{
			"new_total_qty":       totalQty,
			"new_amount_with_tax": money.RoundAmount(totalAmtTax),
			"updated_by":          uid,
			"updated_at":          now,
		}).Error; err != nil {
			return err
		}

		if s.bill != nil && len(links) > 0 {
			if err := s.bill.Link(txCtx, billtype.PurOrderChange, chg.ID, docstate.Approved, links); err != nil {
				return err
			}
		}
		return nil
	})
}

// prLineAdjust 变更单对上游采购申请行的数量增量（审核生效时用于反写申请单明细）。
type prLineAdjust struct {
	Delta decimal.Decimal
	// Reopen 订单行由“业务终止”恢复为正常时，需同步重新打开申请行
	Reopen bool
}

// addPRLineDelta 累加某采购申请行的数量增量与恢复标记。
func addPRLineDelta(adjusts map[uuid.UUID]*prLineAdjust, lineID uuid.UUID, delta decimal.Decimal, reopen bool) {
	if lineID == uuid.Nil || (delta.IsZero() && !reopen) {
		return
	}
	a, ok := adjusts[lineID]
	if !ok {
		a = &prLineAdjust{}
		adjusts[lineID] = a
	}
	a.Delta = a.Delta.Add(delta)
	a.Reopen = a.Reopen || reopen
}

// calcAdjustedPRLineQty 计算订单变更反写采购申请行后的新需求量与预期已执行量。
// 注意：applyPRLineAdjust 在重建 PO->PR 的 bill_link 之前执行（否则增量变更会被 bill_link 超额校验拦截），
// 此时 ln.ExecutedQty 仍包含本张已审核 PO 的旧有效数量，因此需先叠加 adj.Delta 得到重建后的预期已执行量。
func calcAdjustedPRLineQty(origQty, origExecuted, delta decimal.Decimal) (newQty, expectedExecuted decimal.Decimal, ok bool) {
	newQty = origQty.Add(delta)
	if newQty.IsNegative() {
		newQty = decimal.Zero
	}
	expectedExecuted = origExecuted.Add(delta)
	if expectedExecuted.IsNegative() {
		expectedExecuted = decimal.Zero
	}
	return newQty, expectedExecuted, !newQty.LessThan(expectedExecuted)
}

// applyPRLineAdjust 将变更数量增量反写至上游采购申请单行（数量 / 预计金额 / 关闭状态）并重算申请单主表合计，
// 保证采购申请单明细与变更后的采购订单行保持一致；数量归零的申请行自动关闭，避免重复采购。
func (s *Service) applyPRLineAdjust(txCtx context.Context, adjusts map[uuid.UUID]*prLineAdjust) error {
	lineIDs := make([]uuid.UUID, 0, len(adjusts))
	for id, a := range adjusts {
		if !a.Delta.IsZero() || a.Reopen {
			lineIDs = append(lineIDs, id)
		}
	}
	if len(lineIDs) == 0 {
		return nil
	}
	sort.Slice(lineIDs, func(i, j int) bool { return lineIDs[i].String() < lineIDs[j].String() })

	db := pgdb.DB(txCtx)
	var lines []model.PurRequisitionItem
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", lineIDs).
		Order("id ASC").
		Find(&lines).Error; err != nil {
		return err
	}

	affectedPRs := make(map[uuid.UUID]struct{}, len(lines))
	for _, ln := range lines {
		adj := adjusts[ln.ID]
		newQty, expectedExecuted, ok := calcAdjustedPRLineQty(ln.Qty, ln.ExecutedQty, adj.Delta)
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("采购申请第 %d 行变更后数量 (%s) 小于已执行数量 (%s)，请先处理关联采购订单",
				ln.LineNo, newQty.String(), expectedExecuted.String()))
		}
		closed := ln.Closed
		if !newQty.IsPositive() {
			closed = true
		} else if adj.Reopen {
			closed = false
		}
		if err := db.Model(&model.PurRequisitionItem{}).Where("id = ?", ln.ID).Updates(map[string]any{
			"qty":                 newQty,
			"est_amount":          money.RoundAmount(newQty.Mul(ln.EstPrice)),
			"est_amount_with_tax": money.RoundAmount(newQty.Mul(ln.EstPriceWithTax)),
			"closed":              closed,
		}).Error; err != nil {
			return err
		}
		affectedPRs[ln.RequisitionID] = struct{}{}
	}

	now := time.Now()
	uid := currentUserID(txCtx)
	for prID := range affectedPRs {
		var all []model.PurRequisitionItem
		if err := db.Where("requisition_id = ?", prID).Find(&all).Error; err != nil {
			return err
		}
		totalQty, estAmt, estAmtTax := decimal.Zero, decimal.Zero, decimal.Zero
		for _, l := range all {
			totalQty = totalQty.Add(l.Qty)
			estAmt = estAmt.Add(l.EstAmount)
			estAmtTax = estAmtTax.Add(l.EstAmountWithTax)
		}
		if err := db.Model(&model.PurRequisition{}).Where("id = ?", prID).Updates(map[string]any{
			"total_qty":           totalQty,
			"est_amount":          money.RoundAmount(estAmt),
			"est_amount_with_tax": money.RoundAmount(estAmtTax),
			"updated_by":          uid,
			"updated_at":          now,
			"version":             gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
	}
	return nil
}
