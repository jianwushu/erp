package service

import (
	"context"

	billapi "base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/sal/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

type salTraceOnlyProvider struct{ bt string }

func (p *salTraceOnlyProvider) LockLines(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	return map[uuid.UUID]billapi.SourceLineInfo{}, nil
}

func (p *salTraceOnlyProvider) Writeback(_ context.Context, _ []billapi.WritebackItem) error {
	return nil
}

func (p *salTraceOnlyProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	switch p.bt {
	case billtype.SalPriceList:
		var m model.SalPriceList
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, closed, effective_from").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.SalPriceList, docstate.Facts{DocStatus: m.DocStatus, Closed: m.Closed})
		return &billapi.DocSummary{
			BillType:    p.bt,
			BillID:      m.ID.String(),
			BillNo:      m.BillNo,
			DocStatus:   m.DocStatus,
			Closed:      m.Closed,
			Status:      string(proj.Status),
			StatusLabel: proj.Label,
			StatusTag:   proj.Tag,
			BillDate:    m.EffectiveFrom.Format("2006-01-02"),
		}, nil
	case billtype.SalPriceChange:
		var m model.SalPriceChange
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.SalPriceChange, docstate.Facts{DocStatus: m.DocStatus})
		return &billapi.DocSummary{
			BillType:    p.bt,
			BillID:      m.ID.String(),
			BillNo:      m.BillNo,
			DocStatus:   m.DocStatus,
			Status:      string(proj.Status),
			StatusLabel: proj.Label,
			StatusTag:   proj.Tag,
			BillDate:    m.BillDate.Format("2006-01-02"),
		}, nil
	case billtype.SalOrderChange:
		var m model.SalOrderChange
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, new_amount_with_tax").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.SalOrderChange, docstate.Facts{DocStatus: m.DocStatus})
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.NewAmountTax.StringFixed(2),
		}, nil
	case billtype.SalShipment:
		var m model.SalShipment
		if err := pgdb.DB(ctx).Select("id, shipment_no, ship_status, created_at, freight_amount").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.SalShipment, docstate.Facts{ShipStatus: m.ShipStatus})
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.ShipmentNo,
			DocStatus:     m.ShipStatus,
			ExecStatus:    m.ShipStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			BillDate:      m.CreatedAt.Format("2006-01-02"),
			AmountWithTax: m.FreightAmount.StringFixed(2),
		}, nil
	case billtype.SalReturn:
		var m model.SalReturn
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_amount_with_tax").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.SalReturn, docstate.Facts{DocStatus: m.DocStatus})
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			BillDate:      m.BillDate.Format("2006-01-02"),
			AmountWithTax: m.TotalAmountWithTax.StringFixed(2),
		}, nil
	}
	return nil, nil
}
