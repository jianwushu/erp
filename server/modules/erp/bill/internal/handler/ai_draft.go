package handler

import (
	"strconv"

	"base-admin/modules/erp/bill/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ListAIDrafts 分页查询 AI 草稿箱。
func (h *Handler) ListAIDrafts(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	rows, total, err := h.svc.ListAIDrafts(
		c.Request.Context(),
		c.Query("status"),
		c.Query("billType"),
		c.Query("keyword"),
		page,
		pageSize,
	)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": rows, "total": total, "page": page, "pageSize": pageSize})
}

// ConfirmAIDraft 人工确认一条 AI 草稿。
func (h *Handler) ConfirmAIDraft(c *gin.Context) {
	var body types.AIDraftActionReq
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.ConfirmAIDraft(c.Request.Context(), c.Param("id"), body.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// VoidAIDraft 人工丢弃/作废一条 AI 草稿。
func (h *Handler) VoidAIDraft(c *gin.Context) {
	var body types.AIDraftActionReq
	_ = c.ShouldBindJSON(&body)
	res, err := h.svc.VoidAIDraft(c.Request.Context(), c.Param("id"), body.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
