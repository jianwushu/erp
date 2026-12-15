package service

import (
	"context"
	"sort"
	"strings"
	"time"

	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PeriodSummaryRow 收发存汇总表行视图（金额列经 erp:field:inv_cost 脱敏）。
type PeriodSummaryRow struct {
	WarehouseID uuid.UUID        `json:"warehouseId"`
	WhName      string           `json:"whName,omitempty"`
	ItemID      uuid.UUID        `json:"itemId"`
	ItemCode    string           `json:"itemCode,omitempty"`
	ItemName    string           `json:"itemName,omitempty"`
	Spec        string           `json:"spec,omitempty"`
	UnitName    string           `json:"unitName,omitempty"`
	BeginQty    decimal.Decimal  `json:"beginQty"`
	BeginAmount *decimal.Decimal `json:"beginAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	InQty       decimal.Decimal  `json:"inQty"`
	InAmount    *decimal.Decimal `json:"inAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	OutQty      decimal.Decimal  `json:"outQty"`
	OutAmount   *decimal.Decimal `json:"outAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EndQty      decimal.Decimal  `json:"endQty"`
	EndAmount   *decimal.Decimal `json:"endAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AvgCost     *decimal.Decimal `json:"avgCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
}

// AggregatePeriodSummary 纯函数：根据期初结存流水 + 本期库存流水聚合收发存汇总表。
func AggregatePeriodSummary(beforeLedgers, periodLedgers []model.InvLedger) []PeriodSummaryRow {
	type key struct {
		whID   uuid.UUID
		itemID uuid.UUID
	}
	type acc struct {
		whID   uuid.UUID
		itemID uuid.UUID
		bQty   decimal.Decimal
		bAmt   decimal.Decimal
		inQty  decimal.Decimal
		inAmt  decimal.Decimal
		outQty decimal.Decimal
		outAmt decimal.Decimal
	}
	m := make(map[key]*acc)
	get := func(whID, itemID uuid.UUID) *acc {
		k := key{whID: whID, itemID: itemID}
		if a, ok := m[k]; ok {
			return a
		}
		a := &acc{whID: whID, itemID: itemID}
		m[k] = a
		return a
	}

	for _, l := range beforeLedgers {
		a := get(l.WarehouseID, l.ItemID)
		if l.Direction == invapi.DirectionIn {
			a.bQty = a.bQty.Add(l.Qty)
			a.bAmt = a.bAmt.Add(l.Amount)
		} else if l.Direction == invapi.DirectionOut {
			a.bQty = a.bQty.Sub(l.Qty)
			a.bAmt = a.bAmt.Sub(l.Amount)
		}
	}
	for _, l := range periodLedgers {
		a := get(l.WarehouseID, l.ItemID)
		if l.Direction == invapi.DirectionIn {
			a.inQty = a.inQty.Add(l.Qty)
			a.inAmt = a.inAmt.Add(l.Amount)
		} else if l.Direction == invapi.DirectionOut {
			a.outQty = a.outQty.Add(l.Qty)
			a.outAmt = a.outAmt.Add(l.Amount)
		}
	}

	out := make([]PeriodSummaryRow, 0, len(m))
	for _, a := range m {
		bAmt := money.RoundAmount(a.bAmt)
		inAmt := money.RoundAmount(a.inAmt)
		outAmt := money.RoundAmount(a.outAmt)
		endQty := a.bQty.Add(a.inQty).Sub(a.outQty)
		endAmt := money.RoundAmount(bAmt.Add(inAmt).Sub(outAmt))
		if endQty.IsZero() {
			endAmt = decimal.Zero
		}
		avgCost := decimal.Zero
		if endQty.IsPositive() {
			avgCost = money.RoundPrice(endAmt.Div(endQty))
		}
		out = append(out, PeriodSummaryRow{
			WarehouseID: a.whID,
			ItemID:      a.itemID,
			BeginQty:    a.bQty,
			BeginAmount: &bAmt,
			InQty:       a.inQty,
			InAmount:    &inAmt,
			OutQty:      a.outQty,
			OutAmount:   &outAmt,
			EndQty:      endQty,
			EndAmount:   &endAmt,
			AvgCost:     &avgCost,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if c := strings.Compare(out[i].WarehouseID.String(), out[j].WarehouseID.String()); c != 0 {
			return c < 0
		}
		return strings.Compare(out[i].ItemID.String(), out[j].ItemID.String()) < 0
	})
	return out
}

func periodRange(year, month int) (time.Time, time.Time) {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, 0)
	return start, end
}

// GetSummary 收发存汇总表查询（直接按流水实时计算，金额列自动脱敏）。
func (s *Service) GetSummary(ctx context.Context, year, month int, whID *uuid.UUID) ([]PeriodSummaryRow, error) {
	if year < 2000 || year > 2100 || month < 1 || month > 12 {
		return nil, httpx.BadRequest("无效的查询年月")
	}
	if whID != nil {
		if err := s.checkWarehousePerm(ctx, *whID); err != nil {
			return nil, err
		}
	}

	db := pgdb.DB(ctx)
	start, end := periodRange(year, month)

	var whScope []uuid.UUID
	if whID != nil {
		whScope = []uuid.UUID{*whID}
	} else if s.mdm != nil {
		scope, err := s.mdm.UserWarehouses(ctx)
		if err != nil {
			return nil, err
		}
		if !scope.All {
			if len(scope.WarehouseIDs) == 0 {
				return []PeriodSummaryRow{}, nil
			}
			whScope = scope.WarehouseIDs
		}
	}

	var beforeLedgers []model.InvLedger
	qBefore := db.Where("posted_at < ?", start)
	if len(whScope) > 0 {
		qBefore = qBefore.Where("warehouse_id IN ?", whScope)
	}
	if err := qBefore.Find(&beforeLedgers).Error; err != nil {
		return nil, httpx.Internal("查询期初库存流水失败", err)
	}

	var periodLedgers []model.InvLedger
	qPeriod := db.Where("posted_at >= ? AND posted_at < ?", start, end)
	if len(whScope) > 0 {
		qPeriod = qPeriod.Where("warehouse_id IN ?", whScope)
	}
	if err := qPeriod.Find(&periodLedgers).Error; err != nil {
		return nil, httpx.Internal("查询本期库存流水失败", err)
	}

	rows := AggregatePeriodSummary(beforeLedgers, periodLedgers)

	if s.mdm != nil && len(rows) > 0 {
		whIDs := make([]uuid.UUID, 0)
		itemIDs := make([]uuid.UUID, 0)
		whSeen := make(map[uuid.UUID]struct{})
		itemSeen := make(map[uuid.UUID]struct{})
		for _, r := range rows {
			if _, ok := whSeen[r.WarehouseID]; !ok {
				whSeen[r.WarehouseID] = struct{}{}
				whIDs = append(whIDs, r.WarehouseID)
			}
			if _, ok := itemSeen[r.ItemID]; !ok {
				itemSeen[r.ItemID] = struct{}{}
				itemIDs = append(itemIDs, r.ItemID)
			}
		}
		whMap, _ := s.mdm.GetWarehouses(ctx, whIDs)
		itemMap, _ := s.mdm.GetItems(ctx, itemIDs)
		for i := range rows {
			rows[i].WhName = whMap[rows[i].WarehouseID].WhName
			it := itemMap[rows[i].ItemID]
			rows[i].ItemCode = it.ItemCode
			rows[i].ItemName = it.ItemName
			rows[i].Spec = it.Spec
			rows[i].UnitName = it.BaseUnitName
		}
	}

	mask.Apply(ctx, &rows)
	return rows, nil
}
