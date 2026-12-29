package service

import (
	"context"
	"errors"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/uom"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ItemUomResp 物料辅助单位响应 DTO。
type ItemUomResp struct {
	ID             uuid.UUID       `json:"id"`
	ItemID         uuid.UUID       `json:"itemId"`
	UnitID         uuid.UUID       `json:"unitId"`
	UnitCode       string          `json:"unitCode,omitempty"`
	UnitName       string          `json:"unitName,omitempty"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	Barcode        string          `json:"barcode"`
	IsPurDefault   bool            `json:"isPurDefault"`
	IsSalDefault   bool            `json:"isSalDefault"`
}

// ItemImageResp 物料图片响应 DTO。
type ItemImageResp struct {
	ID      uuid.UUID `json:"id"`
	ItemID  uuid.UUID `json:"itemId"`
	FileID  uuid.UUID `json:"fileId"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

// ItemResp 物料主档响应 DTO（接入 erpkit/mask 字段脱敏）。
type ItemResp struct {
	ID                uuid.UUID        `json:"id"`
	ItemCode          string           `json:"itemCode"`
	ItemName          string           `json:"itemName"`
	Spec              string           `json:"spec"`
	Model             string           `json:"model"`
	Barcode           string           `json:"barcode"`
	CategoryID        *uuid.UUID       `json:"categoryId,omitempty"`
	CategoryName      string           `json:"categoryName,omitempty"`
	ItemType          string           `json:"itemType"`
	NeedStock         bool             `json:"needStock"`
	SupplyType        string           `json:"supplyType"`
	BaseUnitID        uuid.UUID        `json:"baseUnitId"`
	BaseUnitCode      string           `json:"baseUnitCode,omitempty"`
	BaseUnitName      string           `json:"baseUnitName,omitempty"`
	BaseUnitPrecision int16            `json:"baseUnitPrecision"`
	TrackMode         string           `json:"trackMode"`
	EnableExpiry      bool             `json:"enableExpiry"`
	ShelfLifeDays     int              `json:"shelfLifeDays"`
	NeedInspect       bool             `json:"needInspect"`
	SafetyStock       decimal.Decimal  `json:"safetyStock"`
	MinStock          decimal.Decimal  `json:"minStock"`
	MaxStock          decimal.Decimal  `json:"maxStock"`
	LeadTimeDays      int              `json:"leadTimeDays"`
	RefPurPrice       *decimal.Decimal `json:"refPurPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	RefSalPrice       *decimal.Decimal `json:"refSalPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	StdCost           *decimal.Decimal `json:"stdCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StdLaborCost      *decimal.Decimal `json:"stdLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StdOverheadCost   *decimal.Decimal `json:"stdOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	DefaultTaxRateID  *uuid.UUID       `json:"defaultTaxRateId,omitempty"`
	DefaultWhID       *uuid.UUID       `json:"defaultWhId,omitempty"`
	CoverFileID       *uuid.UUID       `json:"coverFileId,omitempty"`
	ExtAttrs          model.JSONMap    `json:"extAttrs"`
	Status            string           `json:"status"`
	Remark            string           `json:"remark"`
	BomCount          int              `json:"bomCount"`
	DefaultBomID      *uuid.UUID       `json:"defaultBomId,omitempty"`
	DefaultBomCode    string           `json:"defaultBomCode,omitempty"`
	DefaultBomVersion string           `json:"defaultBomVersion,omitempty"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
	Uoms              []ItemUomResp    `json:"uoms,omitempty"`
	Images            []ItemImageResp  `json:"images,omitempty"`
}

type SaveItemUomReq struct {
	UnitID         uuid.UUID       `json:"unitId" binding:"required"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	Barcode        string          `json:"barcode"`
	IsPurDefault   bool            `json:"isPurDefault"`
	IsSalDefault   bool            `json:"isSalDefault"`
}

type SaveItemImageReq struct {
	FileID  uuid.UUID `json:"fileId" binding:"required"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

type SaveItemReq struct {
	ItemCode         string             `json:"itemCode"`
	ItemName         string             `json:"itemName" binding:"required"`
	Spec             string             `json:"spec"`
	Model            string             `json:"model"`
	Barcode          string             `json:"barcode"`
	CategoryID       *uuid.UUID         `json:"categoryId"`
	ItemType         string             `json:"itemType"`
	NeedStock        *bool              `json:"needStock"`
	SupplyType       string             `json:"supplyType"`
	BaseUnitID       uuid.UUID          `json:"baseUnitId" binding:"required"`
	TrackMode        string             `json:"trackMode"`
	EnableExpiry     bool               `json:"enableExpiry"`
	ShelfLifeDays    int                `json:"shelfLifeDays"`
	NeedInspect      bool               `json:"needInspect"`
	SafetyStock      decimal.Decimal    `json:"safetyStock"`
	MinStock         decimal.Decimal    `json:"minStock"`
	MaxStock         decimal.Decimal    `json:"maxStock"`
	LeadTimeDays     int                `json:"leadTimeDays"`
	RefPurPrice      decimal.Decimal    `json:"refPurPrice"`
	RefSalPrice      decimal.Decimal    `json:"refSalPrice"`
	StdCost          decimal.Decimal    `json:"stdCost"`
	StdLaborCost     decimal.Decimal    `json:"stdLaborCost"`
	StdOverheadCost  decimal.Decimal    `json:"stdOverheadCost"`
	DefaultTaxRateID *uuid.UUID         `json:"defaultTaxRateId"`
	DefaultWhID      *uuid.UUID         `json:"defaultWhId"`
	CoverFileID      *uuid.UUID         `json:"coverFileId"`
	ExtAttrs         model.JSONMap      `json:"extAttrs"`
	Status           string             `json:"status"`
	Remark           string             `json:"remark"`
	Uoms             []SaveItemUomReq   `json:"uoms"`
	Images           []SaveItemImageReq `json:"images"`
}

type ItemListQuery struct {
	httpx.PageQuery
	Keyword    string `form:"keyword"`
	CategoryID string `form:"categoryId"`
	ItemType    string `form:"itemType"`
	SupplyType  string `form:"supplyType"`
	NeedInspect string `form:"needInspect"`
	Status      string `form:"status"`
}

func buildItemResp(it model.Item, catNames map[uuid.UUID]string, units map[uuid.UUID]model.Unit) ItemResp {
	resp := ItemResp{
		ID:               it.ID,
		ItemCode:         it.ItemCode,
		ItemName:         it.ItemName,
		Spec:             it.Spec,
		Model:            it.Model,
		Barcode:          it.Barcode,
		CategoryID:       it.CategoryID,
		ItemType:         it.ItemType,
		NeedStock:        it.NeedStock,
		SupplyType:       it.SupplyType,
		BaseUnitID:       it.BaseUnitID,
		TrackMode:        it.TrackMode,
		EnableExpiry:     it.EnableExpiry,
		ShelfLifeDays:    it.ShelfLifeDays,
		NeedInspect:      it.NeedInspect,
		SafetyStock:      it.SafetyStock,
		MinStock:         it.MinStock,
		MaxStock:         it.MaxStock,
		LeadTimeDays:     it.LeadTimeDays,
		RefPurPrice:      decPtr(it.RefPurPrice),
		RefSalPrice:      decPtr(it.RefSalPrice),
		StdCost:          decPtr(it.StdCost),
		StdLaborCost:     decPtr(it.StdLaborCost),
		StdOverheadCost:  decPtr(it.StdOverheadCost),
		DefaultTaxRateID: it.DefaultTaxRateID,
		DefaultWhID:      it.DefaultWhID,
		CoverFileID:      it.CoverFileID,
		ExtAttrs:         it.ExtAttrs,
		Status:           it.Status,
		Remark:           it.Remark,
		CreatedAt:        it.CreatedAt,
		UpdatedAt:        it.UpdatedAt,
	}
	if resp.ExtAttrs == nil {
		resp.ExtAttrs = model.JSONMap{}
	}
	if it.CategoryID != nil {
		resp.CategoryName = catNames[*it.CategoryID]
	}
	if u, ok := units[it.BaseUnitID]; ok {
		resp.BaseUnitCode = u.UnitCode
		resp.BaseUnitName = u.UnitName
		resp.BaseUnitPrecision = u.Precision
	}
	return resp
}

func (s *Service) ListItems(ctx context.Context, q ItemListQuery) (httpx.PageResult[ItemResp], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.Item{})

	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("item_code ILIKE ? OR item_name ILIKE ? OR spec ILIKE ? OR model ILIKE ? OR barcode ILIKE ?", like, like, like, like, like)
	}
	if cidRaw := strings.TrimSpace(q.CategoryID); cidRaw != "" {
		cid, err := uuid.Parse(cidRaw)
		if err != nil {
			return httpx.PageResult[ItemResp]{}, httpx.BadRequest("categoryId 格式无效")
		}
		db = db.Where("category_id IN (SELECT id FROM mdm_category WHERE deleted_at IS NULL AND (id = ? OR ancestors @> ARRAY[?::uuid]))", cid, cid)
	}
	if it := strings.TrimSpace(q.ItemType); it != "" {
		db = db.Where("item_type = ?", it)
	}
	if st := strings.TrimSpace(q.SupplyType); st != "" {
		db = db.Where("supply_type = ?", st)
	}
	if ni := strings.ToLower(strings.TrimSpace(q.NeedInspect)); ni == "true" || ni == "false" {
		db = db.Where("need_inspect = ?", ni == "true")
	}
	if status := strings.TrimSpace(q.Status); status != "" {
		db = db.Where("status = ?", status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[ItemResp]{}, err
	}

	var items []model.Item
	if err := db.Order("created_at DESC, item_code ASC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return httpx.PageResult[ItemResp]{}, err
	}

	catIDs := make([]uuid.UUID, 0, len(items))
	unitIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		if it.CategoryID != nil {
			catIDs = append(catIDs, *it.CategoryID)
		}
		unitIDs = append(unitIDs, it.BaseUnitID)
	}

	catNames := s.loadCategoryNames(ctx, catIDs)
	units := s.LoadUnitMap(ctx, unitIDs)
	itemIDs := make([]uuid.UUID, len(items))
	for i, it := range items {
		itemIDs[i] = it.ID
	}
	bomSummaries := s.loadItemBomSummaries(ctx, itemIDs)

	res := make([]ItemResp, len(items))
	for i, it := range items {
		row := buildItemResp(it, catNames, units)
		if bs, ok := bomSummaries[it.ID]; ok {
			row.BomCount = bs.BomCount
			row.DefaultBomID = bs.DefaultBomID
			row.DefaultBomCode = bs.DefaultBomCode
			row.DefaultBomVersion = bs.DefaultBomVersion
		}
		res[i] = row
	}
	mask.Apply(ctx, res)
	return httpx.PageResult[ItemResp]{List: res, Total: total}, nil
}

func (s *Service) GetItemDetail(ctx context.Context, id uuid.UUID) (*ItemResp, error) {
	var it model.Item
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&it).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.itemNotFound")
		}
		return nil, err
	}

	var uoms []model.ItemUom
	if err := pgdb.DB(ctx).Where("item_id = ?", id).Order("created_at ASC").Find(&uoms).Error; err != nil {
		return nil, err
	}
	var images []model.ItemImage
	if err := pgdb.DB(ctx).Where("item_id = ?", id).Order("is_cover DESC, sort ASC, created_at ASC").Find(&images).Error; err != nil {
		return nil, err
	}

	unitIDs := []uuid.UUID{it.BaseUnitID}
	for _, u := range uoms {
		unitIDs = append(unitIDs, u.UnitID)
	}
	var catIDs []uuid.UUID
	if it.CategoryID != nil {
		catIDs = append(catIDs, *it.CategoryID)
	}
	catNames := s.loadCategoryNames(ctx, catIDs)
	units := s.LoadUnitMap(ctx, unitIDs)

	resp := buildItemResp(it, catNames, units)
	if bs, ok := s.loadItemBomSummaries(ctx, []uuid.UUID{it.ID})[it.ID]; ok {
		resp.BomCount = bs.BomCount
		resp.DefaultBomID = bs.DefaultBomID
		resp.DefaultBomCode = bs.DefaultBomCode
		resp.DefaultBomVersion = bs.DefaultBomVersion
	}
	resp.Uoms = make([]ItemUomResp, len(uoms))
	for i, u := range uoms {
		ur := ItemUomResp{
			ID:             u.ID,
			ItemID:         u.ItemID,
			UnitID:         u.UnitID,
			ConversionRate: u.ConversionRate,
			Barcode:        u.Barcode,
			IsPurDefault:   u.IsPurDefault,
			IsSalDefault:   u.IsSalDefault,
		}
		if mu, ok := units[u.UnitID]; ok {
			ur.UnitCode = mu.UnitCode
			ur.UnitName = mu.UnitName
		}
		resp.Uoms[i] = ur
	}
	resp.Images = make([]ItemImageResp, len(images))
	for i, img := range images {
		resp.Images[i] = ItemImageResp{
			ID:      img.ID,
			ItemID:  img.ItemID,
			FileID:  img.FileID,
			IsCover: img.IsCover,
			Sort:    img.Sort,
		}
	}

	mask.Apply(ctx, &resp)
	return &resp, nil
}

func validateItemReq(req *SaveItemReq) error {
	if req.BaseUnitID == uuid.Nil {
		return httpx.BadRequest("基本计量单位不能为空")
	}
	if req.ItemType == "" {
		req.ItemType = mdmapi.ItemTypeGoods
	}
	if req.NeedStock == nil {
		v := req.ItemType != mdmapi.ItemTypeService
		req.NeedStock = &v
	}
	if req.SupplyType == "" {
		req.SupplyType = mdmapi.SupplyTypeBuy
	}
	if req.TrackMode == "" {
		req.TrackMode = mdmapi.TrackModeNone
	}
	seenUom := make(map[uuid.UUID]struct{}, len(req.Uoms))
	for _, u := range req.Uoms {
		if u.UnitID == uuid.Nil {
			return httpx.BadRequest("辅助单位 ID 不能为空")
		}
		if u.UnitID == req.BaseUnitID {
			return httpx.BadRequest("辅助单位不能与基本单位相同")
		}
		if !u.ConversionRate.GreaterThan(decimal.Zero) {
			return httpx.BadRequest("辅助单位换算率必须大于 0")
		}
		if _, dup := seenUom[u.UnitID]; dup {
			return httpx.BadRequest("辅助单位存在重复配置")
		}
		seenUom[u.UnitID] = struct{}{}
	}
	return nil
}

func resolveCoverFileID(explicit *uuid.UUID, images []SaveItemImageReq) *uuid.UUID {
	if explicit != nil && *explicit != uuid.Nil {
		return explicit
	}
	for _, img := range images {
		if img.IsCover && img.FileID != uuid.Nil {
			fid := img.FileID
			return &fid
		}
	}
	if len(images) > 0 && images[0].FileID != uuid.Nil {
		fid := images[0].FileID
		return &fid
	}
	return nil
}

func (s *Service) CreateItem(ctx context.Context, req SaveItemReq) (*ItemResp, error) {
	if err := validateItemReq(&req); err != nil {
		return nil, err
	}
	var unitCnt int64
	if err := pgdb.DB(ctx).Model(&model.Unit{}).Where("id = ?", req.BaseUnitID).Count(&unitCnt).Error; err != nil {
		return nil, err
	}
	if unitCnt == 0 {
		return nil, httpx.BadRequestKey("mdm.err.unitNotFound")
	}

	itemCode := strings.TrimSpace(req.ItemCode)
	if itemCode == "" && (req.CategoryID == nil || *req.CategoryID == uuid.Nil) {
		return nil, httpx.BadRequest("请填写物料编码，或选择物料分类以自动生成编码")
	}

	var itemID uuid.UUID
	err := s.InTx(ctx, func(txCtx context.Context) error {
		code := itemCode
		if code == "" {
			generated, genErr := s.NextCategoryItemCode(txCtx, *req.CategoryID)
			if genErr != nil {
				return genErr
			}
			code = generated
		}
		extAttrs := req.ExtAttrs
		if extAttrs == nil {
			extAttrs = model.JSONMap{}
		}
		it := &model.Item{
			ItemCode:         code,
			ItemName:         strings.TrimSpace(req.ItemName),
			Spec:             strings.TrimSpace(req.Spec),
			Model:            strings.TrimSpace(req.Model),
			Barcode:          strings.TrimSpace(req.Barcode),
			CategoryID:       req.CategoryID,
			ItemType:         req.ItemType,
			NeedStock:        *req.NeedStock,
			SupplyType:       req.SupplyType,
			BaseUnitID:       req.BaseUnitID,
			TrackMode:        req.TrackMode,
			EnableExpiry:     req.EnableExpiry,
			ShelfLifeDays:    req.ShelfLifeDays,
			NeedInspect:      req.NeedInspect,
			SafetyStock:      req.SafetyStock,
			MinStock:         req.MinStock,
			MaxStock:         req.MaxStock,
			LeadTimeDays:     req.LeadTimeDays,
			RefPurPrice:      req.RefPurPrice,
			RefSalPrice:      req.RefSalPrice,
			StdCost:          req.StdCost,
			StdLaborCost:     req.StdLaborCost,
			StdOverheadCost:  req.StdOverheadCost,
			DefaultTaxRateID: req.DefaultTaxRateID,
			DefaultWhID:      req.DefaultWhID,
			CoverFileID:      resolveCoverFileID(req.CoverFileID, req.Images),
			ExtAttrs:         extAttrs,
			Status:           NormalizeStatus(req.Status),
			Remark:           strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(it).Error; err != nil {
			return err
		}
		itemID = it.ID
		if err := s.replaceItemChildren(txCtx, itemID, req.Uoms, req.Images); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetItemDetail(ctx, itemID)
}

func (s *Service) UpdateItem(ctx context.Context, id uuid.UUID, req SaveItemReq) (*ItemResp, error) {
	if strings.TrimSpace(req.ItemCode) == "" {
		return nil, httpx.BadRequest("物料编码不能为空")
	}
	if err := validateItemReq(&req); err != nil {
		return nil, err
	}
	err := s.InTx(ctx, func(txCtx context.Context) error {
		var old model.Item
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&old).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.itemNotFound")
			}
			return err
		}
		if req.BaseUnitID != old.BaseUnitID {
			if err := s.guardItemKeyAttrChange(txCtx, id, "基本单位"); err != nil {
				return err
			}
		}
		if req.TrackMode != old.TrackMode {
			if err := s.guardItemKeyAttrChange(txCtx, id, "批次/序列号追踪方式"); err != nil {
				return err
			}
		}
		nextStatus := NormalizeStatus(req.Status)
		if old.Status == "active" && nextStatus != "active" {
			if err := s.guardDeactivate(txCtx, mdmapi.RefEntityItem, id, "物料"); err != nil {
				return err
			}
		}
		extAttrs := req.ExtAttrs
		if extAttrs == nil {
			extAttrs = model.JSONMap{}
		}
		updates := map[string]any{
			"item_code":           strings.TrimSpace(req.ItemCode),
			"item_name":           strings.TrimSpace(req.ItemName),
			"spec":                strings.TrimSpace(req.Spec),
			"model":               strings.TrimSpace(req.Model),
			"barcode":             strings.TrimSpace(req.Barcode),
			"category_id":         req.CategoryID,
			"item_type":           req.ItemType,
			"need_stock":          *req.NeedStock,
			"supply_type":         req.SupplyType,
			"base_unit_id":        req.BaseUnitID,
			"track_mode":          req.TrackMode,
			"enable_expiry":       req.EnableExpiry,
			"shelf_life_days":     req.ShelfLifeDays,
			"need_inspect":        req.NeedInspect,
			"safety_stock":        req.SafetyStock,
			"min_stock":           req.MinStock,
			"max_stock":           req.MaxStock,
			"lead_time_days":      req.LeadTimeDays,
			"ref_pur_price":       old.RefPurPrice,
			"ref_sal_price":       old.RefSalPrice,
			"std_cost":            old.StdCost,
			"std_labor_cost":      old.StdLaborCost,
			"std_overhead_cost":   old.StdOverheadCost,
			"default_tax_rate_id": req.DefaultTaxRateID,
			"default_wh_id":       req.DefaultWhID,
			"cover_file_id":       resolveCoverFileID(req.CoverFileID, req.Images),
			"ext_attrs":           extAttrs,
			"status":              NormalizeStatus(req.Status),
			"remark":              strings.TrimSpace(req.Remark),
		}
		// 无对应 L5 字段权限时保留数据库原值，防止低权限编辑清空敏感价格与成本
		if mask.HasFieldPerm(txCtx, mask.PermPurPrice, "S2") {
			updates["ref_pur_price"] = req.RefPurPrice
		}
		if mask.HasFieldPerm(txCtx, mask.PermSalPrice, "S2") {
			updates["ref_sal_price"] = req.RefSalPrice
		}
		if mask.HasFieldPerm(txCtx, mask.PermInvCost, "S2") {
			updates["std_cost"] = req.StdCost
			updates["std_labor_cost"] = req.StdLaborCost
			updates["std_overhead_cost"] = req.StdOverheadCost
		}
		if err := pgdb.DB(txCtx).Model(&model.Item{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		return s.replaceItemChildren(txCtx, id, req.Uoms, req.Images)
	})
	if err != nil {
		return nil, err
	}
	return s.GetItemDetail(ctx, id)
}

func (s *Service) replaceItemChildren(txCtx context.Context, itemID uuid.UUID, uoms []SaveItemUomReq, images []SaveItemImageReq) error {
	if err := pgdb.DB(txCtx).Where("item_id = ?", itemID).Delete(&model.ItemUom{}).Error; err != nil {
		return err
	}
	if len(uoms) > 0 {
		rows := make([]model.ItemUom, len(uoms))
		for i, u := range uoms {
			rows[i] = model.ItemUom{
				ID:             pgdb.NewID(),
				ItemID:         itemID,
				UnitID:         u.UnitID,
				ConversionRate: u.ConversionRate,
				Barcode:        strings.TrimSpace(u.Barcode),
				IsPurDefault:   u.IsPurDefault,
				IsSalDefault:   u.IsSalDefault,
			}
		}
		if err := pgdb.DB(txCtx).Create(&rows).Error; err != nil {
			return err
		}
	}

	if err := pgdb.DB(txCtx).Where("item_id = ?", itemID).Delete(&model.ItemImage{}).Error; err != nil {
		return err
	}
	if len(images) > 0 {
		rows := make([]model.ItemImage, len(images))
		for i, img := range images {
			rows[i] = model.ItemImage{
				ID:      pgdb.NewID(),
				ItemID:  itemID,
				FileID:  img.FileID,
				IsCover: img.IsCover,
				Sort:    img.Sort,
			}
		}
		if err := pgdb.DB(txCtx).Create(&rows).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) UpdateItemStatus(ctx context.Context, id uuid.UUID, status string) error {
	st := strings.TrimSpace(status)
	if st != "active" && st != "inactive" {
		return httpx.BadRequestKey("mdm.err.invalidStatus")
	}
	if st == "inactive" {
		if err := s.guardDeactivate(ctx, mdmapi.RefEntityItem, id, "物料"); err != nil {
			return err
		}
	}
	res := pgdb.DB(ctx).Model(&model.Item{}).Where("id = ?", id).Update("status", st)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.itemNotFound")
	}
	return nil
}

func (s *Service) DeleteItem(ctx context.Context, id uuid.UUID) error {
	if used, reason, err := s.checkItemInternalRefs(ctx, id); err != nil {
		return err
	} else if used {
		return httpx.BadRequest("该物料已被" + reason + "引用，禁止删除，请改为停用")
	}
	if err := s.guardDelete(ctx, mdmapi.RefEntityItem, id, "物料"); err != nil {
		return err
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Item{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.itemNotFound")
	}
	return nil
}

// ============================================================================
// 对外 api.Service 物料与多单位换算实现
// ============================================================================

func (s *Service) GetItems(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.ItemInfo, error) {
	out := make(map[uuid.UUID]mdmapi.ItemInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var items []model.Item
	if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&items).Error; err != nil {
		return nil, err
	}
	unitIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		unitIDs = append(unitIDs, it.BaseUnitID)
	}
	units := s.LoadUnitMap(ctx, unitIDs)
	for _, it := range items {
		out[it.ID] = toItemInfo(it, units[it.BaseUnitID])
	}
	return out, nil
}

func (s *Service) GetItemImages(ctx context.Context, itemIDs []uuid.UUID) (map[uuid.UUID][]mdmapi.ItemImageInfo, error) {
	out := make(map[uuid.UUID][]mdmapi.ItemImageInfo, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	var imgs []model.ItemImage
	if err := pgdb.DB(ctx).
		Where("item_id IN ?", itemIDs).
		Order("is_cover DESC, sort ASC, created_at ASC").
		Find(&imgs).Error; err != nil {
		return nil, err
	}
	for _, img := range imgs {
		out[img.ItemID] = append(out[img.ItemID], mdmapi.ItemImageInfo{
			FileID:  img.FileID,
			IsCover: img.IsCover,
			Sort:    img.Sort,
		})
	}
	return out, nil
}

func (s *Service) GetItemByCode(ctx context.Context, code string) (*mdmapi.ItemInfo, error) {
	var it model.Item
	if err := pgdb.DB(ctx).Where("item_code = ?", strings.TrimSpace(code)).First(&it).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.itemNotFound")
		}
		return nil, err
	}
	units := s.LoadUnitMap(ctx, []uuid.UUID{it.BaseUnitID})
	info := toItemInfo(it, units[it.BaseUnitID])
	return &info, nil
}

func toItemInfo(it model.Item, baseUnit model.Unit) mdmapi.ItemInfo {
	return mdmapi.ItemInfo{
		ID:                it.ID,
		ItemCode:          it.ItemCode,
		ItemName:          it.ItemName,
		Spec:              it.Spec,
		Model:             it.Model,
		Barcode:           it.Barcode,
		CategoryID:        it.CategoryID,
		ItemType:          it.ItemType,
		NeedStock:         it.NeedStock,
		SupplyType:        it.SupplyType,
		BaseUnitID:        it.BaseUnitID,
		BaseUnitCode:      baseUnit.UnitCode,
		BaseUnitName:      baseUnit.UnitName,
		BaseUnitPrecision: baseUnit.Precision,
		TrackMode:         it.TrackMode,
		EnableExpiry:      it.EnableExpiry,
		ShelfLifeDays:     it.ShelfLifeDays,
		NeedInspect:       it.NeedInspect,
		SafetyStock:       it.SafetyStock,
		MinStock:          it.MinStock,
		MaxStock:          it.MaxStock,
		LeadTimeDays:      it.LeadTimeDays,
		RefPurPrice:       it.RefPurPrice,
		RefSalPrice:       it.RefSalPrice,
		StdCost:           it.StdCost,
		StdLaborCost:      it.StdLaborCost,
		StdOverheadCost:   it.StdOverheadCost,
		DefaultTaxRateID:  it.DefaultTaxRateID,
		DefaultWhID:       it.DefaultWhID,
		CoverFileID:       it.CoverFileID,
		Status:            it.Status,
	}
}

// ConvertUom 将 (itemID, unitID, qty) 折算为基本单位数量，并按基本单位 precision 截位。
func (s *Service) ConvertUom(ctx context.Context, itemID, unitID uuid.UUID, qty decimal.Decimal) (decimal.Decimal, error) {
	var it model.Item
	if err := pgdb.DB(ctx).Where("id = ?", itemID).First(&it).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return decimal.Zero, httpx.NotFoundKey("mdm.err.itemNotFound")
		}
		return decimal.Zero, err
	}
	var baseUnit model.Unit
	if err := pgdb.DB(ctx).Where("id = ?", it.BaseUnitID).First(&baseUnit).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return decimal.Zero, httpx.NotFoundKey("mdm.err.unitNotFound")
		}
		return decimal.Zero, err
	}

	var rate *decimal.Decimal
	if unitID != uuid.Nil && unitID != it.BaseUnitID {
		var iu model.ItemUom
		if err := pgdb.DB(ctx).Where("item_id = ? AND unit_id = ?", itemID, unitID).First(&iu).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return decimal.Zero, httpx.BadRequestKey("mdm.err.uomNotConfigured")
			}
			return decimal.Zero, err
		}
		r := iu.ConversionRate
		rate = &r
	}
	return convertUomQty(it.BaseUnitID, unitID, qty, rate, baseUnit.Precision)
}

// convertUomQty 纯函数多单位换算核心（便于单测）：同基本单位直接按精度取整；辅助单位按 conversionRate 折算并截位。
func convertUomQty(baseUnitID, unitID uuid.UUID, qty decimal.Decimal, conversionRate *decimal.Decimal, basePrecision int16) (decimal.Decimal, error) {
	if unitID == uuid.Nil || unitID == baseUnitID {
		return money.RoundQty(qty, int32(basePrecision)), nil
	}
	if conversionRate == nil {
		return decimal.Zero, httpx.BadRequestKey("mdm.err.uomNotConfigured")
	}
	return uom.ToBase(qty, *conversionRate, int32(basePrecision))
}

func (s *Service) loadCategoryNames(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string)
	if len(ids) == 0 {
		return out
	}
	var cats []model.Category
	if err := pgdb.DB(ctx).Select("id", "cat_name").Where("id IN ?", ids).Find(&cats).Error; err != nil {
		return out
	}
	for _, c := range cats {
		out[c.ID] = c.CatName
	}
	return out
}

func (s *Service) LoadUnitMap(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]model.Unit {
	out := make(map[uuid.UUID]model.Unit)
	if len(ids) == 0 {
		return out
	}
	var units []model.Unit
	if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&units).Error; err != nil {
		return out
	}
	for _, u := range units {
		out[u.ID] = u
	}
	return out
}
