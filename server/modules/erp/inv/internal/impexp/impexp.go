package impexp

import (
	"context"
	"fmt"
	"strings"
	"time"

	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/modules/erp/inv/internal/service"
	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/modules/erp/inv/model"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Perms 由上层 inv.Module 传入期初库存导入导出权限码，避免循环引用。
type Perms struct {
	InitImport authz.Perm
	InitExport authz.Perm
}

// Register 注册 inv.init 导入导出 Provider。
func Register(reg erpimpexp.Registry, svc *service.Service, perms Perms) {
	if reg == nil {
		return
	}
	reg.RegisterProvider(&initImpexpProvider{
		svc:        svc,
		importPerm: perms.InitImport,
		exportPerm: perms.InitExport,
	})
}

// initImpexpProvider 期初库存单（inv.init）导入导出 Provider。
type initImpexpProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *initImpexpProvider) Key() string            { return "inv.init" }
func (p *initImpexpProvider) Name() string           { return "期初库存单" }
func (p *initImpexpProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *initImpexpProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *initImpexpProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "warehouseId", Title: "仓库ID", Required: true, IsHeader: true, Width: 36},
		{Key: "billDate", Title: "单据日期", Example: "2026-01-01", IsHeader: true, Width: 14},
		{Key: "itemCode", Title: "物料编码", Required: true, Example: "ITM-001", Width: 18},
		{Key: "batchNo", Title: "批次号", Example: "B20260101", Width: 18},
		{Key: "stockStatus", Title: "库存状态", Options: []string{"normal", "inspect", "frozen"}, Example: "normal", Width: 12},
		{Key: "qty", Title: "期初数量", Required: true, Example: "100", Width: 14},
		{Key: "unitCost", Title: "期初单价", Example: "12.50", Width: 14, MaskPerm: mask.PermInvCost},
		{Key: "amount", Title: "期初金额", Example: "1250.00", Width: 14, MaskPerm: mask.PermInvCost},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *initImpexpProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows)}

	type docGroup struct {
		whID     uuid.UUID
		billDate time.Time
		rowNums  []int
		items    []invtypes.InitItemReq
	}
	groupOrder := make([]string, 0)
	groups := make(map[string]*docGroup)
	itemCache := make(map[string]*mdmapi.ItemInfo)

	mdmSvc := p.svc.MDM()

	for _, r := range rows {
		whRaw := strings.TrimSpace(r.Values["warehouseId"])
		whID, err := uuid.Parse(whRaw)
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "warehouseId", Message: "仓库ID格式无效"})
			continue
		}

		billDate := time.Now()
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
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "qty", Message: "期初数量必须为大于 0 的数值"})
			continue
		}

		unitCost := decimal.Zero
		if rawUC := strings.TrimSpace(r.Values["unitCost"]); rawUC != "" {
			v, err := decimal.NewFromString(rawUC)
			if err != nil || v.IsNegative() {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "unitCost", Message: "期初单价不能为负"})
				continue
			}
			unitCost = v
		}

		amount := decimal.Zero
		if rawAmt := strings.TrimSpace(r.Values["amount"]); rawAmt != "" {
			v, err := decimal.NewFromString(rawAmt)
			if err != nil || v.IsNegative() {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "amount", Message: "期初金额不能为负"})
				continue
			}
			amount = v
		}

		gk := strings.TrimSpace(r.GroupKey)
		if gk == "" {
			gk = fmt.Sprintf("%s|%s", whID.String(), billDate.Format("2006-01-02"))
		}
		g, exists := groups[gk]
		if !exists {
			g = &docGroup{whID: whID, billDate: billDate}
			groups[gk] = g
			groupOrder = append(groupOrder, gk)
		}
		g.rowNums = append(g.rowNums, r.RowNum)
		g.items = append(g.items, invtypes.InitItemReq{
			ItemID:      itemInfo.ID,
			BatchNo:     strings.TrimSpace(r.Values["batchNo"]),
			StockStatus: service.NormalizeStockStatus(r.Values["stockStatus"]),
			Qty:         qty,
			UnitCost:    unitCost,
			Amount:      amount,
			Remark:      strings.TrimSpace(r.Values["remark"]),
		})
	}

	res.TotalDocs = len(groupOrder)
	res.FailedRows = len(res.Errors)

	if opts.DryRun || (opts.Mode == "atomic" && len(res.Errors) > 0) {
		res.SuccessRows = res.TotalRows - res.FailedRows
		return res, nil
	}

	for _, gk := range groupOrder {
		g := groups[gk]
		_, err := p.svc.CreateInit(ctx, invtypes.SaveInitReq{
			BillDate:      g.billDate,
			WarehouseID:   g.whID,
			DocStatus:     docstate.Draft,
			SourceChannel: docstate.ChannelImport,
			Remark:        "Excel 批量导入期初库存",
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

func (p *initImpexpProvider) Export(ctx context.Context, query map[string]any, w erpimpexp.RowWriter) error {
	mdmSvc := p.svc.MDM()
	db := pgdb.DB(ctx).Model(&model.InvInit{})
	if mdmSvc != nil {
		var err error
		db, err = mdmSvc.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return err
		}
	}
	if query != nil {
		if rawWh, ok := query["warehouseId"]; ok && rawWh != nil {
			if id, err := uuid.Parse(strings.TrimSpace(fmt.Sprint(rawWh))); err == nil {
				db = db.Where("warehouse_id = ?", id)
			}
		}
		if rawStatus, ok := query["docStatus"]; ok && rawStatus != nil {
			if st := strings.TrimSpace(fmt.Sprint(rawStatus)); st != "" {
				db = db.Where("doc_status = ?", st)
			}
		}
	}

	var docs []model.InvInit
	if err := db.Order("bill_date DESC, created_at DESC").Find(&docs).Error; err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}
	docMap := make(map[uuid.UUID]model.InvInit, len(docs))
	docIDs := make([]uuid.UUID, 0, len(docs))
	for _, d := range docs {
		docMap[d.ID] = d
		docIDs = append(docIDs, d.ID)
	}

	var items []model.InvInitItem
	if err := pgdb.DB(ctx).Where("init_id IN ?", docIDs).Order("init_id ASC, line_no ASC").Find(&items).Error; err != nil {
		return err
	}

	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if mdmSvc != nil && len(itemIDs) > 0 {
		if m, err := mdmSvc.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
	}

	canSeeCost := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeeCost = sc.HasPerm(mask.PermInvCost)
	}

	for _, it := range items {
		d := docMap[it.InitID]
		var ucVal, amtVal any
		if canSeeCost {
			ucVal = it.UnitCost.String()
			amtVal = it.Amount.String()
		} else {
			ucVal = ""
			amtVal = ""
		}
		if err := w.WriteRow([]any{
			d.WarehouseID.String(),
			d.BillDate.Format("2006-01-02"),
			itemMap[it.ItemID].ItemCode,
			it.BatchNo,
			it.StockStatus,
			it.Qty.String(),
			ucVal,
			amtVal,
			it.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}
