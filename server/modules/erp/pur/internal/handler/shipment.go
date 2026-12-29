package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"strconv"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) ListShipments(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("pageSize"))
	list, total, err := h.svc.ListShipments(c.Request.Context(), purtypes.ShipmentFilter{
		Keyword:    c.Query("keyword"),
		SupplierID: parseUUIDPtr(c.Query("supplierId")),
		OrderID:    parseUUIDPtr(c.Query("orderId")),
		ShipStatus: c.Query("shipStatus"),
		Status:     c.Query("status"),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total})
}

func (h *Handler) GetShipment(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetShipment(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateShipment(c *gin.Context) {
	var req purtypes.SaveShipmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.CreateShipment(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateShipment(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SaveShipmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.UpdateShipment(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteShipment(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteShipment(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DispatchShipment(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.DispatchShipmentReq
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.DispatchShipment(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeliverShipment(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		ReceiptNote string `json:"receiptNote"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.DeliverShipment(c.Request.Context(), id, body.ReceiptNote)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func parseUUIDPtr(raw string) *uuid.UUID {
	if raw == "" {
		return nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil
	}
	return &id
}
