package handler

import (
	"strings"

	"base-admin/modules/inv/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListAlertRules(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	rows, total, err := h.svc.ListAlertRules(c.Request.Context(), strings.TrimSpace(c.Query("alertType")), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, rows, total, page, pageSize)
}

func (h *Handler) CreateAlertRule(c *gin.Context) {
	var req service.SaveAlertRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	rule, err := h.svc.CreateAlertRule(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rule)
}

func (h *Handler) UpdateAlertRule(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.SaveAlertRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	rule, err := h.svc.UpdateAlertRule(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rule)
}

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
	httpx.OK(c, gin.H{"id": id})
}

func (h *Handler) ListAlerts(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	rows, total, err := h.svc.ListAlerts(
		c.Request.Context(),
		whID, itemID,
		strings.TrimSpace(c.Query("alertType")),
		strings.TrimSpace(c.Query("status")),
		page, pageSize,
	)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, rows, total, page, pageSize)
}

func (h *Handler) ScanAlerts(c *gin.Context) {
	res, err := h.svc.ScanAlerts(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ResolveAlert(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.ResolveAlertReq
	_ = c.ShouldBindJSON(&req)
	log, err := h.svc.ResolveAlert(c.Request.Context(), id, req.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, log)
}
