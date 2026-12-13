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

	// 2. erp.inv.alerts（S1）
	type alertsIn struct {
		AlertType string `json:"alertType,omitempty" desc:"预警类型：below_safety/below_rop/above_max/near_expiry/expired/slow_moving"`
		Status    string `json:"status,omitempty" desc:"状态：active（默认）或 resolved"`
		Page      int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize  int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.alerts",
		"查询当前库存预警记录（低库存、低于再订货点、超储、近效期、呆滞等，默认查活跃预警，每页最多 50 条）",
		PermAlertList,
		ext.RiskRead,
		func(ctx context.Context, in alertsIn) (any, error) {
			status := strings.TrimSpace(in.Status)
			if status == "" {
				status = "active"
			}
			page := in.Page
			if page < 1 {
				page = 1
			}
			ps := clampInvMCPPageSize(in.PageSize)
			rows, total, err := m.svc.ListAlerts(ctx, nil, nil, strings.TrimSpace(in.AlertType), status, page, ps)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &rows)
			return map[string]any{"list": rows, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	// 3. erp.inv.projection（S1）
	type projectionIn struct {
		ItemID       string `json:"itemId" desc:"物料 UUID（必填）"`
		WarehouseID  string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		Days         int    `json:"days,omitempty" desc:"推演未来天数，默认 30，最大 90"`
		IncludeDraft bool   `json:"includeDraft,omitempty" desc:"是否纳入草稿单据，默认 false"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.projection",
		"查询某物料未来 N 天的每日库存供需结余推演（区分待审与在途单据）",
		PermProjectionList,
		ext.RiskRead,
		func(ctx context.Context, in projectionIn) (any, error) {
			itemID, err := uuid.Parse(strings.TrimSpace(in.ItemID))
			if err != nil {
				return nil, httpx.BadRequest("itemId 必须是合法 UUID")
			}
			var whID *uuid.UUID
			if s := strings.TrimSpace(in.WarehouseID); s != "" {
				uid, err := uuid.Parse(s)
				if err != nil {
					return nil, httpx.BadRequest("warehouseId 格式无效")
				}
				whID = &uid
			}
			days := in.Days
			if days <= 0 || days > 90 {
				days = 30
			}
			res, err := m.svc.GetProjection(ctx, itemID, whID, days, in.IncludeDraft)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), res)
			return res, nil
		},
	))
}
