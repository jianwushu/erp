package httpx

import (
	"errors"
	"net/http"

	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/gin-gonic/gin"
)

// 标准错误码段（对齐 admin-hh 规范）
const (
	CodeOK          = 0
	CodeUnauth      = 1001
	CodeForbidden   = 1003
	CodeBadRequest  = 2001
	CodeNotFound    = 3001
	CodeConflict    = 3002
	CodeBizError    = 3000
	CodeInternalErr = 5000
)

type AppError struct {
	HTTPStatus int
	Code       int
	Msg        string
	Detail     any
}

func (e *AppError) Error() string { return e.Msg }

func BadRequest(msg string) *AppError {
	return &AppError{HTTPStatus: http.StatusBadRequest, Code: CodeBadRequest, Msg: msg}
}

func BizErr(msg string, detail ...any) *AppError {
	var d any
	if len(detail) > 0 {
		d = detail[0]
	}
	return &AppError{HTTPStatus: http.StatusBadRequest, Code: CodeBizError, Msg: msg, Detail: d}
}

func Forbidden(msg string) *AppError {
	return &AppError{HTTPStatus: http.StatusForbidden, Code: CodeForbidden, Msg: msg}
}

func NotFound(msg string) *AppError {
	return &AppError{HTTPStatus: http.StatusNotFound, Code: CodeNotFound, Msg: msg}
}

type Response struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Data   any    `json:"data,omitempty"`
	Detail any    `json:"detail,omitempty"`
}

type PageResult[T any] struct {
	List     []T   `json:"list"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

type PageQuery struct {
	Page     int    `form:"page"`
	PageSize int    `form:"pageSize"`
	Keyword  string `form:"keyword"`
}

func (q *PageQuery) Normalize() (offset, limit int) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}
	if q.PageSize > 200 {
		q.PageSize = 200
	}
	return (q.Page - 1) * q.PageSize, q.PageSize
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Response{Code: CodeOK, Msg: "ok", Data: data})
}

func Fail(c *gin.Context, err error) {
	if err == nil {
		OK(c, nil)
		return
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		c.JSON(appErr.HTTPStatus, Response{Code: appErr.Code, Msg: appErr.Msg, Detail: appErr.Detail})
		return
	}
	switch {
	case errors.Is(err, pgdb.ErrDuplicateKey):
		c.JSON(http.StatusConflict, Response{Code: CodeConflict, Msg: "编码或数据已存在，请勿重复提交"})
	case errors.Is(err, pgdb.ErrNotFound):
		c.JSON(http.StatusNotFound, Response{Code: CodeNotFound, Msg: "记录不存在"})
	case errors.Is(err, tenant.ErrTenantSuspended):
		c.JSON(http.StatusForbidden, Response{Code: CodeForbidden, Msg: "租户已停用或过期"})
	case errors.Is(err, tenant.ErrTenantReadOnly):
		c.JSON(http.StatusServiceUnavailable, Response{Code: CodeBizError, Msg: "租户数据迁移中，暂只允许只读访问"})
	default:
		c.JSON(http.StatusInternalServerError, Response{Code: CodeInternalErr, Msg: err.Error()})
	}
}
