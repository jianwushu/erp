package handler

import (
	"strconv"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ListDocLogs 分页查询单据动作日志。
func (h *Handler) ListDocLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	var billID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("billId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("billId 格式无效"))
			return
		}
		billID = &id
	}
	items, total, err := h.svc.ListDocLogs(c.Request.Context(), c.Query("billType"), billID, page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": items, "total": total, "page": page, "pageSize": pageSize})
}
