package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
)

func (h *Handler) ListDefinitions(c *gin.Context) {
	var pq httpx.PageQuery
	_ = c.ShouldBindQuery(&pq)
	var statusPtr *int16
	if s := c.Query("status"); s != "" {
		if v, err := strconv.ParseInt(s, 10, 16); err == nil {
			v16 := int16(v)
			statusPtr = &v16
		}
	}
	res, err := h.svc.ListDefinitions(c.Request.Context(), service.DefinitionQuery{
		PageQuery: pq,
		Keyword:   c.Query("keyword"),
		Category:  c.Query("category"),
		BizType:   c.Query("bizType"),
		Status:    statusPtr,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListEnabledDefinitions(c *gin.Context) {
	list, err := h.svc.ListEnabledDefinitions(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) GetDefinition(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	def, err := h.svc.GetDefinition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) CreateDefinition(c *gin.Context) {
	var req service.SaveDefinitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	def, err := h.svc.CreateDefinition(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) UpdateDefinition(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveDefinitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	def, err := h.svc.UpdateDefinition(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) DeleteDefinition(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDefinition(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SimulateDefinition(c *gin.Context) {
	var req service.SimulateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.SimulateDefinition(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) SetDefinitionStatus(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body struct {
		Status *int16 `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Status == nil {
		httpx.Fail(c, httpx.BadRequest("status 必填且仅支持 0 或 1"))
		return
	}
	def, err := h.svc.SetDefinitionStatus(c.Request.Context(), id, *body.Status)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) ExportDefinition(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	payload, err := h.svc.ExportDefinition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	safeCode := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			return r
		}
		return '_'
	}, payload.Definition.Code)
	if safeCode == "" {
		safeCode = "workflow"
	}
	filename := fmt.Sprintf("%s.workflow.json", safeCode)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/json; charset=utf-8", b)
}

func (h *Handler) ImportDefinition(c *gin.Context) {
	var payload service.DefinitionExportPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("workflow.invalid_import_payload", err.Error()))
		return
	}
	def, err := h.svc.ImportDefinition(c.Request.Context(), payload)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}
