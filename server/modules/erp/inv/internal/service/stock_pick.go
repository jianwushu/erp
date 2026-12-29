package service

import (
	"context"
	"strings"

	invapi "base-admin/modules/erp/inv/api"
	"base-admin/modules/erp/inv/model"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// stockAggRow 库存按仓库+物料聚合的中间结果。
type stockAggRow struct {
	WarehouseID  uuid.UUID       `gorm:"column:warehouse_id"`
	ItemID       uuid.UUID       `gorm:"column:item_id"`
	OnHandQty    decimal.Decimal `gorm:"column:on_hand_qty"`
	ReservedQty  decimal.Decimal `gorm:"column:reserved_qty"`
	InTransitQty decimal.Decimal `gorm:"column:in_transit_qty"`
	AvailableQty decimal.Decimal `gorm:"column:available_qty"`
}

// QueryStockPick 按仓库+物料汇总查询库存（现存/预留/可用/在途），供上游单据录单时快速查询与批量选料。
// 口径与 QueryAvailable 一致：现存累加全部状态库存，可用只累计正常状态的 (现存 - 预留)；遵循 L4 仓库数据权限；不返回成本字段。
func (s *Service) QueryStockPick(ctx context.Context, f invapi.StockPickFilter) ([]invapi.StockPickRow, int64, error) {
	page, pageSize := NormalizePage(f.Page, f.PageSize)
	singleItem := f.ItemID != nil && *f.ItemID != uuid.Nil

	makeAgg := func() (*gorm.DB, error) {
		db := pgdb.DB(ctx).Model(&model.InvStock{}).
			Select(`warehouse_id, item_id,
				COALESCE(SUM(on_hand_qty), 0) AS on_hand_qty,
				COALESCE(SUM(reserved_qty), 0) AS reserved_qty,
				COALESCE(SUM(in_transit_qty), 0) AS in_transit_qty,
				COALESCE(SUM(CASE WHEN stock_status = ? THEN on_hand_qty - reserved_qty ELSE 0 END), 0) AS available_qty`, invapi.StockStatusNormal).
			Group("warehouse_id, item_id")
		if s.mdm != nil && !f.IgnoreWarehouseScope {
			var err error
			db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
			if err != nil {
				return nil, err
			}
		}
		if f.WarehouseID != nil && *f.WarehouseID != uuid.Nil {
			db = db.Where("warehouse_id = ?", *f.WarehouseID)
		}
		if f.ItemID != nil && *f.ItemID != uuid.Nil {
			db = db.Where("item_id = ?", *f.ItemID)
		}
		if kw := strings.TrimSpace(f.Keyword); kw != "" {
			if s.mdm == nil {
				return db.Where("1 = 0"), nil
			}
			opts, err := s.mdm.ListActiveItems(ctx, kw, 500)
			if err != nil {
				return nil, err
			}
			if len(opts) == 0 {
				return db.Where("1 = 0"), nil
			}
			ids := make([]uuid.UUID, 0, len(opts))
			for _, o := range opts {
				ids = append(ids, o.ID)
			}
			db = db.Where("item_id IN ?", ids)
		}
		// 指定单个物料（行内「明细」入口）时不按非零过滤，库存为 0 也要返回该物料一行，避免看起来像查询失败
		if f.OnlyNonZero && !singleItem {
			db = db.Having("SUM(on_hand_qty) <> 0 OR SUM(reserved_qty) <> 0 OR SUM(in_transit_qty) <> 0")
		}
		return db, nil
	}

	countDB, err := makeAgg()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := pgdb.DB(ctx).Table("(?) AS t", countDB).Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计库存汇总失败", err)
	}
	out := make([]invapi.StockPickRow, 0)
	var rows []stockAggRow
	synthesized := false
	if total == 0 {
		// 单物料查询但 inv_stock 中完全没有该物料记录时，补一行全 0 汇总（需带仓库），供行内「明细」展示该物料无库存
		if singleItem && f.WarehouseID != nil && *f.WarehouseID != uuid.Nil {
			rows = []stockAggRow{{
				WarehouseID:  *f.WarehouseID,
				ItemID:       *f.ItemID,
				OnHandQty:    decimal.Zero,
				ReservedQty:  decimal.Zero,
				InTransitQty: decimal.Zero,
				AvailableQty: decimal.Zero,
			}}
			total = 1
			synthesized = true
		} else {
			return out, 0, nil
		}
	}

	if !synthesized {
		listDB, err := makeAgg()
		if err != nil {
			return nil, 0, err
		}
		if err := pgdb.DB(ctx).Table("(?) AS t", listDB).
			Order("warehouse_id ASC, item_id ASC").
			Offset((page - 1) * pageSize).Limit(pageSize).
			Find(&rows).Error; err != nil {
			return nil, 0, httpx.Internal("查询库存汇总失败", err)
		}
		if len(rows) == 0 {
			return out, total, nil
		}
	}

	whIDs := make([]uuid.UUID, 0, len(rows))
	itemIDs := make([]uuid.UUID, 0, len(rows))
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
	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo)
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if s.mdm != nil {
		if m, err := s.mdm.GetWarehouses(ctx, whIDs); err == nil {
			whMap = m
		}
		if m, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
	}

	for _, r := range rows {
		row := invapi.StockPickRow{
			WarehouseID:  r.WarehouseID,
			ItemID:       r.ItemID,
			OnHandQty:    r.OnHandQty,
			ReservedQty:  r.ReservedQty,
			AvailableQty: r.AvailableQty,
			InTransitQty: r.InTransitQty,
		}
		if w, ok := whMap[r.WarehouseID]; ok {
			row.WhCode = w.WhCode
			row.WhName = w.WhName
		}
		if it, ok := itemMap[r.ItemID]; ok {
			row.ItemCode = it.ItemCode
			row.ItemName = it.ItemName
			row.Spec = it.Spec
			row.UnitName = it.BaseUnitName
		}
		out = append(out, row)
	}
	if synthesized && len(out) == 1 && out[0].ItemCode == "" {
		// 物料不存在或已删除时不伪造空行
		return make([]invapi.StockPickRow, 0), 0, nil
	}
	return out, total, nil
}
