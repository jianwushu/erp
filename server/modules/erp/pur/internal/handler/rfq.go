package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"io"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) ListRFQs(c *gin.Context) {
	page, size := parsePageParams(c)
	buyerID, err := parseOptionalUUID(c.Query("buyerId"), "buyerId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	list, total, err := h.svc.ListRFQs(c.Request.Context(), purtypes.RFQQuery{
		BillNo:    strings.TrimSpace(c.Query("billNo")),
		Title:     strings.TrimSpace(c.Query("title")),
		DocStatus: strings.TrimSpace(c.Query("docStatus")),
		RFQStatus: strings.TrimSpace(c.Query("rfqStatus")),
		Status:    strings.TrimSpace(c.Query("status")),
		BuyerID:   buyerID,
		Page:      page,
		PageSize:  size,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": size})
}

func (h *Handler) GetRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetRFQ(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateRFQ(c *gin.Context) {
	var req purtypes.SaveRFQReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.CreateRFQ(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SaveRFQReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.UpdateRFQ(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) AddRFQSuppliers(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Suppliers []purtypes.RFQSupplierReq `json:"suppliers"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.AddRFQSuppliers(c.Request.Context(), id, body.Suppliers)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) RemoveRFQSupplier(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	supplierID, err := parsePathUUID(c, "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.RemoveRFQSupplier(c.Request.Context(), id, supplierID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteRFQ(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) SubmitRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SubmitReq
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.SubmitRFQ(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CloseRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&body); err != nil && err != io.EOF {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.CloseRFQ(c.Request.Context(), id, body.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ReopenRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.ReopenRFQ(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetRFQCompareMatrix(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetRFQCompareMatrix(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) AwardRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.AwardRFQReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.AwardRFQ(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushRFQToPriceList(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.PushRFQToPriceListReq
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.PushRFQToPriceList(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushRFQToOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Remark string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&body); err != nil && err != io.EOF {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.PushRFQToOrder(c.Request.Context(), id, body.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushRequisitionToRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Title       string      `json:"title"`
		SupplierIDs []uuid.UUID `json:"supplierIds"`
	}
	if err := c.ShouldBindJSON(&body); err != nil && err != io.EOF {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.PushRequisitionToRFQ(c.Request.Context(), id, body.SupplierIDs, body.Title)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
