package handler

import (
	"io"
	"strings"
	"time"

	"base-admin/modules/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const maxAttachmentUploadBytes = 25 * 1024 * 1024 // 上限 25MB，最终仍由 platform/file SecurityPolicy 校验

// ListAttachments GET /bill/attachments?billType=...&billId=...&category=...
func (h *Handler) ListAttachments(c *gin.Context) {
	bt := strings.TrimSpace(c.Query("billType"))
	billID, err := uuid.Parse(strings.TrimSpace(c.Query("billId")))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的单据 ID"))
		return
	}
	res, err := h.svc.ListAttachments(c.Request.Context(), bt, billID, c.Query("category"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// CountAttachments GET /bill/attachments/counts?billType=...&billIds=id1,id2
func (h *Handler) CountAttachments(c *gin.Context) {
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
	res, err := h.svc.CountAttachmentsByBills(c.Request.Context(), bt, ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// UploadAttachment POST /bill/attachments (multipart/form-data)
func (h *Handler) UploadAttachment(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		httpx.Fail(c, httpx.BadRequest("请选择要上传的凭证文件"))
		return
	}
	billID, err := uuid.Parse(strings.TrimSpace(c.PostForm("billId")))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的单据 ID"))
		return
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

	res, err := h.svc.UploadAttachment(c.Request.Context(), service.UploadAttachmentInput{
		BillType: c.PostForm("billType"),
		BillID:   billID,
		BillNo:   c.PostForm("billNo"),
		Category: c.PostForm("category"),
		DocNo:    c.PostForm("docNo"),
		DocDate:  docDate,
		Amount:   amount,
		Remark:   c.PostForm("remark"),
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

// LinkAttachmentFile POST /bill/attachments/link-file
func (h *Handler) LinkAttachmentFile(c *gin.Context) {
	var req service.LinkAttachmentFileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.LinkAttachmentFile(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// UpdateAttachment PUT /bill/attachments/:id
func (h *Handler) UpdateAttachment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	var req service.UpdateAttachmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.UpdateAttachment(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// DeleteAttachment DELETE /bill/attachments/:id
func (h *Handler) DeleteAttachment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的凭证 ID"))
		return
	}
	if err := h.svc.DeleteAttachment(c.Request.Context(), id, c.Query("billNo")); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func parseAttachmentDate(raw string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, nil
		}
	}
	return time.Time{}, httpx.BadRequest("日期格式应为 YYYY-MM-DD")
}
