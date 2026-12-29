package handler

import (
	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListOrderChanges(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListOrderChanges(c.Request.Context(), saltypes.OrderChangeQuery{
		OrderID:     parseOptionalUUID(c.Query("orderId")),
		OrderBillNo: c.Query("orderBillNo"),
		DocStatus:   c.Query("docStatus"),
		Status:      c.Query("status"),
		Page:        page,
		PageSize:    size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetOrderChange(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	resp, err := h.svc.GetOrderChange(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateOrderChange(c *gin.Context) {
	var req saltypes.SaveOrderChangeReq
	if !bindJSON(c, &req) {
		return
	}
	resp, err := h.svc.CreateOrderChange(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeleteOrderChange(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteOrderChange(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitOrderChange(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SubmitOrderChange(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
