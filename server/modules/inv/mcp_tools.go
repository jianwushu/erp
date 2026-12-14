package inv

import (
	"context"
	"strings"

	"base-admin/modules/inv/internal/service"
	mcpapi "base-admin/modules/mcp/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
)

func clampInvMCPPageSize(n int) int {
	if n <= 0 {
		return 20
	}
	if n > 50 {
		return 50
	}
	return n
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. erp.inv.stock_query（S1，成本字段 S2 脱敏，自动应用 L4 仓库权限）
	type stockQueryIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		ItemID      string `json:"itemId,omitempty" desc:"物料 UUID（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.stock_query",
		"查询实时库存（现存量、预留量、可用量、预计入/出；成本字段默认 S1 脱敏，每页最多 50 条）",
		PermStockList,
		ext.RiskRead,
		func(ctx context.Context, in stockQueryIn) (any, error) {
			q := service.StockQuery{
				Page:     in.Page,
				PageSize: clampInvMCPPageSize(in.PageSize),
			}
			if s := strings.TrimSpace(in.WarehouseID); s != "" {
				uid, err := uuid.Parse(s)
				if err != nil {
					return nil, httpx.BadRequest("warehouseId 格式无效")
				}
				q.WarehouseID = &uid
			}
			if s := strings.TrimSpace(in.ItemID); s != "" {
				uid, err := uuid.Parse(s)
				if err != nil {
					return nil, httpx.BadRequest("itemId 格式无效")
				}
				q.ItemID = &uid
			}
			rows, total, err := m.svc.ListStocks(ctx, q)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &rows)
			return map[string]any{"list": rows, "total": total, "page": q.Page, "pageSize": q.PageSize}, nil
		},
	))
}
