package scheduler

import (
	"errors"
	"io"
	"strconv"

	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type handler struct {
	svc *Service
}

func newHandler(svc *Service) *handler { return &handler{svc: svc} }

func (h *handler) listJobs(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	var status *int16
	if s := c.Query("status"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			v := int16(n)
			status = &v
		}
	}
	res, err := h.svc.ListJobs(c.Request.Context(), q, c.Query("keyword"), status)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) listJobTypes(c *gin.Context) {
	res, err := h.svc.ListJobTypes(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) syncJobs(c *gin.Context) {
	created, err := h.svc.SyncJobs(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"created": created})
}

func (h *handler) createJob(c *gin.Context) {
	var req CreateJobReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("scheduler.invalid_request"))
		return
	}
	if err := h.svc.CreateJob(c.Request.Context(), req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) updateJob(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	var req UpdateJobReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("scheduler.invalid_request"))
		return
	}
	if err := h.svc.UpdateJob(c.Request.Context(), id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) deleteJob(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.DeleteJob(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) runJob(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	var req RunJobReq
	if c.Request.Body != nil {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			httpx.Fail(c, httpx.BadRequestKey("scheduler.invalid_request"))
			return
		}
	}
	var triggeredBy *uuid.UUID
	if identity, ok := auth.FromCtx(c.Request.Context()); ok {
		uid := identity.UserID
		triggeredBy = &uid
	}
	if err := h.svc.TriggerJob(c.Request.Context(), id, req.Params, triggeredBy); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"triggered": true})
}

func (h *handler) listLogs(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := h.svc.ListLogs(c.Request.Context(), q, c.Query("jobKey"), c.Query("status"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
