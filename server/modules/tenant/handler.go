package tenant

import (
	"strconv"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type handler struct {
	svc *Service
}

func newHandler(svc *Service) *handler {
	return &handler{svc: svc}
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
