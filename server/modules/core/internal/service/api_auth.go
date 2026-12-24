package service

import (
	"context"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/auth"
)

var _ coreapi.AuthService = (*Service)(nil)

// LoginWithEntry 供外部模块（如平台专属登录入口）委托执行核心密码校验、验证码校验、登录日志与令牌签发。
func (s *Service) LoginWithEntry(ctx context.Context, in coreapi.LoginInput) (*auth.TokenPair, error) {
	return s.Login(ctx, LoginReq{
		Username:    in.Username,
		Password:    in.Password,
		CaptchaID:   in.CaptchaID,
		CaptchaCode: in.CaptchaCode,
		Extra:       in.Extra,
	}, in.ClientIP, in.UserAgent)
}
