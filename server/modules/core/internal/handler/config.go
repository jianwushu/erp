package handler

import (
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListConfigs(c *gin.Context) {
	list, err := h.svc.ListConfigs(c.Request.Context(), c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) CreateConfig(c *gin.Context) {
	var req model.SysConfig
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" || req.Key == "" {
		httpx.Fail(c, httpx.BadRequestKey("core.config.name_key_required"))
		return
	}
	req.BaseModel = pgdb.BaseModel{}
	req.IsBuiltin = false
	if err := h.svc.CreateConfig(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (h *Handler) UpdateConfig(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req model.SysConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.config.invalid_params"))
		return
	}
	if err := h.svc.UpdateConfig(c.Request.Context(), id, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteConfig(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteConfig(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
