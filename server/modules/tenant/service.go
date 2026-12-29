package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"
	appkitTenant "base-admin/pkg/appkit/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	tenantMetaCachePrefix = "tenant:meta:"
	tenantMetaCacheTTL    = 30 * time.Second
)

// Config tenant 模块配置段（config.yaml 中的 tenant:）。
type Config struct {
	LoginMode   string `mapstructure:"login_mode"`   // code（默认）| domain
	DefaultCode string `mapstructure:"default_code"` // login_mode=code 时可选默认租户编码
}

func (c *Config) normalize() {
	c.LoginMode = strings.ToLower(strings.TrimSpace(c.LoginMode))
	if c.LoginMode != "domain" {
		c.LoginMode = "code"
	}
	c.DefaultCode = strings.TrimSpace(c.DefaultCode)
}

type tenantMeta struct {
	ID        uuid.UUID  `json:"id"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	PackageID *uuid.UUID `json:"packageId,omitempty"`
	ExpireAt  *time.Time `json:"expireAt,omitempty"`
	Status    int16      `json:"status"`
}

type Service struct {
	k       *boot.Kernel
	cfg     Config
	scope   *callbackDBScope
	runner  *callbackTenantRunner
	userDir coreapi.UserDirectory
}

func newService(k *boot.Kernel, cfg Config, scope *callbackDBScope, runner *callbackTenantRunner, userDirs ...coreapi.UserDirectory) *Service {
	var userDir coreapi.UserDirectory
	if len(userDirs) > 0 {
		userDir = userDirs[0]
	}
	return &Service{k: k, cfg: cfg, scope: scope, runner: runner, userDir: userDir}
}

// fillAuditNames 回填平台表列表的创建人 / 更新人显示名（平台视角查询，避免跨租户查不到用户）。
func (s *Service) fillAuditNames(ctx context.Context, list []SysTenant, pkgList []SysTenantPackage) {
	if s.userDir == nil {
		return
	}
	ids := make([]uuid.UUID, 0, (len(list)+len(pkgList))*2)
	for i := range list {
		if list[i].CreatedBy != nil {
			ids = append(ids, *list[i].CreatedBy)
		}
		if list[i].UpdatedBy != nil {
			ids = append(ids, *list[i].UpdatedBy)
		}
	}
	for i := range pkgList {
		if pkgList[i].CreatedBy != nil {
			ids = append(ids, *pkgList[i].CreatedBy)
		}
		if pkgList[i].UpdatedBy != nil {
			ids = append(ids, *pkgList[i].UpdatedBy)
		}
	}
	if len(ids) == 0 {
		return
	}
	names, err := s.userDir.UserNames(s.runner.AsPlatform(ctx), ids)
	if err != nil {
		return
	}
	for i := range list {
		if list[i].CreatedBy != nil {
			list[i].CreatedByName = names[*list[i].CreatedBy]
		}
		if list[i].UpdatedBy != nil {
			list[i].UpdatedByName = names[*list[i].UpdatedBy]
		}
	}
	for i := range pkgList {
		if pkgList[i].CreatedBy != nil {
			pkgList[i].CreatedByName = names[*pkgList[i].CreatedBy]
		}
		if pkgList[i].UpdatedBy != nil {
			pkgList[i].UpdatedByName = names[*pkgList[i].UpdatedBy]
		}
	}
}

// ResolveIdentity 实现 ext.IdentityResolver：按登录入口识别并校验租户。
// 平台专属入口固定解析为 PlatformTenantID；普通入口按域名或租户编码解析，且禁止登录平台租户。
func (s *Service) ResolveIdentity(ctx context.Context, lc *ext.LoginContext) (context.Context, error) {
	pCtx := s.runner.AsPlatform(ctx)
	var t SysTenant
	var err error

	entry, _ := coreapi.LoginEntryFromCtx(ctx)
	if entry == coreapi.LoginEntryPlatform {
		err = pgdb.DB(pCtx).Where("id = ?", PlatformTenantID).First(&t).Error
	} else if s.cfg.LoginMode == "domain" {
		rawHost, _ := lc.Extra["_host"].(string)
		host := extractHost(rawHost)
		if host == "" {
			return ctx, httpx.UnauthorizedKey("tenant.not_found")
		}
		err = pgdb.DB(pCtx).Where("LOWER(domain) = ?", host).First(&t).Error
	} else {
		code, _ := lc.Extra["tenantCode"].(string)
		code = strings.TrimSpace(code)
		if code == "" {
			code = s.cfg.DefaultCode
		}
		if code == "" {
			return ctx, httpx.BadRequestKey("tenant.code_required")
		}
		err = pgdb.DB(pCtx).Where("code = ?", code).First(&t).Error
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ctx, httpx.UnauthorizedKey("tenant.not_found")
		}
		return ctx, err
	}
	if err := checkTenantEntryAccess(entry, t.ID, t.Status, t.ExpireAt); err != nil {
		return ctx, err
	}

	if lc.Claims == nil {
		lc.Claims = make(map[string]any)
	}
	lc.Claims["tid"] = t.ID.String()
	lc.Claims["tcode"] = t.Code
	lc.Claims["tname"] = t.Name

	return withPlatformFlag(appkitTenant.WithID(ctx, t.ID), false), nil
}

// AuthTenantMiddleware 挂载在 authedAPI 最前（Order=-100）：从 JWT Claims 注入租户 ID 并校验租户状态。
func (s *Service) AuthTenantMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		tid, ok := resolveTenantID(ctx)
		if !ok {
			httpx.Fail(c, httpx.UnauthorizedKey("tenant.context_missing"))
			c.Abort()
			return
		}
		meta, err := s.getTenantMeta(ctx, tid)
		if err != nil {
			httpx.Fail(c, err)
			c.Abort()
			return
		}
		expireAt := meta.ExpireAt
		if tid == PlatformTenantID {
			expireAt = nil
		}
		if err := checkTenantUsable(meta.Status, expireAt); err != nil {
			httpx.Fail(c, err)
			c.Abort()
			return
		}
		ctx = appkitTenant.WithID(ctx, tid)
		ctx = log.WithFields(ctx, zap.String("tid", tid.String()), zap.String("tcode", meta.Code))
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// PlatformOnlyMiddleware 仅允许平台租户访问租户与套餐管理接口。
func (s *Service) PlatformOnlyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tid, ok := resolveTenantID(c.Request.Context())
		if !ok || tid != PlatformTenantID {
			httpx.Fail(c, httpx.ForbiddenKey("tenant.platform_only"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// FilterMenus 实现 ext.MenuFilter：
// 1. 平台租户可查看全部菜单（含 tenant 模块菜单）；
// 2. 普通租户隐藏 tenant 模块菜单，并按所绑定的租户套餐过滤菜单范围。
func (s *Service) FilterMenus(ctx context.Context, items []ext.MenuItem) ([]ext.MenuItem, error) {
	tid, ok := resolveTenantID(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("tenant.context_missing")
	}
	if tid == PlatformTenantID {
		return items, nil
	}

	var allowedSet map[uuid.UUID]bool
	meta, err := s.getTenantMeta(ctx, tid)
	if err != nil {
		return nil, err
	}
	if meta.PackageID != nil && *meta.PackageID != uuid.Nil {
		var pkg SysTenantPackage
		err := pgdb.DB(s.runner.AsPlatform(ctx)).Where("id = ?", *meta.PackageID).First(&pkg).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// 套餐已被删除：不得回退为放行全部菜单，返回空菜单集合（失败即安全）。
				return filterMenuItems(items, false, map[uuid.UUID]bool{}), nil
			}
			return nil, err
		}
		if pkg.Status != 1 {
			// 套餐已停用：同样不放行任何菜单。
			return filterMenuItems(items, false, map[uuid.UUID]bool{}), nil
		}
		allowedSet = make(map[uuid.UUID]bool, len(pkg.MenuIDs))
		for _, mid := range pkg.MenuIDs {
			allowedSet[mid] = true
		}
	}

	return filterMenuItems(items, false, allowedSet), nil
}

func filterMenuItems(items []ext.MenuItem, isPlatform bool, allowedSet map[uuid.UUID]bool) []ext.MenuItem {
	if isPlatform {
		return items
	}
	out := make([]ext.MenuItem, 0, len(items))
	for _, it := range items {
		if it.Module == "tenant" {
			continue
		}
		if allowedSet != nil && !allowedSet[it.ID] {
			continue
		}
		out = append(out, it)
	}
	return out
}

// CurrentTenantPackage 当前租户绑定的套餐摘要（面向租户侧只读展示）。
type CurrentTenantPackage struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Remark string    `json:"remark,omitempty"`
	Status int16     `json:"status"`
}

// CurrentTenantInfo 当前已登录租户的只读摘要信息（含套餐与有效期）。
type CurrentTenantInfo struct {
	ID         uuid.UUID             `json:"id"`
	Code       string                `json:"code"`
	Name       string                `json:"name"`
	IsPlatform bool                  `json:"isPlatform"`
	ExpireAt   *time.Time            `json:"expireAt"`
	Package    *CurrentTenantPackage `json:"package,omitempty"`
}

// GetCurrentTenant 返回当前登录会话所属租户及其绑定套餐信息（供租户侧展示）。
func (s *Service) GetCurrentTenant(ctx context.Context) (*CurrentTenantInfo, error) {
	tid, ok := resolveTenantID(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("tenant.context_missing")
	}
	meta, err := s.getTenantMeta(ctx, tid)
	if err != nil {
		return nil, err
	}
	info := &CurrentTenantInfo{
		ID:         meta.ID,
		Code:       meta.Code,
		Name:       meta.Name,
		IsPlatform: meta.ID == PlatformTenantID,
		ExpireAt:   meta.ExpireAt,
	}
	if !info.IsPlatform && meta.PackageID != nil && *meta.PackageID != uuid.Nil {
		var pkg SysTenantPackage
		err := pgdb.DB(s.runner.AsPlatform(ctx)).
			Select("id, name, remark, status").
			Where("id = ?", *meta.PackageID).
			First(&pkg).Error
		if err == nil {
			info.Package = &CurrentTenantPackage{
				ID:     pkg.ID,
				Name:   pkg.Name,
				Remark: pkg.Remark,
				Status: pkg.Status,
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return info, nil
}

// ExtendMe 实现 ext.MeExtender：向 /system/auth/me 追加当前租户信息。
func (s *Service) ExtendMe(ctx context.Context, resp map[string]any) error {
	info, err := s.GetCurrentTenant(ctx)
	if err != nil || info == nil {
		return nil
	}
	tenantInfo := map[string]any{
		"id":         info.ID,
		"code":       info.Code,
		"name":       info.Name,
		"isPlatform": info.IsPlatform,
		"expireAt":   info.ExpireAt,
	}
	if info.Package != nil {
		tenantInfo["packageId"] = info.Package.ID
		tenantInfo["packageName"] = info.Package.Name
		tenantInfo["package"] = info.Package
	}
	resp["tenant"] = tenantInfo
	// 前端据此决定默认登录页与登录入口（platform 入口仅由 tenant 模块注册）
	if info.IsPlatform {
		resp["loginEntry"] = "platform"
	} else {
		resp["loginEntry"] = "default"
	}
	return nil
}

// EnsurePlatformTenantExists 启动校验：确认平台内置租户记录存在。
func (s *Service) EnsurePlatformTenantExists(ctx context.Context) error {
	pCtx, release := s.scope.Enter(s.runner.AsPlatform(s.k.DB.IntoCtx(ctx)))
	defer release()

	var cnt int64
	if err := pgdb.DB(pCtx).Model(&SysTenant{}).Where("id = ?", PlatformTenantID).Count(&cnt).Error; err != nil {
		return fmt.Errorf("检查平台租户记录失败: %w", err)
	}
	if cnt == 0 {
		return errors.New("缺少平台内置租户记录，请人工执行 server/modules/tenant/sql/seed.sql")
	}
	return nil
}

func (s *Service) getTenantMeta(ctx context.Context, tid uuid.UUID) (*tenantMeta, error) {
	key := tenantMetaCachePrefix + tid.String()
	if s.k.Cache != nil {
		if raw, err := s.k.Cache.Get(ctx, key); err == nil {
			var m tenantMeta
			if json.Unmarshal([]byte(raw), &m) == nil && m.ID == tid {
				return &m, nil
			}
		}
	}

	var t SysTenant
	if err := pgdb.DB(s.runner.AsPlatform(ctx)).Where("id = ?", tid).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.UnauthorizedKey("tenant.not_found")
		}
		return nil, err
	}
	m := &tenantMeta{
		ID:        t.ID,
		Code:      t.Code,
		Name:      t.Name,
		PackageID: t.PackageID,
		ExpireAt:  t.ExpireAt,
		Status:    t.Status,
	}
	if s.k.Cache != nil {
		if b, err := json.Marshal(m); err == nil {
			_ = s.k.Cache.Set(ctx, key, string(b), tenantMetaCacheTTL)
		}
	}
	return m, nil
}

func (s *Service) invalidateTenantMeta(ctx context.Context, tid uuid.UUID) {
	if s.k.Cache != nil && tid != uuid.Nil {
		_ = s.k.Cache.Del(ctx, tenantMetaCachePrefix+tid.String())
	}
}

func checkTenantEntryAccess(entry coreapi.LoginEntry, tenantID uuid.UUID, status int16, expireAt *time.Time) error {
	if entry != coreapi.LoginEntryPlatform && tenantID == PlatformTenantID {
		return httpx.UnauthorizedKey("tenant.platform_login_forbidden")
	}
	if tenantID == PlatformTenantID {
		expireAt = nil
	}
	return checkTenantUsable(status, expireAt)
}

func checkTenantUsable(status int16, expireAt *time.Time) error {
	if status != 1 {
		return httpx.UnauthorizedKey("tenant.disabled")
	}
	if expireAt != nil && expireAt.Before(time.Now()) {
		return httpx.UnauthorizedKey("tenant.expired")
	}
	return nil
}

func extractHost(rawHost string) string {
	rawHost = strings.TrimSpace(rawHost)
	if rawHost == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(rawHost); err == nil {
		return strings.ToLower(strings.TrimSpace(h))
	}
	return strings.ToLower(rawHost)
}

// =============================================================================
// 租户管理 CRUD（仅平台租户可调用）
// =============================================================================

type PublicTenantOption struct {
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	Expired  bool       `json:"expired"`
	ExpireAt *time.Time `json:"expireAt,omitempty"`
}

// ListPublicTenants 返回登录页下拉框所需的启用中普通租户列表（排除平台租户，保留已过期租户并标注状态，未过期优先排序）。
func (s *Service) ListPublicTenants(ctx context.Context) ([]PublicTenantOption, error) {
	var rows []struct {
		Code     string
		Name     string
		ExpireAt *time.Time
	}
	err := pgdb.DB(s.runner.AsPlatform(ctx)).
		Model(&SysTenant{}).
		Select("code, name, expire_at").
		Where("id <> ? AND status = 1", PlatformTenantID).
		Order("CASE WHEN expire_at IS NULL OR expire_at > now() THEN 0 ELSE 1 END ASC, created_at ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	now := time.Now()
	list := make([]PublicTenantOption, 0, len(rows))
	for _, r := range rows {
		expired := r.ExpireAt != nil && r.ExpireAt.Before(now)
		list = append(list, PublicTenantOption{
			Code:     r.Code,
			Name:     r.Name,
			Expired:  expired,
			ExpireAt: r.ExpireAt,
		})
	}
	return list, nil
}

type SaveTenantReq struct {
	Code          string     `json:"code" binding:"required"`
	Name          string     `json:"name" binding:"required"`
	Domain        string     `json:"domain"`
	PackageID     *uuid.UUID `json:"packageId"`
	ContactName   string     `json:"contactName"`
	ContactPhone  string     `json:"contactPhone"`
	ExpireAt      *time.Time `json:"expireAt"`
	Status        *int16     `json:"status"`
	Remark        string     `json:"remark"`
	AdminPassword string     `json:"adminPassword"` // 仅新建租户时使用，必填（至少 6 位）
}

func (s *Service) ListTenants(ctx context.Context, q httpx.PageQuery, keyword string, status *int16) (httpx.PageResult[SysTenant], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(s.runner.AsPlatform(ctx)).Model(&SysTenant{}).Where("id <> ?", PlatformTenantID)
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(code ILIKE ? OR name ILIKE ? OR domain ILIKE ?)", like, like, like)
	}
	if status != nil {
		db = db.Where("status = ?", *status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[SysTenant]{}, err
	}
	var list []SysTenant
	if err := db.Order("created_at ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[SysTenant]{}, err
	}
	if len(list) > 0 {
		pkgIDs := make([]uuid.UUID, 0, len(list))
		seen := make(map[uuid.UUID]bool)
		for _, item := range list {
			if item.PackageID != nil && *item.PackageID != uuid.Nil && !seen[*item.PackageID] {
				seen[*item.PackageID] = true
				pkgIDs = append(pkgIDs, *item.PackageID)
			}
		}
		if len(pkgIDs) > 0 {
			var pkgs []SysTenantPackage
			_ = pgdb.DB(s.runner.AsPlatform(ctx)).Select("id, name").Where("id IN ?", pkgIDs).Find(&pkgs).Error
			nameMap := make(map[uuid.UUID]string, len(pkgs))
			for _, p := range pkgs {
				nameMap[p.ID] = p.Name
			}
			for i := range list {
				if list[i].PackageID != nil {
					list[i].PackageName = nameMap[*list[i].PackageID]
				}
			}
		}
	}
	s.fillAuditNames(ctx, list, nil)
	return httpx.PageResult[SysTenant]{List: list, Total: total}, nil
}

func (s *Service) CreateTenant(ctx context.Context, req SaveTenantReq) (*SysTenant, error) {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Domain = strings.ToLower(strings.TrimSpace(req.Domain))
	if req.Code == "" || req.Name == "" {
		return nil, httpx.BadRequestKey("tenant.invalid_params")
	}
	adminPwd := strings.TrimSpace(req.AdminPassword)
	if adminPwd == "" {
		return nil, httpx.BadRequestKey("tenant.admin_password_required")
	}
	if len(adminPwd) < 6 {
		return nil, httpx.BadRequestKey("tenant.password_too_short")
	}
	if req.PackageID != nil && *req.PackageID != uuid.Nil {
		var cnt int64
		if err := pgdb.DB(s.runner.AsPlatform(ctx)).Model(&SysTenantPackage{}).Where("id = ?", *req.PackageID).Count(&cnt).Error; err != nil {
			return nil, err
		}
		if cnt == 0 {
			return nil, httpx.BadRequestKey("tenant.package_not_found")
		}
	}

	status := int16(1)
	if req.Status != nil {
		status = *req.Status
	}
	newID := pgdb.NewID()
	item := &SysTenant{
		BaseModel:    pgdb.BaseModel{ID: newID},
		Code:         req.Code,
		Name:         req.Name,
		Domain:       req.Domain,
		PackageID:    req.PackageID,
		ContactName:  strings.TrimSpace(req.ContactName),
		ContactPhone: strings.TrimSpace(req.ContactPhone),
		ExpireAt:     req.ExpireAt,
		Status:       status,
		Remark:       req.Remark,
	}

	// 在新租户上下文的单个事务内：写入 sys_tenant（非 RLS 表）并依次执行所有 TenantInitHook，任一失败整体回滚。
	err := s.runner.With(ctx, newID, func(tctx context.Context) error {
		return s.k.Tx.InTx(tctx, func(txCtx context.Context) error {
			if id, ok := auth.FromCtx(ctx); ok {
				uid := id.UserID
				item.CreatedBy = &uid
				item.UpdatedBy = &uid
			}
			if err := pgdb.DB(txCtx).Create(item).Error; err != nil {
				return translateTenantErr(err)
			}
			for _, hook := range s.k.Ext.TenantInitHook.Items() {
				if err := hook.Value(txCtx, newID, adminPwd); err != nil {
					return fmt.Errorf("tenant init hook[%s]: %w", hook.Owner, err)
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) UpdateTenant(ctx context.Context, id uuid.UUID, req SaveTenantReq) error {
	pCtx := s.runner.AsPlatform(ctx)
	var old SysTenant
	if err := pgdb.DB(pCtx).Where("id = ?", id).First(&old).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("tenant.not_found")
		}
		return err
	}
	status := old.Status
	if req.Status != nil {
		status = *req.Status
	}
	if id == PlatformTenantID && (status != 1 || req.ExpireAt != nil || (req.PackageID != nil && *req.PackageID != uuid.Nil)) {
		return httpx.BadRequestKey("tenant.platform_immutable")
	}
	if req.PackageID != nil && *req.PackageID != uuid.Nil {
		var cnt int64
		if err := pgdb.DB(pCtx).Model(&SysTenantPackage{}).Where("id = ?", *req.PackageID).Count(&cnt).Error; err != nil {
			return err
		}
		if cnt == 0 {
			return httpx.BadRequestKey("tenant.package_not_found")
		}
	}

	updates := map[string]any{
		"name":          strings.TrimSpace(req.Name),
		"domain":        strings.ToLower(strings.TrimSpace(req.Domain)),
		"package_id":    req.PackageID,
		"contact_name":  strings.TrimSpace(req.ContactName),
		"contact_phone": strings.TrimSpace(req.ContactPhone),
		"expire_at":     req.ExpireAt,
		"status":        status,
		"remark":        req.Remark,
	}
	// 平台内置租户不允许修改编码、套餐和有效期
	if id == PlatformTenantID {
		delete(updates, "package_id")
		delete(updates, "expire_at")
	} else if strings.TrimSpace(req.Code) != "" {
		updates["code"] = strings.TrimSpace(req.Code)
	}
	if err := pgdb.DB(pCtx).Model(&SysTenant{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return translateTenantErr(err)
	}
	s.invalidateTenantMeta(ctx, id)
	return nil
}

func (s *Service) DeleteTenant(ctx context.Context, id uuid.UUID) error {
	if id == PlatformTenantID {
		return httpx.BadRequestKey("tenant.platform_immutable")
	}
	if err := pgdb.DB(s.runner.AsPlatform(ctx)).Where("id = ?", id).Delete(&SysTenant{}).Error; err != nil {
		return err
	}
	s.invalidateTenantMeta(ctx, id)
	return nil
}

// =============================================================================
// 租户套餐 CRUD（仅平台租户可调用）
// =============================================================================

type SavePackageReq struct {
	Name    string      `json:"name" binding:"required"`
	MenuIDs []uuid.UUID `json:"menuIds"`
	Status  *int16      `json:"status"`
	Remark  string      `json:"remark"`
}

func (s *Service) ListPackages(ctx context.Context, q httpx.PageQuery, keyword string, status *int16) (httpx.PageResult[SysTenantPackage], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(s.runner.AsPlatform(ctx)).Model(&SysTenantPackage{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		db = db.Where("name ILIKE ?", "%"+kw+"%")
	}
	if status != nil {
		db = db.Where("status = ?", *status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[SysTenantPackage]{}, err
	}
	var list []SysTenantPackage
	if err := db.Order("created_at ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[SysTenantPackage]{}, err
	}
	s.fillAuditNames(ctx, nil, list)
	return httpx.PageResult[SysTenantPackage]{List: list, Total: total}, nil
}

func (s *Service) ListActivePackages(ctx context.Context) ([]SysTenantPackage, error) {
	var list []SysTenantPackage
	err := pgdb.DB(s.runner.AsPlatform(ctx)).
		Select("id, name, status").
		Where("status = 1").
		Order("created_at ASC").
		Find(&list).Error
	return list, err
}

func (s *Service) CreatePackage(ctx context.Context, req SavePackageReq) (*SysTenantPackage, error) {
	status := int16(1)
	if req.Status != nil {
		status = *req.Status
	}
	pkg := &SysTenantPackage{
		Name:    strings.TrimSpace(req.Name),
		MenuIDs: dedupUUIDs(req.MenuIDs),
		Status:  status,
		Remark:  req.Remark,
	}
	if err := pgdb.DB(s.runner.AsPlatform(ctx)).Create(pkg).Error; err != nil {
		return nil, err
	}
	return pkg, nil
}

func (s *Service) UpdatePackage(ctx context.Context, id uuid.UUID, req SavePackageReq) error {
	pCtx := s.runner.AsPlatform(ctx)
	var old SysTenantPackage
	if err := pgdb.DB(pCtx).Where("id = ?", id).First(&old).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("tenant.package_not_found")
		}
		return err
	}
	status := old.Status
	if req.Status != nil {
		status = *req.Status
	}
	return pgdb.DB(pCtx).Model(&SysTenantPackage{}).Where("id = ?", id).Updates(map[string]any{
		"name":     strings.TrimSpace(req.Name),
		"menu_ids": dedupUUIDs(req.MenuIDs),
		"status":   status,
		"remark":   req.Remark,
	}).Error
}

func (s *Service) DeletePackage(ctx context.Context, id uuid.UUID) error {
	pCtx := s.runner.AsPlatform(ctx)
	var refCnt int64
	if err := pgdb.DB(pCtx).Model(&SysTenant{}).Where("package_id = ?", id).Count(&refCnt).Error; err != nil {
		return err
	}
	if refCnt > 0 {
		return httpx.BadRequestKey("tenant.package_in_use")
	}
	return pgdb.DB(pCtx).Where("id = ?", id).Delete(&SysTenantPackage{}).Error
}

func dedupUUIDs(ids []uuid.UUID) UUIDArray {
	if len(ids) == 0 {
		return UUIDArray{}
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make(UUIDArray, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func translateTenantErr(err error) error {
	translated := pgdb.TranslateError(err)
	if errors.Is(translated, pgdb.ErrDuplicate) {
		msg := translated.Error()
		if strings.Contains(msg, "uk_sys_tenant_code") {
			return httpx.ConflictKey("tenant.code_exists")
		}
		if strings.Contains(msg, "uk_sys_tenant_domain") {
			return httpx.ConflictKey("tenant.domain_exists")
		}
	}
	return err
}
