package handler

import (
	coreapi "base-admin/modules/core/api"
	"base-admin/modules/core/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) Captcha(c *gin.Context) {
	ctx := h.svc.ResolveCaptchaContext(
		c.Request.Context(),
		c.Query("tenantCode"),
		c.Request.Host,
		c.Query("entry") == "platform",
	)
	res, err := h.svc.GenerateCaptcha(ctx)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) SiteConfig(c *gin.Context) {
	ctx := h.svc.ResolveCaptchaContext(
		c.Request.Context(),
		c.Query("tenantCode"),
		c.Request.Host,
		c.Query("entry") == "platform",
	)
	httpx.OK(c, h.svc.GetSiteConfig(ctx))
}

func (h *Handler) Login(c *gin.Context) {
	var req service.LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.auth.credentials_required"))
		return
	}
	if req.Extra == nil {
		req.Extra = make(map[string]any)
	}
	req.Extra["_host"] = c.Request.Host
	ctx := coreapi.WithLoginEntry(c.Request.Context(), coreapi.LoginEntryTenant)
	pair, err := h.svc.Login(ctx, req, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, pair)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refreshToken" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.auth.refresh_required"))
		return
	}
	pair, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, pair)
}

func (h *Handler) Logout(c *gin.Context) {
	if err := h.svc.Logout(c.Request.Context()); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) Me(c *gin.Context) {
	resp, err := h.svc.GetMe(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateProfile(c *gin.Context) {
	var req struct {
		Nickname string `json:"nickname" binding:"required"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Gender   string `json:"gender"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.auth.profile_invalid"))
		return
	}
	if err := h.svc.UpdateProfile(c.Request.Context(), req.Nickname, req.Email, req.Phone, req.Gender); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req struct {
		OldPassword string `json:"oldPassword" binding:"required"`
		NewPassword string `json:"newPassword" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("core.auth.password_required"))
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), req.OldPassword, req.NewPassword); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
