package mcp

import (
	"net/http"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type handler struct {
	svc *Service
}

func newHandler(svc *Service) *handler { return &handler{svc: svc} }

// handleMCPMethodNotAllowed 处理 GET /mcp：本服务不提供独立 SSE 推送流，
// 按 MCP Streamable HTTP 规范返回 405（而非 Gin 默认的 404）。
func (h *handler) handleMCPMethodNotAllowed(c *gin.Context) {
	c.Header("Allow", "POST, DELETE")
	c.JSON(http.StatusMethodNotAllowed, rpcResponse{
		JSONRPC: "2.0",
		Error:   &rpcError{Code: -32600, Message: "Method not allowed: use POST /mcp"},
	})
}

// handleMCPDelete 处理 DELETE /mcp：无状态实现，直接确认会话终止。
func (h *handler) handleMCPDelete(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

// handleMCP 处理外部 Agent 的 Streamable HTTP MCP 请求（POST /mcp）。
func (h *handler) handleMCP(c *gin.Context) {
	rawAuth := c.GetHeader("Authorization")
	if !strings.HasPrefix(rawAuth, "Bearer ") {
		c.JSON(http.StatusUnauthorized, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32001, Message: "Missing Bearer token"},
		})
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(rawAuth, "Bearer "))
	ctx, err := h.svc.AuthenticateBearer(c.Request.Context(), token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32001, Message: publicErrorMessage(c.Request.Context(), err)},
		})
		return
	}

	// 限制 MCP 请求体大小，避免超大 JSON 占用内存。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var req rpcRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "Parse error"},
		})
		return
	}

	resp := h.svc.HandleRPC(ctx, req)
	if resp == nil {
		c.Status(http.StatusAccepted)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *handler) listRegisteredTools(c *gin.Context) {
	includeAll := c.Query("scope") == "all"
	httpx.OK(c, h.svc.ListSelectableTools(c.Request.Context(), includeAll))
}

func (h *handler) listMyTokens(c *gin.Context) {
	list, err := h.svc.ListMyTokens(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *handler) createMyToken(c *gin.Context) {
	var req CreateTokenReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("mcp.name_required"))
		return
	}
	resp, err := h.svc.CreateToken(c.Request.Context(), req, false)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *handler) updateMyToken(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	var req UpdateTokenReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("mcp.name_required"))
		return
	}
	if err := h.svc.UpdateToken(c.Request.Context(), id, req, false); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) revokeMyToken(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.RevokeToken(c.Request.Context(), id, false); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) listAllTokens(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := h.svc.ListAllTokens(c.Request.Context(), q, c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) createManagedToken(c *gin.Context) {
	var req CreateTokenReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("mcp.name_required"))
		return
	}
	resp, err := h.svc.CreateToken(c.Request.Context(), req, true)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *handler) updateManagedToken(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	var req UpdateTokenReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("mcp.name_required"))
		return
	}
	if err := h.svc.UpdateToken(c.Request.Context(), id, req, true); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) updateTokenStatus(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	var req struct {
		Status int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.SetTokenStatus(c.Request.Context(), id, req.Status); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *handler) revokeManagedToken(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	if err := h.svc.RevokeToken(c.Request.Context(), id, true); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
