package handler

import (
	"strings"

	"base-admin/modules/mdm/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ============================================================================
// 仓库与库位
// ============================================================================

func (h *Handler) ListWarehouses(c *gin.Context) {
	// L4 仓库权限默认生效；仅显式传 scoped=false/0 时豁免（用于全仓基础管理，仍受权限码保护）
	scoped := !(strings.EqualFold(c.Query("scoped"), "false") || c.Query("scoped") == "0")
	res, err := h.svc.ListWarehouses(c.Request.Context(), c.Query("keyword"), c.Query("whType"), c.Query("status"), scoped)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetWarehouse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.GetWarehouseDetail(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateWarehouse(c *gin.Context) {
	var req service.SaveWarehouseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.CreateWarehouse(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateWarehouse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveWarehouseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpdateWarehouse(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteWarehouse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteWarehouse(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ListLocations(c *gin.Context) {
	var whID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("warehouseId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("warehouseId 格式无效"))
			return
		}
		whID = &id
	}
	res, err := h.svc.ListLocations(c.Request.Context(), whID, c.Query("keyword"), c.Query("zone"), c.Query("status"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateLocation(c *gin.Context) {
	var req service.SaveLocationReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.CreateLocation(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateLocation(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveLocationReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpdateLocation(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteLocation(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteLocation(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// ============================================================================
// 角色仓库权限（L4）
// ============================================================================

func (h *Handler) ListRoleWarehouses(c *gin.Context) {
	res, err := h.svc.ListRoleWarehouses(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetRoleWarehouse(c *gin.Context) {
	roleID, ok := parseUUIDParam(c, "roleId")
	if !ok {
		return
	}
	res, err := h.svc.GetRoleWarehouse(c.Request.Context(), roleID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateRoleWarehouse(c *gin.Context) {
	roleID, ok := parseUUIDParam(c, "roleId")
	if !ok {
		return
	}
	var req service.SaveRoleWarehouseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpdateRoleWarehouse(c.Request.Context(), roleID, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
