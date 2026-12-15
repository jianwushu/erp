package handler

import (
	"strconv"
	"strings"

	"base-admin/modules/scm/pur/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler pur 采购管理 HTTP 薄层：参数绑定 + 调用 service + 响应。
type Handler struct {
	svc *service.Service
}

// New 创建 pur Handler。
func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListOrgOptions(c *gin.Context) {
	res, err := h.svc.ListOrgOptions(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
func parsePathUUID(c *gin.Context, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(c.Param(param)))
	if err != nil {
		return uuid.Nil, httpx.BadRequest(param + " 格式无效")
	}
	return id, nil
}

func parseOptionalUUID(raw, field string) (*uuid.UUID, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, httpx.BadRequest(field + " 格式无效")
	}
	return &id, nil
}

func parsePageParams(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return service.NormalizePage(page, pageSize)
}
