package service

import (
	"context"
	"strings"
	"sync"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mdm/internal/types"
	"base-admin/modules/erp/mdm/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
)

const (
	defaultItemOptionLimit = 200
	maxItemOptionLimit     = 500
)

// ListActiveItems 返回启用中的物料精简只读选项（参考价按 L5 权限自动脱敏）。
func (s *Service) ListActiveItems(ctx context.Context, keyword string, limit int) ([]mdmapi.ItemOption, error) {
	if limit <= 0 {
		limit = defaultItemOptionLimit
	} else if limit > maxItemOptionLimit {
		limit = maxItemOptionLimit
	}
	rows, err := s.queryActiveItems(ctx, keyword, 0, limit)
	if err != nil {
		return nil, err
	}
	return s.hydrateItemOptions(ctx, rows), nil
}

// PageActiveItems 分页检索启用中的物料精简只读选项（支持关键词搜索 + 增量下拉加载，参考价按 L5 自动脱敏）。
func (s *Service) PageActiveItems(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.ItemOption, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	} else if pageSize > 100 {
		pageSize = 100
	}
	db := pgdb.DB(ctx).Model(&model.Item{}).Where("status = ?", "active")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("item_code ILIKE ? OR item_name ILIKE ? OR spec ILIKE ? OR model ILIKE ?", like, like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return make([]mdmapi.ItemOption, 0), 0, nil
	}
	rows, err := s.queryActiveItems(ctx, keyword, (page-1)*pageSize, pageSize)
	if err != nil {
		return nil, 0, err
	}
	return s.hydrateItemOptions(ctx, rows), total, nil
}

func (s *Service) queryActiveItems(ctx context.Context, keyword string, offset, limit int) ([]model.Item, error) {
	db := pgdb.DB(ctx).Model(&model.Item{}).Where("status = ?", "active")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("item_code ILIKE ? OR item_name ILIKE ? OR spec ILIKE ? OR model ILIKE ?", like, like, like, like)
	}
	var rows []model.Item
	if err := db.Select(
		"id", "item_code", "item_name", "spec", "model", "item_type", "need_stock", "supply_type",
		"category_id", "base_unit_id", "track_mode", "enable_expiry", "shelf_life_days", "need_inspect", "lead_time_days",
		"default_tax_rate_id", "default_wh_id", "cover_file_id", "ref_pur_price", "ref_sal_price",
	).
		Order("item_code ASC").
		Offset(offset).
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) hydrateItemOptions(ctx context.Context, rows []model.Item) []mdmapi.ItemOption {
	if len(rows) == 0 {
		return make([]mdmapi.ItemOption, 0)
	}
	unitMap := make(map[uuid.UUID]string)
	var units []model.Unit
	if err := pgdb.DB(ctx).Model(&model.Unit{}).Select("id", "unit_name").Find(&units).Error; err == nil {
		for _, u := range units {
			unitMap[u.ID] = u.UnitName
		}
	}
	// 对 cover_file_id 为空的物料，兜底取 mdm_item_image 的首张图
	fallbackCover := make(map[uuid.UUID]uuid.UUID)
	var missingCoverIDs []uuid.UUID
	for _, r := range rows {
		if r.CoverFileID == nil || *r.CoverFileID == uuid.Nil {
			missingCoverIDs = append(missingCoverIDs, r.ID)
		}
	}
	if len(missingCoverIDs) > 0 {
		var imgs []model.ItemImage
		if err := pgdb.DB(ctx).
			Select("item_id", "file_id").
			Where("item_id IN ?", missingCoverIDs).
			Order("is_cover DESC, sort ASC, created_at ASC").
			Find(&imgs).Error; err == nil {
			for _, img := range imgs {
				if _, exists := fallbackCover[img.ItemID]; !exists {
					fallbackCover[img.ItemID] = img.FileID
				}
			}
		}
	}
	// 批量加载返回物料的辅助计量单位，支持业务单据多单位切换（不跨模块查 mdm:item:list）
	uomMap := make(map[uuid.UUID][]mdmapi.ItemUomOption)
	allIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		allIDs = append(allIDs, r.ID)
	}
	var uomRows []model.ItemUom
	if err := pgdb.DB(ctx).Where("item_id IN ?", allIDs).Order("is_pur_default DESC, conversion_rate ASC").Find(&uomRows).Error; err == nil {
		for _, u := range uomRows {
			uomMap[u.ItemID] = append(uomMap[u.ItemID], mdmapi.ItemUomOption{
				UnitID:         u.UnitID,
				UnitName:       unitMap[u.UnitID],
				ConversionRate: u.ConversionRate,
				IsPurDefault:   u.IsPurDefault,
				IsSalDefault:   u.IsSalDefault,
			})
		}
	}
	out := make([]mdmapi.ItemOption, 0, len(rows))
	for _, r := range rows {
		purP := r.RefPurPrice
		salP := r.RefSalPrice
		coverID := r.CoverFileID
		if coverID == nil || *coverID == uuid.Nil {
			if fid, ok := fallbackCover[r.ID]; ok {
				cp := fid
				coverID = &cp
			}
		}
		out = append(out, mdmapi.ItemOption{
			ID:               r.ID,
			ItemCode:         r.ItemCode,
			ItemName:         r.ItemName,
			Spec:             r.Spec,
			Model:            r.Model,
			ItemType:         r.ItemType,
			NeedStock:        r.NeedStock,
			SupplyType:       r.SupplyType,
			CategoryID:       r.CategoryID,
			BaseUnitID:       r.BaseUnitID,
			BaseUnitName:     unitMap[r.BaseUnitID],
			Uoms:             uomMap[r.ID],
			TrackMode:        r.TrackMode,
			EnableExpiry:     r.EnableExpiry,
			ShelfLifeDays:    r.ShelfLifeDays,
			NeedInspect:      r.NeedInspect,
			LeadTimeDays:     r.LeadTimeDays,
			DefaultTaxRateID: r.DefaultTaxRateID,
			DefaultWhID:      r.DefaultWhID,
			CoverFileID:      coverID,
			RefPurPrice:      &purP,
			RefSalPrice:      &salP,
		})
	}
	mask.Apply(ctx, &out)
	return out
}

// ListActiveCategories 返回启用中的物料分类精简只读选项。
func (s *Service) ListActiveCategories(ctx context.Context) ([]mdmapi.CategoryOption, error) {
	var rows []model.Category
	if err := pgdb.DB(ctx).Model(&model.Category{}).
		Select("id", "parent_id", "ancestors", "cat_code", "cat_name", "date_fmt", "seq_len", "reset_policy", "allow_gap", "use_global_seq", "sort").
		Where("status = ?", "active").
		Order("sort ASC, cat_code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	if err := s.fillCategoryCodePrefixes(ctx, rows); err != nil {
		return nil, err
	}
	allCat := findAllCategoryInSlice(rows)
	if allCat == nil {
		for _, r := range rows {
			if r.UseGlobalSeq {
				if dbAll, err := s.findGlobalSeqCategory(ctx); err == nil {
					allCat = dbAll
				}
				break
			}
		}
	}
	out := make([]mdmapi.CategoryOption, 0, len(rows))
	for _, r := range rows {
		// 编码为 ALL 的全局流水号基准分类不作为业务下拉选项暴露
		if strings.EqualFold(strings.TrimSpace(r.CatCode), GlobalSeqCategoryCode) {
			continue
		}
		seqLen := effectiveCategorySeqLen(r, allCat)
		out = append(out, mdmapi.CategoryOption{
			ID:           r.ID,
			ParentID:     r.ParentID,
			CatCode:      r.CatCode,
			CatName:      r.CatName,
			CodePrefix:   r.CodePrefix,
			DateFmt:      r.DateFmt,
			SeqLen:       seqLen,
			ResetPolicy:  r.ResetPolicy,
			AllowGap:     r.AllowGap,
			UseGlobalSeq: r.UseGlobalSeq,
		})
	}
	return out, nil
}

// ListActiveLocations 返回启用中的库位精简只读选项（强制应用 L4 仓库数据权限过滤）。
func (s *Service) ListActiveLocations(ctx context.Context, warehouseID *uuid.UUID) ([]mdmapi.LocationOption, error) {
	db := pgdb.DB(ctx).Model(&model.Location{}).
		Select("id", "warehouse_id", "loc_code", "loc_name").
		Where("status = ?", "active")
	if warehouseID != nil && *warehouseID != uuid.Nil {
		allowed, err := s.AllowsWarehouse(ctx, *warehouseID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return []mdmapi.LocationOption{}, nil
		}
		db = db.Where("warehouse_id = ?", *warehouseID)
	} else {
		var err error
		db, err = s.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, err
		}
	}
	var rows []model.Location
	if err := db.Order("loc_code ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.LocationOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.LocationOption{
			ID:          r.ID,
			WarehouseID: r.WarehouseID,
			LocCode:     r.LocCode,
			LocName:     r.LocName,
		})
	}
	return out, nil
}

// ListActiveBomsByParent 返回指定产成品已审核生效的 BOM 精简只读选项（供生产订单选 BOM，无需 mdm:bom:list 权限）。
func (s *Service) ListActiveBomsByParent(ctx context.Context, parentItemID uuid.UUID) ([]mdmapi.BomSummary, error) {
	var rows []model.Bom
	if err := pgdb.DB(ctx).Model(&model.Bom{}).
		Where("parent_item_id = ? AND doc_status = ?", parentItemID, "approved").
		Order("is_default DESC, version DESC, created_at DESC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.BomSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.BomSummary{
			ID:           r.ID,
			BomCode:      r.BomCode,
			ParentItemID: r.ParentItemID,
			BomName:      r.BomName,
			BomType:      r.BomType,
			Version:      r.Version,
			IsDefault:    r.IsDefault,
			BaseQty:      r.BaseQty,
			DocStatus:    r.DocStatus,
			CoverFileID:  r.CoverFileID,
		})
	}
	return out, nil
}

// GetMdmOptions 返回 MDM 基础资料各子页面所需的精简只读下拉（不含敏感联系人/银行列，参考价自动脱敏，仓库库位遵循 L4 权限）。
// 支持通过 includes 按需裁剪（可选值：categories,units,taxRates,currencies,paymentTerms,warehouses,locations,items）；
// 未传入 includes 时默认返回全量以保持向后兼容，并使用 sync.WaitGroup 并发查库。
func (s *Service) GetMdmOptions(ctx context.Context, includes ...string) (*types.MdmOptionsResp, error) {
	want := make(map[string]bool)
	for _, raw := range includes {
		for _, part := range strings.Split(raw, ",") {
			if k := strings.TrimSpace(part); k != "" {
				want[k] = true
			}
		}
	}
	all := len(want) == 0
	need := func(key string) bool { return all || want[key] }

	res := &types.MdmOptionsResp{
		Categories:   make([]mdmapi.CategoryOption, 0),
		Units:        make([]types.UnitOption, 0),
		TaxRates:     make([]mdmapi.TaxRateInfo, 0),
		Currencies:   make([]mdmapi.CurrencyInfo, 0),
		PaymentTerms: make([]mdmapi.PaymentTermOption, 0),
		Warehouses:   make([]mdmapi.WarehouseInfo, 0),
		Locations:    make([]mdmapi.LocationOption, 0),
		Items:        make([]mdmapi.ItemOption, 0),
	}

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	if need("categories") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.ListActiveCategories(ctx)
			if err != nil {
				recordErr(err)
				return
			}
			res.Categories = v
		}()
	}
	if need("units") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var unitRows []model.Unit
			if err := pgdb.DB(ctx).Model(&model.Unit{}).
				Select("id", "unit_code", "unit_name", "precision", "status").
				Where("status = ?", "active").
				Order("unit_code ASC").
				Find(&unitRows).Error; err != nil {
				recordErr(err)
				return
			}
			units := make([]types.UnitOption, 0, len(unitRows))
			for _, u := range unitRows {
				units = append(units, types.UnitOption{
					ID:        u.ID,
					UnitCode:  u.UnitCode,
					UnitName:  u.UnitName,
					Precision: u.Precision,
					Status:    u.Status,
				})
			}
			res.Units = units
		}()
	}
	if need("taxRates") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.ListActiveTaxRates(ctx)
			if err != nil {
				recordErr(err)
				return
			}
			res.TaxRates = v
		}()
	}
	if need("currencies") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.ListActiveCurrencies(ctx)
			if err != nil {
				recordErr(err)
				return
			}
			res.Currencies = v
		}()
	}
	if need("paymentTerms") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.ListActivePaymentTerms(ctx)
			if err != nil {
				recordErr(err)
				return
			}
			res.PaymentTerms = v
		}()
	}
	if need("warehouses") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.ListActiveWarehouses(ctx)
			if err != nil {
				recordErr(err)
				return
			}
			res.Warehouses = v
		}()
	}
	if need("locations") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.ListActiveLocations(ctx, nil)
			if err != nil {
				recordErr(err)
				return
			}
			res.Locations = v
		}()
	}
	if need("items") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.ListActiveItems(ctx, "", maxItemOptionLimit)
			if err != nil {
				recordErr(err)
				return
			}
			res.Items = v
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return res, nil
}
