package handler

import (
	"time"

	"base-admin/modules/bill/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// ListCodeRules 查询编码规则列表。
func (h *Handler) ListCodeRules(c *gin.Context) {
	items, err := h.svc.ListCodeRules(c.Request.Context(), c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, items)
}

// UpsertCodeRule 创建或更新指定单据类型的编码规则。
func (h *Handler) UpsertCodeRule(c *gin.Context) {
	bt := c.Param("billType")
	var req service.UpdateCodeRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpsertCodeRule(c.Request.Context(), bt, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// PreviewCodeRule 预览单据编码生成样例。
func (h *Handler) PreviewCodeRule(c *gin.Context) {
	var req struct {
		Prefix  string `json:"prefix"`
		DateFmt string `json:"dateFmt"`
		SeqLen  int16  `json:"seqLen"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	httpx.OK(c, gin.H{
		"sample": service.FormatBillCode(req.Prefix, req.DateFmt, req.SeqLen, 1, time.Now(), nil),
	})
}
