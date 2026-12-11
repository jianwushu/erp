package report

import (
	"context"
	"time"

	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type StockIORow struct {
	WarehouseID uuid.UUID       `json:"warehouseId"`
	WhName      string          `json:"whName"`
	ItemID      uuid.UUID       `json:"itemId"`
	ItemCode    string          `json:"itemCode"`
	ItemName    string          `json:"itemName"`
	OpeningQty  decimal.Decimal `json:"openingQty"`
	InQty       decimal.Decimal `json:"inQty"`
	OutQty      decimal.Decimal `json:"outQty"`
	ClosingQty  decimal.Decimal `json:"closingQty"`
	AvgCost     decimal.Decimal `json:"avgCost"`
	ClosingAmt  decimal.Decimal `json:"closingAmt"`
}

type LowStockAlert struct {
	ItemID      uuid.UUID       `json:"itemId"`
	ItemCode    string          `json:"itemCode"`
	ItemName    string          `json:"itemName"`
	MinStock    decimal.Decimal `json:"minStock"`
	CurrentQty  decimal.Decimal `json:"currentQty"`
	ShortageQty decimal.Decimal `json:"shortageQty"`
}

type ExpiryAlert struct {
	BatchID    uuid.UUID       `json:"batchId"`
	BatchNo    string          `json:"batchNo"`
	ItemCode   string          `json:"itemCode"`
	ItemName   string          `json:"itemName"`
	WhName     string          `json:"whName"`
	OnHandQty  decimal.Decimal `json:"onHandQty"`
	ExpiryDate time.Time       `json:"expiryDate"`
	DaysLeft   int             `json:"daysLeft"`
}

type Service struct {
	tx *pgdb.TxManager
}

func NewService(tx *pgdb.TxManager) *Service {
	return &Service{tx: tx}
}

// StockIOSummary 基于不可变库存流水账计算任意时间段的「期初 / 本期入 / 本期出 / 期末」收发存汇总表。
func (s *Service) StockIOSummary(ctx context.Context, startDate, endDate time.Time) ([]StockIORow, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}

	sql := `
	SELECT
		l.warehouse_id,
		w.wh_name,
		l.item_id,
		i.item_code,
		i.item_name,
		COALESCE(SUM(CASE WHEN l.posted_at < ? THEN l.change_qty ELSE 0 END), 0) AS opening_qty,
		COALESCE(SUM(CASE WHEN l.posted_at >= ? AND l.posted_at < ? AND l.change_qty > 0 THEN l.change_qty ELSE 0 END), 0) AS in_qty,
		COALESCE(SUM(CASE WHEN l.posted_at >= ? AND l.posted_at < ? AND l.change_qty < 0 THEN -l.change_qty ELSE 0 END), 0) AS out_qty,
		COALESCE(SUM(CASE WHEN l.posted_at < ? THEN l.change_qty ELSE 0 END), 0) AS closing_qty,
		COALESCE(MAX(st.avg_cost), 0) AS avg_cost,
		ROUND(COALESCE(SUM(CASE WHEN l.posted_at < ? THEN l.change_qty ELSE 0 END), 0) * COALESCE(MAX(st.avg_cost), 0), 2) AS closing_amt
	FROM inv_stock_ledger l
	JOIN scm_item i ON i.id = l.item_id AND i.tenant_id = l.tenant_id
	JOIN scm_warehouse w ON w.id = l.warehouse_id AND w.tenant_id = l.tenant_id
	LEFT JOIN inv_stock st ON st.tenant_id = l.tenant_id AND st.warehouse_id = l.warehouse_id AND st.item_id = l.item_id
	WHERE l.tenant_id = ?
	GROUP BY l.warehouse_id, w.wh_name, l.item_id, i.item_code, i.item_name
	ORDER BY w.wh_name ASC, i.item_code ASC
	`
	endExclusive := endDate.Add(24 * time.Hour)
	var rows []StockIORow
	err = db.Raw(sql, startDate, startDate, endExclusive, startDate, endExclusive, endExclusive, endExclusive, tid).Scan(&rows).Error
	return rows, err
}

// Alerts 返回安全库存低位预警 + N 天内近效期批次预警。
func (s *Service) Alerts(ctx context.Context, expiryDays int) ([]LowStockAlert, []ExpiryAlert, error) {
	if expiryDays <= 0 {
		expiryDays = 30
	}
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, nil, err
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, nil, err
	}

	var lowAlerts []LowStockAlert
	lowSQL := `
	SELECT
		i.id AS item_id,
		i.item_code,
		i.item_name,
		i.min_stock,
		COALESCE(s.total_qty, 0) AS current_qty,
		(i.min_stock - COALESCE(s.total_qty, 0)) AS shortage_qty
	FROM scm_item i
	LEFT JOIN (
		SELECT item_id, SUM(on_hand_qty) AS total_qty
		FROM inv_stock WHERE tenant_id = ? GROUP BY item_id
	) s ON s.item_id = i.id
	WHERE i.tenant_id = ? AND i.deleted_at IS NULL AND i.min_stock > 0
	  AND COALESCE(s.total_qty, 0) < i.min_stock
	ORDER BY shortage_qty DESC
	LIMIT 50
	`
	if err := db.Raw(lowSQL, tid, tid).Scan(&lowAlerts).Error; err != nil {
		return nil, nil, err
	}

	var expAlerts []ExpiryAlert
	cutoff := time.Now().UTC().AddDate(0, 0, expiryDays)
	expSQL := `
	SELECT
		b.id AS batch_id,
		b.batch_no,
		i.item_code,
		i.item_name,
		w.wh_name,
		st.on_hand_qty,
		b.expiry_date,
		GREATEST((b.expiry_date - CURRENT_DATE), 0)::int AS days_left
	FROM inv_stock st
	JOIN inv_batch b ON b.id = st.batch_id AND b.tenant_id = st.tenant_id
	JOIN scm_item i ON i.id = st.item_id AND i.tenant_id = st.tenant_id
	JOIN scm_warehouse w ON w.id = st.warehouse_id AND w.tenant_id = st.tenant_id
	WHERE st.tenant_id = ? AND st.on_hand_qty > 0
	  AND b.expiry_date IS NOT NULL AND b.expiry_date <= ?
	ORDER BY b.expiry_date ASC
	LIMIT 50
	`
	if err := db.Raw(expSQL, tid, cutoff).Scan(&expAlerts).Error; err != nil {
		return nil, nil, err
	}

	return lowAlerts, expAlerts, nil
}
