package handler

import (
	purapi "base-admin/modules/pur/api"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) Preview(c *gin.Context) {
	var req purapi.PreviewReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.Preview(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
