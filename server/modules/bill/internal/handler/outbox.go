package handler

import (
	"strconv"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ListOutbox 分页查询可靠事件列表。
func (h *Handler) ListOutbox(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	items, total, err := h.svc.ListOutbox(c.Request.Context(), c.Query("status"), c.Query("topic"), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": items, "total": total, "page": page, "pageSize": pageSize})
}

// RetryOutbox 手工重试可靠事件。
func (h *Handler) RetryOutbox(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("事件 ID 格式无效"))
		return
	}
	res, err := h.svc.RetryOutbox(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
