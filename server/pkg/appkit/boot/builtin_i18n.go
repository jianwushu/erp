package boot

import "base-admin/pkg/appkit/i18n"

func registerBuiltinI18n(b *i18n.Bundle) {
	b.Add("zh-CN", "appkit", map[string]string{
		"unauthorized":     "请先登录",
		"token_expired":    "登录已过期，请重新登录",
		"forbidden":        "没有访问权限: %s",
		"not_found":        "记录不存在",
		"duplicate":        "数据已存在，请勿重复添加",
		"foreign_conflict": "存在关联数据，无法执行此操作",
		"deadlock":         "并发更新冲突，请重试",
		"internal_error":   "系统内部错误",
		"invalid_id":       "无效的 ID",
		"invalid_params":   "请求参数无效",
		"read_only":        "目标数据源为只读，禁止写操作",
	})
	b.Add("en-US", "appkit", map[string]string{
		"unauthorized":     "Please sign in first",
		"token_expired":    "Session expired, please sign in again",
		"forbidden":        "Permission denied: %s",
		"not_found":        "Record not found",
		"duplicate":        "Duplicate record already exists",
		"foreign_conflict": "Cannot perform operation due to related records",
		"deadlock":         "Concurrent update conflict, please retry",
		"internal_error":   "Internal server error",
		"invalid_id":       "Invalid ID",
		"invalid_params":   "Invalid request parameters",
		"read_only":        "Target data source is read-only",
	})
}
