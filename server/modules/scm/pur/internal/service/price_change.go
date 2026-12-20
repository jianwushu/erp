package service

import (
	"context"
	"fmt"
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

type PriceChangeQuery struct {
	PriceListID     *uuid.UUID
	PriceListBillNo string
	Scope           string
	DocStatus       string
	Status          string
	Page            int
	PageSize        int
}

type PriceChangeItemReq struct {
	ChangeType      string          `json:"changeType"` // modify | add | cancel
	PriceListItemID *uuid.UUID      `json:"priceListItemId"`
	ItemID          uuid.UUID       `json:"itemId"`
	UnitID          uuid.UUID       `json:"unitId"`
	MinQty          decimal.Decimal `json:"minQty"`
	NewPrice        decimal.Decimal `json:"newPrice"`
	NewPriceWithTax decimal.Decimal `json:"newPriceWithTax"`
	NewTaxRate      decimal.Decimal `json:"newTaxRate"`
	NewLeadTimeDays int             `json:"newLeadTimeDays"`
	Remark          string          `json:"remark"`
}

type SavePriceChangeReq struct {
	PriceListID  uuid.UUID            `json:"priceListId"`
	BillDate     *time.Time           `json:"billDate"`
	ChangeReason string               `json:"changeReason"`
	Remark       string               `json:"remark"`
	Items        []PriceChangeItemReq `json:"items"`
}

type PriceChangeView struct {
	ID              uuid.UUID  `json:"id"`
	BillNo          string     `json:"billNo"`
	BillDate        string     `json:"billDate"`
	PriceListID     uuid.UUID  `json:"priceListId"`
	PriceListBillNo string     `json:"priceListBillNo"`
	PriceListName   string     `json:"priceListName,omitempty"`
	Scope           string     `json:"scope"`
	SupplierID      *uuid.UUID `json:"supplierId,omitempty"`
	SupplierName    string     `json:"supplierName,omitempty"`
	PriceType       string     `json:"priceType"`
	CurrencyCode    string     `json:"currencyCode"`
	TaxIncluded     bool       `json:"taxIncluded"`
	ChangeSeq       int        `json:"changeSeq"`
	ChangeReason    string     `json:"changeReason"`
	DocStatus       string     `json:"docStatus"`
	Status          string     `json:"status"`
	StatusLabel     string     `json:"statusLabel"`
	StatusTag       string     `json:"statusTag"`
	ItemCount       int        `json:"itemCount,omitempty"`
	Remark          string     `json:"remark"`
	ApprovedAt      *time.Time `json:"approvedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type PriceChangeItemView struct {
	ID              uuid.UUID        `json:"id"`
	LineNo          int              `json:"lineNo"`
	ChangeType      string           `json:"changeType"`
	PriceListItemID *uuid.UUID       `json:"priceListItemId,omitempty"`
	ItemID          uuid.UUID        `json:"itemId"`
	ItemCode        string           `json:"itemCode,omitempty"`
	ItemName        string           `json:"itemName,omitempty"`
	Spec            string           `json:"spec,omitempty"`
	UnitID          uuid.UUID        `json:"unitId"`
	UnitName        string           `json:"unitName,omitempty"`
	MinQty          decimal.Decimal  `json:"minQty"`
	OldPrice        *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPrice        *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OldTaxRate      decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate      decimal.Decimal  `json:"newTaxRate"`
	OldPriceWithTax *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPriceWithTax *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OldLeadTimeDays int              `json:"oldLeadTimeDays"`
	NewLeadTimeDays int              `json:"newLeadTimeDays"`
	OldClosed       bool             `json:"oldClosed"`
	NewClosed       bool             `json:"newClosed"`
	Remark          string           `json:"remark"`
}

type PriceChangeDetailResp struct {
	PriceChangeView
	auditmeta.Names
	UpdatedAt time.Time             `json:"updatedAt"`
	Items     []PriceChangeItemView `json:"items"`
}

func (s *Service) ListPriceChanges(ctx context.Context, q PriceChangeQuery) ([]PriceChangeView, int64, error) {
	page, size := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurPriceChange{})
	if q.PriceListID != nil && *q.PriceListID != uuid.Nil {
		db = db.Where("price_list_id = ?", *q.PriceListID)
	}
	if kw := strings.TrimSpace(q.PriceListBillNo); kw != "" {
		db = db.Where("price_list_bill_no ILIKE ? OR bill_no ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if sc := strings.TrimSpace(q.Scope); sc != "" {
		db = db.Where("scope = ?", sc)
	}
	if st := strings.TrimSpace(q.DocStatus); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurPriceChange, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurPriceChange
	if err := db.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	chgIDs := make([]uuid.UUID, 0, len(rows))
	plIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		chgIDs = append(chgIDs, r.ID)
		plIDs = append(plIDs, r.PriceListID)
	}
	itemCounts := make(map[uuid.UUID]int, len(chgIDs))
	if len(chgIDs) > 0 {
		var cntRows []struct {
			ChangeID uuid.UUID `gorm:"column:change_id"`
			Cnt      int       `gorm:"column:cnt"`
		}
		if err := pgdb.DB(ctx).Model(&model.PurPriceChangeItem{}).
			Select("change_id, COUNT(*) AS cnt").
			Where("change_id IN ?", chgIDs).
			Group("change_id").
			Scan(&cntRows).Error; err == nil {
			for _, c := range cntRows {
				itemCounts[c.ChangeID] = c.Cnt
			}
		}
	}
	plNameMap := make(map[uuid.UUID]string, len(plIDs))
	if len(plIDs) > 0 {
		var pls []struct {
			ID   uuid.UUID `gorm:"column:id"`
			Name string    `gorm:"column:name"`
		}
		if err := pgdb.DB(ctx).Model(&model.PurPriceList{}).Select("id, name").Where("id IN ?", plIDs).Scan(&pls).Error; err == nil {
			for _, p := range pls {
				plNameMap[p.ID] = p.Name
			}
		}
	}

	supplierIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			supplierIDs = append(supplierIDs, *r.SupplierID)
		}
	}
	supMap := s.prefetchSuppliers(ctx, supplierIDs)

	out := make([]PriceChangeView, 0, len(rows))
	for _, r := range rows {
		supName := ""
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			if p, ok := supMap[*r.SupplierID]; ok {
				supName = p.Name
			}
		}
		proj := docstate.Project(billtype.PurPriceChange, docstate.Facts{DocStatus: r.DocStatus})
		out = append(out, PriceChangeView{
			ID:              r.ID,
			BillNo:          r.BillNo,
			BillDate:        r.BillDate.Format("2006-01-02"),
			PriceListID:     r.PriceListID,
			PriceListBillNo: r.PriceListBillNo,
			PriceListName:   plNameMap[r.PriceListID],
			Scope:           r.Scope,
			SupplierID:      r.SupplierID,
			SupplierName:    supName,
			PriceType:       r.PriceType,
			CurrencyCode:    r.CurrencyCode,
			TaxIncluded:     r.TaxIncluded,
			ChangeSeq:       r.ChangeSeq,
			ChangeReason:    r.ChangeReason,
			DocStatus:       r.DocStatus,
			Status:          string(proj.Status),
			StatusLabel:     proj.Label,
			StatusTag:       proj.Tag,
			ItemCount:       itemCounts[r.ID],
			Remark:          r.Remark,
			ApprovedAt:      r.ApprovedAt,
			CreatedAt:       r.CreatedAt,
		})
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetPriceChange(ctx context.Context, id uuid.UUID) (*PriceChangeDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurPriceChange
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, httpx.NotFound("价目变更单不存在")
	}
	var items []model.PurPriceChangeItem
	if err := db.Where("change_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	var pl model.PurPriceList
	_ = db.Select("id, name").Where("id = ?", head.PriceListID).First(&pl).Error

	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	supName := ""
	if head.SupplierID != nil && *head.SupplierID != uuid.Nil && s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, *head.SupplierID); err == nil && p != nil {
			supName = p.Name
		}
	}

	itemViews := make([]PriceChangeItemView, 0, len(items))
	for _, it := range items {
		info := itemMap[it.ItemID]
		itemViews = append(itemViews, PriceChangeItemView{
			ID:              it.ID,
			LineNo:          it.LineNo,
			ChangeType:      it.ChangeType,
			PriceListItemID: it.PriceListItemID,
			ItemID:          it.ItemID,
			ItemCode:        info.ItemCode,
			ItemName:        info.ItemName,
			Spec:            info.Spec,
			UnitID:          it.UnitID,
			UnitName:        info.BaseUnitName,
			MinQty:          it.MinQty,
			OldPrice:        decPtr(it.OldPrice),
			NewPrice:        decPtr(it.NewPrice),
			OldTaxRate:      it.OldTaxRate,
			NewTaxRate:      it.NewTaxRate,
			OldPriceWithTax: decPtr(it.OldPriceWithTax),
			NewPriceWithTax: decPtr(it.NewPriceWithTax),
			OldLeadTimeDays: it.OldLeadTimeDays,
			NewLeadTimeDays: it.NewLeadTimeDays,
			OldClosed:       it.OldClosed,
			NewClosed:       it.NewClosed,
			Remark:          it.Remark,
		})
	}
	proj := docstate.Project(billtype.PurPriceChange, docstate.Facts{DocStatus: head.DocStatus})
	resp := &PriceChangeDetailResp{
		PriceChangeView: PriceChangeView{
			ID:              head.ID,
			BillNo:          head.BillNo,
			BillDate:        head.BillDate.Format("2006-01-02"),
			PriceListID:     head.PriceListID,
			PriceListBillNo: head.PriceListBillNo,
			PriceListName:   pl.Name,
			Scope:           head.Scope,
			SupplierID:      head.SupplierID,
			SupplierName:    supName,
			PriceType:       head.PriceType,
			CurrencyCode:    head.CurrencyCode,
			TaxIncluded:     head.TaxIncluded,
			ChangeSeq:       head.ChangeSeq,
			ChangeReason:    head.ChangeReason,
			DocStatus:       head.DocStatus,
			Status:          string(proj.Status),
			StatusLabel:     proj.Label,
			StatusTag:       proj.Tag,
			ItemCount:       len(itemViews),
			Remark:          head.Remark,
			ApprovedAt:      head.ApprovedAt,
			CreatedAt:       head.CreatedAt,
		},
		Names:     auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt: head.UpdatedAt,
		Items:     itemViews,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildPriceChangeItems(
	ctx context.Context,
	changeID uuid.UUID,
	pl model.PurPriceList,
	origItems []model.PurPriceListItem,
	reqs []PriceChangeItemReq,
) ([]model.PurPriceChangeItem, error) {
	origMap := make(map[uuid.UUID]model.PurPriceListItem, len(origItems))
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, oi := range origItems {
		origMap[oi.ID] = oi
	}
	for _, r := range reqs {
		if r.ItemID != uuid.Nil {
			itemIDs = append(itemIDs, r.ItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, err
		}
		itemMap = m
	}

	seenOrig := make(map[uuid.UUID]struct{}, len(reqs))
	out := make([]model.PurPriceChangeItem, 0, len(reqs))
	for i, ln := range reqs {
		ct := strings.TrimSpace(ln.ChangeType)
		if ct == "" {
			if ln.PriceListItemID != nil && *ln.PriceListItemID != uuid.Nil {
				ct = "modify"
			} else {
				ct = "add"
			}
		}
		if ct != "add" && ct != "modify" && ct != "cancel" {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行不支持的变更类型: %s（仅支持 add/modify/cancel）", i+1, ct))
		}

		ci := model.PurPriceChangeItem{
			ID:         pgdb.NewID(),
			ChangeID:   changeID,
			LineNo:     i + 1,
			ChangeType: ct,
			Remark:     strings.TrimSpace(ln.Remark),
		}

		if ct == "modify" || ct == "cancel" {
			if ln.PriceListItemID == nil || *ln.PriceListItemID == uuid.Nil {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行必须指定原价目表明细行", i+1))
			}
			if _, dup := seenOrig[*ln.PriceListItemID]; dup {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行引用了重复的原价目表明细行", i+1))
			}
			seenOrig[*ln.PriceListItemID] = struct{}{}

			orig, ok := origMap[*ln.PriceListItemID]
			if !ok {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行原价目表明细行不存在", i+1))
			}
			if orig.Closed {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行原价目表明细已停用，不允许再变更", i+1))
			}
			ci.PriceListItemID = ln.PriceListItemID
			ci.ItemID = orig.ItemID
			ci.UnitID = orig.UnitID
			ci.MinQty = orig.MinQty
			ci.OldPrice = orig.Price
			ci.OldTaxRate = orig.TaxRate
			ci.OldPriceWithTax = orig.PriceWithTax
			ci.OldLeadTimeDays = orig.LeadTimeDays
			ci.OldClosed = orig.Closed

			if ct == "cancel" {
				ci.NewPrice = orig.Price
				ci.NewTaxRate = orig.TaxRate
				ci.NewPriceWithTax = orig.PriceWithTax
				ci.NewLeadTimeDays = orig.LeadTimeDays
				ci.NewClosed = true
			} else {
				minQty := ln.MinQty
				if minQty.IsNegative() {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行起订量不能为负数", i+1))
				}
				if minQty.IsZero() && orig.MinQty.IsPositive() {
					minQty = orig.MinQty
				}
				taxRate := ln.NewTaxRate
				if taxRate.IsZero() && orig.TaxRate.IsPositive() {
					taxRate = orig.TaxRate
				}
				li := pricing.LineInput{Qty: money.One, TaxRate: taxRate}
				if pl.TaxIncluded {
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
				calc, err := pricing.CalcLine(li, pl.TaxIncluded, money.One)
				if err != nil {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行价税计算失败: %s", i+1, err.Error()))
				}
				leadDays := ln.NewLeadTimeDays
				if leadDays < 0 {
					leadDays = 0
				}
				ci.MinQty = minQty
				ci.NewPrice = calc.Price
				ci.NewTaxRate = calc.TaxRate
				ci.NewPriceWithTax = calc.PriceWithTax
				ci.NewLeadTimeDays = leadDays
				ci.NewClosed = false
			}
		} else {
			if ln.ItemID == uuid.Nil {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行新增行必须指定物料", i+1))
			}
			if ln.MinQty.IsNegative() {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行起订量不能为负数", i+1))
			}
			unitID := ln.UnitID
			if unitID == uuid.Nil {
				if info, ok := itemMap[ln.ItemID]; ok {
					unitID = info.BaseUnitID
				}
			}
			if unitID == uuid.Nil {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行新增行缺少计量单位", i+1))
			}
			calc, err := pricing.CalcLine(pricing.LineInput{
				Qty:          money.One,
				Price:        ln.NewPrice,
				PriceWithTax: ln.NewPriceWithTax,
				TaxRate:      ln.NewTaxRate,
			}, pl.TaxIncluded, money.One)
			if err != nil {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行价税计算失败: %s", i+1, err.Error()))
			}
			leadDays := ln.NewLeadTimeDays
			if leadDays < 0 {
				leadDays = 0
			}
			ci.ItemID = ln.ItemID
			ci.UnitID = unitID
			ci.MinQty = ln.MinQty
			ci.NewPrice = calc.Price
			ci.NewTaxRate = calc.TaxRate
			ci.NewPriceWithTax = calc.PriceWithTax
			ci.NewLeadTimeDays = leadDays
		}
		out = append(out, ci)
	}
	return out, nil
}

func (s *Service) validateActivePriceListForChange(ctx context.Context, priceListID uuid.UUID) (model.PurPriceList, []model.PurPriceListItem, error) {
	if priceListID == uuid.Nil {
		return model.PurPriceList{}, nil, httpx.BadRequest("原采购价目表 ID 不能为空")
	}
	db := pgdb.DB(ctx)
	var pl model.PurPriceList
	if err := db.Where("id = ?", priceListID).First(&pl).Error; err != nil {
		return model.PurPriceList{}, nil, httpx.NotFound("原采购价目表不存在")
	}
	if pl.DocStatus != docstate.Approved || pl.Closed {
		return model.PurPriceList{}, nil, httpx.BadRequest("仅已审核且未截止的采购价目表允许发起价目变更")
	}
	var origItems []model.PurPriceListItem
	if err := db.Where("price_list_id = ?", pl.ID).Order("line_no ASC").Find(&origItems).Error; err != nil {
		return model.PurPriceList{}, nil, err
	}
	return pl, origItems, nil
}

func (s *Service) CreatePriceChange(ctx context.Context, req SavePriceChangeReq) (*PriceChangeDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("变更明细不能为空")
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		pl, origItems, err := s.validateActivePriceListForChange(txCtx, req.PriceListID)
		if err != nil {
			return err
		}
		var prevCount int64
		_ = db.Model(&model.PurPriceChange{}).Where("price_list_id = ?", pl.ID).Count(&prevCount).Error

		billNo, err := s.nextCode(txCtx, billtype.PurPriceChange, "PPC")
		if err != nil {
			return err
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		chg := model.PurPriceChange{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:          billNo,
			BillDate:        billDate,
			PriceListID:     pl.ID,
			PriceListBillNo: pl.BillNo,
			Scope:           pl.Scope,
			SupplierID:      pl.SupplierID,
			PriceType:       pl.PriceType,
			CurrencyCode:    pl.CurrencyCode,
			TaxIncluded:     pl.TaxIncluded,
			ChangeSeq:       int(prevCount) + 1,
			ChangeReason:    strings.TrimSpace(req.ChangeReason),
			DocStatus:       docstate.Draft,
			Remark:          strings.TrimSpace(req.Remark),
			Version:         1,
		}
		chgItems, err := s.buildPriceChangeItems(txCtx, chg.ID, pl, origItems, req.Items)
		if err != nil {
			return err
		}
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
	return s.GetPriceChange(ctx, createdID)
}

func (s *Service) UpdatePriceChange(ctx context.Context, id uuid.UUID, req SavePriceChangeReq) (*PriceChangeDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("变更明细不能为空")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var chg model.PurPriceChange
		if err := db.Where("id = ?", id).First(&chg).Error; err != nil {
			return httpx.NotFound("价目变更单不存在")
		}
		if !docstate.CanEdit(chg.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		plID := req.PriceListID
		if plID == uuid.Nil {
			plID = chg.PriceListID
		}
		pl, origItems, err := s.validateActivePriceListForChange(txCtx, plID)
		if err != nil {
			return err
		}
		chgItems, err := s.buildPriceChangeItems(txCtx, chg.ID, pl, origItems, req.Items)
		if err != nil {
			return err
		}
		billDate := chg.BillDate
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		uid := currentUserID(txCtx)
		if err := db.Model(&chg).Updates(map[string]any{
			"bill_date":          billDate,
			"price_list_id":      pl.ID,
			"price_list_bill_no": pl.BillNo,
			"scope":              pl.Scope,
			"supplier_id":        pl.SupplierID,
			"price_type":         pl.PriceType,
			"currency_code":      pl.CurrencyCode,
			"tax_included":       pl.TaxIncluded,
			"change_reason":      strings.TrimSpace(req.ChangeReason),
			"remark":             strings.TrimSpace(req.Remark),
			"updated_by":         uid,
			"updated_at":         time.Now(),
			"version":            gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("change_id = ?", chg.ID).Delete(&model.PurPriceChangeItem{}).Error; err != nil {
			return err
		}
		return db.Create(&chgItems).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceChange(ctx, id)
}

func (s *Service) DeletePriceChange(ctx context.Context, id uuid.UUID) error {
	var chg model.PurPriceChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&chg).Error; err != nil {
		return httpx.NotFound("价目变更单不存在")
	}
	if !docstate.CanDelete(chg.DocStatus) {
		return httpx.BadRequest("仅草稿或驳回状态的价目变更单允许删除")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurPriceChange, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("change_id = ?", id).Delete(&model.PurPriceChangeItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&chg).Error
	})
}

// SubmitPriceChange 提交采购价目变更单审批：命中启用审批流则进入 pending，否则同事务直审生效。
func (s *Service) SubmitPriceChange(ctx context.Context, id uuid.UUID, comment string) (*PriceChangeDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.PurPriceChange,
		BillID:   id,
		Comment:  comment,
	}); err != nil {
		return nil, err
	}
	return s.GetPriceChange(ctx, id)
}

func (s *Service) beforePriceChangeSubmit(ctx context.Context, id uuid.UUID) error {
	var chg model.PurPriceChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&chg).Error; err != nil {
		return purStateErr(err)
	}
	pl, _, err := s.validateActivePriceListForChange(ctx, chg.PriceListID)
	if err != nil {
		return err
	}
	if pl.Scope == PriceScopeSupplier && pl.SupplierID != nil && *pl.SupplierID != uuid.Nil {
		if _, err := s.validateSupplierActive(ctx, *pl.SupplierID); err != nil {
			return err
		}
	}
	return nil
}

// onPriceChangeApprove 价目变更单审核生效：同事务原子更新目标采购价目表明细并写 TraceOnly 追溯关系。
// 变更单审核后不支持反审核，需恢复或再次调整请新增下一张价目变更单。
func (s *Service) onPriceChangeApprove(txCtx context.Context, id uuid.UUID) error {
	return s.inTx(txCtx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var chg model.PurPriceChange
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&chg).Error; err != nil {
			return httpx.NotFound("价目变更单不存在")
		}
		var chgItems []model.PurPriceChangeItem
		if err := db.Where("change_id = ?", id).Order("line_no ASC").Find(&chgItems).Error; err != nil {
			return err
		}

		var pl model.PurPriceList
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", chg.PriceListID).First(&pl).Error; err != nil {
			return httpx.NotFound("原采购价目表不存在")
		}
		if pl.DocStatus != docstate.Approved || pl.Closed {
			return httpx.BadRequest("原采购价目表已截止或未审核，无法应用价目变更")
		}
		var plItems []model.PurPriceListItem
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("price_list_id = ?", pl.ID).Order("line_no ASC").Find(&plItems).Error; err != nil {
			return err
		}
		plItemMap := make(map[uuid.UUID]*model.PurPriceListItem, len(plItems))
		maxLineNo := 0
		for i := range plItems {
			plItemMap[plItems[i].ID] = &plItems[i]
			if plItems[i].LineNo > maxLineNo {
				maxLineNo = plItems[i].LineNo
			}
		}

		links := make([]billapi.LinkInput, 0, len(chgItems))
		for _, ci := range chgItems {
			var srcLineID uuid.UUID
			switch ci.ChangeType {
			case "cancel":
				if ci.PriceListItemID == nil {
					return httpx.BadRequest("停用行缺少原价目表明细行 ID")
				}
				orig, ok := plItemMap[*ci.PriceListItemID]
				if !ok {
					return httpx.BadRequest("原价目表明细行不存在")
				}
				if orig.Closed {
					return httpx.BadRequest(fmt.Sprintf("变更行 %d 原价目表明细已停用", ci.LineNo))
				}
				orig.Closed = true
				if err := db.Save(orig).Error; err != nil {
					return err
				}
				srcLineID = orig.ID
			case "modify":
				if ci.PriceListItemID == nil {
					return httpx.BadRequest("调价行缺少原价目表明细行 ID")
				}
				orig, ok := plItemMap[*ci.PriceListItemID]
				if !ok {
					return httpx.BadRequest("原价目表明细行不存在")
				}
				if orig.Closed {
					return httpx.BadRequest(fmt.Sprintf("变更行 %d 原价目表明细已停用，禁止调价", ci.LineNo))
				}
				calc, calcErr := pricing.CalcLine(pricing.LineInput{
					Qty:          money.One,
					Price:        ci.NewPrice,
					PriceWithTax: ci.NewPriceWithTax,
					TaxRate:      ci.NewTaxRate,
				}, pl.TaxIncluded, money.One)
				if calcErr != nil {
					return calcErr
				}
				orig.MinQty = ci.MinQty
				orig.Price = calc.Price
				orig.TaxRate = calc.TaxRate
				orig.PriceWithTax = calc.PriceWithTax
				orig.LeadTimeDays = ci.NewLeadTimeDays
				orig.Closed = ci.NewClosed
				if err := db.Save(orig).Error; err != nil {
					return err
				}
				srcLineID = orig.ID
			default: // "add"
				maxLineNo++
				calc, calcErr := pricing.CalcLine(pricing.LineInput{
					Qty:          money.One,
					Price:        ci.NewPrice,
					PriceWithTax: ci.NewPriceWithTax,
					TaxRate:      ci.NewTaxRate,
				}, pl.TaxIncluded, money.One)
				if calcErr != nil {
					return calcErr
				}
				newItem := model.PurPriceListItem{
					ID:           pgdb.NewID(),
					PriceListID:  pl.ID,
					LineNo:       maxLineNo,
					ItemID:       ci.ItemID,
					UnitID:       ci.UnitID,
					MinQty:       ci.MinQty,
					Price:        calc.Price,
					TaxRate:      calc.TaxRate,
					PriceWithTax: calc.PriceWithTax,
					LeadTimeDays: ci.NewLeadTimeDays,
					Closed:       false,
					Remark:       ci.Remark,
				}
				if err := db.Create(&newItem).Error; err != nil {
					return err
				}
				if err := db.Model(&model.PurPriceChangeItem{}).Where("id = ?", ci.ID).Update("price_list_item_id", newItem.ID).Error; err != nil {
					return err
				}
				plItems = append(plItems, newItem)
				srcLineID = newItem.ID
			}
			if srcLineID == uuid.Nil {
				srcLineID = pl.ID
			}
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurPriceList,
				SrcID:     pl.ID,
				SrcLineID: srcLineID,
				TgtLineID: ci.ID,
				Qty:       decimal.Zero,
				RuleCode:  "pur_price_list_to_change",
				TraceOnly: true,
			})
		}

		// 校验变更后未停用明细行中 (item_id, unit_id, min_qty) 无重复阶梯
		seenTier := make(map[string]struct{}, len(plItems))
		for _, pi := range plItems {
			if pi.Closed {
				continue
			}
			k := fmt.Sprintf("%s|%s|%s", pi.ItemID.String(), pi.UnitID.String(), pi.MinQty.String())
			if _, dup := seenTier[k]; dup {
				return httpx.BadRequest("变更后同一物料存在重复的起订量阶梯，请检查")
			}
			seenTier[k] = struct{}{}
		}

		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&model.PurPriceList{}).Where("id = ?", pl.ID).Updates(map[string]any{
			"updated_by": uid,
			"updated_at": now,
			"version":    gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		if s.bill != nil && len(links) > 0 {
			if err := s.bill.Link(txCtx, billtype.PurPriceChange, chg.ID, docstate.Approved, links); err != nil {
				return err
			}
		}

		return nil
	})
}
