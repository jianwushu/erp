package handler

import (
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListOnline(c *gin.Context) {
	list, err := h.svc.ListOnlineSessions(c.Request.Context(), c.Query("username"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) ForceLogout(c *gin.Context) {
	if err := h.svc.ForceLogout(c.Request.Context(), c.Param("sid")); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
