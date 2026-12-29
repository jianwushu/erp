package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListReceipts(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	orderID, err := parseOptionalUUID(c.Query("orderId"), "orderId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	rows, total, err := h.svc.ListReceipts(c.Request.Context(), purtypes.ReceiptQuery{
		BillNo:       strings.TrimSpace(c.Query("billNo")),
		SupplierID:   supID,
		WarehouseID:  whID,
		OrderID:      orderID,
		PurchaseMode: strings.TrimSpace(c.Query("purchaseMode")),
		PlatformType: strings.TrimSpace(c.Query("platformType")),
		ExtOrderNo:   strings.TrimSpace(c.Query("extOrderNo")),
		ShopName:     strings.TrimSpace(c.Query("shopName")),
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

func (h *Handler) CheckReceiptExtOrderNo(c *gin.Context) {
	excludeID, err := parseOptionalUUID(c.Query("excludeId"), "excludeId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	matches, err := h.svc.CheckExtOrderNo(c.Request.Context(), strings.TrimSpace(c.Query("extOrderNo")), excludeID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"exists": len(matches) > 0, "matches": matches})
}

func (h *Handler) GetReceipt(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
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
	var req purtypes.SaveReceiptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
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
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SaveReceiptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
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
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteReceipt(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditReceipt(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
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
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.UnauditReceipt(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) PushOrderToReceipt(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.PushOrderToReceiptReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.PushOrderToReceipt(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
