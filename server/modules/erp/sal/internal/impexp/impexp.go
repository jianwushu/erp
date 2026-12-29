package impexp

import (
	"context"
	"fmt"
	"strings"
	"time"

	erpimpexp "base-admin/pkg/appkit/impexp"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/sal/internal/service"
	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/modules/erp/sal/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Perms 由上层 sal.Module 传入导入导出权限码。
type Perms struct {
	PriceListImport authz.Perm
	PriceListExport authz.Perm
	OrderImport     authz.Perm
	OrderExport     authz.Perm
}

// Register 向 impexp 中台注册 sal.price_list 与 sal.order 导入导出 Provider。
func Register(reg erpimpexp.Registry, svc *service.Service, perms Perms) {
	if reg == nil {
		return
	}
	reg.RegisterProvider(&priceListProvider{
		svc:        svc,
		importPerm: perms.PriceListImport,
		exportPerm: perms.PriceListExport,
	})
	reg.RegisterProvider(&orderProvider{
		svc:        svc,
		importPerm: perms.OrderImport,
		exportPerm: perms.OrderExport,
	})
}

// ============================================================================
// sal.price_list 导入导出 Provider
// ============================================================================

type priceListProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *priceListProvider) Key() string            { return "sal.price_list" }
func (p *priceListProvider) Name() string           { return "销售价目表" }
func (p *priceListProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *priceListProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *priceListProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "name", Title: "价目表名称", Example: "VIP标准价目表", IsHeader: true, Width: 20},
		{Key: "customerId", Title: "客户ID(可选)", IsHeader: true, Width: 36},
		{Key: "priceLevel", Title: "客户等级(可选)", Example: "VIP", IsHeader: true, Width: 14},
		{Key: "currencyCode", Title: "币种", Example: "CNY", IsHeader: true, Width: 10},
		{Key: "effectiveFrom", Title: "生效日期", Example: "2026-01-01", IsHeader: true, Width: 14},
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "ITM-001", Width: 18},
		{Key: "minQty", Title: "起订量", Example: "1", Width: 12},
		{Key: "price", Title: "未税售价", Required: true, Example: "150.00", Width: 14, MaskPerm: mask.PermSalPrice},
		{Key: "floorPrice", Title: "未税底价", Example: "120.00", Width: 14, MaskPerm: mask.PermSalPrice},
		{Key: "taxRate", Title: "税率(%)", Example: "13", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *priceListProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows)}
	type docGroup struct {
		name          string
		customerID    *uuid.UUID
		priceLevel    string
		currencyCode  string
		effectiveFrom time.Time
		rowNums       []int
		items         []saltypes.PriceListItemReq
	}
	groupOrder := make([]string, 0)
	groups := make(map[string]*docGroup)
	itemCache := make(map[string]*mdmapi.ItemInfo)
	mdmSvc := p.svc.MDM()

	for _, r := range rows {
		var custID *uuid.UUID
		if raw := strings.TrimSpace(r.Values["customerId"]); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "customerId", Message: "客户ID格式无效"})
				continue
			}
			custID = &id
		}
		priceLevel := strings.TrimSpace(r.Values["priceLevel"])
		if custID == nil && priceLevel == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "priceLevel", Message: "客户ID与客户等级至少填写一项"})
			continue
		}
		effFrom := time.Now().Truncate(24 * time.Hour)
		if rawDate := strings.TrimSpace(r.Values["effectiveFrom"]); rawDate != "" {
			parsed, err := time.Parse("2006-01-02", rawDate)
			if err != nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "effectiveFrom", Message: "生效日期格式须为 YYYY-MM-DD"})
				continue
			}
			effFrom = parsed
		}
		itemCode := strings.TrimSpace(r.Values["itemCode"])
		itemInfo, ok := itemCache[itemCode]
		if !ok {
			if mdmSvc == nil || itemCode == "" {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料编码无效"})
				continue
			}
			it, err := mdmSvc.GetItemByCode(ctx, itemCode)
			if err != nil || it == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料不存在: " + itemCode})
				continue
			}
			itemInfo = it
			itemCache[itemCode] = it
		}
		price, err := decimal.NewFromString(strings.TrimSpace(r.Values["price"]))
		if err != nil || !price.IsPositive() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "price", Message: "未税售价必须大于 0"})
			continue
		}
		floorPrice := decimal.Zero
		if raw := strings.TrimSpace(r.Values["floorPrice"]); raw != "" {
			if v, err := decimal.NewFromString(raw); err == nil && !v.IsNegative() {
				floorPrice = v
			}
		}
		minQty := decimal.NewFromInt(1)
		if raw := strings.TrimSpace(r.Values["minQty"]); raw != "" {
			if v, err := decimal.NewFromString(raw); err == nil && v.IsPositive() {
				minQty = v
			}
		}
		taxRate := decimal.NewFromInt(13)
		if raw := strings.TrimSpace(r.Values["taxRate"]); raw != "" {
			if v, err := decimal.NewFromString(raw); err == nil && !v.IsNegative() {
				taxRate = v
			}
		}
		cur := strings.TrimSpace(r.Values["currencyCode"])
		if cur == "" {
			cur = "CNY"
		}
		custKey := ""
		if custID != nil {
			custKey = custID.String()
		}
		gKey := fmt.Sprintf("%s|%s|%s|%s", custKey, priceLevel, cur, effFrom.Format("2006-01-02"))
		g, exists := groups[gKey]
		if !exists {
			g = &docGroup{
				name:          strings.TrimSpace(r.Values["name"]),
				customerID:    custID,
				priceLevel:    priceLevel,
				currencyCode:  cur,
				effectiveFrom: effFrom,
			}
			groups[gKey] = g
			groupOrder = append(groupOrder, gKey)
		}
		g.rowNums = append(g.rowNums, r.RowNum)
		g.items = append(g.items, saltypes.PriceListItemReq{
			ItemID:     itemInfo.ID,
			UnitID:     itemInfo.BaseUnitID,
			MinQty:     minQty,
			Price:      price,
			FloorPrice: floorPrice,
			TaxRate:    taxRate,
			Remark:     strings.TrimSpace(r.Values["remark"]),
		})
	}

	if opts.DryRun {
		res.FailedRows = len(res.Errors)
		res.SuccessRows = res.TotalRows - res.FailedRows
		return res, nil
	}
	for _, gKey := range groupOrder {
		g := groups[gKey]
		_, err := p.svc.CreatePriceList(ctx, saltypes.SavePriceListReq{
			Name:          g.name,
			CustomerID:    g.customerID,
			PriceLevel:    g.priceLevel,
			CurrencyCode:  g.currencyCode,
			TaxIncluded:   false,
			EffectiveFrom: g.effectiveFrom,
			Items:         g.items,
		})
		if err != nil {
			for _, rn := range g.rowNums {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: rn, Message: err.Error()})
			}
			continue
		}
		res.SuccessRows += len(g.rowNums)
	}
	res.FailedRows = len(res.Errors)
	return res, nil
}

func (p *priceListProvider) Export(ctx context.Context, _ map[string]any, w erpimpexp.RowWriter) error {
	var hdrs []model.SalPriceList
	if err := pgdb.DB(ctx).Preload("Items").Order("created_at DESC").Limit(500).Find(&hdrs).Error; err != nil {
		return err
	}
	itemIDs := make([]uuid.UUID, 0)
	for _, h := range hdrs {
		for _, it := range h.Items {
			itemIDs = append(itemIDs, it.ItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if p.svc.MDM() != nil && len(itemIDs) > 0 {
		itemMap, _ = p.svc.MDM().GetItems(ctx, itemIDs)
	}
	canSeePrice := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeePrice = sc.HasPerm(mask.PermSalPrice)
	}
	for _, h := range hdrs {
		custID := ""
		if h.CustomerID != nil {
			custID = h.CustomerID.String()
		}
		for _, it := range h.Items {
			var priceVal, floorVal any = "", ""
			if canSeePrice {
				priceVal = it.Price.String()
				floorVal = it.FloorPrice.String()
			}
			if err := w.WriteRow([]any{
				h.Name,
				custID,
				h.PriceLevel,
				h.CurrencyCode,
				h.EffectiveFrom.Format("2006-01-02"),
				itemMap[it.ItemID].ItemCode,
				it.MinQty.String(),
				priceVal,
				floorVal,
				it.TaxRate.String(),
				it.Remark,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// ============================================================================
// sal.order 导入导出 Provider（导入固定生成草稿）
// ============================================================================

type orderProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *orderProvider) Key() string            { return "sal.order" }
func (p *orderProvider) Name() string           { return "销售订单" }
func (p *orderProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *orderProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *orderProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "groupKey", Title: "单据分组号", Required: true, Example: "SO-IMP-1", IsHeader: true, Width: 16},
		{Key: "customerId", Title: "客户ID", Required: true, IsHeader: true, Width: 36},
		{Key: "billDate", Title: "订单日期", Example: "2026-12-12", IsHeader: true, Width: 14},
		{Key: "currencyCode", Title: "币种", Example: "CNY", IsHeader: true, Width: 10},
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "ITM-001", Width: 18},
		{Key: "qty", Title: "数量", Required: true, Example: "10", Width: 12},
		{Key: "price", Title: "未税单价", Required: true, Example: "150.00", Width: 14, MaskPerm: mask.PermSalPrice},
		{Key: "taxRate", Title: "税率(%)", Example: "13", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *orderProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows)}
	type soGroup struct {
		customerID   uuid.UUID
		billDate     time.Time
		currencyCode string
		rowNums      []int
		items        []saltypes.OrderItemReq
	}
	groupOrder := make([]string, 0)
	groups := make(map[string]*soGroup)
	itemCache := make(map[string]*mdmapi.ItemInfo)
	mdmSvc := p.svc.MDM()

	for _, r := range rows {
		gk := strings.TrimSpace(r.Values["groupKey"])
		if gk == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "groupKey", Message: "单据分组号不能为空"})
			continue
		}
		custID, err := uuid.Parse(strings.TrimSpace(r.Values["customerId"]))
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "customerId", Message: "客户ID格式无效"})
			continue
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if raw := strings.TrimSpace(r.Values["billDate"]); raw != "" {
			if parsed, err := time.Parse("2006-01-02", raw); err == nil {
				billDate = parsed
			}
		}
		itemCode := strings.TrimSpace(r.Values["itemCode"])
		itemInfo, ok := itemCache[itemCode]
		if !ok {
			if mdmSvc == nil || itemCode == "" {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料编码无效"})
				continue
			}
			it, err := mdmSvc.GetItemByCode(ctx, itemCode)
			if err != nil || it == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料不存在: " + itemCode})
				continue
			}
			itemInfo = it
			itemCache[itemCode] = it
		}
		qty, err := decimal.NewFromString(strings.TrimSpace(r.Values["qty"]))
		if err != nil || !qty.IsPositive() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "qty", Message: "数量必须大于 0"})
			continue
		}
		price, err := decimal.NewFromString(strings.TrimSpace(r.Values["price"]))
		if err != nil || price.IsNegative() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "price", Message: "单价格式错误"})
			continue
		}
		taxRate := decimal.NewFromInt(13)
		if raw := strings.TrimSpace(r.Values["taxRate"]); raw != "" {
			if v, err := decimal.NewFromString(raw); err == nil && !v.IsNegative() {
				taxRate = v
			}
		}
		cur := strings.TrimSpace(r.Values["currencyCode"])
		if cur == "" {
			cur = "CNY"
		}
		g, exists := groups[gk]
		if !exists {
			g = &soGroup{customerID: custID, billDate: billDate, currencyCode: cur}
			groups[gk] = g
			groupOrder = append(groupOrder, gk)
		}
		g.rowNums = append(g.rowNums, r.RowNum)
		g.items = append(g.items, saltypes.OrderItemReq{
			ItemID:  itemInfo.ID,
			UnitID:  itemInfo.BaseUnitID,
			Qty:     qty,
			Price:   price,
			TaxRate: taxRate,
			Remark:  strings.TrimSpace(r.Values["remark"]),
		})
	}
	if opts.DryRun {
		res.FailedRows = len(res.Errors)
		res.SuccessRows = res.TotalRows - res.FailedRows
		return res, nil
	}
	for _, gk := range groupOrder {
		g := groups[gk]
		_, err := p.svc.CreateOrder(ctx, saltypes.SaveOrderReq{
			BillDate:      g.billDate,
			CustomerID:    g.customerID,
			CurrencyCode:  g.currencyCode,
			TaxIncluded:   false,
			SourceChannel: docstate.ChannelImport,
			Items:         g.items,
		})
		if err != nil {
			for _, rn := range g.rowNums {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: rn, Message: err.Error()})
			}
			continue
		}
		res.SuccessRows += len(g.rowNums)
	}
	res.FailedRows = len(res.Errors)
	return res, nil
}

func (p *orderProvider) Export(ctx context.Context, _ map[string]any, w erpimpexp.RowWriter) error {
	var hdrs []model.SalOrder
	if err := service.ApplyOrderDataScope(ctx, pgdb.DB(ctx)).Preload("Items").Order("created_at DESC").Limit(500).Find(&hdrs).Error; err != nil {
		return err
	}
	itemIDs := make([]uuid.UUID, 0)
	for _, h := range hdrs {
		for _, it := range h.Items {
			itemIDs = append(itemIDs, it.ItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if p.svc.MDM() != nil && len(itemIDs) > 0 {
		itemMap, _ = p.svc.MDM().GetItems(ctx, itemIDs)
	}
	canSeePrice := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeePrice = sc.HasPerm(mask.PermSalPrice)
	}
	for _, h := range hdrs {
		for _, it := range h.Items {
			var priceVal any = ""
			if canSeePrice {
				priceVal = it.Price.String()
			}
			if err := w.WriteRow([]any{
				h.BillNo,
				h.CustomerID.String(),
				h.BillDate.Format("2006-01-02"),
				h.CurrencyCode,
				itemMap[it.ItemID].ItemCode,
				it.Qty.String(),
				priceVal,
				it.TaxRate.String(),
				it.Remark,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
