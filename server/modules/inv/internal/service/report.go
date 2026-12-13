package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	invapi "base-admin/modules/inv/api"
	"base-admin/modules/inv/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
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

// PeriodCloseReq 月结关账入参。
type PeriodCloseReq struct {
	Year  int `json:"year" binding:"required"`
	Month int `json:"month" binding:"required"`
}

// PeriodCloseResp 月结关账结果。
type PeriodCloseResp struct {
	Year           int              `json:"year"`
	Month          int              `json:"month"`
	SnapshotCount  int              `json:"snapshotCount"`
	TotalEndQty    decimal.Decimal  `json:"totalEndQty"`
	TotalEndAmount *decimal.Decimal `json:"totalEndAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ClosedAt       time.Time        `json:"closedAt"`
}

// AggregatePeriodSummary 纯函数：根据上期结存快照 + 本期库存流水聚合收发存汇总表（可独立单测）。
func AggregatePeriodSummary(prevBalances []model.InvPeriodBalance, ledgers []model.InvLedger) []PeriodSummaryRow {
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

	for _, pb := range prevBalances {
		a := get(pb.WarehouseID, pb.ItemID)
		a.bQty = a.bQty.Add(pb.EndQty)
		a.bAmt = a.bAmt.Add(pb.EndAmount)
	}
	for _, l := range ledgers {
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

func prevYearMonth(year, month int) (int, int) {
	if month == 1 {
		return year - 1, 12
	}
	return year, month - 1
}

func periodRange(year, month int) (time.Time, time.Time) {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, 0)
	return start, end
}

// GetSummary 收发存汇总表查询（金额列自动脱敏）。
func (s *Service) GetSummary(ctx context.Context, year, month int, whID *uuid.UUID) ([]PeriodSummaryRow, error) {
	if year < 2000 || year > 2100 || month < 1 || month > 12 {
		return nil, httpx.BadRequest("无效的会计期间年月")
	}
	if whID != nil {
		if err := s.checkWarehousePerm(ctx, *whID); err != nil {
			return nil, err
		}
	}

	db := pgdb.DB(ctx)
	prevY, prevM := prevYearMonth(year, month)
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

	var prevBalances []model.InvPeriodBalance
	qPrev := db.Where("year = ? AND month = ?", prevY, prevM)
	if len(whScope) > 0 {
		qPrev = qPrev.Where("warehouse_id IN ?", whScope)
	}
	if err := qPrev.Find(&prevBalances).Error; err != nil {
		return nil, httpx.Internal("查询上期结存失败", err)
	}

	var ledgers []model.InvLedger
	qLdg := db.Where("posted_at >= ? AND posted_at < ?", start, end)
	if len(whScope) > 0 {
		qLdg = qLdg.Where("warehouse_id IN ?", whScope)
	}
	if err := qLdg.Find(&ledgers).Error; err != nil {
		return nil, httpx.Internal("查询本期库存流水失败", err)
	}

	rows := AggregatePeriodSummary(prevBalances, ledgers)

	// 补齐仓库与物料主档名称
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

// ClosePeriod 库存月结关账：校验当期无 pending 库内单据 → 生成 inv_period_balance 快照。
func (s *Service) ClosePeriod(ctx context.Context, req PeriodCloseReq) (*PeriodCloseResp, error) {
	if req.Year < 2000 || req.Year > 2100 || req.Month < 1 || req.Month > 12 {
		return nil, httpx.BadRequest("无效的会计期间年月")
	}
	start, end := periodRange(req.Year, req.Month)
	prevY, prevM := prevYearMonth(req.Year, req.Month)
	now := time.Now()
	uid := currentUserID(ctx)

	var snapCount int
	totalEndQty := decimal.Zero
	totalEndAmt := decimal.Zero

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)

		// 1. 校验当期无待审（pending）库内单据
		pendingChecks := []struct {
			name  string
			model any
		}{
			{"期初库存单", &model.InvInit{}},
			{"其他入库单", &model.InvOtherIn{}},
			{"其他出库单", &model.InvOtherOut{}},
			{"调拨单", &model.InvTransfer{}},
			{"盘盈盘亏单", &model.InvCountDiff{}},
		}
		for _, chk := range pendingChecks {
			var cnt int64
			if err := db.Model(chk.model).
				Where("doc_status = ? AND bill_date >= ? AND bill_date < ?", docstate.Pending, start, end).
				Count(&cnt).Error; err != nil {
				return httpx.Internal("校验待审库内单据失败", err)
			}
			if cnt > 0 {
				return httpx.Conflict(fmt.Sprintf("当期存在 %d 张待审%s，请全部处理后再执行月结关账", cnt, chk.name))
			}
		}

		// 2. 聚合上期结存 + 本期流水
		var prevBalances []model.InvPeriodBalance
		if err := db.Where("year = ? AND month = ?", prevY, prevM).Find(&prevBalances).Error; err != nil {
			return httpx.Internal("查询上期结存失败", err)
		}
		var ledgers []model.InvLedger
		if err := db.Where("posted_at >= ? AND posted_at < ?", start, end).Find(&ledgers).Error; err != nil {
			return httpx.Internal("查询本期流水失败", err)
		}

		rows := AggregatePeriodSummary(prevBalances, ledgers)
		if len(rows) == 0 {
			return nil
		}

		snapshots := make([]model.InvPeriodBalance, 0, len(rows))
		for _, r := range rows {
			bAmt := decimal.Zero
			if r.BeginAmount != nil {
				bAmt = *r.BeginAmount
			}
			inAmt := decimal.Zero
			if r.InAmount != nil {
				inAmt = *r.InAmount
			}
			outAmt := decimal.Zero
			if r.OutAmount != nil {
				outAmt = *r.OutAmount
			}
			endAmt := decimal.Zero
			if r.EndAmount != nil {
				endAmt = *r.EndAmount
			}
			avgCost := decimal.Zero
			if r.AvgCost != nil {
				avgCost = *r.AvgCost
			}
			totalEndQty = totalEndQty.Add(r.EndQty)
			totalEndAmt = totalEndAmt.Add(endAmt)

			snapshots = append(snapshots, model.InvPeriodBalance{
				ID:          pgdb.NewID(),
				Year:        req.Year,
				Month:       req.Month,
				WarehouseID: r.WarehouseID,
				ItemID:      r.ItemID,
				BeginQty:    r.BeginQty,
				BeginAmount: bAmt,
				InQty:       r.InQty,
				InAmount:    inAmt,
				OutQty:      r.OutQty,
				OutAmount:   outAmt,
				EndQty:      r.EndQty,
				EndAmount:   endAmt,
				AvgCost:     avgCost,
				ClosedAt:    now,
				ClosedBy:    uid,
			})
		}

		// 查询并锁定当期已有快照：已存在的按 id 更新，缺失的批量新建（兼容单租户与多租户唯一索引）
		var existing []model.InvPeriodBalance
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("year = ? AND month = ?", req.Year, req.Month).
			Find(&existing).Error; err != nil {
			return httpx.Internal("锁定库存月结快照失败", err)
		}
		type snapKey struct {
			whID   uuid.UUID
			itemID uuid.UUID
		}
		existMap := make(map[snapKey]uuid.UUID, len(existing))
		for _, ex := range existing {
			existMap[snapKey{whID: ex.WarehouseID, itemID: ex.ItemID}] = ex.ID
		}
		toCreate := make([]model.InvPeriodBalance, 0, len(snapshots))
		for _, snap := range snapshots {
			if exID, ok := existMap[snapKey{whID: snap.WarehouseID, itemID: snap.ItemID}]; ok {
				if err := db.Model(&model.InvPeriodBalance{}).Where("id = ?", exID).Updates(map[string]any{
					"begin_qty":    snap.BeginQty,
					"begin_amount": snap.BeginAmount,
					"in_qty":       snap.InQty,
					"in_amount":    snap.InAmount,
					"out_qty":      snap.OutQty,
					"out_amount":   snap.OutAmount,
					"end_qty":      snap.EndQty,
					"end_amount":   snap.EndAmount,
					"avg_cost":     snap.AvgCost,
					"closed_at":    snap.ClosedAt,
					"closed_by":    snap.ClosedBy,
				}).Error; err != nil {
					return httpx.Internal("更新库存月结快照失败", err)
				}
			} else {
				toCreate = append(toCreate, snap)
			}
		}
		if len(toCreate) > 0 {
			if err := db.Create(&toCreate).Error; err != nil {
				return httpx.Internal("写入库存月结快照失败", err)
			}
		}
		snapCount = len(snapshots)
		return nil
	}); err != nil {
		return nil, err
	}

	roundedAmt := money.RoundAmount(totalEndAmt)
	resp := &PeriodCloseResp{
		Year:           req.Year,
		Month:          req.Month,
		SnapshotCount:  snapCount,
		TotalEndQty:    totalEndQty,
		TotalEndAmount: &roundedAmt,
		ClosedAt:       now,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}
