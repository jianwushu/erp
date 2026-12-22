package handler

import (
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

// GetMdmOptions GET /api/v1/mdm/options — MDM 业务页精简只读下拉聚合。
func (h *Handler) GetMdmOptions(c *gin.Context) {
	res, err := h.svc.GetMdmOptions(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
