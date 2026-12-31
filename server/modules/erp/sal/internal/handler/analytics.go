package handler

import (
	"strings"
	"time"

	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func parseQueryDate(raw, field string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, nil
	}
	if len(s) > 10 {
		s = s[:10]
	}
	t, err := time.Parse("2006-01-02", s)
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

func (h *Handler) GetSalPriceTrend(c *gin.Context) {
	itemID := parseOptionalUUID(c.Query("itemId"))
	var custIDs []uuid.UUID
	if raw := strings.TrimSpace(c.Query("customerIds")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := uuid.Parse(part)
			if err != nil {
				httpx.Fail(c, httpx.BadRequest("customerIds 格式无效"))
				return
			}
			custIDs = append(custIDs, id)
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
	var id uuid.UUID
	if itemID != nil {
		id = *itemID
	}
	res, err := h.svc.GetSalPriceTrend(c.Request.Context(), saltypes.SalPriceTrendQuery{
		ItemID:      id,
		CustomerIDs: custIDs,
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		Granularity: c.DefaultQuery("granularity", "month"),
		TaxIncluded: parseQueryBoolDefault(c.Query("taxIncluded"), true),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetSalPriceCompare(c *gin.Context) {
	itemID := parseOptionalUUID(c.Query("itemId"))
	custID := parseOptionalUUID(c.Query("customerId"))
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
	res, err := h.svc.GetSalPriceCompare(c.Request.Context(), saltypes.SalPriceCompareQuery{
		ItemID:      itemID,
		CustomerID:  custID,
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

func (h *Handler) GetSalMarginAnalysis(c *gin.Context) {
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
	res, err := h.svc.GetSalMarginAnalysis(c.Request.Context(), saltypes.SalMarginAnalysisQuery{
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		Basis:       c.DefaultQuery("basis", "outbound_net"),
		GroupBy:     c.DefaultQuery("groupBy", "customer"),
		TaxIncluded: parseQueryBoolDefault(c.Query("taxIncluded"), true),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetSalCustomerOrders(c *gin.Context) {
	custID := parseOptionalUUID(c.Query("customerId"))
	var id uuid.UUID
	if custID != nil {
		id = *custID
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
	res, err := h.svc.GetSalCustomerOrders(c.Request.Context(), saltypes.SalCustomerOrdersQuery{
		CustomerID:  id,
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		DocType:     c.DefaultQuery("docType", "all"),
		DocStatus:   c.Query("docStatus"),
		TaxIncluded: parseQueryBoolDefault(c.Query("taxIncluded"), true),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
