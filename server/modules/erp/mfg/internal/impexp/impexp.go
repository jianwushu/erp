package impexp

import (
	"context"
	"strings"
	"time"

	erpimpexp "base-admin/pkg/appkit/impexp"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mfg/internal/service"
	mfgtypes "base-admin/modules/erp/mfg/internal/types"
	"base-admin/modules/erp/mfg/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Perms 由 mfg.Module 传入导入导出权限码。
type Perms struct {
	OrderImport authz.Perm
	OrderExport authz.Perm
}

// Register 向 impexp 中台注册 mfg.order 导入导出 Provider。
func Register(reg erpimpexp.Registry, svc *service.Service, perms Perms) {
	if reg == nil {
		return
	}
	reg.RegisterProvider(&orderProvider{
		svc:        svc,
		importPerm: perms.OrderImport,
		exportPerm: perms.OrderExport,
	})
}

type orderProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *orderProvider) Key() string            { return "mfg.order" }
func (p *orderProvider) Name() string           { return "生产订单" }
func (p *orderProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *orderProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *orderProvider) TemplateColumns() []erpimpexp.ColumnDef {
	return []erpimpexp.ColumnDef{
		{Key: "itemCode", Title: "产成品物料编码", Required: true, Example: "FG-001", Width: 18},
		{Key: "planQty", Title: "计划产量", Required: true, Example: "100", Width: 12},
		{Key: "planStartDate", Title: "计划开工日", Example: "2026-12-15", Width: 14},
		{Key: "planEndDate", Title: "计划完工日", Example: "2026-12-22", Width: 14},
		{Key: "planTrackNo", Title: "MTO跟踪号(可选)", Example: "TRK-SO001", Width: 18},
		{Key: "priority", Title: "优先级(1-9)", Example: "5", Width: 12},
		{Key: "estTotalCost", Title: "预估总成本", Width: 14, MaskPerm: mask.PermInvCost},
		{Key: "actualTotalCost", Title: "实际总成本", Width: 14, MaskPerm: mask.PermInvCost},
		{Key: "remark", Title: "备注", Width: 24},
	}
}

func (p *orderProvider) ValidateAndImport(ctx context.Context, rows []erpimpexp.Row, opts erpimpexp.ImportOpts) (*erpimpexp.ImportResult, error) {
	res := &erpimpexp.ImportResult{TotalRows: len(rows)}
	mdmSvc := p.svc.MDM()
	itemCache := make(map[string]*mdmapi.ItemInfo)

	for _, r := range rows {
		code := strings.TrimSpace(r.Values["itemCode"])
		if code == "" {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "产成品物料编码不能为空"})
			continue
		}
		itemInfo, ok := itemCache[code]
		if !ok {
			if mdmSvc == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "基础资料服务未就绪"})
				continue
			}
			info, err := mdmSvc.GetItemByCode(ctx, code)
			if err != nil || info == nil {
				res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: "未找到物料编码: " + code})
				continue
			}
			itemCache[code] = info
			itemInfo = info
		}

		qty, err := decimal.NewFromString(strings.TrimSpace(r.Values["planQty"]))
		if err != nil || !qty.IsPositive() {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "planQty", Message: "计划产量必须为正数"})
			continue
		}

		var startDate, endDate *time.Time
		if raw := strings.TrimSpace(r.Values["planStartDate"]); raw != "" {
			if d, err := time.Parse("2006-01-02", raw); err == nil {
				startDate = &d
			}
		}
		if raw := strings.TrimSpace(r.Values["planEndDate"]); raw != "" {
			if d, err := time.Parse("2006-01-02", raw); err == nil {
				endDate = &d
			}
		}

		if opts.DryRun {
			res.SuccessRows++
			continue
		}
		_, err = p.svc.CreateOrder(ctx, mfgtypes.SaveOrderReq{
			BillDate:      time.Now(),
			ItemID:        itemInfo.ID,
			UnitID:        itemInfo.BaseUnitID,
			PlanQty:       qty,
			PlanStartDate: startDate,
			PlanEndDate:   endDate,
			PlanTrackNo:   strings.TrimSpace(r.Values["planTrackNo"]),
			Priority:      5,
			SourceChannel: docstate.ChannelImport,
			Remark:        strings.TrimSpace(r.Values["remark"]),
		})
		if err != nil {
			res.Errors = append(res.Errors, erpimpexp.RowError{RowNum: r.RowNum, Field: "itemCode", Message: err.Error()})
			continue
		}
		res.SuccessRows++
	}
	res.FailedRows = len(res.Errors)
	return res, nil
}

func (p *orderProvider) Export(ctx context.Context, _ map[string]any, w erpimpexp.RowWriter) error {
	var rows []model.MfgOrder
	if err := pgdb.DB(ctx).Order("created_at DESC").Limit(2000).Find(&rows).Error; err != nil {
		return err
	}
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if p.svc.MDM() != nil && len(itemIDs) > 0 {
		itemMap, _ = p.svc.MDM().GetItems(ctx, itemIDs)
	}
	canSeeCost := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeeCost = sc.HasPerm(mask.PermInvCost)
	}
	for _, r := range rows {
		it := itemMap[r.ItemID]
		var estCostVal, actCostVal any = "", ""
		if canSeeCost {
			estCostVal = r.EstTotalCost.StringFixed(2)
			actCostVal = r.ActualTotalCost.StringFixed(2)
		}
		startStr := ""
		if r.PlanStartDate != nil {
			startStr = r.PlanStartDate.Format("2006-01-02")
		}
		endStr := ""
		if r.PlanEndDate != nil {
			endStr = r.PlanEndDate.Format("2006-01-02")
		}
		if err := w.WriteRow([]any{
			it.ItemCode,
			r.PlanQty.String(),
			startStr,
			endStr,
			r.PlanTrackNo,
			r.Priority,
			estCostVal,
			actCostVal,
			r.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}
