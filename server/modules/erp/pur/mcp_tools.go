package pur

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mcpapi "base-admin/modules/mcp/api"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/modules/erp/pur/internal/service"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func normalizePurMCPPage(page, pageSize int) (int, int) {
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

func parsePurOptUUID(raw, field string) (*uuid.UUID, error) {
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

func parsePurReqUUID(raw, field string) (uuid.UUID, error) {
	uid, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || uid == uuid.Nil {
		return uuid.Nil, httpx.BadRequest(field + " 必须是合法 UUID")
	}
	return uid, nil
}

func parsePurOptDate(raw, field string) (*time.Time, error) {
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

func requirePurPerm(ctx context.Context, perm authz.Perm) error {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil || !sc.HasPerm(perm.Code) || !mcpapi.AllowsPerm(ctx, perm.Code) {
		return httpx.Forbidden("缺少权限：" + perm.Code)
	}
	return nil
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type idIn struct {
		ID string `json:"id" desc:"单据 UUID"`
	}

	// 1. 只读：erp.pur.order_list & order_get（S1，价格字段 S2 脱敏，分页上限 50）
	type purOrderListIn struct {
		Keyword          string `json:"keyword,omitempty" desc:"订单号或备注关键词"`
		SupplierID       string `json:"supplierId,omitempty" desc:"供应商 UUID（可选）"`
		BuyerID          string `json:"buyerId,omitempty" desc:"采购员 UUID（可选）"`
		RequesterKeyword string `json:"requesterKeyword,omitempty" desc:"需求人姓名或账号关键词"`
		DocStatus        string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/rejected/approved/voided"`
		ExecStatus       string `json:"execStatus,omitempty" desc:"执行状态：none/partial/done"`
		Page             int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize         int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.order_list",
		"查询采购订单列表及执行进度（默认 S1 脱敏，仅高权 PAT 且具 erp:field:pur_price 返回金额，每页最多 50 条）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in purOrderListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizePurMCPPage(in.Page, in.PageSize)
			supID, err := parsePurOptUUID(in.SupplierID, "supplierId")
			if err != nil {
				return nil, err
			}
			buyerID, err := parsePurOptUUID(in.BuyerID, "buyerId")
			if err != nil {
				return nil, err
			}
			rows, total, err := m.svc.ListOrders(ctx, purtypes.OrderQuery{
				BillNo:           strings.TrimSpace(in.Keyword),
				SupplierID:       supID,
				BuyerID:          buyerID,
				RequesterKeyword: strings.TrimSpace(in.RequesterKeyword),
				DocStatus:        strings.TrimSpace(in.DocStatus),
				ExecStatus:       strings.TrimSpace(in.ExecStatus),
				Page:             page,
				PageSize:         ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &rows)
			return map[string]any{"list": rows, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.order_get",
		"获取采购订单详情及明细行（价格与金额按 S2 脱敏）",
		PermOrderList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parsePurReqUUID(in.ID, "id")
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

	// 2. 只读：采购申请单 list / get
	type reqListIn struct {
		BillNo           string `json:"billNo,omitempty" desc:"申请单号关键词"`
		ApplicantKeyword string `json:"applicantKeyword,omitempty" desc:"申请人姓名或账号关键词"`
		DocStatus        string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/rejected/approved/voided"`
		ExecStatus       string `json:"execStatus,omitempty" desc:"执行状态：none/partial/done"`
		ExecStage        string `json:"execStage,omitempty" desc:"转单进度阶段：pending_order/partial_ordered/ordered"`
		Page             int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize         int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.requisition_list",
		"分页查询采购申请单列表",
		PermRequisitionList,
		ext.RiskRead,
		func(ctx context.Context, in reqListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizePurMCPPage(in.Page, in.PageSize)
			items, total, err := m.svc.ListRequisitions(ctx, purtypes.RequisitionQuery{
				BillNo:           strings.TrimSpace(in.BillNo),
				ApplicantKeyword: strings.TrimSpace(in.ApplicantKeyword),
				DocStatus:        strings.TrimSpace(in.DocStatus),
				ExecStatus:       strings.TrimSpace(in.ExecStatus),
				ExecStage:        strings.TrimSpace(in.ExecStage),
				Page:             page,
				PageSize:         ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.requisition_get",
		"获取采购申请单详情及明细行",
		PermRequisitionList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parsePurReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetRequisition(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 3. 只读：采购价目表 list / get / best_price / price_candidates
	type priceListIn struct {
		BillNo        string `json:"billNo,omitempty" desc:"价目表编号关键词"`
		Scope         string `json:"scope,omitempty" desc:"适用范围：supplier/general"`
		PriceType     string `json:"priceType,omitempty" desc:"价格类型：purchase/outsource/vmi"`
		SupplierID    string `json:"supplierId,omitempty" desc:"供应商 UUID（可选）"`
		DocStatus     string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		EffectiveDate string `json:"effectiveDate,omitempty" desc:"按日期过滤有效价目 YYYY-MM-DD（可选）"`
		OnlyEffective bool   `json:"onlyEffective,omitempty" desc:"仅查当前有效价目"`
		Page          int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize      int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.price_list_list",
		"分页查询采购价目表列表",
		PermPriceListList,
		ext.RiskRead,
		func(ctx context.Context, in priceListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizePurMCPPage(in.Page, in.PageSize)
			supID, err := parsePurOptUUID(in.SupplierID, "supplierId")
			if err != nil {
				return nil, err
			}
			effDate, err := parsePurOptDate(in.EffectiveDate, "effectiveDate")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListPriceLists(ctx, purtypes.PriceListQuery{
				BillNo:        strings.TrimSpace(in.BillNo),
				Scope:         strings.TrimSpace(in.Scope),
				PriceType:     strings.TrimSpace(in.PriceType),
				SupplierID:    supID,
				DocStatus:     strings.TrimSpace(in.DocStatus),
				EffectiveDate: effDate,
				OnlyEffective: in.OnlyEffective,
				Page:          page,
				PageSize:      ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.price_list_get",
		"获取采购价目表详情与阶梯定价明细",
		PermPriceListList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parsePurReqUUID(in.ID, "id")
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

	type bestPriceIn struct {
		SupplierID string `json:"supplierId" desc:"供应商 UUID"`
		ItemID     string `json:"itemId" desc:"物料 UUID"`
		Qty        string `json:"qty,omitempty" desc:"采购数量，默认 1"`
		BillDate   string `json:"billDate,omitempty" desc:"单据日期 YYYY-MM-DD，默认当天"`
		PriceType  string `json:"priceType,omitempty" desc:"价格类型：purchase/outsource/vmi，默认 purchase"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.best_price",
		"按优先级查询指定供应商与物料的最优采购取价结果（含来源与 S2 价格脱敏）",
		PermPriceListList,
		ext.RiskRead,
		func(ctx context.Context, in bestPriceIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			supID, err := parsePurReqUUID(in.SupplierID, "supplierId")
			if err != nil {
				return nil, err
			}
			itemID, err := parsePurReqUUID(in.ItemID, "itemId")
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
			billDate := time.Now()
			if dt, err := parsePurOptDate(in.BillDate, "billDate"); err != nil {
				return nil, err
			} else if dt != nil {
				billDate = *dt
			}
			pt := strings.TrimSpace(in.PriceType)
			if pt == "" {
				pt = service.PriceTypePurchase
			}
			resp, err := m.svc.LookupBestPriceView(ctx, supID, itemID, qty, billDate, pt)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	type priceCandidateLineIn struct {
		ItemID   string `json:"itemId" desc:"物料 UUID"`
		Qty      string `json:"qty" desc:"采购数量（正数）"`
		BillDate string `json:"billDate,omitempty" desc:"需求日期 YYYY-MM-DD，可选"`
	}
	type priceCandidatesIn struct {
		Lines []priceCandidateLineIn `json:"lines" desc:"待比价的物料行列表（1~50 行）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.price_candidates",
		"批量查询物料全部候选供应商报价及综合评分货比三家推荐结果（每次最多 50 行，价格字段按 S2 脱敏）",
		PermPriceListList,
		ext.RiskRead,
		func(ctx context.Context, in priceCandidatesIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			if len(in.Lines) == 0 {
				return nil, httpx.BadRequest("lines 至少需要 1 行")
			}
			if len(in.Lines) > 50 {
				return nil, httpx.BadRequest("lines 每次最多支持 50 行")
			}
			lines := make([]purapi.PriceCandidateLineReq, 0, len(in.Lines))
			for i, l := range in.Lines {
				itemID, err := parsePurReqUUID(l.ItemID, fmt.Sprintf("lines[%d].itemId", i))
				if err != nil {
					return nil, err
				}
				qty, err := decimal.NewFromString(strings.TrimSpace(l.Qty))
				if err != nil || !qty.IsPositive() {
					return nil, httpx.BadRequest(fmt.Sprintf("lines[%d].qty 必须为正数", i))
				}
				dt, err := parsePurOptDate(l.BillDate, fmt.Sprintf("lines[%d].billDate", i))
				if err != nil {
					return nil, err
				}
				lines = append(lines, purapi.PriceCandidateLineReq{
					ItemID:   itemID,
					Qty:      qty,
					BillDate: dt,
				})
			}
			resp, err := m.svc.PriceCandidates(ctx, purapi.PriceCandidatesReq{Lines: lines})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 4. 只读：采购调价单 list / get
	type priceChangeListIn struct {
		PriceListID     string `json:"priceListId,omitempty" desc:"原价目表 UUID（可选）"`
		PriceListBillNo string `json:"priceListBillNo,omitempty" desc:"原价目表编号（可选）"`
		Scope           string `json:"scope,omitempty" desc:"适用范围：supplier/general（可选）"`
		DocStatus       string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page            int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize        int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.price_change_list",
		"分页查询采购价目变更单列表",
		PermPriceChangeList,
		ext.RiskRead,
		func(ctx context.Context, in priceChangeListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizePurMCPPage(in.Page, in.PageSize)
			plID, err := parsePurOptUUID(in.PriceListID, "priceListId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListPriceChanges(ctx, purtypes.PriceChangeQuery{
				PriceListID:     plID,
				PriceListBillNo: strings.TrimSpace(in.PriceListBillNo),
				Scope:           strings.TrimSpace(in.Scope),
				DocStatus:       strings.TrimSpace(in.DocStatus),
				Page:            page,
				PageSize:        ps,
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.price_change_get",
		"获取采购价目变更单详情",
		PermPriceChangeList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parsePurReqUUID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			resp, err := m.svc.GetPriceChange(ctx, id)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 5. 只读：采购订单变更单 list / get / 行变更下钻
	type orderChangeListIn struct {
		OrderID     string `json:"orderId,omitempty" desc:"原采购订单 UUID（可选）"`
		OrderBillNo string `json:"orderBillNo,omitempty" desc:"原采购订单号（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.order_change_list",
		"分页查询采购订单变更单列表",
		PermOrderChangeList,
		ext.RiskRead,
		func(ctx context.Context, in orderChangeListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizePurMCPPage(in.Page, in.PageSize)
			orderID, err := parsePurOptUUID(in.OrderID, "orderId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListOrderChanges(ctx, purtypes.OrderChangeQuery{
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
		"erp.pur.order_change_get",
		"获取采购订单变更单详情",
		PermOrderChangeList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parsePurReqUUID(in.ID, "id")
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
		SrcType   string `json:"srcType" desc:"来源单据类型：pur_order / pur_requisition / pur_price_list"`
		SrcLineID string `json:"srcLineId" desc:"源明细行 UUID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.line_changes",
		"下钻查询采购订单行、采购申请行或采购价目表行的历史变更记录",
		authz.Perm{},
		ext.RiskRead,
		func(ctx context.Context, in lineChangesIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			srcType := strings.TrimSpace(in.SrcType)
			if srcType == billtype.PurPriceList {
				if err := requirePurPerm(ctx, PermPriceListList); err != nil {
					return nil, err
				}
			} else {
				if err := requirePurPerm(ctx, PermOrderChangeList); err != nil {
					return nil, err
				}
			}
			lineID, err := parsePurReqUUID(in.SrcLineID, "srcLineId")
			if err != nil {
				return nil, err
			}
			items, err := m.svc.ListLineChanges(ctx, srcType, lineID)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			return map[string]any{"items": items, "total": len(items)}, nil
		},
	))

	// 6. 只读：采购入库单 list / get（受 L4 仓库权限与 S2 价格脱敏约束）
	type receiptListIn struct {
		BillNo      string `json:"billNo,omitempty" desc:"入库单号关键词"`
		SupplierID  string `json:"supplierId,omitempty" desc:"供应商 UUID（可选）"`
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		OrderID     string `json:"orderId,omitempty" desc:"关联采购订单 UUID（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.receipt_list",
		"分页查询采购入库单列表（自动应用 L4 仓库权限与价格脱敏）",
		PermReceiptList,
		ext.RiskRead,
		func(ctx context.Context, in receiptListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizePurMCPPage(in.Page, in.PageSize)
			supID, err := parsePurOptUUID(in.SupplierID, "supplierId")
			if err != nil {
				return nil, err
			}
			whID, err := parsePurOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			orderID, err := parsePurOptUUID(in.OrderID, "orderId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListReceipts(ctx, purtypes.ReceiptQuery{
				BillNo:      strings.TrimSpace(in.BillNo),
				SupplierID:  supID,
				WarehouseID: whID,
				OrderID:     orderID,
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
		"erp.pur.receipt_get",
		"获取采购入库单详情（自动校验证明仓库 L4 权限与价格脱敏）",
		PermReceiptList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parsePurReqUUID(in.ID, "id")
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

	// 7. 只读：采购退料单 list / get
	type returnListIn struct {
		BillNo      string `json:"billNo,omitempty" desc:"退料单号关键词"`
		SupplierID  string `json:"supplierId,omitempty" desc:"供应商 UUID（可选）"`
		WarehouseID string `json:"warehouseId,omitempty" desc:"仓库 UUID（可选）"`
		ReceiptID   string `json:"receiptId,omitempty" desc:"关联采购入库单 UUID（可选）"`
		DocStatus   string `json:"docStatus,omitempty" desc:"审批状态（可选）"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.pur.return_list",
		"分页查询采购退料单列表（自动应用 L4 仓库权限与价格脱敏）",
		PermReturnList,
		ext.RiskRead,
		func(ctx context.Context, in returnListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := normalizePurMCPPage(in.Page, in.PageSize)
			supID, err := parsePurOptUUID(in.SupplierID, "supplierId")
			if err != nil {
				return nil, err
			}
			whID, err := parsePurOptUUID(in.WarehouseID, "warehouseId")
			if err != nil {
				return nil, err
			}
			recID, err := parsePurOptUUID(in.ReceiptID, "receiptId")
			if err != nil {
				return nil, err
			}
			items, total, err := m.svc.ListReturns(ctx, purtypes.ReturnQuery{
				BillNo:      strings.TrimSpace(in.BillNo),
				SupplierID:  supID,
				WarehouseID: whID,
				ReceiptID:   recID,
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
		"erp.pur.return_get",
		"获取采购退料单详情",
		PermReturnList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			id, err := parsePurReqUUID(in.ID, "id")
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

	// 8. 写入草稿：erp.pur.create_requisition_draft（RiskWrite，仅落草稿 + 登记 AI 草稿箱）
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
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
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

	// 9. 写入草稿：erp.pur.create_order_draft（RiskWrite，仅落草稿 + 登记 AI 草稿箱）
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
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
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
			items := make([]purtypes.OrderItemReq, 0, len(in.Items))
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
				items = append(items, purtypes.OrderItemReq{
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
			detail, err := m.svc.CreateOrder(ctx, purtypes.SaveOrderReq{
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
