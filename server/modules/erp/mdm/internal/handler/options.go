package handler

import (
	"strconv"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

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

// GetMdmOptions GET /api/v1/mdm/options — MDM 业务页精简只读下拉聚合（支持 ?include= 按需裁剪）。
func (h *Handler) GetMdmOptions(c *gin.Context) {
	res, err := h.svc.GetMdmOptions(c.Request.Context(), c.Query("include"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// PageItemOptions GET /api/v1/mdm/options/items — 物料增量分页只读选项。
func (h *Handler) PageItemOptions(c *gin.Context) {
	page, size := parseOptionPage(c)
	list, total, err := h.svc.PageActiveItems(c.Request.Context(), c.Query("keyword"), page, size)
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
