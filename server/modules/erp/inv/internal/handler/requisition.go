package handler

import (
	"strings"

	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) GetRequisitionOptions(c *gin.Context) {
	lite := strings.TrimSpace(c.Query("lite")) == "1" || strings.EqualFold(strings.TrimSpace(c.Query("lite")), "true")
	res, err := h.svc.GetRequisitionOptions(c.Request.Context(), strings.TrimSpace(c.Query("itemKeyword")), lite, c.Query("include"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) QueryRequisitionAvailable(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	rawIDs := strings.TrimSpace(c.Query("itemIds"))
	itemIDs := make([]uuid.UUID, 0)
	if rawIDs != "" {
		for _, part := range strings.Split(rawIDs, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			id, pErr := uuid.Parse(p)
			if pErr != nil {
				httpx.Fail(c, httpx.BadRequest("无效的物料ID"))
				return
			}
			itemIDs = append(itemIDs, id)
		}
	}
	res, err := h.svc.QueryRequisitionAvailable(c.Request.Context(), whID, itemIDs)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	simple := make(map[string]any, len(res))
	for k, v := range res {
		simple[k] = v.AvailableQty
	}
	httpx.OK(c, gin.H{"available": simple, "details": res})
}

func (h *Handler) ListRequisitions(c *gin.Context) {
	deptID, err := parseOptionalUUID(c.Query("deptId"), "deptId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	applicantID, err := parseOptionalUUID(c.Query("applicantId"), "applicantId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateFrom, err := parseOptionalDate(c.Query("dateFrom"), "dateFrom")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateTo, err := parseOptionalDate(c.Query("dateTo"), "dateTo")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	q := invtypes.RequisitionQuery{
		BillNo:           strings.TrimSpace(c.Query("billNo")),
		DeptID:           deptID,
		ApplicantID:      applicantID,
		ApplicantKeyword: strings.TrimSpace(c.Query("applicantKeyword")),
		WarehouseID:      whID,
		PurposeCode:      strings.TrimSpace(c.Query("purposeCode")),
		DocStatus:        strings.TrimSpace(c.Query("docStatus")),
		ExecStatus:       strings.TrimSpace(c.Query("execStatus")),
		Status:           strings.TrimSpace(c.Query("status")),
		DateFrom:         dateFrom,
		DateTo:           dateTo,
		Page:             page,
		PageSize:         pageSize,
	}
	if v := strings.TrimSpace(c.Query("closed")); v != "" {
		b := v == "true" || v == "1"
		q.Closed = &b
	}
	rows, total, err := h.svc.ListRequisitions(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, rows, total, q.Page, q.PageSize)
}

func (h *Handler) GetRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetRequisition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateRequisition(c *gin.Context) {
	var req invtypes.SaveRequisitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.CreateRequisition(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req invtypes.SaveRequisitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.UpdateRequisition(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteRequisition(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) SubmitRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req invtypes.SubmitRequisitionReq
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.SubmitRequisition(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.UnauditRequisition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CloseRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req invtypes.CloseRequisitionReq
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.CloseRequisition(c.Request.Context(), id, req.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ReopenRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.ReopenRequisition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PushRequisitionToOtherOut(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req invtypes.PushRequisitionToOtherOutReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.PushRequisitionToOtherOut(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
