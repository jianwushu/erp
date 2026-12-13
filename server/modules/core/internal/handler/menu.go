package handler

import (
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListMenus(c *gin.Context) {
	tree, err := h.svc.ListMenuTree(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, tree)
}

func (h *Handler) CreateMenu(c *gin.Context) {
	var req model.SysMenu
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" || req.MenuType == "" {
		httpx.Fail(c, httpx.BadRequestKey("core.menu.name_type_required"))
		return
	}
	req.BaseModel = pgdb.BaseModel{}
	if err := h.svc.CreateMenu(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (h *Handler) UpdateMenu(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req model.SysMenu
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.menu.invalid_params"))
		return
	}
	if err := h.svc.UpdateMenu(c.Request.Context(), id, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteMenu(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteMenu(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
