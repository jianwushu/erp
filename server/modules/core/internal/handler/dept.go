package handler

import (
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListDepts(c *gin.Context) {
	tree, err := h.svc.ListDeptTree(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, tree)
}

func (h *Handler) CreateDept(c *gin.Context) {
	var req model.SysDept
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		httpx.Fail(c, httpx.BadRequestKey("core.dept.name_required"))
		return
	}
	req.BaseModel = pgdb.BaseModel{}
	if err := h.svc.CreateDept(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (h *Handler) UpdateDept(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req model.SysDept
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.dept.invalid_params"))
		return
	}
	if err := h.svc.UpdateDept(c.Request.Context(), id, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteDept(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDept(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
