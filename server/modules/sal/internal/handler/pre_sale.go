package handler

import (
	"base-admin/modules/sal/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ==================== 销售价目表 ====================

func (h *Handler) ListPriceLists(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListPriceLists(c.Request.Context(), service.PriceListFilter{
		BillNo:     c.Query("billNo"),
		CustomerID: parseOptionalUUID(c.Query("customerId")),
		PriceLevel: c.Query("priceLevel"),
		DocStatus:  c.Query("docStatus"),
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
	var req service.SavePriceListReq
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
	var req service.SavePriceListReq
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

func (h *Handler) AuditPriceList(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.AuditPriceList(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditPriceList(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.UnauditPriceList(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 商机管理 ====================

func (h *Handler) ListOpportunities(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListOpportunities(c.Request.Context(), service.OpportunityFilter{
		BillNo:     c.Query("billNo"),
		CustomerID: parseOptionalUUID(c.Query("customerId")),
		Stage:      c.Query("stage"),
		Page:       page,
		PageSize:   size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetOpportunity(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetOpportunity(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateOpportunity(c *gin.Context) {
	var req service.SaveOpportunityReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreateOpportunity(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateOpportunity(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req service.SaveOpportunityReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdateOpportunity(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteOpportunity(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteOpportunity(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AdvanceOpportunityStage(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req service.AdvanceStageReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.AdvanceOpportunityStage(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushOpportunityToQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.PushOpportunityToQuotation(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushOpportunityToOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.PushOpportunityToOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 销售计划 ====================

func (h *Handler) ListForecasts(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListForecasts(c.Request.Context(), service.ForecastFilter{
		BillNo:     c.Query("billNo"),
		PeriodType: c.Query("periodType"),
		DocStatus:  c.Query("docStatus"),
		Page:       page,
		PageSize:   size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetForecast(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetForecast(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateForecast(c *gin.Context) {
	var req service.SaveForecastReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreateForecast(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateForecast(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req service.SaveForecastReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdateForecast(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteForecast(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteForecast(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditForecast(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.AuditForecast(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditForecast(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.UnauditForecast(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CloseForecast(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.CloseForecast(c.Request.Context(), id, body.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 销售报价单 ====================

func (h *Handler) ListQuotations(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListQuotations(c.Request.Context(), service.QuotationFilter{
		BillNo:     c.Query("billNo"),
		CustomerID: parseOptionalUUID(c.Query("customerId")),
		DocStatus:  c.Query("docStatus"),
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
	var req service.SaveQuotationReq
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
	var req service.SaveQuotationReq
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

func (h *Handler) AuditQuotation(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.AuditQuotation(c.Request.Context(), id)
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
