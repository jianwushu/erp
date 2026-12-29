package handler

import (
	"strings"

	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListCountPlans(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	rows, total, err := h.svc.ListCountPlans(c.Request.Context(), whID, strings.TrimSpace(c.Query("countType")), strings.TrimSpace(c.Query("status")), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, rows, total, page, pageSize)
}

func (h *Handler) GetCountPlan(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	plan, err := h.svc.GetCountPlan(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, plan)
}

func (h *Handler) CreateCountPlan(c *gin.Context) {
	var req invtypes.CreateCountPlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	plan, err := h.svc.CreateCountPlan(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, plan)
}

func (h *Handler) StartCountPlan(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.StartCountPlan(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CancelCountPlan(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	plan, err := h.svc.CancelCountPlan(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, plan)
}

func (h *Handler) ListCounts(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	rows, total, err := h.svc.ListCounts(c.Request.Context(), whID, strings.TrimSpace(c.Query("countType")), strings.TrimSpace(c.Query("status")), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, rows, total, page, pageSize)
}

func (h *Handler) GetCount(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetCount(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateCountItems(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req invtypes.UpdateCountItemsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.UpdateCountItems(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) GenerateCountDiff(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GenerateCountDiff(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if resp == nil {
		httpx.OK(c, gin.H{"hasDiff": false, "message": "盘点无差异，已自动完成并解冻"})
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListCountDiffs(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	rows, total, err := h.svc.ListCountDiffs(c.Request.Context(), whID, strings.TrimSpace(c.Query("docStatus")), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, rows, total, page, pageSize)
}

func (h *Handler) GetCountDiff(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetCountDiff(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) AuditCountDiff(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.AuditCountDiff(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
