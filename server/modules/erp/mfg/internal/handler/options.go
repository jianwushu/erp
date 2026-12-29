package handler

import (
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListBomOptionsByParent(c *gin.Context) {
	itemID, ok := parseUUID(c, "itemId")
	if !ok {
		return
	}
	res, err := h.svc.ListBomOptionsByParent(c.Request.Context(), itemID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListOrderOptions(c *gin.Context) {
	res, err := h.svc.ListOrderOptions(c.Request.Context(), c.Query("keyword"), c.Query("mfgStatus"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
