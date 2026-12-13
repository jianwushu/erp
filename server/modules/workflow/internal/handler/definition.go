package handler

import (
	"strconv"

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
