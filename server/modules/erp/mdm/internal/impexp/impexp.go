package impexp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mdm/internal/service"
	"base-admin/modules/erp/mdm/internal/types"
	"base-admin/modules/erp/mdm/model"
	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/mask"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Perms 由上层 mdm.Module 传入全部导入导出权限码，避免循环引用。
type Perms struct {
	CategoryImport  authz.Perm
	CategoryExport  authz.Perm
	UnitImport      authz.Perm
	UnitExport      authz.Perm
	ItemImport      authz.Perm
	ItemExport      authz.Perm
	SupplierImport  authz.Perm
	SupplierExport  authz.Perm
	CustomerImport  authz.Perm
	CustomerExport  authz.Perm
	WarehouseImport authz.Perm
	WarehouseExport authz.Perm
	BomImport       authz.Perm
	BomExport       authz.Perm
}

func Register(reg erpimpexp.Registry, svc *service.Service, perms Perms) {
	if reg == nil {
		return
	}
	reg.RegisterProvider(&itemProvider{svc: svc, importPerm: perms.ItemImport, exportPerm: perms.ItemExport})
	reg.RegisterProvider(&categoryProvider{svc: svc, importPerm: perms.CategoryImport, exportPerm: perms.CategoryExport})
	reg.RegisterProvider(&unitProvider{svc: svc, importPerm: perms.UnitImport, exportPerm: perms.UnitExport})
	reg.RegisterProvider(&supplierProvider{svc: svc, importPerm: perms.SupplierImport, exportPerm: perms.SupplierExport})
	reg.RegisterProvider(&customerProvider{svc: svc, importPerm: perms.CustomerImport, exportPerm: perms.CustomerExport})
	reg.RegisterProvider(&warehouseProvider{svc: svc, importPerm: perms.WarehouseImport, exportPerm: perms.WarehouseExport})
	reg.RegisterProvider(&bomProvider{svc: svc, importPerm: perms.BomImport, exportPerm: perms.BomExport})
}

func parseDecCell(raw string) (decimal.Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return decimal.Zero, nil
	}
	return decimal.NewFromString(s)
}

func parseIntCell(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	return strconv.Atoi(s)
}

func parseBoolCell(raw string, def bool) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "true", "1", "yes", "y", "是", "待检", "需检":
		return true
	case "false", "0", "no", "n", "否", "免检":
		return false
	default:
		return def
	}
}

func queryStr(q map[string]any, key string) string {
	if q == nil {
		return ""
	}
	if v, ok := q[key]; ok && v != nil {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return ""
}

// ============================================================================
// 1. mdm.unit
// ============================================================================

type unitProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *unitProvider) Key() string            { return "mdm.unit" }
func (p *unitProvider) Name() string           { return "计量单位" }
func (p *unitProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *unitProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *unitProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "unitCode", Title: "单位编码", Required: true, Example: "PCS", Width: 16},
		{Key: "unitName", Title: "单位名称", Required: true, Example: "个", Width: 16},
		{Key: "precision", Title: "小数精度", Example: "2", Width: 12},
		{Key: "status", Title: "状态", Options: []string{"active", "inactive"}, Example: "active", Width: 12},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *unitProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows), TotalDocs: len(rows)}
	type parsedRow struct {
		rowNum int
		req    types.SaveUnitReq
	}
	valid := make([]parsedRow, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))

	for _, r := range rows {
		code := strings.TrimSpace(r.Values["unitCode"])
		name := strings.TrimSpace(r.Values["unitName"])
		if code == "" || name == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Message: "单位编码与单位名称不能为空"})
			continue
		}
		if _, dup := seen[code]; dup {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "unitCode", Message: "导入文件内单位编码重复: " + code})
			continue
		}
		seen[code] = struct{}{}
		prec, err := parseIntCell(r.Values["precision"])
		if err != nil || prec < 0 || prec > 6 {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "precision", Message: "小数精度必须为 0~6 的整数"})
			continue
		}
		valid = append(valid, parsedRow{
			rowNum: r.RowNum,
			req: types.SaveUnitReq{
				UnitCode:  code,
				UnitName:  name,
				Precision: int16(prec),
				Status:    service.NormalizeStatus(r.Values["status"]),
				Remark:    strings.TrimSpace(r.Values["remark"]),
			},
		})
	}

	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.FailedRows = len(res.Errors)
		if opts.Mode == "atomic" && len(res.Errors) > 0 {
			res.SuccessRows = 0
		} else {
			res.SuccessRows = len(valid)
		}
		return res, nil
	}

	apply := func(execCtx context.Context) error {
		for _, item := range valid {
			var existing model.Unit
			err := pgdb.DB(execCtx).Where("unit_code = ?", item.req.UnitCode).First(&existing).Error
			if err == nil {
				if _, uErr := p.svc.UpdateUnit(execCtx, existing.ID, item.req); uErr != nil {
					if opts.Mode == "atomic" {
						return uErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: uErr.Error()})
					continue
				}
			} else {
				if _, cErr := p.svc.CreateUnit(execCtx, item.req); cErr != nil {
					if opts.Mode == "atomic" {
						return cErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: cErr.Error()})
					continue
				}
			}
			res.SuccessRows++
		}
		return nil
	}

	if opts.Mode == "atomic" {
		if err := p.svc.InTx(ctx, apply); err != nil {
			res.SuccessRows = 0
			res.FailedRows = len(rows)
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
			return res, nil
		}
	} else {
		_ = apply(ctx)
	}
	res.FailedRows = len(rows) - res.SuccessRows
	return res, nil
}

func (p *unitProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	list, err := p.svc.ListUnits(ctx, queryStr(query, "keyword"), queryStr(query, "status"))
	if err != nil {
		return err
	}
	for _, u := range list {
		if err := w.WriteRow([]any{u.UnitCode, u.UnitName, u.Precision, u.Status, u.Remark}); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================================
// 2. mdm.category
// ============================================================================

type categoryProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *categoryProvider) Key() string            { return "mdm.category" }
func (p *categoryProvider) Name() string           { return "物料分类" }
func (p *categoryProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *categoryProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *categoryProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "catCode", Title: "分类编码", Required: true, Example: "CAT-01", Width: 18},
		{Key: "catName", Title: "分类名称", Required: true, Example: "原材料", Width: 20},
		{Key: "parentCode", Title: "上级分类编码", Example: "", Width: 18},
		{Key: "dateFmt", Title: "日期段", Options: []string{"", "yyyyMMdd", "yyyyMM", "yyyy"}, Example: "", Width: 14},
		{Key: "seqLen", Title: "流水位数", Example: "4", Width: 12},
		{Key: "resetPolicy", Title: "重置策略", Options: []string{"never", "day", "month", "year"}, Example: "never", Width: 12},
		{Key: "allowGap", Title: "允许跳号", Options: []string{"false", "true"}, Example: "false", Width: 12},
		{Key: "useGlobalSeq", Title: "使用全局流水号", Options: []string{"false", "true"}, Example: "false", Width: 14},
		{Key: "sort", Title: "排序", Example: "0", Width: 10},
		{Key: "status", Title: "状态", Options: []string{"active", "inactive"}, Example: "active", Width: 12},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *categoryProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows), TotalDocs: len(rows)}
	var existingList []model.Category
	_ = pgdb.DB(ctx).Find(&existingList).Error
	codeToID := make(map[string]uuid.UUID, len(existingList))
	pairToID := make(map[string]uuid.UUID, len(existingList))
	parentPairKey := func(pid *uuid.UUID, code string) string {
		if pid == nil {
			return "\x00" + code
		}
		return pid.String() + "\x00" + code
	}
	for _, c := range existingList {
		codeToID[c.CatCode] = c.ID
		pairToID[parentPairKey(c.ParentID, c.CatCode)] = c.ID
	}

	type parsedRow struct {
		rowNum     int
		parentCode string
		req        types.SaveCategoryReq
	}
	valid := make([]parsedRow, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))

	for _, r := range rows {
		code := strings.TrimSpace(r.Values["catCode"])
		name := strings.TrimSpace(r.Values["catName"])
		parentCode := strings.TrimSpace(r.Values["parentCode"])
		if code == "" || name == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Message: "分类编码与分类名称不能为空"})
			continue
		}
		seenKey := parentCode + "\x00" + code
		if _, dup := seen[seenKey]; dup {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "catCode", Message: "导入文件内同一上级下分类编码重复: " + code})
			continue
		}
		seen[seenKey] = struct{}{}
		sortVal, err := parseIntCell(r.Values["sort"])
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "sort", Message: "排序必须为整数"})
			continue
		}
		seqLenVal := 4
		if rawSeq := strings.TrimSpace(r.Values["seqLen"]); rawSeq != "" {
			v, seqErr := strconv.Atoi(rawSeq)
			if seqErr != nil || v < 2 || v > 10 {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "seqLen", Message: "流水位数必须为 2~10 的整数"})
				continue
			}
			seqLenVal = v
		}
		valid = append(valid, parsedRow{
			rowNum:     r.RowNum,
			parentCode: strings.TrimSpace(r.Values["parentCode"]),
			req: types.SaveCategoryReq{
				CatCode:     code,
				CatName:     name,
				DateFmt:     strings.TrimSpace(r.Values["dateFmt"]),
				SeqLen:      int16(seqLenVal),
				ResetPolicy:  strings.TrimSpace(r.Values["resetPolicy"]),
				AllowGap:     parseBoolCell(r.Values["allowGap"], false),
				UseGlobalSeq: parseBoolCell(r.Values["useGlobalSeq"], false),
				Sort:         sortVal,
				Status:      service.NormalizeStatus(r.Values["status"]),
				Remark:      strings.TrimSpace(r.Values["remark"]),
			},
		})
	}

	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.FailedRows = len(res.Errors)
		if opts.Mode == "atomic" && len(res.Errors) > 0 {
			res.SuccessRows = 0
		} else {
			res.SuccessRows = len(valid)
		}
		return res, nil
	}

	apply := func(execCtx context.Context) error {
		for _, item := range valid {
			req := item.req
			if item.parentCode != "" {
				pid, ok := codeToID[item.parentCode]
				if !ok {
					errMsg := "上级分类编码不存在: " + item.parentCode
					if opts.Mode == "atomic" {
						return fmt.Errorf("第 %d 行: %s", item.rowNum, errMsg)
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Field: "parentCode", Message: errMsg})
					continue
				}
				req.ParentID = &pid
			}
			if existID, ok := pairToID[parentPairKey(req.ParentID, req.CatCode)]; ok {
				if _, uErr := p.svc.UpdateCategory(execCtx, existID, req); uErr != nil {
					if opts.Mode == "atomic" {
						return uErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: uErr.Error()})
					continue
				}
			} else {
				created, cErr := p.svc.CreateCategory(execCtx, req)
				if cErr != nil {
					if opts.Mode == "atomic" {
						return cErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: cErr.Error()})
					continue
				}
				codeToID[created.CatCode] = created.ID
				pairToID[parentPairKey(created.ParentID, created.CatCode)] = created.ID
			}
			res.SuccessRows++
		}
		return nil
	}

	if opts.Mode == "atomic" {
		if err := p.svc.InTx(ctx, apply); err != nil {
			res.SuccessRows = 0
			res.FailedRows = len(rows)
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
			return res, nil
		}
	} else {
		_ = apply(ctx)
	}
	res.FailedRows = len(rows) - res.SuccessRows
	return res, nil
}

func (p *categoryProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	list, err := p.svc.ListCategories(ctx, queryStr(query, "keyword"), true)
	if err != nil {
		return err
	}
	idToCode := make(map[uuid.UUID]string, len(list))
	for _, c := range list {
		idToCode[c.ID] = c.CatCode
	}
	for _, c := range list {
		parentCode := ""
		if c.ParentID != nil {
			parentCode = idToCode[*c.ParentID]
		}
		if err := w.WriteRow([]any{c.CatCode, c.CatName, parentCode, c.DateFmt, c.SeqLen, c.ResetPolicy, c.AllowGap, c.UseGlobalSeq, c.Sort, c.Status, c.Remark}); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================================
// 3. mdm.item
// ============================================================================

type itemProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *itemProvider) Key() string            { return "mdm.item" }
func (p *itemProvider) Name() string           { return "物料档案" }
func (p *itemProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *itemProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *itemProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "MAT-001", Width: 18},
		{Key: "itemName", Title: "物料名称", Required: true, Example: "304不锈钢板", Width: 24},
		{Key: "spec", Title: "规格", Example: "2mm*1220*2440", Width: 20},
		{Key: "model", Title: "型号", Width: 16},
		{Key: "categoryCode", Title: "分类编码", Width: 16},
		{Key: "itemType", Title: "物料属性", Options: []string{"raw", "semi", "finished", "goods", "service"}, Example: "raw", Width: 14},
		{Key: "supplyType", Title: "补货方式", Options: []string{"buy", "make", "outsource"}, Example: "buy", Width: 14},
		{Key: "baseUnitCode", Title: "基本单位编码", Required: true, Example: "PCS", Width: 16},
		{Key: "trackMode", Title: "追踪方式", Options: []string{"none", "batch", "serial"}, Example: "none", Width: 14},
		{Key: "needInspect", Title: "检验标志", Options: []string{"false", "true"}, Example: "false", Width: 12},
		{Key: "refPurPrice", Title: "参考采购价", MaskPerm: mask.PermPurPrice, Width: 14},
		{Key: "refSalPrice", Title: "参考销售价", MaskPerm: mask.PermSalPrice, Width: 14},
		{Key: "stdCost", Title: "标准成本", MaskPerm: mask.PermInvCost, Width: 14},
		{Key: "status", Title: "状态", Options: []string{"active", "inactive"}, Example: "active", Width: 12},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *itemProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows), TotalDocs: len(rows)}

	var units []model.Unit
	_ = pgdb.DB(ctx).Find(&units).Error
	unitCodeMap := make(map[string]uuid.UUID, len(units))
	for _, u := range units {
		unitCodeMap[u.UnitCode] = u.ID
	}

	var cats []model.Category
	_ = pgdb.DB(ctx).Find(&cats).Error
	catCodeMap := make(map[string]uuid.UUID, len(cats))
	for _, c := range cats {
		catCodeMap[c.CatCode] = c.ID
	}

	type parsedRow struct {
		rowNum int
		req    types.SaveItemReq
	}
	valid := make([]parsedRow, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))

	for _, r := range rows {
		code := strings.TrimSpace(r.Values["itemCode"])
		name := strings.TrimSpace(r.Values["itemName"])
		unitCode := strings.TrimSpace(r.Values["baseUnitCode"])
		if code == "" || name == "" || unitCode == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Message: "物料编码、名称与基本单位编码不能为空"})
			continue
		}
		if _, dup := seen[code]; dup {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "导入文件内物料编码重复: " + code})
			continue
		}
		seen[code] = struct{}{}

		unitID, ok := unitCodeMap[unitCode]
		if !ok {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "baseUnitCode", Message: "计量单位不存在: " + unitCode})
			continue
		}
		var catID *uuid.UUID
		if cc := strings.TrimSpace(r.Values["categoryCode"]); cc != "" {
			cid, ok := catCodeMap[cc]
			if !ok {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "categoryCode", Message: "物料分类不存在: " + cc})
				continue
			}
			catID = &cid
		}

		refPur, err := parseDecCell(r.Values["refPurPrice"])
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "refPurPrice", Message: "参考采购价格式无效"})
			continue
		}
		refSal, err := parseDecCell(r.Values["refSalPrice"])
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "refSalPrice", Message: "参考销售价格式无效"})
			continue
		}
		stdCost, err := parseDecCell(r.Values["stdCost"])
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "stdCost", Message: "标准成本格式无效"})
			continue
		}

		valid = append(valid, parsedRow{
			rowNum: r.RowNum,
			req: types.SaveItemReq{
				ItemCode:    code,
				ItemName:    name,
				Spec:        strings.TrimSpace(r.Values["spec"]),
				Model:       strings.TrimSpace(r.Values["model"]),
				CategoryID:  catID,
				ItemType:    strings.TrimSpace(r.Values["itemType"]),
				SupplyType:  strings.TrimSpace(r.Values["supplyType"]),
				BaseUnitID:  unitID,
				TrackMode:   strings.TrimSpace(r.Values["trackMode"]),
				NeedInspect: parseBoolCell(r.Values["needInspect"], false),
				RefPurPrice: refPur,
				RefSalPrice: refSal,
				StdCost:     stdCost,
				Status:      service.NormalizeStatus(r.Values["status"]),
				Remark:      strings.TrimSpace(r.Values["remark"]),
			},
		})
	}

	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.FailedRows = len(res.Errors)
		if opts.Mode == "atomic" && len(res.Errors) > 0 {
			res.SuccessRows = 0
		} else {
			res.SuccessRows = len(valid)
		}
		return res, nil
	}

	apply := func(execCtx context.Context) error {
		for _, item := range valid {
			var existing model.Item
			err := pgdb.DB(execCtx).Where("item_code = ?", item.req.ItemCode).First(&existing).Error
			if err == nil {
				if _, uErr := p.svc.UpdateItem(execCtx, existing.ID, item.req); uErr != nil {
					if opts.Mode == "atomic" {
						return uErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: uErr.Error()})
					continue
				}
			} else {
				if _, cErr := p.svc.CreateItem(execCtx, item.req); cErr != nil {
					if opts.Mode == "atomic" {
						return cErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: cErr.Error()})
					continue
				}
			}
			res.SuccessRows++
		}
		return nil
	}

	if opts.Mode == "atomic" {
		if err := p.svc.InTx(ctx, apply); err != nil {
			res.SuccessRows = 0
			res.FailedRows = len(rows)
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
			return res, nil
		}
	} else {
		_ = apply(ctx)
	}
	res.FailedRows = len(rows) - res.SuccessRows
	return res, nil
}

func (p *itemProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	db := pgdb.DB(ctx).Model(&model.Item{})
	if kw := queryStr(query, "keyword"); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("item_code ILIKE ? OR item_name ILIKE ? OR spec ILIKE ? OR model ILIKE ?", like, like, like, like)
	}
	if st := queryStr(query, "status"); st != "" {
		db = db.Where("status = ?", st)
	}
	var items []model.Item
	if err := db.Order("item_code ASC").Find(&items).Error; err != nil {
		return err
	}

	var cats []model.Category
	_ = pgdb.DB(ctx).Select("id", "cat_code").Find(&cats).Error
	catCode := make(map[uuid.UUID]string, len(cats))
	for _, c := range cats {
		catCode[c.ID] = c.CatCode
	}
	var units []model.Unit
	_ = pgdb.DB(ctx).Select("id", "unit_code").Find(&units).Error
	unitCode := make(map[uuid.UUID]string, len(units))
	for _, u := range units {
		unitCode[u.ID] = u.UnitCode
	}

	for _, it := range items {
		cc := ""
		if it.CategoryID != nil {
			cc = catCode[*it.CategoryID]
		}
		if err := w.WriteRow([]any{
			it.ItemCode, it.ItemName, it.Spec, it.Model, cc,
			it.ItemType, it.SupplyType, unitCode[it.BaseUnitID], it.TrackMode,
			it.NeedInspect,
			it.RefPurPrice.String(), it.RefSalPrice.String(), it.StdCost.String(),
			it.Status, it.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================================
// 4. mdm.supplier
// ============================================================================

type supplierProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *supplierProvider) Key() string            { return "mdm.supplier" }
func (p *supplierProvider) Name() string           { return "供应商档案" }
func (p *supplierProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *supplierProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *supplierProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "supplierCode", Title: "供应商编码", Required: true, Example: "SUP-001", Width: 18},
		{Key: "supplierName", Title: "供应商名称", Required: true, Example: "华东精密材料有限公司", Width: 26},
		{Key: "shortName", Title: "简称", Width: 16},
		{Key: "category", Title: "分类", Width: 14},
		{Key: "grade", Title: "等级", Options: []string{"A", "B", "C", "D"}, Example: "B", Width: 10},
		{Key: "status", Title: "状态", Options: []string{"potential", "active", "frozen", "blacklist"}, Example: "active", Width: 12},
		{Key: "currencyCode", Title: "结算币种", Example: "CNY", Width: 12},
		{Key: "taxNo", Title: "税号", MaskPerm: mask.PermPartnerContact, Width: 22},
		{Key: "bankName", Title: "开户行", MaskPerm: mask.PermPartnerContact, Width: 22},
		{Key: "bankAccount", Title: "银行账号", MaskPerm: mask.PermPartnerContact, Width: 24},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *supplierProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows), TotalDocs: len(rows)}
	type parsedRow struct {
		rowNum int
		req    types.SaveSupplierReq
	}
	valid := make([]parsedRow, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))

	for _, r := range rows {
		code := strings.TrimSpace(r.Values["supplierCode"])
		name := strings.TrimSpace(r.Values["supplierName"])
		if code == "" || name == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Message: "供应商编码与名称不能为空"})
			continue
		}
		if _, dup := seen[code]; dup {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "supplierCode", Message: "导入文件内供应商编码重复: " + code})
			continue
		}
		seen[code] = struct{}{}
		valid = append(valid, parsedRow{
			rowNum: r.RowNum,
			req: types.SaveSupplierReq{
				SupplierCode: code,
				SupplierName: name,
				ShortName:    strings.TrimSpace(r.Values["shortName"]),
				Category:     strings.TrimSpace(r.Values["category"]),
				Grade:        service.DefaultPartnerGrade(r.Values["grade"]),
				Status:       service.NormalizeStatus(r.Values["status"]),
				CurrencyCode: service.DefaultCurrencyCode(r.Values["currencyCode"]),
				TaxNo:        strings.TrimSpace(r.Values["taxNo"]),
				BankName:     strings.TrimSpace(r.Values["bankName"]),
				BankAccount:  strings.TrimSpace(r.Values["bankAccount"]),
				Remark:       strings.TrimSpace(r.Values["remark"]),
			},
		})
	}

	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.FailedRows = len(res.Errors)
		if opts.Mode == "atomic" && len(res.Errors) > 0 {
			res.SuccessRows = 0
		} else {
			res.SuccessRows = len(valid)
		}
		return res, nil
	}

	apply := func(execCtx context.Context) error {
		for _, item := range valid {
			var existing model.Supplier
			err := pgdb.DB(execCtx).Where("supplier_code = ?", item.req.SupplierCode).First(&existing).Error
			if err == nil {
				if _, uErr := p.svc.UpdateSupplier(execCtx, existing.ID, item.req); uErr != nil {
					if opts.Mode == "atomic" {
						return uErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: uErr.Error()})
					continue
				}
			} else {
				if _, cErr := p.svc.CreateSupplier(execCtx, item.req); cErr != nil {
					if opts.Mode == "atomic" {
						return cErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: cErr.Error()})
					continue
				}
			}
			res.SuccessRows++
		}
		return nil
	}

	if opts.Mode == "atomic" {
		if err := p.svc.InTx(ctx, apply); err != nil {
			res.SuccessRows = 0
			res.FailedRows = len(rows)
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
			return res, nil
		}
	} else {
		_ = apply(ctx)
	}
	res.FailedRows = len(rows) - res.SuccessRows
	return res, nil
}

func (p *supplierProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	db := pgdb.DB(ctx).Model(&model.Supplier{})
	if kw := queryStr(query, "keyword"); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("supplier_code ILIKE ? OR supplier_name ILIKE ?", like, like)
	}
	if st := queryStr(query, "status"); st != "" {
		db = db.Where("status = ?", st)
	}
	var list []model.Supplier
	if err := db.Order("supplier_code ASC").Find(&list).Error; err != nil {
		return err
	}
	for _, s := range list {
		if err := w.WriteRow([]any{
			s.SupplierCode, s.SupplierName, s.ShortName, s.Category, s.Grade,
			s.Status, s.CurrencyCode, s.TaxNo, s.BankName, s.BankAccount, s.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================================
// 5. mdm.customer
// ============================================================================

type customerProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *customerProvider) Key() string            { return "mdm.customer" }
func (p *customerProvider) Name() string           { return "客户档案" }
func (p *customerProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *customerProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *customerProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "customerCode", Title: "客户编码", Required: true, Example: "CUS-001", Width: 18},
		{Key: "customerName", Title: "客户名称", Required: true, Example: "星辰智能装备有限公司", Width: 26},
		{Key: "shortName", Title: "简称", Width: 16},
		{Key: "category", Title: "分类", Width: 14},
		{Key: "grade", Title: "等级", Options: []string{"A", "B", "C", "D"}, Example: "B", Width: 10},
		{Key: "status", Title: "状态", Options: []string{"potential", "active", "frozen", "blacklist"}, Example: "active", Width: 12},
		{Key: "creditLimit", Title: "信用额度", Example: "100000", Width: 16},
		{Key: "creditDays", Title: "信用账期(天)", Example: "30", Width: 14},
		{Key: "currencyCode", Title: "结算币种", Example: "CNY", Width: 12},
		{Key: "taxNo", Title: "税号", MaskPerm: mask.PermPartnerContact, Width: 22},
		{Key: "bankName", Title: "开户行", MaskPerm: mask.PermPartnerContact, Width: 22},
		{Key: "bankAccount", Title: "银行账号", MaskPerm: mask.PermPartnerContact, Width: 24},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *customerProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows), TotalDocs: len(rows)}
	type parsedRow struct {
		rowNum int
		req    types.SaveCustomerReq
	}
	valid := make([]parsedRow, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))

	for _, r := range rows {
		code := strings.TrimSpace(r.Values["customerCode"])
		name := strings.TrimSpace(r.Values["customerName"])
		if code == "" || name == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Message: "客户编码与名称不能为空"})
			continue
		}
		if _, dup := seen[code]; dup {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "customerCode", Message: "导入文件内客户编码重复: " + code})
			continue
		}
		seen[code] = struct{}{}
		creditLimit, err := parseDecCell(r.Values["creditLimit"])
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "creditLimit", Message: "信用额度格式无效"})
			continue
		}
		creditDays, err := parseIntCell(r.Values["creditDays"])
		if err != nil || creditDays < 0 {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "creditDays", Message: "信用账期必须为非负整数"})
			continue
		}
		valid = append(valid, parsedRow{
			rowNum: r.RowNum,
			req: types.SaveCustomerReq{
				CustomerCode: code,
				CustomerName: name,
				ShortName:    strings.TrimSpace(r.Values["shortName"]),
				Category:     strings.TrimSpace(r.Values["category"]),
				Grade:        service.DefaultPartnerGrade(r.Values["grade"]),
				Status:       service.NormalizeStatus(r.Values["status"]),
				CreditLimit:  creditLimit,
				CreditDays:   creditDays,
				CurrencyCode: service.DefaultCurrencyCode(r.Values["currencyCode"]),
				TaxNo:        strings.TrimSpace(r.Values["taxNo"]),
				BankName:     strings.TrimSpace(r.Values["bankName"]),
				BankAccount:  strings.TrimSpace(r.Values["bankAccount"]),
				Remark:       strings.TrimSpace(r.Values["remark"]),
			},
		})
	}

	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.FailedRows = len(res.Errors)
		if opts.Mode == "atomic" && len(res.Errors) > 0 {
			res.SuccessRows = 0
		} else {
			res.SuccessRows = len(valid)
		}
		return res, nil
	}

	apply := func(execCtx context.Context) error {
		for _, item := range valid {
			var existing model.Customer
			err := pgdb.DB(execCtx).Where("customer_code = ?", item.req.CustomerCode).First(&existing).Error
			if err == nil {
				if _, uErr := p.svc.UpdateCustomer(execCtx, existing.ID, item.req); uErr != nil {
					if opts.Mode == "atomic" {
						return uErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: uErr.Error()})
					continue
				}
			} else {
				if _, cErr := p.svc.CreateCustomer(execCtx, item.req); cErr != nil {
					if opts.Mode == "atomic" {
						return cErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: cErr.Error()})
					continue
				}
			}
			res.SuccessRows++
		}
		return nil
	}

	if opts.Mode == "atomic" {
		if err := p.svc.InTx(ctx, apply); err != nil {
			res.SuccessRows = 0
			res.FailedRows = len(rows)
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
			return res, nil
		}
	} else {
		_ = apply(ctx)
	}
	res.FailedRows = len(rows) - res.SuccessRows
	return res, nil
}

func (p *customerProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	db := pgdb.DB(ctx).Model(&model.Customer{})
	if kw := queryStr(query, "keyword"); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("customer_code ILIKE ? OR customer_name ILIKE ?", like, like)
	}
	if st := queryStr(query, "status"); st != "" {
		db = db.Where("status = ?", st)
	}
	var list []model.Customer
	if err := db.Order("customer_code ASC").Find(&list).Error; err != nil {
		return err
	}
	for _, c := range list {
		if err := w.WriteRow([]any{
			c.CustomerCode, c.CustomerName, c.ShortName, c.Category, c.Grade,
			c.Status, c.CreditLimit.String(), c.CreditDays, c.CurrencyCode,
			c.TaxNo, c.BankName, c.BankAccount, c.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================================
// 6. mdm.warehouse
// ============================================================================

type warehouseProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *warehouseProvider) Key() string            { return "mdm.warehouse" }
func (p *warehouseProvider) Name() string           { return "仓库档案" }
func (p *warehouseProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *warehouseProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *warehouseProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "whCode", Title: "仓库编码", Required: true, Example: "WH-01", Width: 16},
		{Key: "whName", Title: "仓库名称", Required: true, Example: "主成品仓", Width: 20},
		{Key: "whType", Title: "仓库类型", Options: []string{"normal", "defect", "transit", "virtual"}, Example: "normal", Width: 14},
		{Key: "address", Title: "地址", Width: 26},
		{Key: "allowNegative", Title: "允许负库存", Options: []string{"true", "false"}, Example: "false", Width: 14},
		{Key: "enableLocation", Title: "启用库位", Options: []string{"true", "false"}, Example: "false", Width: 14},
		{Key: "status", Title: "状态", Options: []string{"active", "inactive"}, Example: "active", Width: 12},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *warehouseProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows), TotalDocs: len(rows)}
	type parsedRow struct {
		rowNum int
		req    types.SaveWarehouseReq
	}
	valid := make([]parsedRow, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))

	for _, r := range rows {
		code := strings.TrimSpace(r.Values["whCode"])
		name := strings.TrimSpace(r.Values["whName"])
		if code == "" || name == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Message: "仓库编码与仓库名称不能为空"})
			continue
		}
		if _, dup := seen[code]; dup {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "whCode", Message: "导入文件内仓库编码重复: " + code})
			continue
		}
		seen[code] = struct{}{}
		whType := strings.TrimSpace(r.Values["whType"])
		if whType == "" {
			whType = mdmapi.WhTypeNormal
		}
		valid = append(valid, parsedRow{
			rowNum: r.RowNum,
			req: types.SaveWarehouseReq{
				WhCode:         code,
				WhName:         name,
				WhType:         whType,
				Address:        strings.TrimSpace(r.Values["address"]),
				AllowNegative:  parseBoolCell(r.Values["allowNegative"], false),
				EnableLocation: parseBoolCell(r.Values["enableLocation"], false),
				Status:         service.NormalizeStatus(r.Values["status"]),
				Remark:         strings.TrimSpace(r.Values["remark"]),
			},
		})
	}

	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.FailedRows = len(res.Errors)
		if opts.Mode == "atomic" && len(res.Errors) > 0 {
			res.SuccessRows = 0
		} else {
			res.SuccessRows = len(valid)
		}
		return res, nil
	}

	apply := func(execCtx context.Context) error {
		for _, item := range valid {
			var existing model.Warehouse
			err := pgdb.DB(execCtx).Where("wh_code = ?", item.req.WhCode).First(&existing).Error
			if err == nil {
				if _, uErr := p.svc.UpdateWarehouse(execCtx, existing.ID, item.req); uErr != nil {
					if opts.Mode == "atomic" {
						return uErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: uErr.Error()})
					continue
				}
			} else {
				if _, cErr := p.svc.CreateWarehouse(execCtx, item.req); cErr != nil {
					if opts.Mode == "atomic" {
						return cErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: item.rowNum, Message: cErr.Error()})
					continue
				}
			}
			res.SuccessRows++
		}
		return nil
	}

	if opts.Mode == "atomic" {
		if err := p.svc.InTx(ctx, apply); err != nil {
			res.SuccessRows = 0
			res.FailedRows = len(rows)
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
			return res, nil
		}
	} else {
		_ = apply(ctx)
	}
	res.FailedRows = len(rows) - res.SuccessRows
	return res, nil
}

func (p *warehouseProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	list, err := p.svc.ListWarehouses(ctx, queryStr(query, "keyword"), queryStr(query, "whType"), queryStr(query, "status"), false)
	if err != nil {
		return err
	}
	for _, wh := range list {
		if err := w.WriteRow([]any{
			wh.WhCode, wh.WhName, wh.WhType, wh.Address,
			wh.AllowNegative, wh.EnableLocation,
			wh.Status, wh.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================================
// 7. mdm.bom（按 bomCode 聚合多行子件导入，展平导出）
// ============================================================================

type bomProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *bomProvider) Key() string            { return "mdm.bom" }
func (p *bomProvider) Name() string           { return "BOM 物料清单" }
func (p *bomProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *bomProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *bomProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "bomCode", Title: "BOM编码", Required: true, Example: "BOM-FG001-V1", Width: 20},
		{Key: "parentItemCode", Title: "成品/母件编码", Required: true, Example: "FG-001", Width: 18},
		{Key: "bomName", Title: "BOM名称", Required: true, Example: "标准版装配件BOM", Width: 24},
		{Key: "bomType", Title: "BOM类型", Options: []string{"standard", "engineering", "customer", "trial"}, Example: "standard", Width: 14},
		{Key: "version", Title: "版本号", Example: "V1.0", Width: 12},
		{Key: "baseQty", Title: "基准产出量", Example: "1", Width: 14},
		{Key: "childItemCode", Title: "子件编码", Required: true, Example: "RAW-001", Width: 18},
		{Key: "unitCode", Title: "子件单位编码", Example: "PCS", Width: 14},
		{Key: "qty", Title: "子件用量", Required: true, Example: "2", Width: 14},
		{Key: "scrapRate", Title: "损耗率(%)", Example: "2", Width: 12},
		{Key: "positionNo", Title: "位号", Example: "U1,U2", Width: 14},
		{Key: "isKey", Title: "关键件", Options: []string{"true", "false"}, Example: "false", Width: 10},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *bomProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows)}

	var items []model.Item
	_ = pgdb.DB(ctx).Find(&items).Error
	itemByCode := make(map[string]model.Item, len(items))
	for _, it := range items {
		itemByCode[it.ItemCode] = it
	}

	var units []model.Unit
	_ = pgdb.DB(ctx).Find(&units).Error
	unitByCode := make(map[string]uuid.UUID, len(units))
	for _, u := range units {
		unitByCode[u.UnitCode] = u.ID
	}

	type groupedBom struct {
		firstRow int
		rowNums  []int
		req      types.SaveBomReq
	}
	order := make([]string, 0)
	groups := make(map[string]*groupedBom)

	for _, r := range rows {
		bomCode := strings.TrimSpace(r.Values["bomCode"])
		parentCode := strings.TrimSpace(r.Values["parentItemCode"])
		bomName := strings.TrimSpace(r.Values["bomName"])
		childCode := strings.TrimSpace(r.Values["childItemCode"])
		if bomCode == "" || parentCode == "" || bomName == "" || childCode == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Message: "BOM编码、成品编码、BOM名称、子件编码不能为空"})
			continue
		}
		parent, ok := itemByCode[parentCode]
		if !ok {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "parentItemCode", Message: "成品/母件物料不存在: " + parentCode})
			continue
		}
		child, ok := itemByCode[childCode]
		if !ok {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "childItemCode", Message: "子件物料不存在: " + childCode})
			continue
		}
		qty, err := parseDecCell(r.Values["qty"])
		if err != nil || !qty.GreaterThan(decimal.Zero) {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "qty", Message: "子件用量必须为大于 0 的数字"})
			continue
		}
		baseQty, err := parseDecCell(r.Values["baseQty"])
		if err != nil || baseQty.IsNegative() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "baseQty", Message: "基准产出量格式无效"})
			continue
		}
		if baseQty.IsZero() {
			baseQty = decimal.NewFromInt(1)
		}
		scrapRate, err := parseDecCell(r.Values["scrapRate"])
		if err != nil || scrapRate.IsNegative() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "scrapRate", Message: "损耗率格式无效"})
			continue
		}
		unitID := child.BaseUnitID
		if uc := strings.TrimSpace(r.Values["unitCode"]); uc != "" {
			uid, ok := unitByCode[uc]
			if !ok {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "unitCode", Message: "计量单位不存在: " + uc})
				continue
			}
			unitID = uid
		}

		grp, exists := groups[bomCode]
		if !exists {
			ver := strings.TrimSpace(r.Values["version"])
			if ver == "" {
				ver = "V1.0"
			}
			grp = &groupedBom{
				firstRow: r.RowNum,
				req: types.SaveBomReq{
					BomCode:      bomCode,
					ParentItemID: parent.ID,
					BomName:      bomName,
					BomType:      service.NormalizeBomType(r.Values["bomType"]),
					Version:      ver,
					BaseQty:      baseQty,
					Remark:       strings.TrimSpace(r.Values["remark"]),
				},
			}
			groups[bomCode] = grp
			order = append(order, bomCode)
		} else if grp.req.ParentItemID != parent.ID {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "parentItemCode", Message: "同一 BOM 编码下的成品编码不一致: " + bomCode})
			continue
		}
		grp.rowNums = append(grp.rowNums, r.RowNum)
		grp.req.Items = append(grp.req.Items, types.SaveBomItemReq{
			LineNo:      len(grp.req.Items) + 1,
			ChildItemID: child.ID,
			UnitID:      unitID,
			Qty:         qty,
			ScrapRate:   scrapRate,
			PositionNo:  strings.TrimSpace(r.Values["positionNo"]),
			IsKey:       parseBoolCell(r.Values["isKey"], false),
		})
	}

	res.TotalDocs = len(order)
	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.FailedRows = len(res.Errors)
		if opts.Mode == "atomic" && len(res.Errors) > 0 {
			res.SuccessRows = 0
		} else {
			for _, code := range order {
				res.SuccessRows += len(groups[code].rowNums)
			}
		}
		return res, nil
	}

	apply := func(execCtx context.Context) error {
		for _, code := range order {
			grp := groups[code]
			var existing model.Bom
			err := pgdb.DB(execCtx).Where("bom_code = ?", code).First(&existing).Error
			if err == nil {
				if _, uErr := p.svc.UpdateBom(execCtx, existing.ID, grp.req); uErr != nil {
					if opts.Mode == "atomic" {
						return uErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: grp.firstRow, Message: uErr.Error()})
					continue
				}
			} else {
				if _, cErr := p.svc.CreateBom(execCtx, grp.req); cErr != nil {
					if opts.Mode == "atomic" {
						return cErr
					}
					res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: grp.firstRow, Message: cErr.Error()})
					continue
				}
			}
			res.SuccessRows += len(grp.rowNums)
		}
		return nil
	}

	if opts.Mode == "atomic" {
		if err := p.svc.InTx(ctx, apply); err != nil {
			res.SuccessRows = 0
			res.FailedRows = len(rows)
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: 1, Message: err.Error()})
			return res, nil
		}
	} else {
		_ = apply(ctx)
	}
	res.FailedRows = len(rows) - res.SuccessRows
	return res, nil
}

func (p *bomProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	db := pgdb.DB(ctx).Model(&model.Bom{})
	if kw := queryStr(query, "keyword"); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("bom_code ILIKE ? OR bom_name ILIKE ?", like, like)
	}
	if bt := queryStr(query, "bomType"); bt != "" {
		db = db.Where("bom_type = ?", bt)
	}
	if st := queryStr(query, "docStatus"); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	var boms []model.Bom
	if err := db.Order("bom_code ASC").Find(&boms).Error; err != nil {
		return err
	}
	if len(boms) == 0 {
		return nil
	}
	bomIDs := make([]uuid.UUID, len(boms))
	itemIDs := make([]uuid.UUID, 0, len(boms)*4)
	for i, b := range boms {
		bomIDs[i] = b.ID
		itemIDs = append(itemIDs, b.ParentItemID)
	}
	var lines []model.BomItem
	if err := pgdb.DB(ctx).Where("bom_id IN ?", bomIDs).Order("bom_id ASC, line_no ASC").Find(&lines).Error; err != nil {
		return err
	}
	linesByBom := make(map[uuid.UUID][]model.BomItem, len(boms))
	unitIDs := make([]uuid.UUID, 0, len(lines))
	for _, li := range lines {
		linesByBom[li.BomID] = append(linesByBom[li.BomID], li)
		itemIDs = append(itemIDs, li.ChildItemID)
		unitIDs = append(unitIDs, li.UnitID)
	}
	itemMap := p.svc.LoadItemsMap(ctx, itemIDs)
	unitMap := p.svc.LoadUnitMap(ctx, service.UniqueUUIDs(unitIDs))

	for _, b := range boms {
		pCode := itemMap[b.ParentItemID].ItemCode
		bLines := linesByBom[b.ID]
		if len(bLines) == 0 {
			if err := w.WriteRow([]any{
				b.BomCode, pCode, b.BomName, b.BomType, b.Version, b.BaseQty.String(),
				"", "", "", "", "", false, b.Remark,
			}); err != nil {
				return err
			}
			continue
		}
		for _, li := range bLines {
			if err := w.WriteRow([]any{
				b.BomCode, pCode, b.BomName, b.BomType, b.Version, b.BaseQty.String(),
				itemMap[li.ChildItemID].ItemCode, unitMap[li.UnitID].UnitCode,
				li.Qty.String(), li.ScrapRate.String(), li.PositionNo, li.IsKey, b.Remark,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
