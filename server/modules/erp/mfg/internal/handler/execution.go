package handler

import (
	mfgtypes "base-admin/modules/erp/mfg/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// WP-17：生产领料、退料、完工入库与工单成本差异 HTTP 处理器
// ============================================================================

func (h *Handler) SuggestKitPick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	kitQty, err := decimal.NewFromString(c.DefaultQuery("kitQty", "1"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的套数参数"))
		return
	}
	rows, err := h.svc.SuggestKitPick(c.Request.Context(), id, kitQty)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rows)
}

func (h *Handler) ListPicks(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListPicks(c.Request.Context(), mfgtypes.PickQuery{
		BillNo:    c.Query("billNo"),
		OrderID:   c.Query("orderId"),
		DocStatus: c.Query("docStatus"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}

func (h *Handler) GetPick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.GetPick(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreatePick(c *gin.Context) {
	var req mfgtypes.SavePickReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.CreatePick(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdatePick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	var req mfgtypes.SavePickReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.UpdatePick(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeletePick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeletePick(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditPick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.AuditPick(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UnauditPick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.UnauditPick(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListReturns(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListReturns(c.Request.Context(), mfgtypes.ReturnQuery{
		BillNo:    c.Query("billNo"),
		OrderID:   c.Query("orderId"),
		DocStatus: c.Query("docStatus"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}

func (h *Handler) GetReturn(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.GetReturn(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateReturn(c *gin.Context) {
	var req mfgtypes.SaveReturnReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.CreateReturn(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateReturn(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	var req mfgtypes.SaveReturnReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.UpdateReturn(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeleteReturn(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteReturn(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditReturn(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.AuditReturn(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UnauditReturn(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.UnauditReturn(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) GetReceiptMaterialMatch(c *gin.Context) {
	orderIDStr := c.Query("orderId")
	orderID, err := uuid.Parse(orderIDStr)
	if err != nil || orderID == uuid.Nil {
		httpx.Fail(c, httpx.BadRequest("无效的生产订单 ID"))
		return
	}
	goodQty := decimal.Zero
	if raw := c.Query("goodQty"); raw != "" {
		q, err := decimal.NewFromString(raw)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("无效的合格数量参数"))
			return
		}
		goodQty = q
	}
	var excludeID uuid.UUID
	if raw := c.Query("excludeReceiptId"); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			excludeID = id
		}
	}
	resp, err := h.svc.GetReceiptMaterialMatch(c.Request.Context(), orderID, goodQty, excludeID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListReceipts(c *gin.Context) {
	page, pageSize := parsePage(c)
	rows, total, err := h.svc.ListReceipts(c.Request.Context(), mfgtypes.ReceiptQuery{
		BillNo:    c.Query("billNo"),
		OrderID:   c.Query("orderId"),
		DocStatus: c.Query("docStatus"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, rows, total, page, pageSize)
}

func (h *Handler) GetReceipt(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.GetReceipt(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateReceipt(c *gin.Context) {
	var req mfgtypes.SaveReceiptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.CreateReceipt(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateReceipt(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	var req mfgtypes.SaveReceiptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.UpdateReceipt(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeleteReceipt(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteReceipt(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditReceipt(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.AuditReceipt(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UnauditReceipt(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.UnauditReceipt(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// PushPickFromOrder 生产订单下推领料草稿。
func (h *Handler) PushPickFromOrder(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.PushPickFromOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// PushReturnFromPick 生产领料单下推退料草稿。
func (h *Handler) PushReturnFromPick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.PushReturnFromPick(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// PushReceiptFromPick 生产领料单下推完工入库草稿。
func (h *Handler) PushReceiptFromPick(c *gin.Context) {
	id, ok := parseUUID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.PushReceiptFromPick(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
