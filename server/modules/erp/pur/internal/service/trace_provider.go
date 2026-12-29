package service

import (
	"context"

	billapi "base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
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
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, closed, effective_from, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.PurPriceList, docstate.Facts{DocStatus: m.DocStatus, Closed: m.Closed})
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
			Remark:      m.Remark,
		}, nil
	case billtype.PurPriceChange:
		var m model.PurPriceChange
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.PurPriceChange, docstate.Facts{DocStatus: m.DocStatus})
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
	case billtype.PurRFQ:
		var m model.PurRFQ
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, rfq_status, closed, bill_date, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.PurRFQ, docstate.Facts{
			DocStatus: m.DocStatus,
			RFQStatus: m.RFQStatus,
			Closed:    m.Closed,
		})
		return &billapi.DocSummary{
			BillType:    p.bt,
			BillID:      m.ID.String(),
			BillNo:      m.BillNo,
			DocStatus:   m.DocStatus,
			Closed:      m.Closed,
			Status:      string(proj.Status),
			StatusLabel: proj.Label,
			StatusTag:   proj.Tag,
			BillDate:    m.BillDate.Format("2006-01-02"),
			Remark:      m.Remark,
		}, nil
	case billtype.PurQuote:
		var m model.PurQuote
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, quote_status, quote_date, total_amount_with_tax, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.PurQuote, docstate.Facts{
			DocStatus:   m.DocStatus,
			QuoteStatus: m.QuoteStatus,
		})
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			BillDate:      m.QuoteDate.Format("2006-01-02"),
			AmountWithTax: m.TotalAmountWithTax.StringFixed(2),
			Remark:        m.Remark,
		}, nil
	case billtype.PurOrderChange:
		var m model.PurOrderChange
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, new_amount_with_tax").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.PurOrderChange, docstate.Facts{DocStatus: m.DocStatus})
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
	case billtype.PurShipment:
		var m model.PurShipment
		if err := pgdb.DB(ctx).Select("id, shipment_no, ship_status, shipped_at, delivered_at, carrier, tracking_no, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.PurShipment, docstate.Facts{ShipStatus: m.ShipStatus})
		dateStr := ""
		if m.ShippedAt != nil {
			dateStr = m.ShippedAt.Format("2006-01-02")
		}
		remark := m.Remark
		if m.Carrier != "" || m.TrackingNo != "" {
			info := m.Carrier
			if m.TrackingNo != "" {
				if info != "" {
					info += " / "
				}
				info += m.TrackingNo
			}
			if remark != "" {
				remark = info + "；" + remark
			} else {
				remark = info
			}
		}
		return &billapi.DocSummary{
			BillType:    p.bt,
			BillID:      m.ID.String(),
			BillNo:      m.ShipmentNo,
			DocStatus:   m.ShipStatus,
			Status:      string(proj.Status),
			StatusLabel: proj.Label,
			StatusTag:   proj.Tag,
			BillDate:    dateStr,
			Remark:      remark,
		}, nil
	case billtype.PurReturn:
		var m model.PurReturn
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, bill_date, total_amount_with_tax").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		proj := docstate.Project(billtype.PurReturn, docstate.Facts{DocStatus: m.DocStatus})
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
