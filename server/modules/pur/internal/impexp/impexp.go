package impexp

import (
	"context"
	"fmt"
	"strings"
	"time"

	impexpapi "base-admin/modules/impexp/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/pur/internal/service"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Perms 由上层 pur.Module 传入导入导出权限码，避免循环引用。
type Perms struct {
	PriceListImport authz.Perm
	PriceListExport authz.Perm
	OrderImport     authz.Perm
	OrderExport     authz.Perm
}

// Register 向 impexp 中台注册 pur.price_list 与 pur.order 导入导出 Provider。
func Register(reg impexpapi.Registry, svc *service.Service, perms Perms) {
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
// pur.price_list 导入导出 Provider
// ============================================================================

type priceListProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *priceListProvider) Key() string            { return "pur.price_list" }
func (p *priceListProvider) Name() string           { return "采购价目表" }
func (p *priceListProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *priceListProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *priceListProvider) TemplateColumns() []impexpapi.ColumnDef {
	return []impexpapi.ColumnDef{
		{Key: "supplierId", Title: "供应商ID", Required: true, IsHeader: true, Width: 36},
		{Key: "currencyCode", Title: "币种", Example: "CNY", IsHeader: true, Width: 10},
		{Key: "effectiveFrom", Title: "生效日期", Example: "2026-01-01", IsHeader: true, Width: 14},
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "ITM-001", Width: 18},
		{Key: "minQty", Title: "起订量", Example: "1", Width: 12},
		{Key: "price", Title: "未税单价", Required: true, Example: "100.00", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "taxRate", Title: "税率(%)", Example: "13", Width: 10},
		{Key: "leadTimeDays", Title: "交期(天)", Example: "7", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *priceListProvider) ValidateAndImport(ctx context.Context, rows []impexpapi.Row, opts impexpapi.ImportOpts) (*impexpapi.ImportResult, error) {
	res := &impexpapi.ImportResult{TotalRows: len(rows)}

	type docGroup struct {
		supplierID    uuid.UUID
		currencyCode  string
		effectiveFrom time.Time
		rowNums       []int
		items         []service.PriceListItemReq
	}
	groupOrder := make([]string, 0)
	groups := make(map[string]*docGroup)
	itemCache := make(map[string]*mdmapi.ItemInfo)
	mdmSvc := p.svc.MDM()

	for _, r := range rows {
		supID, err := uuid.Parse(strings.TrimSpace(r.Values["supplierId"]))
		if err != nil {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "supplierId", Message: "供应商ID格式无效"})
			continue
		}
		effFrom := time.Now().Truncate(24 * time.Hour)
		if rawDate := strings.TrimSpace(r.Values["effectiveFrom"]); rawDate != "" {
			parsed, err := time.Parse("2006-01-02", rawDate)
			if err != nil {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "effectiveFrom", Message: "生效日期格式须为 YYYY-MM-DD"})
				continue
			}
			effFrom = parsed
		}
		itemCode := strings.TrimSpace(r.Values["itemCode"])
		if itemCode == "" {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料编码不能为空"})
			continue
		}
		itemInfo, cached := itemCache[itemCode]
		if !cached {
			if mdmSvc == nil {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "MDM 服务未初始化"})
				continue
			}
			it, err := mdmSvc.GetItemByCode(ctx, itemCode)
			if err != nil || it == nil {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料不存在: " + itemCode})
				continue
			}
			itemCache[itemCode] = it
			itemInfo = it
		}
		price, err := decimal.NewFromString(strings.TrimSpace(r.Values["price"]))
		if err != nil || !price.IsPositive() {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "price", Message: "未税单价必须大于 0"})
			continue
		}
		minQty := decimal.Zero
		if raw := strings.TrimSpace(r.Values["minQty"]); raw != "" {
			if v, err := decimal.NewFromString(raw); err == nil && !v.IsNegative() {
				minQty = v
			}
		}
		taxRate := decimal.NewFromInt(13)
		if raw := strings.TrimSpace(r.Values["taxRate"]); raw != "" {
			if v, err := decimal.NewFromString(raw); err == nil && !v.IsNegative() {
				taxRate = v
			}
		}
		leadDays := 0
		if raw := strings.TrimSpace(r.Values["leadTimeDays"]); raw != "" {
			_, _ = fmt.Sscanf(raw, "%d", &leadDays)
		}

		cur := strings.ToUpper(strings.TrimSpace(r.Values["currencyCode"]))
		if cur == "" {
			cur = "CNY"
		}
		gk := strings.TrimSpace(r.GroupKey)
		if gk == "" {
			gk = fmt.Sprintf("%s|%s|%s", supID.String(), cur, effFrom.Format("2006-01-02"))
		}
		g, exists := groups[gk]
		if !exists {
			g = &docGroup{supplierID: supID, currencyCode: cur, effectiveFrom: effFrom}
			groups[gk] = g
			groupOrder = append(groupOrder, gk)
		}
		g.rowNums = append(g.rowNums, r.RowNum)
		g.items = append(g.items, service.PriceListItemReq{
			ItemID:       itemInfo.ID,
			UnitID:       itemInfo.BaseUnitID,
			MinQty:       minQty,
			Price:        price,
			TaxRate:      taxRate,
			LeadTimeDays: leadDays,
			Remark:       strings.TrimSpace(r.Values["remark"]),
		})
	}

	res.TotalDocs = len(groupOrder)
	res.FailedRows = len(res.Errors)
	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.SuccessRows = res.TotalRows - res.FailedRows
		return res, nil
	}

	taxIncl := false
	for _, gk := range groupOrder {
		g := groups[gk]
		_, err := p.svc.CreatePriceList(ctx, service.SavePriceListReq{
			SupplierID:    g.supplierID,
			CurrencyCode:  g.currencyCode,
			TaxIncluded:   &taxIncl,
			EffectiveFrom: g.effectiveFrom,
			Remark:        "Excel 批量导入采购价目表",
			Items:         g.items,
		})
		if err != nil {
			for _, rn := range g.rowNums {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: rn, Message: err.Error()})
			}
			res.FailedRows += len(g.rowNums)
			continue
		}
		res.SuccessRows += len(g.rowNums)
	}
	return res, nil
}

func (p *priceListProvider) Export(ctx context.Context, query map[string]any, w impexpapi.RowWriter) error {
	db := pgdb.DB(ctx).Model(&model.PurPriceList{})
	if query != nil {
		if rawStatus, ok := query["docStatus"]; ok && rawStatus != nil {
			if st := strings.TrimSpace(fmt.Sprint(rawStatus)); st != "" {
				db = db.Where("doc_status = ?", st)
			}
		}
	}
	var docs []model.PurPriceList
	if err := db.Order("created_at DESC").Find(&docs).Error; err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}
	docMap := make(map[uuid.UUID]model.PurPriceList, len(docs))
	docIDs := make([]uuid.UUID, 0, len(docs))
	for _, d := range docs {
		docMap[d.ID] = d
		docIDs = append(docIDs, d.ID)
	}
	var items []model.PurPriceListItem
	if err := pgdb.DB(ctx).Where("price_list_id IN ?", docIDs).Order("price_list_id ASC, line_no ASC").Find(&items).Error; err != nil {
		return err
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if mdmSvc := p.svc.MDM(); mdmSvc != nil && len(itemIDs) > 0 {
		if m, err := mdmSvc.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
	}

	canSeePrice := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeePrice = sc.HasPerm(mask.PermPurPrice)
	}
	for _, it := range items {
		d := docMap[it.PriceListID]
		var priceVal any = ""
		if canSeePrice {
			priceVal = it.Price.String()
		}
		if err := w.WriteRow([]any{
			d.SupplierID.String(),
			d.CurrencyCode,
			d.EffectiveFrom.Format("2006-01-02"),
			itemMap[it.ItemID].ItemCode,
			it.MinQty.String(),
			priceVal,
			it.TaxRate.String(),
			it.LeadTimeDays,
			it.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================================
// pur.order 采购订单导入导出 Provider
// ============================================================================

type orderProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *orderProvider) Key() string            { return "pur.order" }
func (p *orderProvider) Name() string           { return "采购订单" }
func (p *orderProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *orderProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *orderProvider) TemplateColumns() []impexpapi.ColumnDef {
	return []impexpapi.ColumnDef{
		{Key: "supplierId", Title: "供应商ID", Required: true, IsHeader: true, Width: 36},
		{Key: "billDate", Title: "单据日期", Example: "2026-12-12", IsHeader: true, Width: 14},
		{Key: "currencyCode", Title: "币种", Example: "CNY", IsHeader: true, Width: 10},
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "ITM-001", Width: 18},
		{Key: "qty", Title: "采购数量", Required: true, Example: "100", Width: 14},
		{Key: "price", Title: "未税单价", Example: "50.00", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "taxRate", Title: "税率(%)", Example: "13", Width: 10},
		{Key: "amountWithTax", Title: "含税金额", Example: "5650.00", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *orderProvider) ValidateAndImport(ctx context.Context, rows []impexpapi.Row, opts impexpapi.ImportOpts) (*impexpapi.ImportResult, error) {
	res := &impexpapi.ImportResult{TotalRows: len(rows)}

	type docGroup struct {
		supplierID   uuid.UUID
		billDate     time.Time
		currencyCode string
		rowNums      []int
		items        []service.OrderItemReq
	}
	groupOrder := make([]string, 0)
	groups := make(map[string]*docGroup)
	itemCache := make(map[string]*mdmapi.ItemInfo)
	mdmSvc := p.svc.MDM()

	for _, r := range rows {
		supID, err := uuid.Parse(strings.TrimSpace(r.Values["supplierId"]))
		if err != nil {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "supplierId", Message: "供应商ID格式无效"})
			continue
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if rawDate := strings.TrimSpace(r.Values["billDate"]); rawDate != "" {
			parsed, err := time.Parse("2006-01-02", rawDate)
			if err != nil {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "billDate", Message: "单据日期格式须为 YYYY-MM-DD"})
				continue
			}
			billDate = parsed
		}
		itemCode := strings.TrimSpace(r.Values["itemCode"])
		if itemCode == "" {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料编码不能为空"})
			continue
		}
		itemInfo, cached := itemCache[itemCode]
		if !cached {
			if mdmSvc == nil {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "MDM 服务未初始化"})
				continue
			}
			it, err := mdmSvc.GetItemByCode(ctx, itemCode)
			if err != nil || it == nil {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料不存在: " + itemCode})
				continue
			}
			itemCache[itemCode] = it
			itemInfo = it
		}
		qty, err := decimal.NewFromString(strings.TrimSpace(r.Values["qty"]))
		if err != nil || !qty.IsPositive() {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "qty", Message: "采购数量必须大于 0"})
			continue
		}
		price := decimal.Zero
		if raw := strings.TrimSpace(r.Values["price"]); raw != "" {
			v, err := decimal.NewFromString(raw)
			if err != nil || v.IsNegative() {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "price", Message: "未税单价不能为负"})
				continue
			}
			price = v
		}
		taxRate := decimal.NewFromInt(13)
		if raw := strings.TrimSpace(r.Values["taxRate"]); raw != "" {
			if v, err := decimal.NewFromString(raw); err == nil && !v.IsNegative() {
				taxRate = v
			}
		}

		cur := strings.ToUpper(strings.TrimSpace(r.Values["currencyCode"]))
		if cur == "" {
			cur = "CNY"
		}
		gk := strings.TrimSpace(r.GroupKey)
		if gk == "" {
			gk = fmt.Sprintf("%s|%s|%s", supID.String(), cur, billDate.Format("2006-01-02"))
		}
		g, exists := groups[gk]
		if !exists {
			g = &docGroup{supplierID: supID, billDate: billDate, currencyCode: cur}
			groups[gk] = g
			groupOrder = append(groupOrder, gk)
		}
		g.rowNums = append(g.rowNums, r.RowNum)
		g.items = append(g.items, service.OrderItemReq{
			ItemID:  itemInfo.ID,
			UnitID:  itemInfo.BaseUnitID,
			Qty:     qty,
			Price:   price,
			TaxRate: taxRate,
			Remark:  strings.TrimSpace(r.Values["remark"]),
		})
	}

	res.TotalDocs = len(groupOrder)
	res.FailedRows = len(res.Errors)
	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.SuccessRows = res.TotalRows - res.FailedRows
		return res, nil
	}

	taxIncl := false
	for _, gk := range groupOrder {
		g := groups[gk]
		_, err := p.svc.CreateOrder(ctx, service.SaveOrderReq{
			BillDate:      g.billDate,
			SupplierID:    g.supplierID,
			CurrencyCode:  g.currencyCode,
			TaxIncluded:   &taxIncl,
			SourceChannel: docstate.ChannelImport,
			Remark:        "Excel 批量导入采购订单",
			Items:         g.items,
		})
		if err != nil {
			for _, rn := range g.rowNums {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: rn, Message: err.Error()})
			}
			res.FailedRows += len(g.rowNums)
			continue
		}
		res.SuccessRows += len(g.rowNums)
	}
	return res, nil
}

func (p *orderProvider) Export(ctx context.Context, query map[string]any, w impexpapi.RowWriter) error {
	db := pgdb.DB(ctx).Model(&model.PurOrder{})
	if query != nil {
		if rawStatus, ok := query["docStatus"]; ok && rawStatus != nil {
			if st := strings.TrimSpace(fmt.Sprint(rawStatus)); st != "" {
				db = db.Where("doc_status = ?", st)
			}
		}
	}
	var docs []model.PurOrder
	if err := db.Order("bill_date DESC, created_at DESC").Find(&docs).Error; err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}
	docMap := make(map[uuid.UUID]model.PurOrder, len(docs))
	docIDs := make([]uuid.UUID, 0, len(docs))
	for _, d := range docs {
		docMap[d.ID] = d
		docIDs = append(docIDs, d.ID)
	}
	var items []model.PurOrderItem
	if err := pgdb.DB(ctx).Where("order_id IN ?", docIDs).Order("order_id ASC, line_no ASC").Find(&items).Error; err != nil {
		return err
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if mdmSvc := p.svc.MDM(); mdmSvc != nil && len(itemIDs) > 0 {
		if m, err := mdmSvc.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
	}

	canSeePrice := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeePrice = sc.HasPerm(mask.PermPurPrice)
	}
	for _, it := range items {
		d := docMap[it.OrderID]
		var priceVal, amtTaxVal any = "", ""
		if canSeePrice {
			priceVal = it.Price.String()
			amtTaxVal = it.AmountWithTax.StringFixed(2)
		}
		if err := w.WriteRow([]any{
			d.SupplierID.String(),
			d.BillDate.Format("2006-01-02"),
			d.CurrencyCode,
			itemMap[it.ItemID].ItemCode,
			it.Qty.String(),
			priceVal,
			it.TaxRate.String(),
			amtTaxVal,
			it.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}
