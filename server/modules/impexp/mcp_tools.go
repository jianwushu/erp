package impexp

import (
	"context"

	mcpapi "base-admin/modules/mcp/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
)

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type emptyIn struct{}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"impexp_provider_list",
		"查询当前用户有权限使用的导入导出模板/数据提供者清单及字段结构",
		authz.Perm{},
		ext.RiskRead,
		func(ctx context.Context, _ emptyIn) (any, error) {
			all := m.svc.ListProviders(ctx)
			out := make([]ProviderInfo, 0, len(all))
			for _, p := range all {
				canImp := p.CanImport && (p.ImportPerm == "" || mcpapi.AllowsPerm(ctx, p.ImportPerm))
				canExp := p.CanExport && (p.ExportPerm == "" || mcpapi.AllowsPerm(ctx, p.ExportPerm))
				if !canImp && !canExp {
					continue
				}
				p.CanImport = canImp
				p.CanExport = canExp
				out = append(out, p)
			}
			return map[string]any{"list": out, "total": len(out)}, nil
		},
	))
}
