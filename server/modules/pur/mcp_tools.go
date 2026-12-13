package pur

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mcpapi "base-admin/modules/mcp/api"
	purapi "base-admin/modules/pur/api"
	"base-admin/modules/pur/internal/service"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func clampPurMCPPageSize(n int) int {
	if n <= 0 {
		return 20
	}
	if n > 50 {
		return 50
	}
	return n
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. 只读：erp.pur.order_list（S1，价格字段 S2 脱敏，分页上限 50）
	type purOrderListIn struct {
		Keyword    string `json:"keyword,omitempty" desc:"订单号或备注关键词"`
		DocStatus  string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/rejected/approved/voided"`
		ExecStatus string `json:"execStatus,omitempty" desc:"执行状态：none/partial/done"`
		Page       int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize   int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.order_list",
		"查询采购订单列表及执行进度（默认 S1 脱敏，仅高权 PAT 且具 erp:field:pur_price 返回金额，每页最多 50 条）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in purOrderListIn) (any, error) {
			page := in.Page
			if page < 1 {
				page = 1
			}
			ps := clampPurMCPPageSize(in.PageSize)
			rows, total, err := m.svc.ListOrders(ctx, service.OrderQuery{
				BillNo:     in.Keyword,
				DocStatus:  in.DocStatus,
				ExecStatus: in.ExecStatus,
				Page:       page,
				PageSize:   ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &rows)
			return map[string]any{"list": rows, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	// 2. 只读：erp.pur.price_compare_hint（S1/S2）
	type priceCompareHintIn struct {
		ItemID string `json:"itemId" desc:"物料 UUID（必填）"`
		Qty    string `json:"qty,omitempty" desc:"参考采购数量，默认 1"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.price_compare_hint",
		"查询指定物料的候选供应商数量、交期与信誉等级（S2 令牌且具备采购价权限时附带报价区间）",
		PermCompareList,
		ext.RiskRead,
		func(ctx context.Context, in priceCompareHintIn) (any, error) {
			itemID, err := uuid.Parse(strings.TrimSpace(in.ItemID))
			if err != nil {
				return nil, httpx.BadRequest("itemId 必须是合法 UUID")
			}
			qty := decimal.NewFromInt(1)
			if s := strings.TrimSpace(in.Qty); s != "" {
				if v, err := decimal.NewFromString(s); err == nil && v.IsPositive() {
					qty = v
				}
			}
			res, err := m.svc.PriceCandidates(ctx, purapi.PriceCandidatesReq{
				Lines: []purapi.PriceCandidateLineReq{{ItemID: itemID, Qty: qty}},
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), res)
			return res, nil
		},
	))

	// 3. 写入草稿：erp.pur.create_requisition_draft（RiskWrite，仅落草稿 + 登记 AI 草稿箱）
	type prDraftItemIn struct {
		ItemID       string `json:"itemId" desc:"物料 UUID（可先通过 erp.item.search 获取）"`
		Qty          string `json:"qty" desc:"采购数量（正数）"`
		RequiredDate string `json:"requiredDate,omitempty" desc:"需求日期 YYYY-MM-DD"`
		Remark       string `json:"remark,omitempty" desc:"行备注"`
	}
	type createPRDraftIn struct {
		PromptSummary string          `json:"promptSummary,omitempty" desc:"用户原始意图摘要，供人工审核参考"`
		Remark        string          `json:"remark,omitempty" desc:"单据备注"`
		Items         []prDraftItemIn `json:"items" desc:"采购申请明细行（至少 1 行）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.create_requisition_draft",
		"创建采购申请单草稿（source_channel=mcp，doc_status=draft，需人工在 Web 端确认后才可提交）",
		PermRequisitionAdd,
		ext.RiskWrite,
		func(ctx context.Context, in createPRDraftIn) (any, error) {
			if len(in.Items) == 0 {
				return nil, httpx.BadRequest("items 至少需要 1 行")
			}
			lines := make([]purapi.DraftRequisitionLineReq, 0, len(in.Items))
			for i, it := range in.Items {
				itemID, err := uuid.Parse(strings.TrimSpace(it.ItemID))
				if err != nil {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行 itemId 格式无效，请先调用 erp.item.search 确认物料 UUID", i+1))
				}
				qty, err := decimal.NewFromString(strings.TrimSpace(it.Qty))
				if err != nil || !qty.IsPositive() {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行 qty 必须为正数", i+1))
				}
				var reqDate *time.Time
				if s := strings.TrimSpace(it.RequiredDate); s != "" {
					if t, err := time.Parse("2006-01-02", s); err == nil {
						reqDate = &t
					}
				}
				lines = append(lines, purapi.DraftRequisitionLineReq{
					ItemID:       itemID,
					Qty:          qty,
					RequiredDate: reqDate,
					Remark:       it.Remark,
				})
			}
			created, err := m.svc.CreateRequisitionDraft(ctx, purapi.CreateRequisitionDraftReq{
				BillDate:      time.Now(),
				SourceChannel: docstate.ChannelMCP,
				Remark:        in.Remark,
				Lines:         lines,
			})
			if err != nil {
				return nil, err
			}
			confirmURL := "/pur/requisition"
			if m.billSvc != nil {
				_ = m.billSvc.RegisterAIDraft(ctx, billapi.AIDraftInput{
					BillType:      billtype.PurRequisition,
					BillID:        created.BillID,
					BillNo:        created.BillNo,
					Title:         fmt.Sprintf("采购申请草稿 %s（共 %d 行）", created.BillNo, len(lines)),
					ToolName:      "erp.pur.create_requisition_draft",
					PromptSummary: in.PromptSummary,
					ConfirmURL:    confirmURL,
				})
			}
			return map[string]any{
				"billType":   billtype.PurRequisition,
				"billId":     created.BillID.String(),
				"billNo":     created.BillNo,
				"status":     "draft_awaiting_human_confirm",
				"confirmUrl": confirmURL,
				"message":    "已生成采购申请草稿，请前往 Web 端「AI 草稿箱」核对并确认后再提交审批",
			}, nil
		},
	))

	// 4. 写入草稿：erp.pur.create_order_draft（RiskWrite，仅落草稿 + 登记 AI 草稿箱）
	type poDraftItemIn struct {
		ItemID  string `json:"itemId" desc:"物料 UUID"`
		UnitID  string `json:"unitId" desc:"单位 UUID（可用物料基本单位 baseUnitId）"`
		Qty     string `json:"qty" desc:"采购数量（正数）"`
		Price   string `json:"price,omitempty" desc:"含税单价（可选，留空自动套用价目表）"`
		TaxRate string `json:"taxRate,omitempty" desc:"税率百分比，默认 13"`
		Remark  string `json:"remark,omitempty" desc:"行备注"`
	}
	type createPODraftIn struct {
		SupplierID    string          `json:"supplierId" desc:"供应商 UUID（可先通过 erp.partner.search 获取）"`
		WarehouseID   string          `json:"warehouseId,omitempty" desc:"收货仓库 UUID"`
		ExpectedDate  string          `json:"expectedDate,omitempty" desc:"预计交期 YYYY-MM-DD"`
		PromptSummary string          `json:"promptSummary,omitempty" desc:"用户意图摘要"`
		Remark        string          `json:"remark,omitempty" desc:"备注"`
		Items         []poDraftItemIn `json:"items" desc:"采购订单明细（至少 1 行）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.create_order_draft",
		"创建采购订单草稿（source_channel=mcp，doc_status=draft，需人工在 Web 端确认后才可提交）",
		PermOrderAdd,
		ext.RiskWrite,
		func(ctx context.Context, in createPODraftIn) (any, error) {
			supID, err := uuid.Parse(strings.TrimSpace(in.SupplierID))
			if err != nil {
				return nil, httpx.BadRequest("supplierId 格式无效，请先通过 erp.partner.search 查询供应商 UUID")
			}
			if len(in.Items) == 0 {
				return nil, httpx.BadRequest("items 至少需要 1 行")
			}
			var whID *uuid.UUID
			if s := strings.TrimSpace(in.WarehouseID); s != "" {
				if uid, err := uuid.Parse(s); err == nil {
					whID = &uid
				}
			}
			var expDate *time.Time
			if s := strings.TrimSpace(in.ExpectedDate); s != "" {
				if t, err := time.Parse("2006-01-02", s); err == nil {
					expDate = &t
				}
			}
			items := make([]service.OrderItemReq, 0, len(in.Items))
			for i, it := range in.Items {
				itemID, err := uuid.Parse(strings.TrimSpace(it.ItemID))
				if err != nil {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行 itemId 格式无效", i+1))
				}
				unitID, err := uuid.Parse(strings.TrimSpace(it.UnitID))
				if err != nil {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行 unitId 格式无效", i+1))
				}
				qty, err := decimal.NewFromString(strings.TrimSpace(it.Qty))
				if err != nil || !qty.IsPositive() {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行 qty 必须为正数", i+1))
				}
				taxRate := decimal.NewFromInt(13)
				if s := strings.TrimSpace(it.TaxRate); s != "" {
					if v, err := decimal.NewFromString(s); err == nil {
						taxRate = v
					}
				}
				var priceWithTax decimal.Decimal
				if s := strings.TrimSpace(it.Price); s != "" {
					if v, err := decimal.NewFromString(s); err == nil && v.IsPositive() {
						priceWithTax = v
					}
				}
				items = append(items, service.OrderItemReq{
					ItemID:       itemID,
					UnitID:       unitID,
					Qty:          qty,
					PriceWithTax: priceWithTax,
					TaxRate:      taxRate,
					WarehouseID:  whID,
					ExpectedDate: expDate,
					Remark:       it.Remark,
				})
			}
			taxIncl := true
			detail, err := m.svc.CreateOrder(ctx, service.SaveOrderReq{
				BillDate:      time.Now(),
				SupplierID:    supID,
				WarehouseID:   whID,
				TaxIncluded:   &taxIncl,
				ExpectedDate:  expDate,
				SourceChannel: docstate.ChannelMCP,
				Remark:        in.Remark,
				Items:         items,
			})
			if err != nil {
				return nil, err
			}
			confirmURL := "/pur/order"
			if m.billSvc != nil {
				_ = m.billSvc.RegisterAIDraft(ctx, billapi.AIDraftInput{
					BillType:      billtype.PurOrder,
					BillID:        detail.ID,
					BillNo:        detail.BillNo,
					Title:         fmt.Sprintf("采购订单草稿 %s（共 %d 行）", detail.BillNo, len(items)),
					ToolName:      "erp.pur.create_order_draft",
					PromptSummary: in.PromptSummary,
					ConfirmURL:    confirmURL,
				})
			}
			return map[string]any{
				"billType":   billtype.PurOrder,
				"billId":     detail.ID.String(),
				"billNo":     detail.BillNo,
				"status":     "draft_awaiting_human_confirm",
				"confirmUrl": confirmURL,
				"message":    "已生成采购订单草稿，请前往 Web 端「AI 草稿箱」核对价格与任务预览后再确认提交",
			}, nil
		},
	))
}
