package sys

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/authz"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ERP 仓库权限扩展 Key（存于 authz.ScopeInfo.Ext）
const (
	ExtKeyWarehouseAll = "warehouseScopeAll"
	ExtKeyWarehouseIDs = "allowedWarehouseIDs"
)

type Service struct {
	tx     *pgdb.TxManager
	jwtMgr *auth.JWTManager
}

func NewService(tx *pgdb.TxManager, jwtMgr *auth.JWTManager) *Service {
	return &Service{tx: tx, jwtMgr: jwtMgr}
}

// ==================== 实现 appkit/tenant.MetaResolver ====================

func (s *Service) ResolveByID(ctx context.Context, tenantID uuid.UUID) (*tenant.Info, error) {
	var row PlatTenant
	if err := s.tx.PlatformDB(ctx).Where("id = ?", tenantID).First(&row).Error; err != nil {
		return nil, pgdb.TranslateError(err)
	}
	return toTenantInfo(&row), nil
}

func (s *Service) ResolveByCode(ctx context.Context, tenantCode string) (*tenant.Info, error) {
	var row PlatTenant
	if err := s.tx.PlatformDB(ctx).Where("tenant_code = ?", tenantCode).First(&row).Error; err != nil {
		return nil, pgdb.TranslateError(err)
	}
	return toTenantInfo(&row), nil
}

func toTenantInfo(row *PlatTenant) *tenant.Info {
	status := row.Status
	if status == "active" && row.ExpireAt != nil && time.Now().After(*row.ExpireAt) {
		status = "expired"
	}
	return &tenant.Info{
		TenantID:      row.ID,
		TenantCode:    row.TenantCode,
		TenantName:    row.TenantName,
		IsolationMode: tenant.IsolationMode(row.IsolationMode),
		DatasourceID:  row.DatasourceID,
		PackageID:     row.PackageID,
		Status:        status,
	}
}

// ==================== 实现 appkit/authz.ScopeLoader ====================

type roleExtScope struct {
	WarehouseScope string `json:"warehouseScope"` // all / custom
}

func (s *Service) LoadUserScope(ctx context.Context, userID uuid.UUID) (*authz.ScopeInfo, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var user SysUser
	if err := db.Where("id = ?", userID).First(&user).Error; err != nil {
		return nil, err
	}
	if user.Status != 1 {
		return nil, httpx.Forbidden("账号已停用")
	}

	sc := &authz.ScopeInfo{
		UserID:        user.ID,
		Username:      user.Username,
		IsTenantAdmin: user.IsTenantAdmin,
		Permissions:   make(map[string]struct{}),
		Ext:           make(map[string]any),
	}
	if user.DeptID != nil {
		sc.DeptID = *user.DeptID
	}
	if user.IsTenantAdmin {
		sc.ScopeAll = true
		sc.Permissions["*"] = struct{}{}
		sc.Ext[ExtKeyWarehouseAll] = true
		return sc, nil
	}

	var roles []SysRole
	err = db.Table("sys_role r").
		Joins("JOIN sys_user_role ur ON ur.role_id = r.id AND ur.tenant_id = r.tenant_id").
		Where("ur.user_id = ? AND r.status = 1 AND r.deleted_at IS NULL", user.ID).
		Find(&roles).Error
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		sc.IncludeSelf = true
		sc.Ext[ExtKeyWarehouseAll] = false
		return sc, nil
	}

	roleIDs := make([]uuid.UUID, 0, len(roles))
	deptSet := make(map[uuid.UUID]struct{})
	whAll := false
	customWhRoleIDs := make([]uuid.UUID, 0)

	for _, r := range roles {
		roleIDs = append(roleIDs, r.ID)
		switch int(r.DataScope) {
		case authz.DataScopeAll:
			sc.ScopeAll = true
		case authz.DataScopeDept:
			if sc.DeptID != uuid.Nil {
				deptSet[sc.DeptID] = struct{}{}
			}
		case authz.DataScopeDeptAndChild:
			if sc.DeptID != uuid.Nil {
				var subIDs []uuid.UUID
				_ = db.Model(&SysDept{}).
					Where("tree_path LIKE ?", "%/"+sc.DeptID.String()+"/%").
					Pluck("id", &subIDs).Error
				deptSet[sc.DeptID] = struct{}{}
				for _, id := range subIDs {
					deptSet[id] = struct{}{}
				}
			}
		case authz.DataScopeSelf:
			sc.IncludeSelf = true
		case authz.DataScopeCustom:
			var customIDs []uuid.UUID
			_ = db.Table("sys_role_dept").Where("role_id = ?", r.ID).Pluck("dept_id", &customIDs).Error
			for _, id := range customIDs {
				deptSet[id] = struct{}{}
			}
		}

		var ext roleExtScope
		_ = json.Unmarshal(r.ExtScopes, &ext)
		if ext.WarehouseScope == "" || ext.WarehouseScope == "all" {
			whAll = true
		} else {
			customWhRoleIDs = append(customWhRoleIDs, r.ID)
		}
	}

	for id := range deptSet {
		sc.AllowedDeptIDs = append(sc.AllowedDeptIDs, id)
	}

	// 加载菜单与按钮权限点
	var perms []string
	_ = db.Table("sys_menu m").
		Joins("JOIN sys_role_menu rm ON rm.menu_id = m.id AND rm.tenant_id = m.tenant_id").
		Where("rm.role_id IN ? AND m.status = 1 AND m.deleted_at IS NULL AND m.perms <> ''", roleIDs).
		Pluck("DISTINCT m.perms", &perms).Error
	for _, p := range perms {
		sc.Permissions[p] = struct{}{}
	}

	// 预计算仓库权限
	sc.Ext[ExtKeyWarehouseAll] = whAll
	if !whAll && len(customWhRoleIDs) > 0 {
		var whIDs []uuid.UUID
		_ = db.Table("sys_role_warehouse").
			Where("role_id IN ?", customWhRoleIDs).
			Pluck("DISTINCT warehouse_id", &whIDs).Error
		sc.Ext[ExtKeyWarehouseIDs] = whIDs
	}

	return sc, nil
}

// GetUserMenus 获取当前用户被授权的可见菜单列表（目录与菜单，不含按钮）。
func (s *Service) GetUserMenus(ctx context.Context, userID uuid.UUID, isAdmin bool) ([]SysMenu, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []SysMenu
	if isAdmin {
		err = db.Where("status = 1 AND menu_type IN (0, 1) AND visible = TRUE").
			Order("sort ASC, created_at ASC").Find(&list).Error
		return list, err
	}
	err = db.Table("sys_menu m").
		Distinct("m.*").
		Joins("JOIN sys_role_menu rm ON rm.menu_id = m.id AND rm.tenant_id = m.tenant_id").
		Joins("JOIN sys_user_role ur ON ur.role_id = rm.role_id AND ur.tenant_id = rm.tenant_id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ur.tenant_id AND r.status = 1 AND r.deleted_at IS NULL").
		Where("ur.user_id = ? AND m.status = 1 AND m.deleted_at IS NULL AND m.menu_type IN (0, 1) AND m.visible = TRUE", userID).
		Order("m.sort ASC, m.created_at ASC").
		Find(&list).Error
	return list, err
}

// ==================== 登录认证 ====================

type LoginReq struct {
	TenantCode string `json:"tenantCode"`
	Username   string `json:"username" binding:"required"`
	Password   string `json:"password" binding:"required"`
	IsPlatform bool   `json:"isPlatform"`
}

type LoginResp struct {
	Token      string `json:"token"`
	TenantCode string `json:"tenantCode"`
	TenantName string `json:"tenantName"`
	Username   string `json:"username"`
	Nickname   string `json:"nickname"`
	IsAdmin    bool   `json:"isAdmin"`
	IsPlatform bool   `json:"isPlatform"`
}

func (s *Service) Login(ctx context.Context, req LoginReq) (*LoginResp, error) {
	if req.IsPlatform {
		var admin PlatAdmin
		if err := s.tx.PlatformDB(ctx).Where("username = ? AND deleted_at IS NULL", req.Username).First(&admin).Error; err != nil {
			return nil, httpx.BadRequest("账号或密码错误")
		}
		if admin.Status != 1 {
			return nil, httpx.Forbidden("账号已停用")
		}
		if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)); err != nil {
			return nil, httpx.BadRequest("账号或密码错误")
		}
		tok, err := s.jwtMgr.Issue(auth.Identity{
			UserID:     admin.ID,
			Username:   admin.Username,
			Nickname:   admin.Nickname,
			IsPlatform: true,
		})
		if err != nil {
			return nil, err
		}
		return &LoginResp{
			Token:      tok,
			Username:   admin.Username,
			Nickname:   admin.Nickname,
			IsPlatform: true,
		}, nil
	}

	if req.TenantCode == "" {
		req.TenantCode = "demo"
	}
	tInfo, err := s.ResolveByCode(ctx, req.TenantCode)
	if err != nil {
		return nil, httpx.BadRequest("企业编码不存在")
	}
	if tInfo.Status != "active" && tInfo.Status != "migrating" {
		return nil, tenant.ErrTenantSuspended
	}

	tCtx := tenant.WithTenant(ctx, tInfo)
	db, err := s.tx.WriteDB(tCtx)
	if err != nil {
		return nil, err
	}
	var user SysUser
	if err := db.Where("username = ?", req.Username).First(&user).Error; err != nil {
		return nil, httpx.BadRequest("账号或密码错误")
	}
	if user.Status != 1 {
		return nil, httpx.Forbidden("账号已停用")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, httpx.BadRequest("账号或密码错误")
	}

	now := time.Now().UTC()
	_ = db.Model(&user).Update("last_login_at", now).Error

	var deptID uuid.UUID
	if user.DeptID != nil {
		deptID = *user.DeptID
	}
	tok, err := s.jwtMgr.Issue(auth.Identity{
		UserID:        user.ID,
		Username:      user.Username,
		Nickname:      user.Nickname,
		TenantID:      tInfo.TenantID,
		TenantCode:    tInfo.TenantCode,
		DeptID:        deptID,
		IsTenantAdmin: user.IsTenantAdmin,
	})
	if err != nil {
		return nil, err
	}
	return &LoginResp{
		Token:      tok,
		TenantCode: tInfo.TenantCode,
		TenantName: tInfo.TenantName,
		Username:   user.Username,
		Nickname:   user.Nickname,
		IsAdmin:    user.IsTenantAdmin,
	}, nil
}

// ==================== 平台租户与基础系统 CRUD ====================

func (s *Service) ListTenants(ctx context.Context) ([]PlatTenant, error) {
	var list []PlatTenant
	err := s.tx.PlatformDB(ctx).Order("created_at DESC").Find(&list).Error
	return list, err
}

func (s *Service) CreateTenant(ctx context.Context, t *PlatTenant) error {
	if t.PackageID == uuid.Nil {
		// 默认绑定企业版套餐
		t.PackageID = uuid.MustParse("01900000-0000-7000-8000-000000000001")
	}
	if t.IsolationMode == "" {
		t.IsolationMode = "shared"
	}
	if t.Status == "" {
		t.Status = "active"
	}
	if err := s.tx.PlatformDB(ctx).Create(t).Error; err != nil {
		return pgdb.TranslateError(err)
	}
	return nil
}

func (s *Service) ListUsers(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[SysUser], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&SysUser{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("username ILIKE ? OR nickname ILIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []SysUser
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[SysUser]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

func (s *Service) CreateUser(ctx context.Context, username, password, nickname string, deptID *uuid.UUID, isAdmin bool) (*SysUser, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	id, _ := auth.FromContext(ctx)
	creator := ""
	if id != nil {
		creator = id.Username
	}
	u := &SysUser{
		TenantModel:   pgdb.TenantModel{CreatedBy: creator, UpdatedBy: creator},
		DeptID:        deptID,
		Username:      username,
		PasswordHash:  string(hash),
		Nickname:      nickname,
		IsTenantAdmin: isAdmin,
		Status:        1,
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return nil, err
	}
	if err := db.Create(u).Error; err != nil {
		return nil, pgdb.TranslateError(err)
	}
	return u, nil
}

func (s *Service) ListRoles(ctx context.Context) ([]SysRole, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []SysRole
	err = db.Order("sort ASC, created_at ASC").Find(&list).Error
	return list, err
}

func (s *Service) ListCodeRules(ctx context.Context) ([]SysCodeRule, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []SysCodeRule
	err = db.Order("rule_code ASC").Find(&list).Error
	return list, err
}

func (s *Service) UpdateCodeRule(ctx context.Context, id uuid.UUID, prefix, dateFmt, sep string, seqLen int16) error {
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	res := db.Model(&SysCodeRule{}).Where("id = ?", id).Updates(map[string]any{
		"prefix":      prefix,
		"date_format": dateFmt,
		"separator":   sep,
		"seq_length":  seqLen,
	})
	if res.Error != nil {
		return pgdb.TranslateError(res.Error)
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("%w: code rule", pgdb.ErrNotFound)
	}
	return nil
}
