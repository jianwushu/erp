package handler

import (
	"io"

	"base-admin/modules/core/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) ListUsers(c *gin.Context) {
	var q service.UserQuery
	_ = c.ShouldBindQuery(&q)
	if deptStr := c.Query("deptId"); deptStr != "" {
		if did, err := uuid.Parse(deptStr); err == nil {
			q.DeptID = &did
		}
	}
	q.Status = parseOptInt16Query(c, "status")
	res, err := h.svc.ListUsers(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateUser(c *gin.Context) {
	var req service.SaveUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.user.invalid_params"))
		return
	}
	u, err := h.svc.CreateUser(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, u)
}

func (h *Handler) UpdateUser(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.user.invalid_params"))
		return
	}
	if err := h.svc.UpdateUser(c.Request.Context(), id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteUser(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteUser(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ResetPassword(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		httpx.Fail(c, httpx.BadRequestKey("core.user.invalid_params"))
		return
	}
	if err := h.svc.ResetUserPassword(c.Request.Context(), id, req.Password); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
