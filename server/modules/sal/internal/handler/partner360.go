package handler

import (
	"strconv"
	"strings"
	"time"

	"base-admin/modules/sal/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ============================================================================
// WP-18 客户 360 Handler
// ============================================================================

func (h *Handler) CustomerPriceHistory(c *gin.Context) {
	customerID, err := uuid.Parse(c.Param("customerId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 customerId"))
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
	resp, err := h.svc.CustomerPriceHistory(c.Request.Context(), customerID, itemID, from, to)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) GetCustomerScore(c *gin.Context) {
	customerID, err := uuid.Parse(c.Param("customerId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 customerId"))
		return
	}
	resp, err := h.svc.GetCustomerScore(c.Request.Context(), customerID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) RecalcCustomerScore(c *gin.Context) {
	customerID, err := uuid.Parse(c.Param("customerId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 customerId"))
		return
	}
	periodMonth := strings.TrimSpace(c.Query("periodMonth"))
	snap, err := h.svc.ComputeCustomerScore(c.Request.Context(), customerID, periodMonth)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, snap)
}

func (h *Handler) GetCustomer360Summary(c *gin.Context) {
	customerID, err := uuid.Parse(c.Param("customerId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 customerId"))
		return
	}
	resp, err := h.svc.GetCustomer360Summary(c.Request.Context(), customerID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListCustomerEvals(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	var customerID *uuid.UUID
	if v := strings.TrimSpace(c.Query("customerId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			customerID = &id
		}
	}
	list, total, err := h.svc.ListCustomerEvals(c.Request.Context(), service.CustomerEvalListReq{
		CustomerID: customerID,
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

func (h *Handler) CreateCustomerEval(c *gin.Context) {
	var req service.CustomerEvalSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreateCustomerEval(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UpdateCustomerEval(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	var req service.CustomerEvalSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.UpdateCustomerEval(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) DeleteCustomerEval(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.DeleteCustomerEval(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditCustomerEval(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.AuditCustomerEval(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) ListCustomerIncidents(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	var customerID *uuid.UUID
	if v := strings.TrimSpace(c.Query("customerId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			customerID = &id
		}
	}
	list, total, err := h.svc.ListCustomerIncidents(c.Request.Context(), service.CustomerIncidentListReq{
		CustomerID:   customerID,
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

func (h *Handler) CreateCustomerIncident(c *gin.Context) {
	var req service.CustomerIncidentSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreateCustomerIncident(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UpdateCustomerIncident(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	var req service.CustomerIncidentSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.UpdateCustomerIncident(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) DeleteCustomerIncident(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.DeleteCustomerIncident(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
