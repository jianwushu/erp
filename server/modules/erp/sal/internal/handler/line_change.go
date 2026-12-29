package handler

import (
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ListLineChanges 下钻查询销售订单行的变更明细（复用 sal:order_change:list 权限）。
func (h *Handler) ListLineChanges(c *gin.Context) {
	srcType := strings.TrimSpace(c.Query("srcType"))
	lineID := parseOptionalUUID(c.Query("srcLineId"))
	if lineID == nil {
		httpx.Fail(c, httpx.BadRequest("srcLineId 不能为空"))
		return
	}
	list, err := h.svc.ListLineChanges(c.Request.Context(), srcType, *lineID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": len(list)})
}
