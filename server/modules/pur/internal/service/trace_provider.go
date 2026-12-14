package service

import (
	"context"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
)

type purTraceOnlyProvider struct{ bt string }

func (p *purTraceOnlyProvider) LockLines(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	return map[uuid.UUID]billapi.SourceLineInfo{}, nil
}

func (p *purTraceOnlyProvider) Writeback(_ context.Context, _ []billapi.WritebackItem) error {
	return nil
}

func (p *purTraceOnlyProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	switch p.bt {
	case billtype.PurPriceList:
		var m model.PurPriceList
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, effective_from").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		return &billapi.DocSummary{
			BillType:  p.bt,
			BillID:    m.ID.String(),
			BillNo:    m.BillNo,
			DocStatus: m.DocStatus,
			BillDate:  m.EffectiveFrom.Format("2006-01-02"),
		}, nil
	case billtype.PurPriceChange:
		var m model.PurPriceChange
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
	case billtype.PurOrderChange:
		var m model.PurOrderChange
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, new_amount_with_tax").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.NewAmountTax.StringFixed(2),
		}, nil
	case billtype.PurReturn:
		var m model.PurReturn
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_amount_with_tax").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalAmountWithTax.StringFixed(2),
		}, nil
	}
	return nil, nil
}
