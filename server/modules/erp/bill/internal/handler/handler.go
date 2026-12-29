package handler

import (
	"base-admin/modules/erp/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"github.com/gin-gonic/gin"
)

// Handler 单据中台 HTTP 处理器。
type Handler struct {
	svc *service.Service
}

// New 创建单据中台 HTTP 处理器实例。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// ListBillTypes 返回全部单据类型字典。
func (h *Handler) ListBillTypes(c *gin.Context) {
	httpx.OK(c, billtype.All())
}
