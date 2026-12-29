package handler

import (
	"strconv"

	"base-admin/modules/erp/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// GetDashboard 返回供应链驾驶舱聚合指标。
func (h *Handler) GetDashboard(c *gin.Context) {
	res, err := h.svc.GetDashboard(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ListReconcileLogs 分页查询每日对账历史记录。
func (h *Handler) ListReconcileLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	rows, total, err := h.svc.ListReconcileLogs(
		c.Request.Context(),
		c.Query("status"),
		c.Query("triggerType"),
		page,
		pageSize,
	)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": rows, "total": total, "page": page, "pageSize": pageSize})
}

// GetReconcileLog 查询单次对账报告详情。
func (h *Handler) GetReconcileLog(c *gin.Context) {
	res, err := h.svc.GetReconcileLog(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// RunReconcile 手动触发全量不变式对账。
func (h *Handler) RunReconcile(c *gin.Context) {
	res, err := h.svc.RunReconcile(c.Request.Context(), service.ReconcileTriggerManual)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
