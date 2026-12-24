package api

import (
	"context"

	"base-admin/pkg/appkit/auth"
)

// LoginEntry 标识登录请求的入口类型，仅由后端各登录 Handler 注入 context，防止客户端伪造。
type LoginEntry string

const (
	LoginEntryTenant   LoginEntry = "tenant"
	LoginEntryPlatform LoginEntry = "platform"
)

type loginEntryCtxKey struct{}

// WithLoginEntry 在上下文中标记当前登录请求的服务端入口类型。
func WithLoginEntry(ctx context.Context, entry LoginEntry) context.Context {
	return context.WithValue(ctx, loginEntryCtxKey{}, entry)
}

// LoginEntryFromCtx 读取当前登录请求的服务端入口类型。
func LoginEntryFromCtx(ctx context.Context) (LoginEntry, bool) {
	if ctx == nil {
		return "", false
	}
	v, ok := ctx.Value(loginEntryCtxKey{}).(LoginEntry)
	return v, ok && v != ""
}

// LoginInput 供其他模块（如 tenant 平台专属登录入口）复用 core 登录鉴权流程的输入参数。
type LoginInput struct {
	Username    string
	Password    string
	CaptchaID   string
	CaptchaCode string
	ClientIP    string
	UserAgent   string
	Extra       map[string]any
}

// AuthService core 模块对外暴露的认证委托契约。
type AuthService interface {
	LoginWithEntry(ctx context.Context, in LoginInput) (*auth.TokenPair, error)
}
