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
