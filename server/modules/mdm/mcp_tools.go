package mdm

import (
	"context"
	"encoding/json"
	"strings"

	mcpapi "base-admin/modules/mcp/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/internal/service"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func clampMCPPage(page, pageSize int) (int, int) {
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

func requirePartnerPerm(ctx context.Context, perm authz.Perm) error {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil || !sc.HasPerm(perm.Code) || !mcpapi.AllowsPerm(ctx, perm.Code) {
		return httpx.Forbidden("缺少权限：" + perm.Code)
	}
	return nil
}

func slicePage[T any](items []T, page, pageSize int) ([]T, int) {
	total := len(items)
	start := (page - 1) * pageSize
	if start >= total {
		return []T{}, total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return items[start:end], total
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. erp.item.search（S0，强制分页上限 50）
	type itemSearchIn struct {
		Keyword    string `json:"keyword,omitempty" desc:"物料编码/名称/规格/型号/条码关键词"`
		CategoryID string `json:"categoryId,omitempty" desc:"物料分类 UUID，可选"`
		ItemType   string `json:"itemType,omitempty" desc:"物料属性：raw/semi/finished/goods/service"`
		SupplyType string `json:"supplyType,omitempty" desc:"供应属性：buy/make/outsource，可选"`
		Status     string `json:"status,omitempty" desc:"状态过滤：active/inactive，可选"`
		Page       int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize   int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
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
		NeedInspect  bool   `json:"needInspect"`
		SafetyStock  string `json:"safetyStock"`
		Status       string `json:"status"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.item.search",
		"按关键词、编码或属性搜索物料档案（返回编码、名称、规格、单位、安全库存等 S0 公开信息，每页最多 50 条）",
		PermItemList,
		ext.RiskRead,
		func(ctx context.Context, in itemSearchIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := clampMCPPage(in.Page, in.PageSize)
			res, err := m.svc.ListItems(ctx, service.ItemListQuery{
				PageQuery:  httpx.PageQuery{Page: page, PageSize: ps},
				Keyword:    strings.TrimSpace(in.Keyword),
				CategoryID: strings.TrimSpace(in.CategoryID),
				ItemType:   strings.TrimSpace(in.ItemType),
				SupplyType: strings.TrimSpace(in.SupplyType),
				Status:     strings.TrimSpace(in.Status),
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
					NeedInspect:  it.NeedInspect,
					SafetyStock:  it.SafetyStock.String(),
					Status:       it.Status,
				})
			}
			out := map[string]any{"list": list, "total": res.Total, "page": page, "pageSize": ps}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &out)
			return out, nil
		},
	))

	// 2. erp.item.get（物料详情，价格相关字段按 S2 脱敏）
	type idIn struct {
		ID string `json:"id" desc:"记录 UUID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.item.get",
		"按物料 UUID 获取物料完整档案（含多单位换算、参考采购/销售价按 S2 脱敏）",
		PermItemList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			uid, err := uuid.Parse(strings.TrimSpace(in.ID))
			if err != nil {
				return nil, httpx.BadRequest("id 必须是合法 UUID")
			}
			resp, err := m.svc.GetItemDetail(ctx, uid)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 3. erp.bom.get（S0）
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
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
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

	// 4. erp.bom.list（BOM 清单分页查询）
	type bomListIn struct {
		Keyword      string `json:"keyword,omitempty" desc:"BOM 编码/名称/母件关键词"`
		ParentItemID string `json:"parentItemId,omitempty" desc:"母件物料 UUID，可选"`
		BomType      string `json:"bomType,omitempty" desc:"BOM 类型：standard/engineering/customer/trial，可选"`
		DocStatus    string `json:"docStatus,omitempty" desc:"审批状态：draft/pending/approved 等，可选"`
		IsDefault    string `json:"isDefault,omitempty" desc:"是否默认版本：true/false，可选"`
		Page         int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize     int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bom.list",
		"分页查询 BOM 清单列表（支持按母件、类型、状态筛选，每页最多 50 条）",
		PermBomList,
		ext.RiskRead,
		func(ctx context.Context, in bomListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := clampMCPPage(in.Page, in.PageSize)
			res, err := m.svc.ListBoms(ctx, service.BomListQuery{
				PageQuery:    httpx.PageQuery{Page: page, PageSize: ps},
				Keyword:      strings.TrimSpace(in.Keyword),
				ParentItemID: strings.TrimSpace(in.ParentItemID),
				BomType:      strings.TrimSpace(in.BomType),
				DocStatus:    strings.TrimSpace(in.DocStatus),
				IsDefault:    strings.TrimSpace(in.IsDefault),
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &res)
			return res, nil
		},
	))

	// 5. erp.bom.where_used（子件反查母件）
	type whereUsedIn struct {
		ChildItemID string `json:"childItemId" desc:"子件物料 UUID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bom.where_used",
		"按子件物料 UUID 反查使用了该物料的所有父级 BOM 列表",
		PermBomList,
		ext.RiskRead,
		func(ctx context.Context, in whereUsedIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			uid, err := uuid.Parse(strings.TrimSpace(in.ChildItemID))
			if err != nil {
				return nil, httpx.BadRequest("childItemId 必须是合法 UUID")
			}
			items, err := m.svc.WhereUsed(ctx, uid)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"items": items}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &out)
			return out, nil
		},
	))

	// 6. erp.bom.compare（多版本 BOM 差异对比）
	type bomCompareIn struct {
		BomIDs []string `json:"bomIds" desc:"参与对比的 BOM UUID 列表（至少 2 个，最多 5 个）"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.bom.compare",
		"对比多个 BOM 版本的子件结构与用量差异",
		PermBomList,
		ext.RiskRead,
		func(ctx context.Context, in bomCompareIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			if len(in.BomIDs) < 2 {
				return nil, httpx.BadRequest("bomIds 至少需要提供 2 个 UUID")
			}
			if len(in.BomIDs) > 5 {
				return nil, httpx.BadRequest("bomIds 每次最多对比 5 个版本")
			}
			ids := make([]uuid.UUID, 0, len(in.BomIDs))
			for _, raw := range in.BomIDs {
				uid, err := uuid.Parse(strings.TrimSpace(raw))
				if err != nil {
					return nil, httpx.BadRequest("bomIds 包含无效 UUID：" + raw)
				}
				ids = append(ids, uid)
			}
			res, err := m.svc.CompareBoms(ctx, ids)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), res)
			return res, nil
		},
	))

	// 7. erp.partner.search（双权限门控：customer 需 mdm:customer:list，supplier 需 mdm:supplier:list）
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
		authz.Perm{},
		ext.RiskRead,
		func(ctx context.Context, in partnerSearchIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			pt := strings.ToLower(strings.TrimSpace(in.PartnerType))
			if pt == "" {
				pt = "supplier"
			}
			if pt != "customer" && pt != "supplier" {
				return nil, httpx.BadRequest("partnerType 仅支持 supplier 或 customer")
			}
			if pt == "customer" {
				if err := requirePartnerPerm(ctx, PermCustomerList); err != nil {
					return nil, err
				}
			} else {
				if err := requirePartnerPerm(ctx, PermSupplierList); err != nil {
					return nil, err
				}
			}
			page, ps := clampMCPPage(in.Page, in.PageSize)
			q := service.PartnerListQuery{
				PageQuery: httpx.PageQuery{Page: page, PageSize: ps},
				Keyword:   strings.TrimSpace(in.Keyword),
				Grade:     strings.TrimSpace(in.Grade),
			}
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

	// 8. 供应商/客户显式列表与详情（自动经 mask.ApplyMCP 剥离 S3 字段）
	type partnerListIn struct {
		Keyword  string `json:"keyword,omitempty" desc:"编码/名称/简称关键词"`
		Grade    string `json:"grade,omitempty" desc:"信誉等级筛选：A/B/C/D"`
		Category string `json:"category,omitempty" desc:"往来分类筛选"`
		Status   string `json:"status,omitempty" desc:"状态筛选：active/inactive"`
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.supplier_list",
		"分页查询供应商档案列表（自动剥离电话/邮箱/税号/银行账号等 S3 敏感字段）",
		PermSupplierList,
		ext.RiskRead,
		func(ctx context.Context, in partnerListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := clampMCPPage(in.Page, in.PageSize)
			res, err := m.svc.ListSuppliers(ctx, service.PartnerListQuery{
				PageQuery: httpx.PageQuery{Page: page, PageSize: ps},
				Keyword:   strings.TrimSpace(in.Keyword),
				Grade:     strings.TrimSpace(in.Grade),
				Category:  strings.TrimSpace(in.Category),
				Status:    strings.TrimSpace(in.Status),
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &res)
			return res, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.supplier_get",
		"按供应商 UUID 获取供应商详情（含付款条件/交期等 S0-S2 信息，永久剥离 S3 敏感字段）",
		PermSupplierList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			uid, err := uuid.Parse(strings.TrimSpace(in.ID))
			if err != nil {
				return nil, httpx.BadRequest("id 必须是合法 UUID")
			}
			resp, err := m.svc.GetSupplierDetail(ctx, uid)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.customer_list",
		"分页查询客户档案列表（自动剥离电话/邮箱/税号/银行账号等 S3 敏感字段）",
		PermCustomerList,
		ext.RiskRead,
		func(ctx context.Context, in partnerListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			page, ps := clampMCPPage(in.Page, in.PageSize)
			res, err := m.svc.ListCustomers(ctx, service.PartnerListQuery{
				PageQuery: httpx.PageQuery{Page: page, PageSize: ps},
				Keyword:   strings.TrimSpace(in.Keyword),
				Grade:     strings.TrimSpace(in.Grade),
				Category:  strings.TrimSpace(in.Category),
				Status:    strings.TrimSpace(in.Status),
			})
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &res)
			return res, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.customer_get",
		"按客户 UUID 获取客户详情（含信用额度/价格等级等，永久剥离 S3 敏感字段）",
		PermCustomerList,
		ext.RiskRead,
		func(ctx context.Context, in idIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			uid, err := uuid.Parse(strings.TrimSpace(in.ID))
			if err != nil {
				return nil, httpx.BadRequest("id 必须是合法 UUID")
			}
			resp, err := m.svc.GetCustomerDetail(ctx, uid)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), resp)
			return resp, nil
		},
	))

	// 9. 基础主数据只读查询：物料分类、单位、税率、币种、付款条件
	type categoryListIn struct {
		Keyword string `json:"keyword,omitempty" desc:"分类编码或名称关键词"`
		Flat    bool   `json:"flat,omitempty" desc:"是否平铺返回，默认按树形返回"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.category_list",
		"查询物料分类列表（默认树形返回，可传 flat=true 平铺）",
		PermCategoryList,
		ext.RiskRead,
		func(ctx context.Context, in categoryListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListCategories(ctx, strings.TrimSpace(in.Keyword), in.Flat)
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items}, nil
		},
	))

	type baseMasterListIn struct {
		Keyword  string `json:"keyword,omitempty" desc:"编码或名称关键词"`
		Status   string `json:"status,omitempty" desc:"状态过滤：active/inactive"`
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.unit_list",
		"查询计量单位主数据列表",
		PermUnitList,
		ext.RiskRead,
		func(ctx context.Context, in baseMasterListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListUnits(ctx, strings.TrimSpace(in.Keyword), strings.TrimSpace(in.Status))
			if err != nil {
				return nil, err
			}
			page, ps := clampMCPPage(in.Page, in.PageSize)
			sliced, total := slicePage(items, page, ps)
			return map[string]any{"items": sliced, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.tax_rate_list",
		"查询税率主数据列表",
		PermTaxRateList,
		ext.RiskRead,
		func(ctx context.Context, in baseMasterListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListTaxRates(ctx, strings.TrimSpace(in.Keyword), strings.TrimSpace(in.Status))
			if err != nil {
				return nil, err
			}
			page, ps := clampMCPPage(in.Page, in.PageSize)
			sliced, total := slicePage(items, page, ps)
			return map[string]any{"items": sliced, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.currency_list",
		"查询币种与汇率主数据列表",
		PermCurrencyList,
		ext.RiskRead,
		func(ctx context.Context, in baseMasterListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListCurrencies(ctx, strings.TrimSpace(in.Keyword), strings.TrimSpace(in.Status))
			if err != nil {
				return nil, err
			}
			page, ps := clampMCPPage(in.Page, in.PageSize)
			sliced, total := slicePage(items, page, ps)
			return map[string]any{"items": sliced, "total": total, "page": page, "pageSize": ps}, nil
		},
	))
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.payment_term_list",
		"查询付款/收款条件主数据列表",
		PermPaymentTermList,
		ext.RiskRead,
		func(ctx context.Context, in baseMasterListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListPaymentTerms(ctx, strings.TrimSpace(in.Keyword), strings.TrimSpace(in.Status))
			if err != nil {
				return nil, err
			}
			page, ps := clampMCPPage(in.Page, in.PageSize)
			sliced, total := slicePage(items, page, ps)
			return map[string]any{"items": sliced, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	// 10. 仓库与库位只读查询（受 L4 仓库数据权限约束）
	type warehouseListIn struct {
		Keyword  string `json:"keyword,omitempty" desc:"仓库编码或名称关键词"`
		WhType   string `json:"whType,omitempty" desc:"仓库类型过滤"`
		Status   string `json:"status,omitempty" desc:"状态过滤：active/inactive"`
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.warehouse_list",
		"查询当前用户 L4 权限范围内可见的仓库列表",
		PermWarehouseList,
		ext.RiskRead,
		func(ctx context.Context, in warehouseListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			items, err := m.svc.ListWarehouses(ctx, strings.TrimSpace(in.Keyword), strings.TrimSpace(in.WhType), strings.TrimSpace(in.Status), true)
			if err != nil {
				return nil, err
			}
			mask.ApplyMCP(ctx, mcpapi.MaxSensitivity(ctx), &items)
			page, ps := clampMCPPage(in.Page, in.PageSize)
			sliced, total := slicePage(items, page, ps)
			return map[string]any{"items": sliced, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	type locationListIn struct {
		WarehouseID string `json:"warehouseId,omitempty" desc:"所属仓库 UUID，可选"`
		Keyword     string `json:"keyword,omitempty" desc:"库位编码或名称关键词"`
		Zone        string `json:"zone,omitempty" desc:"库区过滤"`
		Status      string `json:"status,omitempty" desc:"状态过滤：active/inactive"`
		Page        int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize    int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"erp.mdm.location_list",
		"查询当前用户 L4 权限范围内的库位列表",
		PermLocationList,
		ext.RiskRead,
		func(ctx context.Context, in locationListIn) (any, error) {
			ctx = mask.WithMCP(ctx, mcpapi.MaxSensitivity(ctx))
			var whID *uuid.UUID
			if s := strings.TrimSpace(in.WarehouseID); s != "" {
				uid, err := uuid.Parse(s)
				if err != nil {
					return nil, httpx.BadRequest("warehouseId 必须是合法 UUID")
				}
				whID = &uid
			}
			scope, err := m.svc.UserWarehouses(ctx)
			if err != nil {
				return nil, err
			}
			allowed := make(map[uuid.UUID]struct{}, len(scope.WarehouseIDs))
			for _, wid := range scope.WarehouseIDs {
				allowed[wid] = struct{}{}
			}
			if !scope.All && whID != nil {
				if _, ok := allowed[*whID]; !ok {
					return nil, httpx.Forbidden("无权访问该仓库的库位")
				}
			}
			locs, err := m.svc.ListLocations(ctx, whID, strings.TrimSpace(in.Keyword), strings.TrimSpace(in.Zone), strings.TrimSpace(in.Status))
			if err != nil {
				return nil, err
			}
			if !scope.All {
				filtered := locs[:0]
				for _, loc := range locs {
					if _, ok := allowed[loc.WarehouseID]; ok {
						filtered = append(filtered, loc)
					}
				}
				locs = filtered
			}
			page, ps := clampMCPPage(in.Page, in.PageSize)
			sliced, total := slicePage(locs, page, ps)
			return map[string]any{"items": sliced, "total": total, "page": page, "pageSize": ps}, nil
		},
	))

	// 11. 只读资源：erp://warehouses（当前用户有权访问的仓库列表，经 L4 仓库权限过滤）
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
