package service

import (
	"context"
	"errors"
	"strings"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ============================================================================
// 仓库（mdm_warehouse）
// ============================================================================

type SaveWarehouseReq struct {
	WhCode         string     `json:"whCode" binding:"required"`
	WhName         string     `json:"whName" binding:"required"`
	WhType         string     `json:"whType"`
	ManagerID      *uuid.UUID `json:"managerId"`
	Address        string     `json:"address"`
	AllowNegative  bool       `json:"allowNegative"`
	EnableLocation bool       `json:"enableLocation"`
	Status         string     `json:"status"`
	Remark         string     `json:"remark"`
}

func (s *Service) ListWarehouses(ctx context.Context, keyword, whType, status string, scoped bool) ([]model.Warehouse, error) {
	db := pgdb.DB(ctx).Model(&model.Warehouse{})
	if scoped {
		var err error
		db, err = s.ApplyWarehouseScope(ctx, db, "id")
		if err != nil {
			return nil, err
		}
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("wh_code ILIKE ? OR wh_name ILIKE ?", like, like)
	}
	if wt := strings.TrimSpace(whType); wt != "" {
		db = db.Where("wh_type = ?", wt)
	}
	if st := strings.TrimSpace(status); st != "" {
		db = db.Where("status = ?", st)
	}
	var list []model.Warehouse
	if err := db.Order("wh_code ASC, created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) GetWarehouseDetail(ctx context.Context, id uuid.UUID) (*model.Warehouse, error) {
	var wh model.Warehouse
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&wh).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.warehouseNotFound")
		}
		return nil, err
	}
	return &wh, nil
}

func (s *Service) CreateWarehouse(ctx context.Context, req SaveWarehouseReq) (*model.Warehouse, error) {
	whType := strings.TrimSpace(req.WhType)
	if whType == "" {
		whType = mdmapi.WhTypeNormal
	}
	wh := &model.Warehouse{
		WhCode:         strings.TrimSpace(req.WhCode),
		WhName:         strings.TrimSpace(req.WhName),
		WhType:         whType,
		ManagerID:      req.ManagerID,
		Address:        strings.TrimSpace(req.Address),
		AllowNegative:  req.AllowNegative,
		EnableLocation: req.EnableLocation,
		Status:         NormalizeStatus(req.Status),
		Remark:         strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(wh).Error; err != nil {
		return nil, err
	}
	return wh, nil
}

func (s *Service) UpdateWarehouse(ctx context.Context, id uuid.UUID, req SaveWarehouseReq) (*model.Warehouse, error) {
	var wh model.Warehouse
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&wh).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.warehouseNotFound")
		}
		return nil, err
	}
	if wh.Status == "active" && NormalizeStatus(req.Status) != "active" {
		if err := s.guardDeactivate(ctx, mdmapi.RefEntityWarehouse, id, "仓库"); err != nil {
			return nil, err
		}
	}
	whType := strings.TrimSpace(req.WhType)
	if whType == "" {
		whType = wh.WhType
	}
	if err := pgdb.DB(ctx).Model(&model.Warehouse{}).Where("id = ?", id).Updates(map[string]any{
		"wh_code":         strings.TrimSpace(req.WhCode),
		"wh_name":         strings.TrimSpace(req.WhName),
		"wh_type":         whType,
		"manager_id":      req.ManagerID,
		"address":         strings.TrimSpace(req.Address),
		"allow_negative":  req.AllowNegative,
		"enable_location": req.EnableLocation,
		"status":          NormalizeStatus(req.Status),
		"remark":          strings.TrimSpace(req.Remark),
	}).Error; err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&wh).Error; err != nil {
		return nil, err
	}
	return &wh, nil
}

func (s *Service) DeleteWarehouse(ctx context.Context, id uuid.UUID) error {
	var locCnt int64
	if err := pgdb.DB(ctx).Model(&model.Location{}).Where("warehouse_id = ?", id).Count(&locCnt).Error; err != nil {
		return err
	}
	if locCnt > 0 {
		return httpx.BadRequestKey("mdm.err.warehouseHasLocations")
	}
	var itemCnt int64
	if err := pgdb.DB(ctx).Model(&model.Item{}).Where("default_wh_id = ?", id).Count(&itemCnt).Error; err != nil {
		return err
	}
	if itemCnt > 0 {
		return httpx.BadRequest("该仓库已被物料设为默认仓库，不允许删除")
	}
	var bomItemCnt int64
	if err := pgdb.DB(ctx).Model(&model.BomItem{}).Where("issue_wh_id = ?", id).Count(&bomItemCnt).Error; err != nil {
		return err
	}
	if bomItemCnt > 0 {
		return httpx.BadRequest("该仓库已被 BOM 明细设为发料仓，不允许删除")
	}
	if err := s.guardDelete(ctx, mdmapi.RefEntityWarehouse, id, "仓库"); err != nil {
		return err
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Warehouse{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.warehouseNotFound")
	}
	return nil
}

// ============================================================================
// 库位（mdm_location）
// ============================================================================

type SaveLocationReq struct {
	WarehouseID uuid.UUID `json:"warehouseId" binding:"required"`
	LocCode     string    `json:"locCode" binding:"required"`
	LocName     string    `json:"locName" binding:"required"`
	Zone        string    `json:"zone"`
	Status      string    `json:"status"`
	Remark      string    `json:"remark"`
}

func (s *Service) ListLocations(ctx context.Context, warehouseID *uuid.UUID, keyword, zone, status string) ([]model.Location, error) {
	db := pgdb.DB(ctx).Model(&model.Location{})
	if warehouseID != nil && *warehouseID != uuid.Nil {
		db = db.Where("warehouse_id = ?", *warehouseID)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("loc_code ILIKE ? OR loc_name ILIKE ?", like, like)
	}
	if z := strings.TrimSpace(zone); z != "" {
		db = db.Where("zone = ?", z)
	}
	if st := strings.TrimSpace(status); st != "" {
		db = db.Where("status = ?", st)
	}
	var list []model.Location
	if err := db.Order("loc_code ASC, created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) CreateLocation(ctx context.Context, req SaveLocationReq) (*model.Location, error) {
	var whCnt int64
	if err := pgdb.DB(ctx).Model(&model.Warehouse{}).Where("id = ?", req.WarehouseID).Count(&whCnt).Error; err != nil {
		return nil, err
	}
	if whCnt == 0 {
		return nil, httpx.BadRequestKey("mdm.err.warehouseNotFound")
	}
	loc := &model.Location{
		WarehouseID: req.WarehouseID,
		LocCode:     strings.TrimSpace(req.LocCode),
		LocName:     strings.TrimSpace(req.LocName),
		Zone:        strings.TrimSpace(req.Zone),
		Status:      NormalizeStatus(req.Status),
		Remark:      strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(loc).Error; err != nil {
		return nil, err
	}
	return loc, nil
}

func (s *Service) UpdateLocation(ctx context.Context, id uuid.UUID, req SaveLocationReq) (*model.Location, error) {
	var loc model.Location
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&loc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.locationNotFound")
		}
		return nil, err
	}
	if loc.Status == "active" && NormalizeStatus(req.Status) != "active" {
		if err := s.guardDeactivate(ctx, mdmapi.RefEntityLocation, id, "库位"); err != nil {
			return nil, err
		}
	}
	if err := pgdb.DB(ctx).Model(&model.Location{}).Where("id = ?", id).Updates(map[string]any{
		"warehouse_id": req.WarehouseID,
		"loc_code":     strings.TrimSpace(req.LocCode),
		"loc_name":     strings.TrimSpace(req.LocName),
		"zone":         strings.TrimSpace(req.Zone),
		"status":       NormalizeStatus(req.Status),
		"remark":       strings.TrimSpace(req.Remark),
	}).Error; err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&loc).Error; err != nil {
		return nil, err
	}
	return &loc, nil
}

func (s *Service) DeleteLocation(ctx context.Context, id uuid.UUID) error {
	if err := s.guardDelete(ctx, mdmapi.RefEntityLocation, id, "库位"); err != nil {
		return err
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Location{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.locationNotFound")
	}
	return nil
}

// ============================================================================
// 对外 api.Service 仓库与库位查询
// ============================================================================

func toWarehouseInfo(wh model.Warehouse) mdmapi.WarehouseInfo {
	return mdmapi.WarehouseInfo{
		ID:             wh.ID,
		WhCode:         wh.WhCode,
		WhName:         wh.WhName,
		WhType:         wh.WhType,
		ManagerID:      wh.ManagerID,
		AllowNegative:  wh.AllowNegative,
		EnableLocation: wh.EnableLocation,
		Status:         wh.Status,
	}
}

func (s *Service) GetWarehouse(ctx context.Context, id uuid.UUID) (*mdmapi.WarehouseInfo, error) {
	var wh model.Warehouse
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&wh).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.warehouseNotFound")
		}
		return nil, err
	}
	info := toWarehouseInfo(wh)
	return &info, nil
}

func (s *Service) GetWarehouses(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.WarehouseInfo, error) {
	out := make(map[uuid.UUID]mdmapi.WarehouseInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var list []model.Warehouse
	if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&list).Error; err != nil {
		return nil, err
	}
	for _, wh := range list {
		out[wh.ID] = toWarehouseInfo(wh)
	}
	return out, nil
}

func (s *Service) GetLocation(ctx context.Context, id uuid.UUID) (*mdmapi.LocationInfo, error) {
	var loc model.Location
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&loc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.locationNotFound")
		}
		return nil, err
	}
	return &mdmapi.LocationInfo{
		ID:          loc.ID,
		WarehouseID: loc.WarehouseID,
		LocCode:     loc.LocCode,
		LocName:     loc.LocName,
		Zone:        loc.Zone,
		Status:      loc.Status,
	}, nil
}

func (s *Service) GetLocations(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]mdmapi.LocationInfo, error) {
	out := make(map[uuid.UUID]mdmapi.LocationInfo, len(ids))
	filtered := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		filtered = append(filtered, id)
	}
	if len(filtered) == 0 {
		return out, nil
	}
	var list []model.Location
	if err := pgdb.DB(ctx).Where("id IN ?", filtered).Find(&list).Error; err != nil {
		return nil, err
	}
	for _, loc := range list {
		out[loc.ID] = mdmapi.LocationInfo{
			ID:          loc.ID,
			WarehouseID: loc.WarehouseID,
			LocCode:     loc.LocCode,
			LocName:     loc.LocName,
			Zone:        loc.Zone,
			Status:      loc.Status,
		}
	}
	return out, nil
}

// ============================================================================
// L4 角色仓库权限配置与数据范围过滤
// ============================================================================

type RoleWarehouseResp struct {
	RoleID       uuid.UUID   `json:"roleId"`
	RoleCode     string      `json:"roleCode"`
	RoleName     string      `json:"roleName"`
	AllWarehouse bool        `json:"allWarehouse"`
	WarehouseIDs []uuid.UUID `json:"warehouseIds"`
}

type SaveRoleWarehouseReq struct {
	AllWarehouse bool        `json:"allWarehouse"`
	WarehouseIDs []uuid.UUID `json:"warehouseIds"`
}

type roleRow struct {
	ID   uuid.UUID
	Code string
	Name string
}

func (s *Service) ListRoleWarehouses(ctx context.Context) ([]RoleWarehouseResp, error) {
	var roles []roleRow
	if err := pgdb.DB(ctx).Table("sys_role").
		Select("id, code, name").
		Where("deleted_at IS NULL").
		Order("sort ASC, created_at ASC").
		Scan(&roles).Error; err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return []RoleWarehouseResp{}, nil
	}
	roleIDs := make([]uuid.UUID, len(roles))
	for i, r := range roles {
		roleIDs[i] = r.ID
	}

	var exts []model.RoleExt
	if err := pgdb.DB(ctx).Where("role_id IN ?", roleIDs).Find(&exts).Error; err != nil {
		return nil, err
	}
	extMap := make(map[uuid.UUID]bool, len(exts))
	for _, e := range exts {
		extMap[e.RoleID] = e.AllWarehouse
	}

	var rws []model.RoleWarehouse
	if err := pgdb.DB(ctx).Where("role_id IN ?", roleIDs).Find(&rws).Error; err != nil {
		return nil, err
	}
	whMap := make(map[uuid.UUID][]uuid.UUID, len(roles))
	for _, rw := range rws {
		whMap[rw.RoleID] = append(whMap[rw.RoleID], rw.WarehouseID)
	}

	res := make([]RoleWarehouseResp, len(roles))
	for i, r := range roles {
		ids := whMap[r.ID]
		if ids == nil {
			ids = []uuid.UUID{}
		}
		res[i] = RoleWarehouseResp{
			RoleID:       r.ID,
			RoleCode:     r.Code,
			RoleName:     r.Name,
			AllWarehouse: extMap[r.ID],
			WarehouseIDs: ids,
		}
	}
	return res, nil
}

func (s *Service) GetRoleWarehouse(ctx context.Context, roleID uuid.UUID) (*RoleWarehouseResp, error) {
	var role roleRow
	if err := pgdb.DB(ctx).Table("sys_role").
		Select("id, code, name").
		Where("id = ? AND deleted_at IS NULL", roleID).
		First(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("角色不存在")
		}
		return nil, err
	}
	var ext model.RoleExt
	allWh := false
	if err := pgdb.DB(ctx).Where("role_id = ?", roleID).First(&ext).Error; err == nil {
		allWh = ext.AllWarehouse
	}
	var rws []model.RoleWarehouse
	if err := pgdb.DB(ctx).Where("role_id = ?", roleID).Find(&rws).Error; err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rws))
	for _, rw := range rws {
		ids = append(ids, rw.WarehouseID)
	}
	return &RoleWarehouseResp{
		RoleID:       role.ID,
		RoleCode:     role.Code,
		RoleName:     role.Name,
		AllWarehouse: allWh,
		WarehouseIDs: ids,
	}, nil
}

func (s *Service) UpdateRoleWarehouse(ctx context.Context, roleID uuid.UUID, req SaveRoleWarehouseReq) (*RoleWarehouseResp, error) {
	err := s.InTx(ctx, func(txCtx context.Context) error {
		var ext model.RoleExt
		findErr := pgdb.DB(txCtx).Where("role_id = ?", roleID).First(&ext).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			ext = model.RoleExt{
				ID:           pgdb.NewID(),
				RoleID:       roleID,
				AllWarehouse: req.AllWarehouse,
			}
			if err := pgdb.DB(txCtx).Create(&ext).Error; err != nil {
				return err
			}
		} else if findErr != nil {
			return findErr
		} else {
			if err := pgdb.DB(txCtx).Model(&model.RoleExt{}).Where("id = ?", ext.ID).Update("all_warehouse", req.AllWarehouse).Error; err != nil {
				return err
			}
		}

		if err := pgdb.DB(txCtx).Where("role_id = ?", roleID).Delete(&model.RoleWarehouse{}).Error; err != nil {
			return err
		}
		if !req.AllWarehouse && len(req.WarehouseIDs) > 0 {
			seen := make(map[uuid.UUID]struct{}, len(req.WarehouseIDs))
			rows := make([]model.RoleWarehouse, 0, len(req.WarehouseIDs))
			for _, wid := range req.WarehouseIDs {
				if wid == uuid.Nil {
					continue
				}
				if _, ok := seen[wid]; ok {
					continue
				}
				seen[wid] = struct{}{}
				rows = append(rows, model.RoleWarehouse{
					ID:          pgdb.NewID(),
					RoleID:      roleID,
					WarehouseID: wid,
				})
			}
			if len(rows) > 0 {
				if err := pgdb.DB(txCtx).Create(&rows).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRoleWarehouse(ctx, roleID)
}

// UserWarehouses 计算当前用户全部启用角色的仓库访问权限并集（L4）。
func (s *Service) UserWarehouses(ctx context.Context) (mdmapi.WarehouseScope, error) {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return mdmapi.WarehouseScope{All: false, WarehouseIDs: []uuid.UUID{}}, nil
	}
	if sc.IsAdmin {
		return mdmapi.WarehouseScope{All: true}, nil
	}

	var roleIDs []uuid.UUID
	if err := pgdb.DB(ctx).Table("sys_user_role ur").
		Select("ur.role_id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.deleted_at IS NULL AND r.status = 1").
		Where("ur.user_id = ?", sc.UserID).
		Pluck("ur.role_id", &roleIDs).Error; err != nil {
		return mdmapi.WarehouseScope{}, err
	}
	if len(roleIDs) == 0 {
		return mdmapi.WarehouseScope{All: false, WarehouseIDs: []uuid.UUID{}}, nil
	}

	var allCnt int64
	if err := pgdb.DB(ctx).Model(&model.RoleExt{}).
		Where("role_id IN ? AND all_warehouse = ?", roleIDs, true).
		Count(&allCnt).Error; err != nil {
		return mdmapi.WarehouseScope{}, err
	}
	if allCnt > 0 {
		return mdmapi.WarehouseScope{All: true}, nil
	}

	var rawIDs []uuid.UUID
	if err := pgdb.DB(ctx).Model(&model.RoleWarehouse{}).
		Distinct("warehouse_id").
		Where("role_id IN ?", roleIDs).
		Pluck("warehouse_id", &rawIDs).Error; err != nil {
		return mdmapi.WarehouseScope{}, err
	}
	if rawIDs == nil {
		rawIDs = []uuid.UUID{}
	}
	return mdmapi.WarehouseScope{All: false, WarehouseIDs: rawIDs}, nil
}

func (s *Service) AllowsWarehouse(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	scope, err := s.UserWarehouses(ctx)
	if err != nil {
		return false, err
	}
	return scopeAllowsWarehouse(scope, warehouseID), nil
}

func (s *Service) ApplyWarehouseScope(ctx context.Context, db *gorm.DB, column string) (*gorm.DB, error) {
	if !isValidColumnIdent(column) {
		return db.Where("1 = 0"), nil
	}
	scope, err := s.UserWarehouses(ctx)
	if err != nil {
		return nil, err
	}
	return applyWarehouseScopeToDB(db, column, scope), nil
}

func scopeAllowsWarehouse(scope mdmapi.WarehouseScope, warehouseID uuid.UUID) bool {
	if scope.All {
		return true
	}
	if warehouseID == uuid.Nil {
		return false
	}
	for _, id := range scope.WarehouseIDs {
		if id == warehouseID {
			return true
		}
	}
	return false
}

func applyWarehouseScopeToDB(db *gorm.DB, column string, scope mdmapi.WarehouseScope) *gorm.DB {
	if !isValidColumnIdent(column) {
		return db.Where("1 = 0")
	}
	if scope.All {
		return db
	}
	if len(scope.WarehouseIDs) == 0 {
		return db.Where("1 = 0")
	}
	return db.Where(column+" IN ?", scope.WarehouseIDs)
}

func isValidColumnIdent(col string) bool {
	if col == "" {
		return false
	}
	for i := 0; i < len(col); i++ {
		c := col[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
			return false
		}
	}
	return true
}
