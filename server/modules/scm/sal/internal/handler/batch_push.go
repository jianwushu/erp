package handler

import (
	"base-admin/modules/scm/sal/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) BatchPushOrdersToOutbounds(c *gin.Context) {
	var req service.BatchPushOutboundReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	res, err := h.svc.BatchPushOrdersToOutbounds(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
