package handler

import (
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// GetInvOptions GET /api/v1/inv/options — 库存业务下拉精简聚合选项。
func (h *Handler) GetInvOptions(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetInvOptions(c.Request.Context(), whID, c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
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
