package handler

import (
	"io"
	"strconv"
	"strings"
	"time"

	"base-admin/modules/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ListVouchers GET /bill/vouchers
func (h *Handler) ListVouchers(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("pageSize"))
	res, err := h.svc.ListVouchers(c.Request.Context(), service.ListVouchersQuery{
		Category: c.Query("category"),
		Status:   c.Query("status"),
		BillType: c.Query("billType"),
		Keyword:  c.Query("keyword"),
		DateFrom: c.Query("dateFrom"),
		DateTo:   c.Query("dateTo"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ListVouchersByBill GET /bill/vouchers/by-bill?billType=...&billId=...&category=...
func (h *Handler) ListVouchersByBill(c *gin.Context) {
	bt := strings.TrimSpace(c.Query("billType"))
	billID, err := uuid.Parse(strings.TrimSpace(c.Query("billId")))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的单据 ID"))
		return
	}
	res, err := h.svc.ListVouchersByBill(c.Request.Context(), bt, billID, c.Query("category"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// CountVouchers GET /bill/vouchers/counts?billType=...&billIds=id1,id2
func (h *Handler) CountVouchers(c *gin.Context) {
	bt := strings.TrimSpace(c.Query("billType"))
	rawIDs := strings.TrimSpace(c.Query("billIds"))
	ids := make([]uuid.UUID, 0)
	if rawIDs != "" {
		for _, part := range strings.Split(rawIDs, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if u, err := uuid.Parse(part); err == nil {
				ids = append(ids, u)
			}
		}
	}
	res, err := h.svc.CountVouchersByBills(c.Request.Context(), bt, ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// QuickGenerateContract POST /bill/vouchers/quick-contract
func (h *Handler) QuickGenerateContract(c *gin.Context) {
	var req service.QuickContractReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.QuickGenerateContract(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// CreateVoucher POST /bill/vouchers (multipart/form-data，文件可选)
func (h *Handler) CreateVoucher(c *gin.Context) {
	var billID *uuid.UUID
	if rawBillID := strings.TrimSpace(c.PostForm("billId")); rawBillID != "" {
		parsed, err := uuid.Parse(rawBillID)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("无效的单据 ID"))
			return
		}
		billID = &parsed
	}

	var docDate *time.Time
	if rawDate := strings.TrimSpace(c.PostForm("docDate")); rawDate != "" {
		parsed, err := parseAttachmentDate(rawDate)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("无效的凭证日期格式"))
			return
		}
		docDate = &parsed
	}

	var amount *decimal.Decimal
	if rawAmt := strings.TrimSpace(c.PostForm("amount")); rawAmt != "" {
		d, err := decimal.NewFromString(rawAmt)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("无效的凭证金额"))
			return
		}
		amount = &d
	}

	var origName, mimeType string
	var data []byte
	if fh, err := c.FormFile("file"); err == nil && fh != nil {
		src, openErr := fh.Open()
		if openErr != nil {
			httpx.Fail(c, httpx.BadRequest("无法读取上传文件"))
			return
		}
		defer src.Close()
		buf, readErr := io.ReadAll(io.LimitReader(src, maxAttachmentUploadBytes+1))
		if readErr != nil {
			httpx.Fail(c, httpx.Internal("读取上传文件失败", readErr))
			return
		}
		data = buf
		origName = fh.Filename
		mimeType = fh.Header.Get("Content-Type")
	}

	res, err := h.svc.CreateVoucher(c.Request.Context(), service.CreateVoucherInput{
		BillType: c.PostForm("billType"),
		BillID:   billID,
		BillNo:   c.PostForm("billNo"),
		Category: c.PostForm("category"),
		CodeMode: c.PostForm("codeMode"),
		DocNo:    c.PostForm("docNo"),
		DocDate:  docDate,
		Amount:   amount,
		Remark:   c.PostForm("remark"),
		OrigName: origName,
		MimeType: mimeType,
		Data:     data,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// UploadVoucherFile POST /bill/vouchers/:id/file
func (h *Handler) UploadVoucherFile(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		httpx.Fail(c, httpx.BadRequest("请选择要上传的凭证文件"))
		return
	}
	src, err := fh.Open()
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无法读取上传文件"))
		return
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxAttachmentUploadBytes+1))
	if err != nil {
		httpx.Fail(c, httpx.Internal("读取上传文件失败", err))
		return
	}
	res, err := h.svc.UploadVoucherFile(c.Request.Context(), id, service.UploadVoucherFileInput{
		OrigName: fh.Filename,
		MimeType: fh.Header.Get("Content-Type"),
		Data:     data,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// UpdateVoucher PUT /bill/vouchers/:id
func (h *Handler) UpdateVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	var req service.UpdateVoucherReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.UpdateVoucher(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// AddVoucherRef POST /bill/vouchers/:id/refs
func (h *Handler) AddVoucherRef(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	var req service.AddVoucherRefReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.AddVoucherRef(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// RemoveVoucherRef DELETE /bill/vouchers/:id/refs/:refId
func (h *Handler) RemoveVoucherRef(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	refID, err := uuid.Parse(c.Param("refId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的关联 ID"))
		return
	}
	if err := h.svc.RemoveVoucherRef(c.Request.Context(), id, refID); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// VoidVoucher POST /bill/vouchers/:id/void
func (h *Handler) VoidVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	var req struct {
		Remark string `json:"remark"`
	}
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.VoidVoucher(c.Request.Context(), id, req.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// DeleteVoucher DELETE /bill/vouchers/:id
func (h *Handler) DeleteVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	if err := h.svc.DeleteVoucher(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// BatchDeleteVouchers POST /bill/vouchers/batch-delete
func (h *Handler) BatchDeleteVouchers(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	ids := make([]uuid.UUID, 0, len(req.IDs))
	for _, raw := range req.IDs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		u, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("无效的凭证 ID: "+raw))
			return
		}
		ids = append(ids, u)
	}
	deleted, err := h.svc.BatchDeleteVouchers(c.Request.Context(), ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deletedCount": deleted})
}
