package openapi

import (
	"reflect"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Schema 表示 JSON Schema 2020-12 / OpenAPI 3.1 Schema 对象。
type Schema map[string]any

var (
	timeType = reflect.TypeOf(time.Time{})
	uuidType = reflect.TypeOf(uuid.UUID{})
)

// SchemaOf 通过泛型反射从 Go 结构体生成 JSON Schema 2020-12 对象。
// 支持 json、binding("required,oneof=...") 与 desc 标签，并自动展开匿名嵌入结构体。
func SchemaOf[T any]() Schema {
	var zero T
	t := reflect.TypeOf(zero)
	if t == nil {
		return Schema{"type": "object", "properties": map[string]any{}}
	}
	return SchemaOfType(t)
}

// SchemaOfType 从 reflect.Type 生成 JSON Schema 对象。
func SchemaOfType(t reflect.Type) Schema {
	return buildSchema(t, make(map[reflect.Type]bool))
}

func buildSchema(t reflect.Type, seen map[reflect.Type]bool) Schema {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == timeType {
		return Schema{"type": "string", "format": "date-time"}
	}
	if t == uuidType {
		return Schema{"type": "string", "format": "uuid"}
	}

	switch t.Kind() {
	case reflect.String:
		return Schema{"type": "string"}
	case reflect.Bool:
		return Schema{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Schema{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return Schema{"type": "number"}
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return Schema{"type": "string", "format": "byte"}
		}
		return Schema{
			"type":  "array",
			"items": buildSchema(t.Elem(), seen),
		}
	case reflect.Map:
		return Schema{
			"type":                 "object",
			"additionalProperties": buildSchema(t.Elem(), seen),
		}
	case reflect.Struct:
		if seen[t] {
			return Schema{"type": "object"}
		}
		seen[t] = true
		defer delete(seen, t)

		props := make(map[string]any)
		var required []string
		collectStructFields(t, props, &required, seen)
		s := Schema{
			"type":       "object",
			"properties": props,
		}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	default:
		return Schema{}
	}
}

func collectStructFields(t reflect.Type, props map[string]any, required *[]string, seen map[reflect.Type]bool) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		jsonTag := f.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}
		// 展开匿名嵌入结构体（即使嵌入类型未导出，其导出字段仍会参与 JSON 序列化）
		ft := f.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if f.Anonymous && jsonTag == "" && ft.Kind() == reflect.Struct && ft != timeType && ft != uuidType {
			collectStructFields(ft, props, required, seen)
			continue
		}
		if !f.IsExported() {
			continue
		}

		name := f.Name
		if jsonTag != "" {
			if parts := strings.Split(jsonTag, ","); parts[0] != "" {
				name = parts[0]
			}
		}

		prop := buildSchema(f.Type, seen)
		if desc := strings.TrimSpace(f.Tag.Get("desc")); desc != "" {
			prop["description"] = desc
		}
		if binding := f.Tag.Get("binding"); binding != "" {
			for _, part := range strings.Split(binding, ",") {
				part = strings.TrimSpace(part)
				if part == "required" {
					*required = append(*required, name)
				} else if strings.HasPrefix(part, "oneof=") {
					vals := strings.Fields(strings.TrimPrefix(part, "oneof="))
					if len(vals) > 0 {
						prop["enum"] = vals
					}
				}
			}
		}
		props[name] = prop
	}
}
