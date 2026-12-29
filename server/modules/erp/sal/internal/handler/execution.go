package handler

import (
	"strings"

	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ==================== 销售订单 ====================

func (h *Handler) ListOrders(c *gin.Context) {
	page, size := parsePage(c)
	var closed *bool
	if raw := strings.TrimSpace(c.Query("closed")); raw != "" {
		b := raw == "true" || raw == "1"
		closed = &b
	}
	list, total, err := h.svc.ListOrders(c.Request.Context(), saltypes.OrderFilter{
		BillNo:     c.Query("billNo"),
		CustomerID: parseOptionalUUID(c.Query("customerId")),
		OwnerID:    parseOptionalUUID(c.Query("ownerId")),
		DeptID:     parseOptionalUUID(c.Query("deptId")),
		DocStatus:  c.Query("docStatus"),
		ExecStatus: c.Query("execStatus"),
		Status:     c.Query("status"),
		Closed:     closed,
		Page:       page,
		PageSize:   size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

// LookupOrderStock GET /api/v1/sal/order-stock?itemId=&warehouseId= — 销售订单录单时的实时可用量查询。
func (h *Handler) LookupOrderStock(c *gin.Context) {
	itemID := parseOptionalUUID(c.Query("itemId"))
	if itemID == nil {
		httpx.Fail(c, httpx.BadRequest("物料参数无效"))
		return
	}
	whID := uuid.Nil
	if raw := strings.TrimSpace(c.Query("warehouseId")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("仓库参数无效"))
			return
		}
		whID = parsed
	}
	res, err := h.svc.LookupOrderStock(c.Request.Context(), *itemID, whID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// LookupOrderStockBatch POST /api/v1/sal/order-stock/batch — 销售订单录单/详情批量实时可用量查询。
func (h *Handler) LookupOrderStockBatch(c *gin.Context) {
	var req saltypes.BatchLookupOrderStockReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.LookupOrderStockBatch(c.Request.Context(), req.Items)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ListOrderStockOptions GET /api/v1/sal/order-stock/options — 销售录单库存选择器（仓库+物料汇总，分页）。
func (h *Handler) ListOrderStockOptions(c *gin.Context) {
	page, size := parsePage(c)
	onlyNonZero := true
	if raw := strings.TrimSpace(c.Query("onlyNonZero")); raw != "" {
		onlyNonZero = raw == "true" || raw == "1"
	}
	list, total, err := h.svc.ListOrderStockOptions(c.Request.Context(), saltypes.OrderStockPickFilter{
		Keyword:     c.Query("keyword"),
		WarehouseID: parseOptionalUUID(c.Query("warehouseId")),
		ItemID:      parseOptionalUUID(c.Query("itemId")),
		OnlyNonZero: onlyNonZero,
		Page:        page,
		PageSize:    size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateOrder(c *gin.Context) {
	var req saltypes.SaveOrderReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreateOrder(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SaveOrderReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdateOrder(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteOrder(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.SubmitOrder(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.UnauditOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CloseOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.CloseOrder(c.Request.Context(), id, body.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ReopenOrder(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.ReopenOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushOrderToOutbound(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		WarehouseID *uuid.UUID `json:"warehouseId"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.PushOrderToOutbound(c.Request.Context(), id, body.WarehouseID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 销售出库单 ====================

func (h *Handler) ListOutbounds(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListOutbounds(c.Request.Context(), saltypes.OutboundFilter{
		BillNo:      c.Query("billNo"),
		CustomerID:  parseOptionalUUID(c.Query("customerId")),
		WarehouseID: parseOptionalUUID(c.Query("warehouseId")),
		DocStatus:   c.Query("docStatus"),
		Status:      c.Query("status"),
		Page:        page,
		PageSize:    size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetOutbound(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetOutbound(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateOutbound(c *gin.Context) {
	var req saltypes.SaveOutboundReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreateOutbound(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateOutbound(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SaveOutboundReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdateOutbound(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteOutbound(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteOutbound(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AuditOutbound(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.AuditOutbound(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditOutbound(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.UnauditOutbound(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushOutboundToReturn(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		ReturnType  string     `json:"returnType"`
		WarehouseID *uuid.UUID `json:"warehouseId"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.PushOutboundToReturn(c.Request.Context(), id, body.ReturnType, body.WarehouseID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 发运管理 ====================

func (h *Handler) ListShipments(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListShipments(c.Request.Context(), saltypes.ShipmentFilter{
		Keyword:    c.Query("keyword"),
		CustomerID: parseOptionalUUID(c.Query("customerId")),
		OutboundID: parseOptionalUUID(c.Query("outboundId")),
		ShipStatus: c.Query("shipStatus"),
		Status:     c.Query("status"),
		Page:       page,
		PageSize:   size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetShipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetShipment(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateShipment(c *gin.Context) {
	var req saltypes.SaveShipmentReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreateShipment(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateShipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SaveShipmentReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdateShipment(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteShipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteShipment(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DispatchShipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.DispatchShipment(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeliverShipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		ReceiptNote string `json:"receiptNote"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.DeliverShipment(c.Request.Context(), id, body.ReceiptNote)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 销售退货单 ====================

func (h *Handler) ListReturns(c *gin.Context) {
	page, size := parsePage(c)
	list, total, err := h.svc.ListReturns(c.Request.Context(), saltypes.ReturnFilter{
		BillNo:      c.Query("billNo"),
		CustomerID:  parseOptionalUUID(c.Query("customerId")),
		WarehouseID: parseOptionalUUID(c.Query("warehouseId")),
		ReturnType:  c.Query("returnType"),
		DocStatus:   c.Query("docStatus"),
		Status:      c.Query("status"),
		Page:        page,
		PageSize:    size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	okPage(c, list, total, page, size)
}

func (h *Handler) GetReturn(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetReturn(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateReturn(c *gin.Context) {
	var req saltypes.SaveReturnReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreateReturn(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateReturn(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req saltypes.SaveReturnReq
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.UpdateReturn(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteReturn(c *gin.Context) {
	id, ok := parseID(c)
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
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.AuditReturn(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditReturn(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.svc.UnauditReturn(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
