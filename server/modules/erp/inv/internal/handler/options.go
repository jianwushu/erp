package handler

import (
	"strconv"
	"strings"

	invapi "base-admin/modules/erp/inv/api"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// GetInvOptions GET /api/v1/inv/options — 库存业务下拉精简聚合选项（支持 ?include=warehouses,locations,items,categories,users,depts 按需裁剪）。
func (h *Handler) GetInvOptions(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetInvOptions(c.Request.Context(), whID, c.Query("keyword"), c.Query("include"))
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

// PageItemOptions GET /api/v1/inv/options/items — 物料增量分页只读选项。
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

// GetBatchOptions GET /api/v1/inv/options/batches — 供业务单据选批（登录态 + L4 仓权过滤）。
func (h *Handler) GetBatchOptions(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil || itemID == nil {
		httpx.Fail(c, httpx.BadRequest("itemId 不能为空"))
		return
	}
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.ListBatchOptions(c.Request.Context(), *itemID, whID, c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// GetSerialOptions GET /api/v1/inv/options/serials — 供业务单据选序列号（登录态 + L4 仓权过滤）。
func (h *Handler) GetSerialOptions(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil || itemID == nil {
		httpx.Fail(c, httpx.BadRequest("itemId 不能为空"))
		return
	}
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.ListSerialOptions(c.Request.Context(), *itemID, whID, c.Query("status"), c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// GetStockPickOptions GET /api/v1/inv/options/stock-pick — 供库内出入库/调拨/领用申请弹窗查询库存分布与批量选料（仅数量，无成本敏感字段）。
func (h *Handler) GetStockPickOptions(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	onlyNonZero := strings.EqualFold(strings.TrimSpace(c.Query("onlyNonZero")), "true") || strings.TrimSpace(c.Query("onlyNonZero")) == "1"
	ignoreWhScope := strings.EqualFold(strings.TrimSpace(c.Query("ignoreWhScope")), "true") || strings.TrimSpace(c.Query("ignoreWhScope")) == "1"
	rows, total, err := h.svc.QueryStockPick(c.Request.Context(), invapi.StockPickFilter{
		Keyword:              strings.TrimSpace(c.Query("keyword")),
		WarehouseID:          whID,
		ItemID:               itemID,
		OnlyNonZero:          onlyNonZero,
		IgnoreWarehouseScope: ignoreWhScope,
		Page:                 page,
		PageSize:             pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, rows, total, page, pageSize)
}
