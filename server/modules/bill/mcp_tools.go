package bill

import (
	"context"
	"encoding/json"

	mcpapi "base-admin/modules/mcp/api"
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
	MaxHops  int    `json:"maxHops,omitempty" desc:"最大追溯跳数，默认 6，最大 10"`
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

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. 只读查询 Tool：erp.bill.trace（S0，金额字段按 S2 脱敏）
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bill.trace",
		"查询任意 ERP 单据的上下游全链路追溯关系图（如 OPP -> SO -> MO -> PR -> PO -> GRN -> SOT）",
		PermTraceView,
		ext.RiskRead,
		func(ctx context.Context, in traceToolIn) (any, error) {
			uid, err := uuid.Parse(in.BillID)
			if err != nil {
				return nil, httpx.BadRequest("billId 必须是合法 UUID")
			}
			maxHops := in.MaxHops
			if maxHops <= 0 || maxHops > 10 {
				maxHops = 6
			}
			graph, err := m.svc.Trace(ctx, in.BillType, uid, maxHops)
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
}
