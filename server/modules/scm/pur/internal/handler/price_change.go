package handler

import (
	"strings"

	"base-admin/modules/scm/pur/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListPriceChanges(c *gin.Context) {
	page, size := parsePageParams(c)
	plID, err := parseOptionalUUID(c.Query("priceListId"), "priceListId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	list, total, err := h.svc.ListPriceChanges(c.Request.Context(), service.PriceChangeQuery{
		PriceListID:     plID,
		PriceListBillNo: strings.TrimSpace(c.Query("priceListBillNo")),
		Scope:           strings.TrimSpace(c.Query("scope")),
		DocStatus:       strings.TrimSpace(c.Query("docStatus")),
		Page:            page,
		PageSize:        size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": size})
}

func (h *Handler) GetPriceChange(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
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
	var req service.SavePriceChangeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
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
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.SavePriceChangeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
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
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeletePriceChange(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitPriceChange(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.SubmitReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SubmitPriceChange(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) AuditPriceChange(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.AuditPriceChange(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
