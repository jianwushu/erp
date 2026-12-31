package handler

import (
	"net/http"
	"strings"

	"base-admin/modules/print/internal/service"
	"base-admin/modules/print/internal/types"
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

func (h *Handler) ListBizTypes(c *gin.Context) {
	httpx.OK(c, h.svc.ListBizTypes(c.Request.Context()))
}

func (h *Handler) GetBizSchema(c *gin.Context) {
	bizType := strings.TrimSpace(c.Param("bizType"))
	meta, err := h.svc.GetBizSchema(bizType)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, meta)
}

func (h *Handler) ListTemplates(c *gin.Context) {
	var q types.TemplateQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.ListTemplates(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetTemplate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid template id"))
		return
	}
	res, err := h.svc.GetTemplate(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateTemplate(c *gin.Context) {
	var req types.CreateTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.CreateTemplate(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateTemplate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid template id"))
		return
	}
	var req types.UpdateTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.UpdateTemplate(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) SaveDesign(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid template id"))
		return
	}
	var req types.SaveDesignReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.SaveDesign(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteTemplate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid template id"))
		return
	}
	if err := h.svc.DeleteTemplate(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) CopyTemplate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid template id"))
		return
	}
	var req types.CopyTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.CopyTemplate(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) SetDefaultTemplate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid template id"))
		return
	}
	if err := h.svc.SetDefaultTemplate(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ExportTemplate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid template id"))
		return
	}
	res, err := h.svc.ExportTemplate(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ImportTemplate(c *gin.Context) {
	var req types.ImportTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.ImportTemplate(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetBgFile(c *gin.Context) {
	fileID, err := uuid.Parse(c.Param("fileId"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("invalid file id"))
		return
	}
	data, meta, err := h.svc.ReadBgFile(c.Request.Context(), fileID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	ct := "image/png"
	if meta != nil && meta.MimeType != "" {
		ct = meta.MimeType
	}
	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, ct, data)
}

func (h *Handler) ListOptions(c *gin.Context) {
	bizType := strings.TrimSpace(c.Query("bizType"))
	res, err := h.svc.ListOptions(c.Request.Context(), bizType)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) RenderData(c *gin.Context) {
	var req types.RenderDataReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.RenderData(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) QueryBizStats(c *gin.Context) {
	bizType := strings.TrimSpace(c.Query("bizType"))
	idsRaw := strings.TrimSpace(c.Query("ids"))
	if bizType == "" || idsRaw == "" {
		httpx.OK(c, map[string]types.BizPrintStat{})
		return
	}
	var ids []string
	for _, s := range strings.Split(idsRaw, ",") {
		if t := strings.TrimSpace(s); t != "" {
			ids = append(ids, t)
		}
	}
	res, err := h.svc.QueryBizStats(c.Request.Context(), bizType, ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) RecordLogs(c *gin.Context) {
	var req types.RecordLogReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	if err := h.svc.RecordLogs(c.Request.Context(), req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ListLogs(c *gin.Context) {
	var q types.LogQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.ListLogs(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
