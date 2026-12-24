package file

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type handler struct {
	svc *Service
}

func newHandler(svc *Service) *handler { return &handler{svc: svc} }

func (h *handler) upload(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		httpx.Fail(c, httpx.BadRequestKey("file.file_required"))
		return
	}

	var bizID *uuid.UUID
	if rawBizID := strings.TrimSpace(c.PostForm("bizId")); rawBizID != "" {
		parsed, err := uuid.Parse(rawBizID)
		if err != nil {
			httpx.Fail(c, httpx.BadRequestKey("file.invalid_biz_id"))
			return
		}
		bizID = &parsed
	}

	src, err := fh.Open()
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("file.file_required"))
		return
	}
	defer src.Close()

	// 多读 1 字节即可触发 SecurityPolicy 的大小超限校验，同时避免超大请求撑爆内存。
	data, err := io.ReadAll(io.LimitReader(src, h.svc.MaxSizeBytes()+1))
	if err != nil {
		httpx.Fail(c, httpx.InternalKey("file.storage_error", err))
		return
	}

	meta, err := h.svc.Upload(
		c.Request.Context(),
		fh.Filename,
		fh.Header.Get("Content-Type"),
		data,
		c.PostForm("bizType"),
		bizID,
		c.PostForm("tag"),
	)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, meta)
}

func (h *handler) list(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)

	var isTemp *bool
	if raw := strings.TrimSpace(c.Query("isTemp")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			isTemp = &b
		}
	}

	res, err := h.svc.List(c.Request.Context(), q, c.Query("keyword"), c.Query("bizType"), isTemp)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) content(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	data, meta, err := h.svc.GetContent(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=300")
	c.Header("Content-Disposition", buildContentDispositionWithType("inline", meta.OrigName))
	c.Header("Access-Control-Expose-Headers", "Content-Disposition")
	c.Data(http.StatusOK, meta.MimeType, data)
}

func (h *handler) thumb(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	data, meta, err := h.svc.GetThumb(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=300")
	c.Data(http.StatusOK, meta.MimeType, data)
}

func (h *handler) download(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	data, meta, err := h.svc.GetContent(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", buildContentDisposition(meta.OrigName))
	c.Header("Access-Control-Expose-Headers", "Content-Disposition")
	c.Data(http.StatusOK, meta.MimeType, data)
}

func (h *handler) remove(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func buildContentDisposition(filename string) string {
	return buildContentDispositionWithType("attachment", filename)
}

func buildContentDispositionWithType(dispositionType, filename string) string {
	safe := sanitizeFilename(filename)
	if safe == "" {
		safe = "download"
	}
	asciiFallback := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, safe)
	return fmt.Sprintf("%s; filename=%q; filename*=UTF-8''%s", dispositionType, asciiFallback, url.PathEscape(safe))
}
