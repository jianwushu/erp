package tenant

import (
	"strconv"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type handler struct {
	svc     *Service
	authSvc coreapi.AuthService
}

func newHandler(svc *Service, authSvc coreapi.AuthService) *handler {
	return &handler{svc: svc, authSvc: authSvc}
}

func parsePageQuery(c *gin.Context) httpx.PageQuery {
	p, _ := strconv.Atoi(c.Query("page"))
	ps, _ := strconv.Atoi(c.Query("pageSize"))
	return httpx.PageQuery{Page: p, PageSize: ps}
}

func parseOptionalStatus(c *gin.Context) *int16 {
	if raw := c.Query("status"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			s := int16(v)
			return &s
		}
	}
	return nil
}

func (h *handler) listPublicTenants(c *gin.Context) {
	list, err := h.svc.ListPublicTenants(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *handler) getCurrentTenant(c *gin.Context) {
	info, err := h.svc.GetCurrentTenant(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, info)
}

type platformLoginReq struct {
	Username    string `json:"username" binding:"required"`
	Password    string `json:"password" binding:"required"`
	CaptchaID   string `json:"captchaId"`
	CaptchaCode string `json:"captchaCode"`
}

func (h *handler) platformLogin(c *gin.Context) {
	if h.authSvc == nil {
		httpx.Fail(c, httpx.InternalKey("tenant.platform_auth_unavailable", nil))
		return
	}
	var req platformLoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.auth.credentials_required"))
		return
	}
	ctx := coreapi.WithLoginEntry(c.Request.Context(), coreapi.LoginEntryPlatform)
	pair, err := h.authSvc.LoginWithEntry(ctx, coreapi.LoginInput{
		Username:    req.Username,
		Password:    req.Password,
		CaptchaID:   req.CaptchaID,
		CaptchaCode: req.CaptchaCode,
		ClientIP:    c.ClientIP(),
		UserAgent:   c.Request.UserAgent(),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, pair)
}

func (h *handler) listTenants(c *gin.Context) {
	res, err := h.svc.ListTenants(c.Request.Context(), parsePageQuery(c), c.Query("keyword"), parseOptionalStatus(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) createTenant(c *gin.Context) {
	var req SaveTenantReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	item, err := h.svc.CreateTenant(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, item)
}

func (h *handler) updateTenant(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	var req SaveTenantReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	if err := h.svc.UpdateTenant(c.Request.Context(), id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) deleteTenant(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	if err := h.svc.DeleteTenant(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) listPackages(c *gin.Context) {
	res, err := h.svc.ListPackages(c.Request.Context(), parsePageQuery(c), c.Query("keyword"), parseOptionalStatus(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) listActivePackages(c *gin.Context) {
	list, err := h.svc.ListActivePackages(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *handler) createPackage(c *gin.Context) {
	var req SavePackageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	pkg, err := h.svc.CreatePackage(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, pkg)
}

func (h *handler) updatePackage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	var req SavePackageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	if err := h.svc.UpdatePackage(c.Request.Context(), id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) deletePackage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("tenant.invalid_params"))
		return
	}
	if err := h.svc.DeletePackage(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
