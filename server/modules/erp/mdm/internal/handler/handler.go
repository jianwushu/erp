package handler

import (
	"strings"

	"base-admin/modules/erp/mdm/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

func parseUUIDParam(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(c.Param(name)))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest(name+" 格式无效"))
		return uuid.Nil, false
	}
	return id, true
}
