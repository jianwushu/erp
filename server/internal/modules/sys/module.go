package sys

import (
	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/authz"
	"github.com/erp-base/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Module struct {
	svc      *Service
	authzReg *authz.Registry
}

func NewModule(svc *Service, reg *authz.Registry) *Module {
	return &Module{svc: svc, authzReg: reg}
}

func (m *Module) Name() string { return "sys" }

func (m *Module) RegisterRoutes(public *gin.RouterGroup, authed *gin.RouterGroup) {
	public.POST("/auth/login", m.login)

	authed.GET("/auth/me", m.me)

	// 平台控制面路由（严格校验平台权限）
	plat := authed.Group("/plat", httpx.RequirePerm(m.authzReg, "plat:tenant:manage"))
	plat.GET("/tenants", m.listTenants)
	plat.POST("/tenants", m.createTenant)
	plat.POST("/tenants/:id/init", m.initTenantSeed)

	// 租户系统管理路由（严格挂载 RBAC 权限中间件）
	sysGrp := authed.Group("/sys")
	rbacGuard := httpx.RequirePerm(m.authzReg, "sys:rbac:manage")
	sysGrp.GET("/users", rbacGuard, m.listUsers)
	sysGrp.POST("/users", rbacGuard, m.createUser)
	sysGrp.GET("/roles", rbacGuard, m.listRoles)
	sysGrp.GET("/code-rules", httpx.RequirePerm(m.authzReg, "sys:coderule:list"), m.listCodeRules)
	sysGrp.PUT("/code-rules/:id", httpx.RequirePerm(m.authzReg, "sys:coderule:list"), m.updateCodeRule)
	m.registerRBACRoutes(sysGrp)
}

func (m *Module) login(c *gin.Context) {
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("登录参数不完整"))
		return
	}
	resp, err := m.svc.Login(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (m *Module) me(c *gin.Context) {
	ctx := c.Request.Context()
	id, _ := auth.FromContext(ctx)
	sc, _ := authz.FromContext(ctx)
	perms := make([]string, 0)
	if sc != nil {
		for p := range sc.Permissions {
			perms = append(perms, p)
		}
	}
	var menus []SysMenu
	if id != nil && !id.IsPlatform {
		menus, _ = m.svc.GetUserMenus(ctx, id.UserID, id.IsTenantAdmin)
	}
	httpx.OK(c, gin.H{
		"user":        id,
		"permissions": perms,
		"menus":       menus,
		"fieldPerms": gin.H{
			"purPrice": sc != nil && sc.HasPerm("scm:pur_price:view"),
			"salPrice": sc != nil && sc.HasPerm("scm:sal_price:view"),
			"invCost":  sc != nil && sc.HasPerm("scm:inv_cost:view"),
		},
	})
}

func (m *Module) listTenants(c *gin.Context) {
	list, err := m.svc.ListTenants(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) createTenant(c *gin.Context) {
	var req PlatTenant
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("租户参数无效"))
		return
	}
	if err := m.svc.CreateTenant(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (m *Module) initTenantSeed(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效租户 ID"))
		return
	}
	var req struct {
		AdminPassword string `json:"adminPassword"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := m.svc.InitTenantSeed(c.Request.Context(), id, req.AdminPassword); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "租户默认组织、超管账号(admin)、单位、仓库与编码规则初始化完成"})
}

func (m *Module) listUsers(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.svc.ListUsersWithRoles(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createUser(c *gin.Context) {
	var req SaveUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("用户参数无效"))
		return
	}
	u, err := m.svc.CreateUserWithRoles(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, u)
}

func (m *Module) listRoles(c *gin.Context) {
	list, err := m.svc.ListRolesDetail(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) listCodeRules(c *gin.Context) {
	list, err := m.svc.ListCodeRules(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) updateCodeRule(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效 ID"))
		return
	}
	var req struct {
		Prefix     string `json:"prefix" binding:"required"`
		DateFormat string `json:"dateFormat"`
		Separator  string `json:"separator"`
		SeqLength  int16  `json:"seqLength"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("规则参数无效"))
		return
	}
	if err := m.svc.UpdateCodeRule(c.Request.Context(), id, req.Prefix, req.DateFormat, req.Separator, req.SeqLength); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
