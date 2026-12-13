package plan

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mcpapi "base-admin/modules/mcp/api"
	"base-admin/modules/plan/internal/service"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. 只读：erp.plan.kitting_check（S1，缺料采购金额按 S2 脱敏）
	type kittingTargetIn struct {
		Label    string `json:"label,omitempty" desc:"模拟单据标签"`
		ItemID   string `json:"itemId" desc:"成品物料 UUID（必填）"`
		PlanQty  string `json:"planQty" desc:"计划生产数量（正数）"`
		Priority int    `json:"priority,omitempty" desc:"优先级 1~9，默认 5"`
	}
	type kittingCheckIn struct {
		IncludeExpectedIn     bool              `json:"includeExpectedIn,omitempty" desc:"是否纳入预计入库在途量"`
		ExpectedInHorizonDays int               `json:"expectedInHorizonDays,omitempty" desc:"预计入库视野天数，默认 30"`
		Targets               []kittingTargetIn `json:"targets" desc:"待齐套模拟的成品清单（至少 1 项）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.plan.kitting_check",
		"对指定成品与数量执行齐套模拟，返回齐套率、最大可开工套数与缺料清单（金额字段按 S2 脱敏）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in kittingCheckIn) (any, error) {
			if len(in.Targets) == 0 {
				return nil, httpx.BadRequest("targets 至少需要 1 项")
			}
			targets := make([]service.KittingTargetReq, 0, len(in.Targets))
			for i, t := range in.Targets {
				itemID, err := uuid.Parse(strings.TrimSpace(t.ItemID))
				if err != nil {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 项 itemId 格式无效", i+1))
				}
				qty, err := decimal.NewFromString(strings.TrimSpace(t.PlanQty))
				if err != nil || !qty.IsPositive() {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 项 planQty 必须为正数", i+1))
				}
				prio := t.Priority
				if prio <= 0 {
					prio = 5
				}
				targets = append(targets, service.KittingTargetReq{
					Label:    t.Label,
					ItemID:   itemID,
					PlanQty:  qty,
					Priority: prio,
				})
			}
			res, err := m.svc.KittingCheck(ctx, service.KittingCheckReq{
				IncludeExpectedIn:     in.IncludeExpectedIn,
				ExpectedInHorizonDays: in.ExpectedInHorizonDays,
				Targets:               targets,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), res)
			return res, nil
		},
	))

	// 2. 写入草稿：erp.plan.create_demand_draft（RiskWrite）
	type createDemandIn struct {
		ItemID        string `json:"itemId" desc:"物料 UUID（必填）"`
		Qty           string `json:"qty" desc:"需求数量（正数）"`
		RequiredDate  string `json:"requiredDate" desc:"需求日期 YYYY-MM-DD（必填）"`
		PlanStrategy  string `json:"planStrategy,omitempty" desc:"计划策略：mts（默认）或 mto"`
		PlanTrackNo   string `json:"planTrackNo,omitempty" desc:"MTO 计划跟踪号"`
		Priority      int    `json:"priority,omitempty" desc:"优先级 1~9，默认 5"`
		PromptSummary string `json:"promptSummary,omitempty" desc:"用户意图摘要"`
		Remark        string `json:"remark,omitempty" desc:"备注"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.plan.create_demand_draft",
		"创建手工需求/生产计划草稿并登记至 AI 草稿箱，供计划员核对后运行 MRP 或投放",
		PermDemandAdd,
		ext.RiskWrite,
		func(ctx context.Context, in createDemandIn) (any, error) {
			itemID, err := uuid.Parse(strings.TrimSpace(in.ItemID))
			if err != nil {
				return nil, httpx.BadRequest("itemId 格式无效")
			}
			qty, err := decimal.NewFromString(strings.TrimSpace(in.Qty))
			if err != nil || !qty.IsPositive() {
				return nil, httpx.BadRequest("qty 必须为正数")
			}
			reqDate, err := time.Parse("2006-01-02", strings.TrimSpace(in.RequiredDate))
			if err != nil {
				return nil, httpx.BadRequest("requiredDate 必须是 YYYY-MM-DD 格式")
			}
			created, err := m.svc.CreateDemand(ctx, service.SaveDemandReq{
				DemandType:   "manual",
				ItemID:       itemID,
				Qty:          qty,
				RequiredDate: reqDate,
				PlanStrategy: in.PlanStrategy,
				PlanTrackNo:  in.PlanTrackNo,
				Priority:     in.Priority,
				Remark:       in.Remark,
			})
			if err != nil {
				return nil, err
			}
			confirmURL := "/plan/demand"
			if m.billSvc != nil {
				_ = m.billSvc.RegisterAIDraft(ctx, billapi.AIDraftInput{
					BillType:      billtype.PlanDemand,
					BillID:        created.ID,
					BillNo:        created.BillNo,
					Title:         fmt.Sprintf("手工需求草稿 %s（数量 %s）", created.BillNo, qty.String()),
					ToolName:      "erp.plan.create_demand_draft",
					PromptSummary: in.PromptSummary,
					ConfirmURL:    confirmURL,
				})
			}
			return map[string]any{
				"billType":   billtype.PlanDemand,
				"billId":     created.ID.String(),
				"billNo":     created.BillNo,
				"status":     "draft_awaiting_human_confirm",
				"confirmUrl": confirmURL,
				"message":    "已生成手工需求草稿，请前往 Web 端「AI 草稿箱」核对确认",
			}, nil
		},
	))
}
