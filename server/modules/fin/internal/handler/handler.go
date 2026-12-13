package handler

import (
	"strconv"
	"strings"
	"time"

	"base-admin/modules/fin/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func parsePage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return page, pageSize
}

func parseOptionalUUID(raw string) *uuid.UUID {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if id, err := uuid.Parse(s); err == nil {
		return &id
	}
	return nil
}

// --- AP ---

func (h *Handler) ListAP(c *gin.Context) {
	page, pageSize := parsePage(c)
	list, total, err := h.svc.ListAP(c.Request.Context(), service.APARListReq{
		PartnerID: parseOptionalUUID(c.Query("supplierId")),
		DocStatus: c.Query("docStatus"),
		OnlyOpen:  c.Query("onlyOpen") == "true",
		Keyword:   c.Query("keyword"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) CreateAP(c *gin.Context) {
	var req service.ManualAPARCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreateManualAP(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) AuditAP(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.AuditAP(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

// --- AR ---

func (h *Handler) ListAR(c *gin.Context) {
	page, pageSize := parsePage(c)
	list, total, err := h.svc.ListAR(c.Request.Context(), service.APARListReq{
		PartnerID: parseOptionalUUID(c.Query("customerId")),
		DocStatus: c.Query("docStatus"),
		OnlyOpen:  c.Query("onlyOpen") == "true",
		Keyword:   c.Query("keyword"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) CreateAR(c *gin.Context) {
	var req service.ManualAPARCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreateManualAR(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) AuditAR(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.AuditAR(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) ArBalance(c *gin.Context) {
	customerID, err := uuid.Parse(c.Param("customerId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 customerId"))
		return
	}
	resp, err := h.svc.ArBalance(c.Request.Context(), customerID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// --- Payment ---

func (h *Handler) ListPayments(c *gin.Context) {
	page, pageSize := parsePage(c)
	list, total, err := h.svc.ListPayments(c.Request.Context(), service.APARListReq{
		PartnerID: parseOptionalUUID(c.Query("supplierId")),
		DocStatus: c.Query("docStatus"),
		OnlyOpen:  c.Query("onlyOpen") == "true",
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) CreatePayment(c *gin.Context) {
	var req service.FundDocSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreatePayment(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) AuditPayment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.AuditPayment(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UnauditPayment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.UnauditPayment(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) DeletePayment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.DeletePayment(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// --- Collection ---

func (h *Handler) ListCollections(c *gin.Context) {
	page, pageSize := parsePage(c)
	list, total, err := h.svc.ListCollections(c.Request.Context(), service.APARListReq{
		PartnerID: parseOptionalUUID(c.Query("customerId")),
		DocStatus: c.Query("docStatus"),
		OnlyOpen:  c.Query("onlyOpen") == "true",
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) CreateCollection(c *gin.Context) {
	var req service.FundDocSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.CreateCollection(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) AuditCollection(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.AuditCollection(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UnauditCollection(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.UnauditCollection(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) DeleteCollection(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.DeleteCollection(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// --- Settle & Statement ---

func (h *Handler) ListSettles(c *gin.Context) {
	page, pageSize := parsePage(c)
	list, total, err := h.svc.ListSettles(c.Request.Context(), c.Query("direction"), parseOptionalUUID(c.Query("partnerId")), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) ExecuteSettle(c *gin.Context) {
	var req service.SettleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	list, err := h.svc.ExecuteSettle(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) ReverseSettle(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.ReverseSettle(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) PartnerStatement(c *gin.Context) {
	partnerID, err := uuid.Parse(strings.TrimSpace(c.Query("partnerId")))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 partnerId"))
		return
	}
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	to := now.Truncate(24 * time.Hour)
	if v := strings.TrimSpace(c.Query("from")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			from = t
		}
	}
	if v := strings.TrimSpace(c.Query("to")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			to = t
		}
	}
	resp, err := h.svc.PartnerStatement(c.Request.Context(), c.Query("partnerType"), partnerID, from, to)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// --- Voucher Templates & Vouchers ---

func (h *Handler) ListVoucherTpls(c *gin.Context) {
	list, err := h.svc.ListVoucherTpls(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) CreateVoucherTpl(c *gin.Context) {
	var req service.VoucherTplSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.SaveVoucherTpl(c.Request.Context(), nil, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UpdateVoucherTpl(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	var req service.VoucherTplSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	rec, err := h.svc.SaveVoucherTpl(c.Request.Context(), &id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) ListVouchers(c *gin.Context) {
	page, pageSize := parsePage(c)
	list, total, err := h.svc.ListVouchers(c.Request.Context(), c.Query("periodMonth"), c.Query("docStatus"), c.Query("keyword"), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) GetVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	resp, err := h.svc.GetVoucher(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) CreateVoucher(c *gin.Context) {
	var req service.VoucherCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.CreateManualVoucher(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) GenerateVoucher(c *gin.Context) {
	var req service.VoucherGenerateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	resp, err := h.svc.GenerateVoucherFromDoc(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) AuditVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.AuditVoucher(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) UnauditVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	rec, err := h.svc.UnauditVoucher(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rec)
}

func (h *Handler) DeleteVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 id"))
		return
	}
	if err := h.svc.DeleteVoucher(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
