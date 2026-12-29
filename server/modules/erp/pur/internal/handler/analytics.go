package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"strings"
	"time"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func parseQueryDate(raw, field string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse("2006-01-02", s[:min(len(s), 10)])
	if err != nil {
		return time.Time{}, httpx.BadRequest(field + " 格式须为 YYYY-MM-DD")
	}
	return t, nil
}

func parseQueryBoolDefault(raw string, def bool) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return def
	}
	return s == "true" || s == "1" || s == "yes"
}

func (h *Handler) GetPriceTrend(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var supIDs []uuid.UUID
	if raw := strings.TrimSpace(c.Query("supplierIds")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := uuid.Parse(part)
			if err != nil {
				httpx.Fail(c, httpx.BadRequest("supplierIds 格式无效"))
				return
			}
			supIDs = append(supIDs, id)
		}
	}
	dateFrom, err := parseQueryDate(c.Query("dateFrom"), "dateFrom")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateTo, err := parseQueryDate(c.Query("dateTo"), "dateTo")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var sources []string
	if raw := strings.TrimSpace(c.Query("sources")); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if p = strings.TrimSpace(p); p != "" {
				sources = append(sources, p)
			}
		}
	}

	var id uuid.UUID
	if itemID != nil {
		id = *itemID
	}
	res, err := h.svc.GetPriceTrend(c.Request.Context(), purtypes.PriceTrendQuery{
		ItemID:      id,
		SupplierIDs: supIDs,
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		Granularity: c.DefaultQuery("granularity", "month"),
		TaxIncluded: parseQueryBoolDefault(c.Query("taxIncluded"), true),
		Sources:     sources,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetPriceCompare(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateFrom, err := parseQueryDate(c.Query("dateFrom"), "dateFrom")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateTo, err := parseQueryDate(c.Query("dateTo"), "dateTo")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetPriceCompare(c.Request.Context(), purtypes.PriceCompareQuery{
		ItemID:      itemID,
		SupplierID:  supID,
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		TaxIncluded: parseQueryBoolDefault(c.Query("taxIncluded"), true),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": res, "total": len(res)})
}

func (h *Handler) GetCostAnalysis(c *gin.Context) {
	dateFrom, err := parseQueryDate(c.Query("dateFrom"), "dateFrom")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateTo, err := parseQueryDate(c.Query("dateTo"), "dateTo")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetCostAnalysis(c.Request.Context(), purtypes.CostAnalysisQuery{
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		Basis:       c.DefaultQuery("basis", "receipt_net"),
		GroupBy:     c.DefaultQuery("groupBy", "supplier"),
		TaxIncluded: parseQueryBoolDefault(c.Query("taxIncluded"), true),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
