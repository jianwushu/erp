package handler

import (
	"strconv"

	planapi "base-admin/modules/plan/api"
	"base-admin/modules/plan/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func parseUUID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 ID 参数"))
		return uuid.Nil, false
	}
	return id, true
}

func parsePage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return service.NormalizePage(page, pageSize)
}

func okPage(c *gin.Context, list any, total int64, page, size int) {
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": size})
}

// ============================================================================
// 需求池
// ============================================================================

func (h *Handler) ListDemands(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListDemands(c.Request.Context(), service.DemandQuery{
		Keyword:      c.Query("keyword"),
		DemandType:   c.Query("demandType"),
		PlanStrategy: c.Query("planStrategy"),
		Status:       c.Query("status"),
		PlanTrackNo:  c.Query("planTrackNo"),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}

func (h *Handler) CreateDemand(c *gin.Context) {
	var req service.SaveDemandReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.CreateDemand(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateDemand(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	var req service.SaveDemandReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.UpdateDemand(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeleteDemand(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDemand(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SyncSalesDemands(c *gin.Context) {
	var req struct {
		SourceType string `json:"sourceType"`
	}
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SyncDemandsFromSales(c.Request.Context(), req.SourceType)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ReleaseTrackNo(c *gin.Context) {
	var req struct {
		PlanTrackNo string `json:"planTrackNo" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	cnt, err := h.svc.ReleaseTrackNo(c.Request.Context(), req.PlanTrackNo)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"affected": cnt})
}

// ============================================================================
// MRP 运算
// ============================================================================

func (h *Handler) ListMrpRuns(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListMrpRuns(c.Request.Context(), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}

func (h *Handler) GetMrpRun(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.GetMrpRun(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) RunMRP(c *gin.Context) {
	var req service.RunMRPReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.RunMRP(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// ============================================================================
// 计划订单与投放
// ============================================================================

func (h *Handler) ListPlanOrders(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListPlanOrders(c.Request.Context(), service.PlanOrderQuery{
		MrpRunID:     c.Query("mrpRunId"),
		SupplyType:   c.Query("supplyType"),
		Status:       c.Query("status"),
		PlanStrategy: c.Query("planStrategy"),
		PlanTrackNo:  c.Query("planTrackNo"),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}

func (h *Handler) UpdatePlanOrder(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	var req service.UpdatePlanOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.UpdatePlanOrder(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ConfirmPlanOrders(c *gin.Context) {
	var req struct {
		IDs []uuid.UUID `json:"ids" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	cnt, err := h.svc.ConfirmPlanOrders(c.Request.Context(), req.IDs)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"confirmed": cnt})
}

func (h *Handler) CancelPlanOrders(c *gin.Context) {
	var req struct {
		IDs []uuid.UUID `json:"ids" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	cnt, err := h.svc.CancelPlanOrders(c.Request.Context(), req.IDs)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"cancelled": cnt})
}

func (h *Handler) ReleaseOrders(c *gin.Context) {
	var req service.ReleaseOrdersReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.ReleaseOrders(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// ============================================================================
// 采购成本分析、齐套分析与销售一键下达生产
// ============================================================================

func (h *Handler) CostAnalysis(c *gin.Context) {
	var req service.CostAnalysisReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.CostAnalysis(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) KittingCheck(c *gin.Context) {
	var req service.KittingCheckReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.KittingCheck(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) KittingShortageToPur(c *gin.Context) {
	var req service.KittingToPurReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.KittingShortageToPur(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) QuickPlanFromSales(c *gin.Context) {
	var req planapi.QuickPlanFromSalesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.QuickPlanFromSales(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
