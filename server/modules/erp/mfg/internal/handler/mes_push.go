package handler

import (
	mfgtypes "base-admin/modules/erp/mfg/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) GetMesConfig(c *gin.Context) {
	cfg, err := h.svc.GetMesConfig(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, cfg)
}

func (h *Handler) SaveMesConfig(c *gin.Context) {
	var req mfgtypes.SaveMesConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	cfg, err := h.svc.SaveMesConfig(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, cfg)
}

func (h *Handler) ListMesPushOrders(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListMesPushOrders(c.Request.Context(), mfgtypes.MesPushOrderQuery{
		BillNo:      c.Query("billNo"),
		ItemID:      c.Query("itemId"),
		PlanTrackNo: c.Query("planTrackNo"),
		PushStatus:  c.Query("pushStatus"),
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}

func (h *Handler) PushOrderToMes(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.PushOrderToMes(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) BatchPushOrdersToMes(c *gin.Context) {
	var req mfgtypes.BatchPushMesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.BatchPushOrdersToMes(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListMesPushLogs(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListMesPushLogs(c.Request.Context(), mfgtypes.MesPushLogQuery{
		OrderBillNo: c.Query("orderBillNo"),
		Status:      c.Query("status"),
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}
