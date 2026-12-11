package sys

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func (s *Service) currentUser(ctx context.Context) string {
	if id, ok := auth.FromContext(ctx); ok {
		return id.Username
	}
	return "system"
}

// ==================== 1. 组织部门 CRUD ====================

func (s *Service) ListDepts(ctx context.Context) ([]SysDept, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []SysDept
	err = db.Order("sort ASC, created_at ASC").Find(&list).Error
	return list, err
}

func (s *Service) CreateDept(ctx context.Context, d *SysDept) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	op := s.currentUser(ctx)
	d.ID = pgdb.NewUUIDv7()
	d.TenantID = tid
	d.CreatedBy = op
	d.UpdatedBy = op
	if d.Status == 0 {
		d.Status = 1
	}

	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	parentPath := "/"
	if d.ParentID != nil && *d.ParentID != uuid.Nil {
		var parent SysDept
		if err := db.Where("id = ?", *d.ParentID).First(&parent).Error; err == nil {
			parentPath = parent.TreePath
		}
	}
	d.TreePath = parentPath + d.ID.String() + "/"
	return pgdb.TranslateError(db.Create(d).Error)
}

func (s *Service) UpdateDept(ctx context.Context, id uuid.UUID, patch map[string]any) error {
	patch["updated_by"] = s.currentUser(ctx)
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Model(&SysDept{}).Where("id = ?", id).Updates(patch).Error)
}

func (s *Service) DeleteDept(ctx context.Context, id uuid.UUID) error {
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	var childCnt int64
	if err := db.Model(&SysDept{}).Where("parent_id = ?", id).Count(&childCnt).Error; err != nil {
		return err
	}
	if childCnt > 0 {
		return httpx.BizErr("请先删除下级子部门")
	}
	return pgdb.TranslateError(db.Where("id = ?", id).Delete(&SysDept{}).Error)
}

// ==================== 2. 用户完整 CRUD + 角色绑定 + 重置密码 ====================

type UserWithRoles struct {
	SysUser
	RoleIDs []uuid.UUID `json:"roleIds"`
}

func (s *Service) ListUsersWithRoles(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[UserWithRoles], error) {
	page, err := s.ListUsers(ctx, q)
	if err != nil {
		return nil, err
	}
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]UserWithRoles, 0, len(page.List))
	if len(page.List) == 0 {
		return &httpx.PageResult[UserWithRoles]{List: out, Total: 0, Page: page.Page, PageSize: page.PageSize}, nil
	}
	userIDs := make([]uuid.UUID, 0, len(page.List))
	for _, u := range page.List {
		userIDs = append(userIDs, u.ID)
	}
	var links []struct {
		UserID uuid.UUID
		RoleID uuid.UUID
	}
	_ = db.Table("sys_user_role").Where("user_id IN ?", userIDs).Find(&links).Error
	roleMap := make(map[uuid.UUID][]uuid.UUID)
	for _, l := range links {
		roleMap[l.UserID] = append(roleMap[l.UserID], l.RoleID)
	}
	for _, u := range page.List {
		rids := roleMap[u.ID]
		if rids == nil {
			rids = []uuid.UUID{}
		}
		out = append(out, UserWithRoles{SysUser: u, RoleIDs: rids})
	}
	return &httpx.PageResult[UserWithRoles]{List: out, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

type SaveUserReq struct {
	Username      string      `json:"username"`
	Password      string      `json:"password"`
	Nickname      string      `json:"nickname"`
	Phone         string      `json:"phone"`
	Email         string      `json:"email"`
	DeptID        *uuid.UUID  `json:"deptId"`
	IsTenantAdmin bool        `json:"isTenantAdmin"`
	Status        int16       `json:"status"`
	RoleIDs       []uuid.UUID `json:"roleIds"`
}

func (s *Service) CreateUserWithRoles(ctx context.Context, req SaveUserReq) (*SysUser, error) {
	if req.Username == "" || req.Password == "" {
		return nil, httpx.BadRequest("账号和密码不能为空")
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	op := s.currentUser(ctx)
	status := req.Status
	if status == 0 {
		status = 1
	}
	u := &SysUser{
		TenantModel:   pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: op, UpdatedBy: op},
		DeptID:        req.DeptID,
		Username:      req.Username,
		PasswordHash:  string(hash),
		Nickname:      req.Nickname,
		Phone:         req.Phone,
		Email:         req.Email,
		IsTenantAdmin: req.IsTenantAdmin,
		Status:        status,
	}
	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		if err := db.Create(u).Error; err != nil {
			return err
		}
		return replaceUserRoles(db, tid, u.ID, req.RoleIDs)
	})
	return u, err
}

func (s *Service) UpdateUserWithRoles(ctx context.Context, id uuid.UUID, req SaveUserReq) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	op := s.currentUser(ctx)
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		updates := map[string]any{
			"nickname":        req.Nickname,
			"phone":           req.Phone,
			"email":           req.Email,
			"dept_id":         req.DeptID,
			"is_tenant_admin": req.IsTenantAdmin,
			"status":          req.Status,
			"updated_by":      op,
		}
		if err := db.Model(&SysUser{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		return replaceUserRoles(db, tid, id, req.RoleIDs)
	})
}

func (s *Service) ResetUserPassword(ctx context.Context, id uuid.UUID, newPassword string) error {
	if len(newPassword) < 6 {
		return httpx.BadRequest("新密码长度不能少于 6 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return db.Model(&SysUser{}).Where("id = ?", id).Updates(map[string]any{
		"password_hash":  string(hash),
		"pwd_changed_at": time.Now().UTC(),
		"updated_by":     s.currentUser(ctx),
	}).Error
}

func (s *Service) DeleteUser(ctx context.Context, id uuid.UUID) error {
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Where("id = ?", id).Delete(&SysUser{}).Error)
}

func replaceUserRoles(db *gorm.DB, tid, userID uuid.UUID, roleIDs []uuid.UUID) error {
	if err := db.Exec("DELETE FROM sys_user_role WHERE tenant_id = ? AND user_id = ?", tid, userID).Error; err != nil {
		return err
	}
	for _, rid := range roleIDs {
		if rid == uuid.Nil {
			continue
		}
		if err := db.Exec("INSERT INTO sys_user_role (tenant_id, user_id, role_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", tid, userID, rid).Error; err != nil {
			return err
		}
	}
	return nil
}

// ==================== 3. 角色完整 CRUD + 菜单/部门/仓库权限分配 ====================

type RoleDetail struct {
	SysRole
	MenuIDs        []uuid.UUID `json:"menuIds"`
	DeptIDs        []uuid.UUID `json:"deptIds"`
	WarehouseScope string      `json:"warehouseScope"`
	WarehouseIDs   []uuid.UUID `json:"warehouseIds"`
}

func (s *Service) ListRolesDetail(ctx context.Context) ([]RoleDetail, error) {
	roles, err := s.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RoleDetail, 0, len(roles))
	for _, r := range roles {
		var menuIDs, deptIDs, whIDs []uuid.UUID
		_ = db.Table("sys_role_menu").Where("role_id = ?", r.ID).Pluck("menu_id", &menuIDs).Error
		_ = db.Table("sys_role_dept").Where("role_id = ?", r.ID).Pluck("dept_id", &deptIDs).Error
		_ = db.Table("sys_role_warehouse").Where("role_id = ?", r.ID).Pluck("warehouse_id", &whIDs).Error
		var ext roleExtScope
		_ = json.Unmarshal(r.ExtScopes, &ext)
		if ext.WarehouseScope == "" {
			ext.WarehouseScope = "all"
		}
		if menuIDs == nil {
			menuIDs = []uuid.UUID{}
		}
		if deptIDs == nil {
			deptIDs = []uuid.UUID{}
		}
		if whIDs == nil {
			whIDs = []uuid.UUID{}
		}
		out = append(out, RoleDetail{
			SysRole:        r,
			MenuIDs:        menuIDs,
			DeptIDs:        deptIDs,
			WarehouseScope: ext.WarehouseScope,
			WarehouseIDs:   whIDs,
		})
	}
	return out, nil
}

type SaveRoleReq struct {
	RoleCode       string      `json:"roleCode"`
	RoleName       string      `json:"roleName" binding:"required"`
	DataScope      int16       `json:"dataScope"`
	WarehouseScope string      `json:"warehouseScope"` // all / custom
	Sort           int         `json:"sort"`
	Status         int16       `json:"status"`
	Remark         string      `json:"remark"`
	MenuIDs        []uuid.UUID `json:"menuIds"`
	DeptIDs        []uuid.UUID `json:"deptIds"`
	WarehouseIDs   []uuid.UUID `json:"warehouseIds"`
}

func (s *Service) CreateRole(ctx context.Context, req SaveRoleReq) (*SysRole, error) {
	if req.RoleCode == "" {
		return nil, httpx.BadRequest("角色编码不能为空")
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	op := s.currentUser(ctx)
	if req.DataScope == 0 {
		req.DataScope = 1
	}
	if req.WarehouseScope == "" {
		req.WarehouseScope = "all"
	}
	if req.Status == 0 {
		req.Status = 1
	}
	extBytes, _ := json.Marshal(roleExtScope{WarehouseScope: req.WarehouseScope})
	r := &SysRole{
		TenantModel: pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: op, UpdatedBy: op},
		RoleCode:    req.RoleCode,
		RoleName:    req.RoleName,
		DataScope:   req.DataScope,
		ExtScopes:   extBytes,
		Sort:        req.Sort,
		Status:      req.Status,
		Remark:      req.Remark,
	}
	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		if err := db.Create(r).Error; err != nil {
			return err
		}
		return saveRoleGrants(db, tid, r.ID, req.MenuIDs, req.DeptIDs, req.WarehouseIDs)
	})
	return r, err
}

func (s *Service) UpdateRoleAndGrants(ctx context.Context, id uuid.UUID, req SaveRoleReq) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	if req.WarehouseScope == "" {
		req.WarehouseScope = "all"
	}
	extBytes, _ := json.Marshal(roleExtScope{WarehouseScope: req.WarehouseScope})
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		if err := db.Model(&SysRole{}).Where("id = ?", id).Updates(map[string]any{
			"role_name":  req.RoleName,
			"data_scope": req.DataScope,
			"ext_scopes": extBytes,
			"sort":       req.Sort,
			"status":     req.Status,
			"remark":     req.Remark,
			"updated_by": s.currentUser(ctx),
		}).Error; err != nil {
			return err
		}
		return saveRoleGrants(db, tid, id, req.MenuIDs, req.DeptIDs, req.WarehouseIDs)
	})
}

func (s *Service) DeleteRole(ctx context.Context, id uuid.UUID) error {
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Where("id = ?", id).Delete(&SysRole{}).Error)
}

func saveRoleGrants(db *gorm.DB, tid, roleID uuid.UUID, menuIDs, deptIDs, whIDs []uuid.UUID) error {
	if err := db.Exec("DELETE FROM sys_role_menu WHERE tenant_id = ? AND role_id = ?", tid, roleID).Error; err != nil {
		return err
	}
	for _, mid := range menuIDs {
		if err := db.Exec("INSERT INTO sys_role_menu (tenant_id, role_id, menu_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", tid, roleID, mid).Error; err != nil {
			return err
		}
	}
	if err := db.Exec("DELETE FROM sys_role_dept WHERE tenant_id = ? AND role_id = ?", tid, roleID).Error; err != nil {
		return err
	}
	for _, did := range deptIDs {
		if err := db.Exec("INSERT INTO sys_role_dept (tenant_id, role_id, dept_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", tid, roleID, did).Error; err != nil {
			return err
		}
	}
	if err := db.Exec("DELETE FROM sys_role_warehouse WHERE tenant_id = ? AND role_id = ?", tid, roleID).Error; err != nil {
		return err
	}
	for _, wid := range whIDs {
		if err := db.Exec("INSERT INTO sys_role_warehouse (tenant_id, role_id, warehouse_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", tid, roleID, wid).Error; err != nil {
			return err
		}
	}
	return nil
}

// ==================== 4. 菜单与按钮权限 CRUD + 一键初始化默认菜单树 ====================

func (s *Service) ListMenus(ctx context.Context) ([]SysMenu, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []SysMenu
	err = db.Order("sort ASC, created_at ASC").Find(&list).Error
	return list, err
}

func (s *Service) CreateMenu(ctx context.Context, m *SysMenu) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	op := s.currentUser(ctx)
	m.ID = pgdb.NewUUIDv7()
	m.TenantID = tid
	m.CreatedBy = op
	m.UpdatedBy = op
	if m.Status == 0 {
		m.Status = 1
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Create(m).Error)
}

func (s *Service) UpdateMenu(ctx context.Context, id uuid.UUID, patch map[string]any) error {
	patch["updated_by"] = s.currentUser(ctx)
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Model(&SysMenu{}).Where("id = ?", id).Updates(patch).Error)
}

func (s *Service) DeleteMenu(ctx context.Context, id uuid.UUID) error {
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	var childCnt int64
	_ = db.Model(&SysMenu{}).Where("parent_id = ?", id).Count(&childCnt).Error
	if childCnt > 0 {
		return httpx.BizErr("请先删除下级子菜单/按钮")
	}
	return pgdb.TranslateError(db.Where("id = ?", id).Delete(&SysMenu{}).Error)
}

// InitDefaultMenus 为当前租户一键写入标准 ERP 菜单树、按钮权限及敏感价格/成本字段权限（幂等）。
func (s *Service) InitDefaultMenus(ctx context.Context) (int, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return 0, err
	}
	type seedMenu struct {
		code, parentCode, title, path, perms, icon string
		mtype                                      int16
		sort                                       int
	}
	seeds := []seedMenu{
		{"dashboard", "", "供应链驾驶舱", "/dashboard", "scm:dashboard:view", "Odometer", 1, 10},

		{"dir_master", "", "基础资料中心", "/scm/master", "", "Box", 0, 20},
		{"scm_items", "dir_master", "物料 / SKU 档案", "/scm/master/items", "scm:item:list", "", 1, 21},
		{"scm_items_add", "scm_items", "新建/编辑物料", "", "scm:item:add", "", 2, 22},
		{"scm_partners", "dir_master", "供应商与客户", "/scm/master/partners", "scm:partner:list", "", 1, 23},
		{"scm_warehouses", "dir_master", "仓库与库位", "/scm/master/warehouses", "scm:warehouse:list", "", 1, 24},

		{"dir_pur", "", "采购管理", "/scm/pur", "", "ShoppingCart", 0, 30},
		{"scm_po", "dir_pur", "采购订单与收货", "/scm/pur/orders", "scm:po:list", "", 1, 31},
		{"scm_po_add", "scm_po", "新建采购订单", "", "scm:po:add", "", 2, 32},
		{"scm_po_approve", "scm_po", "审核采购订单", "", "scm:po:approve", "", 2, 33},
		{"scm_po_receive", "scm_po", "收货过账入库", "", "scm:grn:post", "", 2, 34},
		{"scm_pur_price", "scm_po", "查看采购价与金额（字段权限）", "", "scm:pur_price:view", "", 2, 35},

		{"dir_sal", "", "销售与发货", "/scm/sal", "", "Sell", 0, 40},
		{"scm_so", "dir_sal", "销售订单与出库", "/scm/sal/orders", "scm:so:list", "", 1, 41},
		{"scm_so_add", "scm_so", "新建销售订单", "", "scm:so:add", "", 2, 42},
		{"scm_so_approve", "scm_so", "审核销售订单与锁库", "", "scm:so:approve", "", 2, 43},
		{"scm_dn_post", "scm_so", "出库过账核销", "", "scm:dn:post", "", 2, 44},
		{"scm_sal_price", "scm_so", "查看销售价与金额（字段权限）", "", "scm:sal_price:view", "", 2, 45},
		{"scm_shipments", "dir_sal", "发货物流与退货", "/scm/sal/shipments", "scm:shipment:list", "", 1, 46},

		{"dir_inv", "", "库存业务核心", "/scm/inv", "", "Files", 0, 50},
		{"scm_stocks", "dir_inv", "实时库存（四维）", "/scm/inv/stocks", "scm:inv:stock", "", 1, 51},
		{"scm_inv_cost", "scm_stocks", "查看库存成本与金额（字段权限）", "", "scm:inv_cost:view", "", 2, 52},
		{"scm_inv_ops", "dir_inv", "调拨 / 盘点 / 追溯", "/scm/inv/ops", "scm:inv:ops", "", 1, 53},
		{"scm_ledgers", "dir_inv", "不可变库存流水", "/scm/inv/ledgers", "scm:inv:ledger", "", 1, 54},

		{"scm_mfg", "", "BOM 与轻量生产", "/scm/mfg", "scm:mfg:list", "Tools", 1, 60},
		{"scm_reports", "", "收发存报表与预警", "/scm/reports", "scm:report:view", "DataAnalysis", 1, 70},

		{"dir_sys", "", "系统与权限管理", "/sys", "", "Setting", 0, 80},
		{"sys_rbac", "dir_sys", "权限管理（用户/角色/菜单/部门）", "/sys/rbac", "sys:rbac:manage", "", 1, 81},
		{"sys_settings", "dir_sys", "单据编码规则", "/sys/settings", "sys:coderule:list", "", 1, 82},
		{"sys_tenants", "dir_sys", "多租户运营管理", "/sys/tenants", "plat:tenant:manage", "", 1, 83},
	}

	inserted := 0
	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		codeToID := make(map[string]uuid.UUID)
		var existing []SysMenu
		_ = db.Find(&existing).Error
		for _, m := range existing {
			codeToID[m.MenuCode] = m.ID
		}

		for _, sm := range seeds {
			if _, ok := codeToID[sm.code]; ok {
				continue
			}
			var parentID *uuid.UUID
			if sm.parentCode != "" {
				if pid, ok := codeToID[sm.parentCode]; ok {
					p := pid
					parentID = &p
				}
			}
			m := SysMenu{
				TenantModel: pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: "system", UpdatedBy: "system"},
				ParentID:    parentID,
				MenuCode:    sm.code,
				MenuType:    sm.mtype,
				Title:       sm.title,
				Path:        sm.path,
				Icon:        sm.icon,
				Perms:       sm.perms,
				Visible:     sm.mtype != 2,
				Sort:        sm.sort,
				Status:      1,
			}
			if err := db.Create(&m).Error; err != nil {
				return fmt.Errorf("seed menu %s: %w", sm.code, err)
			}
			codeToID[sm.code] = m.ID
			inserted++
		}
		return nil
	})
	return inserted, err
}
