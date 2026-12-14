package handler

import (
	"strconv"
	"time"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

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
