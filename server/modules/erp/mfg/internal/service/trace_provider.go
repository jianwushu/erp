package service

import (
	"context"

	billapi "base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/mfg/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

type mfgTraceOnlyProvider struct{ bt string }

func (p *mfgTraceOnlyProvider) LockLines(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	return map[uuid.UUID]billapi.SourceLineInfo{}, nil
}

func (p *mfgTraceOnlyProvider) Writeback(_ context.Context, _ []billapi.WritebackItem) error {
	return nil
}

func (p *mfgTraceOnlyProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	switch p.bt {
	case billtype.MfgOrderChange:
		var m model.MfgOrderChange
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.MfgOrderChange, docstate.Facts{DocStatus: m.DocStatus})
		return &billapi.DocSummary{
			BillType:    p.bt,
			BillID:      m.ID.String(),
			BillNo:      m.BillNo,
			DocStatus:   m.DocStatus,
			Status:      string(proj.Status),
			StatusLabel: proj.Label,
			StatusTag:   proj.Tag,
			BillDate:    m.BillDate.Format("2006-01-02"),
			Remark:      m.Remark,
		}, nil
	case billtype.MfgPick:
		var m model.MfgPick
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_qty, total_cost_amount, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.MfgPick, docstate.Facts{DocStatus: m.DocStatus})
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalCostAmount.StringFixed(2),
			TotalQty:      m.TotalQty.String(),
			Remark:        m.Remark,
		}, nil
	case billtype.MfgReturn:
		var m model.MfgReturn
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_qty, total_cost_amount, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.MfgReturn, docstate.Facts{DocStatus: m.DocStatus})
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalCostAmount.StringFixed(2),
			TotalQty:      m.TotalQty.String(),
			Remark:        m.Remark,
		}, nil
	case billtype.MfgReceipt:
		var m model.MfgReceipt
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_good_qty, total_cost_amount, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.MfgReceipt, docstate.Facts{DocStatus: m.DocStatus})
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalCostAmount.StringFixed(2),
			TotalQty:      m.TotalGoodQty.String(),
			Remark:        m.Remark,
		}, nil
	}
	return nil, nil
}
