package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListOrderChanges(c *gin.Context) {
	page, size := parsePageParams(c)
	orderID, err := parseOptionalUUID(c.Query("orderId"), "orderId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	list, total, err := h.svc.ListOrderChanges(c.Request.Context(), purtypes.OrderChangeQuery{
		OrderID:     orderID,
		OrderBillNo: c.Query("orderBillNo"),
		DocStatus:   strings.TrimSpace(c.Query("docStatus")),
		Status:      strings.TrimSpace(c.Query("status")),
		Page:        page,
		PageSize:    size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": size})
}

func (h *Handler) GetOrderChange(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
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
	var req purtypes.SaveOrderChangeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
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
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteOrderChange(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitOrderChange(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SubmitOrderChange(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
