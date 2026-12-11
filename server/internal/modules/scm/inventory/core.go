package inventory

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/authz"
	"github.com/erp-base/appkit/event"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/erp-base/erp-server/internal/modules/scm/master"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MovementLine 单条库存过账明细（统一基本单位）
type MovementLine struct {
	BizItemID   uuid.UUID
	WarehouseID uuid.UUID
	LocationID  uuid.UUID
	ItemID      uuid.UUID
	BatchID     uuid.UUID
	BatchNo     string
	ProdDate    *time.Time
	ExpiryDate  *time.Time
	BaseQty     decimal.Decimal // 必须 > 0
	UnitCost    decimal.Decimal // 入库时提供；出库时由引擎按 avg_cost 回填
	ConsumeLock bool
	LockBizType string
	LockBizID   uuid.UUID
	Remark      string
}

type PostMovementCmd struct {
	BizType string
	BizID   uuid.UUID
	BizNo   string
	Lines   []MovementLine
}

type PostLineResult struct {
	BizItemID uuid.UUID
	UnitCost  decimal.Decimal
	TotalCost decimal.Decimal
}

type PostResult struct {
	Lines     []PostLineResult
	TotalCost decimal.Decimal
}

type ReserveLine struct {
	BizItemID   uuid.UUID
	WarehouseID uuid.UUID
	LocationID  uuid.UUID
	ItemID      uuid.UUID
	BatchID     uuid.UUID
	Qty         decimal.Decimal
}

type ReserveCmd struct {
	BizType string
	BizID   uuid.UUID
	BizNo   string
	Lines   []ReserveLine
}

type ShortageDetail struct {
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	ItemID       uuid.UUID       `json:"itemId"`
	RequiredQty  decimal.Decimal `json:"requiredQty"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	ShortageQty  decimal.Decimal `json:"shortageQty"`
}

// Core 库存业务核心引擎：全系统唯一允许写入 inv_stock / inv_stock_ledger 的入口。
type Core struct {
	tx        *pgdb.TxManager
	masterSvc *master.Service
	evBus     *event.Bus
}

func NewCore(tx *pgdb.TxManager, masterSvc *master.Service, evBus *event.Bus) *Core {
	return &Core{tx: tx, masterSvc: masterSvc, evBus: evBus}
}

func (c *Core) operator(ctx context.Context) string {
	if id, ok := auth.FromContext(ctx); ok {
		return id.Username
	}
	return "system"
}

// PostStockIn 统一入库过账（支持复用外层 TxManager 事务）。
func (c *Core) PostStockIn(ctx context.Context, cmd PostMovementCmd) (*PostResult, error) {
	return c.postMovement(ctx, "in", cmd)
}

// PostStockOut 统一出库过账（自动校验负库存、核销锁库、结转移动加权成本）。
func (c *Core) PostStockOut(ctx context.Context, cmd PostMovementCmd) (*PostResult, error) {
	return c.postMovement(ctx, "out", cmd)
}

func (c *Core) postMovement(ctx context.Context, direction string, cmd PostMovementCmd) (*PostResult, error) {
	if len(cmd.Lines) == 0 {
		return nil, httpx.BadRequest("过账明细不能为空")
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}

	var result *PostResult
	err = c.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := c.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}

		// 1. 幂等校验：防止同一业务单据重复过账
		var existCnt int64
		if err := db.Model(&Ledger{}).
			Where("biz_type = ? AND biz_id = ?", cmd.BizType, cmd.BizID).
			Count(&existCnt).Error; err != nil {
			return err
		}
		if existCnt > 0 {
			return httpx.BizErr("该单据已过账，请勿重复操作")
		}

		// 2. 预处理批次与哨兵维度，并按字典序排序加锁彻底防止死锁
		lines := make([]MovementLine, len(cmd.Lines))
		copy(lines, cmd.Lines)
		for i := range lines {
			if lines[i].BaseQty.LessThanOrEqual(decimal.Zero) {
				return httpx.BadRequest("过账数量必须大于 0")
			}
			if lines[i].BatchID == uuid.Nil && lines[i].BatchNo != "" {
				bid, err := c.ensureBatch(txCtx, db, tid, lines[i])
				if err != nil {
					return err
				}
				lines[i].BatchID = bid
			}
		}

		sort.Slice(lines, func(i, j int) bool {
			return dimKey(lines[i].WarehouseID, lines[i].LocationID, lines[i].ItemID, lines[i].BatchID) <
				dimKey(lines[j].WarehouseID, lines[j].LocationID, lines[j].ItemID, lines[j].BatchID)
		})

		op := c.operator(txCtx)
		now := time.Now().UTC()
		res := &PostResult{Lines: make([]PostLineResult, 0, len(lines))}
		whCache := make(map[uuid.UUID]*master.Warehouse)

		for _, line := range lines {
			// 强制校验操作人的仓库数据权限（WarehouseScope）
			if sc, ok := authz.FromContext(txCtx); ok && !sc.AllowsWarehouse(line.WarehouseID) {
				return httpx.Forbidden("无权操作目标仓库的库存")
			}
			wh, ok := whCache[line.WarehouseID]
			if !ok {
				wh, err = c.masterSvc.GetWarehouse(txCtx, line.WarehouseID)
				if err != nil {
					return httpx.BadRequest("目标仓库不存在")
				}
				whCache[line.WarehouseID] = wh
			}

			stock, err := c.lockOrCreateStock(db, tid, line.WarehouseID, line.LocationID, line.ItemID, line.BatchID)
			if err != nil {
				return err
			}

			beforeQty := stock.OnHandQty
			var afterQty, changeQty, unitCost, totalCost decimal.Decimal
			newAvgCost := stock.AvgCost
			newLocked := stock.LockedQty

			if direction == "in" {
				changeQty = line.BaseQty
				afterQty = beforeQty.Add(changeQty)
				unitCost = line.UnitCost
				totalCost = changeQty.Mul(unitCost).Round(2)
				// 移动加权平均成本重算
				if beforeQty.GreaterThan(decimal.Zero) && afterQty.GreaterThan(decimal.Zero) {
					oldAmt := beforeQty.Mul(stock.AvgCost)
					newAvgCost = oldAmt.Add(totalCost).Div(afterQty).Round(6)
				} else if unitCost.GreaterThan(decimal.Zero) {
					newAvgCost = unitCost
				}
			} else {
				changeQty = line.BaseQty.Neg()
				afterQty = beforeQty.Add(changeQty)
				if !wh.AllowNegative && afterQty.IsNegative() {
					return httpx.BizErr(fmt.Sprintf("库存不足：当前现有量 %s，本次出库 %s", beforeQty.String(), line.BaseQty.String()))
				}
				// 出库成本默认取当前移动加权均价（采购退货若显式传原成本则按原成本冲减）
				unitCost = stock.AvgCost
				if cmd.BizType == "pur_ret" && line.UnitCost.GreaterThan(decimal.Zero) {
					unitCost = line.UnitCost
				}
				totalCost = line.BaseQty.Mul(unitCost).Round(2)

				// 核销对应订单的预留锁库
				if line.ConsumeLock && line.LockBizID != uuid.Nil {
					consumed, err := c.consumeLock(db, line.LockBizType, line.LockBizID, line.WarehouseID, line.ItemID, line.BaseQty)
					if err != nil {
						return err
					}
					newLocked = newLocked.Sub(consumed)
					if newLocked.IsNegative() {
						newLocked = decimal.Zero
					}
				}
			}

			// 3. 写入不可变库存流水账（Single Source of Truth）
			ledger := Ledger{
				ID:          pgdb.NewUUIDv7(),
				TenantID:    tid,
				LedgerNo:    fmt.Sprintf("LG-%d-%s", now.UnixMilli(), pgdb.NewUUIDv7().String()[:8]),
				WarehouseID: line.WarehouseID,
				LocationID:  line.LocationID,
				ItemID:      line.ItemID,
				BatchID:     line.BatchID,
				BizType:     cmd.BizType,
				BizID:       cmd.BizID,
				BizNo:       cmd.BizNo,
				BizItemID:   line.BizItemID,
				Direction:   direction,
				ChangeQty:   changeQty,
				BeforeQty:   beforeQty,
				AfterQty:    afterQty,
				UnitCost:    unitCost,
				TotalCost:   totalCost,
				PostedAt:    now,
				PostedBy:    op,
				Remark:      line.Remark,
			}
			if err := db.Create(&ledger).Error; err != nil {
				return err
			}

			// 4. 更新实时库存汇总
			if err := db.Model(&Stock{}).
				Where("id = ?", stock.ID).
				Updates(map[string]any{
					"on_hand_qty": afterQty,
					"locked_qty":  newLocked,
					"avg_cost":    newAvgCost,
					"version":     gorm.Expr("version + 1"),
					"updated_at":  now,
				}).Error; err != nil {
				return err
			}

			res.Lines = append(res.Lines, PostLineResult{
				BizItemID: line.BizItemID,
				UnitCost:  unitCost,
				TotalCost: totalCost,
			})
			res.TotalCost = res.TotalCost.Add(totalCost)
		}

		result = res
		if c.evBus != nil {
			c.evBus.PublishAfterCommit(txCtx, "scm.inv.movement.posted", map[string]any{
				"bizType":   cmd.BizType,
				"bizId":     cmd.BizID,
				"bizNo":     cmd.BizNo,
				"direction": direction,
				"totalCost": res.TotalCost,
			})
		}
		return nil
	})
	return result, err
}

// ReserveStock 预留锁定库存（销售订单审核 / 生产工单下达），可用量不足时返回结构化缺口明细。
func (c *Core) ReserveStock(ctx context.Context, cmd ReserveCmd) error {
	if len(cmd.Lines) == 0 {
		return nil
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	return c.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := c.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		lines := make([]ReserveLine, len(cmd.Lines))
		copy(lines, cmd.Lines)
		sort.Slice(lines, func(i, j int) bool {
			return dimKey(lines[i].WarehouseID, lines[i].LocationID, lines[i].ItemID, lines[i].BatchID) <
				dimKey(lines[j].WarehouseID, lines[j].LocationID, lines[j].ItemID, lines[j].BatchID)
		})

		var shortages []ShortageDetail
		type lockedPair struct {
			stock *Stock
			line  ReserveLine
		}
		pairs := make([]lockedPair, 0, len(lines))

		for _, line := range lines {
			stock, err := c.lockOrCreateStock(db, tid, line.WarehouseID, line.LocationID, line.ItemID, line.BatchID)
			if err != nil {
				return err
			}
			avail := stock.OnHandQty.Sub(stock.LockedQty)
			if avail.LessThan(line.Qty) {
				shortages = append(shortages, ShortageDetail{
					WarehouseID:  line.WarehouseID,
					ItemID:       line.ItemID,
					RequiredQty:  line.Qty,
					AvailableQty: avail,
					ShortageQty:  line.Qty.Sub(avail),
				})
				continue
			}
			pairs = append(pairs, lockedPair{stock: stock, line: line})
		}
		if len(shortages) > 0 {
			return httpx.BizErr("可用库存不足，锁库失败", shortages)
		}

		now := time.Now().UTC()
		op := c.operator(txCtx)
		for _, p := range pairs {
			lockRow := StockLock{
				ID:          pgdb.NewUUIDv7(),
				TenantID:    tid,
				BizType:     cmd.BizType,
				BizID:       cmd.BizID,
				BizNo:       cmd.BizNo,
				BizItemID:   p.line.BizItemID,
				WarehouseID: p.line.WarehouseID,
				LocationID:  p.line.LocationID,
				ItemID:      p.line.ItemID,
				BatchID:     p.line.BatchID,
				LockedQty:   p.line.Qty,
				Status:      "active",
				CreatedBy:   op,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if err := db.Create(&lockRow).Error; err != nil {
				return err
			}
			if err := db.Model(&Stock{}).
				Where("id = ?", p.stock.ID).
				Updates(map[string]any{
					"locked_qty": p.stock.LockedQty.Add(p.line.Qty),
					"version":    gorm.Expr("version + 1"),
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ReleaseReserve 释放业务单据剩余未核销的全部库存预留（取消/手动结案）。
func (c *Core) ReleaseReserve(ctx context.Context, bizType string, bizID uuid.UUID) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	return c.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := c.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var locks []StockLock
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("biz_type = ? AND biz_id = ? AND status IN ?", bizType, bizID, []string{"active", "partial"}).
			Find(&locks).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, lk := range locks {
			rem := lk.LockedQty.Sub(lk.ConsumedQty).Sub(lk.ReleasedQty)
			if rem.LessThanOrEqual(decimal.Zero) {
				continue
			}
			stock, err := c.lockOrCreateStock(db, tid, lk.WarehouseID, lk.LocationID, lk.ItemID, lk.BatchID)
			if err != nil {
				return err
			}
			newLocked := stock.LockedQty.Sub(rem)
			if newLocked.IsNegative() {
				newLocked = decimal.Zero
			}
			if err := db.Model(&Stock{}).Where("id = ?", stock.ID).Updates(map[string]any{
				"locked_qty": newLocked,
				"version":    gorm.Expr("version + 1"),
				"updated_at": now,
			}).Error; err != nil {
				return err
			}
			if err := db.Model(&StockLock{}).Where("id = ?", lk.ID).Updates(map[string]any{
				"released_qty": lk.ReleasedQty.Add(rem),
				"status":       "released",
				"updated_at":   now,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (c *Core) lockOrCreateStock(db *gorm.DB, tid, whID, locID, itemID, batchID uuid.UUID) (*Stock, error) {
	seed := Stock{
		ID:          pgdb.NewUUIDv7(),
		TenantID:    tid,
		WarehouseID: whID,
		LocationID:  locID,
		ItemID:      itemID,
		BatchID:     batchID,
		Version:     1,
		UpdatedAt:   time.Now().UTC(),
	}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
		return nil, err
	}
	var stock Stock
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("warehouse_id = ? AND location_id = ? AND item_id = ? AND batch_id = ?", whID, locID, itemID, batchID).
		First(&stock).Error
	if err != nil {
		return nil, err
	}
	return &stock, nil
}

func (c *Core) ensureBatch(ctx context.Context, db *gorm.DB, tid uuid.UUID, line MovementLine) (uuid.UUID, error) {
	var b Batch
	err := db.Where("item_id = ? AND batch_no = ?", line.ItemID, line.BatchNo).First(&b).Error
	if err == nil {
		return b.ID, nil
	}
	now := time.Now().UTC()
	b = Batch{
		ID:         pgdb.NewUUIDv7(),
		TenantID:   tid,
		ItemID:     line.ItemID,
		BatchNo:    line.BatchNo,
		ProdDate:   line.ProdDate,
		ExpiryDate: line.ExpiryDate,
		Status:     1,
		CreatedBy:  c.operator(ctx),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := db.Create(&b).Error; err != nil {
		return uuid.Nil, err
	}
	return b.ID, nil
}

func (c *Core) consumeLock(db *gorm.DB, bizType string, bizID, whID, itemID uuid.UUID, qty decimal.Decimal) (decimal.Decimal, error) {
	var locks []StockLock
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("biz_type = ? AND biz_id = ? AND warehouse_id = ? AND item_id = ? AND status IN ?",
			bizType, bizID, whID, itemID, []string{"active", "partial"}).
		Order("created_at ASC").Find(&locks).Error; err != nil {
		return decimal.Zero, err
	}
	remain := qty
	totalConsumed := decimal.Zero
	now := time.Now().UTC()
	for _, lk := range locks {
		if remain.LessThanOrEqual(decimal.Zero) {
			break
		}
		availLock := lk.LockedQty.Sub(lk.ConsumedQty).Sub(lk.ReleasedQty)
		if availLock.LessThanOrEqual(decimal.Zero) {
			continue
		}
		take := remain
		if availLock.LessThan(take) {
			take = availLock
		}
		newConsumed := lk.ConsumedQty.Add(take)
		status := "partial"
		if newConsumed.Add(lk.ReleasedQty).GreaterThanOrEqual(lk.LockedQty) {
			status = "consumed"
		}
		if err := db.Model(&StockLock{}).Where("id = ?", lk.ID).Updates(map[string]any{
			"consumed_qty": newConsumed,
			"status":       status,
			"updated_at":   now,
		}).Error; err != nil {
			return decimal.Zero, err
		}
		remain = remain.Sub(take)
		totalConsumed = totalConsumed.Add(take)
	}
	return totalConsumed, nil
}

func dimKey(wh, loc, item, batch uuid.UUID) string {
	return wh.String() + "|" + loc.String() + "|" + item.String() + "|" + batch.String()
}

// ==================== 实时库存与流水查询 ====================

type StockView struct {
	Stock
	AvailableQty decimal.Decimal `json:"availableQty"`
	ItemCode     string          `json:"itemCode"`
	ItemName     string          `json:"itemName"`
	Spec         string          `json:"spec"`
	WhName       string          `json:"whName"`
	BatchNo      string          `json:"batchNo"`
}

func (c *Core) QueryStocks(ctx context.Context, q httpx.PageQuery, warehouseID *uuid.UUID) (*httpx.PageResult[StockView], error) {
	db, err := c.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	base := db.Table("inv_stock s").
		Select("s.*, (s.on_hand_qty - s.locked_qty) AS available_qty, i.item_code, i.item_name, i.spec, w.wh_name, COALESCE(b.batch_no, '') AS batch_no").
		Joins("JOIN scm_item i ON i.id = s.item_id AND i.tenant_id = s.tenant_id").
		Joins("JOIN scm_warehouse w ON w.id = s.warehouse_id AND w.tenant_id = s.tenant_id").
		Joins("LEFT JOIN inv_batch b ON b.id = s.batch_id AND b.tenant_id = s.tenant_id").
		Where("s.tenant_id = ?", tid)

	// 强制注入仓库数据权限
	sc, _ := authz.FromContext(ctx)
	base = authz.ApplyWarehouseScope(base, sc, "s", "warehouse_id")

	if warehouseID != nil && *warehouseID != uuid.Nil {
		base = base.Where("s.warehouse_id = ?", *warehouseID)
	}
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		base = base.Where("i.item_code ILIKE ? OR i.item_name ILIKE ?", like, like)
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []StockView
	if err := base.Order("s.updated_at DESC").Offset(offset).Limit(limit).Scan(&list).Error; err != nil {
		return nil, err
	}
	// 无库存成本查看权限时后端强制脱敏归零
	if sc != nil && !sc.HasPerm("scm:inv_cost:view") {
		for i := range list {
			list[i].AvgCost = decimal.Zero
		}
	}
	return &httpx.PageResult[StockView]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

func (c *Core) QueryLedgers(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Ledger], error) {
	db, err := c.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	sc, _ := authz.FromContext(ctx)
	tx := authz.ApplyWarehouseScope(db.Model(&Ledger{}), sc, "", "warehouse_id")
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("biz_no ILIKE ? OR ledger_no ILIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Ledger
	if err := tx.Order("posted_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	if sc != nil && !sc.HasPerm("scm:inv_cost:view") {
		for i := range list {
			list[i].UnitCost = decimal.Zero
			list[i].TotalCost = decimal.Zero
		}
	}
	return &httpx.PageResult[Ledger]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}
