package handler

import (
	"strconv"
	"strings"

	"base-admin/modules/erp/pur/internal/service"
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

// ListOrgOptions GET /api/v1/pur/org-options — 支持 ?include=users,depts,suppliers,items,warehouses,locations,taxRates,currencies,paymentTerms 按需裁剪。
func (h *Handler) ListOrgOptions(c *gin.Context) {
	res, err := h.svc.ListOrgOptions(c.Request.Context(), c.Query("include"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func parseOptionPage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = 10
	} else if size > 100 {
		size = 100
	}
	return page, size
}

// PageSupplierOptions GET /api/v1/pur/options/suppliers — 供应商增量分页只读选项。
func (h *Handler) PageSupplierOptions(c *gin.Context) {
	page, size := parseOptionPage(c)
	list, total, err := h.svc.PageSupplierOptions(c.Request.Context(), c.Query("keyword"), page, size)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{
		"list":     list,
		"total":    total,
		"page":     page,
		"pageSize": size,
		"hasMore":  int64(page*size) < total,
	})
}

// PageItemOptions GET /api/v1/pur/options/items — 物料增量分页只读选项。
func (h *Handler) PageItemOptions(c *gin.Context) {
	page, size := parseOptionPage(c)
	list, total, err := h.svc.PageItemOptions(c.Request.Context(), c.Query("keyword"), page, size)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{
		"list":     list,
		"total":    total,
		"page":     page,
		"pageSize": size,
		"hasMore":  int64(page*size) < total,
	})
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
