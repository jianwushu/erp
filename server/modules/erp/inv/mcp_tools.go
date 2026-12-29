package inv

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	mcpapi "base-admin/modules/mcp/api"
	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
)

func normalizeInvMCPPage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	} else if pageSize > 50 {
		pageSize = 50
	}
	return page, pageSize
}

func parseOptUUID(raw, field string) (*uuid.UUID, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	uid, err := uuid.Parse(s)
	if err != nil {
		return nil, httpx.BadRequest(field + " 格式无效")
	}
	return &uid, nil
}

func parseReqUUID(raw, field string) (uuid.UUID, error) {
	uid, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || uid == uuid.Nil {
		return uuid.Nil, httpx.BadRequest(field + " 必须是合法 UUID")
	}
	return uid, nil
}

func parseOptDate(raw, field string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, httpx.BadRequest(field + " 格式应为 YYYY-MM-DD")
	}
	return &t, nil
}

var maskedInvCostKeys = map[string]struct{}{
	"totalAmount":  {},
	"unitCost":     {},
	"amount":       {},
	"diffAmount":   {},
	"profitAmount": {},
	"lossAmount":   {},
	"beginAmount":  {},
	"inAmount":     {},
	"outAmount":    {},
	"endAmount":    {},
	"avgCost":      {},
}

func stripInvCostKeys(v any) {
	switch cur := v.(type) {
	case map[string]any:
		for k, val := range cur {
			if _, drop := maskedInvCostKeys[k]; drop {
				delete(cur, k)
				continue
			}
			stripInvCostKeys(val)
		}
	case []any:
		for _, item := range cur {
			stripInvCostKeys(item)
		}
	}
}

func sanitizeInvMCP(ctx context.Context, v any) any {
	mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), v)
	if mask.HasFieldPerm(ctx, mask.PermInvCost, mask.S2) {
		return v
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return v
	}
	stripInvCostKeys(out)
	return out
}

func sliceInvPage[T any](items []T, page, pageSize int) ([]T, int) {
	total := len(items)
	start := (page - 1) * pageSize
	if start >= total {
		return []T{}, total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return items[start:end], total
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type idIn struct {
		ID string `json:"id" desc:"单据 UUID"`
	}
	type docListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		BillNo      string `json:"billNo,omitempty" desc:"单号关键词（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/approved/voided 等（可选）"`
		DateFrom    string `json:"dateFrom,omitempty" desc:"开始日期 YYYY-MM-DD（可选）"`
		DateTo      string `json:"dateTo,omitempty" desc:"结束日期 YYYY-MM-DD（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	buildDocQuery := func(in docListIn) (invtypes.DocListQuery, error) {
		page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
		whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
		if err != nil {
			return invtypes.DocListQuery{}, err
		}
		df, err := parseOptDate(in.DateFrom, "dateFrom")
		if err != nil {
			return invtypes.DocListQuery{}, err
		}
		dt, err := parseOptDate(in.DateTo, "dateTo")
		if err != nil {
			return invtypes.DocListQuery{}, err
		}
		return invtypes.DocListQuery{
			WarehouseID: whID,
			BillNo:      strings.TrimSpace(in.BillNo),
			DocStatus:   strings.TrimSpace(in.DocStatus),
			DateFrom:    df,
			DateTo:      dt,
			Page:        page,
			PageSize:    ps,
		}, nil
	}

	// 1. erp.inv.stock_query（S1，成本字段 S2 脱敏，自动应用 L4 仓库权限）
	type stockQueryIn struct {
		WarehouseID  string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		ItemID       string `json:"itemId,omitempty" desc:"物料 UUID（可选）"`
		LocationID   string `json:"locationId,omitempty" desc:"库位 UUID（可选）"`
		BatchID      string `json:"batchId,omitempty" desc:"批次 UUID（可选）"`
		StockStatus  string `json:"stockStatus,omitempty" desc:"库存状态（可选）"`
		OnlyNonZero  bool   `json:"onlyNonZero,omitempty" desc:"仅显示非零库存"`
		IncludeDraft bool   `json:"includeDraft,omitempty" desc:"是否包含在途草稿"`
		Page         int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize     int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.stock_query",
		"查询实时库存（现存量、预留量、可用量、预计入/出；成本字段受 S2 与 erp:field:inv_cost 约束，每页最多 50 条）",
		PermStockList,
		ext.RiskRead,
		func(ctx context.Context, in stockQueryIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			itemID, err := parseOptUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			locID, err := parseOptUUID(in.LocationID, "locationId")
			if err != nil {
				return nil, err
			}
			batchID, err := parseOptUUID(in.BatchID, "batchId")
			if err != nil {
				return nil, err
			}
			rows, total, err := m.svc.ListStocks(ctx, invtypes.StockQuery{
				WarehouseID:  whID,
				ItemID:       itemID,
				LocationID:   locID,
				BatchID:      batchID,
				StockStatus:  strings.TrimSpace(in.StockStatus),
				OnlyNonZero:  in.OnlyNonZero,
				IncludeDraft: in.IncludeDraft,
				Page:         page,
				PageSize:     ps,
			})
			if err != nil {
				return nil, err
			}
			out := map[string]any{"list": rows, "total": total, "page": page, "pageSize": ps}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))

	// 2. erp.inv.stock_detail（指定物料分仓/分库位/分批次现存明细 + 预留 + 近期流水）
	type stockDetailIn struct {
		ItemID      string `json:"itemId" desc:"物料 UUID"`
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		LedgerLimit int    `json:"ledgerLimit,omitempty" desc:"附带近期流水条数，默认 20，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.stock_detail",
		"聚合查询指定物料在 L4 授权仓库下的分仓/分库位/分批次现存明细、预留占用与近期流水",
		PermStockList,
		ext.RiskRead,
		func(ctx context.Context, in stockDetailIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			itemID, err := parseReqUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			_, limit := normalizeInvMCPPage(1, in.LedgerLimit)
			resp, err := m.svc.GetStockDetail(ctx, itemID, whID, limit)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	// 3. erp.inv.ledger_list（库存流水查询）
	type ledgerListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		ItemID      string `json:"itemId,omitempty" desc:"物料 UUID（可选）"`
		BatchID     string `json:"batchId,omitempty" desc:"批次 UUID（可选）"`
		BillType    string `json:"billType,omitempty" desc:"单据类型编码（可选）"`
		BillNo      string `json:"billNo,omitempty" desc:"单据编号（可选）"`
		Direction   string `json:"direction,omitempty" desc:"方向：in/out（可选）"`
		DateFrom    string `json:"dateFrom,omitempty" desc:"开始日期 YYYY-MM-DD（可选）"`
		DateTo      string `json:"dateTo,omitempty" desc:"结束日期 YYYY-MM-DD（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.ledger_list",
		"分页查询库存出入库台账流水（自动应用 L4 仓库权限与成本字段脱敏）",
		PermLedgerList,
		ext.RiskRead,
		func(ctx context.Context, in ledgerListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			itemID, err := parseOptUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			batchID, err := parseOptUUID(in.BatchID, "batchId")
			if err != nil {
				return nil, err
			}
			df, err := parseOptDate(in.DateFrom, "dateFrom")
			if err != nil {
				return nil, err
			}
			dt, err := parseOptDate(in.DateTo, "dateTo")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListLedgers(ctx, invtypes.LedgerQuery{
				WarehouseID: whID,
				ItemID:      itemID,
				BatchID:     batchID,
				BillType:    strings.TrimSpace(in.BillType),
				BillNo:      strings.TrimSpace(in.BillNo),
				Direction:   strings.TrimSpace(in.Direction),
				DateFrom:    df,
				DateTo:      dt,
				Page:        page,
				PageSize:    ps,
			})
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))

	// 4. erp.inv.reserve_list（库存预留占用）
	type reserveListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		ItemID      string `json:"itemId,omitempty" desc:"物料 UUID（可选）"`
		BillType    string `json:"billType,omitempty" desc:"占单类型（可选）"`
		BillNo      string `json:"billNo,omitempty" desc:"占单编号（可选）"`
		Status      string `json:"status,omitempty" desc:"预留状态（可选）"`
		PlanTrackNo string `json:"planTrackNo,omitempty" desc:"计划跟踪号（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.reserve_list",
		"分页查询库存预留与锁库记录",
		PermReserveList,
		ext.RiskRead,
		func(ctx context.Context, in reserveListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			itemID, err := parseOptUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListReserves(ctx, invtypes.ReserveQuery{
				WarehouseID: whID,
				ItemID:      itemID,
				BillType:    strings.TrimSpace(in.BillType),
				BillNo:      strings.TrimSpace(in.BillNo),
				Status:      strings.TrimSpace(in.Status),
				PlanTrackNo: strings.TrimSpace(in.PlanTrackNo),
				Page:        page,
				PageSize:    ps,
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	// 5. erp.inv.batch_list（批次档案）
	type batchListIn struct {
		ItemID   string `json:"itemId,omitempty" desc:"物料 UUID（可选）"`
		BatchNo  string `json:"batchNo,omitempty" desc:"批号关键词（可选）"`
		Status   string `json:"status,omitempty" desc:"批次状态（可选）"`
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.batch_list",
		"分页查询库存批次档案列表",
		PermBatchList,
		ext.RiskRead,
		func(ctx context.Context, in batchListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			itemID, err := parseOptUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListBatches(ctx, invtypes.BatchQuery{
				ItemID:   itemID,
				BatchNo:  strings.TrimSpace(in.BatchNo),
				Status:   strings.TrimSpace(in.Status),
				Page:     page,
				PageSize: ps,
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	// 6. erp.inv.serial_list & 7. erp.inv.serial_trace
	type serialListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		ItemID      string `json:"itemId,omitempty" desc:"物料 UUID（可选）"`
		SerialNo    string `json:"serialNo,omitempty" desc:"序列号关键词（可选）"`
		Status      string `json:"status,omitempty" desc:"序列号状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.serial_list",
		"分页查询物料序列号/SN 状态列表",
		PermSerialList,
		ext.RiskRead,
		func(ctx context.Context, in serialListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			itemID, err := parseOptUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListSerials(ctx, invtypes.SerialQuery{
				WarehouseID: whID,
				ItemID:      itemID,
				SerialNo:    strings.TrimSpace(in.SerialNo),
				Status:      strings.TrimSpace(in.Status),
				Page:        page,
				PageSize:    ps,
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	type serialTraceIn struct {
		SerialNo string `json:"serialNo" desc:"精确序列号 SN"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.serial_trace",
		"按序列号 SN 查询完整生命周期履历轨迹",
		PermSerialList,
		ext.RiskRead,
		func(ctx context.Context, in serialTraceIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			sn := strings.TrimSpace(in.SerialNo)
			if sn == "" {
				return nil, httpx.BadRequest("serialNo 不能为空")
			}
			resp, err := m.svc.GetSerialTrace(ctx, sn)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	// 8. erp.inv.summary（收发存汇总表）
	type summaryIn struct {
		Year        int    `json:"year,omitempty" desc:"会计年度，默认当前年"`
		Month       int    `json:"month,omitempty" desc:"会计月份（1-12），默认当前月"`
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.summary",
		"查询指定年月的分仓分物料收发存汇总表（金额与均价受 S2 与 inv_cost 权限脱敏约束）",
		PermSummaryList,
		ext.RiskRead,
		func(ctx context.Context, in summaryIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			now := time.Now()
			year := in.Year
			if year <= 0 {
				year = now.Year()
			}
			month := in.Month
			if month < 0 || month > 12 {
				return nil, httpx.BadRequest("month 必须在 1~12 之间")
			}
			if month == 0 {
				month = int(now.Month())
			}
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			rows, err := m.svc.GetSummary(ctx, year, month, whID)
			if err != nil {
				return nil, err
			}
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			sliced, total := sliceInvPage(rows, page, ps)
			out := map[string]any{"year": year, "month": month, "items": sliced, "total": total, "page": page, "pageSize": ps}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))

	// 9~10. 期初库存单
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.init_list",
		"分页查询期初库存单列表",
		PermInitList,
		ext.RiskRead,
		func(ctx context.Context, in docListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			q, err := buildDocQuery(in)
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListInits(ctx, q)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": q.Page, "pageSize": q.PageSize}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.init_get",
		"获取期初库存单详情（含 L4 仓库权限校验与成本字段脱敏）",
		PermInitList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetInit(ctx, id)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	// 11~12. 其他入库单
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.other_in_list",
		"分页查询其他入库单列表",
		PermOtherInList,
		ext.RiskRead,
		func(ctx context.Context, in docListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			q, err := buildDocQuery(in)
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListOtherIns(ctx, q)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": q.Page, "pageSize": q.PageSize}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.other_in_get",
		"获取其他入库单详情",
		PermOtherInList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetOtherIn(ctx, id)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	// 13~14. 其他出库单
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.other_out_list",
		"分页查询其他出库单列表",
		PermOtherOutList,
		ext.RiskRead,
		func(ctx context.Context, in docListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			q, err := buildDocQuery(in)
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListOtherOuts(ctx, q)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": q.Page, "pageSize": q.PageSize}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.other_out_get",
		"获取其他出库单详情",
		PermOtherOutList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetOtherOut(ctx, id)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	// 15~16. 库存调拨单
	type transferListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"涉及仓库（调出或调入）UUID（可选）"`
		FromWhID    string `json:"fromWhId,omitempty" desc:"调出仓库 UUID（可选）"`
		ToWhID      string `json:"toWhId,omitempty" desc:"调入仓库 UUID（可选）"`
		BillNo      string `json:"billNo,omitempty" desc:"调拨单号关键词（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		InStatus    string `json:"inStatus,omitempty" desc:"调入确认状态（可选）"`
		DateFrom    string `json:"dateFrom,omitempty" desc:"开始日期 YYYY-MM-DD（可选）"`
		DateTo      string `json:"dateTo,omitempty" desc:"结束日期 YYYY-MM-DD（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.transfer_list",
		"分页查询库存调拨单列表",
		PermTransferList,
		ext.RiskRead,
		func(ctx context.Context, in transferListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			fromID, err := parseOptUUID(in.FromWhID, "fromWhId")
			if err != nil {
				return nil, err
			}
			toID, err := parseOptUUID(in.ToWhID, "toWhId")
			if err != nil {
				return nil, err
			}
			df, err := parseOptDate(in.DateFrom, "dateFrom")
			if err != nil {
				return nil, err
			}
			dt, err := parseOptDate(in.DateTo, "dateTo")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListTransfers(ctx, invtypes.DocListQuery{
				WarehouseID: whID,
				FromWhID:    fromID,
				ToWhID:      toID,
				BillNo:      strings.TrimSpace(in.BillNo),
				DocStatus:   strings.TrimSpace(in.DocStatus),
				InStatus:    strings.TrimSpace(in.InStatus),
				DateFrom:    df,
				DateTo:      dt,
				Page:        page,
				PageSize:    ps,
			})
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.transfer_get",
		"获取库存调拨单详情（含调入/调出仓 L4 权限校验与成本字段脱敏）",
		PermTransferList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetTransfer(ctx, id)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	// 17~21. 盘点方案、盘点单与盘点差异单
	type countListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		CountType   string `json:"countType,omitempty" desc:"盘点类型（可选）"`
		Status      string `json:"status,omitempty" desc:"状态过滤（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.count_plan_list",
		"分页查询库存盘点方案列表",
		PermCountList,
		ext.RiskRead,
		func(ctx context.Context, in countListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListCountPlans(ctx, whID, strings.TrimSpace(in.CountType), strings.TrimSpace(in.Status), page, ps)
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.count_list",
		"分页查询库存盘点单列表",
		PermCountList,
		ext.RiskRead,
		func(ctx context.Context, in countListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListCounts(ctx, whID, strings.TrimSpace(in.CountType), strings.TrimSpace(in.Status), page, ps)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.count_get",
		"获取库存盘点单详情（尊重盲盘隐藏策略及成本脱敏）",
		PermCountList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetCount(ctx, id)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	type countDiffListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态过滤（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.count_diff_list",
		"分页查询盘点盈亏差异调整单列表",
		PermCountList,
		ext.RiskRead,
		func(ctx context.Context, in countDiffListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			whID, err := parseOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListCountDiffs(ctx, whID, strings.TrimSpace(in.DocStatus), page, ps)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.count_diff_get",
		"获取盘点盈亏差异调整单详情",
		PermCountList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetCountDiff(ctx, id)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))

	// 22~23. 领用申请单（只读）
	type requisitionListIn struct {
		BillNo      string `json:"billNo,omitempty" desc:"申请单号模糊匹配（可选）"`
		PurposeCode string `json:"purposeCode,omitempty" desc:"领用用途编码（personal/dept_consume/rd_trial/maint_spare/sample/other，可选）"`
		Status      string `json:"status,omitempty" desc:"统一状态过滤（draft/pending/rejected/approved/in_progress/done/closed，可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.requisition_list",
		"分页查询库存领用申请单列表（支持按单号/用途/状态过滤，预估成本字段按权限脱敏）",
		PermRequisitionList,
		ext.RiskRead,
		func(ctx context.Context, in requisitionListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeInvMCPPage(in.Page, in.PageSize)
			items, total, err := m.svc.ListRequisitions(ctx, invtypes.RequisitionQuery{
				BillNo:      strings.TrimSpace(in.BillNo),
				PurposeCode: strings.TrimSpace(in.PurposeCode),
				Status:      strings.TrimSpace(in.Status),
				Page:        page,
				PageSize:    ps,
			})
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}
			return sanitizeInvMCP(ctx, &out), nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.inv.requisition_get",
		"获取库存领用申请单详情（含明细行与下游出库单摘要）",
		PermRequisitionList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetRequisition(ctx, id)
			if err != nil {
				return nil, err
			}
			return sanitizeInvMCP(ctx, resp), nil
		},
	))
}
