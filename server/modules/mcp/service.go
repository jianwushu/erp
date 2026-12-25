package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/mcp/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"
	appkitTenant "base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	patPrefix         = "ba_pat_"
	rateLimitKey      = "mcp:rl:"
	patTenantCacheKey = "mcp:pat:"
	patTenantCacheTTL = time.Hour
	defaultRLLimit    = 60
)

type Config struct {
	RateLimitPerMin int    `mapstructure:"rateLimitPerMin"`
	PublicEndpoint  string `mapstructure:"publicEndpoint"` // 前端展示给外部 MCP 客户端的后端直连地址（绝对 URL），留空返回相对路径 /mcp
}

// PublicEndpoint 返回暴露给前端的 MCP 直连端点。
func (s *Service) PublicEndpoint() string {
	if ep := strings.TrimSpace(s.cfg.PublicEndpoint); ep != "" {
		return ep
	}
	return "/mcp"
}

// tokenPolicyCtxKey 在通过 PAT 认证时将令牌级收窄策略写入 ctx。
type tokenPolicyCtxKey struct{}

type tokenPolicy struct {
	TokenID        uuid.UUID
	TokenName      string
	AllowWrite     bool
	MaxSensitivity string
	AllowedTools   map[string]struct{}
	AllowedPerms   map[string]struct{}
	IsExternal     bool
}

func withTokenPolicy(ctx context.Context, p *tokenPolicy) context.Context {
	return context.WithValue(ctx, tokenPolicyCtxKey{}, p)
}

func policyFromCtx(ctx context.Context) (*tokenPolicy, bool) {
	if ctx == nil {
		return nil, false
	}
	p, ok := ctx.Value(tokenPolicyCtxKey{}).(*tokenPolicy)
	return p, ok && p != nil
}

type Service struct {
	k       *boot.Kernel
	cfg     Config
	userDir coreapi.UserDirectory
}

func NewService(k *boot.Kernel, cfg Config, userDirs ...coreapi.UserDirectory) *Service {
	if cfg.RateLimitPerMin <= 0 {
		cfg.RateLimitPerMin = defaultRLLimit
	}
	var userDir coreapi.UserDirectory
	if len(userDirs) > 0 {
		userDir = userDirs[0]
	}
	return &Service{k: k, cfg: cfg, userDir: userDir}
}

// fillTokenAuditNames 回填令牌列表的创建人 / 更新人显示名。
func (s *Service) fillTokenAuditNames(ctx context.Context, list []McpToken) {
	if s.userDir == nil || len(list) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(list)*2)
	for i := range list {
		if list[i].CreatedBy != nil {
			ids = append(ids, *list[i].CreatedBy)
		}
		if list[i].UpdatedBy != nil {
			ids = append(ids, *list[i].UpdatedBy)
		}
	}
	names, err := s.userDir.UserNames(ctx, ids)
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
}

var _ api.Executor = (*Service)(nil)

type CreateTokenReq struct {
	UserID         *uuid.UUID `json:"userId"` // 仅 mcp:token:manage 可代其他账号（如服务账号）签发
	Name           string     `json:"name"`
	AllowWrite     bool       `json:"allowWrite"`
	MaxSensitivity string     `json:"maxSensitivity"` // S0 | S1 | S2（默认 S1，禁止 S3）
	AllowedTools   []string   `json:"allowedTools"`
	AllowedPerms   []string   `json:"allowedPerms"`
	ExpiresDays    int        `json:"expiresDays"` // 0 表示长期有效
	Remark         string     `json:"remark"`
}

type CreateTokenResp struct {
	Token      McpToken `json:"token"`
	PlainToken string   `json:"plainToken"` // 明文仅在创建时返回一次
}

type UpdateTokenReq struct {
	Name           string   `json:"name"`
	AllowWrite     bool     `json:"allowWrite"`
	MaxSensitivity string   `json:"maxSensitivity"` // S0 | S1 | S2（空串保持 S1，禁止 S3）
	AllowedTools   []string `json:"allowedTools"`   // nil 保持原值；空数组表示不限制工具
	AllowedPerms   []string `json:"allowedPerms"`   // nil 保持原值；空数组表示不限制权限码
	ExpiresDays    *int     `json:"expiresDays"`    // nil 保持原过期时间；0 改为长期有效；>0 从当前时间起顺延 N 天
	Remark         string   `json:"remark"`
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func (s *Service) CreateToken(ctx context.Context, req CreateTokenReq, allowOtherUser bool) (*CreateTokenResp, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, httpx.BadRequestKey("mcp.name_required")
	}
	if !api.IsValidSensitivity(req.MaxSensitivity) {
		return nil, httpx.BadRequest("maxSensitivity 仅允许 S0 / S1 / S2，禁止 S3")
	}
	maxSens := api.NormalizeSensitivity(req.MaxSensitivity)
	me, ok := auth.FromCtx(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	targetUserID := me.UserID
	if allowOtherUser && req.UserID != nil && *req.UserID != uuid.Nil {
		targetUserID = *req.UserID
	}
	if targetUserID != me.UserID {
		sc, ok := authz.FromCtx(ctx)
		if !ok || sc == nil || !sc.IsAdmin {
			return nil, httpx.ForbiddenKey("mcp.forbidden_manage_other")
		}
		if loader := s.k.PrincipalLoader(); loader != nil {
			if _, err := loader.LoadPrincipal(ctx, targetUserID); err != nil {
				return nil, err
			}
		}
	}

	rawRand, err := auth.NewOpaqueToken(32)
	if err != nil {
		return nil, err
	}
	plain := patPrefix + rawRand
	prefix := plain
	if len(prefix) > 16 {
		prefix = prefix[:16]
	}

	var expiresAt *time.Time
	if req.ExpiresDays > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresDays) * 24 * time.Hour)
		expiresAt = &t
	}

	rec := McpToken{
		UserID:         targetUserID,
		Name:           req.Name,
		TokenPrefix:    prefix,
		TokenHash:      hashToken(plain),
		AllowWrite:     req.AllowWrite,
		MaxSensitivity: maxSens,
		AllowedTools:   StringList(req.AllowedTools),
		AllowedPerms:   StringList(req.AllowedPerms),
		ExpiresAt:      expiresAt,
		Status:         1,
		Remark:         req.Remark,
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &CreateTokenResp{Token: rec, PlainToken: plain}, nil
}

func (s *Service) ListMyTokens(ctx context.Context) ([]McpToken, error) {
	me, ok := auth.FromCtx(ctx)
	if !ok {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	var list []McpToken
	if err := pgdb.DB(ctx).Where("user_id = ?", me.UserID).Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	s.fillTokenAuditNames(ctx, list)
	return list, nil
}

func (s *Service) ListAllTokens(ctx context.Context, q httpx.PageQuery, keyword string) (httpx.PageResult[McpToken], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&McpToken{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(name ILIKE ? OR token_prefix ILIKE ? OR remark ILIKE ?)", like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[McpToken]{}, err
	}
	var list []McpToken
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[McpToken]{}, err
	}
	s.fillTokenAuditNames(ctx, list)
	return httpx.PageResult[McpToken]{List: list, Total: total}, nil
}

func (s *Service) UpdateToken(ctx context.Context, id uuid.UUID, req UpdateTokenReq, manageAll bool) error {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return httpx.BadRequestKey("mcp.name_required")
	}
	db := pgdb.DB(ctx).Model(&McpToken{}).Where("id = ?", id)
	if !manageAll {
		me, ok := auth.FromCtx(ctx)
		if !ok {
			return httpx.UnauthorizedKey("appkit.unauthorized")
		}
		db = db.Where("user_id = ?", me.UserID)
	}
	if !api.IsValidSensitivity(req.MaxSensitivity) {
		return httpx.BadRequest("maxSensitivity 仅允许 S0 / S1 / S2，禁止 S3")
	}
	updates := map[string]any{
		"name":            req.Name,
		"allow_write":     req.AllowWrite,
		"max_sensitivity": api.NormalizeSensitivity(req.MaxSensitivity),
		"remark":          req.Remark,
	}
	if req.AllowedTools != nil {
		updates["allowed_tools"] = StringList(req.AllowedTools)
	}
	if req.AllowedPerms != nil {
		updates["allowed_perms"] = StringList(req.AllowedPerms)
	}
	if req.ExpiresDays != nil {
		if *req.ExpiresDays <= 0 {
			updates["expires_at"] = nil
		} else {
			t := time.Now().Add(time.Duration(*req.ExpiresDays) * 24 * time.Hour)
			updates["expires_at"] = &t
		}
	}
	res := db.Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mcp.token_not_found")
	}
	return nil
}

func (s *Service) RevokeToken(ctx context.Context, id uuid.UUID, manageAll bool) error {
	db := pgdb.DB(ctx).Where("id = ?", id)
	if !manageAll {
		me, ok := auth.FromCtx(ctx)
		if !ok {
			return httpx.UnauthorizedKey("appkit.unauthorized")
		}
		db = db.Where("user_id = ?", me.UserID)
	}
	res := db.Delete(&McpToken{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mcp.token_not_found")
	}
	return nil
}

func (s *Service) SetTokenStatus(ctx context.Context, id uuid.UUID, status int16) error {
	res := pgdb.DB(ctx).Model(&McpToken{}).Where("id = ?", id).Update("status", status)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mcp.token_not_found")
	}
	return nil
}

// AuthenticateBearer 认证 /mcp 请求的 Bearer 凭据：支持个人/服务账号 PAT（ba_pat_xxx）与用户 JWT。
func (s *Service) AuthenticateBearer(ctx context.Context, bearer string) (context.Context, error) {
	bearer = strings.TrimSpace(bearer)
	if bearer == "" {
		return ctx, httpx.UnauthorizedKey("appkit.unauthorized")
	}

	if strings.HasPrefix(bearer, patPrefix) {
		return s.authenticatePAT(ctx, bearer)
	}
	return s.authenticateJWT(ctx, bearer)
}

func (s *Service) authenticateJWT(ctx context.Context, tokenStr string) (context.Context, error) {
	id, err := s.k.JWT.ParseAccess(tokenStr)
	if err != nil {
		return ctx, httpx.UnauthorizedKey("appkit.token_expired")
	}
	var tid uuid.UUID
	if id.Extra != nil {
		if rawTid, ok := id.Extra["tid"].(string); ok && rawTid != "" {
			if parsed, parseErr := uuid.Parse(rawTid); parseErr == nil {
				tid = parsed
			}
		}
	}
	if s.k.HasModule("tenant") {
		if tid == uuid.Nil {
			return ctx, httpx.UnauthorizedKey("tenant.context_missing")
		}
		// /mcp 挂在根路由，不经过 authedAPI 的 AuthTenantMiddleware，这里必须显式校验租户状态与有效期。
		if err := s.k.Ext.TenantRunner.Get().Validate(ctx, tid); err != nil {
			return ctx, err
		}
	}
	ctx = appkitTenant.WithID(ctx, tid)
	ctx = auth.IntoCtx(ctx, id)
	ctx = log.WithFields(ctx, zap.String("uid", id.UserID.String()), zap.String("usr", id.Username))

	if v := s.k.SessionValidator(); v != nil {
		if err := v.ValidateSession(ctx, id); err != nil {
			return ctx, err
		}
	}
	if loader := s.k.ScopeLoader(); loader != nil {
		sc, err := loader.LoadScope(ctx, id.UserID, id.DeptID, id.IsAdmin)
		if err != nil {
			return ctx, err
		}
		ctx = authz.IntoCtx(ctx, sc)
	}
	ctx = api.WithMeta(ctx, api.ContextMeta{
		IsMCP:          true,
		MaxSensitivity: api.SensitivityS1,
	})
	return withTokenPolicy(ctx, &tokenPolicy{
		AllowWrite:     true,
		MaxSensitivity: api.SensitivityS1,
		IsExternal:     true,
	}), nil
}

// authenticatePAT 认证外部 PAT（ba_pat_xxx）。
// /mcp 挂在根路由上，不经过 authedAPI 的租户中间件；而 mcp_token 是租户表，
// 因此先通过 TenantRunner.Each 在启用租户中按 token_hash 定位令牌所属租户，
// 再用 TenantRunner.With 进入该租户上下文加载主体、权限并执行后续工具调用。
func (s *Service) authenticatePAT(ctx context.Context, plain string) (context.Context, error) {
	hash := hashToken(plain)
	tok, tenantID, err := s.findPAT(ctx, hash)
	if err != nil {
		return ctx, err
	}
	if tok == nil {
		return ctx, httpx.UnauthorizedKey("mcp.token_invalid")
	}
	if tok.Status != 1 {
		return ctx, httpx.UnauthorizedKey("mcp.token_disabled")
	}
	if tok.ExpiresAt != nil && time.Now().After(*tok.ExpiresAt) {
		return ctx, httpx.UnauthorizedKey("mcp.token_invalid")
	}

	if tenantID == uuid.Nil {
		// 未注册 tenant 模块（或单租户直连）时直接以原上下文继续。
		return s.authenticatePATInTenant(ctx, tok)
	}
	runner := s.k.Ext.TenantRunner.Get()
	var outCtx context.Context
	err = runner.With(ctx, tenantID, func(tctx context.Context) error {
		c, execErr := s.authenticatePATInTenant(tctx, tok)
		if execErr != nil {
			return execErr
		}
		outCtx = c
		return nil
	})
	if err != nil {
		return ctx, err
	}
	return outCtx, nil
}

// findPAT 跨租户按 token_hash 查找 PAT；token_hash 在租户内唯一。
// 返回 nil 表示未找到（或所属租户已停用/过期）。
func (s *Service) findPAT(ctx context.Context, hash string) (*McpToken, uuid.UUID, error) {
	runner := s.k.Ext.TenantRunner.Get()
	lookupInTenant := func(tid uuid.UUID) (*McpToken, error) {
		var tok McpToken
		err := runner.With(ctx, tid, func(tctx context.Context) error {
			return pgdb.DB(tctx).Where("token_hash = ?", hash).First(&tok).Error
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &tok, nil
	}

	// 1. 优先命中 hash -> tenantID 缓存，避免每次 PAT 认证都全租户扫描。
	if s.k.Cache != nil {
		if raw, err := s.k.Cache.Get(ctx, patTenantCacheKey+hash); err == nil {
			if tid, parseErr := uuid.Parse(raw); parseErr == nil && tid != uuid.Nil {
				tok, qErr := lookupInTenant(tid)
				if qErr == nil && tok != nil {
					return tok, tid, nil
				}
				if qErr != nil {
					return nil, uuid.Nil, qErr
				}
				_ = s.k.Cache.Del(ctx, patTenantCacheKey+hash)
			}
		}
	}

	// 2. 未命中缓存：遍历启用租户查找；单个租户查询异常只记录日志，不阻断其他租户认证。
	var (
		found    *McpToken
		tenantID uuid.UUID
	)
	scanErr := runner.Each(ctx, func(tctx context.Context) error {
		if found != nil {
			return nil
		}
		var tok McpToken
		qErr := pgdb.DB(tctx).Where("token_hash = ?", hash).First(&tok).Error
		if errors.Is(qErr, gorm.ErrRecordNotFound) {
			return nil
		}
		if qErr != nil {
			if s.k.Logger != nil {
				s.k.Logger.Warn("mcp: find PAT in tenant failed", zap.Error(qErr))
			}
			return nil
		}
		tid, ok := appkitTenant.IDFromCtx(tctx)
		if !ok {
			return nil
		}
		found = &tok
		tenantID = tid
		return nil
	})
	if scanErr != nil {
		return nil, uuid.Nil, scanErr
	}
	if found == nil {
		return nil, uuid.Nil, nil
	}
	if s.k.Cache != nil && tenantID != uuid.Nil {
		_ = s.k.Cache.Set(ctx, patTenantCacheKey+hash, tenantID.String(), patTenantCacheTTL)
	}
	return found, tenantID, nil
}

func (s *Service) authenticatePATInTenant(ctx context.Context, tok *McpToken) (context.Context, error) {
	pLoader := s.k.PrincipalLoader()
	if pLoader == nil {
		return ctx, httpx.Internal("principal loader not registered", nil)
	}
	id, err := pLoader.LoadPrincipal(ctx, tok.UserID)
	if err != nil {
		return ctx, err
	}

	ctx = auth.IntoCtx(ctx, id)
	ctx = log.WithFields(ctx,
		zap.String("uid", id.UserID.String()),
		zap.String("usr", id.Username),
		zap.String("mcpToken", tok.Name),
	)

	if sLoader := s.k.ScopeLoader(); sLoader != nil {
		sc, err := sLoader.LoadScope(ctx, id.UserID, id.DeptID, id.IsAdmin)
		if err != nil {
			return ctx, err
		}
		ctx = authz.IntoCtx(ctx, sc)
	}

	// 异步刷新最近使用时间，不阻塞主链路
	now := time.Now()
	_ = pgdb.DB(ctx).Model(&McpToken{}).Where("id = ?", tok.ID).Update("last_used_at", now).Error

	maxSens := api.NormalizeSensitivity(tok.MaxSensitivity)
	pol := &tokenPolicy{
		TokenID:        tok.ID,
		TokenName:      tok.Name,
		AllowWrite:     tok.AllowWrite,
		MaxSensitivity: maxSens,
		IsExternal:     true,
	}
	if len(tok.AllowedTools) > 0 {
		pol.AllowedTools = make(map[string]struct{}, len(tok.AllowedTools))
		for _, t := range tok.AllowedTools {
			pol.AllowedTools[t] = struct{}{}
		}
	}
	if len(tok.AllowedPerms) > 0 {
		pol.AllowedPerms = make(map[string]struct{}, len(tok.AllowedPerms))
		for _, p := range tok.AllowedPerms {
			pol.AllowedPerms[p] = struct{}{}
		}
	}
	ctx = api.WithMeta(ctx, api.ContextMeta{
		IsMCP:          true,
		TokenID:        tok.ID,
		TokenName:      tok.Name,
		MaxSensitivity: maxSens,
		AllowedPerms:   []string(tok.AllowedPerms),
	})
	return withTokenPolicy(ctx, pol), nil
}

// canAccessTool 严格执行统一权限公式：普通 RBAC 权限 ∩ MCP 准入(mcp:call + Risk) ∩ PAT 收窄范围。
func (s *Service) canAccessTool(ctx context.Context, tool ext.AgentTool) error {
	sc, ok := authz.FromCtx(ctx)
	if !ok {
		return httpx.ForbiddenKey("mcp.forbidden_call")
	}
	if !sc.HasPerm(PermCall.Code) {
		return httpx.ForbiddenKey("mcp.forbidden_call")
	}
	if tool.Perm.Code != "" && !sc.HasPerm(tool.Perm.Code) {
		return httpx.ForbiddenKey("mcp.forbidden_tool", tool.Name)
	}

	pol, hasPol := policyFromCtx(ctx)
	if tool.Risk == ext.RiskDestructive && hasPol && pol.IsExternal {
		return httpx.ForbiddenKey("mcp.destructive_blocked")
	}
	if hasPol {
		if tool.Risk == ext.RiskWrite && !pol.AllowWrite {
			return httpx.ForbiddenKey("mcp.write_not_allowed")
		}
		if len(pol.AllowedTools) > 0 {
			if _, ok := pol.AllowedTools[tool.Name]; !ok {
				return httpx.ForbiddenKey("mcp.forbidden_tool", tool.Name)
			}
		}
		if len(pol.AllowedPerms) > 0 && tool.Perm.Code != "" {
			if _, star := pol.AllowedPerms["*"]; !star {
				if _, ok := pol.AllowedPerms[tool.Perm.Code]; !ok {
					return httpx.ForbiddenKey("mcp.forbidden_tool", tool.Name)
				}
			}
		}
	}
	return nil
}

func (s *Service) ListTools(ctx context.Context) []api.ToolInfo {
	items := s.k.Ext.AgentTool.Items()
	out := make([]api.ToolInfo, 0, len(items))
	for _, it := range items {
		t := it.Value
		if err := s.canAccessTool(ctx, t); err != nil {
			continue
		}
		out = append(out, api.ToolInfo{
			Name:        t.Name,
			Description: t.Description,
			Perm:        t.Perm.Code,
			Risk:        t.Risk,
			InputSchema: t.InputSchema,
		})
	}
	return out
}

// ListSelectableTools 返回当前用户可见/可勾选的 MCP 工具列表。
// includeAll 为 true 且调用者具备 mcp:token:manage 权限时返回全量（供管理员为其他账号/服务账号签发）；
// 否则按调用者当前 RBAC 权限过滤，只展示其实际有权调用的工具。
func (s *Service) ListSelectableTools(ctx context.Context, includeAll bool) []api.ToolInfo {
	sc, ok := authz.FromCtx(ctx)
	if !ok {
		return nil
	}
	showAll := sc.IsAdmin || (includeAll && sc.HasPerm(PermTokenManage.Code))
	items := s.k.Ext.AgentTool.Items()
	out := make([]api.ToolInfo, 0, len(items))
	for _, it := range items {
		t := it.Value
		if !showAll && t.Perm.Code != "" && !sc.HasPerm(t.Perm.Code) {
			continue
		}
		out = append(out, api.ToolInfo{
			Name:        t.Name,
			Description: t.Description,
			Perm:        t.Perm.Code,
			Risk:        t.Risk,
			InputSchema: t.InputSchema,
		})
	}
	return out
}

func (s *Service) CallTool(ctx context.Context, name string, rawArgs json.RawMessage) (any, error) {
	if err := s.checkRateLimit(ctx); err != nil {
		return nil, err
	}

	var found *ext.AgentTool
	for _, it := range s.k.Ext.AgentTool.Items() {
		if it.Value.Name == name {
			v := it.Value
			found = &v
			break
		}
	}
	if found == nil {
		return nil, httpx.NotFoundKey("mcp.tool_not_found")
	}
	if err := s.canAccessTool(ctx, *found); err != nil {
		return nil, err
	}

	start := time.Now()
	res, err := found.Handler(ctx, rawArgs)
	s.recordAudit(ctx, name, rawArgs, start, err)
	return res, err
}

func (s *Service) canAccessResource(ctx context.Context, r ext.AgentResource) error {
	sc, ok := authz.FromCtx(ctx)
	if !ok || !sc.HasPerm(PermCall.Code) {
		return httpx.ForbiddenKey("mcp.forbidden_call")
	}
	if r.Perm.Code != "" {
		if !sc.HasPerm(r.Perm.Code) {
			return httpx.ForbiddenKey("mcp.forbidden_tool", r.URI)
		}
		if pol, hasPol := policyFromCtx(ctx); hasPol && len(pol.AllowedPerms) > 0 {
			if _, star := pol.AllowedPerms["*"]; !star {
				if _, ok := pol.AllowedPerms[r.Perm.Code]; !ok {
					return httpx.ForbiddenKey("mcp.forbidden_tool", r.URI)
				}
			}
		}
	}
	return nil
}

func (s *Service) ListResources(ctx context.Context) []api.ResourceInfo {
	sc, ok := authz.FromCtx(ctx)
	if !ok || !sc.HasPerm(PermCall.Code) {
		return nil
	}
	items := s.k.Ext.AgentResource.Items()
	out := make([]api.ResourceInfo, 0, len(items))
	for _, it := range items {
		r := it.Value
		if err := s.canAccessResource(ctx, r); err != nil {
			continue
		}
		out = append(out, api.ResourceInfo{
			URI:         r.URI,
			Name:        r.Name,
			Description: r.Description,
			MimeType:    r.MimeType,
		})
	}
	return out
}

func (s *Service) ReadResource(ctx context.Context, uri string) (string, string, error) {
	sc, ok := authz.FromCtx(ctx)
	if !ok || !sc.HasPerm(PermCall.Code) {
		return "", "", httpx.ForbiddenKey("mcp.forbidden_call")
	}
	for _, it := range s.k.Ext.AgentResource.Items() {
		r := it.Value
		if r.URI != uri {
			continue
		}
		if err := s.canAccessResource(ctx, r); err != nil {
			return "", "", err
		}
		content, err := r.Read(ctx)
		mime := r.MimeType
		if mime == "" {
			mime = "application/json"
		}
		return content, mime, err
	}
	return "", "", httpx.NotFoundKey("mcp.resource_not_found")
}

func (s *Service) checkRateLimit(ctx context.Context) error {
	if s.k.Cache == nil || s.cfg.RateLimitPerMin <= 0 {
		return nil
	}
	subject := "anon"
	if pol, ok := policyFromCtx(ctx); ok && pol.TokenID != uuid.Nil {
		subject = "tok:" + pol.TokenID.String()
	} else if id, ok := auth.FromCtx(ctx); ok {
		subject = "usr:" + id.UserID.String()
	}
	bucket := time.Now().Format("200601021504")
	n, err := s.k.Cache.Incr(ctx, fmt.Sprintf("%s%s:%s", rateLimitKey, subject, bucket), 90*time.Second)
	if err != nil {
		return nil // 缓存抖动不阻断业务
	}
	if int(n) > s.cfg.RateLimitPerMin {
		return httpx.BadRequestKey("mcp.rate_limited")
	}
	return nil
}

func (s *Service) recordAudit(ctx context.Context, toolName string, rawArgs json.RawMessage, start time.Time, callErr error) {
	sink := s.k.OperLogSink()
	if sink == nil {
		return
	}
	var uid *uuid.UUID
	var uname string
	if id, ok := auth.FromCtx(ctx); ok {
		u := id.UserID
		uid = &u
		uname = id.Username
	}
	status := int16(1)
	errMsg := ""
	if callErr != nil {
		status = 0
		errMsg = callErr.Error()
	}
	title := "MCP:" + toolName
	if pol, ok := policyFromCtx(ctx); ok && pol.TokenName != "" {
		title = fmt.Sprintf("MCP[%s]:%s", pol.TokenName, toolName)
	}
	body := httpx.SanitizeBody(string(rawArgs))
	sink.Record(ctx, httpx.OperLogRecord{
		Title:     title,
		OpType:    "MCP",
		Method:    "MCP",
		Path:      "/mcp/" + toolName,
		UserID:    uid,
		Username:  uname,
		ReqBody:   body,
		Status:    status,
		ErrMsg:    errMsg,
		CostMs:    time.Since(start).Milliseconds(),
		CreatedAt: start,
	})
}
