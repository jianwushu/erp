package handler

import (
	"base-admin/modules/erp/sal/internal/service"
	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ==================== 閿€鍞环鐩〃 ====================

func (h *Handler) ListPriceLists(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListPriceLists(c.Request.Context(), saltypes.PriceListFilter{
		BillNo:     c.Query("billNo"),
		CustomerID: parseOptionalUUID(c.Query("customerId")),
		PriceLevel: c.Query("priceLevel"),
		DocStatus:  c.Query("docStatus"),
		Status:     c.Query("status"),
		Page:       page,
		PageSize:   size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetPriceList(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetPriceList(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreatePriceList(c *gin.Context) {
	var req saltypes.SavePriceListReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreatePriceList(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdatePriceList(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SavePriceListReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdatePriceList(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeletePriceList(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeletePriceList(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitPriceList(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.SubmitPriceList(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ClosePriceList(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Reason      string `json:"reason"`
		EffectiveTo string `json:"effectiveTo"`
	}
	_ = c.ShouldBindJSON(&body)
	effTo, err := service.ParseOptionalDate(body.EffectiveTo)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.ClosePriceList(c.Request.Context(), id, body.Reason, effTo)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 鍟嗘満绠＄悊 ====================

// ==================== 閿€鍞姤浠峰崟 ====================

func (h *Handler) ListQuotations(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListQuotations(c.Request.Context(), saltypes.QuotationFilter{
		BillNo:     c.Query("billNo"),
		CustomerID: parseOptionalUUID(c.Query("customerId")),
		DocStatus:  c.Query("docStatus"),
		Status:     c.Query("status"),
		Page:       page,
		PageSize:   size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetQuotation(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateQuotation(c *gin.Context) {
	var req saltypes.SaveQuotationReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreateQuotation(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SaveQuotationReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdateQuotation(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteQuotation(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.SubmitQuotation(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.UnauditQuotation(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CloseQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.CloseQuotation(c.Request.Context(), id, body.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ReopenQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.ReopenQuotation(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushQuotationToOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.PushQuotationToOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
