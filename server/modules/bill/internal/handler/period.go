package handler

import (
	"strconv"

	"base-admin/modules/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ListPeriods 查询会计期间列表。
func (h *Handler) ListPeriods(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	items, err := h.svc.ListPeriods(c.Request.Context(), year)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, items)
}

// InitYearPeriods 初始化年度会计期间。
func (h *Handler) InitYearPeriods(c *gin.Context) {
	var req service.InitPeriodsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	items, err := h.svc.InitYearPeriods(c.Request.Context(), req.Year)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, items)
}

// ClosePeriod 会计期间关账。
func (h *Handler) ClosePeriod(c *gin.Context) {
	var req service.PeriodActionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.ClosePeriod(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ReopenPeriod 会计期间反关账。
func (h *Handler) ReopenPeriod(c *gin.Context) {
	var req service.PeriodActionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.ReopenPeriod(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
