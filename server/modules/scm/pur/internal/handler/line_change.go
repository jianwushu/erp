package handler

import (
	"strings"

	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"github.com/gin-gonic/gin"
)

// ListLineChanges 下钻查询上游单据行的变更明细（采购订单行 / 采购申请行 / 采购价目表行）。
func (h *Handler) ListLineChanges(c *gin.Context) {
	srcType := strings.TrimSpace(c.Query("srcType"))
	lineID, err := parseOptionalUUID(c.Query("srcLineId"), "srcLineId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if lineID == nil {
		httpx.Fail(c, httpx.BadRequest("srcLineId 不能为空"))
		return
	}
	list, err := h.svc.ListLineChanges(c.Request.Context(), srcType, *lineID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": len(list)})
}

// ListPriceLineChanges 下钻查询采购价目表明细行的调价明细（使用 pur:price_list:list 权限）。
func (h *Handler) ListPriceLineChanges(c *gin.Context) {
	lineID, err := parseOptionalUUID(c.Query("srcLineId"), "srcLineId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if lineID == nil {
		httpx.Fail(c, httpx.BadRequest("srcLineId 不能为空"))
		return
	}
	list, err := h.svc.ListLineChanges(c.Request.Context(), billtype.PurPriceList, *lineID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": len(list)})
}
