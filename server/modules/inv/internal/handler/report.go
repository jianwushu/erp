package handler

import (
	"strconv"
	"strings"
	"time"

	"base-admin/modules/inv/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListSupplyDemand(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	includeDraft := c.Query("includeDraft") == "true"
	list, err := h.svc.QuerySupplyDemandView(c.Request.Context(), whID, itemID, strings.TrimSpace(c.Query("direction")), includeDraft)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": len(list)})
}

func (h *Handler) GetProjection(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if itemID == nil {
		httpx.Fail(c, httpx.BadRequest("itemId 不能为空"))
		return
	}
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	includeDraft := c.Query("includeDraft") == "true"

	resp, err := h.svc.GetProjection(c.Request.Context(), *itemID, whID, days, includeDraft)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) GetSummary(c *gin.Context) {
	now := time.Now()
	year, _ := strconv.Atoi(c.DefaultQuery("year", strconv.Itoa(now.Year())))
	month, _ := strconv.Atoi(c.DefaultQuery("month", strconv.Itoa(int(now.Month()))))
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	rows, err := h.svc.GetSummary(c.Request.Context(), year, month, whID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"year": year, "month": month, "list": rows, "total": len(rows)})
}

func (h *Handler) ClosePeriod(c *gin.Context) {
	var req service.PeriodCloseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.ClosePeriod(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
