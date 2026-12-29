package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) BatchPushRequisitionsToOrders(c *gin.Context) {
	var req purtypes.BatchPushReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.BatchPushRequisitionsToOrders(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) BatchPushOrdersToReceives(c *gin.Context) {
	var req purtypes.BatchPushReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.BatchPushOrdersToReceives(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) BatchPushOrdersToReceipts(c *gin.Context) {
	var req purtypes.BatchPushReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.BatchPushOrdersToReceipts(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) BatchPushReceivesToReceipts(c *gin.Context) {
	var req purtypes.BatchPushReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.BatchPushReceivesToReceipts(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
