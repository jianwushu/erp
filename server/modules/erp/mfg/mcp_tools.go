package mfg

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mcpapi "base-admin/modules/mcp/api"
	mfgapi "base-admin/modules/erp/mfg/api"
	mfgtypes "base-admin/modules/erp/mfg/internal/types"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func normalizeMfgMCPPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	} else if pageSize > 50 {
		pageSize = 50
	}
	return page, pageSize
}

func parseMfgReqUUID(raw, field string) (uuid.UUID, error) {
	uid, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || uid == uuid.Nil {
		return uuid.Nil, httpx.BadRequest(field + " 必须是合法 UUID")
	}
	return uid, nil
}

func parseMfgOptUUID(raw, field string) (*uuid.UUID, error) {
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

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type idIn struct {
		ID string `json:"id" desc:"单据 UUID"`
	}

	// 1. 只读：erp.mfg.order_list & order_get & order_substitutes（S1，成本字段 S2 脱敏，分页上限 50）
	type mfgOrderListIn struct {
		Keyword     string `json:"keyword,omitempty" desc:"生产订单号关键词"`
		PlanTrackNo string `json:"planTrackNo,omitempty" desc:"计划跟踪号过滤"`
		ItemID      string `json:"itemId,omitempty" desc:"成品物料 UUID"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/approved/voided"`
		MfgStatus   string `json:"mfgStatus,omitempty" desc:"生产状态：planned/released/started/finished/closed"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.order_list",
		"查询生产订单、库存准备状态与完工进度（默认 S1 脱敏，每页最多 50 条）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in mfgOrderListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeMfgMCPPage(in.Page, in.PageSize)
			if _, err := parseMfgOptUUID(in.ItemID, "itemId"); err != nil {
				return nil, err
			}
			rows, total, err := m.svc.ListOrders(ctx, mfgtypes.OrderQuery{
				BillNo:      strings.TrimSpace(in.Keyword),
				PlanTrackNo: strings.TrimSpace(in.PlanTrackNo),
				ItemID:      strings.TrimSpace(in.ItemID),
				DocStatus:   strings.TrimSpace(in.DocStatus),
				MfgStatus:   strings.TrimSpace(in.MfgStatus),
				Page:        page,
				PageSize:    ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &rows)
			return map[string]any{"list": rows, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.order_get",
		"获取生产订单详情（含用料 BOM 明细、工单进度及受控成本视图）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseMfgReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetOrder(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	type orderSubIn struct {
		OrderID string `json:"orderId" desc:"生产订单 UUID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.order_substitutes",
		"查询生产订单可用替代料候选列表",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in orderSubIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseMfgReqUUID(in.OrderID, "orderId")
			if err != nil {
				return nil, err
			}
			items, err := m.svc.ListSubstitutes(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items}, nil
		},
	))

	// 2. 只读：配套齐套领料建议 & 生产领料单 list / get
	type kitPickSuggestIn struct {
		OrderID string `json:"orderId" desc:"生产订单 UUID"`
		KitQty  string `json:"kitQty" desc:"计划按套领料数量（正数）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.kit_pick_suggest",
		"按指定工单与齐套套数计算配套领料建议明细",
		PermPickList,
		ext.RiskRead,
		func(ctx context.Context, in kitPickSuggestIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			orderID, err := parseMfgReqUUID(in.OrderID, "orderId")
			if err != nil {
				return nil, err
			}
			qty, err := decimal.NewFromString(strings.TrimSpace(in.KitQty))
			if err != nil || !qty.IsPositive() {
				return nil, httpx.BadRequest("kitQty 必须为正数")
			}
			items, err := m.svc.SuggestKitPick(ctx, orderID, qty)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items}, nil
		},
	))

	type mfgDocListIn struct {
		BillNo    string `json:"billNo,omitempty" desc:"单据编号关键词"`
		OrderID   string `json:"orderId,omitempty" desc:"关联生产订单 UUID（可选）"`
		DocStatus string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page      int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize  int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.pick_list",
		"分页查询生产领料单列表",
		PermPickList,
		ext.RiskRead,
		func(ctx context.Context, in mfgDocListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeMfgMCPPage(in.Page, in.PageSize)
			if _, err := parseMfgOptUUID(in.OrderID, "orderId"); err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListPicks(ctx, mfgtypes.PickQuery{
				BillNo:    strings.TrimSpace(in.BillNo),
				OrderID:   strings.TrimSpace(in.OrderID),
				DocStatus: strings.TrimSpace(in.DocStatus),
				Page:      page,
				PageSize:  ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.pick_get",
		"获取生产领料单详情",
		PermPickList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseMfgReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetPick(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 3. 只读：生产订单变更 list / get
	type mfgOrderChangeListIn struct {
		OrderID     string `json:"orderId,omitempty" desc:"原生产订单 UUID（可选）"`
		OrderBillNo string `json:"orderBillNo,omitempty" desc:"原生产订单号（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.order_change_list",
		"分页查询生产订单变更单列表",
		PermOrderChangeList,
		ext.RiskRead,
		func(ctx context.Context, in mfgOrderChangeListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeMfgMCPPage(in.Page, in.PageSize)
			orderID, err := parseMfgOptUUID(in.OrderID, "orderId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListOrderChanges(ctx, mfgtypes.OrderChangeQuery{
				OrderID:     orderID,
				OrderBillNo: strings.TrimSpace(in.OrderBillNo),
				DocStatus:   strings.TrimSpace(in.DocStatus),
				Page:        page,
				PageSize:    ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.order_change_get",
		"获取生产订单变更单详情",
		PermOrderChangeList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseMfgReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetOrderChange(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 4. 只读：生产退料单 list / get
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.return_list",
		"分页查询生产退料单列表",
		PermReturnList,
		ext.RiskRead,
		func(ctx context.Context, in mfgDocListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeMfgMCPPage(in.Page, in.PageSize)
			if _, err := parseMfgOptUUID(in.OrderID, "orderId"); err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListReturns(ctx, mfgtypes.ReturnQuery{
				BillNo:    strings.TrimSpace(in.BillNo),
				OrderID:   strings.TrimSpace(in.OrderID),
				DocStatus: strings.TrimSpace(in.DocStatus),
				Page:      page,
				PageSize:  ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.return_get",
		"获取生产退料单详情",
		PermReturnList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseMfgReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetReturn(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 5. 只读：生产完工入库单 list / get
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.receipt_list",
		"分页查询生产完工入库单列表",
		PermReceiptList,
		ext.RiskRead,
		func(ctx context.Context, in mfgDocListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeMfgMCPPage(in.Page, in.PageSize)
			if _, err := parseMfgOptUUID(in.OrderID, "orderId"); err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListReceipts(ctx, mfgtypes.ReceiptQuery{
				BillNo:    strings.TrimSpace(in.BillNo),
				OrderID:   strings.TrimSpace(in.OrderID),
				DocStatus: strings.TrimSpace(in.DocStatus),
				Page:      page,
				PageSize:  ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.receipt_get",
		"获取生产完工入库单详情",
		PermReceiptList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseMfgReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetReceipt(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 6. 写入草稿：erp.mfg.create_order_draft（RiskWrite，自动展开默认 BOM）
	type createMODraftIn struct {
		ItemID        string `json:"itemId" desc:"产成品物料 UUID（必填）"`
		PlanQty       string `json:"planQty" desc:"计划生产数量（正数）"`
		PlanStartDate string `json:"planStartDate,omitempty" desc:"计划开工日期 YYYY-MM-DD"`
		PlanEndDate   string `json:"planEndDate,omitempty" desc:"计划完工日期 YYYY-MM-DD"`
		PlanTrackNo   string `json:"planTrackNo,omitempty" desc:"MTO 计划跟踪号"`
		Priority      int    `json:"priority,omitempty" desc:"优先级 1~9，默认 5"`
		PromptSummary string `json:"promptSummary,omitempty" desc:"用户意图摘要"`
		Remark        string `json:"remark,omitempty" desc:"备注"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.create_order_draft",
		"创建生产订单草稿（自动展开默认 BOM，source_channel=mcp，doc_status=draft，需人工在 Web 端确认后提交）",
		PermOrderAdd,
		ext.RiskWrite,
		func(ctx context.Context, in createMODraftIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			itemID, err := uuid.Parse(strings.TrimSpace(in.ItemID))
			if err != nil {
				return nil, httpx.BadRequest("itemId 格式无效，请先通过 erp.item.search 查询成品 UUID")
			}
			qty, err := decimal.NewFromString(strings.TrimSpace(in.PlanQty))
			if err != nil || !qty.IsPositive() {
				return nil, httpx.BadRequest("planQty 必须为正数")
			}
			var startDate, endDate *time.Time
			if s := strings.TrimSpace(in.PlanStartDate); s != "" {
				if t, err := time.Parse("2006-01-02", s); err == nil {
					startDate = &t
				}
			}
			if s := strings.TrimSpace(in.PlanEndDate); s != "" {
				if t, err := time.Parse("2006-01-02", s); err == nil {
					endDate = &t
				}
			}
			created, err := m.svc.CreateOrderDraft(ctx, mfgapi.CreateOrderDraftReq{
				ItemID:        itemID,
				PlanQty:       qty,
				PlanStartDate: startDate,
				PlanEndDate:   endDate,
				PlanTrackNo:   in.PlanTrackNo,
				Priority:      in.Priority,
				SourceChannel: docstate.ChannelMCP,
				Remark:        in.Remark,
			})
			if err != nil {
				return nil, err
			}
			confirmURL := "/mfg/order"
			if m.billSvc != nil {
				_ = m.billSvc.RegisterAIDraft(ctx, billapi.AIDraftInput{
					BillType:      billtype.MfgOrder,
					BillID:        created.OrderID,
					BillNo:        created.BillNo,
					Title:         fmt.Sprintf("生产订单草稿 %s（计划量 %s）", created.BillNo, qty.String()),
					ToolName:      "erp.mfg.create_order_draft",
					PromptSummary: in.PromptSummary,
					ConfirmURL:    confirmURL,
				})
			}
			return map[string]any{
				"billType":   billtype.MfgOrder,
				"billId":     created.OrderID.String(),
				"billNo":     created.BillNo,
				"status":     "draft_awaiting_human_confirm",
				"confirmUrl": confirmURL,
				"message":    "已生成生产订单草稿并自动展开 BOM，请前往 Web 端「AI 草稿箱」核对后确认提交",
			}, nil
		},
	))
}
