package handler

import (
	"base-admin/modules/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ListParams 查询业务参数列表。
func (h *Handler) ListParams(c *gin.Context) {
	items, err := h.svc.ListParams(c.Request.Context(), c.Query("module"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, items)
}

// UpsertParam 更新业务参数值。
func (h *Handler) UpsertParam(c *gin.Context) {
	key := c.Param("key")
	var req service.UpdateParamReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpsertParam(c.Request.Context(), key, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
