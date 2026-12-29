package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"io"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListQuotes(c *gin.Context) {
	page, size := parsePageParams(c)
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
	list, total, err := h.svc.ListQuotes(c.Request.Context(), purtypes.QuoteQuery{
		BillNo:      strings.TrimSpace(c.Query("billNo")),
		RFQID:       rfqID,
		SupplierID:  supID,
		QuoteStatus: strings.TrimSpace(c.Query("quoteStatus")),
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

func (h *Handler) GetQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetQuote(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateQuote(c *gin.Context) {
	var req purtypes.SaveQuoteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.CreateQuote(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SaveQuoteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.UpdateQuote(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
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
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) ConfirmQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.ConfirmQuote(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) RejectQuote(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&body); err != nil && err != io.EOF {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.RejectQuote(c.Request.Context(), id, body.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
