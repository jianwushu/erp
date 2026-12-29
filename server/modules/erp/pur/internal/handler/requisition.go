package handler

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ============================================================================
// 2. 采购申请单
// ============================================================================

func (h *Handler) ListRequisitions(c *gin.Context) {
	page, pageSize := parsePageParams(c)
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
	var closed *bool
	if raw := strings.TrimSpace(c.Query("closed")); raw != "" {
		b := raw == "true" || raw == "1"
		closed = &b
	}
	rows, total, err := h.svc.ListRequisitions(c.Request.Context(), purtypes.RequisitionQuery{
		BillNo:           strings.TrimSpace(c.Query("billNo")),
		DeptID:           deptID,
		ApplicantID:      applicantID,
		ApplicantKeyword: strings.TrimSpace(c.Query("applicantKeyword")),
		DocStatus:        strings.TrimSpace(c.Query("docStatus")),
		ExecStatus:       strings.TrimSpace(c.Query("execStatus")),
		ExecStage:        strings.TrimSpace(c.Query("execStage")),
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

func (h *Handler) GetRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetRequisition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateRequisition(c *gin.Context) {
	var req purtypes.SaveRequisitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.CreateRequisition(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SaveRequisitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.UpdateRequisition(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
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
	httpx.OK(c, nil)
}

func (h *Handler) SubmitRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.SubmitReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.SubmitRequisition(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UnauditRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.UnauditRequisition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CloseRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req purtypes.CloseRequisitionReq
	_ = c.ShouldBindJSON(&req)
	resp, err := h.svc.CloseRequisition(c.Request.Context(), id, req.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ReopenRequisition(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.ReopenRequisition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
