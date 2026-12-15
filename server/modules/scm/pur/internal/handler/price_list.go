package handler

import (
	"strings"
	"time"

	purapi "base-admin/modules/scm/pur/api"
	"base-admin/modules/scm/pur/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 1. 采购价目表 & 候选供应商价格聚合 & 最优取价
// ============================================================================

func (h *Handler) ListPriceLists(c *gin.Context) {
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var effDate *time.Time
	if raw := strings.TrimSpace(c.Query("effectiveDate")); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("effectiveDate 格式须为 YYYY-MM-DD"))
			return
		}
		effDate = &parsed
	}
	onlyEff := strings.EqualFold(strings.TrimSpace(c.Query("onlyEffective")), "true") || strings.TrimSpace(c.Query("onlyEffective")) == "1"
	page, pageSize := parsePageParams(c)
	rows, total, err := h.svc.ListPriceLists(c.Request.Context(), service.PriceListQuery{
		BillNo:        strings.TrimSpace(c.Query("billNo")),
		Scope:         strings.TrimSpace(c.Query("scope")),
		PriceType:     strings.TrimSpace(c.Query("priceType")),
		SupplierID:    supID,
		DocStatus:     strings.TrimSpace(c.Query("docStatus")),
		EffectiveDate: effDate,
		OnlyEffective: onlyEff,
		Page:          page,
		PageSize:      pageSize,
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

func (h *Handler) SubmitPriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.SubmitReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SubmitPriceList(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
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

func (h *Handler) ClosePriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.ClosePriceListReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.ClosePriceList(c.Request.Context(), id, req)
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

func (h *Handler) LookupBestPrice(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil || itemID == nil {
		httpx.Fail(c, httpx.BadRequest("itemId 不能为空且须为合法 UUID"))
		return
	}
	supIDPtr, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var supID uuid.UUID
	if supIDPtr != nil {
		supID = *supIDPtr
	}
	qty := decimal.NewFromInt(1)
	if rawQty := strings.TrimSpace(c.Query("qty")); rawQty != "" {
		if q, qErr := decimal.NewFromString(rawQty); qErr == nil && q.IsPositive() {
			qty = q
		}
	}
	billDate := time.Now()
	if rawDate := strings.TrimSpace(c.Query("billDate")); rawDate != "" {
		if d, dErr := time.Parse("2006-01-02", rawDate[:min(len(rawDate), 10)]); dErr == nil {
			billDate = d
		}
	}
	resp, err := h.svc.LookupBestPriceView(c.Request.Context(), supID, *itemID, qty, billDate, strings.TrimSpace(c.Query("priceType")))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
