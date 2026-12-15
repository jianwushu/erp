package handler

import (
	"strconv"
	"strings"
	"time"

	"base-admin/modules/scm/inv/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler inv 库存管理 HTTP 薄层：参数绑定 + 调用 service + 响应。
type Handler struct {
	svc *service.Service
}

// New 创建 inv Handler 实例。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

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

func parseOptionalDate(raw, field string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t, nil
		}
	}
	return nil, httpx.BadRequest(field + " 日期格式无效")
}

func parsePathUUID(c *gin.Context, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(c.Param(param)))
	if err != nil {
		return uuid.Nil, httpx.BadRequest(param + " 格式无效")
	}
	return id, nil
}

func parsePageParams(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return service.NormalizePage(page, pageSize)
}

func writePaged(c *gin.Context, list any, total int64, page, pageSize int) {
	p, ps := service.NormalizePage(page, pageSize)
	httpx.OK(c, gin.H{"list": list, "total": total, "page": p, "pageSize": ps})
}
