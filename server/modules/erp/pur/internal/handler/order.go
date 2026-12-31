package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"net/http"
	"net/url"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListOrders(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	reqID, err := parseOptionalUUID(c.Query("requesterId"), "requesterId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	reqDeptID, err := parseOptionalUUID(c.Query("requesterDeptId"), "requesterDeptId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	buyerID, err := parseOptionalUUID(c.Query("buyerId"), "buyerId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var closed *bool
	if raw := strings.TrimSpace(c.Query("closed")); raw != "" {
		b := raw == "true" || raw == "1"
		closed = &b
	}
	rows, total, err := h.svc.ListOrders(c.Request.Context(), purtypes.OrderQuery{
		BillNo:           strings.TrimSpace(c.Query("billNo")),
		SupplierID:       supID,
		RequesterID:      reqID,
		RequesterDeptID:  reqDeptID,
		RequesterKeyword: strings.TrimSpace(c.Query("requesterKeyword")),
		BuyerID:          buyerID,
		DocStatus:        strings.TrimSpace(c.Query("docStatus")),
		ExecStatus:       strings.TrimSpace(c.Query("execStatus")),
		Status:           strings.TrimSpace(c.Query("status")),
		Closed:           closed,
		Page:             page,
		PageSize:         pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": rows, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) GetOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateOrder(c *gin.Context) {
	var req purtypes.SaveOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.CreateOrder(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SaveOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.UpdateOrder(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeleteOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteOrder(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SubmitOrder(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UnauditOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.UnauditOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CloseOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.CloseOrderReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.CloseOrder(c.Request.Context(), id, req.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ReopenOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.ReopenOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) PushRequisitionToOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.PushPRToOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.PushRequisitionToOrder(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DownloadOrderContract(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	filename, data, err := h.svc.ExportOrderContract(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	escaped := url.PathEscape(filename)
	c.Header("Access-Control-Expose-Headers", "Content-Disposition")
	c.Header("Content-Disposition", `attachment; filename="purchase_contract.docx"; filename*=UTF-8''`+escaped)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", data)
}
