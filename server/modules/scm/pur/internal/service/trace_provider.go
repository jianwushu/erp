package service

import (
	"context"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/scm/pur/model"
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
		status, label, tag := rfqTraceStatus(m.DocStatus, m.RFQStatus, m.Closed)
		return &billapi.DocSummary{
			BillType:    p.bt,
			BillID:      m.ID.String(),
			BillNo:      m.BillNo,
			DocStatus:   m.DocStatus,
			Closed:      m.Closed,
			Status:      status,
			StatusLabel: label,
			StatusTag:   tag,
			BillDate:    m.BillDate.Format("2006-01-02"),
			Remark:      m.Remark,
		}, nil
	case billtype.PurQuote:
		var m model.PurQuote
		if err := pgdb.DB(ctx).Select("id, bill_no, doc_status, quote_status, quote_date, total_amount_with_tax, remark").First(&m, "id = ?", billID).Error; err != nil {
			return nil, nil
		}
		status, label, tag := quoteTraceStatus(m.DocStatus, m.QuoteStatus)
		return &billapi.DocSummary{
			BillType:      p.bt,
			BillID:        m.ID.String(),
			BillNo:        m.BillNo,
			DocStatus:     m.DocStatus,
			Status:        status,
			StatusLabel:   label,
			StatusTag:     tag,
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

func rfqTraceStatus(docStatus, rfqStatus string, closed bool) (string, string, string) {
	if docStatus == docstate.Voided {
		return string(docstate.StatusVoided), "已作废", "info"
	}
	if closed || rfqStatus == RFQStatusClosed {
		if rfqStatus == RFQStatusAwarded {
			return string(docstate.StatusClosed), "已完结", "success"
		}
		return string(docstate.StatusClosed), "已终止", "danger"
	}
	switch rfqStatus {
	case RFQStatusAwarded:
		return string(docstate.StatusDone), "已定标", "success"
	case RFQStatusEvaluating:
		return string(docstate.StatusInProgress), "评标中", "warning"
	case RFQStatusInquiring:
		return string(docstate.StatusInProgress), "询价中", "primary"
	default:
		return string(docstate.StatusDraft), "草稿", "info"
	}
}

func quoteTraceStatus(docStatus, quoteStatus string) (string, string, string) {
	if docStatus == docstate.Voided {
		return string(docstate.StatusVoided), "已作废", "info"
	}
	switch quoteStatus {
	case QuoteStatusAwarded:
		return string(docstate.StatusDone), "已中标", "success"
	case QuoteStatusConfirmed:
		return string(docstate.StatusApproved), "已确认", "primary"
	case QuoteStatusRejected:
		return string(docstate.StatusRejected), "已退回", "danger"
	case QuoteStatusExpired:
		return string(docstate.StatusClosed), "已过期", "warning"
	default:
		return string(docstate.StatusDraft), "草稿", "info"
	}
}
