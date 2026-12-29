package sal

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mcpapi "base-admin/modules/mcp/api"
	salapi "base-admin/modules/erp/sal/api"
	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func normalizeSalMCPPage(page, pageSize int) (int, int) {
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

func parseSalOptUUID(raw, field string) (*uuid.UUID, error) {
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

func parseSalReqUUID(raw, field string) (uuid.UUID, error) {
	uid, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || uid == uuid.Nil {
		return uuid.Nil, httpx.BadRequest(field + " 必须是合法 UUID")
	}
	return uid, nil
}

func parseSalOptDate(raw, field string) (*time.Time, error) {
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

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type idIn struct {
		ID string `json:"id" desc:"单据 UUID"`
	}

	// 1. 只读：erp.sal.order_list / order_get / order_stock（S1，价格/毛利 S2 脱敏）
	type salOrderListIn struct {
		BillNo     string `json:"billNo,omitempty" desc:"销售订单号关键词"`
		CustomerID string `json:"customerId,omitempty" desc:"客户 UUID（可选）"`
		OwnerID    string `json:"ownerId,omitempty" desc:"业务员 UUID（可选）"`
		DeptID     string `json:"deptId,omitempty" desc:"销售部门 UUID（可选）"`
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
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeSalMCPPage(in.Page, in.PageSize)
			custID, err := parseSalOptUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			ownerID, err := parseSalOptUUID(in.OwnerID, "ownerId")
			if err != nil {
				return nil, err
			}
			deptID, err := parseSalOptUUID(in.DeptID, "deptId")
			if err != nil {
				return nil, err
			}
			rows, total, err := m.svc.ListOrders(ctx, saltypes.OrderFilter{
				BillNo:     strings.TrimSpace(in.BillNo),
				CustomerID: custID,
				OwnerID:    ownerID,
				DeptID:     deptID,
				DocStatus:  strings.TrimSpace(in.DocStatus),
				ExecStatus: strings.TrimSpace(in.ExecStatus),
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
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.order_get",
		"获取销售订单详情及明细行（价格/毛利按 S2 脱敏）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseSalReqUUID(in.ID, "id")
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

	type orderStockIn struct {
		ItemID      string `json:"itemId" desc:"物料 UUID"`
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.order_stock",
		"销售下单前查询指定物料在 L4 授权仓库下的可用库存参考量",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in orderStockIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			itemID, err := parseSalReqUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			whID, err := parseSalOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			var whUID uuid.UUID
			if whID != nil {
				whUID = *whID
			}
			resp, err := m.svc.LookupOrderStock(ctx, itemID, whUID)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 2. 只读：销售价目表 list / get / price_lookup & 客户历史售价
	type salPriceListIn struct {
		BillNo     string `json:"billNo,omitempty" desc:"价目表编号关键词"`
		CustomerID string `json:"customerId,omitempty" desc:"客户 UUID（可选）"`
		PriceLevel string `json:"priceLevel,omitempty" desc:"客户价格等级（可选）"`
		DocStatus  string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page       int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize   int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.price_list_list",
		"分页查询销售价目表列表",
		PermPriceListList,
		ext.RiskRead,
		func(ctx context.Context, in salPriceListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeSalMCPPage(in.Page, in.PageSize)
			custID, err := parseSalOptUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListPriceLists(ctx, saltypes.PriceListFilter{
				BillNo:     strings.TrimSpace(in.BillNo),
				CustomerID: custID,
				PriceLevel: strings.TrimSpace(in.PriceLevel),
				DocStatus:  strings.TrimSpace(in.DocStatus),
				Page:       page,
				PageSize:   ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.price_list_get",
		"获取销售价目表详情与销售底价/阶梯价明细（价格按 S2 脱敏）",
		PermPriceListList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseSalReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetPriceList(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	type priceLookupIn struct {
		CustomerID string `json:"customerId" desc:"客户 UUID"`
		ItemID     string `json:"itemId" desc:"物料 UUID"`
		Qty        string `json:"qty,omitempty" desc:"销售数量，默认 1"`
		BillDate   string `json:"billDate,omitempty" desc:"单据日期 YYYY-MM-DD（可选）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.price_lookup",
		"按 4 级优先级查询客户+物料销售取价与最低限价底价（价格按 S2 脱敏）",
		PermPriceListList,
		ext.RiskRead,
		func(ctx context.Context, in priceLookupIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			custID, err := parseSalReqUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			itemID, err := parseSalReqUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			qty := decimal.NewFromInt(1)
			if s := strings.TrimSpace(in.Qty); s != "" {
				parsed, err := decimal.NewFromString(s)
				if err != nil || !parsed.IsPositive() {
					return nil, httpx.BadRequest("qty 必须为正数")
				}
				qty = parsed
			}
			dt, err := parseSalOptDate(in.BillDate, "billDate")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.LookupPrice(ctx, salapi.PriceLookupReq{
				CustomerID: custID,
				ItemID:     itemID,
				Qty:        qty,
				BillDate:   dt,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	type historyPricesIn struct {
		CustomerID string `json:"customerId" desc:"客户 UUID"`
		ItemID     string `json:"itemId" desc:"物料 UUID"`
		Limit      int    `json:"limit,omitempty" desc:"返回条数，默认 20，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.history_prices",
		"查询指定客户对某物料的历史销售成交价记录（价格按 S2 脱敏）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in historyPricesIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			custID, err := parseSalReqUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			itemID, err := parseSalReqUUID(in.ItemID, "itemId")
			if err != nil {
				return nil, err
			}
			_, limit := normalizeSalMCPPage(1, in.Limit)
			items, err := m.svc.CustomerHistoryPrices(ctx, custID, itemID, limit)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items}, nil
		},
	))

	// 3. 只读：销售报价单 list / get
	type quotationListIn struct {
		BillNo     string `json:"billNo,omitempty" desc:"报价单号关键词"`
		CustomerID string `json:"customerId,omitempty" desc:"客户 UUID（可选）"`
		DocStatus  string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page       int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize   int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.quotation_list",
		"分页查询销售报价单列表",
		PermQuotationList,
		ext.RiskRead,
		func(ctx context.Context, in quotationListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeSalMCPPage(in.Page, in.PageSize)
			custID, err := parseSalOptUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListQuotations(ctx, saltypes.QuotationFilter{
				BillNo:     strings.TrimSpace(in.BillNo),
				CustomerID: custID,
				DocStatus:  strings.TrimSpace(in.DocStatus),
				Page:       page,
				PageSize:   ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.quotation_get",
		"获取销售报价单详情",
		PermQuotationList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseSalReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetQuotation(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 4. 只读：销售订单变更 list / get / line_changes
	type orderChangeListIn struct {
		OrderID     string `json:"orderId,omitempty" desc:"原销售订单 UUID（可选）"`
		OrderBillNo string `json:"orderBillNo,omitempty" desc:"原销售订单号（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.order_change_list",
		"分页查询销售订单变更单列表",
		PermOrderChangeList,
		ext.RiskRead,
		func(ctx context.Context, in orderChangeListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeSalMCPPage(in.Page, in.PageSize)
			orderID, err := parseSalOptUUID(in.OrderID, "orderId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListOrderChanges(ctx, saltypes.OrderChangeQuery{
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
		"erp.sal.order_change_get",
		"获取销售订单变更单详情",
		PermOrderChangeList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseSalReqUUID(in.ID, "id")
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

	type lineChangesIn struct {
		SrcType   string `json:"srcType,omitempty" desc:"来源单据类型，默认 sal_order"`
		SrcLineID string `json:"srcLineId" desc:"销售订单明细行 UUID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.line_changes",
		"下钻查询销售订单行的历史变更记录",
		PermOrderChangeList,
		ext.RiskRead,
		func(ctx context.Context, in lineChangesIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			lineID, err := parseSalReqUUID(in.SrcLineID, "srcLineId")
			if err != nil {
				return nil, err
			}
			srcType := strings.TrimSpace(in.SrcType)
			if srcType == "" {
				srcType = billtype.SalOrder
			}
			items, err := m.svc.ListLineChanges(ctx, srcType, lineID)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": len(items)}, nil
		},
	))

	// 5. 只读：销售出库单 list / get（含 L4 仓库权限校验）
	type outboundListIn struct {
		BillNo      string `json:"billNo,omitempty" desc:"出库单号关键词"`
		CustomerID  string `json:"customerId,omitempty" desc:"客户 UUID（可选）"`
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.outbound_list",
		"分页查询销售出库单列表（自动应用 L4 仓库权限与价格脱敏）",
		PermOutboundList,
		ext.RiskRead,
		func(ctx context.Context, in outboundListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeSalMCPPage(in.Page, in.PageSize)
			custID, err := parseSalOptUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			whID, err := parseSalOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListOutbounds(ctx, saltypes.OutboundFilter{
				BillNo:      strings.TrimSpace(in.BillNo),
				CustomerID:  custID,
				WarehouseID: whID,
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
		"erp.sal.outbound_get",
		"获取销售出库单详情（含 L4 仓库权限校验与成本/价格脱敏）",
		PermOutboundList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseSalReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetOutbound(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 6. 只读：发运物流记录 list / get（收件地址与电话按 S3 脱敏）
	type shipmentListIn struct {
		Keyword    string `json:"keyword,omitempty" desc:"发运单号/快递单号关键词"`
		CustomerID string `json:"customerId,omitempty" desc:"客户 UUID（可选）"`
		OutboundID string `json:"outboundId,omitempty" desc:"关联销售出库单 UUID（可选）"`
		ShipStatus string `json:"shipStatus,omitempty" desc:"发运状态（可选）"`
		Page       int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize   int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.shipment_list",
		"分页查询销售物流发运单列表（自动剥离收件人电话/详细地址等 S3 信息）",
		PermShipmentList,
		ext.RiskRead,
		func(ctx context.Context, in shipmentListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeSalMCPPage(in.Page, in.PageSize)
			custID, err := parseSalOptUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			obID, err := parseSalOptUUID(in.OutboundID, "outboundId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListShipments(ctx, saltypes.ShipmentFilter{
				Keyword:    strings.TrimSpace(in.Keyword),
				CustomerID: custID,
				OutboundID: obID,
				ShipStatus: strings.TrimSpace(in.ShipStatus),
				Page:       page,
				PageSize:   ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.shipment_get",
		"获取发运单物流详情（自动剥离 S3 个人地址与电话）",
		PermShipmentList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseSalReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetShipment(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 7. 只读：销售退货单 list / get（含 L4 仓库权限校验）
	type salReturnListIn struct {
		BillNo      string `json:"billNo,omitempty" desc:"退货单号关键词"`
		CustomerID  string `json:"customerId,omitempty" desc:"客户 UUID（可选）"`
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		ReturnType  string `json:"returnType,omitempty" desc:"退货类型（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.sal.return_list",
		"分页查询销售退货单列表（自动应用 L4 仓库权限与价格脱敏）",
		PermReturnList,
		ext.RiskRead,
		func(ctx context.Context, in salReturnListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizeSalMCPPage(in.Page, in.PageSize)
			custID, err := parseSalOptUUID(in.CustomerID, "customerId")
			if err != nil {
				return nil, err
			}
			whID, err := parseSalOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListReturns(ctx, saltypes.ReturnFilter{
				BillNo:      strings.TrimSpace(in.BillNo),
				CustomerID:  custID,
				WarehouseID: whID,
				ReturnType:  strings.TrimSpace(in.ReturnType),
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
		"erp.sal.return_get",
		"获取销售退货单详情（含 L4 仓库权限校验与价格脱敏）",
		PermReturnList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parseSalReqUUID(in.ID, "id")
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

	// 8. 写入草稿：erp.sal.create_order_draft（RiskWrite）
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
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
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
			items := make([]saltypes.OrderItemReq, 0, len(in.Items))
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
				items = append(items, saltypes.OrderItemReq{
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
			created, err := m.svc.CreateOrder(ctx, saltypes.SaveOrderReq{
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
