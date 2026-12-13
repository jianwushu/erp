package handler

import (
	"strings"

	purapi "base-admin/modules/pur/api"
	"base-admin/modules/pur/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ============================================================================
// 1. 采购价目表 & 候选供应商价格聚合
// ============================================================================

func (h *Handler) ListPriceLists(c *gin.Context) {
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	rows, total, err := h.svc.ListPriceLists(c.Request.Context(), service.PriceListQuery{
		BillNo:     strings.TrimSpace(c.Query("billNo")),
		SupplierID: supID,
		DocStatus:  strings.TrimSpace(c.Query("docStatus")),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": rows, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) GetPriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetPriceList(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreatePriceList(c *gin.Context) {
	var req service.SavePriceListReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.CreatePriceList(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdatePriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.SavePriceListReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.UpdatePriceList(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeletePriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeletePriceList(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditPriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.AuditPriceList(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UnauditPriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.UnauditPriceList(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) PriceCandidates(c *gin.Context) {
	var req purapi.PriceCandidatesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.PriceCandidates(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
