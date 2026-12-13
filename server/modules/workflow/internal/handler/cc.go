package handler

import (
	"strconv"

	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
)

func (h *Handler) ListMyCC(c *gin.Context) {
	var pq httpx.PageQuery
	_ = c.ShouldBindQuery(&pq)
	var isReadPtr *bool
	if raw := c.Query("isRead"); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			isReadPtr = &b
		}
	}
	res, err := h.svc.ListMyCC(c.Request.Context(), service.CCQuery{
		PageQuery: pq,
		Keyword:   c.Query("keyword"),
		IsRead:    isReadPtr,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) MarkCCRead(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.MarkCCRead(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
