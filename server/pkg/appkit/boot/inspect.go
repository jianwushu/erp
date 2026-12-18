package boot

import (
	"encoding/json"
	"io"
	"sort"
	"strings"

	"base-admin/pkg/appkit/ext"
)

// ModuleInfo 描述单个已装配模块的只读信息。
type ModuleInfo struct {
	Name           string                    `json:"name"`
	DependsOn      []string                  `json:"dependsOn,omitempty"`
	SubModules     []string                  `json:"subModules,omitempty"`
	Lifecycle      bool                      `json:"lifecycle,omitempty"`
	Perms          int                       `json:"perms"`
	Tables         int                       `json:"tables"`
	SchemaFile     string                    `json:"schemaFile,omitempty"`
	SeedFile       string                    `json:"seedFile,omitempty"`
	TenantFile     string                    `json:"tenantFile,omitempty"`
	ConfigSections map[string]map[string]any `json:"configSections,omitempty"`
}

// Inspection 是模块、扩展点与配置段的只读快照，用于排查装配与扩展点挂载情况。
type Inspection struct {
	Modules               []ModuleInfo   `json:"modules"`
	Slots                 []ext.SlotInfo `json:"slots"`
	UnknownConfigSections []string       `json:"unknownConfigSections,omitempty"`
}

// Inspect 返回当前装配结果的只读快照，调用前须已执行 Setup。
func (a *App) Inspect() *Inspection {
	out := &Inspection{
		Modules: make([]ModuleInfo, 0, len(a.modules)),
		Slots:   a.Kernel.Ext.Describe(),
	}

	for _, m := range a.modules {
		info := ModuleInfo{Name: m.Name()}
		if dep, ok := m.(Dependent); ok {
			info.DependsOn = append([]string(nil), dep.DependsOn()...)
		}
		sectionNames := []string{m.Name()}
		if sm, ok := m.(SubModules); ok {
			for _, sub := range sm.SubModules() {
				name := sub.Name()
				info.SubModules = append(info.SubModules, name)
				sectionNames = append(sectionNames, name)
			}
		}
		if _, ok := m.(Lifecycle); ok {
			info.Lifecycle = true
		}
		if pd, ok := m.(PermDeclarer); ok {
			info.Perms = len(pd.Perms())
		}
		if sd, ok := m.(SchemaDeclarer); ok {
			req := sd.Schema()
			info.Tables = len(req.Tables)
			info.SchemaFile = req.SchemaFile
			info.SeedFile = req.SeedFile
			info.TenantFile = req.TenantFile
		}
		for _, secName := range sectionNames {
			var sec map[string]any
			if err := a.Kernel.Config.Section(secName, &sec); err != nil || len(sec) == 0 {
				continue
			}
			if info.ConfigSections == nil {
				info.ConfigSections = make(map[string]map[string]any, 1)
			}
			info.ConfigSections[secName] = maskConfigMap(sec)
		}
		out.Modules = append(out.Modules, info)
	}

	if unknown := a.Kernel.Config.UnknownSections(a.Kernel.registeredModules); len(unknown) > 0 {
		sort.Strings(unknown)
		out.UnknownConfigSections = unknown
	}
	return out
}

// Dump 完成模块装配后，将模块、扩展点与配置段清单以 JSON 输出到 w。
// 只读操作：不执行数据库表/权限码自检，也不启动 HTTP 服务。
func (a *App) Dump(w io.Writer) error {
	defer a.Close()
	if err := a.setupAll(); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(a.Inspect())
}

// sensitiveConfigKeyParts 命中的配置键（忽略大小写）在诊断输出中整体脱敏。
var sensitiveConfigKeyParts = []string{
	"secret", "password", "passwd", "token", "private", "credential", "apikey", "api_key", "dsn",
}

func isSensitiveConfigKey(key string) bool {
	lower := strings.ToLower(key)
	for _, part := range sensitiveConfigKeyParts {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

func maskConfigMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveConfigKey(k) {
			out[k] = "***"
			continue
		}
		out[k] = maskConfigValue(v)
	}
	return out
}

func maskConfigValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return maskConfigMap(x)
	case map[any]any:
		conv := make(map[string]any, len(x))
		for k, val := range x {
			if ks, ok := k.(string); ok {
				conv[ks] = val
			}
		}
		return maskConfigMap(conv)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = maskConfigValue(item)
		}
		return out
	default:
		return v
	}
}
