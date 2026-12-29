package handler

import (
	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) ListPriceChanges(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListPriceChanges(c.Request.Context(), saltypes.PriceChangeQuery{
		PriceListID:     parseOptionalUUID(c.Query("priceListId")),
		PriceListBillNo: c.Query("priceListBillNo"),
		DocStatus:       c.Query("docStatus"),
		Status:          c.Query("status"),
		Page:            page,
		PageSize:        size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetPriceChange(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	resp, err := h.svc.GetPriceChange(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreatePriceChange(c *gin.Context) {
	var req saltypes.SavePriceChangeReq
	if !bindJSON(c, &req) {
		return
	}
	resp, err := h.svc.CreatePriceChange(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdatePriceChange(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SavePriceChangeReq
	if !bindJSON(c, &req) {
		return
	}
	resp, err := h.svc.UpdatePriceChange(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeletePriceChange(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeletePriceChange(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitPriceChange(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SubmitPriceChange(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListPriceLineChanges(c *gin.Context) {
	raw := c.Query("priceListItemId")
	itemID, err := uuid.Parse(raw)
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 priceListItemId"))
		return
	}
	list, err := h.svc.ListPriceLineChanges(c.Request.Context(), itemID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": len(list)})
}
