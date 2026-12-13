package handler

import (
	"base-admin/modules/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ListBizFlows 查询业务流程编排配置列表。
func (h *Handler) ListBizFlows(c *gin.Context) {
	items, err := h.svc.ListBizFlows(c.Request.Context(), c.Query("billType"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, items)
}

// UpsertBizFlow 创建或更新业务流程编排配置。
func (h *Handler) UpsertBizFlow(c *gin.Context) {
	var req service.UpsertBizFlowReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpsertBizFlow(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ApplyBizFlowTemplate 一键应用预置业务流程模板。
func (h *Handler) ApplyBizFlowTemplate(c *gin.Context) {
	var req struct {
		Template string `json:"template"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	items, err := h.svc.ApplyBizFlowTemplate(c.Request.Context(), req.Template)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, items)
}
