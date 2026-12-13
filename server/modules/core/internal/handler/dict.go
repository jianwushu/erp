package handler

import (
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListDictTypes(c *gin.Context) {
	list, err := h.svc.ListDictTypes(c.Request.Context(), c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) CreateDictType(c *gin.Context) {
	var req model.SysDictType
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" || req.Code == "" {
		httpx.Fail(c, httpx.BadRequestKey("core.dict.type_required"))
		return
	}
	req.BaseModel = pgdb.BaseModel{}
	if err := h.svc.CreateDictType(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (h *Handler) UpdateDictType(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req model.SysDictType
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.dict.type_invalid"))
		return
	}
	if err := h.svc.UpdateDictType(c.Request.Context(), id, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteDictType(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDictType(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ListDictData(c *gin.Context) {
	list, err := h.svc.ListDictData(c.Request.Context(), c.Query("dictCode"), false)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) DictDataByCode(c *gin.Context) {
	list, err := h.svc.ListDictData(c.Request.Context(), c.Param("code"), true)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) CreateDictData(c *gin.Context) {
	var req model.SysDictData
	if err := c.ShouldBindJSON(&req); err != nil || req.DictCode == "" || req.Label == "" {
		httpx.Fail(c, httpx.BadRequestKey("core.dict.data_required"))
		return
	}
	req.BaseModel = pgdb.BaseModel{}
	if err := h.svc.CreateDictData(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (h *Handler) UpdateDictData(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req model.SysDictData
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.dict.data_invalid"))
		return
	}
	if err := h.svc.UpdateDictData(c.Request.Context(), id, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteDictData(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDictData(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
