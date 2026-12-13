package handler

import (
	"strings"

	"base-admin/modules/pur/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ============================================================================
// 4. 供应商报价单
// ============================================================================

func (h *Handler) ListQuotes(c *gin.Context) {
	rfqID, err := parseOptionalUUID(c.Query("rfqId"), "rfqId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	quoteStatus := strings.TrimSpace(c.Query("quoteStatus"))
	if quoteStatus == "" {
		quoteStatus = strings.TrimSpace(c.Query("status"))
	}
	rows, total, err := h.svc.ListQuotes(c.Request.Context(), service.QuoteQuery{
		BillNo:      strings.TrimSpace(c.Query("billNo")),
		RfqID:       rfqID,
		SupplierID:  supID,
		QuoteStatus: quoteStatus,
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": rows, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) GetQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetQuote(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateQuote(c *gin.Context) {
	var req service.SaveQuoteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.CreateQuote(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.SaveQuoteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.UpdateQuote(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeleteQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteQuote(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ConfirmQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.ConfirmQuote(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
