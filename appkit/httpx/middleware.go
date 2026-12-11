package httpx

import (
	"net/http"
	"strings"
	"time"

	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/authz"
	"github.com/erp-base/appkit/log"
	"github.com/erp-base/appkit/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	HeaderTraceID    = "X-Trace-Id"
	HeaderNewToken   = "X-New-Token"
	HeaderTenantCode = "X-Tenant-Code"
)

// CORS 通用跨域中间件。
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Tenant-Code,X-Trace-Id")
		c.Header("Access-Control-Expose-Headers", "X-New-Token,X-Trace-Id")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// TraceAndLog 注入 TraceID 与带上下文的 Logger。
func TraceAndLog(baseLog *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		traceID := c.GetHeader(HeaderTraceID)
		if traceID == "" {
			traceID = uuid.NewString()
		}
		c.Header(HeaderTraceID, traceID)
		reqLog := baseLog.With(
			zap.String("trace_id", traceID),
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
		)
		c.Request = c.Request.WithContext(log.WithLogger(c.Request.Context(), reqLog))
		start := time.Now()
		c.Next()
		reqLog.Info("http request",
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
		)
	}
}

// AuthAndTenant 联合中间件：
// 1. 校验 JWT，必要时通过 X-New-Token 无感续期
// 2. 强绑定 JWT 中的 tid 解析租户上下文（绝不信任前端 Header 越权）
// 3. 按需加载用户 RBAC 权限与数据范围
func AuthAndTenant(jwtMgr *auth.JWTManager, metaResolver tenant.MetaResolver, scopeLoader authz.ScopeLoader) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(strings.ToLower(raw), "bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, Response{Code: CodeUnauth, Msg: "未登录或 Token 缺失"})
			return
		}
		tokenStr := strings.TrimSpace(raw[7:])
		id, refreshed, err := jwtMgr.Parse(tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, Response{Code: CodeUnauth, Msg: "登录已过期，请重新登录"})
			return
		}
		if refreshed != "" {
			c.Header(HeaderNewToken, refreshed)
		}

		ctx := auth.WithIdentity(c.Request.Context(), id)
		reqLog := log.FromCtx(ctx).With(zap.String("uid", id.UserID.String()), zap.String("uname", id.Username))

		if !id.IsPlatform && metaResolver != nil && id.TenantID != uuid.Nil {
			tInfo, err := metaResolver.ResolveByID(ctx, id.TenantID)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusForbidden, Response{Code: CodeForbidden, Msg: "无效租户上下文"})
				return
			}
			if tInfo.Status == "suspended" || tInfo.Status == "expired" {
				c.AbortWithStatusJSON(http.StatusForbidden, Response{Code: CodeForbidden, Msg: "租户已停用或过期"})
				return
			}
			ctx = tenant.WithTenant(ctx, tInfo)
			reqLog = reqLog.With(zap.String("tenant_id", tInfo.TenantID.String()), zap.String("tenant_code", tInfo.TenantCode))

			if scopeLoader != nil {
				sc, err := scopeLoader.LoadUserScope(ctx, id.UserID)
				if err != nil {
					c.AbortWithStatusJSON(http.StatusUnauthorized, Response{Code: CodeUnauth, Msg: "账号已停用或无有效权限，请重新登录"})
					return
				}
				if sc != nil {
					ctx = authz.WithScope(ctx, sc)
				}
			}
		}

		ctx = log.WithLogger(ctx, reqLog)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// RequirePerm 按钮/接口权限校验中间件（支持 OptionDep 自动派生）。
func RequirePerm(reg *authz.Registry, perm string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := auth.FromContext(c.Request.Context())
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, Response{Code: CodeUnauth, Msg: "未认证"})
			return
		}
		if id.IsTenantAdmin || id.IsPlatform {
			c.Next()
			return
		}
		sc, ok := authz.FromContext(c.Request.Context())
		if !ok || !reg.Allows(sc, perm) {
			c.AbortWithStatusJSON(http.StatusForbidden, Response{Code: CodeForbidden, Msg: "无操作权限: " + perm})
			return
		}
		c.Next()
	}
}

// RequireAnyPerm 满足任一权限点即可放行（常用于公用下拉与跨角色接口）。
func RequireAnyPerm(reg *authz.Registry, perms ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := auth.FromContext(c.Request.Context())
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, Response{Code: CodeUnauth, Msg: "未认证"})
			return
		}
		if id.IsTenantAdmin || id.IsPlatform {
			c.Next()
			return
		}
		sc, ok := authz.FromContext(c.Request.Context())
		if ok {
			for _, p := range perms {
				if reg.Allows(sc, p) {
					c.Next()
					return
				}
			}
		}
		c.AbortWithStatusJSON(http.StatusForbidden, Response{Code: CodeForbidden, Msg: "无权访问该接口"})
	}
}
