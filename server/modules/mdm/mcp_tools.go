package mdm

import (
	"context"
	"encoding/json"
	"strings"

	mcpapi "base-admin/modules/mcp/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/internal/service"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func clampMCPPageSize(n int) int {
	if n <= 0 {
		return 20
	}
	if n > 50 {
		return 50
	}
	return n
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. erp.item.search（S0，强制分页上限 50）
	type itemSearchIn struct {
		Keyword  string `json:"keyword,omitempty" desc:"物料编码/名称/规格/型号/条码关键词"`
		ItemType string `json:"itemType,omitempty" desc:"物料属性：raw/semi/finished/goods/service"`
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	type itemSummary struct {
		ID           string `json:"id"`
		ItemCode     string `json:"itemCode"`
		ItemName     string `json:"itemName"`
		Spec         string `json:"spec"`
		Model        string `json:"model"`
		ItemType     string `json:"itemType"`
		SupplyType   string `json:"supplyType"`
		BaseUnitID   string `json:"baseUnitId"`
		BaseUnitName string `json:"baseUnitName"`
		SafetyStock  string `json:"safetyStock"`
		Status       string `json:"status"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.item.search",
		"按关键词、编码或属性搜索物料档案（返回编码、名称、规格、单位、安全库存等 S0 公开信息，每页最多 50 条）",
		PermItemList,
		ext.RiskRead,
		func(ctx context.Context, in itemSearchIn) (any, error) {
			page := in.Page
			if page < 1 {
				page = 1
			}
			ps := clampMCPPageSize(in.PageSize)
			res, err := m.svc.ListItems(ctx, service.ItemListQuery{
				PageQuery: httpx.PageQuery{Page: page, PageSize: ps},
				Keyword:   in.Keyword,
				ItemType:  in.ItemType,
			})
			if err != nil {
				return nil, err
			}
			list := make([]itemSummary, 0, len(res.List))
			for _, it := range res.List {
				list = append(list, itemSummary{
					ID:           it.ID.String(),
					ItemCode:     it.ItemCode,
					ItemName:     it.ItemName,
					Spec:         it.Spec,
					Model:        it.Model,
					ItemType:     it.ItemType,
					SupplyType:   it.SupplyType,
					BaseUnitID:   it.BaseUnitID.String(),
					BaseUnitName: it.BaseUnitName,
					SafetyStock:  it.SafetyStock.String(),
					Status:       it.Status,
				})
			}
			out := map[string]any{"list": list, "total": res.Total, "page": page, "pageSize": ps}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &out)
			return out, nil
		},
	))

	// 2. erp.bom.get（S0）
	type bomGetIn struct {
		ItemID   string `json:"itemId,omitempty" desc:"成品物料 UUID（与 itemCode 二选一）"`
		ItemCode string `json:"itemCode,omitempty" desc:"成品物料编码（与 itemId 二选一）"`
		PlanQty  string `json:"planQty,omitempty" desc:"展开计算用的计划生产数量，默认 1"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bom.get",
		"查询某成品的默认/已审核 BOM 版本及展开子件用量明细（S0 公开数据）",
		PermBomList,
		ext.RiskRead,
		func(ctx context.Context, in bomGetIn) (any, error) {
			var itemID uuid.UUID
			if strings.TrimSpace(in.ItemID) != "" {
				uid, err := uuid.Parse(strings.TrimSpace(in.ItemID))
				if err != nil {
					return nil, httpx.BadRequest("itemId 格式无效")
				}
				itemID = uid
			} else if strings.TrimSpace(in.ItemCode) != "" {
				res, err := m.svc.ListItems(ctx, service.ItemListQuery{
					PageQuery: httpx.PageQuery{Page: 1, PageSize: 5},
					Keyword:   strings.TrimSpace(in.ItemCode),
				})
				if err != nil {
					return nil, err
				}
				for _, it := range res.List {
					if strings.EqualFold(it.ItemCode, strings.TrimSpace(in.ItemCode)) {
						itemID = it.ID
						break
					}
				}
				if itemID == uuid.Nil {
					return nil, httpx.NotFound("未找到编码对应的物料")
				}
			} else {
				return nil, httpx.BadRequest("itemId 与 itemCode 至少提供一项")
			}

			boms, err := m.svc.ListBoms(ctx, service.BomListQuery{
				PageQuery:    httpx.PageQuery{Page: 1, PageSize: 20},
				ParentItemID: itemID.String(),
			})
			if err != nil {
				return nil, err
			}
			qty := decimal.NewFromInt(1)
			if strings.TrimSpace(in.PlanQty) != "" {
				if parsed, err := decimal.NewFromString(strings.TrimSpace(in.PlanQty)); err == nil && parsed.IsPositive() {
					qty = parsed
				}
			}
			var defaultLines any
			for _, b := range boms.List {
				if b.IsDefault || defaultLines == nil {
					lines, expErr := m.svc.ExplodeBom(ctx, b.ID, qty, mdmapi.BomExplodeOpts{MultiLevel: true})
					if expErr == nil {
						defaultLines = lines
					}
					if b.IsDefault {
						break
					}
				}
			}
			out := map[string]any{
				"itemId":       itemID.String(),
				"bomCount":     boms.Total,
				"boms":         boms.List,
				"explodedPlan": defaultLines,
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &out)
			return out, nil
		},
	))

	// 3. erp.partner.search（S1，永久不含电话/邮箱/银行账号/税号等 S3 敏感信息）
	type partnerSearchIn struct {
		PartnerType string `json:"partnerType" desc:"伙伴类型：supplier（供应商）或 customer（客户）"`
		Keyword     string `json:"keyword,omitempty" desc:"编码/名称/简称关键词"`
		Grade       string `json:"grade,omitempty" desc:"信誉等级筛选：A/B/C/D"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	type partnerSafeRow struct {
		ID       string `json:"id"`
		Code     string `json:"code"`
		Name     string `json:"name"`
		Short    string `json:"shortName"`
		Category string `json:"category"`
		Grade    string `json:"grade"`
		Score    string `json:"score"`
		Status   string `json:"status"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.partner.search",
		"搜索供应商或客户基本信息与信誉等级（S1 脱敏视图，永久不包含手机号/银行账号/税号等 S3 敏感信息）",
		PermSupplierList,
		ext.RiskRead,
		func(ctx context.Context, in partnerSearchIn) (any, error) {
			page := in.Page
			if page < 1 {
				page = 1
			}
			ps := clampMCPPageSize(in.PageSize)
			q := service.PartnerListQuery{
				PageQuery: httpx.PageQuery{Page: page, PageSize: ps},
				Keyword:   in.Keyword,
				Grade:     in.Grade,
			}
			pt := strings.ToLower(strings.TrimSpace(in.PartnerType))
			if pt == "customer" {
				res, err := m.svc.ListCustomers(ctx, q)
				if err != nil {
					return nil, err
				}
				rows := make([]partnerSafeRow, 0, len(res.List))
				for _, c := range res.List {
					rows = append(rows, partnerSafeRow{
						ID:       c.ID.String(),
						Code:     c.CustomerCode,
						Name:     c.CustomerName,
						Short:    c.ShortName,
						Category: c.Category,
						Grade:    c.Grade,
						Score:    c.CreditScore.StringFixed(2),
						Status:   c.Status,
					})
				}
				out := map[string]any{"partnerType": "customer", "list": rows, "total": res.Total, "page": page, "pageSize": ps}
				mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &out)
				return out, nil
			}
			res, err := m.svc.ListSuppliers(ctx, q)
			if err != nil {
				return nil, err
			}
			rows := make([]partnerSafeRow, 0, len(res.List))
			for _, sp := range res.List {
				rows = append(rows, partnerSafeRow{
					ID:       sp.ID.String(),
					Code:     sp.SupplierCode,
					Name:     sp.SupplierName,
					Short:    sp.ShortName,
					Category: sp.Category,
					Grade:    sp.Grade,
					Score:    sp.CreditScore.StringFixed(2),
					Status:   sp.Status,
				})
			}
			out := map[string]any{"partnerType": "supplier", "list": rows, "total": res.Total, "page": page, "pageSize": ps}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &out)
			return out, nil
		},
	))

	// 4. 只读资源：erp://warehouses（当前用户有权访问的仓库列表，经 L4 仓库权限过滤）
	k.Ext.AgentResource.Add(m.Name(), ext.AgentResource{
		URI:         "erp://warehouses",
		Name:        "当前用户有权仓库列表",
		Description: "返回当前登录账号在 L4 仓库权限下可见的启用仓库编码、名称与类型",
		MimeType:    "application/json",
		Perm:        PermWarehouseList,
		Read: func(ctx context.Context) (string, error) {
			whs, err := m.svc.ListWarehouses(ctx, "", "", "active", true)
			if err != nil {
				return "", err
			}
			type whBrief struct {
				ID     string `json:"id"`
				Code   string `json:"code"`
				Name   string `json:"name"`
				WhType string `json:"whType"`
			}
			list := make([]whBrief, 0, len(whs))
			for _, w := range whs {
				list = append(list, whBrief{
					ID:     w.ID.String(),
					Code:   w.WhCode,
					Name:   w.WhName,
					WhType: w.WhType,
				})
			}
			b, err := json.Marshal(list)
			return string(b), err
		},
	})
}
