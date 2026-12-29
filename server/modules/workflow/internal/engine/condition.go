package engine

import (
	"fmt"
	"strings"

	"base-admin/modules/workflow/model"
)

// EvalConditionGroup 求值嵌套条件组（空条件组视为 true）。
func EvalConditionGroup(g *model.ConditionGroup, data map[string]any) bool {
	if g == nil || (len(g.Rules) == 0 && len(g.Groups) == 0) {
		return true
	}
	logic := strings.ToLower(strings.TrimSpace(g.Logic))
	if logic == "" {
		logic = "and"
	}
	if logic == "or" {
		for _, r := range g.Rules {
			if evalRule(r, data) {
				return true
			}
		}
		for i := range g.Groups {
			if EvalConditionGroup(&g.Groups[i], data) {
				return true
			}
		}
		return false
	}
	// and
	for _, r := range g.Rules {
		if !evalRule(r, data) {
			return false
		}
	}
	for i := range g.Groups {
		if !EvalConditionGroup(&g.Groups[i], data) {
			return false
		}
	}
	return true
}

func evalRule(r model.ConditionRule, data map[string]any) bool {
	op := strings.ToLower(strings.TrimSpace(r.Operator))
	val, exists := lookupField(data, r.Field)
	switch op {
	case "exists":
		return exists && val != nil && strings.TrimSpace(fmt.Sprint(val)) != ""
	case "eq", "==":
		return compareEqual(val, r.Value)
	case "ne", "!=":
		return !compareEqual(val, r.Value)
	case "gt", ">":
		c, ok := compareOrder(val, r.Value)
		return ok && c > 0
	case "gte", ">=":
		c, ok := compareOrder(val, r.Value)
		return ok && c >= 0
	case "lt", "<":
		c, ok := compareOrder(val, r.Value)
		return ok && c < 0
	case "lte", "<=":
		c, ok := compareOrder(val, r.Value)
		return ok && c <= 0
	case "in":
		return inList(val, r.Value)
	case "not_in":
		return !inList(val, r.Value)
	case "contains":
		if val == nil || r.Value == nil {
			return false
		}
		return strings.Contains(fmt.Sprint(val), fmt.Sprint(r.Value))
	default:
		return false
	}
}

func lookupField(data map[string]any, path string) (any, bool) {
	if data == nil || path == "" {
		return nil, false
	}
	if v, ok := data[path]; ok {
		return v, true
	}
	parts := strings.Split(path, ".")
	var cur any = data
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := m[p]
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

func compareEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if ra, ok := ParseDecimal(a); ok {
		if rb, ok2 := ParseDecimal(b); ok2 {
			return ra.Cmp(rb) == 0
		}
	}
	return strings.TrimSpace(fmt.Sprint(a)) == strings.TrimSpace(fmt.Sprint(b))
}

func compareOrder(a, b any) (int, bool) {
	if ra, ok := ParseDecimal(a); ok {
		if rb, ok2 := ParseDecimal(b); ok2 {
			return ra.Cmp(rb), true
		}
	}
	if a == nil || b == nil {
		return 0, false
	}
	sa := strings.TrimSpace(fmt.Sprint(a))
	sb := strings.TrimSpace(fmt.Sprint(b))
	if sa == sb {
		return 0, true
	}
	if sa < sb {
		return -1, true
	}
	return 1, true
}

func inList(val any, list any) bool {
	if list == nil {
		return false
	}
	switch arr := list.(type) {
	case []any:
		for _, item := range arr {
			if compareEqual(val, item) {
				return true
			}
		}
		return false
	case []string:
		for _, item := range arr {
			if compareEqual(val, item) {
				return true
			}
		}
		return false
	case string:
		for _, part := range strings.Split(arr, ",") {
			if compareEqual(val, strings.TrimSpace(part)) {
				return true
			}
		}
		return false
	default:
		return compareEqual(val, list)
	}
}
