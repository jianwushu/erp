package handler

import (
	"io"
	"net/http"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) uploadMedia(c *gin.Context, bizType string) {
	fh, err := c.FormFile("file")
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("请选择要上传的文件"))
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("读取上传文件失败"))
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, 20*1024*1024+1))
	if err != nil {
		httpx.Fail(c, httpx.Internal("读取文件内容失败", err))
		return
	}
	var bizID *uuid.UUID
	if raw := strings.TrimSpace(c.PostForm("bizId")); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			bizID = &id
		}
	}
	tag := strings.TrimSpace(c.PostForm("tag"))
	mimeType := fh.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	meta, err := h.svc.UploadMedia(c.Request.Context(), bizType, bizID, tag, fh.Filename, mimeType, data)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, meta)
}

func (h *Handler) deleteMedia(c *gin.Context, bizType string) {
	id, ok := parseUUIDParam(c, "fileId")
	if !ok {
		return
	}
	if err := h.svc.DeleteMedia(c.Request.Context(), bizType, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) UploadItemMedia(c *gin.Context) { h.uploadMedia(c, "mdm_item") }
func (h *Handler) DeleteItemMedia(c *gin.Context) { h.deleteMedia(c, "mdm_item") }
func (h *Handler) UploadBomMedia(c *gin.Context)  { h.uploadMedia(c, "mdm_bom") }
func (h *Handler) DeleteBomMedia(c *gin.Context)  { h.deleteMedia(c, "mdm_bom") }
