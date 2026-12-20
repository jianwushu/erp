package handler

import (
	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func parseUUIDParam(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) ListUserOptions(c *gin.Context) {
	list, err := h.svc.ListUserOptions(c.Request.Context(), c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) ListRoleOptions(c *gin.Context) {
	list, err := h.svc.ListRoleOptions(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) ListDeptOptions(c *gin.Context) {
	list, err := h.svc.ListDeptOptions(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) ListBizObjectOptions(c *gin.Context) {
	httpx.OK(c, h.svc.ListBizObjects())
}
