package handler

import (
	"strconv"
	"strings"

	"base-admin/modules/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ListConvertRules 查询单据转换规则列表（BOTP）。
func (h *Handler) ListConvertRules(c *gin.Context) {
	items, err := h.svc.ListConvertRules(c.Request.Context(), c.Query("srcType"), c.Query("tgtType"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, items)
}

// UpsertConvertRule 创建或更新单据转换规则。
func (h *Handler) UpsertConvertRule(c *gin.Context) {
	var req service.UpsertConvertRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpsertConvertRule(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// Trace 全链路追溯查询。
func (h *Handler) Trace(c *gin.Context) {
	bt := strings.TrimSpace(c.Query("billType"))
	rawID := strings.TrimSpace(c.Query("billId"))
	if bt == "" || rawID == "" {
		httpx.Fail(c, httpx.BadRequest("billType 与 billId 不能为空"))
		return
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("billId 格式无效"))
		return
	}
	maxHops, _ := strconv.Atoi(c.Query("maxHops"))
	graph, err := h.svc.Trace(c.Request.Context(), bt, id, maxHops)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, graph)
}

// TraceDetail 按需查询单张单据的追溯速览详情。
func (h *Handler) TraceDetail(c *gin.Context) {
	bt := strings.TrimSpace(c.Query("billType"))
	rawID := strings.TrimSpace(c.Query("billId"))
	if bt == "" || rawID == "" {
		httpx.Fail(c, httpx.BadRequest("billType 与 billId 不能为空"))
		return
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("billId 格式无效"))
		return
	}
	maxLines, _ := strconv.Atoi(c.Query("maxLines"))
	detail, err := h.svc.TraceDetail(c.Request.Context(), bt, id, maxLines)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, detail)
}
