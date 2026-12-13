package sal

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mcpapi "base-admin/modules/mcp/api"
	"base-admin/modules/sal/internal/service"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func clampSalMCPPageSize(n int) int {
	if n <= 0 {
		return 20
	}
	if n > 50 {
		return 50
	}
	return n
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. 只读：erp.sal.order_list（S1，价格/毛利 S2 脱敏，分页上限 50）
	type salOrderListIn struct {
		BillNo     string `json:"billNo,omitempty" desc:"销售订单号关键词"`
		DocStatus  string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/rejected/approved/voided"`
		ExecStatus string `json:"execStatus,omitempty" desc:"执行状态：none/partial/done"`
		Page       int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize   int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.order_list",
		"查询销售订单、发货进度及交期（默认 S1 脱敏，仅高权 PAT 且具价格/毛利权限时返回金额，每页最多 50 条）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in salOrderListIn) (any, error) {
			page := in.Page
			if page < 1 {
				page = 1
			}
			ps := clampSalMCPPageSize(in.PageSize)
			rows, total, err := m.svc.ListOrders(ctx, service.OrderFilter{
				BillNo:     in.BillNo,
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

	// 2. 写入草稿：erp.sal.create_forecast_draft（RiskWrite）
	type forecastItemIn struct {
		ItemID       string `json:"itemId" desc:"物料 UUID"`
		UnitID       string `json:"unitId" desc:"单位 UUID"`
		Qty          string `json:"qty" desc:"预测数量（正数）"`
		ExpectedDate string `json:"expectedDate,omitempty" desc:"预计需求日期 YYYY-MM-DD"`
		Remark       string `json:"remark,omitempty" desc:"行备注"`
	}
	type createForecastIn struct {
		Title         string           `json:"title" desc:"销售计划标题"`
		PeriodType    string           `json:"periodType,omitempty" desc:"周期类型：month（默认）/quarter/week"`
		PeriodStart   string           `json:"periodStart,omitempty" desc:"周期开始日期 YYYY-MM-DD"`
		PeriodEnd     string           `json:"periodEnd,omitempty" desc:"周期结束日期 YYYY-MM-DD"`
		PromptSummary string           `json:"promptSummary,omitempty" desc:"用户意图摘要"`
		Remark        string           `json:"remark,omitempty" desc:"备注"`
		Items         []forecastItemIn `json:"items" desc:"计划明细行（至少 1 行）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.create_forecast_draft",
		"创建销售计划草稿（doc_status=draft，需人工在 Web 端「AI 草稿箱」确认后才可提交）",
		PermForecastAdd,
		ext.RiskWrite,
		func(ctx context.Context, in createForecastIn) (any, error) {
			if len(in.Items) == 0 {
				return nil, httpx.BadRequest("items 至少需要 1 行")
			}
			now := time.Now()
			start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
			end := start.AddDate(0, 1, -1)
			if s := strings.TrimSpace(in.PeriodStart); s != "" {
				if t, err := time.Parse("2006-01-02", s); err == nil {
					start = t
				}
			}
			if s := strings.TrimSpace(in.PeriodEnd); s != "" {
				if t, err := time.Parse("2006-01-02", s); err == nil {
					end = t
				}
			}
			pt := strings.TrimSpace(in.PeriodType)
			if pt == "" {
				pt = "month"
			}
			title := strings.TrimSpace(in.Title)
			if title == "" {
				title = "AI 销售计划草稿"
			}
			items := make([]service.ForecastItemReq, 0, len(in.Items))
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
				var expDate *time.Time
				if s := strings.TrimSpace(it.ExpectedDate); s != "" {
					if t, err := time.Parse("2006-01-02", s); err == nil {
						expDate = &t
					}
				}
				items = append(items, service.ForecastItemReq{
					ItemID:       itemID,
					UnitID:       unitID,
					Qty:          qty,
					TaxRate:      decimal.NewFromInt(13),
					ExpectedDate: expDate,
					Remark:       it.Remark,
				})
			}
			created, err := m.svc.CreateForecast(ctx, service.SaveForecastReq{
				BillDate:    now,
				Title:       title,
				PeriodType:  pt,
				PeriodStart: start,
				PeriodEnd:   end,
				TaxIncluded: true,
				Remark:      in.Remark,
				Items:       items,
			})
			if err != nil {
				return nil, err
			}
			confirmURL := "/sal/forecast"
			if m.billSvc != nil {
				_ = m.billSvc.RegisterAIDraft(ctx, billapi.AIDraftInput{
					BillType:      billtype.SalForecast,
					BillID:        created.ID,
					BillNo:        created.BillNo,
					Title:         fmt.Sprintf("销售计划草稿 %s：%s", created.BillNo, title),
					ToolName:      "erp.sal.create_forecast_draft",
					PromptSummary: in.PromptSummary,
					ConfirmURL:    confirmURL,
				})
			}
			return map[string]any{
				"billType":   billtype.SalForecast,
				"billId":     created.ID.String(),
				"billNo":     created.BillNo,
				"status":     "draft_awaiting_human_confirm",
				"confirmUrl": confirmURL,
				"message":    "已生成销售计划草稿，请前往 Web 端「AI 草稿箱」确认后提交",
			}, nil
		},
	))

	// 3. 写入草稿：erp.sal.create_order_draft（RiskWrite）
	type soDraftItemIn struct {
		ItemID  string `json:"itemId" desc:"物料 UUID"`
		UnitID  string `json:"unitId" desc:"单位 UUID"`
		Qty     string `json:"qty" desc:"销售数量（正数）"`
		Price   string `json:"price,omitempty" desc:"含税单价（可选，留空自动套用客户价目表）"`
		TaxRate string `json:"taxRate,omitempty" desc:"税率百分比，默认 13"`
		Remark  string `json:"remark,omitempty" desc:"行备注"`
	}
	type createSODraftIn struct {
		CustomerID    string          `json:"customerId" desc:"客户 UUID（可先通过 erp.partner.search 获取）"`
		WarehouseID   string          `json:"warehouseId,omitempty" desc:"发货仓库 UUID"`
		ExpectedDate  string          `json:"expectedDate,omitempty" desc:"预计交期 YYYY-MM-DD"`
		PromptSummary string          `json:"promptSummary,omitempty" desc:"用户意图摘要"`
		Remark        string          `json:"remark,omitempty" desc:"备注"`
		Items         []soDraftItemIn `json:"items" desc:"销售订单明细（至少 1 行）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.create_order_draft",
		"创建销售订单草稿（source_channel=mcp，doc_status=draft，需人工核对毛利与信用预览后确认提交）",
		PermOrderAdd,
		ext.RiskWrite,
		func(ctx context.Context, in createSODraftIn) (any, error) {
			custID, err := uuid.Parse(strings.TrimSpace(in.CustomerID))
			if err != nil {
				return nil, httpx.BadRequest("customerId 格式无效，请先通过 erp.partner.search 查询客户 UUID")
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
			created, err := m.svc.CreateOrder(ctx, service.SaveOrderReq{
				BillDate:      time.Now(),
				CustomerID:    custID,
				WarehouseID:   whID,
				TaxIncluded:   true,
				ExpectedDate:  expDate,
				SourceChannel: docstate.ChannelMCP,
				Remark:        in.Remark,
				Items:         items,
			})
			if err != nil {
				return nil, err
			}
			confirmURL := "/sal/order"
			if m.billSvc != nil {
				_ = m.billSvc.RegisterAIDraft(ctx, billapi.AIDraftInput{
					BillType:      billtype.SalOrder,
					BillID:        created.ID,
					BillNo:        created.BillNo,
					Title:         fmt.Sprintf("销售订单草稿 %s（共 %d 行）", created.BillNo, len(items)),
					ToolName:      "erp.sal.create_order_draft",
					PromptSummary: in.PromptSummary,
					ConfirmURL:    confirmURL,
				})
			}
			return map[string]any{
				"billType":   billtype.SalOrder,
				"billId":     created.ID.String(),
				"billNo":     created.BillNo,
				"status":     "draft_awaiting_human_confirm",
				"confirmUrl": confirmURL,
				"message":    "已生成销售订单草稿，请前往 Web 端「AI 草稿箱」核对毛利与信用预览后再确认提交",
			}, nil
		},
	))
}
