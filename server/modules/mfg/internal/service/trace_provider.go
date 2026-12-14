package service

import (
	"context"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/mfg/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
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
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		return &billapi.DocSummary{
			BillType:  p.bt,
			BillID:    m.ID.String(),
			BillNo:    m.BillNo,
			DocStatus: m.DocStatus,
			BillDate:  m.BillDate.Format("2006-01-02"),
		}, nil
	case billtype.MfgPick:
		var m model.MfgPick
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_cost_amount").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalCostAmount.StringFixed(2),
		}, nil
	case billtype.MfgReturn:
		var m model.MfgReturn
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_cost_amount").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalCostAmount.StringFixed(2),
		}, nil
	case billtype.MfgReceipt:
		var m model.MfgReceipt
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_cost_amount").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalCostAmount.StringFixed(2),
		}, nil
	}
	return nil, nil
}
