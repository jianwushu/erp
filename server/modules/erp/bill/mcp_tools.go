package bill

import (
	"context"
	"encoding/json"
	"strings"

	mcpapi "base-admin/modules/mcp/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
)

type traceToolIn struct {
	BillType string `json:"billType" desc:"单据类型编码，例如 pur_order / sal_order / mfg_order"`
	BillID   string `json:"billId" desc:"单据 UUID"`
	MaxHops  int    `json:"maxHops,omitempty" desc:"最大追溯跳数，默认 10，最大 12"`
}

type traceNodeSafe struct {
	Key          string  `json:"key"`
	BillType     string  `json:"billType"`
	BillTypeName string  `json:"billTypeName"`
	BillID       string  `json:"billId"`
	BillNo       string  `json:"billNo"`
	DocStatus    string  `json:"docStatus"`
	BillDate     string  `json:"billDate"`
	Amount       *string `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	IsCenter     bool    `json:"isCenter"`
}

type reconcileListIn struct {
	Status      string `json:"status,omitempty" desc:"对账状态过滤，可选"`
	TriggerType string `json:"triggerType,omitempty" desc:"触发方式过滤，可选"`
	Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
	PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，默认 20，最大 50"`
}

type reconcileGetIn struct {
	ID string `json:"id" desc:"对账日志 ID"`
}

type docLogListIn struct {
	BillType string `json:"billType,omitempty" desc:"单据类型编码，可选"`
	BillID   string `json:"billId,omitempty" desc:"单据 UUID，可选"`
	Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
	PageSize int    `json:"pageSize,omitempty" desc:"每页条数，默认 20，最大 50"`
}

type aiDraftListIn struct {
	Status   string `json:"status,omitempty" desc:"草稿状态过滤，可选"`
	BillType string `json:"billType,omitempty" desc:"单据类型编码，可选"`
	Keyword  string `json:"keyword,omitempty" desc:"关键词过滤，可选"`
	Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
	PageSize int    `json:"pageSize,omitempty" desc:"每页条数，默认 20，最大 50"`
}

type paramListIn struct {
	Module string `json:"module,omitempty" desc:"所属模块前缀过滤，例如 pur / sal / inv / mfg，可选"`
}

type codeRuleListIn struct {
	Keyword string `json:"keyword,omitempty" desc:"单号规则编码或名称关键词，可选"`
}

type convertRuleListIn struct {
	SourceType string `json:"sourceType,omitempty" desc:"源单据类型，可选"`
	TargetType string `json:"targetType,omitempty" desc:"目标单据类型，可选"`
}

func clampPage(page, pageSize int) (int, int) {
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

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. 只读查询 Tool：erp.bill.trace（S0，金额字段按 S2 脱敏）
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.trace",
		"查询任意 ERP 单据的上下游全链路追溯关系图（如 OPP -> SO -> MO -> PR -> PO -> GRN -> SOT）",
		PermTraceView,
		ext.RiskRead,
		func(ctx context.Context, in traceToolIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			uid, err := uuid.Parse(strings.TrimSpace(in.BillID))
			if err != nil {
				return nil, httpx.BadRequest("billId 必须是合法 UUID")
			}
			maxHops := in.MaxHops
			if maxHops <= 0 {
				maxHops = 10
			} else if maxHops > 12 {
				maxHops = 12
			}
			graph, err := m.svc.Trace(ctx, strings.TrimSpace(in.BillType), uid, maxHops)
			if err != nil {
				return nil, err
			}
			nodes := make([]traceNodeSafe, 0, len(graph.Nodes))
			for _, n := range graph.Nodes {
				var amt *string
				if n.AmountWithTax != "" {
					v := n.AmountWithTax
					amt = &v
				}
				nodes = append(nodes, traceNodeSafe{
					Key:          n.Key,
					BillType:     n.BillType,
					BillTypeName: n.BillTypeName,
					BillID:       n.BillID,
					BillNo:       n.BillNo,
					DocStatus:    n.DocStatus,
					BillDate:     n.BillDate,
					Amount:       amt,
					IsCenter:     n.IsCenter,
				})
			}
			resp := struct {
				Nodes []traceNodeSafe `json:"nodes"`
				Edges any             `json:"edges"`
			}{
				Nodes: nodes,
				Edges: graph.Edges,
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &resp)
			return resp, nil
		},
	))

	// 2. 只读资源：erp://dicts/all（返回 ERP 核心编码字典，帮助 LLM 准确填码）
	k.Ext.AgentResource.Add(m.Name(), ext.AgentResource{
		URI:         "erp://dicts/all",
		Name:        "ERP 核心业务编码字典",
		Description: "包含全部单据类型（bill_type）、审批状态（doc_status）、执行状态（exec_status）与来源渠道编码",
		MimeType:    "application/json",
		Read: func(_ context.Context) (string, error) {
			payload := map[string]any{
				"billTypes": billtype.All(),
				"docStatus": []string{docstate.Draft, docstate.Pending, docstate.Rejected, docstate.Approved, docstate.Voided},
				"execStatus": []string{docstate.ExecNone, docstate.ExecPartial, docstate.ExecDone},
				"sourceChannels": []string{
					docstate.ChannelManual, docstate.ChannelPush, docstate.ChannelImport, docstate.ChannelMCP, docstate.ChannelSystem,
				},
			}
			b, err := json.Marshal(payload)
			return string(b), err
		},
	})

	// 3. 只读查询：ERP 工作台汇总看板
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.dashboard",
		"查询 ERP 首页工作台汇总指标（库存/采购/销售待办与关键经营指标，受字段权限与敏感度脱敏约束）",
		PermDashboardView,
		ext.RiskRead,
		func(ctx context.Context, _ struct{}) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			summary, err := m.svc.GetDashboard(ctx)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), summary)
			return summary, nil
		},
	))

	// 4. 只读查询：业务对账结果列表
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.reconcile_list",
		"分页查询单据与库存数据一致性对账报告列表",
		PermReconcileList,
		ext.RiskRead,
		func(ctx context.Context, in reconcileListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, pageSize := clampPage(in.Page, in.PageSize)
			items, total, err := m.svc.ListReconcileLogs(ctx, strings.TrimSpace(in.Status), strings.TrimSpace(in.TriggerType), page, pageSize)
			if err != nil {
				return nil, err
			}
			resp := map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &resp)
			return resp, nil
		},
	))

	// 5. 只读查询：单条对账报告详情
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.reconcile_get",
		"按对账日志 ID 获取详细对账报告与异常明细",
		PermReconcileList,
		ext.RiskRead,
		func(ctx context.Context, in reconcileGetIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id := strings.TrimSpace(in.ID)
			if id == "" {
				return nil, httpx.BadRequest("id 不能为空")
			}
			report, err := m.svc.GetReconcileLog(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), report)
			return report, nil
		},
	))

	// 6. 只读查询：单据操作与流转审计日志
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.doc_log_list",
		"分页查询单据提交、审批、作废、推单等审计日志",
		PermDocLogList,
		ext.RiskRead,
		func(ctx context.Context, in docLogListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, pageSize := clampPage(in.Page, in.PageSize)
			var billID *uuid.UUID
			if s := strings.TrimSpace(in.BillID); s != "" {
				uid, err := uuid.Parse(s)
				if err != nil {
					return nil, httpx.BadRequest("billId 必须是合法 UUID")
				}
				billID = &uid
			}
			items, total, err := m.svc.ListDocLogs(ctx, strings.TrimSpace(in.BillType), billID, page, pageSize)
			if err != nil {
				return nil, err
			}
			resp := map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &resp)
			return resp, nil
		},
	))

	// 7. 只读查询：AI 单据草稿列表
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.ai_draft_list",
		"分页查询 AI 识别或自然语言生成的单据草稿列表",
		PermAIDraftList,
		ext.RiskRead,
		func(ctx context.Context, in aiDraftListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, pageSize := clampPage(in.Page, in.PageSize)
			items, total, err := m.svc.ListAIDrafts(ctx, strings.TrimSpace(in.Status), strings.TrimSpace(in.BillType), strings.TrimSpace(in.Keyword), page, pageSize)
			if err != nil {
				return nil, err
			}
			resp := map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &resp)
			return resp, nil
		},
	))

	// 8. 只读查询：ERP 全局业务参数列表
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.param_list",
		"查询 ERP 各业务模块的系统参数配置列表",
		PermParamList,
		ext.RiskRead,
		func(ctx context.Context, in paramListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListParams(ctx, strings.TrimSpace(in.Module))
			if err != nil {
				return nil, err
			}
			resp := map[string]any{"items": items}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &resp)
			return resp, nil
		},
	))

	// 9. 只读查询：单据编号规则列表
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.code_rule_list",
		"查询单据自动编号规则配置列表",
		PermCodeRuleList,
		ext.RiskRead,
		func(ctx context.Context, in codeRuleListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListCodeRules(ctx, strings.TrimSpace(in.Keyword))
			if err != nil {
				return nil, err
			}
			resp := map[string]any{"items": items}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &resp)
			return resp, nil
		},
	))

	// 10. 只读查询：单据转换推单规则列表
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.convert_rule_list",
		"查询上下游单据转换（推单）映射规则列表",
		PermConvertRuleList,
		ext.RiskRead,
		func(ctx context.Context, in convertRuleListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListConvertRules(ctx, strings.TrimSpace(in.SourceType), strings.TrimSpace(in.TargetType))
			if err != nil {
				return nil, err
			}
			resp := map[string]any{"items": items}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &resp)
			return resp, nil
		},
	))

	// 11. 只读查询：单据类型编码表（公开基础元数据）
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.types",
		"获取全部 ERP 单据类型编码、中文名称与所属模块元数据",
		authz.Perm{},
		ext.RiskRead,
		func(_ context.Context, _ struct{}) (any, error) {
			return map[string]any{"items": billtype.All()}, nil
		},
	))
}
