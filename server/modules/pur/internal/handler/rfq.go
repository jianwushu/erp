package handler

import (
	"strings"

	"base-admin/modules/pur/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ============================================================================
// 3. 询价单
// ============================================================================

func (h *Handler) ListRFQs(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	rfqStatus := strings.TrimSpace(c.Query("rfqStatus"))
	if rfqStatus == "" {
		rfqStatus = strings.TrimSpace(c.Query("status"))
	}
	rows, total, err := h.svc.ListRFQs(c.Request.Context(), service.RFQQuery{
		BillNo:    strings.TrimSpace(c.Query("billNo")),
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		RfqStatus: rfqStatus,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": rows, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) GetRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetRFQ(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateRFQ(c *gin.Context) {
	var req service.SaveRFQReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.CreateRFQ(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req service.SaveRFQReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效: "+err.Error()))
		return
	}
	resp, err := h.svc.UpdateRFQ(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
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
	httpx.OK(c, nil)
}

func (h *Handler) SendRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.SendRFQ(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CloseRFQ(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.CloseRFQ(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
