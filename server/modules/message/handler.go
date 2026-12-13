package message

import (
	"strconv"
	"strings"

	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type handler struct {
	svc *Service
}

func newHandler(svc *Service) *handler { return &handler{svc: svc} }

func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	id, ok := auth.FromCtx(c.Request.Context())
	if !ok || id.UserID == uuid.Nil {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return uuid.Nil, false
	}
	return id.UserID, true
}

func (h *handler) listInbox(c *gin.Context) {
	uid, ok := currentUserID(c)
	if !ok {
		return
	}
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)

	var isRead *bool
	if raw := strings.TrimSpace(c.Query("isRead")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			isRead = &b
		}
	}

	res, err := h.svc.ListMyInbox(c.Request.Context(), uid, q, c.Query("category"), c.Query("level"), isRead)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) unreadCount(c *gin.Context) {
	uid, ok := currentUserID(c)
	if !ok {
		return
	}
	count, err := h.svc.UnreadCount(c.Request.Context(), uid)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"count": count})
}

func (h *handler) markRead(c *gin.Context) {
	uid, ok := currentUserID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.MarkRead(c.Request.Context(), uid, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) markAllRead(c *gin.Context) {
	uid, ok := currentUserID(c)
	if !ok {
		return
	}
	if err := h.svc.MarkAllRead(c.Request.Context(), uid); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) deleteInbox(c *gin.Context) {
	uid, ok := currentUserID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.DeleteInbox(c.Request.Context(), uid, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) listChannels(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := h.svc.ListChannels(c.Request.Context(), q, c.Query("keyword"), c.Query("channelType"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) createChannel(c *gin.Context) {
	var req ChannelConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("message.invalid_request"))
		return
	}
	req.BaseModel = pgdb.BaseModel{}
	if err := h.svc.CreateChannel(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (h *handler) updateChannel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	var req ChannelConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("message.invalid_request"))
		return
	}
	if err := h.svc.UpdateChannel(c.Request.Context(), id, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) deleteChannel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.DeleteChannel(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) testChannel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.TestChannel(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
