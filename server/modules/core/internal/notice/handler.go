package notice

import (
	"strconv"

	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type handler struct {
	svc *Service
}

func newHandler(svc *Service) *handler { return &handler{svc: svc} }

func (h *handler) list(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	var status *int16
	if s := c.Query("status"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			v := int16(n)
			status = &v
		}
	}
	res, err := h.svc.List(c.Request.Context(), q, c.Query("keyword"), c.Query("type"), status)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) latest(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	list, err := h.svc.Latest(c.Request.Context(), limit)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *handler) create(c *gin.Context) {
	var req NoticeItem
	if err := c.ShouldBindJSON(&req); err != nil || req.Title == "" {
		httpx.Fail(c, httpx.BadRequestKey("notice.title_required"))
		return
	}
	req.BaseModel = pgdb.BaseModel{}
	if err := h.svc.Create(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (h *handler) update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	var req NoticeItem
	if err := c.ShouldBindJSON(&req); err != nil || req.Title == "" {
		httpx.Fail(c, httpx.BadRequestKey("notice.title_required"))
		return
	}
	if err := h.svc.Update(c.Request.Context(), id, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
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
