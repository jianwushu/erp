package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/cache"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/i18n"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	sessionKeyPrefix = "core:session:"
	refreshKeyPrefix = "core:refresh:"
	loginFailPrefix  = "core:login_fail:"
	tokenVerPrefix   = "core:tver:"
	refreshLockKey   = "core:refresh_lock:"
)

// storedSession 持久化在缓存中的完整会话，包含对外 JSON 隐藏的 RefreshToken。
type storedSession struct {
	auth.Session
	RefreshToken string `json:"refreshToken"`
}

type LoginReq struct {
	Username    string         `json:"username" binding:"required"`
	Password    string         `json:"password" binding:"required"`
	CaptchaID   string         `json:"captchaId"`
	CaptchaCode string         `json:"captchaCode"`
	Extra       map[string]any `json:"extra"`
}

func (s *Service) Login(ctx context.Context, req LoginReq, ip, ua string) (*auth.TokenPair, error) {
	req.Username = strings.TrimSpace(req.Username)

	lc := &ext.LoginContext{
		Username: req.Username,
		ClientIP: ip,
		Extra:    req.Extra,
		Claims:   make(map[string]any),
	}
	if resolver := s.k.Ext.IdentityResolver.Get(); resolver != nil {
		var err error
		ctx, err = resolver(ctx, lc)
		if err != nil {
			return nil, err
		}
	}

	if !s.VerifyCaptcha(ctx, req.CaptchaID, req.CaptchaCode) {
		s.writeLoginLog(ctx, req.Username, ip, ua, 0, i18n.T(ctx, "core.auth.invalid_captcha"))
		return nil, httpx.BadRequestKey("core.auth.invalid_captcha")
	}

	for _, item := range s.k.Ext.LoginHook.Items() {
		var err error
		ctx, err = item.Value(ctx, lc)
		if err != nil {
			s.writeLoginLog(ctx, req.Username, ip, ua, 0, err.Error())
			return nil, err
		}
	}

	maxRetry := s.GetConfigInt(ctx, "sys.login.maxRetry", 5)
	lockMins := s.GetConfigInt(ctx, "sys.login.lockMinutes", 15)
	if lockMins <= 0 {
		lockMins = 15
	}
	failKey := loginFailPrefix + req.Username + "|" + ip
	if maxRetry > 0 {
		if cntStr, err := s.k.Cache.Get(ctx, failKey); err == nil {
			if cnt, _ := strconv.Atoi(cntStr); cnt >= maxRetry {
				s.writeLoginLog(ctx, req.Username, ip, ua, 0, i18n.T(ctx, "core.auth.account_locked", lockMins))
				return nil, httpx.UnauthorizedKey("core.auth.account_locked", lockMins)
			}
		}
	}

	var user model.SysUser
	if err := pgdb.DB(ctx).Where("username = ?", req.Username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if maxRetry > 0 {
				_, _ = s.k.Cache.Incr(ctx, failKey, time.Duration(lockMins)*time.Minute)
			}
			s.writeLoginLog(ctx, req.Username, ip, ua, 0, i18n.T(ctx, "core.auth.invalid_credentials"))
			return nil, httpx.UnauthorizedKey("core.auth.invalid_credentials")
		}
		return nil, err
	}
	if isSvc, _ := user.Ext["isServiceAccount"].(bool); isSvc {
		s.writeLoginLog(ctx, req.Username, ip, ua, 0, i18n.T(ctx, "core.auth.service_account_no_login"))
		return nil, httpx.UnauthorizedKey("core.auth.service_account_no_login")
	}
	if !auth.VerifyPassword(user.PasswordHash, req.Password) {
		if maxRetry > 0 {
			_, _ = s.k.Cache.Incr(ctx, failKey, time.Duration(lockMins)*time.Minute)
		}
		s.writeLoginLog(ctx, req.Username, ip, ua, 0, i18n.T(ctx, "core.auth.invalid_credentials"))
		return nil, httpx.UnauthorizedKey("core.auth.invalid_credentials")
	}
	if user.Status != 1 {
		s.writeLoginLog(ctx, req.Username, ip, ua, 0, i18n.T(ctx, "core.auth.account_disabled"))
		return nil, httpx.UnauthorizedKey("core.auth.account_disabled")
	}
	_ = s.k.Cache.Del(ctx, failKey)

	isAdmin, err := s.isUserAdmin(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	pair, err := s.issueSession(ctx, &user, isAdmin, lc.Claims, ip, ua)
	if err != nil {
		return nil, err
	}
	s.writeLoginLog(ctx, req.Username, ip, ua, 1, i18n.T(ctx, "core.auth.login_success"))
	return pair, nil
}

func (s *Service) issueSession(ctx context.Context, user *model.SysUser, isAdmin bool, extra map[string]any, ip, ua string) (*auth.TokenPair, error) {
	sid, err := auth.NewOpaqueToken(18)
	if err != nil {
		return nil, err
	}
	refreshToken, err := auth.NewOpaqueToken(32)
	if err != nil {
		return nil, err
	}

	deptName := ""
	if user.DeptID != nil {
		var dept model.SysDept
		if err := pgdb.DB(ctx).Select("name").Where("id = ?", *user.DeptID).First(&dept).Error; err == nil {
			deptName = dept.Name
		}
	}

	now := time.Now()
	sess := auth.Session{
		SessionID:    sid,
		UserID:       user.ID,
		Username:     user.Username,
		Nickname:     user.Nickname,
		DeptName:     deptName,
		TokenVersion: user.TokenVersion,
		RefreshToken: refreshToken,
		Extra:        extra,
		IP:           ip,
		UserAgent:    ua,
		LoginAt:      now,
		LastActiveAt: now,
	}
	if err := s.saveSession(ctx, &sess); err != nil {
		return nil, err
	}
	_ = s.k.Cache.Set(ctx, tokenVerPrefix+user.ID.String(), strconv.Itoa(user.TokenVersion), s.k.JWT.RefreshTTL())

	access, err := s.k.JWT.SignAccess(auth.Identity{
		UserID:       user.ID,
		Username:     user.Username,
		Nickname:     user.Nickname,
		DeptID:       user.DeptID,
		SessionID:    sid,
		TokenVersion: user.TokenVersion,
		IsAdmin:      isAdmin,
		Extra:        extra,
	})
	if err != nil {
		return nil, err
	}
	return &auth.TokenPair{
		AccessToken:  access,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.k.JWT.AccessTTL().Seconds()),
	}, nil
}

func (s *Service) saveSession(ctx context.Context, sess *auth.Session) error {
	rec := storedSession{
		Session:      *sess,
		RefreshToken: sess.RefreshToken,
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	ttl := s.k.JWT.RefreshTTL()
	if err := s.k.Cache.Set(ctx, sessionKeyPrefix+sess.SessionID, string(b), ttl); err != nil {
		return err
	}
	refreshVal := sess.SessionID
	if tid, ok := tenant.IDFromCtx(ctx); ok {
		refreshVal = tid.String() + "|" + sess.SessionID
	}
	return s.k.Cache.Set(ctx, refreshKeyPrefix+sess.RefreshToken, refreshVal, ttl)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*auth.TokenPair, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil, httpx.UnauthorizedKey("core.auth.refresh_required")
	}
	unlock, locked, err := s.k.Cache.TryLock(ctx, refreshLockKey+refreshToken, 10*time.Second)
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, httpx.UnauthorizedKey("core.auth.refresh_invalid")
	}
	defer unlock()

	refreshVal, err := s.k.Cache.Get(ctx, refreshKeyPrefix+refreshToken)
	if err != nil {
		return nil, httpx.UnauthorizedKey("core.auth.refresh_invalid")
	}
	_ = s.k.Cache.Del(ctx, refreshKeyPrefix+refreshToken)

	sid := refreshVal
	var tid uuid.UUID
	if parts := strings.SplitN(refreshVal, "|", 2); len(parts) == 2 {
		if parsed, parseErr := uuid.Parse(parts[0]); parseErr == nil {
			tid = parsed
			ctx = tenant.WithID(ctx, tid)
		}
		sid = parts[1]
	}

	raw, err := s.k.Cache.Get(ctx, sessionKeyPrefix+sid)
	if err != nil {
		return nil, httpx.UnauthorizedKey("core.auth.session_expired")
	}
	var rec storedSession
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return nil, httpx.UnauthorizedKey("core.auth.session_expired")
	}
	sess := rec.Session

	if tid == uuid.Nil && sess.Extra != nil {
		if rawTid, ok := sess.Extra["tid"].(string); ok {
			if parsed, parseErr := uuid.Parse(rawTid); parseErr == nil {
				tid = parsed
			}
		}
	}

	var pair *auth.TokenPair
	runInCtx := func(execCtx context.Context) error {
		var user model.SysUser
		if err := pgdb.DB(execCtx).Where("id = ?", sess.UserID).First(&user).Error; err != nil {
			return httpx.UnauthorizedKey("core.auth.session_expired")
		}
		if user.Status != 1 || user.TokenVersion != sess.TokenVersion {
			_ = s.k.Cache.Del(execCtx, sessionKeyPrefix+sid)
			return httpx.UnauthorizedKey("core.auth.token_version_changed")
		}

		isAdmin, err := s.isUserAdmin(execCtx, user.ID)
		if err != nil {
			return err
		}
		newRefresh, err := auth.NewOpaqueToken(32)
		if err != nil {
			return err
		}
		sess.RefreshToken = newRefresh
		sess.LastActiveAt = time.Now()
		if err := s.saveSession(execCtx, &sess); err != nil {
			return err
		}
		access, err := s.k.JWT.SignAccess(auth.Identity{
			UserID:       user.ID,
			Username:     user.Username,
			Nickname:     user.Nickname,
			DeptID:       user.DeptID,
			SessionID:    sess.SessionID,
			TokenVersion: user.TokenVersion,
			IsAdmin:      isAdmin,
			Extra:        sess.Extra,
		})
		if err != nil {
			return err
		}
		pair = &auth.TokenPair{
			AccessToken:  access,
			RefreshToken: newRefresh,
			ExpiresIn:    int64(s.k.JWT.AccessTTL().Seconds()),
		}
		return nil
	}

	if tid != uuid.Nil {
		if err := tenant.With(ctx, tid, runInCtx); err != nil {
			return nil, err
		}
	} else {
		if err := runInCtx(ctx); err != nil {
			return nil, err
		}
	}
	return pair, nil
}

func (s *Service) Logout(ctx context.Context) error {
	id, ok := auth.FromCtx(ctx)
	if !ok {
		return nil
	}
	return s.ForceLogout(ctx, id.SessionID)
}

func (s *Service) ValidateSession(ctx context.Context, id *auth.Identity) error {
	raw, err := s.k.Cache.Get(ctx, sessionKeyPrefix+id.SessionID)
	if err != nil {
		if errors.Is(err, cache.ErrNotFound) {
			return httpx.UnauthorizedKey("core.auth.session_kicked")
		}
		return err
	}
	var sess auth.Session
	if err := json.Unmarshal([]byte(raw), &sess); err != nil {
		return httpx.UnauthorizedKey("core.auth.session_expired")
	}
	if verStr, err := s.k.Cache.Get(ctx, tokenVerPrefix+id.UserID.String()); err == nil {
		if curVer, _ := strconv.Atoi(verStr); curVer > id.TokenVersion {
			return httpx.UnauthorizedKey("core.auth.token_version_changed")
		}
		return nil
	} else if !errors.Is(err, cache.ErrNotFound) {
		return err
	}
	// 缓存未命中时回源数据库校验 token_version 与账号状态（Fail-Closed）
	var user model.SysUser
	if err := pgdb.DB(ctx).Select("status, token_version").Where("id = ?", id.UserID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.UnauthorizedKey("core.auth.session_expired")
		}
		return err
	}
	_ = s.k.Cache.Set(ctx, tokenVerPrefix+id.UserID.String(), strconv.Itoa(user.TokenVersion), s.k.JWT.RefreshTTL())
	if user.Status != 1 || user.TokenVersion > id.TokenVersion {
		return httpx.UnauthorizedKey("core.auth.token_version_changed")
	}
	return nil
}

func (s *Service) LoadPrincipal(ctx context.Context, userID uuid.UUID) (*auth.Identity, error) {
	var user model.SysUser
	if err := pgdb.DB(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.UnauthorizedKey("core.auth.session_expired")
		}
		return nil, err
	}
	if user.Status != 1 {
		return nil, httpx.UnauthorizedKey("core.auth.account_disabled")
	}
	isAdmin, err := s.isUserAdmin(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return &auth.Identity{
		UserID:       user.ID,
		Username:     user.Username,
		Nickname:     user.Nickname,
		DeptID:       user.DeptID,
		TokenVersion: user.TokenVersion,
		IsAdmin:      isAdmin,
	}, nil
}

func (s *Service) LoadScope(ctx context.Context, userID uuid.UUID, deptID *uuid.UUID, isAdmin bool) (*authz.Scope, error) {
	sc := &authz.Scope{
		UserID:      userID,
		DeptID:      deptID,
		IsAdmin:     isAdmin,
		Permissions: make(map[string]struct{}),
	}
	db := pgdb.DB(ctx)

	// 多租户模式下按租户套餐（MenuFilter）计算可用权限集合，避免套餐仅停留在菜单展示层。
	scopeByPackage := s.k != nil && s.k.HasModule("tenant")
	filterMenus := func(menus []ext.MenuItem) ([]ext.MenuItem, error) {
		if s.k == nil || len(s.k.Ext.MenuFilter.Items()) == 0 {
			return menus, nil
		}
		var err error
		for _, f := range s.k.Ext.MenuFilter.Items() {
			menus, err = f.Value(ctx, menus)
			if err != nil {
				return nil, err
			}
		}
		return menus, nil
	}
	menusToPerms := func(items []ext.MenuItem) map[string]struct{} {
		perms := make(map[string]struct{}, len(items))
		for _, it := range items {
			if p := strings.TrimSpace(it.Perms); p != "" {
				perms[p] = struct{}{}
			}
		}
		return perms
	}
	loadAdminScope := func() error {
		sc.IsAdmin = true
		sc.AllData = true
		if !scopeByPackage {
			return nil
		}
		var rows []model.SysMenu
		if err := db.Select("id", "module", "perms").
			Where("status = 1 AND module IN ?", s.k.RegisteredModules()).
			Find(&rows).Error; err != nil {
			return err
		}
		items := make([]ext.MenuItem, 0, len(rows))
		for _, m := range rows {
			items = append(items, ext.MenuItem{ID: m.ID, Module: m.Module, Perms: m.Perms})
		}
		items, err := filterMenus(items)
		if err != nil {
			return err
		}
		sc.Permissions = menusToPerms(items)
		sc.PermsExplicit = true
		return nil
	}
	if isAdmin {
		if err := loadAdminScope(); err != nil {
			return nil, err
		}
		return sc, nil
	}

	var roles []model.SysRole
	err := db.Table("sys_role r").
		Joins("JOIN sys_user_role ur ON ur.role_id = r.id").
		Where("ur.user_id = ? AND r.status = 1 AND r.deleted_at IS NULL", userID).
		Find(&roles).Error
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		sc.SelfOnly = true
		return sc, nil
	}

	roleIDs := make([]uuid.UUID, 0, len(roles))
	var customRoleIDs []uuid.UUID
	for _, r := range roles {
		if r.Code == coreapi.RoleCodeSuperAdmin && r.IsBuiltin {
			if err := loadAdminScope(); err != nil {
				return nil, err
			}
			return sc, nil
		}
		roleIDs = append(roleIDs, r.ID)
		switch r.DataScope {
		case authz.ScopeAll:
			sc.AllData = true
		case authz.ScopeCustomDept:
			customRoleIDs = append(customRoleIDs, r.ID)
		case authz.ScopeOwnDept:
			sc.OwnDeptOnly = true
		case authz.ScopeDeptAndBelow:
			sc.OwnDeptAndSub = true
		case authz.ScopeSelfOnly:
			sc.SelfOnly = true
		}
	}

	if len(customRoleIDs) > 0 && !sc.AllData {
		var deptIDs []uuid.UUID
		if err := db.Table("sys_role_dept").Where("role_id IN ?", customRoleIDs).Pluck("dept_id", &deptIDs).Error; err != nil {
			return nil, err
		}
		sc.CustomDeptIDs = deptIDs
	}

	var menuRows []model.SysMenu
	if err := db.Table("sys_menu m").
		Select("DISTINCT m.id, m.module, m.perms").
		Joins("JOIN sys_role_menu rm ON rm.menu_id = m.id").
		Where("rm.role_id IN ? AND m.status = 1 AND m.deleted_at IS NULL", roleIDs).
		Find(&menuRows).Error; err != nil {
		return nil, err
	}
	items := make([]ext.MenuItem, 0, len(menuRows))
	for _, m := range menuRows {
		items = append(items, ext.MenuItem{ID: m.ID, Module: m.Module, Perms: m.Perms})
	}
	items, err = filterMenus(items)
	if err != nil {
		return nil, err
	}
	for p := range menusToPerms(items) {
		sc.Permissions[p] = struct{}{}
	}
	return sc, nil
}

func (s *Service) GetMe(ctx context.Context) (map[string]any, error) {
	id, ok := auth.FromCtx(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	sc, _ := authz.FromCtx(ctx)

	var user model.SysUser
	if err := pgdb.DB(ctx).Where("id = ?", id.UserID).First(&user).Error; err != nil {
		return nil, err
	}

	perms := make([]string, 0)
	if sc != nil {
		if sc.IsAdmin && !sc.PermsExplicit {
			perms = append(perms, "*")
		} else {
			for p := range sc.Permissions {
				perms = append(perms, p)
			}
			sort.Strings(perms)
		}
	}

	menus, err := s.GetUserMenuTree(ctx, id.UserID, sc != nil && sc.IsAdmin)
	if err != nil {
		return nil, err
	}

	resp := map[string]any{
		"user":        user,
		"isAdmin":     sc != nil && sc.IsAdmin,
		"permissions": perms,
		"menus":       menus,
		"siteConfig":  s.GetSiteConfig(ctx),
	}
	for _, item := range s.k.Ext.MeExtender.Items() {
		if err := item.Value(ctx, resp); err != nil {
			return nil, err
		}
	}
	return resp, nil
}

func (s *Service) UpdateProfile(ctx context.Context, nickname, email, phone, gender string) error {
	id, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	return pgdb.DB(ctx).Model(&model.SysUser{}).Where("id = ?", id.UserID).Updates(map[string]any{
		"nickname": nickname,
		"email":    email,
		"phone":    phone,
		"gender":   gender,
	}).Error
}

func (s *Service) ChangePassword(ctx context.Context, oldPwd, newPwd string) error {
	id, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	if len(newPwd) < 6 {
		return httpx.BadRequestKey("core.auth.password_too_short")
	}
	var user model.SysUser
	if err := pgdb.DB(ctx).Where("id = ?", id.UserID).First(&user).Error; err != nil {
		return err
	}
	if !auth.VerifyPassword(user.PasswordHash, oldPwd) {
		return httpx.BadRequestKey("core.auth.old_password_wrong")
	}
	hash, err := auth.HashPassword(newPwd)
	if err != nil {
		return err
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.SysUser{}).Where("id = ?", id.UserID).Update("password_hash", hash).Error; err != nil {
			return err
		}
		return s.bumpTokenVersion(txCtx, id.UserID)
	})
}

func (s *Service) bumpTokenVersion(ctx context.Context, userID uuid.UUID) error {
	var user model.SysUser
	// 行锁保证并发更新下 token_version 自增不丢失。
	if err := pgdb.DB(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "token_version").Where("id = ?", userID).First(&user).Error; err != nil {
		return err
	}
	nextVer := user.TokenVersion + 1
	if err := pgdb.DB(ctx).Model(&model.SysUser{}).Where("id = ?", userID).Update("token_version", nextVer).Error; err != nil {
		return err
	}
	key := tokenVerPrefix + userID.String()
	if err := s.k.Cache.Set(ctx, key, strconv.Itoa(nextVer), s.k.JWT.RefreshTTL()); err != nil {
		// 缓存写入失败时删除旧版本缓存，让后续会话校验回源数据库（Fail-Closed）。
		_ = s.k.Cache.Del(ctx, key)
	}
	return nil
}

func (s *Service) isUserAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	var cnt int64
	err := pgdb.DB(ctx).Table("sys_user_role ur").
		Joins("JOIN sys_role r ON r.id = ur.role_id").
		Where("ur.user_id = ? AND r.code = ? AND r.is_builtin = true AND r.status = 1 AND r.deleted_at IS NULL", userID, coreapi.RoleCodeSuperAdmin).
		Count(&cnt).Error
	return cnt > 0, err
}
