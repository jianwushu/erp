package service

import (
	"context"
	"strings"

	salapi "base-admin/modules/sal/api"
	"base-admin/modules/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ListDemandSources 列出可进入计划需求池的销售来源单据（sal_order / sal_forecast / sal_opportunity）。
func (s *Service) ListDemandSources(ctx context.Context, sourceType string) ([]salapi.DemandSourceDoc, error) {
	st := strings.TrimSpace(sourceType)
	var out []salapi.DemandSourceDoc
	if st == "" || st == billtype.SalOrder {
		docs, err := s.listOrderDemandSources(ctx)
		if err != nil {
			return nil, err
		}
		out = append(out, docs...)
	}
	if st == "" || st == billtype.SalForecast {
		docs, err := s.listForecastDemandSources(ctx)
		if err != nil {
			return nil, err
		}
		out = append(out, docs...)
	}
	if st == "" || st == billtype.SalOpportunity {
		docs, err := s.listOppDemandSources(ctx)
		if err != nil {
			return nil, err
		}
		out = append(out, docs...)
	}
	return out, nil
}

// GetDemandSource 读取单张销售来源单据的需求行（供销售一键下达生产与单据级 MRP 使用）。
func (s *Service) GetDemandSource(ctx context.Context, sourceType string, sourceID uuid.UUID) (*salapi.DemandSourceDoc, error) {
	db := pgdb.DB(ctx)
	switch strings.TrimSpace(sourceType) {
	case billtype.SalOrder:
		var head model.SalOrder
		if err := db.Where("id = ?", sourceID).First(&head).Error; err != nil {
			return nil, err
		}
		var items []model.SalOrderItem
		if err := db.Where("order_id = ? AND closed = false", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return nil, err
		}
		cid := head.CustomerID
		doc := &salapi.DemandSourceDoc{
			SourceType:  billtype.SalOrder,
			SourceID:    head.ID,
			BillNo:      head.BillNo,
			BillDate:    head.BillDate,
			CustomerID:  &cid,
			PlanTrackNo: head.PlanTrackNo,
			WinProb:     decimal.NewFromInt(100),
		}
		for _, it := range items {
			exp := it.ExpectedDate
			if exp == nil {
				exp = head.ExpectedDate
			}
			wh := it.WarehouseID
			if wh == nil {
				wh = head.WarehouseID
			}
			doc.Lines = append(doc.Lines, salapi.DemandSourceLine{
				LineID:       it.ID,
				LineNo:       it.LineNo,
				ItemID:       it.ItemID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				BaseQty:      it.BaseQty,
				DeliveredQty: it.ExecutedQty,
				ExpectedDate: exp,
				WarehouseID:  wh,
				Remark:       it.Remark,
			})
		}
		return doc, nil

	case billtype.SalForecast:
		var head model.SalForecast
		if err := db.Where("id = ?", sourceID).First(&head).Error; err != nil {
			return nil, err
		}
		var items []model.SalForecastItem
		if err := db.Where("forecast_id = ? AND closed = false", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return nil, err
		}
		doc := &salapi.DemandSourceDoc{
			SourceType: billtype.SalForecast,
			SourceID:   head.ID,
			BillNo:     head.BillNo,
			BillDate:   head.BillDate,
			CustomerID: head.CustomerID,
			WinProb:    decimal.NewFromInt(100),
		}
		for _, it := range items {
			exp := it.ExpectedDate
			if exp == nil {
				d := head.PeriodEnd
				exp = &d
			}
			doc.Lines = append(doc.Lines, salapi.DemandSourceLine{
				LineID:       it.ID,
				LineNo:       it.LineNo,
				ItemID:       it.ItemID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				BaseQty:      it.BaseQty,
				DeliveredQty: it.ConsumedQty,
				ExpectedDate: exp,
				Remark:       it.Remark,
			})
		}
		return doc, nil

	case billtype.SalOpportunity:
		var head model.SalOpportunity
		if err := db.Where("id = ?", sourceID).First(&head).Error; err != nil {
			return nil, err
		}
		var items []model.SalOpportunityItem
		if err := db.Where("opportunity_id = ? AND closed = false", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return nil, err
		}
		cid := head.CustomerID
		doc := &salapi.DemandSourceDoc{
			SourceType:  billtype.SalOpportunity,
			SourceID:    head.ID,
			BillNo:      head.BillNo,
			BillDate:    head.BillDate,
			CustomerID:  &cid,
			PlanTrackNo: head.PlanTrackNo,
			WinProb:     head.WinProb,
		}
		for _, it := range items {
			exp := it.ExpectedDate
			if exp == nil {
				exp = head.ExpectedCloseDate
			}
			doc.Lines = append(doc.Lines, salapi.DemandSourceLine{
				LineID:       it.ID,
				LineNo:       it.LineNo,
				ItemID:       it.ItemID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				BaseQty:      it.BaseQty,
				ExpectedDate: exp,
				Remark:       it.Remark,
			})
		}
		return doc, nil

	default:
		return nil, httpx.BadRequest("不支持的需求来源类型: " + sourceType)
	}
}

func (s *Service) listOrderDemandSources(ctx context.Context) ([]salapi.DemandSourceDoc, error) {
	db := pgdb.DB(ctx)
	var heads []model.SalOrder
	if err := db.Where("doc_status = ? AND closed = false AND exec_status <> ?", docstate.Approved, docstate.ExecDone).
		Order("bill_date ASC").Find(&heads).Error; err != nil {
		return nil, err
	}
	if len(heads) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(heads))
	for _, h := range heads {
		ids = append(ids, h.ID)
	}
	var items []model.SalOrderItem
	if err := db.Where("order_id IN ? AND closed = false", ids).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	byHead := make(map[uuid.UUID][]model.SalOrderItem, len(heads))
	for _, it := range items {
		byHead[it.OrderID] = append(byHead[it.OrderID], it)
	}
	out := make([]salapi.DemandSourceDoc, 0, len(heads))
	for _, h := range heads {
		cid := h.CustomerID
		doc := salapi.DemandSourceDoc{
			SourceType:  billtype.SalOrder,
			SourceID:    h.ID,
			BillNo:      h.BillNo,
			BillDate:    h.BillDate,
			CustomerID:  &cid,
			PlanTrackNo: h.PlanTrackNo,
			WinProb:     decimal.NewFromInt(100),
		}
		for _, it := range byHead[h.ID] {
			exp := it.ExpectedDate
			if exp == nil {
				exp = h.ExpectedDate
			}
			wh := it.WarehouseID
			if wh == nil {
				wh = h.WarehouseID
			}
			doc.Lines = append(doc.Lines, salapi.DemandSourceLine{
				LineID:       it.ID,
				LineNo:       it.LineNo,
				ItemID:       it.ItemID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				BaseQty:      it.BaseQty,
				DeliveredQty: it.ExecutedQty,
				ExpectedDate: exp,
				WarehouseID:  wh,
				Remark:       it.Remark,
			})
		}
		if len(doc.Lines) > 0 {
			out = append(out, doc)
		}
	}
	return out, nil
}

func (s *Service) listForecastDemandSources(ctx context.Context) ([]salapi.DemandSourceDoc, error) {
	db := pgdb.DB(ctx)
	var heads []model.SalForecast
	if err := db.Where("doc_status = ? AND closed = false", docstate.Approved).
		Order("period_start ASC").Find(&heads).Error; err != nil {
		return nil, err
	}
	if len(heads) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(heads))
	for _, h := range heads {
		ids = append(ids, h.ID)
	}
	var items []model.SalForecastItem
	if err := db.Where("forecast_id IN ? AND closed = false", ids).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	byHead := make(map[uuid.UUID][]model.SalForecastItem, len(heads))
	for _, it := range items {
		byHead[it.ForecastID] = append(byHead[it.ForecastID], it)
	}
	out := make([]salapi.DemandSourceDoc, 0, len(heads))
	for _, h := range heads {
		doc := salapi.DemandSourceDoc{
			SourceType: billtype.SalForecast,
			SourceID:   h.ID,
			BillNo:     h.BillNo,
			BillDate:   h.BillDate,
			CustomerID: h.CustomerID,
			WinProb:    decimal.NewFromInt(100),
		}
		for _, it := range byHead[h.ID] {
			exp := it.ExpectedDate
			if exp == nil {
				d := h.PeriodEnd
				exp = &d
			}
			doc.Lines = append(doc.Lines, salapi.DemandSourceLine{
				LineID:       it.ID,
				LineNo:       it.LineNo,
				ItemID:       it.ItemID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				BaseQty:      it.BaseQty,
				DeliveredQty: it.ConsumedQty,
				ExpectedDate: exp,
				Remark:       it.Remark,
			})
		}
		if len(doc.Lines) > 0 {
			out = append(out, doc)
		}
	}
	return out, nil
}

func (s *Service) listOppDemandSources(ctx context.Context) ([]salapi.DemandSourceDoc, error) {
	db := pgdb.DB(ctx)
	minProb := defaultMinOppPlanProb
	if s.bill != nil {
		minProb = s.bill.GetDecimal(ctx, "sal.opp.min_plan_prob", defaultMinOppPlanProb)
	}
	var heads []model.SalOpportunity
	if err := db.Where("closed = false AND stage NOT IN ? AND win_prob >= ?", []string{salapi.OppStageLost}, minProb).
		Order("bill_date ASC").Find(&heads).Error; err != nil {
		return nil, err
	}
	if len(heads) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(heads))
	for _, h := range heads {
		ids = append(ids, h.ID)
	}
	var items []model.SalOpportunityItem
	if err := db.Where("opportunity_id IN ? AND closed = false", ids).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	byHead := make(map[uuid.UUID][]model.SalOpportunityItem, len(heads))
	for _, it := range items {
		byHead[it.OpportunityID] = append(byHead[it.OpportunityID], it)
	}
	out := make([]salapi.DemandSourceDoc, 0, len(heads))
	for _, h := range heads {
		cid := h.CustomerID
		doc := salapi.DemandSourceDoc{
			SourceType:  billtype.SalOpportunity,
			SourceID:    h.ID,
			BillNo:      h.BillNo,
			BillDate:    h.BillDate,
			CustomerID:  &cid,
			PlanTrackNo: h.PlanTrackNo,
			WinProb:     h.WinProb,
		}
		for _, it := range byHead[h.ID] {
			exp := it.ExpectedDate
			if exp == nil {
				exp = h.ExpectedCloseDate
			}
			doc.Lines = append(doc.Lines, salapi.DemandSourceLine{
				LineID:       it.ID,
				LineNo:       it.LineNo,
				ItemID:       it.ItemID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				BaseQty:      it.BaseQty,
				ExpectedDate: exp,
				Remark:       it.Remark,
			})
		}
		if len(doc.Lines) > 0 {
			out = append(out, doc)
		}
	}
	return out, nil
}
