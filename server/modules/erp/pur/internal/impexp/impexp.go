package impexp

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"context"
	"fmt"
	"strings"
	"time"

	erpimpexp "base-admin/pkg/appkit/impexp"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/pur/internal/service"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Perms 由上层 pur.Module 传入导入导出权限码，避免循环引用。
type Perms struct {
	PriceListImport authz.Perm
	PriceListExport authz.Perm
	OrderImport     authz.Perm
	OrderExport     authz.Perm
}

// Register 向 impexp 中台注册 pur.price_list、pur.price_list_item 与 pur.order 导入导出 Provider。
func Register(reg erpimpexp.Registry, svc *service.Service, perms Perms) {
	if reg == nil {
		return
	}
	reg.RegisterProvider(&priceListProvider{
		svc:        svc,
		importPerm: perms.PriceListImport,
		exportPerm: perms.PriceListExport,
	})
	reg.RegisterProvider(&priceListItemProvider{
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

var (
	_ erpimpexp.ExportColumnProvider   = (*priceListProvider)(nil)
	_ erpimpexp.ExportFileNameProvider = (*priceListProvider)(nil)
)

func (p *priceListProvider) Key() string            { return "pur.price_list" }
func (p *priceListProvider) Name() string           { return "采购价目表" }
func (p *priceListProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *priceListProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *priceListProvider) ExportFileName(ctx context.Context, query map[string]any) string {
	return resolveSinglePriceListExportName(ctx, query)
}

func (p *priceListProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "scope", Title: "适用范围(supplier/general)", Example: "supplier", IsHeader: true, Width: 22},
		{Key: "supplierId", Title: "供应商ID(通用价目表留空)", IsHeader: true, Width: 36},
		{Key: "name", Title: "价目表名称", Example: "2026年度协议价目表", IsHeader: true, Width: 24},
		{Key: "priceType", Title: "价格类型(purchase/outsource/vmi)", Example: "purchase", IsHeader: true, Width: 26},
		{Key: "isDefault", Title: "是否默认(true/false)", Example: "false", IsHeader: true, Width: 18},
		{Key: "currencyCode", Title: "币种", Example: "CNY", IsHeader: true, Width: 10},
		{Key: "effectiveFrom", Title: "生效日期", Example: "2026-01-01", IsHeader: true, Width: 14},
		{Key: "effectiveTo", Title: "失效日期", Example: "2026-12-31", IsHeader: true, Width: 14},
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "ITM-001", Width: 18},
		{Key: "minQty", Title: "起订量", Example: "1", Width: 12},
		{Key: "price", Title: "未税单价", Required: true, Example: "100.00", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "taxRate", Title: "税率(%)", Example: "13", Width: 10},
		{Key: "leadTimeDays", Title: "交期(天)", Example: "7", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

// ExportColumns 定义采购价目表导出列（保留与模板同名的字段以便回传再导入，同时补充编号/供应商/物料/含税价/状态等可读列）。
func (p *priceListProvider) ExportColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "billNo", Title: "价目表编号", Width: 20},
		{Key: "name", Title: "价目表名称", Width: 24},
		{Key: "scope", Title: "适用范围(supplier/general)", Width: 22},
		{Key: "supplierCode", Title: "供应商编码", Width: 16},
		{Key: "supplierName", Title: "供应商名称", Width: 24},
		{Key: "supplierId", Title: "供应商ID(通用价目表留空)", Width: 36},
		{Key: "priceType", Title: "价格类型(purchase/outsource/vmi)", Width: 26},
		{Key: "isDefault", Title: "是否默认(true/false)", Width: 18},
		{Key: "currencyCode", Title: "币种", Width: 10},
		{Key: "taxIncludedLabel", Title: "计价口径", Width: 12},
		{Key: "effectiveFrom", Title: "生效日期", Width: 14},
		{Key: "effectiveTo", Title: "失效日期", Width: 14},
		{Key: "docStatusLabel", Title: "审批状态", Width: 12},
		{Key: "effectiveStatusLabel", Title: "时效状态", Width: 12},
		{Key: "lineNo", Title: "行号", Width: 8},
		{Key: "itemCode", Title: "物料编码", Width: 18},
		{Key: "itemName", Title: "物料名称", Width: 24},
		{Key: "spec", Title: "规格型号", Width: 20},
		{Key: "unitName", Title: "单位", Width: 10},
		{Key: "minQty", Title: "起订量", Width: 12},
		{Key: "price", Title: "未税单价", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "taxRate", Title: "税率(%)", Width: 10},
		{Key: "priceWithTax", Title: "含税单价", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "leadTimeDays", Title: "交期(天)", Width: 10},
		{Key: "lineStatus", Title: "行状态", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *priceListProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows)}

	type docGroup struct {
		scope         string
		supplierID    *uuid.UUID
		name          string
		priceType     string
		isDefault     bool
		currencyCode  string
		effectiveFrom time.Time
		effectiveTo   *time.Time
		rowNums       []int
		items         []purtypes.PriceListItemReq
	}
	groupOrder := make([]string, 0)
	groups := make(map[string]*docGroup)
	itemCache := make(map[string]*mdmapi.ItemInfo)
	mdmSvc := p.svc.MDM()

	for _, r := range rows {
		rawSup := strings.TrimSpace(r.Values["supplierId"])
		scope := strings.ToLower(strings.TrimSpace(r.Values["scope"]))
		if scope == "" {
			if rawSup == "" {
				scope = service.PriceScopeGeneral
			} else {
				scope = service.PriceScopeSupplier
			}
		}
		if scope != service.PriceScopeSupplier && scope != service.PriceScopeGeneral {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "scope", Message: "适用范围仅支持 supplier 或 general"})
			continue
		}
		var supID *uuid.UUID
		if scope == service.PriceScopeSupplier {
			parsedSup, err := uuid.Parse(rawSup)
			if err != nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "supplierId", Message: "供应商价目表必须填写有效供应商ID"})
				continue
			}
			supID = &parsedSup
		} else if rawSup != "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "supplierId", Message: "通用价目表不能填写供应商ID"})
			continue
		}

		priceType := strings.ToLower(strings.TrimSpace(r.Values["priceType"]))
		if priceType == "" {
			priceType = service.PriceTypePurchase
		}
		if priceType != service.PriceTypePurchase && priceType != service.PriceTypeOutsource && priceType != service.PriceTypeVMI {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "priceType", Message: "价格类型仅支持 purchase / outsource / vmi"})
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
		var effTo *time.Time
		if rawEnd := strings.TrimSpace(r.Values["effectiveTo"]); rawEnd != "" {
			parsed, err := time.Parse("2006-01-02", rawEnd)
			if err != nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "effectiveTo", Message: "失效日期格式须为 YYYY-MM-DD"})
				continue
			}
			if parsed.Before(effFrom) {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "effectiveTo", Message: "失效日期不能早于生效日期"})
				continue
			}
			effTo = &parsed
		}
		itemCode := strings.TrimSpace(r.Values["itemCode"])
		if itemCode == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料编码不能为空"})
			continue
		}
		itemInfo, cached := itemCache[itemCode]
		if !cached {
			if mdmSvc == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "MDM 服务未初始化"})
				continue
			}
			it, err := mdmSvc.GetItemByCode(ctx, itemCode)
			if err != nil || it == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料不存在: " + itemCode})
				continue
			}
			itemCache[itemCode] = it
			itemInfo = it
		}
		price, err := decimal.NewFromString(strings.TrimSpace(r.Values["price"]))
		if err != nil || !price.IsPositive() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "price", Message: "未税单价必须大于 0"})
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
		isDefault := strings.EqualFold(strings.TrimSpace(r.Values["isDefault"]), "true") || strings.TrimSpace(r.Values["isDefault"]) == "1"
		name := strings.TrimSpace(r.Values["name"])
		supKey := "general"
		if supID != nil {
			supKey = supID.String()
		}
		gk := strings.TrimSpace(r.GroupKey)
		if gk == "" {
			gk = fmt.Sprintf("%s|%s|%s|%s|%s|%s", scope, supKey, priceType, cur, effFrom.Format("2006-01-02"), name)
		}
		g, exists := groups[gk]
		if !exists {
			g = &docGroup{
				scope:         scope,
				supplierID:    supID,
				name:          name,
				priceType:     priceType,
				isDefault:     isDefault,
				currencyCode:  cur,
				effectiveFrom: effFrom,
				effectiveTo:   effTo,
			}
			groups[gk] = g
			groupOrder = append(groupOrder, gk)
		}
		g.rowNums = append(g.rowNums, r.RowNum)
		g.items = append(g.items, purtypes.PriceListItemReq{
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
		_, err := p.svc.CreatePriceList(ctx, purtypes.SavePriceListReq{
			Name:          g.name,
			Scope:         g.scope,
			SupplierID:    g.supplierID,
			PriceType:     g.priceType,
			IsDefault:     g.isDefault,
			CurrencyCode:  g.currencyCode,
			TaxIncluded:   &taxIncl,
			EffectiveFrom: g.effectiveFrom,
			EffectiveTo:   g.effectiveTo,
			Remark:        "Excel 批量导入采购价目表",
			Items:         g.items,
		})
		if err != nil {
			for _, rn := range g.rowNums {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: rn, Message: err.Error()})
			}
			res.FailedRows += len(g.rowNums)
			continue
		}
		res.SuccessRows += len(g.rowNums)
	}
	return res, nil
}

func (p *priceListProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	today := time.Now().Truncate(24 * time.Hour)
	db, includeClosed, err := applyPriceListExportFilters(pgdb.DB(ctx).Model(&model.PurPriceList{}), query, today)
	if err != nil {
		return err
	}
	var docs []model.PurPriceList
	if err := db.Order("created_at DESC, bill_no DESC").Find(&docs).Error; err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}

	docIDs := make([]uuid.UUID, 0, len(docs))
	supIDs := make([]uuid.UUID, 0)
	seenSup := make(map[uuid.UUID]struct{})
	for _, d := range docs {
		docIDs = append(docIDs, d.ID)
		if d.SupplierID != nil && *d.SupplierID != uuid.Nil {
			if _, ok := seenSup[*d.SupplierID]; !ok {
				seenSup[*d.SupplierID] = struct{}{}
				supIDs = append(supIDs, *d.SupplierID)
			}
		}
	}

	itemDB := pgdb.DB(ctx).Where("price_list_id IN ?", docIDs)
	if !includeClosed {
		itemDB = itemDB.Where("closed = false")
	}
	var items []model.PurPriceListItem
	if err := itemDB.Order("price_list_id ASC, line_no ASC").Find(&items).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}

	itemIDs := make([]uuid.UUID, 0, len(items))
	seenItem := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if _, ok := seenItem[it.ItemID]; !ok {
			seenItem[it.ItemID] = struct{}{}
			itemIDs = append(itemIDs, it.ItemID)
		}
	}
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	supMap := make(map[uuid.UUID]*mdmapi.PartnerInfo, len(supIDs))
	if mdmSvc := p.svc.MDM(); mdmSvc != nil {
		if len(itemIDs) > 0 {
			if m, err := mdmSvc.GetItems(ctx, itemIDs); err == nil {
				itemMap = m
			}
		}
		for _, sid := range supIDs {
			if sup, err := mdmSvc.GetPartner(ctx, mdmapi.PartnerTypeSupplier, sid); err == nil && sup != nil {
				supMap[sid] = sup
			}
		}
	}

	canSeePrice := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeePrice = sc.HasPerm(mask.PermPurPrice)
	}
	for _, row := range buildPriceListExportRows(docs, items, itemMap, supMap, canSeePrice, today) {
		if err := w.WriteRow(row); err != nil {
			return err
		}
	}
	return nil
}

func applyPriceListExportFilters(db *gorm.DB, query map[string]any, today time.Time) (*gorm.DB, bool, error) {
	if query == nil {
		return db, false, nil
	}
	id, err := queryUUID(query, "id")
	if err != nil {
		return nil, false, err
	}
	if id == nil {
		id, err = queryUUID(query, "priceListId")
		if err != nil {
			return nil, false, err
		}
	}
	if id != nil {
		db = db.Where("id = ?", *id)
	}
	if kw := queryStr(query, "billNo"); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(bill_no ILIKE ? OR name ILIKE ?)", like, like)
	}
	sc := queryStr(query, "scope")
	if sc != "" {
		db = db.Where("scope = ?", sc)
	}
	if pt := queryStr(query, "priceType"); pt != "" {
		db = db.Where("price_type = ?", pt)
	}
	if sc != service.PriceScopeGeneral {
		supID, err := queryUUID(query, "supplierId")
		if err != nil {
			return nil, false, err
		}
		if supID != nil {
			db = db.Where("supplier_id = ?", *supID)
		}
	}
	if st := queryStr(query, "docStatus"); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	if rawDate := queryStr(query, "effectiveDate"); rawDate != "" {
		parsed, err := time.Parse("2006-01-02", rawDate[:min(len(rawDate), 10)])
		if err != nil {
			return nil, false, httpx.BadRequest("effectiveDate 格式须为 YYYY-MM-DD")
		}
		db = db.Where("effective_from <= ? AND (effective_to IS NULL OR effective_to >= ?)", parsed, parsed)
	}
	if queryBool(query, "onlyEffective") {
		db = db.Where("doc_status = ? AND closed = false AND effective_from <= ? AND (effective_to IS NULL OR effective_to >= ?)",
			docstate.Approved, today, today)
	}
	return db, queryBool(query, "includeClosed"), nil
}

func buildPriceListExportRows(
	docs []model.PurPriceList,
	items []model.PurPriceListItem,
	itemMap map[uuid.UUID]mdmapi.ItemInfo,
	supMap map[uuid.UUID]*mdmapi.PartnerInfo,
	canSeePrice bool,
	today time.Time,
) [][]any {
	itemsByDoc := make(map[uuid.UUID][]model.PurPriceListItem, len(docs))
	for _, it := range items {
		itemsByDoc[it.PriceListID] = append(itemsByDoc[it.PriceListID], it)
	}
	out := make([][]any, 0, len(items))
	for _, d := range docs {
		docItems := itemsByDoc[d.ID]
		if len(docItems) == 0 {
			continue
		}
		supStr, supCode, supName := "", "", ""
		if d.Scope == service.PriceScopeGeneral || d.SupplierID == nil || *d.SupplierID == uuid.Nil {
			supName = "全供应商通用"
		} else {
			supStr = d.SupplierID.String()
			if sup := supMap[*d.SupplierID]; sup != nil {
				supCode = sup.Code
				supName = sup.Name
			}
		}
		effToStr := ""
		if d.EffectiveTo != nil {
			effToStr = d.EffectiveTo.Format("2006-01-02")
		}
		taxLabel := "未税定价"
		if d.TaxIncluded {
			taxLabel = "含税定价"
		}
		effStatus := effectiveStatusLabel(service.CalcPriceListEffectiveStatus(d.DocStatus, d.Closed, d.EffectiveFrom, d.EffectiveTo, today))
		docLabel := docStatusLabel(d.DocStatus)

		for _, it := range docItems {
			info := itemMap[it.ItemID]
			var priceVal, priceWithTaxVal any = "", ""
			if canSeePrice {
				priceVal = formatDec(it.Price, 2)
				priceWithTaxVal = formatDec(it.PriceWithTax, 2)
			}
			lineStatus := "生效中"
			if it.Closed {
				lineStatus = "已停用"
			}
			out = append(out, []any{
				d.BillNo,
				d.Name,
				d.Scope,
				supCode,
				supName,
				supStr,
				d.PriceType,
				d.IsDefault,
				d.CurrencyCode,
				taxLabel,
				d.EffectiveFrom.Format("2006-01-02"),
				effToStr,
				docLabel,
				effStatus,
				it.LineNo,
				info.ItemCode,
				info.ItemName,
				info.Spec,
				info.BaseUnitName,
				formatDec(it.MinQty, 0),
				priceVal,
				formatDec(it.TaxRate, 0),
				priceWithTaxVal,
				it.LeadTimeDays,
				lineStatus,
				it.Remark,
			})
		}
	}
	return out
}

func queryStr(q map[string]any, key string) string {
	if q == nil {
		return ""
	}
	v, ok := q[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func queryBool(q map[string]any, key string) bool {
	if q == nil {
		return false
	}
	v, ok := q[key]
	if !ok || v == nil {
		return false
	}
	if b, ok := v.(bool); ok {
		return b
	}
	s := strings.ToLower(strings.TrimSpace(fmt.Sprint(v)))
	return s == "true" || s == "1" || s == "yes"
}

func queryUUID(q map[string]any, key string) (*uuid.UUID, error) {
	raw := queryStr(q, key)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, httpx.BadRequest(key + " 格式无效")
	}
	return &id, nil
}

func formatDec(d decimal.Decimal, minFrac int) string {
	s := d.String()
	dot := strings.IndexByte(s, '.')
	if dot < 0 {
		if minFrac <= 0 {
			return s
		}
		return s + "." + strings.Repeat("0", minFrac)
	}
	intPart := s[:dot]
	frac := strings.TrimRight(s[dot+1:], "0")
	for len(frac) < minFrac {
		frac += "0"
	}
	if frac == "" {
		return intPart
	}
	return intPart + "." + frac
}

func docStatusLabel(st string) string {
	switch st {
	case docstate.Draft:
		return "草稿"
	case docstate.Pending:
		return "审批中"
	case docstate.Approved:
		return "已审核"
	case docstate.Rejected:
		return "已驳回"
	case docstate.Voided:
		return "已作废"
	default:
		return st
	}
}

func effectiveStatusLabel(eff string) string {
	switch eff {
	case service.PriceListEffActive:
		return "生效中"
	case service.PriceListEffPending:
		return "待生效"
	case service.PriceListEffExpired:
		return "已到期"
	case service.PriceListEffClosed:
		return "已截止"
	default:
		return ""
	}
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

func (p *orderProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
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

func (p *orderProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows)}

	type docGroup struct {
		supplierID   uuid.UUID
		billDate     time.Time
		currencyCode string
		rowNums      []int
		items        []purtypes.OrderItemReq
	}
	groupOrder := make([]string, 0)
	groups := make(map[string]*docGroup)
	itemCache := make(map[string]*mdmapi.ItemInfo)
	mdmSvc := p.svc.MDM()

	for _, r := range rows {
		supID, err := uuid.Parse(strings.TrimSpace(r.Values["supplierId"]))
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "supplierId", Message: "供应商ID格式无效"})
			continue
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if rawDate := strings.TrimSpace(r.Values["billDate"]); rawDate != "" {
			parsed, err := time.Parse("2006-01-02", rawDate)
			if err != nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "billDate", Message: "单据日期格式须为 YYYY-MM-DD"})
				continue
			}
			billDate = parsed
		}
		itemCode := strings.TrimSpace(r.Values["itemCode"])
		if itemCode == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料编码不能为空"})
			continue
		}
		itemInfo, cached := itemCache[itemCode]
		if !cached {
			if mdmSvc == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "MDM 服务未初始化"})
				continue
			}
			it, err := mdmSvc.GetItemByCode(ctx, itemCode)
			if err != nil || it == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料不存在: " + itemCode})
				continue
			}
			itemCache[itemCode] = it
			itemInfo = it
		}
		qty, err := decimal.NewFromString(strings.TrimSpace(r.Values["qty"]))
		if err != nil || !qty.IsPositive() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "qty", Message: "采购数量必须大于 0"})
			continue
		}
		price := decimal.Zero
		if raw := strings.TrimSpace(r.Values["price"]); raw != "" {
			v, err := decimal.NewFromString(raw)
			if err != nil || v.IsNegative() {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "price", Message: "未税单价不能为负"})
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
		g.items = append(g.items, purtypes.OrderItemReq{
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
		_, err := p.svc.CreateOrder(ctx, purtypes.SaveOrderReq{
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
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: rn, Message: err.Error()})
			}
			res.FailedRows += len(g.rowNums)
			continue
		}
		res.SuccessRows += len(g.rowNums)
	}
	return res, nil
}

func (p *orderProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	db := service.ApplyOrderDataScope(ctx, pgdb.DB(ctx).Model(&model.PurOrder{}))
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

// ============================================================================
// pur.price_list_item 采购价目表子项行项目导入导出 Provider
// ============================================================================

type priceListItemProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

var (
	_ erpimpexp.Provider               = (*priceListItemProvider)(nil)
	_ erpimpexp.ExportColumnProvider   = (*priceListItemProvider)(nil)
	_ erpimpexp.ExportFileNameProvider = (*priceListItemProvider)(nil)
)

func (p *priceListItemProvider) Key() string            { return "pur.price_list_item" }
func (p *priceListItemProvider) Name() string           { return "采购价目表明细" }
func (p *priceListItemProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *priceListItemProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *priceListItemProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "ITM-001", Width: 18},
		{Key: "itemName", Title: "物料名称(参考)", Example: "304不锈钢板", Width: 24},
		{Key: "spec", Title: "规格型号(参考)", Example: "2mm", Width: 20},
		{Key: "unitName", Title: "单位(默认基本单位)", Example: "张", Width: 14},
		{Key: "minQty", Title: "起订量", Example: "1", Width: 12},
		{Key: "price", Title: "未税单价", Example: "100.00", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "taxRate", Title: "税率(%)", Example: "13", Width: 10},
		{Key: "priceWithTax", Title: "含税单价", Example: "113.00", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "leadTimeDays", Title: "交期(天)", Example: "7", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *priceListItemProvider) ExportColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "lineNo", Title: "行号", Width: 8},
		{Key: "itemCode", Title: "物料编码", Width: 18},
		{Key: "itemName", Title: "物料名称(参考)", Width: 24},
		{Key: "spec", Title: "规格型号(参考)", Width: 20},
		{Key: "unitName", Title: "单位(默认基本单位)", Width: 14},
		{Key: "minQty", Title: "起订量", Width: 12},
		{Key: "price", Title: "未税单价", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "taxRate", Title: "税率(%)", Width: 10},
		{Key: "priceWithTax", Title: "含税单价", Width: 14, MaskPerm: mask.PermPurPrice},
		{Key: "leadTimeDays", Title: "交期(天)", Width: 10},
		{Key: "lineStatus", Title: "行状态", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *priceListItemProvider) ExportFileName(ctx context.Context, query map[string]any) string {
	return resolveSinglePriceListExportName(ctx, query)
}

func (p *priceListItemProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows), TotalDocs: 1}

	priceListID, err := queryUUID(opts.Extra, "priceListId")
	if err != nil {
		return nil, err
	}
	if priceListID == nil || *priceListID == uuid.Nil {
		priceListID, err = queryUUID(opts.Extra, "id")
		if err != nil {
			return nil, err
		}
	}
	if priceListID == nil || *priceListID == uuid.Nil {
		return nil, httpx.BadRequest("导入价目表子项明细必须指定目标价目表 priceListId")
	}

	mergeMode := strings.ToLower(queryStr(opts.Extra, "mergeMode"))
	if mergeMode == "" {
		mergeMode = "upsert"
	}
	if mergeMode != "upsert" && mergeMode != "append" && mergeMode != "replace" {
		return nil, httpx.BadRequest("不支持的导入合并模式，仅支持 upsert / append / replace")
	}

	var pl model.PurPriceList
	if err := pgdb.DB(ctx).Where("id = ?", *priceListID).First(&pl).Error; err != nil {
		return nil, httpx.NotFound("目标采购价目表不存在")
	}
	if !docstate.CanEdit(pl.DocStatus) {
		return nil, httpx.BadRequest("仅草稿或驳回状态的采购价目表允许导入子项明细")
	}

	mdmSvc := p.svc.MDM()
	itemCache := make(map[string]*mdmapi.ItemInfo)
	seenTier := make(map[string]int, len(rows))
	validItems := make([]purtypes.PriceListItemReq, 0, len(rows))

	for _, r := range rows {
		itemCode := strings.TrimSpace(r.Values["itemCode"])
		if itemCode == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料编码不能为空"})
			continue
		}
		itemInfo, cached := itemCache[itemCode]
		if !cached {
			if mdmSvc == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "MDM 服务未初始化"})
				continue
			}
			it, err := mdmSvc.GetItemByCode(ctx, itemCode)
			if err != nil || it == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "物料不存在: " + itemCode})
				continue
			}
			itemCache[itemCode] = it
			itemInfo = it
		}

		minQty := decimal.NewFromInt(1)
		if raw := strings.TrimSpace(r.Values["minQty"]); raw != "" {
			v, err := decimal.NewFromString(raw)
			if err != nil || v.IsNegative() {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "minQty", Message: "起订量必须为非负数字"})
				continue
			}
			minQty = v
		}

		var price, priceWithTax decimal.Decimal
		rawPrice := strings.TrimSpace(r.Values["price"])
		rawPwt := strings.TrimSpace(r.Values["priceWithTax"])
		if rawPrice != "" {
			v, err := decimal.NewFromString(rawPrice)
			if err != nil || !v.IsPositive() {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "price", Message: "未税单价必须大于 0"})
				continue
			}
			price = v
		}
		if rawPwt != "" {
			v, err := decimal.NewFromString(rawPwt)
			if err != nil || !v.IsPositive() {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "priceWithTax", Message: "含税单价必须大于 0"})
				continue
			}
			priceWithTax = v
		}
		if !price.IsPositive() && !priceWithTax.IsPositive() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "price", Message: "未税单价与含税单价至少填写一个且大于 0"})
			continue
		}

		taxRate := decimal.NewFromInt(13)
		if raw := strings.TrimSpace(r.Values["taxRate"]); raw != "" {
			v, err := decimal.NewFromString(raw)
			if err != nil || v.IsNegative() {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "taxRate", Message: "税率必须为非负数字"})
				continue
			}
			taxRate = v
		}

		leadDays := 0
		if raw := strings.TrimSpace(r.Values["leadTimeDays"]); raw != "" {
			if _, err := fmt.Sscanf(raw, "%d", &leadDays); err != nil || leadDays < 0 {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "leadTimeDays", Message: "交期必须为非负整数"})
				continue
			}
		}

		tk := fmt.Sprintf("%s|%s|%s", itemInfo.ID.String(), itemInfo.BaseUnitID.String(), minQty.String())
		if firstRow, dup := seenTier[tk]; dup {
			res.Errors = append(res.Errors, erpimpexp.RowError{
				RowNum:  r.RowNum,
				Field:   "minQty",
				Message: fmt.Sprintf("与第 %d 行物料起订量阶梯重复", firstRow),
			})
			continue
		}
		seenTier[tk] = r.RowNum

		validItems = append(validItems, purtypes.PriceListItemReq{
			ItemID:       itemInfo.ID,
			UnitID:       itemInfo.BaseUnitID,
			MinQty:       minQty,
			Price:        price,
			PriceWithTax: priceWithTax,
			TaxRate:      taxRate,
			LeadTimeDays: leadDays,
			Remark:       strings.TrimSpace(r.Values["remark"]),
		})
	}

	res.FailedRows = len(res.Errors)
	res.Summary = map[string]any{
		"priceListId":     pl.ID.String(),
		"priceListBillNo": pl.BillNo,
		"priceListName":   pl.Name,
		"mergeMode":       mergeMode,
	}
	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) || len(validItems) == 0 {
		res.SuccessRows = len(validItems)
		return res, nil
	}

	if err := p.svc.ImportPriceListItems(ctx, pl.ID, mergeMode, validItems); err != nil {
		res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
		res.FailedRows = res.TotalRows
		res.SuccessRows = 0
		return res, nil
	}
	res.SuccessRows = len(validItems)
	return res, nil
}

func (p *priceListItemProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	priceListID, err := queryUUID(query, "priceListId")
	if err != nil {
		return err
	}
	if priceListID == nil || *priceListID == uuid.Nil {
		priceListID, err = queryUUID(query, "id")
		if err != nil {
			return err
		}
	}
	if priceListID == nil || *priceListID == uuid.Nil {
		return httpx.BadRequest("导出价目表明细必须指定 priceListId")
	}

	itemDB := pgdb.DB(ctx).Where("price_list_id = ?", *priceListID)
	if !queryBool(query, "includeClosed") {
		itemDB = itemDB.Where("closed = false")
	}
	var items []model.PurPriceListItem
	if err := itemDB.Order("line_no ASC").Find(&items).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}

	itemIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if _, ok := seen[it.ItemID]; !ok {
			seen[it.ItemID] = struct{}{}
			itemIDs = append(itemIDs, it.ItemID)
		}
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
	for _, row := range buildPriceListItemExportRows(items, itemMap, canSeePrice) {
		if err := w.WriteRow(row); err != nil {
			return err
		}
	}
	return nil
}

func buildPriceListItemExportRows(
	items []model.PurPriceListItem,
	itemMap map[uuid.UUID]mdmapi.ItemInfo,
	canSeePrice bool,
) [][]any {
	out := make([][]any, 0, len(items))
	for _, it := range items {
		info := itemMap[it.ItemID]
		var priceVal, priceWithTaxVal any = "", ""
		if canSeePrice {
			priceVal = formatDec(it.Price, 2)
			priceWithTaxVal = formatDec(it.PriceWithTax, 2)
		}
		lineStatus := "生效中"
		if it.Closed {
			lineStatus = "已停用"
		}
		out = append(out, []any{
			it.LineNo,
			info.ItemCode,
			info.ItemName,
			info.Spec,
			info.BaseUnitName,
			formatDec(it.MinQty, 0),
			priceVal,
			formatDec(it.TaxRate, 0),
			priceWithTaxVal,
			it.LeadTimeDays,
			lineStatus,
			it.Remark,
		})
	}
	return out
}

func resolveSinglePriceListExportName(ctx context.Context, query map[string]any) string {
	id, err := queryUUID(query, "priceListId")
	if err != nil || id == nil || *id == uuid.Nil {
		id, err = queryUUID(query, "id")
		if err != nil || id == nil || *id == uuid.Nil {
			return ""
		}
	}
	var row struct {
		Name   string `gorm:"column:name"`
		BillNo string `gorm:"column:bill_no"`
	}
	if err := pgdb.DB(ctx).Model(&model.PurPriceList{}).
		Select("name, bill_no").
		Where("id = ?", *id).
		First(&row).Error; err != nil {
		return ""
	}
	if n := strings.TrimSpace(row.Name); n != "" {
		return n
	}
	return strings.TrimSpace(row.BillNo)
}
