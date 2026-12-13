package service

import (
	"context"
	"fmt"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/mfg/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const maxMfgReconcileSamples = 50

// ReconcileChecks 执行生产模块不变式检查：I8（领料/退料/完工入库单据与库存流水一致）。
func (s *Service) ReconcileChecks(ctx context.Context) ([]billapi.ReconcileCheckResult, error) {
	return []billapi.ReconcileCheckResult{
		s.checkI8MfgDocs(ctx),
	}, nil
}

func (s *Service) checkI8MfgDocs(ctx context.Context) billapi.ReconcileCheckResult {
	res := billapi.ReconcileCheckResult{
		Code:   "I8_MFG",
		Name:   "生产领料/退料/完工入库单据与库存流水一致",
		Module: "mfg",
		Status: "passed",
	}
	if s.inv == nil {
		return res
	}
	db := pgdb.DB(ctx)
	type docRow struct {
		ID        uuid.UUID `gorm:"column:id"`
		BillNo    string    `gorm:"column:bill_no"`
		DocStatus string    `gorm:"column:doc_status"`
	}
	tables := []struct {
		bt    string
		table string
	}{
		{billtype.MfgPick, "mfg_pick"},
		{billtype.MfgReturn, "mfg_return"},
		{billtype.MfgReceipt, "mfg_receipt"},
	}
	for _, t := range tables {
		activeMap, err := s.inv.ActiveLedgerBillIDs(ctx, t.bt)
		if err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		var rows []docRow
		if err := db.Table(t.table).Select("id, bill_no, doc_status").Where("deleted_at IS NULL").Scan(&rows).Error; err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		for _, r := range rows {
			has := activeMap[r.ID]
			if r.DocStatus == docstate.Approved && !has {
				res.DiffCount++
				if len(res.Samples) < maxMfgReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  "已审核生产库存单据缺少有效库存流水",
						Expected: "存在未冲销流水",
						Actual:   "无有效流水",
					})
				}
			} else if (r.DocStatus == docstate.Draft || r.DocStatus == docstate.Rejected || r.DocStatus == docstate.Voided) && has {
				res.DiffCount++
				if len(res.Samples) < maxMfgReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  fmt.Sprintf("%s 状态生产单据存在未冲销库存流水", r.DocStatus),
						Expected: "无有效流水",
						Actual:   "存在未冲销流水",
					})
				}
			}
		}
	}
	if res.DiffCount > 0 {
		res.Status = "failed"
	}
	return res
}

// DashboardMetrics 返回生产模块驾驶舱指标（在制工单、平均齐套率、未处理缺料数、待审数、AI 草稿数）。
func (s *Service) DashboardMetrics(ctx context.Context) (map[string]any, error) {
	db := pgdb.DB(ctx)

	var wipStats struct {
		Count      int64           `gorm:"column:cnt"`
		AvgKitting decimal.Decimal `gorm:"column:avg_kit"`
	}
	_ = db.Model(&model.MfgOrder{}).
		Select("COUNT(*) AS cnt, COALESCE(AVG(kitting_rate), 0) AS avg_kit").
		Where("mfg_status IN ? AND closed = false", []string{"released", "started"}).
		Scan(&wipStats).Error

	var openShortages int64
	_ = db.Model(&model.MfgShortageLog{}).Where("resolved = false").Count(&openShortages).Error

	var pendingCount int64
	for _, tbl := range []string{"mfg_order", "mfg_pick", "mfg_return", "mfg_receipt"} {
		var c int64
		_ = db.Table(tbl).Where("doc_status = ? AND deleted_at IS NULL", docstate.Pending).Count(&c).Error
		pendingCount += c
	}

	var aiDraftCount int64
	_ = db.Model(&model.MfgOrder{}).
		Where("source_channel = 'mcp' AND doc_status = ?", docstate.Draft).
		Count(&aiDraftCount).Error

	return map[string]any{
		"wipOrderCount": wipStats.Count,
		"avgKittingPct": wipStats.AvgKitting.StringFixed(2),
		"openShortages": openShortages,
		"pendingCount":  pendingCount,
		"aiDraftCount":  aiDraftCount,
	}, nil
}
