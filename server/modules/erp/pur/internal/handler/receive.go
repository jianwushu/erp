package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListReceives(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	orderID, err := parseOptionalUUID(c.Query("orderId"), "orderId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	rows, total, err := h.svc.ListReceives(c.Request.Context(), purtypes.ReceiveQuery{
		BillNo:       strings.TrimSpace(c.Query("billNo")),
		SupplierID:   supID,
		OrderID:      orderID,
		PurchaseMode: strings.TrimSpace(c.Query("purchaseMode")),
		PlatformType: strings.TrimSpace(c.Query("platformType")),
		ExtOrderNo:   strings.TrimSpace(c.Query("extOrderNo")),
		ShopName:     strings.TrimSpace(c.Query("shopName")),
		NeedStock:    strings.TrimSpace(c.Query("needStock")),
		DocStatus:    strings.TrimSpace(c.Query("docStatus")),
		Status:       strings.TrimSpace(c.Query("status")),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": rows, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) CheckReceiveExtOrderNo(c *gin.Context) {
	excludeID, err := parseOptionalUUID(c.Query("excludeId"), "excludeId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	matches, err := h.svc.CheckReceiveExtOrderNo(c.Request.Context(), strings.TrimSpace(c.Query("extOrderNo")), excludeID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"exists": len(matches) > 0, "matches": matches})
}

func (h *Handler) GetReceive(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetReceive(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateReceive(c *gin.Context) {
	var req purtypes.SaveReceiveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.CreateReceive(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateReceive(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SaveReceiveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.UpdateReceive(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeleteReceive(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteReceive(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditReceive(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.AuditReceive(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UnauditReceive(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.UnauditReceive(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) PushOrderToReceive(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.PushOrderToReceiveReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.PushOrderToReceive(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) PushReceiveToReceipt(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.PushReceiveToReceiptReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.PushReceiveToReceipt(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
