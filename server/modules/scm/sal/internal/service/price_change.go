package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 销售价目变更单（sal_price_change）：局部调价（含底价）/ 增行 / 停用行
// ============================================================================

type PriceChangeQuery struct {
	PriceListID     *uuid.UUID
	PriceListBillNo string
	DocStatus       string
	Status          string
	Page            int
	PageSize        int
}

type PriceChangeItemReq struct {
	ChangeType           string          `json:"changeType"` // modify | add | cancel
	PriceListItemID      *uuid.UUID      `json:"priceListItemId"`
	ItemID               uuid.UUID       `json:"itemId"`
	UnitID               uuid.UUID       `json:"unitId"`
	MinQty               decimal.Decimal `json:"minQty"`
	NewPrice             decimal.Decimal `json:"newPrice"`
	NewTaxRate           decimal.Decimal `json:"newTaxRate"`
	NewPriceWithTax      decimal.Decimal `json:"newPriceWithTax"`
	NewFloorPrice        decimal.Decimal `json:"newFloorPrice"`
	NewFloorPriceWithTax decimal.Decimal `json:"newFloorPriceWithTax"`
	NewClosed            bool            `json:"newClosed"`
	Remark               string          `json:"remark"`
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
	CustomerID      *uuid.UUID `json:"customerId,omitempty"`
	CustomerName    string     `json:"customerName,omitempty"`
	PriceLevel      string     `json:"priceLevel"`
	CurrencyCode    string     `json:"currencyCode"`
	TaxIncluded     bool       `json:"taxIncluded"`
	ChangeSeq       int        `json:"changeSeq"`
	ChangeReason    string     `json:"changeReason"`
	DocStatus       string     `json:"docStatus"`
	Status          string     `json:"status"`
	StatusLabel     string     `json:"statusLabel"`
	StatusTag       string     `json:"statusTag"`
	Remark          string     `json:"remark"`
	ApprovedAt      *time.Time `json:"approvedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type PriceChangeItemView struct {
	ID                   uuid.UUID        `json:"id"`
	LineNo               int              `json:"lineNo"`
	ChangeType           string           `json:"changeType"`
	PriceListItemID      *uuid.UUID       `json:"priceListItemId,omitempty"`
	ItemID               uuid.UUID        `json:"itemId"`
	ItemCode             string           `json:"itemCode,omitempty"`
	ItemName             string           `json:"itemName,omitempty"`
	Spec                 string           `json:"spec,omitempty"`
	UnitID               uuid.UUID        `json:"unitId"`
	UnitName             string           `json:"unitName,omitempty"`
	MinQty               decimal.Decimal  `json:"minQty"`
	OldPrice             *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPrice             *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldTaxRate           decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate           decimal.Decimal  `json:"newTaxRate"`
	OldPriceWithTax      *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPriceWithTax      *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPrice        *decimal.Decimal `json:"oldFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPrice        *decimal.Decimal `json:"newFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPriceWithTax *decimal.Decimal `json:"oldFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPriceWithTax *decimal.Decimal `json:"newFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldClosed            bool             `json:"oldClosed"`
	NewClosed            bool             `json:"newClosed"`
	Remark               string           `json:"remark"`
}

type PriceChangeDetailResp struct {
	PriceChangeView
	auditmeta.Names
	UpdatedAt time.Time             `json:"updatedAt"`
	Items     []PriceChangeItemView `json:"items"`
}

type PriceLineChangeRow struct {
	ChangeID             uuid.UUID        `json:"changeId"`
	ChangeBillNo         string           `json:"changeBillNo"`
	ChangeSeq            int              `json:"changeSeq"`
	BillDate             string           `json:"billDate"`
	ChangeReason         string           `json:"changeReason"`
	ChangeType           string           `json:"changeType"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	OldPrice             *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPrice             *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldPriceWithTax      *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPriceWithTax      *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPrice        *decimal.Decimal `json:"oldFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPrice        *decimal.Decimal `json:"newFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPriceWithTax *decimal.Decimal `json:"oldFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPriceWithTax *decimal.Decimal `json:"newFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldTaxRate           decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate           decimal.Decimal  `json:"newTaxRate"`
	OldClosed            bool             `json:"oldClosed"`
	NewClosed            bool             `json:"newClosed"`
	Remark               string           `json:"remark"`
}

func (s *Service) ListPriceChanges(ctx context.Context, q PriceChangeQuery) ([]PriceChangeView, int64, error) {
	page, size := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.SalPriceChange{})
	if q.PriceListID != nil && *q.PriceListID != uuid.Nil {
		db = db.Where("price_list_id = ?", *q.PriceListID)
	}
	if kw := strings.TrimSpace(q.PriceListBillNo); kw != "" {
		db = db.Where("price_list_bill_no ILIKE ? OR bill_no ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if st := strings.TrimSpace(q.DocStatus); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalPriceChange, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalPriceChange
	if err := db.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	custCache := make(map[uuid.UUID]string)
	out := make([]PriceChangeView, 0, len(rows))
	for _, r := range rows {
		custName := ""
		if r.CustomerID != nil && *r.CustomerID != uuid.Nil {
			custName = custCache[*r.CustomerID]
			if custName == "" && s.mdm != nil {
				if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, *r.CustomerID); err == nil && p != nil {
					custName = p.Name
					custCache[*r.CustomerID] = custName
				}
			}
		}
		proj := docstate.Project(billtype.SalPriceChange, docstate.Facts{DocStatus: r.DocStatus})
		out = append(out, PriceChangeView{
			ID:              r.ID,
			BillNo:          r.BillNo,
			BillDate:        r.BillDate.Format("2006-01-02"),
			PriceListID:     r.PriceListID,
			PriceListBillNo: r.PriceListBillNo,
			CustomerID:      r.CustomerID,
			CustomerName:    custName,
			PriceLevel:      r.PriceLevel,
			CurrencyCode:    r.CurrencyCode,
			TaxIncluded:     r.TaxIncluded,
			ChangeSeq:       r.ChangeSeq,
			ChangeReason:    r.ChangeReason,
			DocStatus:       r.DocStatus,
			Status:          string(proj.Status),
			StatusLabel:     proj.Label,
			StatusTag:       proj.Tag,
			Remark:          r.Remark,
			ApprovedAt:      r.ApprovedAt,
			CreatedAt:       r.CreatedAt,
		})
	}
	return out, total, nil
}

func (s *Service) GetPriceChange(ctx context.Context, id uuid.UUID) (*PriceChangeDetailResp, error) {
	var head model.SalPriceChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, httpx.NotFound("销售价目变更单不存在")
	}
	var items []model.SalPriceChangeItem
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
	if s.mdm != nil && head.CustomerID != nil && *head.CustomerID != uuid.Nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, *head.CustomerID); err == nil && p != nil {
			custName = p.Name
		}
	}
	itemViews := make([]PriceChangeItemView, 0, len(items))
	for _, it := range items {
		info := itemMap[it.ItemID]
		itemViews = append(itemViews, PriceChangeItemView{
			ID:                   it.ID,
			LineNo:               it.LineNo,
			ChangeType:           it.ChangeType,
			PriceListItemID:      it.PriceListItemID,
			ItemID:               it.ItemID,
			ItemCode:             info.ItemCode,
			ItemName:             info.ItemName,
			Spec:                 info.Spec,
			UnitID:               it.UnitID,
			UnitName:             info.BaseUnitName,
			MinQty:               it.MinQty,
			OldPrice:             decPtr(it.OldPrice),
			NewPrice:             decPtr(it.NewPrice),
			OldTaxRate:           it.OldTaxRate,
			NewTaxRate:           it.NewTaxRate,
			OldPriceWithTax:      decPtr(it.OldPriceWithTax),
			NewPriceWithTax:      decPtr(it.NewPriceWithTax),
			OldFloorPrice:        decPtr(it.OldFloorPrice),
			NewFloorPrice:        decPtr(it.NewFloorPrice),
			OldFloorPriceWithTax: decPtr(it.OldFloorPriceWithTax),
			NewFloorPriceWithTax: decPtr(it.NewFloorPriceWithTax),
			OldClosed:            it.OldClosed,
			NewClosed:            it.NewClosed,
			Remark:               it.Remark,
		})
	}
	proj := docstate.Project(billtype.SalPriceChange, docstate.Facts{DocStatus: head.DocStatus})
	resp := &PriceChangeDetailResp{
		PriceChangeView: PriceChangeView{
			ID:              head.ID,
			BillNo:          head.BillNo,
			BillDate:        head.BillDate.Format("2006-01-02"),
			PriceListID:     head.PriceListID,
			PriceListBillNo: head.PriceListBillNo,
			CustomerID:      head.CustomerID,
			CustomerName:    custName,
			PriceLevel:      head.PriceLevel,
			CurrencyCode:    head.CurrencyCode,
			TaxIncluded:     head.TaxIncluded,
			ChangeSeq:       head.ChangeSeq,
			ChangeReason:    head.ChangeReason,
			DocStatus:       head.DocStatus,
			Status:          string(proj.Status),
			StatusLabel:     proj.Label,
			StatusTag:       proj.Tag,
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

func (s *Service) CreatePriceChange(ctx context.Context, req SavePriceChangeReq) (*PriceChangeDetailResp, error) {
	if req.PriceListID == uuid.Nil {
		return nil, httpx.BadRequest("目标销售价目表 ID 不能为空")
	}
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("至少需要一条价目变更明细")
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var pl model.SalPriceList
		if err := db.Where("id = ?", req.PriceListID).First(&pl).Error; err != nil {
			return httpx.NotFound("目标销售价目表不存在")
		}
		if pl.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的销售价目表允许发起价目变更")
		}
		if pl.Closed {
			return httpx.BadRequest("已截止的销售价目表不可发起价目变更")
		}
		var pendingCnt int64
		if err := db.Model(&model.SalPriceChange{}).
			Where("price_list_id = ? AND doc_status IN ?", pl.ID, []string{docstate.Draft, docstate.Pending, docstate.Rejected}).
			Count(&pendingCnt).Error; err != nil {
			return err
		}
		if pendingCnt > 0 {
			return httpx.BadRequest("该销售价目表存在未完成的价目变更单，请先处理后再新建")
		}

		var origItems []model.SalPriceListItem
		if err := db.Where("price_list_id = ?", pl.ID).Order("line_no ASC").Find(&origItems).Error; err != nil {
			return err
		}
		origMap := make(map[uuid.UUID]model.SalPriceListItem, len(origItems))
		for _, oi := range origItems {
			origMap[oi.ID] = oi
		}

		var maxSeq int
		_ = db.Model(&model.SalPriceChange{}).Where("price_list_id = ?", pl.ID).
			Select("COALESCE(MAX(change_seq), 0)").Scan(&maxSeq).Error

		billNo, err := s.nextCode(txCtx, billtype.SalPriceChange, "SPC")
		if err != nil {
			return err
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		chg := model.SalPriceChange{
			BillNo:          billNo,
			BillDate:        billDate,
			PriceListID:     pl.ID,
			PriceListBillNo: pl.BillNo,
			CustomerID:      pl.CustomerID,
			PriceLevel:      pl.PriceLevel,
			CurrencyCode:    pl.CurrencyCode,
			TaxIncluded:     pl.TaxIncluded,
			ChangeSeq:       maxSeq + 1,
			ChangeReason:    strings.TrimSpace(req.ChangeReason),
			DocStatus:       docstate.Draft,
			Remark:          strings.TrimSpace(req.Remark),
			Version:         1,
		}
		if err := db.Create(&chg).Error; err != nil {
			return err
		}

		chgItems, err := buildSalPriceChangeItems(chg.ID, pl.TaxIncluded, origMap, req.Items)
		if err != nil {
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
		return nil, httpx.BadRequest("至少需要一条价目变更明细")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var chg model.SalPriceChange
		if err := db.Where("id = ?", id).First(&chg).Error; err != nil {
			return httpx.NotFound("销售价目变更单不存在")
		}
		if !docstate.CanEdit(chg.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的销售价目变更单允许编辑")
		}
		var pl model.SalPriceList
		if err := db.Where("id = ?", chg.PriceListID).First(&pl).Error; err != nil {
			return httpx.NotFound("目标销售价目表不存在")
		}
		if pl.Closed {
			return httpx.BadRequest("目标销售价目表已截止，无法编辑变更单")
		}
		var origItems []model.SalPriceListItem
		if err := db.Where("price_list_id = ?", pl.ID).Order("line_no ASC").Find(&origItems).Error; err != nil {
			return err
		}
		origMap := make(map[uuid.UUID]model.SalPriceListItem, len(origItems))
		for _, oi := range origItems {
			origMap[oi.ID] = oi
		}
		chgItems, err := buildSalPriceChangeItems(chg.ID, pl.TaxIncluded, origMap, req.Items)
		if err != nil {
			return err
		}
		if err := db.Where("change_id = ?", chg.ID).Delete(&model.SalPriceChangeItem{}).Error; err != nil {
			return err
		}
		if err := db.Create(&chgItems).Error; err != nil {
			return err
		}
		upd := map[string]any{
			"change_reason": strings.TrimSpace(req.ChangeReason),
			"remark":        strings.TrimSpace(req.Remark),
			"version":       chg.Version + 1,
		}
		if req.BillDate != nil && !req.BillDate.IsZero() {
			upd["bill_date"] = req.BillDate.Truncate(24 * time.Hour)
		}
		return db.Model(&chg).Updates(upd).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceChange(ctx, id)
}

func buildSalPriceChangeItems(changeID uuid.UUID, taxIncluded bool, origMap map[uuid.UUID]model.SalPriceListItem, reqs []PriceChangeItemReq) ([]model.SalPriceChangeItem, error) {
	out := make([]model.SalPriceChangeItem, 0, len(reqs))
	for i, ln := range reqs {
		ct := strings.TrimSpace(ln.ChangeType)
		if ct == "" {
			if ln.PriceListItemID != nil && *ln.PriceListItemID != uuid.Nil {
				if ln.NewClosed {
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
		ci := model.SalPriceChangeItem{
			ID:         pgdb.NewID(),
			ChangeID:   changeID,
			LineNo:     i + 1,
			ChangeType: ct,
			NewClosed:  ln.NewClosed,
			Remark:     strings.TrimSpace(ln.Remark),
		}
		if ct == "modify" || ct == "cancel" {
			if ln.PriceListItemID == nil || *ln.PriceListItemID == uuid.Nil {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行修改/停用行必须指定原价目表明细 ID", i+1))
			}
			orig, ok := origMap[*ln.PriceListItemID]
			if !ok {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行原价目表明细不存在", i+1))
			}
			taxRate := ln.NewTaxRate
			if taxRate.IsZero() && orig.TaxRate.IsPositive() {
				taxRate = orig.TaxRate
			}
			newPrice := ln.NewPrice
			newPriceWithTax := ln.NewPriceWithTax
			if !newPrice.IsPositive() && !newPriceWithTax.IsPositive() {
				newPrice = orig.Price
				newPriceWithTax = orig.PriceWithTax
			}
			calc := calcPricingLine(decimal.NewFromInt(1), newPrice, newPriceWithTax, taxRate, decimal.Zero, taxIncluded, decimal.NewFromInt(1))

			newFloor := money.RoundPrice(ln.NewFloorPrice)
			newFloorIncl := money.RoundPrice(ln.NewFloorPriceWithTax)
			if !newFloor.IsPositive() && !newFloorIncl.IsPositive() {
				newFloor = orig.FloorPrice
				newFloorIncl = orig.FloorPriceWithTax
			} else {
				fCalc := calcPricingLine(decimal.NewFromInt(1), newFloor, newFloorIncl, taxRate, decimal.Zero, taxIncluded, decimal.NewFromInt(1))
				newFloor = fCalc.Price
				newFloorIncl = fCalc.PriceWithTax
			}

			minQty := ln.MinQty
			if !minQty.IsPositive() {
				minQty = orig.MinQty
			}
			ci.PriceListItemID = ln.PriceListItemID
			ci.ItemID = orig.ItemID
			ci.UnitID = orig.UnitID
			ci.MinQty = minQty
			ci.OldPrice = orig.Price
			ci.NewPrice = calc.Price
			ci.OldTaxRate = orig.TaxRate
			ci.NewTaxRate = taxRate
			ci.OldPriceWithTax = orig.PriceWithTax
			ci.NewPriceWithTax = calc.PriceWithTax
			ci.OldFloorPrice = orig.FloorPrice
			ci.NewFloorPrice = newFloor
			ci.OldFloorPriceWithTax = orig.FloorPriceWithTax
			ci.NewFloorPriceWithTax = newFloorIncl
			ci.OldClosed = orig.Closed
		} else {
			if ln.ItemID == uuid.Nil || ln.UnitID == uuid.Nil {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行新增行必须指定物料与单位", i+1))
			}
			if !ln.NewPrice.IsPositive() && !ln.NewPriceWithTax.IsPositive() {
				return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行单价必须大于 0", i+1))
			}
			minQty := ln.MinQty
			if !minQty.IsPositive() {
				minQty = decimal.NewFromInt(1)
			}
			taxRate := ln.NewTaxRate
			if taxRate.IsNegative() {
				taxRate = decimal.Zero
			}
			calc := calcPricingLine(decimal.NewFromInt(1), ln.NewPrice, ln.NewPriceWithTax, taxRate, decimal.Zero, taxIncluded, decimal.NewFromInt(1))
			newFloor := money.RoundPrice(ln.NewFloorPrice)
			newFloorIncl := money.RoundPrice(ln.NewFloorPriceWithTax)
			if newFloor.IsPositive() || newFloorIncl.IsPositive() {
				fCalc := calcPricingLine(decimal.NewFromInt(1), newFloor, newFloorIncl, taxRate, decimal.Zero, taxIncluded, decimal.NewFromInt(1))
				newFloor = fCalc.Price
				newFloorIncl = fCalc.PriceWithTax
			}
			ci.ItemID = ln.ItemID
			ci.UnitID = ln.UnitID
			ci.MinQty = minQty
			ci.NewPrice = calc.Price
			ci.NewTaxRate = taxRate
			ci.NewPriceWithTax = calc.PriceWithTax
			ci.NewFloorPrice = newFloor
			ci.NewFloorPriceWithTax = newFloorIncl
		}
		out = append(out, ci)
	}
	return out, nil
}

func (s *Service) DeletePriceChange(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var chg model.SalPriceChange
		if err := db.Where("id = ?", id).First(&chg).Error; err != nil {
			return httpx.NotFound("销售价目变更单不存在")
		}
		if !docstate.CanEdit(chg.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的销售价目变更单允许删除")
		}
		if err := db.Where("change_id = ?", id).Delete(&model.SalPriceChangeItem{}).Error; err != nil {
			return err
		}
		return db.Delete(&chg).Error
	})
}

func (s *Service) SubmitPriceChange(ctx context.Context, id uuid.UUID, comment string) (*PriceChangeDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.SalPriceChange,
		BillID:   id,
		Comment:  comment,
	}); err != nil {
		return nil, err
	}
	return s.GetPriceChange(ctx, id)
}

func (s *Service) onPriceChangeApprove(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var chg model.SalPriceChange
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&chg).Error; err != nil {
		return httpx.NotFound("销售价目变更单不存在")
	}
	var chgItems []model.SalPriceChangeItem
	if err := db.Where("change_id = ?", id).Order("line_no ASC").Find(&chgItems).Error; err != nil {
		return err
	}
	var pl model.SalPriceList
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", chg.PriceListID).First(&pl).Error; err != nil {
		return httpx.NotFound("原销售价目表不存在")
	}
	if pl.DocStatus != docstate.Approved || pl.Closed {
		return httpx.BadRequest("原销售价目表未审核或已截止，无法应用价目变更")
	}
	var plItems []model.SalPriceListItem
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("price_list_id = ?", pl.ID).Order("line_no ASC").Find(&plItems).Error; err != nil {
		return err
	}
	plItemMap := make(map[uuid.UUID]*model.SalPriceListItem, len(plItems))
	maxLineNo := 0
	for i := range plItems {
		plItemMap[plItems[i].ID] = &plItems[i]
		if plItems[i].LineNo > maxLineNo {
			maxLineNo = plItems[i].LineNo
		}
	}

	links := make([]billapi.LinkInput, 0, len(chgItems))
	for _, ci := range chgItems {
		if (ci.ChangeType == "modify" || ci.ChangeType == "cancel") && ci.PriceListItemID != nil {
			orig, ok := plItemMap[*ci.PriceListItemID]
			if !ok {
				return httpx.BadRequest("原销售价目表明细行不存在")
			}
			orig.MinQty = ci.MinQty
			orig.Price = ci.NewPrice
			orig.TaxRate = ci.NewTaxRate
			orig.PriceWithTax = ci.NewPriceWithTax
			orig.FloorPrice = ci.NewFloorPrice
			orig.FloorPriceWithTax = ci.NewFloorPriceWithTax
			orig.Closed = ci.NewClosed
			if ci.Remark != "" {
				orig.Remark = ci.Remark
			}
			if err := db.Save(orig).Error; err != nil {
				return err
			}
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.SalPriceList,
				SrcID:     pl.ID,
				SrcLineID: orig.ID,
				TgtLineID: ci.ID,
				Qty:       decimal.NewFromInt(1),
				RuleCode:  "sal_pl_to_change",
				TraceOnly: true,
			})
		} else {
			maxLineNo++
			newItem := model.SalPriceListItem{
				ID:                pgdb.NewID(),
				PriceListID:       pl.ID,
				LineNo:            maxLineNo,
				ItemID:            ci.ItemID,
				UnitID:            ci.UnitID,
				MinQty:            ci.MinQty,
				Price:             ci.NewPrice,
				TaxRate:           ci.NewTaxRate,
				PriceWithTax:      ci.NewPriceWithTax,
				FloorPrice:        ci.NewFloorPrice,
				FloorPriceWithTax: ci.NewFloorPriceWithTax,
				Closed:            ci.NewClosed,
				Remark:            ci.Remark,
			}
			if err := db.Create(&newItem).Error; err != nil {
				return err
			}
			if err := db.Model(&model.SalPriceChangeItem{}).Where("id = ?", ci.ID).Update("price_list_item_id", newItem.ID).Error; err != nil {
				return err
			}
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.SalPriceList,
				SrcID:     pl.ID,
				SrcLineID: newItem.ID,
				TgtLineID: ci.ID,
				Qty:       decimal.NewFromInt(1),
				RuleCode:  "sal_pl_to_change",
				TraceOnly: true,
			})
		}
	}

	if err := db.Model(&pl).Update("version", gorm.Expr("version + 1")).Error; err != nil {
		return err
	}
	if s.bill != nil && len(links) > 0 {
		if err := s.bill.Link(txCtx, billtype.SalPriceChange, chg.ID, docstate.Approved, links); err != nil {
			return err
		}
	}
	return nil
}

// ListPriceLineChanges 查询某销售价目表明细行的全部已审核变更历史。
func (s *Service) ListPriceLineChanges(ctx context.Context, priceListItemID uuid.UUID) ([]PriceLineChangeRow, error) {
	type joinedRow struct {
		ChangeID             uuid.UUID       `gorm:"column:change_id"`
		ChangeBillNo         string          `gorm:"column:change_bill_no"`
		ChangeSeq            int             `gorm:"column:change_seq"`
		BillDate             time.Time       `gorm:"column:bill_date"`
		ChangeReason         string          `gorm:"column:change_reason"`
		ChangeType           string          `gorm:"column:change_type"`
		ApprovedAt           *time.Time      `gorm:"column:approved_at"`
		OldPrice             decimal.Decimal `gorm:"column:old_price"`
		NewPrice             decimal.Decimal `gorm:"column:new_price"`
		OldPriceWithTax      decimal.Decimal `gorm:"column:old_price_with_tax"`
		NewPriceWithTax      decimal.Decimal `gorm:"column:new_price_with_tax"`
		OldFloorPrice        decimal.Decimal `gorm:"column:old_floor_price"`
		NewFloorPrice        decimal.Decimal `gorm:"column:new_floor_price"`
		OldFloorPriceWithTax decimal.Decimal `gorm:"column:old_floor_price_with_tax"`
		NewFloorPriceWithTax decimal.Decimal `gorm:"column:new_floor_price_with_tax"`
		OldTaxRate           decimal.Decimal `gorm:"column:old_tax_rate"`
		NewTaxRate           decimal.Decimal `gorm:"column:new_tax_rate"`
		OldClosed            bool            `gorm:"column:old_closed"`
		NewClosed            bool            `gorm:"column:new_closed"`
		Remark               string          `gorm:"column:remark"`
	}
	var rows []joinedRow
	err := pgdb.DB(ctx).Table("sal_price_change_item AS ci").
		Select(`c.id AS change_id, c.bill_no AS change_bill_no, c.change_seq, c.bill_date, c.change_reason,
			ci.change_type, c.approved_at, ci.old_price, ci.new_price, ci.old_price_with_tax, ci.new_price_with_tax,
			ci.old_floor_price, ci.new_floor_price, ci.old_floor_price_with_tax, ci.new_floor_price_with_tax,
			ci.old_tax_rate, ci.new_tax_rate, ci.old_closed, ci.new_closed, ci.remark`).
		Joins("JOIN sal_price_change AS c ON c.id = ci.change_id").
		Where("ci.price_list_item_id = ? AND c.doc_status = ? AND c.deleted_at IS NULL", priceListItemID, docstate.Approved).
		Order("c.change_seq DESC, c.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]PriceLineChangeRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, PriceLineChangeRow{
			ChangeID:             r.ChangeID,
			ChangeBillNo:         r.ChangeBillNo,
			ChangeSeq:            r.ChangeSeq,
			BillDate:             r.BillDate.Format("2006-01-02"),
			ChangeReason:         r.ChangeReason,
			ChangeType:           r.ChangeType,
			ApprovedAt:           r.ApprovedAt,
			OldPrice:             decPtr(r.OldPrice),
			NewPrice:             decPtr(r.NewPrice),
			OldPriceWithTax:      decPtr(r.OldPriceWithTax),
			NewPriceWithTax:      decPtr(r.NewPriceWithTax),
			OldFloorPrice:        decPtr(r.OldFloorPrice),
			NewFloorPrice:        decPtr(r.NewFloorPrice),
			OldFloorPriceWithTax: decPtr(r.OldFloorPriceWithTax),
			NewFloorPriceWithTax: decPtr(r.NewFloorPriceWithTax),
			OldTaxRate:           r.OldTaxRate,
			NewTaxRate:           r.NewTaxRate,
			OldClosed:            r.OldClosed,
			NewClosed:            r.NewClosed,
			Remark:               r.Remark,
		})
	}
	mask.Apply(ctx, &out)
	return out, nil
}

type priceChangeFlag struct {
	BillNo string
	Seq    int
}

func loadSalPriceListChangeFlags(ctx context.Context, priceListIDs []uuid.UUID) (map[uuid.UUID]priceChangeFlag, error) {
	out := make(map[uuid.UUID]priceChangeFlag)
	if len(priceListIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		PriceListID uuid.UUID `gorm:"column:price_list_id"`
		BillNo      string    `gorm:"column:bill_no"`
		ChangeSeq   int       `gorm:"column:change_seq"`
	}
	if err := pgdb.DB(ctx).Model(&model.SalPriceChange{}).
		Select("price_list_id, bill_no, change_seq").
		Where("price_list_id IN ? AND doc_status = ?", priceListIDs, docstate.Approved).
		Order("change_seq DESC").
		Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, r := range rows {
		if _, exists := out[r.PriceListID]; !exists {
			out[r.PriceListID] = priceChangeFlag{BillNo: r.BillNo, Seq: r.ChangeSeq}
		}
	}
	return out, nil
}

func loadSalPriceListItemChangeStatus(ctx context.Context, itemIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string)
	if len(itemIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		PriceListItemID uuid.UUID `gorm:"column:price_list_item_id"`
		ChangeType      string    `gorm:"column:change_type"`
	}
	if err := pgdb.DB(ctx).Table("sal_price_change_item AS ci").
		Select("ci.price_list_item_id, ci.change_type").
		Joins("JOIN sal_price_change AS c ON c.id = ci.change_id").
		Where("ci.price_list_item_id IN ? AND c.doc_status = ? AND c.deleted_at IS NULL", itemIDs, docstate.Approved).
		Order("c.change_seq DESC, c.created_at DESC").
		Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, r := range rows {
		if _, exists := out[r.PriceListItemID]; !exists {
			out[r.PriceListItemID] = r.ChangeType
		}
	}
	return out, nil
}
