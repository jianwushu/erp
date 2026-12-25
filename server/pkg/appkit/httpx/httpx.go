package httpx

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/i18n"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 标准业务错误码分段（docs/04 §7）。
const (
	CodeOK           = 0
	CodeBadRequest   = 40000
	CodeUnauthorized = 40100
	CodeForbidden    = 40300
	CodeNotFound     = 40400
	CodeConflict     = 40900
	CodeInternal     = 50000
)

// AppError 带 HTTP 状态码、业务码与可选 i18n Key 的结构化错误。
type AppError struct {
	HTTPStatus int
	Code       int
	Msg        string
	MsgKey     string
	Args       []any
	Err        error
}

func (e *AppError) Error() string {
	text := e.Msg
	if text == "" {
		text = e.MsgKey
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", text, e.Err)
	}
	return text
}

func (e *AppError) Unwrap() error { return e.Err }

func BadRequest(msg string) *AppError { return &AppError{HTTPStatus: http.StatusBadRequest, Code: CodeBadRequest, Msg: msg} }
func Forbidden(msg string) *AppError  { return &AppError{HTTPStatus: http.StatusForbidden, Code: CodeForbidden, Msg: msg} }
func NotFound(msg string) *AppError   { return &AppError{HTTPStatus: http.StatusNotFound, Code: CodeNotFound, Msg: msg} }
func Conflict(msg string) *AppError   { return &AppError{HTTPStatus: http.StatusConflict, Code: CodeConflict, Msg: msg} }
func Internal(msg string, err error) *AppError {
	return &AppError{HTTPStatus: http.StatusInternalServerError, Code: CodeInternal, Msg: msg, Err: err}
}

func BadRequestKey(key string, args ...any) *AppError {
	return &AppError{HTTPStatus: http.StatusBadRequest, Code: CodeBadRequest, MsgKey: key, Args: args}
}
func UnauthorizedKey(key string, args ...any) *AppError {
	return &AppError{HTTPStatus: http.StatusUnauthorized, Code: CodeUnauthorized, MsgKey: key, Args: args}
}
func ForbiddenKey(key string, args ...any) *AppError {
	return &AppError{HTTPStatus: http.StatusForbidden, Code: CodeForbidden, MsgKey: key, Args: args}
}
func NotFoundKey(key string, args ...any) *AppError {
	return &AppError{HTTPStatus: http.StatusNotFound, Code: CodeNotFound, MsgKey: key, Args: args}
}
func ConflictKey(key string, args ...any) *AppError {
	return &AppError{HTTPStatus: http.StatusConflict, Code: CodeConflict, MsgKey: key, Args: args}
}
func InternalKey(key string, err error, args ...any) *AppError {
	return &AppError{HTTPStatus: http.StatusInternalServerError, Code: CodeInternal, MsgKey: key, Args: args, Err: err}
}

type Response struct {
	Code    int    `json:"code"`
	Msg     string `json:"msg"`
	Data    any    `json:"data,omitempty"`
	TraceID string `json:"traceId,omitempty"`
}

const traceHeader = "X-Trace-Id"
const traceCtxKey = "_trace_id"

func TraceID(c *gin.Context) string {
	if v, ok := c.Get(traceCtxKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Response{
		Code:    CodeOK,
		Msg:     "ok",
		Data:    data,
		TraceID: TraceID(c),
	})
}

func Fail(c *gin.Context, err error) {
	if err == nil {
		OK(c, nil)
		return
	}
	err = pgdb.TranslateError(err)

	ctx := c.Request.Context()
	var ae *AppError
	switch {
	case errors.As(err, &ae):
		msg := ae.Msg
		if ae.MsgKey != "" {
			msg = i18n.T(ctx, ae.MsgKey, ae.Args...)
		}
		c.JSON(ae.HTTPStatus, Response{Code: ae.Code, Msg: msg, TraceID: TraceID(c)})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, Response{Code: CodeNotFound, Msg: i18n.T(ctx, "appkit.not_found"), TraceID: TraceID(c)})
	case errors.Is(err, pgdb.ErrDuplicate):
		c.JSON(http.StatusConflict, Response{Code: CodeConflict, Msg: i18n.T(ctx, "appkit.duplicate"), TraceID: TraceID(c)})
	case errors.Is(err, pgdb.ErrForeign):
		c.JSON(http.StatusConflict, Response{Code: CodeConflict, Msg: i18n.T(ctx, "appkit.foreign_conflict"), TraceID: TraceID(c)})
	case errors.Is(err, pgdb.ErrDeadlock):
		c.JSON(http.StatusConflict, Response{Code: CodeConflict, Msg: i18n.T(ctx, "appkit.deadlock"), TraceID: TraceID(c)})
	case errors.Is(err, pgdb.ErrNotNull), errors.Is(err, pgdb.ErrInvalid):
		c.JSON(http.StatusBadRequest, Response{Code: CodeBadRequest, Msg: i18n.T(ctx, "appkit.invalid_params"), TraceID: TraceID(c)})
	case errors.Is(err, pgdb.ErrReadOnly):
		c.JSON(http.StatusForbidden, Response{Code: CodeForbidden, Msg: i18n.T(ctx, "appkit.read_only"), TraceID: TraceID(c)})
	default:
		log.FromCtx(ctx).Error("unhandled error", zap.Error(err))
		c.JSON(http.StatusInternalServerError, Response{Code: CodeInternal, Msg: i18n.T(ctx, "appkit.internal_error"), TraceID: TraceID(c)})
	}
}

// PageQuery 通用分页查询参数（上限 500）。
type PageQuery struct {
	Page     int `form:"page" json:"page,omitempty" desc:"页码（从 1 开始）"`
	PageSize int `form:"pageSize" json:"pageSize,omitempty" desc:"每页条数（默认 20，最大 500）"`
}

func (q *PageQuery) Normalize() (offset, limit int) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}
	if q.PageSize > 500 {
		q.PageSize = 500
	}
	return (q.Page - 1) * q.PageSize, q.PageSize
}

// PageResult 通用分页返回结构。
type PageResult[T any] struct {
	List  []T   `json:"list"`
	Total int64 `json:"total"`
}

// CORS 跨域中间件：allowedOrigins 为空时仅同源（不输出 ACAO）；含 "*" 时放行任意来源；否则按白名单回显 Origin。
func CORS(allowedOrigins []string) gin.HandlerFunc {
	allowAll := false
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, raw := range allowedOrigins {
		o := strings.TrimSpace(raw)
		if o == "" {
			continue
		}
		if o == "*" {
			allowAll = true
			continue
		}
		allowed[o] = true
	}
	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		c.Header("Vary", "Origin")
		if origin != "" && (allowAll || allowed[origin]) {
			if allowAll {
				c.Header("Access-Control-Allow-Origin", "*")
			} else {
				c.Header("Access-Control-Allow-Origin", origin)
			}
			c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Trace-Id,X-Tenant")
			c.Header("Access-Control-Expose-Headers", "X-Trace-Id")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// Metrics 轻量指标统计，供 /metrics 导出 Prometheus 文本格式。
type Metrics struct {
	RequestsTotal atomic.Int64
	ErrorsTotal   atomic.Int64
	DurationMsSum atomic.Int64
}

func (m *Metrics) Render(dbStats map[string]sql.DBStats) string {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	var b strings.Builder
	fmt.Fprintf(&b, "# TYPE base_admin_http_requests_total counter\nbase_admin_http_requests_total %d\n", m.RequestsTotal.Load())
	fmt.Fprintf(&b, "# TYPE base_admin_http_errors_total counter\nbase_admin_http_errors_total %d\n", m.ErrorsTotal.Load())
	fmt.Fprintf(&b, "# TYPE base_admin_http_duration_ms_sum counter\nbase_admin_http_duration_ms_sum %d\n", m.DurationMsSum.Load())
	fmt.Fprintf(&b, "# TYPE base_admin_go_goroutines gauge\nbase_admin_go_goroutines %d\n", runtime.NumGoroutine())
	fmt.Fprintf(&b, "# TYPE base_admin_go_mem_alloc_bytes gauge\nbase_admin_go_mem_alloc_bytes %d\n", ms.Alloc)
	if len(dbStats) > 0 {
		names := make([]string, 0, len(dbStats))
		for n := range dbStats {
			names = append(names, n)
		}
		sort.Strings(names)
		b.WriteString("# TYPE base_admin_db_connections_open gauge\n")
		for _, n := range names {
			fmt.Fprintf(&b, "base_admin_db_connections_open{source=%q} %d\n", n, dbStats[n].OpenConnections)
		}
		b.WriteString("# TYPE base_admin_db_connections_in_use gauge\n")
		for _, n := range names {
			fmt.Fprintf(&b, "base_admin_db_connections_in_use{source=%q} %d\n", n, dbStats[n].InUse)
		}
		b.WriteString("# TYPE base_admin_db_connections_idle gauge\n")
		for _, n := range names {
			fmt.Fprintf(&b, "base_admin_db_connections_idle{source=%q} %d\n", n, dbStats[n].Idle)
		}
	}
	return b.String()
}

// BodyLimit 限制单个 HTTP 请求体大小，防止超大请求占用内存。
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if maxBytes > 0 && c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

// TraceAndLog 注入 TraceID、Logger、Database、I18n 到请求上下文并记录访问日志。
func TraceAndLog(logger *zap.Logger, db *pgdb.Database, bundle *i18n.Bundle, metrics *Metrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		tid := strings.TrimSpace(c.GetHeader(traceHeader))
		if tid == "" {
			tid = uuid.NewString()
		}
		c.Set(traceCtxKey, tid)
		c.Header(traceHeader, tid)

		ctx := c.Request.Context()
		ctx = log.IntoCtx(ctx, logger.With(zap.String("traceId", tid)))
		if db != nil {
			ctx = db.IntoCtx(ctx)
		}
		if bundle != nil {
			locale := bundle.Negotiate(c.GetHeader("Accept-Language"))
			ctx = i18n.IntoCtx(ctx, bundle, locale)
		}
		c.Request = c.Request.WithContext(ctx)

		c.Next()

		cost := time.Since(start)
		status := c.Writer.Status()
		if metrics != nil {
			metrics.RequestsTotal.Add(1)
			metrics.DurationMsSum.Add(cost.Milliseconds())
			if status >= 500 {
				metrics.ErrorsTotal.Add(1)
			}
		}
		log.FromCtx(c.Request.Context()).Info("http",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", status),
			zap.Int64("costMs", cost.Milliseconds()),
			zap.String("ip", c.ClientIP()),
		)
	}
}

// 操作日志类型常量。
const (
	OpOther  = "other"
	OpCreate = "create"
	OpUpdate = "update"
	OpDelete = "delete"
	OpExport = "export"
	OpForce  = "force"
)

// OperLogRecord 操作日志条目。
type OperLogRecord struct {
	Title     string
	OpType    string
	Method    string
	Path      string
	IP        string
	UserID    *uuid.UUID
	Username  string
	ReqBody   string
	Status    int16 // 1 成功 0 失败
	ErrMsg    string
	CostMs    int64
	CreatedAt time.Time
}

// OperLogSink 由 core 模块注册，负责异步批量落库。
type OperLogSink interface {
	Record(ctx context.Context, rec OperLogRecord)
}

const maxOperLogBodyBytes = 64 * 1024

// OperLogMiddleware 记录带敏感字段脱敏的操作日志。
func OperLogMiddleware(sink func() OperLogSink, title, opType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		var bodySnippet string
		if c.Request.Body != nil {
			origBody := c.Request.Body
			raw, _ := io.ReadAll(io.LimitReader(origBody, maxOperLogBodyBytes+1))
			if len(raw) > maxOperLogBodyBytes {
				c.Request.Body = struct {
					io.Reader
					io.Closer
				}{
					Reader: io.MultiReader(bytes.NewReader(raw), origBody),
					Closer: origBody,
				}
				bodySnippet = "[TRUNCATED: body exceeds 64KB]"
			} else {
				_ = origBody.Close()
				c.Request.Body = io.NopCloser(bytes.NewBuffer(raw))
				bodySnippet = sanitizeBody(string(raw))
			}
		}

		c.Next()

		s := sink()
		if s == nil {
			return
		}
		var uid *uuid.UUID
		var uname string
		if id, ok := auth.FromCtx(c.Request.Context()); ok {
			u := id.UserID
			uid = &u
			uname = id.Username
		}
		status := int16(1)
		errMsg := ""
		if c.Writer.Status() >= 400 {
			status = 0
			if len(c.Errors) > 0 {
				errMsg = c.Errors.String()
			} else {
				errMsg = fmt.Sprintf("HTTP %d", c.Writer.Status())
			}
		}
		s.Record(c.Request.Context(), OperLogRecord{
			Title:     title,
			OpType:    opType,
			Method:    c.Request.Method,
			Path:      c.Request.URL.Path,
			IP:        c.ClientIP(),
			UserID:    uid,
			Username:  uname,
			ReqBody:   bodySnippet,
			Status:    status,
			ErrMsg:    errMsg,
			CostMs:    time.Since(start).Milliseconds(),
			CreatedAt: start,
		})
	}
}

var sensitiveFieldSubstrings = []string{
	"password", "passwd", "secret", "token", "apikey", "api_key", "privatekey", "private_key", "authorization", "captcha",
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, s := range sensitiveFieldSubstrings {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

func redactJSONValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			if isSensitiveKey(k) {
				out[k] = "***"
			} else {
				out[k] = redactJSONValue(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = redactJSONValue(item)
		}
		return out
	default:
		return v
	}
}

// truncateUTF8 按字节上限截断字符串，并确保不切断 UTF-8 多字节字符。
func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// SanitizeBody 对请求体做敏感字段脱敏并安全截断，供操作日志等场景复用。
func SanitizeBody(raw string) string {
	return sanitizeBody(raw)
}

func sanitizeBody(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			redacted := redactJSONValue(parsed)
			if encoded, err := json.Marshal(redacted); err == nil {
				res := string(encoded)
				if len(res) > 2000 {
					return truncateUTF8(res, 2000) + "...(truncated)"
				}
				return res
			}
		}
	}
	lower := strings.ToLower(raw)
	for _, secretKey := range sensitiveFieldSubstrings {
		if strings.Contains(lower, secretKey) {
			return "[REDACTED: contains sensitive field]"
		}
	}
	if len(raw) > 2000 {
		return truncateUTF8(raw, 2000) + "...(truncated)"
	}
	return raw
}
