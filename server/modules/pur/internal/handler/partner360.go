package handler

import (
	"strconv"
	"strings"
	"time"

	"base-admin/modules/pur/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ============================================================================
// WP-18 供应商 360 Handler
// ============================================================================

func (h *Handler) SupplierPriceHistory(c *gin.Context) {
	supplierID, err := uuid.Parse(c.Param("supplierId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 supplierId"))
		return
	}
	var itemID *uuid.UUID
	if v := strings.TrimSpace(c.Query("itemId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			itemID = &id
		}
	}
	var from, to *time.Time
	if v := strings.TrimSpace(c.Query("from")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			from = &t
		}
	}
	if v := strings.TrimSpace(c.Query("to")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			to = &t
		}
	}
	resp, err := h.svc.SupplierPriceHistory(c.Request.Context(), supplierID, itemID, from, to)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ItemSupplierPriceHistory(c *gin.Context) {
	itemID, err := uuid.Parse(c.Param("itemId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 itemId"))
		return
	}
	months, _ := strconv.Atoi(c.Query("months"))
	resp, err := h.svc.ItemSupplierPriceHistory(c.Request.Context(), itemID, months)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) GetSupplierScore(c *gin.Context) {
	supplierID, err := uuid.Parse(c.Param("supplierId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 supplierId"))
		return
	}
	resp, err := h.svc.GetSupplierScore(c.Request.Context(), supplierID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) RecalcSupplierScore(c *gin.Context) {
	supplierID, err := uuid.Parse(c.Param("supplierId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 supplierId"))
		return
	}
	periodMonth := strings.TrimSpace(c.Query("periodMonth"))
	snap, err := h.svc.ComputeSupplierScore(c.Request.Context(), supplierID, periodMonth)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, snap)
}

func (h *Handler) GetSupplier360Summary(c *gin.Context) {
	supplierID, err := uuid.Parse(c.Param("supplierId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 supplierId"))
		return
	}
	resp, err := h.svc.GetSupplier360Summary(c.Request.Context(), supplierID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListSupplierEvals(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	var supplierID *uuid.UUID
	if v := strings.TrimSpace(c.Query("supplierId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			supplierID = &id
		}
	}
	list, total, err := h.svc.ListSupplierEvals(c.Request.Context(), service.SupplierEvalListReq{
		SupplierID: supplierID,
		EvalMode:   c.Query("evalMode"),
		DocStatus:  c.Query("docStatus"),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) CreateSupplierEval(c *gin.Context) {
	var req service.SupplierEvalSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreateSupplierEval(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UpdateSupplierEval(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	var req service.SupplierEvalSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.UpdateSupplierEval(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) DeleteSupplierEval(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.DeleteSupplierEval(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditSupplierEval(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.AuditSupplierEval(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) ListSupplierIncidents(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	var supplierID *uuid.UUID
	if v := strings.TrimSpace(c.Query("supplierId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			supplierID = &id
		}
	}
	list, total, err := h.svc.ListSupplierIncidents(c.Request.Context(), service.SupplierIncidentListReq{
		SupplierID:   supplierID,
		IncidentType: c.Query("incidentType"),
		Status:       c.Query("status"),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) CreateSupplierIncident(c *gin.Context) {
	var req service.SupplierIncidentSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreateSupplierIncident(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UpdateSupplierIncident(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	var req service.SupplierIncidentSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.UpdateSupplierIncident(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) DeleteSupplierIncident(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.DeleteSupplierIncident(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
