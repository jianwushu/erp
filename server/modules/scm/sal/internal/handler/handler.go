package handler

import (
	"strconv"
	"strings"

	salapi "base-admin/modules/scm/sal/api"
	"base-admin/modules/scm/sal/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler sal 销售管理 HTTP 处理器。
type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func parsePage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return service.NormalizePage(page, size)
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效的 ID"))
		return uuid.Nil, false
	}
	return id, true
}

func parseOptionalUUID(raw string) *uuid.UUID {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil
	}
	return &id
}

func okPage(c *gin.Context, list any, total int64, page, size int) {
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": size})
}

func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误: "+err.Error()))
		return false
	}
	return true
}

// ListOrgOptions GET /api/v1/sal/org-options — 部门与人员下拉。
func (h *Handler) ListOrgOptions(c *gin.Context) {
	res, err := h.svc.ListOrgOptions(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// LookupPrice POST /api/v1/sal/price-lookup — 4 级销售取价与底价查询。
func (h *Handler) LookupPrice(c *gin.Context) {
	var req salapi.PriceLookupReq
	if !bindJSON(c, &req) {
		return
	}
	resp, err := h.svc.LookupPrice(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// HistoryPrices GET /api/v1/sal/history-prices — 客户历史售价弹窗查询。
func (h *Handler) HistoryPrices(c *gin.Context) {
	custID := parseOptionalUUID(c.Query("customerId"))
	itemID := parseOptionalUUID(c.Query("itemId"))
	if custID == nil || itemID == nil {
		httpx.Fail(c, httpx.BadRequest("customerId 和 itemId 必填"))
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	list, err := h.svc.CustomerHistoryPrices(c.Request.Context(), *custID, *itemID, limit)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}
