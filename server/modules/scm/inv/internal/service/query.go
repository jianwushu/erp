package service

import (
	"context"
	"errors"
	"strings"
	"time"

	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// --- 查询视图 DTO（含成本脱敏标签） ---

type StockView struct {
	ID                    uuid.UUID        `json:"id"`
	WarehouseID           uuid.UUID        `json:"warehouseId"`
	WhCode                string           `json:"whCode,omitempty"`
	WhName                string           `json:"whName,omitempty"`
	LocationID            uuid.UUID        `json:"locationId"`
	LocCode               string           `json:"locCode,omitempty"`
	LocName               string           `json:"locName,omitempty"`
	ItemID                uuid.UUID        `json:"itemId"`
	ItemCode              string           `json:"itemCode,omitempty"`
	ItemName              string           `json:"itemName,omitempty"`
	Spec                  string           `json:"spec,omitempty"`
	UnitName              string           `json:"unitName,omitempty"`
	CoverFileID           *uuid.UUID       `json:"coverFileId,omitempty"`
	ImageFileIDs          []uuid.UUID      `json:"imageFileIds,omitempty"`
	BatchID               uuid.UUID        `json:"batchId"`
	BatchNo               string           `json:"batchNo,omitempty"`
	ExpiryDate            *time.Time       `json:"expiryDate,omitempty"`
	StockStatus           string           `json:"stockStatus"`
	OnHandQty             decimal.Decimal  `json:"onHandQty"`
	ReservedQty           decimal.Decimal  `json:"reservedQty"`
	AvailableQty          decimal.Decimal  `json:"availableQty"`
	InTransitQty          decimal.Decimal  `json:"inTransitQty"`
	ExpectedInQty         decimal.Decimal  `json:"expectedInQty"`
	ExpectedOutQty        decimal.Decimal  `json:"expectedOutQty"`
	ProjectedAvailableQty decimal.Decimal  `json:"projectedAvailableQty"`
	AvgCost               *decimal.Decimal `json:"avgCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StockAmount           *decimal.Decimal `json:"stockAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AvgCostWithTax        *decimal.Decimal `json:"avgCostWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StockTaxAmount        *decimal.Decimal `json:"stockTaxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StockAmountWithTax    *decimal.Decimal `json:"stockAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	UpdatedAt             time.Time        `json:"updatedAt"`
}

type LedgerView struct {
	ID          uuid.UUID        `json:"id"`
	LedgerNo    string           `json:"ledgerNo"`
	WarehouseID uuid.UUID        `json:"warehouseId"`
	WhName      string           `json:"whName,omitempty"`
	LocationID  uuid.UUID        `json:"locationId"`
	LocCode     string           `json:"locCode,omitempty"`
	LocName     string           `json:"locName,omitempty"`
	ItemID      uuid.UUID        `json:"itemId"`
	ItemCode    string           `json:"itemCode,omitempty"`
	ItemName    string           `json:"itemName,omitempty"`
	BatchID     uuid.UUID        `json:"batchId"`
	StockStatus string           `json:"stockStatus"`
	BillType    string           `json:"billType"`
	BillID      uuid.UUID        `json:"billId"`
	BillNo      string           `json:"billNo"`
	BillLineID  uuid.UUID        `json:"billLineId"`
	PostSeq     int              `json:"postSeq"`
	Direction   string           `json:"direction"`
	Qty         decimal.Decimal  `json:"qty"`
	BeforeQty   decimal.Decimal  `json:"beforeQty"`
	AfterQty    decimal.Decimal  `json:"afterQty"`
	UnitCost        *decimal.Decimal `json:"unitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Amount          *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TaxRate         *decimal.Decimal `json:"taxRate,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	UnitCostWithTax *decimal.Decimal `json:"unitCostWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TaxAmount       *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AmountWithTax   *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostMethod      string           `json:"costMethod"`
	ReversalOf   *uuid.UUID       `json:"reversalOf,omitempty"`
	Remark       string           `json:"remark"`
	PostedAt     time.Time        `json:"postedAt"`
	PostedBy     *uuid.UUID       `json:"postedBy,omitempty"`
	PostedByName string           `json:"postedByName,omitempty"`
}

type SerialTraceResp struct {
	Serial model.InvSerial        `json:"serial"`
	Traces []model.InvSerialTrace `json:"traces"`
}

// StockDetailResp 物料实时库存多维明细聚合响应（库存分布 + 生效中预留占用 + 近期出入库流水）。
type StockDetailResp struct {
	ItemID         uuid.UUID          `json:"itemId"`
	ItemCode       string             `json:"itemCode,omitempty"`
	ItemName       string             `json:"itemName,omitempty"`
	Spec           string             `json:"spec,omitempty"`
	UnitName       string             `json:"unitName,omitempty"`
	CoverFileID    *uuid.UUID         `json:"coverFileId,omitempty"`
	ImageFileIDs   []uuid.UUID        `json:"imageFileIds,omitempty"`
	WarehouseID    *uuid.UUID         `json:"warehouseId,omitempty"`
	TotalOnHand    decimal.Decimal    `json:"totalOnHand"`
	TotalReserved  decimal.Decimal    `json:"totalReserved"`
	TotalAvailable decimal.Decimal    `json:"totalAvailable"`
	TotalInTransit decimal.Decimal    `json:"totalInTransit"`
	Stocks         []StockView        `json:"stocks"`
	Reserves       []model.InvReserve `json:"reserves"`
	Ledgers        []LedgerView       `json:"ledgers"`
}

// --- 查询过滤条件 ---

type StockQuery struct {
	WarehouseID  *uuid.UUID
	ItemID       *uuid.UUID
	LocationID   *uuid.UUID
	BatchID      *uuid.UUID
	StockStatus  string
	OnlyNonZero  bool
	IncludeDraft bool
	Page         int
	PageSize     int
}

type LedgerQuery struct {
	WarehouseID *uuid.UUID
	LocationID  *uuid.UUID
	ItemID      *uuid.UUID
	BatchID     *uuid.UUID
	BillType    string
	BillNo      string
	Direction   string
	DateFrom    *time.Time
	DateTo      *time.Time
	Page        int
	PageSize    int
}

type ReserveQuery struct {
	WarehouseID *uuid.UUID
	ItemID      *uuid.UUID
	BillType    string
	BillNo      string
	Status      string
	PlanTrackNo string
	Page        int
	PageSize    int
}

type BatchQuery struct {
	ItemID   *uuid.UUID
	BatchNo  string
	Status   string
	Page     int
	PageSize int
}

type SerialQuery struct {
	WarehouseID *uuid.UUID
	ItemID      *uuid.UUID
	SerialNo    string
	Status      string
	Page        int
	PageSize    int
}

// NormalizePage 规范化分页参数（默认第 1 页、每页 20 条、最大 200 条）。
func NormalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

// --- Service 只读查询方法 ---

// GetStockDetail 聚合查询指定物料（可选指定仓库）的分仓/分库位/分批次现存明细、生效中预留占用及近期出入库流水。
func (s *Service) GetStockDetail(ctx context.Context, itemID uuid.UUID, warehouseID *uuid.UUID, ledgerLimit int) (*StockDetailResp, error) {
	if itemID == uuid.Nil {
		return nil, httpx.BadRequest("itemId 不能为空")
	}
	if ledgerLimit <= 0 || ledgerLimit > 200 {
		ledgerLimit = 50
	}
	stocks, _, err := s.ListStocks(ctx, StockQuery{
		ItemID:      &itemID,
		WarehouseID: warehouseID,
		OnlyNonZero: true,
		Page:        1,
		PageSize:    200,
	})
	if err != nil {
		return nil, err
	}

	resDB := pgdb.DB(ctx).Model(&model.InvReserve{}).
		Where("item_id = ? AND status IN ?", itemID, []string{"active", "partial"})
	if warehouseID != nil && *warehouseID != uuid.Nil {
		resDB = resDB.Where("warehouse_id = ?", *warehouseID)
	}
	if s.mdm != nil {
		var scopeErr error
		resDB, scopeErr = s.mdm.ApplyWarehouseScope(ctx, resDB, "warehouse_id")
		if scopeErr != nil {
			return nil, scopeErr
		}
	}
	var reserves []model.InvReserve
	if err := resDB.Order("created_at DESC").Limit(200).Find(&reserves).Error; err != nil {
		return nil, err
	}

	ledgers, _, err := s.ListLedgers(ctx, LedgerQuery{
		ItemID:      &itemID,
		WarehouseID: warehouseID,
		Page:        1,
		PageSize:    ledgerLimit,
	})
	if err != nil {
		return nil, err
	}

	resp := &StockDetailResp{
		ItemID:      itemID,
		WarehouseID: warehouseID,
		Stocks:      stocks,
		Reserves:    reserves,
		Ledgers:     ledgers,
	}
	if s.mdm != nil {
		var coverFileID *uuid.UUID
		if infoMap, err := s.mdm.GetItems(ctx, []uuid.UUID{itemID}); err == nil {
			if info, ok := infoMap[itemID]; ok {
				resp.ItemCode = info.ItemCode
				resp.ItemName = info.ItemName
				resp.Spec = info.Spec
				resp.UnitName = info.BaseUnitName
				coverFileID = info.CoverFileID
			}
		}
		var imgs []mdmapi.ItemImageInfo
		if imgMap, err := s.mdm.GetItemImages(ctx, []uuid.UUID{itemID}); err == nil {
			imgs = imgMap[itemID]
		}
		resp.CoverFileID, resp.ImageFileIDs = resolveItemImages(coverFileID, imgs)
	}
	for _, st := range stocks {
		resp.TotalOnHand = resp.TotalOnHand.Add(st.OnHandQty)
		resp.TotalReserved = resp.TotalReserved.Add(st.ReservedQty)
		resp.TotalAvailable = resp.TotalAvailable.Add(st.AvailableQty)
		resp.TotalInTransit = resp.TotalInTransit.Add(st.InTransitQty)
	}
	return resp, nil
}

// resolveItemImages 合并主档封面图与图片表，保证封面图排在首位并去重。
func resolveItemImages(coverFileID *uuid.UUID, imgs []mdmapi.ItemImageInfo) (*uuid.UUID, []uuid.UUID) {
	seen := make(map[uuid.UUID]struct{}, len(imgs)+1)
	fileIDs := make([]uuid.UUID, 0, len(imgs)+1)
	if coverFileID != nil && *coverFileID != uuid.Nil {
		seen[*coverFileID] = struct{}{}
		fileIDs = append(fileIDs, *coverFileID)
	}
	for _, img := range imgs {
		if img.FileID == uuid.Nil {
			continue
		}
		if _, ok := seen[img.FileID]; ok {
			continue
		}
		seen[img.FileID] = struct{}{}
		fileIDs = append(fileIDs, img.FileID)
	}
	if len(fileIDs) == 0 {
		return nil, nil
	}
	cover := fileIDs[0]
	return &cover, fileIDs
}

func (s *Service) ListStocks(ctx context.Context, q StockQuery) ([]StockView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvStock{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.WarehouseID != nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if q.LocationID != nil {
		db = db.Where("location_id = ?", *q.LocationID)
	}
	if q.BatchID != nil {
		db = db.Where("batch_id = ?", *q.BatchID)
	}
	if q.StockStatus != "" {
		db = db.Where("stock_status = ?", q.StockStatus)
	}
	if q.OnlyNonZero {
		db = db.Where("(on_hand_qty <> 0 OR reserved_qty <> 0 OR in_transit_qty <> 0)")
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计库存记录失败", err)
	}

	var rows []model.InvStock
	if err := db.Order("updated_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询实时库存失败", err)
	}

	// 批量补齐主档名称与成本均价
	whIDs := make([]uuid.UUID, 0, len(rows))
	itemIDs := make([]uuid.UUID, 0, len(rows))
	locIDs := make([]uuid.UUID, 0, len(rows))
	whSeen := make(map[uuid.UUID]struct{})
	itemSeen := make(map[uuid.UUID]struct{})
	locSeen := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		if _, ok := whSeen[r.WarehouseID]; !ok {
			whSeen[r.WarehouseID] = struct{}{}
			whIDs = append(whIDs, r.WarehouseID)
		}
		if _, ok := itemSeen[r.ItemID]; !ok {
			itemSeen[r.ItemID] = struct{}{}
			itemIDs = append(itemIDs, r.ItemID)
		}
		if r.LocationID != invapi.ZeroUUID {
			if _, ok := locSeen[r.LocationID]; !ok {
				locSeen[r.LocationID] = struct{}{}
				locIDs = append(locIDs, r.LocationID)
			}
		}
	}

	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo)
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	itemImgMap := make(map[uuid.UUID][]mdmapi.ItemImageInfo)
	locMap := make(map[uuid.UUID]mdmapi.LocationInfo)
	if s.mdm != nil && len(rows) > 0 {
		if m, err := s.mdm.GetWarehouses(ctx, whIDs); err == nil {
			whMap = m
		}
		if m, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
		if m, err := s.mdm.GetItemImages(ctx, itemIDs); err == nil {
			itemImgMap = m
		}
		if len(locIDs) > 0 {
			if m, err := s.mdm.GetLocations(ctx, locIDs); err == nil {
				locMap = m
			}
		}
	}

	costScope := invapi.CostScopeTenant
	if s.bill != nil {
		if v, err := s.bill.GetParam(ctx, "inv.cost.scope"); err == nil && strings.TrimSpace(v) != "" {
			costScope = strings.TrimSpace(v)
		}
	}
	costMap := make(map[CostKey]model.InvCost)
	if len(itemIDs) > 0 {
		var costs []model.InvCost
		if err := pgdb.DB(ctx).Where("item_id IN ?", itemIDs).Find(&costs).Error; err == nil {
			for _, c := range costs {
				costMap[CostKey{ScopeID: c.ScopeID, ItemID: c.ItemID}] = c
			}
		}
	}

	batchIDs := make([]uuid.UUID, 0, len(rows))
	batchSeen := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		if r.BatchID == invapi.ZeroUUID {
			continue
		}
		if _, ok := batchSeen[r.BatchID]; !ok {
			batchSeen[r.BatchID] = struct{}{}
			batchIDs = append(batchIDs, r.BatchID)
		}
	}
	batchMap := make(map[uuid.UUID]model.InvBatch, len(batchIDs))
	if len(batchIDs) > 0 {
		var batches []model.InvBatch
		if err := pgdb.DB(ctx).Where("id IN ?", batchIDs).Find(&batches).Error; err == nil {
			for _, b := range batches {
				batchMap[b.ID] = b
			}
		}
	}

	out := make([]StockView, 0, len(rows))
	for _, r := range rows {
		avail := decimal.Zero
		if r.StockStatus == invapi.StockStatusNormal {
			avail = r.OnHandQty.Sub(r.ReservedQty)
		}
		wh := whMap[r.WarehouseID]
		it := itemMap[r.ItemID]
		loc := locMap[r.LocationID]
		expIn := decimal.Zero
		expOut := decimal.Zero
		projAvail := avail

		ck := CostKey{ScopeID: ResolveCostScopeID(costScope, r.WarehouseID), ItemID: r.ItemID}
		var avgCostPtr, amtPtr, avgCostWithTaxPtr, taxAmtPtr, amtWithTaxPtr *decimal.Decimal
		if c, ok := costMap[ck]; ok {
			var avg, avgWithTax decimal.Decimal
			curAmtWithTax := c.AmountWithTax
			curLastUCWithTax := c.LastUnitCostWithTax
			if curAmtWithTax.IsZero() && c.Amount.IsPositive() {
				curAmtWithTax = c.Amount
				curLastUCWithTax = c.LastUnitCost
			}
			if c.Qty.IsPositive() {
				avg = money.RoundPrice(c.Amount.Div(c.Qty))
				avgWithTax = money.RoundPrice(curAmtWithTax.Div(c.Qty))
			} else {
				avg = c.LastUnitCost
				avgWithTax = curLastUCWithTax
			}
			amt := money.RoundAmount(r.OnHandQty.Mul(avg))
			amtWithTax := money.RoundAmount(r.OnHandQty.Mul(avgWithTax))
			taxAmt := amtWithTax.Sub(amt)
			avgCostPtr = &avg
			amtPtr = &amt
			avgCostWithTaxPtr = &avgWithTax
			taxAmtPtr = &taxAmt
			amtWithTaxPtr = &amtWithTax
		}

		var batchNo string
		var expiryDate *time.Time
		if r.BatchID != invapi.ZeroUUID {
			if b, ok := batchMap[r.BatchID]; ok {
				batchNo = b.BatchNo
				expiryDate = b.ExpiryDate
			}
		}

		coverFileID, imageFileIDs := resolveItemImages(it.CoverFileID, itemImgMap[r.ItemID])

		out = append(out, StockView{
			ID:                    r.ID,
			WarehouseID:           r.WarehouseID,
			WhCode:                wh.WhCode,
			WhName:                wh.WhName,
			LocationID:            r.LocationID,
			LocCode:               loc.LocCode,
			LocName:               loc.LocName,
			ItemID:                r.ItemID,
			ItemCode:              it.ItemCode,
			ItemName:              it.ItemName,
			Spec:                  it.Spec,
			UnitName:              it.BaseUnitName,
			CoverFileID:           coverFileID,
			ImageFileIDs:          imageFileIDs,
			BatchID:               r.BatchID,
			BatchNo:               batchNo,
			ExpiryDate:            expiryDate,
			StockStatus:           r.StockStatus,
			OnHandQty:             r.OnHandQty,
			ReservedQty:           r.ReservedQty,
			AvailableQty:          avail,
			InTransitQty:          r.InTransitQty,
			ExpectedInQty:         expIn,
			ExpectedOutQty:        expOut,
			ProjectedAvailableQty: projAvail,
			AvgCost:               avgCostPtr,
			StockAmount:           amtPtr,
			AvgCostWithTax:        avgCostWithTaxPtr,
			StockTaxAmount:        taxAmtPtr,
			StockAmountWithTax:    amtWithTaxPtr,
			UpdatedAt:             r.UpdatedAt,
		})
	}

	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) ListLedgers(ctx context.Context, q LedgerQuery) ([]LedgerView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvLedger{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.WarehouseID != nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if q.LocationID != nil {
		db = db.Where("location_id = ?", *q.LocationID)
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if q.BatchID != nil {
		db = db.Where("batch_id = ?", *q.BatchID)
	}
	if q.BillType != "" {
		db = db.Where("bill_type = ?", q.BillType)
	}
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.Direction != "" {
		db = db.Where("direction = ?", q.Direction)
	}
	if q.DateFrom != nil {
		db = db.Where("posted_at >= ?", *q.DateFrom)
	}
	if q.DateTo != nil {
		db = db.Where("posted_at <= ?", *q.DateTo)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计库存流水失败", err)
	}

	var rows []model.InvLedger
	if err := db.Order("posted_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询库存流水失败", err)
	}

	whIDs := make([]uuid.UUID, 0, len(rows))
	itemIDs := make([]uuid.UUID, 0, len(rows))
	locIDs := make([]uuid.UUID, 0, len(rows))
	whSeen := make(map[uuid.UUID]struct{})
	itemSeen := make(map[uuid.UUID]struct{})
	locSeen := make(map[uuid.UUID]struct{})
	var userIDs []uuid.UUID
	for _, r := range rows {
		if _, ok := whSeen[r.WarehouseID]; !ok {
			whSeen[r.WarehouseID] = struct{}{}
			whIDs = append(whIDs, r.WarehouseID)
		}
		if _, ok := itemSeen[r.ItemID]; !ok {
			itemSeen[r.ItemID] = struct{}{}
			itemIDs = append(itemIDs, r.ItemID)
		}
		if r.LocationID != invapi.ZeroUUID {
			if _, ok := locSeen[r.LocationID]; !ok {
				locSeen[r.LocationID] = struct{}{}
				locIDs = append(locIDs, r.LocationID)
			}
		}
		if r.PostedBy != nil && *r.PostedBy != uuid.Nil {
			userIDs = append(userIDs, *r.PostedBy)
		}
	}

	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo)
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	locMap := make(map[uuid.UUID]mdmapi.LocationInfo)
	if s.mdm != nil && len(rows) > 0 {
		if m, err := s.mdm.GetWarehouses(ctx, whIDs); err == nil {
			whMap = m
		}
		if m, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
		if len(locIDs) > 0 {
			if m, err := s.mdm.GetLocations(ctx, locIDs); err == nil {
				locMap = m
			}
		}
	}
	userMap := make(map[uuid.UUID]auditmeta.UserOption)
	if len(userIDs) > 0 {
		userMap, _ = auditmeta.ResolveUserDeptMaps(ctx, userIDs, nil)
	}

	out := make([]LedgerView, 0, len(rows))
	for _, r := range rows {
		uc := r.UnitCost
		amt := r.Amount
		tr := r.TaxRate
		ucwt := r.UnitCostWithTax
		ta := r.TaxAmount
		awt := r.AmountWithTax
		if awt.IsZero() && amt.IsPositive() {
			awt = amt
			ucwt = uc
		}
		wh := whMap[r.WarehouseID]
		it := itemMap[r.ItemID]
		loc := locMap[r.LocationID]
		postedByName := ""
		if r.PostedBy != nil {
			if u, ok := userMap[*r.PostedBy]; ok {
				postedByName = strings.TrimSpace(u.Nickname)
				if postedByName == "" {
					postedByName = u.Username
				}
			}
		}
		out = append(out, LedgerView{
			ID:          r.ID,
			LedgerNo:    r.LedgerNo,
			WarehouseID: r.WarehouseID,
			WhName:      wh.WhName,
			LocationID:  r.LocationID,
			LocCode:     loc.LocCode,
			LocName:     loc.LocName,
			ItemID:      r.ItemID,
			ItemCode:    it.ItemCode,
			ItemName:    it.ItemName,
			BatchID:     r.BatchID,
			StockStatus: r.StockStatus,
			BillType:    r.BillType,
			BillID:      r.BillID,
			BillNo:      r.BillNo,
			BillLineID:  r.BillLineID,
			PostSeq:     r.PostSeq,
			Direction:   r.Direction,
			Qty:         r.Qty,
			BeforeQty:   r.BeforeQty,
			AfterQty:    r.AfterQty,
			UnitCost:        &uc,
			Amount:          &amt,
			TaxRate:         &tr,
			UnitCostWithTax: &ucwt,
			TaxAmount:       &ta,
			AmountWithTax:   &awt,
			CostMethod:      r.CostMethod,
			ReversalOf:   r.ReversalOf,
			Remark:       r.Remark,
			PostedAt:     r.PostedAt,
			PostedBy:     r.PostedBy,
			PostedByName: postedByName,
		})
	}

	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) ListReserves(ctx context.Context, q ReserveQuery) ([]model.InvReserve, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvReserve{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.WarehouseID != nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if q.BillType != "" {
		db = db.Where("bill_type = ?", q.BillType)
	}
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.PlanTrackNo != "" {
		db = db.Where("plan_track_no = ?", q.PlanTrackNo)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计库存预留失败", err)
	}
	var rows []model.InvReserve
	if err := db.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询库存预留失败", err)
	}
	return rows, total, nil
}

func (s *Service) ListBatches(ctx context.Context, q BatchQuery) ([]model.InvBatch, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvBatch{})
	if s.mdm != nil {
		scope, err := s.mdm.UserWarehouses(ctx)
		if err != nil {
			return nil, 0, err
		}
		if !scope.All {
			if len(scope.WarehouseIDs) == 0 {
				return []model.InvBatch{}, 0, nil
			}
			db = db.Where(
				"EXISTS (SELECT 1 FROM inv_stock st WHERE st.batch_id = inv_batch.id AND st.warehouse_id IN ?) OR EXISTS (SELECT 1 FROM inv_ledger lg WHERE lg.batch_id = inv_batch.id AND lg.warehouse_id IN ?)",
				scope.WarehouseIDs, scope.WarehouseIDs,
			)
		}
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if q.BatchNo != "" {
		db = db.Where("batch_no ILIKE ?", "%"+q.BatchNo+"%")
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计批次档案失败", err)
	}
	var rows []model.InvBatch
	if err := db.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询批次档案失败", err)
	}
	return rows, total, nil
}

func (s *Service) ListSerials(ctx context.Context, q SerialQuery) ([]model.InvSerial, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvSerial{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.WarehouseID != nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if q.SerialNo != "" {
		db = db.Where("serial_no ILIKE ?", "%"+q.SerialNo+"%")
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计序列号失败", err)
	}
	var rows []model.InvSerial
	if err := db.Order("updated_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询序列号失败", err)
	}
	return rows, total, nil
}

func (s *Service) GetSerialTrace(ctx context.Context, serialNo string) (*SerialTraceResp, error) {
	sn := strings.TrimSpace(serialNo)
	if sn == "" {
		return nil, httpx.BadRequest("序列号不能为空")
	}
	var ser model.InvSerial
	if err := pgdb.DB(ctx).Where("serial_no = ?", sn).First(&ser).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("序列号不存在")
		}
		return nil, httpx.Internal("查询序列号失败", err)
	}
	if s.mdm != nil && ser.WarehouseID != uuid.Nil {
		allowed, err := s.mdm.AllowsWarehouse(ctx, ser.WarehouseID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, httpx.Forbidden("当前用户无权查看该仓库序列号")
		}
	}
	var traces []model.InvSerialTrace
	if err := pgdb.DB(ctx).Where("serial_id = ?", ser.ID).
		Order("occurred_at ASC, id ASC").Find(&traces).Error; err != nil {
		return nil, httpx.Internal("查询序列号追踪流水失败", err)
	}
	return &SerialTraceResp{
		Serial: ser,
		Traces: traces,
	}, nil
}
