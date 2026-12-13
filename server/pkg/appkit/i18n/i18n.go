package i18n

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

type (
	localeCtxKey struct{}
	bundleCtxKey struct{}
)

// Bundle 管理后端全部模块的多语言词条（零全局变量，由 Kernel 持有）。
type Bundle struct {
	mu            sync.RWMutex
	defaultLocale string
	supported     []string
	supportedMap  map[string]string // lower -> canonical
	messages      map[string]map[string]string // locale -> fullKey -> text
}

func NewBundle(defaultLocale string, supported []string) *Bundle {
	if strings.TrimSpace(defaultLocale) == "" {
		defaultLocale = "zh-CN"
	}
	if len(supported) == 0 {
		supported = []string{defaultLocale}
	}
	sm := make(map[string]string, len(supported))
	for _, s := range supported {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		sm[strings.ToLower(s)] = s
		// 也允许按主语言码匹配，例如 en -> en-US, zh -> zh-CN
		if idx := strings.IndexAny(s, "-_"); idx > 0 {
			prefix := strings.ToLower(s[:idx])
			if _, exists := sm[prefix]; !exists {
				sm[prefix] = s
			}
		}
	}
	return &Bundle{
		defaultLocale: defaultLocale,
		supported:     supported,
		supportedMap:  sm,
		messages:      make(map[string]map[string]string),
	}
}

func (b *Bundle) DefaultLocale() string      { return b.defaultLocale }
func (b *Bundle) SupportedLocales() []string { return append([]string(nil), b.supported...) }

// Add 直接添加某语言词条映射（用于底座内置词条）。
func (b *Bundle) Add(locale string, prefix string, kv map[string]string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.messages[locale] == nil {
		b.messages[locale] = make(map[string]string)
	}
	for k, v := range kv {
		fullKey := k
		if prefix != "" {
			fullKey = prefix + "." + k
		}
		b.messages[locale][fullKey] = v
	}
}

// Register 从模块的 embed.FS 自动加载全部 yaml 语言包。
// 同时支持两种目录组织：
//   - 小模块单文件：locales/<lang>.yaml          -> 前缀 {module}.
//   - 大模块分域：  locales/<lang>/<domain>.yaml -> 前缀 {module}.{domain}.
func (b *Bundle) Register(module string, fsys fs.FS) error {
	parsed, err := loadFromFS(module, fsys)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for lang, kv := range parsed {
		if b.messages[lang] == nil {
			b.messages[lang] = make(map[string]string)
		}
		for k, v := range kv {
			b.messages[lang][k] = v
		}
	}
	return nil
}

func loadFromFS(module string, fsys fs.FS) (map[string]map[string]string, error) {
	result := make(map[string]map[string]string)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ext := strings.ToLower(path.Ext(p))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}
		// 去掉可选前缀 "locales/"
		rel := strings.TrimPrefix(p, "locales/")
		parts := strings.Split(rel, "/")
		var lang, domain string
		switch len(parts) {
		case 1:
			// locales/zh-CN.yaml
			lang = strings.TrimSuffix(parts[0], ext)
		case 2:
			// locales/zh-CN/user.yaml
			lang = parts[0]
			domain = strings.TrimSuffix(parts[1], ext)
		default:
			// locales/zh-CN/sub/user.yaml -> domain = sub.user
			lang = parts[0]
			last := strings.TrimSuffix(parts[len(parts)-1], ext)
			domain = strings.Join(append(parts[1:len(parts)-1], last), ".")
		}

		raw, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("read locale file %s: %w", p, err)
		}
		var tree map[string]any
		if err := yaml.Unmarshal(raw, &tree); err != nil {
			return fmt.Errorf("parse locale yaml %s: %w", p, err)
		}
		prefix := module
		if domain != "" {
			prefix = module + "." + domain
		}
		if result[lang] == nil {
			result[lang] = make(map[string]string)
		}
		flattenYAML(prefix, tree, result[lang])
		return nil
	})
	return result, err
}

func flattenYAML(prefix string, m map[string]any, out map[string]string) {
	for k, v := range m {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch val := v.(type) {
		case map[string]any:
			flattenYAML(full, val, out)
		default:
			out[full] = fmt.Sprint(val)
		}
	}
}

// Negotiate 解析 Accept-Language 请求头并返回匹配的受支持语言，未匹配则回退默认语言。
func (b *Bundle) Negotiate(acceptLang string) string {
	for _, part := range strings.Split(acceptLang, ",") {
		tag := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		if tag == "" {
			continue
		}
		low := strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
		if matched, ok := b.supportedMap[low]; ok {
			return matched
		}
		if idx := strings.Index(low, "-"); idx > 0 {
			if matched, ok := b.supportedMap[low[:idx]]; ok {
				return matched
			}
		}
	}
	return b.defaultLocale
}

// Translate 按指定语言翻译 key，缺失时回退默认语言，仍缺失返回 key 本身。
func (b *Bundle) Translate(locale, key string, args ...any) string {
	b.mu.RLock()
	tpl, ok := b.messages[locale][key]
	if !ok && locale != b.defaultLocale {
		tpl, ok = b.messages[b.defaultLocale][key]
	}
	b.mu.RUnlock()
	if !ok {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(tpl, args...)
	}
	return tpl
}

// ValidateParity 校验模块在给定语言集合下的翻译 Key 是否 100% 对齐，供单元测试调用防漏译。
func ValidateParity(module string, fsys fs.FS, locales []string) error {
	if len(locales) < 2 {
		return nil
	}
	parsed, err := loadFromFS(module, fsys)
	if err != nil {
		return err
	}
	baseLang := locales[0]
	baseMap := parsed[baseLang]
	if len(baseMap) == 0 {
		return fmt.Errorf("模块 %s 缺少基准语言 %s 的翻译文件", module, baseLang)
	}
	var diffs []string
	for _, lang := range locales[1:] {
		target := parsed[lang]
		for k := range baseMap {
			if _, ok := target[k]; !ok {
				diffs = append(diffs, fmt.Sprintf("%s 缺少 key: %s", lang, k))
			}
		}
		for k := range target {
			if _, ok := baseMap[k]; !ok {
				diffs = append(diffs, fmt.Sprintf("%s 多出 key: %s", lang, k))
			}
		}
	}
	if len(diffs) > 0 {
		sort.Strings(diffs)
		return fmt.Errorf("模块 %s 多语言词条未对齐：\n  - %s", module, strings.Join(diffs, "\n  - "))
	}
	return nil
}

// Context 辅助函数。
func IntoCtx(ctx context.Context, b *Bundle, locale string) context.Context {
	ctx = context.WithValue(ctx, bundleCtxKey{}, b)
	return context.WithValue(ctx, localeCtxKey{}, locale)
}

func LocaleFromCtx(ctx context.Context) string {
	if ctx != nil {
		if l, ok := ctx.Value(localeCtxKey{}).(string); ok && l != "" {
			return l
		}
	}
	return "zh-CN"
}

func BundleFromCtx(ctx context.Context) *Bundle {
	if ctx != nil {
		if b, ok := ctx.Value(bundleCtxKey{}).(*Bundle); ok {
			return b
		}
	}
	return nil
}

// T 从 ctx 自动取语言与 Bundle 并翻译；未注入 Bundle 时返回 key。
func T(ctx context.Context, key string, args ...any) string {
	b := BundleFromCtx(ctx)
	if b == nil {
		return key
	}
	return b.Translate(LocaleFromCtx(ctx), key, args...)
}
