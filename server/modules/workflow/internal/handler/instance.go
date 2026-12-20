package handler

import (
	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
)

func (h *Handler) StartInstance(c *gin.Context) {
	var req service.StartInstanceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	inst, err := h.svc.StartInstance(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, inst)
}

func (h *Handler) ListMyInstances(c *gin.Context) {
	ident, ok := auth.FromCtx(c.Request.Context())
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	var pq httpx.PageQuery
	_ = c.ShouldBindQuery(&pq)
	uid := ident.UserID
	res, err := h.svc.ListInstances(c.Request.Context(), service.InstanceQuery{
		PageQuery:      pq,
		Keyword:        c.Query("keyword"),
		DefinitionCode: c.Query("definitionCode"),
		Status:         c.Query("status"),
		InitiatorID:    &uid,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListAllInstances(c *gin.Context) {
	var pq httpx.PageQuery
	_ = c.ShouldBindQuery(&pq)
	res, err := h.svc.ListInstances(c.Request.Context(), service.InstanceQuery{
		PageQuery:      pq,
		Keyword:        c.Query("keyword"),
		DefinitionCode: c.Query("definitionCode"),
		BizType:        c.Query("bizType"),
		Status:         c.Query("status"),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetInstanceDetail(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	allowAll := false
	if sc, has := authz.FromCtx(c.Request.Context()); has && sc.HasPerm("workflow:instance:list") {
		allowAll = true
	}
	detail, err := h.svc.GetInstanceDetail(c.Request.Context(), id, allowAll)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, detail)
}

func (h *Handler) WithdrawInstance(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body struct {
		Comment string `json:"comment"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.svc.WithdrawInstance(c.Request.Context(), id, body.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
