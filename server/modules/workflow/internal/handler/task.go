package handler

import (
	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) ListTodoTasks(c *gin.Context) {
	var pq httpx.PageQuery
	_ = c.ShouldBindQuery(&pq)
	res, err := h.svc.ListMyTasks(c.Request.Context(), service.TaskQuery{
		PageQuery: pq,
		Keyword:   c.Query("keyword"),
	}, true)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListDoneTasks(c *gin.Context) {
	var pq httpx.PageQuery
	_ = c.ShouldBindQuery(&pq)
	res, err := h.svc.ListMyTasks(c.Request.Context(), service.TaskQuery{
		PageQuery: pq,
		Keyword:   c.Query("keyword"),
		Status:    c.Query("status"),
	}, false)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ApproveTask(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body struct {
		Comment string `json:"comment"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.svc.ApproveTask(c.Request.Context(), id, body.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) RejectTask(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body struct {
		Comment string `json:"comment"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.svc.RejectTask(c.Request.Context(), id, body.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) TransferTask(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body struct {
		TargetUserID string `json:"targetUserId" binding:"required"`
		Comment      string `json:"comment"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	targetID, err := uuid.Parse(body.TargetUserID)
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.TransferTask(c.Request.Context(), id, targetID, body.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ReturnTask(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body struct {
		TargetNodeID string `json:"targetNodeId" binding:"required"`
		Comment      string `json:"comment"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	if err := h.svc.ReturnTask(c.Request.Context(), id, body.TargetNodeID, body.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AddSignTask(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body struct {
		Mode          string   `json:"mode" binding:"required"`
		TargetUserIDs []string `json:"targetUserIds" binding:"required"`
		Comment       string   `json:"comment"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	ids := make([]uuid.UUID, 0, len(body.TargetUserIDs))
	for _, s := range body.TargetUserIDs {
		uid, err := uuid.Parse(s)
		if err != nil {
			httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
			return
		}
		ids = append(ids, uid)
	}
	if err := h.svc.AddSignTask(c.Request.Context(), id, body.Mode, ids, body.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
