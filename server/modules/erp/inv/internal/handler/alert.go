package handler

import (
	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ListAlertLogs 分页查询库存预警记录。
func (h *Handler) ListAlertLogs(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	list, total, err := h.svc.ListAlertLogs(c.Request.Context(), invtypes.AlertLogQuery{
		Status:      c.Query("status"),
		AlertType:   c.Query("alertType"),
		Level:       c.Query("level"),
		WarehouseID: whID,
		Keyword:     c.Query("keyword"),
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, list, total, page, pageSize)
}

// ResolveAlertLog 人工解除单条库存预警。
func (h *Handler) ResolveAlertLog(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Remark string `json:"remark"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.svc.ResolveAlertLog(c.Request.Context(), id, body.Remark); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"resolved": true})
}

// BatchResolveAlertLogs 批量人工解除库存预警。
func (h *Handler) BatchResolveAlertLogs(c *gin.Context) {
	var body struct {
		IDs    []uuid.UUID `json:"ids" binding:"required"`
		Remark string      `json:"remark"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	count, err := h.svc.BatchResolveAlertLogs(c.Request.Context(), body.IDs, body.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"resolvedCount": count})
}

// ScanAlerts 手动触发一次全量库存预警巡检。
func (h *Handler) ScanAlerts(c *gin.Context) {
	res, err := h.svc.ScanAlerts(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ListAlertRules 查询预警规则列表。
func (h *Handler) ListAlertRules(c *gin.Context) {
	list, err := h.svc.ListAlertRules(c.Request.Context(), c.Query("alertType"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

// CreateAlertRule 新增预警规则。
func (h *Handler) CreateAlertRule(c *gin.Context) {
	var req invtypes.AlertRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	row, err := h.svc.CreateAlertRule(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, row)
}

// UpdateAlertRule 修改预警规则。
func (h *Handler) UpdateAlertRule(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req invtypes.AlertRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	row, err := h.svc.UpdateAlertRule(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, row)
}

// ToggleAlertRule 启停预警规则。
func (h *Handler) ToggleAlertRule(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	if err := h.svc.ToggleAlertRule(c.Request.Context(), id, body.Enabled); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"enabled": body.Enabled})
}

// DeleteAlertRule 删除预警规则。
func (h *Handler) DeleteAlertRule(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteAlertRule(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
