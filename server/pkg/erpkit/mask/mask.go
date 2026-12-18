package mask

import (
	"context"
	"reflect"

	"base-admin/pkg/appkit/authz"
)

// 字段级权限码（对齐 docs/10-核心机制/14-权限与数据安全.md §3.1）。
const (
	PermPurPrice       = "erp:field:pur_price"
	// PermPurEstPrice 采购申请预估金额（需求预算，区别于采购价目表/订单成交价）。
	PermPurEstPrice    = "erp:field:pur_est_price"
	PermSalPrice       = "erp:field:sal_price"
	PermInvCost        = "erp:field:inv_cost"
	PermMargin         = "erp:field:margin"
	PermPartnerContact = "erp:field:partner_contact"
)

// AllFieldPerms 返回全部字段权限码。
var AllFieldPerms = []string{
	PermPurPrice,
	PermPurEstPrice,
	PermSalPrice,
	PermInvCost,
	PermMargin,
	PermPartnerContact,
}

// 数据敏感分级（对齐 docs/10-核心机制/14-权限与数据安全.md §4）。
const (
	S0 = "S0" // 公开业务数据
	S1 = "S1" // 运营汇总数据（MCP 默认上限）
	S2 = "S2" // 商业机密（价格/成本/毛利/信用额度）
	S3 = "S3" // 极高敏感/个人隐私（永久禁止通过 MCP 返回）
)

type mcpCtxKey struct{}

type mcpPolicy struct {
	maxSens string
}

// WithMCP 标记当前上下文来自 MCP 调用，并设置最高允许返回的敏感级别（服务端强制封顶 S2，绝不允许 S3）。
func WithMCP(ctx context.Context, maxSens string) context.Context {
	if sensRank(maxSens) > sensRank(S2) {
		maxSens = S2
	}
	if maxSens == "" {
		maxSens = S1
	}
	return context.WithValue(ctx, mcpCtxKey{}, mcpPolicy{maxSens: maxSens})
}

// IsMCP 判断当前上下文是否来自 MCP 调用。
func IsMCP(ctx context.Context) bool {
	_, ok := ctx.Value(mcpCtxKey{}).(mcpPolicy)
	return ok
}

// MaxSensitivity 返回当前 MCP 上下文的最高敏感级别（非 MCP 默认返回 S3）。
func MaxSensitivity(ctx context.Context) string {
	if p, ok := ctx.Value(mcpCtxKey{}).(mcpPolicy); ok {
		return p.maxSens
	}
	return S3
}

// AllowedFieldPerms 返回当前用户在上下文中拥有的字段权限集合（供 MeExtender 下发前端）。
func AllowedFieldPerms(ctx context.Context) []string {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return []string{}
	}
	out := make([]string, 0, len(AllFieldPerms))
	for _, p := range AllFieldPerms {
		if sc.HasPerm(p) {
			out = append(out, p)
		}
	}
	return out
}

// HasFieldPerm 判断当前上下文是否有权查看指定字段权限与敏感级别的数据（用于聚合指标等非 struct 标签场景）。
func HasFieldPerm(ctx context.Context, permCode, sensLevel string) bool {
	if permCode != "" {
		sc, ok := authz.FromCtx(ctx)
		if !ok || sc == nil || !sc.HasPerm(permCode) {
			return false
		}
	}
	if IsMCP(ctx) && sensLevel != "" {
		r := sensRank(sensLevel)
		if r >= sensRank(S3) || r > sensRank(MaxSensitivity(ctx)) {
			return false
		}
	}
	return true
}

// Apply 对响应 DTO（必须传指针，或包含指针/切片/Map 的结构）执行字段权限与 MCP 敏感分级脱敏。
// 支持结构体标签：
//   - mask:"erp:field:pur_price"  字段权限码
//   - sens:"S0|S1|S2|S3"          敏感分级
func Apply(ctx context.Context, target any) {
	if target == nil {
		return
	}
	sc, _ := authz.FromCtx(ctx)
	hasPerm := func(code string) bool {
		return sc != nil && sc.HasPerm(code)
	}
	ApplyWithChecker(target, hasPerm, IsMCP(ctx), MaxSensitivity(ctx))
}

// ApplyMCP 强制按 MCP 通道规则对响应 DTO 执行敏感脱敏（默认最高 S1，显式传 maxSens 可放行至 S2，S3 永久剔除）。
func ApplyMCP(ctx context.Context, maxSens string, target any) {
	if target == nil {
		return
	}
	sc, _ := authz.FromCtx(ctx)
	hasPerm := func(code string) bool {
		return sc != nil && sc.HasPerm(code)
	}
	if maxSens == "" {
		maxSens = MaxSensitivity(ctx)
	}
	ApplyWithChecker(target, hasPerm, true, maxSens)
}

// ApplyWithChecker 使用自定义权限检查函数执行脱敏（便于单测与非 HTTP 场景）。
func ApplyWithChecker(target any, hasPerm func(code string) bool, isMCP bool, maxSens string) {
	if target == nil {
		return
	}
	if isMCP && sensRank(maxSens) > sensRank(S2) {
		maxSens = S2
	}
	if isMCP && maxSens == "" {
		maxSens = S1
	}
	walk(reflect.ValueOf(target), hasPerm, isMCP, sensRank(maxSens))
}

func walk(v reflect.Value, hasPerm func(string) bool, isMCP bool, maxRank int) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() {
			return
		}
		walk(v.Elem(), hasPerm, isMCP, maxRank)
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			walk(v.Index(i), hasPerm, isMCP, maxRank)
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			walk(iter.Value(), hasPerm, isMCP, maxRank)
		}
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			sf := t.Field(i)
			fv := v.Field(i)
			if !sf.IsExported() || !fv.CanSet() {
				continue
			}

			permTag := sf.Tag.Get("mask")
			sensTag := sf.Tag.Get("sens")

			shouldRedact := false
			if permTag != "" && (hasPerm == nil || !hasPerm(permTag)) {
				shouldRedact = true
			}
			if isMCP && sensTag != "" {
				r := sensRank(sensTag)
				if r >= sensRank(S3) || r > maxRank {
					shouldRedact = true
				}
			}

			if shouldRedact {
				redactField(fv, isMCP)
				continue
			}

			// 递归处理嵌套结构体/指针/切片
			switch fv.Kind() {
			case reflect.Struct, reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Array, reflect.Map:
				// 跳过 time.Time / decimal.Decimal 等无子业务字段的值类型优化
				if fv.Kind() == reflect.Struct && sf.Type.PkgPath() == "time" {
					continue
				}
				walk(fv, hasPerm, isMCP, maxRank)
			}
		}
	}
}

func redactField(fv reflect.Value, isMCP bool) {
	switch fv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map:
		fv.Set(reflect.Zero(fv.Type()))
	case reflect.String:
		if isMCP {
			fv.SetString("")
		} else {
			fv.SetString("***")
		}
	default:
		fv.Set(reflect.Zero(fv.Type()))
	}
}

func sensRank(s string) int {
	switch s {
	case S0:
		return 0
	case S1:
		return 1
	case S2:
		return 2
	case S3:
		return 3
	default:
		return 0
	}
}
