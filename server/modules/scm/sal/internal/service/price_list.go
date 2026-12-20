package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	salapi "base-admin/modules/scm/sal/api"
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
)

// ============================================================================
// 销售价目表 CRUD、审核生命周期、4 级取价引擎与客户历史售价
// ============================================================================

type PriceListFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	PriceLevel string
	DocStatus  string
	Status     string
	Page       int
	PageSize   int
}

type PriceListItemReq struct {
	ItemID            uuid.UUID       `json:"itemId"`
	UnitID            uuid.UUID       `json:"unitId"`
	MinQty            decimal.Decimal `json:"minQty"`
	Price             decimal.Decimal `json:"price"`
	TaxRate           decimal.Decimal `json:"taxRate"`
	PriceWithTax      decimal.Decimal `json:"priceWithTax"`
	FloorPrice        decimal.Decimal `json:"floorPrice"`
	FloorPriceWithTax decimal.Decimal `json:"floorPriceWithTax"`
	Remark            string          `json:"remark"`
}

type SavePriceListReq struct {
	Name           string             `json:"name"`
	CustomerID     *uuid.UUID         `json:"customerId"`
	PriceLevel     string             `json:"priceLevel"`
	CurrencyCode   string             `json:"currencyCode"`
	TaxIncluded    bool               `json:"taxIncluded"`
	EffectiveFrom  time.Time          `json:"effectiveFrom"`
	EffectiveTo    *time.Time         `json:"effectiveTo"`
	ReplacedFromID *uuid.UUID         `json:"replacedFromId"`
	Remark         string             `json:"remark"`
	Items          []PriceListItemReq `json:"items"`
}

// PriceListItemDTO 销售价目表明细 DTO（应用 erp:field:sal_price 脱敏）。
type PriceListItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	PriceListID       uuid.UUID        `json:"priceListId"`
	LineNo            int              `json:"lineNo"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	MinQty            decimal.Decimal  `json:"minQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	FloorPrice        *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	FloorPriceWithTax *decimal.Decimal `json:"floorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Closed            bool             `json:"closed"`
	ChangeStatus      string           `json:"changeStatus,omitempty"`
	Remark            string           `json:"remark"`
}

type PriceListDTO struct {
	ID               uuid.UUID          `json:"id"`
	BillNo           string             `json:"billNo"`
	Name             string             `json:"name"`
	CustomerID       *uuid.UUID         `json:"customerId,omitempty"`
	CustomerCode     string             `json:"customerCode,omitempty"`
	CustomerName     string             `json:"customerName,omitempty"`
	PriceLevel       string             `json:"priceLevel"`
	CurrencyCode     string             `json:"currencyCode"`
	TaxIncluded      bool               `json:"taxIncluded"`
	EffectiveFrom    time.Time          `json:"effectiveFrom"`
	EffectiveTo      *time.Time         `json:"effectiveTo,omitempty"`
	DocStatus        string             `json:"docStatus"`
	Closed           bool               `json:"closed"`
	Status           string             `json:"status"`
	StatusLabel      string             `json:"statusLabel"`
	StatusTag        string             `json:"statusTag"`
	ClosedBy         *uuid.UUID         `json:"closedBy,omitempty"`
	ClosedAt         *time.Time         `json:"closedAt,omitempty"`
	CloseReason      string             `json:"closeReason,omitempty"`
	ReplacedFromID   *uuid.UUID         `json:"replacedFromId,omitempty"`
	Changed          bool               `json:"changed"`
	LastChangeBillNo string             `json:"lastChangeBillNo,omitempty"`
	Remark           string             `json:"remark"`
	Version       int                `json:"version"`
	ApprovedBy    *uuid.UUID         `json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time         `json:"approvedAt,omitempty"`
	CreatedAt     time.Time          `json:"createdAt"`
	UpdatedAt     time.Time          `json:"updatedAt"`
	auditmeta.Names
	Items         []PriceListItemDTO `json:"items,omitempty"`
}

func (s *Service) ListPriceLists(ctx context.Context, f PriceListFilter) ([]PriceListDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.SalPriceList{})
	if kw := strings.TrimSpace(f.BillNo); kw != "" {
		q = q.Where("bill_no ILIKE ? OR name ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if f.CustomerID != nil && *f.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *f.CustomerID)
	}
	if lv := strings.TrimSpace(f.PriceLevel); lv != "" {
		q = q.Where("price_level = ?", lv)
	}
	if st := strings.TrimSpace(f.DocStatus); st != "" {
		q = q.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalPriceList, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		q = q.Where(cond)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalPriceList
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	flags, _ := loadSalPriceListChangeFlags(ctx, ids)
	out := make([]PriceListDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toPriceListDTO(ctx, &r, false)
		if fl, ok := flags[r.ID]; ok {
			dto.Changed = true
			dto.LastChangeBillNo = fl.BillNo
		}
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetPriceList(ctx context.Context, id uuid.UUID) (*PriceListDTO, error) {
	var row model.SalPriceList
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售价目表不存在")
		}
		return nil, err
	}
	dto := s.toPriceListDTO(ctx, &row, true)
	dto.UpdatedAt = row.UpdatedAt
	dto.Names = auditmeta.ResolveNames(ctx, nil, row.CreatedBy, row.UpdatedBy, row.ApprovedBy)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

func (s *Service) CreatePriceList(ctx context.Context, req SavePriceListReq) (*PriceListDTO, error) {
	if err := validatePriceListReq(req); err != nil {
		return nil, err
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.SalPriceList, "SPL")
		if err != nil {
			return err
		}
		cur := strings.TrimSpace(req.CurrencyCode)
		if cur == "" {
			cur = "CNY"
		}
		hdr := model.SalPriceList{
			BillNo:         billNo,
			Name:           strings.TrimSpace(req.Name),
			CustomerID:     req.CustomerID,
			PriceLevel:     strings.TrimSpace(req.PriceLevel),
			CurrencyCode:   cur,
			TaxIncluded:    req.TaxIncluded,
			EffectiveFrom:  req.EffectiveFrom.Truncate(24 * time.Hour),
			EffectiveTo:    req.EffectiveTo,
			ReplacedFromID: req.ReplacedFromID,
			DocStatus:      docstate.Draft,
			Remark:         strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items := buildPriceListItems(hdr.ID, req.TaxIncluded, req.Items)
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, createdID)
}

func (s *Service) UpdatePriceList(ctx context.Context, id uuid.UUID, req SavePriceListReq) (*PriceListDTO, error) {
	if err := validatePriceListReq(req); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalPriceList
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售价目表不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("仅草稿或已驳回状态的价目表允许编辑")
		}
		cur := strings.TrimSpace(req.CurrencyCode)
		if cur == "" {
			cur = "CNY"
		}
		updates := map[string]any{
			"name":           strings.TrimSpace(req.Name),
			"customer_id":    req.CustomerID,
			"price_level":    strings.TrimSpace(req.PriceLevel),
			"currency_code":  cur,
			"tax_included":   req.TaxIncluded,
			"effective_from":   req.EffectiveFrom.Truncate(24 * time.Hour),
			"effective_to":     req.EffectiveTo,
			"replaced_from_id": req.ReplacedFromID,
			"remark":           strings.TrimSpace(req.Remark),
			"version":          hdr.Version + 1,
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(updates).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("price_list_id = ?", id).Delete(&model.SalPriceListItem{}).Error; err != nil {
			return err
		}
		items := buildPriceListItems(id, req.TaxIncluded, req.Items)
		return pgdb.DB(txCtx).Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

func (s *Service) DeletePriceList(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalPriceList
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售价目表不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("已审核价目表不可删除，请先反审核")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.SalPriceList, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("price_list_id = ?", id).Delete(&model.SalPriceListItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

// ClosePriceList 手动截止销售价目表（审核后不再支持反审核，到期替换请新建下期价目表并截止旧表）。
func (s *Service) ClosePriceList(ctx context.Context, id uuid.UUID, reason string, effectiveTo *time.Time) (*PriceListDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalPriceList
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售价目表不存在")
			}
			return err
		}
		if hdr.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的销售价目表允许截止")
		}
		if hdr.Closed {
			return httpx.BadRequest("销售价目表已截止")
		}
		now := time.Now()
		upd := map[string]any{
			"closed":       true,
			"closed_by":    currentUserID(txCtx),
			"closed_at":    &now,
			"close_reason": strings.TrimSpace(reason),
			"version":      gorm.Expr("version + 1"),
		}
		if effectiveTo != nil && !effectiveTo.IsZero() {
			t := effectiveTo.Truncate(24 * time.Hour)
			if t.Before(hdr.EffectiveFrom) {
				return httpx.BadRequest("截止日期不能早于生效日期")
			}
			upd["effective_to"] = &t
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(upd).Error; err != nil {
			return err
		}
		if s.bill != nil {
			comment := strings.TrimSpace(reason)
			if comment == "" {
				comment = "手工截止销售价目表"
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.SalPriceList,
				BillID:        hdr.ID,
				BillNo:        hdr.BillNo,
				Action:        docstate.ActionClose,
				FromStatus:    hdr.DocStatus,
				ToStatus:      hdr.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       comment,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

func validatePriceListReq(req SavePriceListReq) error {
	if (req.CustomerID == nil || *req.CustomerID == uuid.Nil) && strings.TrimSpace(req.PriceLevel) == "" {
		return httpx.BadRequest("销售价目表必须指定客户或客户价格等级")
	}
	if req.EffectiveFrom.IsZero() {
		return httpx.BadRequest("生效日期不能为空")
	}
	if req.EffectiveTo != nil && req.EffectiveTo.Before(req.EffectiveFrom) {
		return httpx.BadRequest("失效日期不能早于生效日期")
	}
	if len(req.Items) == 0 {
		return httpx.BadRequest("至少需要一条价目表明细")
	}
	for i, it := range req.Items {
		if it.ItemID == uuid.Nil {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行缺少物料")
		}
		if !it.Price.IsPositive() && !it.PriceWithTax.IsPositive() {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行单价必须大于 0")
		}
	}
	return nil
}

func buildPriceListItems(hdrID uuid.UUID, taxIncluded bool, reqs []PriceListItemReq) []model.SalPriceListItem {
	items := make([]model.SalPriceListItem, 0, len(reqs))
	for i, it := range reqs {
		minQty := it.MinQty
		if !minQty.IsPositive() {
			minQty = decimal.NewFromInt(1)
		}
		taxRate := it.TaxRate
		if taxRate.IsNegative() {
			taxRate = decimal.Zero
		}
		calc := calcPricingLine(decimal.NewFromInt(1), it.Price, it.PriceWithTax, taxRate, decimal.Zero, taxIncluded, decimal.NewFromInt(1))
		floorExcl := money.RoundPrice(it.FloorPrice)
		floorIncl := money.RoundPrice(it.FloorPriceWithTax)
		if (taxIncluded && floorIncl.IsPositive()) || floorExcl.IsPositive() {
			fCalc := calcPricingLine(decimal.NewFromInt(1), floorExcl, floorIncl, taxRate, decimal.Zero, taxIncluded, decimal.NewFromInt(1))
			floorExcl = fCalc.Price
			floorIncl = fCalc.PriceWithTax
		}
		items = append(items, model.SalPriceListItem{
			PriceListID:       hdrID,
			LineNo:            i + 1,
			ItemID:            it.ItemID,
			UnitID:            it.UnitID,
			MinQty:            minQty,
			Price:             calc.Price,
			TaxRate:           taxRate,
			PriceWithTax:      calc.PriceWithTax,
			FloorPrice:        floorExcl,
			FloorPriceWithTax: floorIncl,
			Remark:            strings.TrimSpace(it.Remark),
		})
	}
	return items
}

func (s *Service) toPriceListDTO(ctx context.Context, hdr *model.SalPriceList, withItems bool) PriceListDTO {
	proj := docstate.Project(billtype.SalPriceList, docstate.Facts{
		DocStatus: hdr.DocStatus,
		Closed:    hdr.Closed,
	})
	dto := PriceListDTO{
		ID:            hdr.ID,
		BillNo:        hdr.BillNo,
		Name:          hdr.Name,
		CustomerID:    hdr.CustomerID,
		PriceLevel:    hdr.PriceLevel,
		CurrencyCode:  hdr.CurrencyCode,
		TaxIncluded:   hdr.TaxIncluded,
		EffectiveFrom: hdr.EffectiveFrom,
		EffectiveTo:   hdr.EffectiveTo,
		DocStatus:     hdr.DocStatus,
		Closed:        hdr.Closed,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		ClosedBy:       hdr.ClosedBy,
		ClosedAt:       hdr.ClosedAt,
		CloseReason:    hdr.CloseReason,
		ReplacedFromID: hdr.ReplacedFromID,
		Remark:         hdr.Remark,
		Version:       hdr.Version,
		ApprovedBy:    hdr.ApprovedBy,
		ApprovedAt:    hdr.ApprovedAt,
		CreatedAt:     hdr.CreatedAt,
	}
	if s.mdm != nil && hdr.CustomerID != nil && *hdr.CustomerID != uuid.Nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, *hdr.CustomerID); err == nil && c != nil {
			dto.CustomerCode = c.Code
			dto.CustomerName = c.Name
		}
	}
	if withItems && len(hdr.Items) > 0 {
		ids := make([]uuid.UUID, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			ids = append(ids, it.ItemID)
		}
		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil {
			itemMap, _ = s.mdm.GetItems(ctx, ids)
		}
		lineIDs := make([]uuid.UUID, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			lineIDs = append(lineIDs, it.ID)
		}
		changeStatusMap, _ := loadSalPriceListItemChangeStatus(ctx, lineIDs)
		dto.Items = make([]PriceListItemDTO, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			cs := changeStatusMap[it.ID]
			if cs == "" {
				cs = "none"
			}
			line := PriceListItemDTO{
				ID:                it.ID,
				PriceListID:       it.PriceListID,
				LineNo:            it.LineNo,
				ItemID:            it.ItemID,
				UnitID:            it.UnitID,
				MinQty:            it.MinQty,
				Price:             decPtr(it.Price),
				TaxRate:           it.TaxRate,
				PriceWithTax:      decPtr(it.PriceWithTax),
				FloorPrice:        decPtr(it.FloorPrice),
				FloorPriceWithTax: decPtr(it.FloorPriceWithTax),
				Closed:            it.Closed,
				ChangeStatus:      cs,
				Remark:            it.Remark,
			}
			if info, ok := itemMap[it.ItemID]; ok {
				line.ItemCode = info.ItemCode
				line.ItemName = info.ItemName
				line.Spec = info.Spec
				line.UnitName = info.BaseUnitName
			}
			dto.Items = append(dto.Items, line)
		}
	}
	return dto
}

// ============================================================================
// 4 级销售取价引擎与底价查询（docs/24 §4）
// 优先级：1. 客户专属价目表 → 2. 客户等级价目表 → 3. 客户最近已审核 SO 历史价 → 4. 物料参考销售价
// ============================================================================

type rawPriceLookup struct {
	PriceSource       string
	SourceBillNo      string
	Price             decimal.Decimal
	TaxRate           decimal.Decimal
	PriceWithTax      decimal.Decimal
	FloorPrice        decimal.Decimal
	FloorPriceWithTax decimal.Decimal
	CurrencyCode      string
}

// LookupPrice 公开取价接口（自动按 erp:field:sal_price 脱敏）。
func (s *Service) LookupPrice(ctx context.Context, req salapi.PriceLookupReq) (*salapi.PriceLookupResp, error) {
	raw, err := s.lookupPriceRaw(ctx, req)
	if err != nil {
		return nil, err
	}
	resp := &salapi.PriceLookupResp{
		PriceSource:       raw.PriceSource,
		SourceBillNo:      raw.SourceBillNo,
		Price:             decPtr(raw.Price),
		TaxRate:           raw.TaxRate,
		PriceWithTax:      decPtr(raw.PriceWithTax),
		FloorPrice:        decPtr(raw.FloorPrice),
		FloorPriceWithTax: decPtr(raw.FloorPriceWithTax),
		CurrencyCode:      raw.CurrencyCode,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) lookupPriceRaw(ctx context.Context, req salapi.PriceLookupReq) (*rawPriceLookup, error) {
	if req.ItemID == uuid.Nil {
		return nil, httpx.BadRequest("物料ID不能为空")
	}
	billDate := time.Now().Truncate(24 * time.Hour)
	if req.BillDate != nil && !req.BillDate.IsZero() {
		billDate = req.BillDate.Truncate(24 * time.Hour)
	}
	qty := req.Qty
	if !qty.IsPositive() {
		qty = decimal.NewFromInt(1)
	}

	var priceLevel string
	if s.mdm != nil && req.CustomerID != uuid.Nil {
		if cust, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, req.CustomerID); err == nil && cust != nil {
			priceLevel = strings.TrimSpace(cust.PriceLevel)
		}
	}

	// 1. 客户专属价目表
	if req.CustomerID != uuid.Nil {
		if hit := s.queryPriceListHit(ctx, &req.CustomerID, "", req.ItemID, qty, billDate); hit != nil {
			hit.PriceSource = salapi.PriceSourceCustomerList
			return hit, nil
		}
	}
	// 2. 客户等级价目表
	if priceLevel != "" {
		if hit := s.queryPriceListHit(ctx, nil, priceLevel, req.ItemID, qty, billDate); hit != nil {
			hit.PriceSource = salapi.PriceSourceLevelList
			return hit, nil
		}
	}
	// 3. 客户最近一次已审核销售订单历史价
	if req.CustomerID != uuid.Nil {
		if hit := s.queryLastSOPrice(ctx, req.CustomerID, req.ItemID); hit != nil {
			return hit, nil
		}
	}
	// 4. 物料参考销售价
	if s.mdm != nil {
		if items, err := s.mdm.GetItems(ctx, []uuid.UUID{req.ItemID}); err == nil {
			if info, ok := items[req.ItemID]; ok && info.RefSalPrice.IsPositive() {
				calc := calcPricingLine(decimal.NewFromInt(1), decimal.Zero, info.RefSalPrice, defaultTaxRatePct, decimal.Zero, true, decimal.NewFromInt(1))
				return &rawPriceLookup{
					PriceSource:  salapi.PriceSourceRefPrice,
					Price:        calc.Price,
					TaxRate:      defaultTaxRatePct,
					PriceWithTax: calc.PriceWithTax,
					CurrencyCode: "CNY",
				}, nil
			}
		}
	}
	return &rawPriceLookup{
		PriceSource:  salapi.PriceSourceManual,
		TaxRate:      defaultTaxRatePct,
		CurrencyCode: "CNY",
	}, nil
}

func (s *Service) queryPriceListHit(ctx context.Context, customerID *uuid.UUID, priceLevel string, itemID uuid.UUID, qty decimal.Decimal, billDate time.Time) *rawPriceLookup {
	defer func() { _ = recover() }()
	db := pgdb.DB(ctx)
	if db == nil {
		return nil
	}
	type hitRow struct {
		BillNo            string
		CurrencyCode      string
		Price             decimal.Decimal
		TaxRate           decimal.Decimal
		PriceWithTax      decimal.Decimal
		FloorPrice        decimal.Decimal
		FloorPriceWithTax decimal.Decimal
	}
	q := db.Table("sal_price_list_item AS i").
		Select("h.bill_no, h.currency_code, i.price, i.tax_rate, i.price_with_tax, i.floor_price, i.floor_price_with_tax").
		Joins("JOIN sal_price_list AS h ON h.id = i.price_list_id AND h.deleted_at IS NULL").
		Where("h.doc_status = ? AND h.closed = ? AND i.closed = ? AND i.item_id = ? AND i.min_qty <= ?", docstate.Approved, false, false, itemID, qty).
		Where("h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?)", billDate, billDate)
	if customerID != nil {
		q = q.Where("h.customer_id = ?", *customerID)
	} else {
		q = q.Where("h.customer_id IS NULL AND h.price_level = ?", priceLevel)
	}
	var row hitRow
	if err := q.Order("i.min_qty DESC, h.effective_from DESC, h.approved_at DESC").Limit(1).Scan(&row).Error; err != nil || row.BillNo == "" {
		return nil
	}
	return &rawPriceLookup{
		SourceBillNo:      row.BillNo,
		Price:             row.Price,
		TaxRate:           row.TaxRate,
		PriceWithTax:      row.PriceWithTax,
		FloorPrice:        row.FloorPrice,
		FloorPriceWithTax: row.FloorPriceWithTax,
		CurrencyCode:      row.CurrencyCode,
	}
}

func (s *Service) queryLastSOPrice(ctx context.Context, customerID, itemID uuid.UUID) *rawPriceLookup {
	defer func() { _ = recover() }()
	db := pgdb.DB(ctx)
	if db == nil {
		return nil
	}
	type hitRow struct {
		BillNo       string
		CurrencyCode string
		Price        decimal.Decimal
		TaxRate      decimal.Decimal
		PriceWithTax decimal.Decimal
	}
	var row hitRow
	err := db.Table("sal_order_item AS i").
		Select("h.bill_no, h.currency_code, i.price, i.tax_rate, i.price_with_tax").
		Joins("JOIN sal_order AS h ON h.id = i.order_id AND h.deleted_at IS NULL").
		Where("h.customer_id = ? AND h.doc_status = ? AND i.item_id = ?", customerID, docstate.Approved, itemID).
		Order("h.bill_date DESC, h.approved_at DESC").
		Limit(1).
		Scan(&row).Error
	if err != nil || row.BillNo == "" {
		return nil
	}
	return &rawPriceLookup{
		PriceSource:  salapi.PriceSourceHistorySO,
		SourceBillNo: row.BillNo,
		Price:        row.Price,
		TaxRate:      row.TaxRate,
		PriceWithTax: row.PriceWithTax,
		CurrencyCode: row.CurrencyCode,
	}
}

// loadFloorPricesBatch 批量查询客户+物料的有效底价（未税），供报价/订单/预览防 N+1 使用。
func (s *Service) loadFloorPricesBatch(ctx context.Context, customerID *uuid.UUID, itemIDs []uuid.UUID, billDate time.Time) map[uuid.UUID]decimal.Decimal {
	res := make(map[uuid.UUID]decimal.Decimal)
	if len(itemIDs) == 0 {
		return res
	}
	defer func() { _ = recover() }()
	db := pgdb.DB(ctx)
	if db == nil {
		return res
	}
	var priceLevel string
	if s.mdm != nil && customerID != nil && *customerID != uuid.Nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, *customerID); err == nil && c != nil {
			priceLevel = strings.TrimSpace(c.PriceLevel)
		}
	}
	type fRow struct {
		ItemID     uuid.UUID
		FloorPrice decimal.Decimal
		IsCustomer bool
	}
	q := db.Table("sal_price_list_item AS i").
		Select("i.item_id, i.floor_price, (h.customer_id IS NOT NULL) AS is_customer").
		Joins("JOIN sal_price_list AS h ON h.id = i.price_list_id AND h.deleted_at IS NULL").
		Where("h.doc_status = ? AND h.closed = ? AND i.item_id IN ? AND i.floor_price > 0", docstate.Approved, false, itemIDs).
		Where("h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?)", billDate, billDate)
	if customerID != nil && *customerID != uuid.Nil && priceLevel != "" {
		q = q.Where("(h.customer_id = ? OR (h.customer_id IS NULL AND h.price_level = ?))", *customerID, priceLevel)
	} else if customerID != nil && *customerID != uuid.Nil {
		q = q.Where("h.customer_id = ?", *customerID)
	} else if priceLevel != "" {
		q = q.Where("h.customer_id IS NULL AND h.price_level = ?", priceLevel)
	} else {
		return res
	}
	var rows []fRow
	if err := q.Order("is_customer DESC, h.effective_from DESC").Scan(&rows).Error; err == nil {
		for _, r := range rows {
			if _, exists := res[r.ItemID]; !exists {
				res[r.ItemID] = r.FloorPrice
			}
		}
	}
	return res
}

// CustomerHistoryPrices 查询该客户近 12 个月对指定物料的已审核成交价走势（供录单弹窗与 WP-18 复用）。
func (s *Service) CustomerHistoryPrices(ctx context.Context, customerID, itemID uuid.UUID, limit int) ([]salapi.HistoryPriceItem, error) {
	if customerID == uuid.Nil || itemID == uuid.Nil {
		return []salapi.HistoryPriceItem{}, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	since := time.Now().AddDate(-1, 0, 0).Truncate(24 * time.Hour)
	type row struct {
		BillNo        string
		BillDate      time.Time
		Qty           decimal.Decimal
		Price         decimal.Decimal
		TaxRate       decimal.Decimal
		PriceWithTax  decimal.Decimal
		AmountWithTax decimal.Decimal
		CurrencyCode  string
	}
	var rows []row
	if err := pgdb.DB(ctx).Table("sal_order_item AS i").
		Select("h.bill_no, h.bill_date, i.qty, i.price, i.tax_rate, i.price_with_tax, i.amount_with_tax, h.currency_code").
		Joins("JOIN sal_order AS h ON h.id = i.order_id AND h.deleted_at IS NULL").
		Where("h.customer_id = ? AND h.doc_status = ? AND i.item_id = ? AND h.bill_date >= ?", customerID, docstate.Approved, itemID, since).
		Order("h.bill_date DESC, h.created_at DESC").
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]salapi.HistoryPriceItem, 0, len(rows))
	for _, r := range rows {
		item := salapi.HistoryPriceItem{
			BillNo:        r.BillNo,
			BillDate:      r.BillDate.Format("2006-01-02"),
			Qty:           r.Qty,
			Price:         decPtr(r.Price),
			TaxRate:       r.TaxRate,
			PriceWithTax:  decPtr(r.PriceWithTax),
			AmountWithTax: decPtr(r.AmountWithTax),
			CurrencyCode:  r.CurrencyCode,
		}
		mask.Apply(ctx, &item)
		out = append(out, item)
	}
	return out, nil
}
