package mfg

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mcpapi "base-admin/modules/mcp/api"
	mfgapi "base-admin/modules/mfg/api"
	"base-admin/modules/mfg/internal/service"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func clampMfgMCPPageSize(n int) int {
	if n <= 0 {
		return 20
	}
	if n > 50 {
		return 50
	}
	return n
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. 只读：erp.mfg.order_list（S1，成本字段 S2 脱敏，分页上限 50）
	type mfgOrderListIn struct {
		Keyword   string `json:"keyword,omitempty" desc:"生产订单号或跟踪号关键词"`
		DocStatus string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/approved/voided"`
		MfgStatus string `json:"mfgStatus,omitempty" desc:"生产状态：planned/released/started/finished/closed"`
		Page      int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize  int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mfg.order_list",
		"查询生产订单、齐套率、缺料数与完工进度（默认 S1 脱敏，每页最多 50 条）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in mfgOrderListIn) (any, error) {
			page := in.Page
			if page < 1 {
				page = 1
			}
			ps := clampMfgMCPPageSize(in.PageSize)
			rows, total, err := m.svc.ListOrders(ctx, service.OrderQuery{
				BillNo:    in.Keyword,
				DocStatus: in.DocStatus,
				MfgStatus: in.MfgStatus,
				Page:      page,
				PageSize:  ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &rows)
			return map[string]any{"list": rows, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	// 2. 写入草稿：erp.mfg.create_order_draft（RiskWrite，自动展开默认 BOM）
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
