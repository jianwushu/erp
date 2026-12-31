package service

import (
	"context"
	"strings"
	"sync"
	"time"

	invapi "base-admin/modules/erp/inv/api"
	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/modules/erp/inv/model"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// GetInvOptions 聚合库存业务页面所需的启用物料/仓库/分类/库位/人员/部门精简只读选项。
// 支持通过 includes 按需裁剪（可选值：items,warehouses,categories,locations,users,depts）；
// 未传入 includes 时默认返回全量以保持向后兼容，内部独立子查询并发执行以降低耗时。
func (s *Service) GetInvOptions(ctx context.Context, warehouseID *uuid.UUID, itemKeyword string, includes ...string) (*invtypes.InvOptionsResp, error) {
	want := make(map[string]bool)
	for _, raw := range includes {
		for _, part := range strings.Split(raw, ",") {
			if k := strings.TrimSpace(part); k != "" {
				want[k] = true
			}
		}
	}
	all := len(want) == 0
	need := func(key string) bool { return all || want[key] }

	out := &invtypes.InvOptionsResp{
		Items:      []mdmapi.ItemOption{},
		Warehouses: []mdmapi.WarehouseInfo{},
		Categories: []mdmapi.CategoryOption{},
		Locations:  []mdmapi.LocationOption{},
		Users:      []auditmeta.UserOption{},
		Depts:      []auditmeta.DeptOption{},
		TaxRates:   []mdmapi.TaxRateInfo{},
	}

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	if need("users") || need("depts") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			org, err := auditmeta.ListOrgOptions(ctx)
			if err != nil {
				recordErr(err)
				return
			}
			if need("users") && org.Users != nil {
				out.Users = org.Users
			}
			if need("depts") && org.Depts != nil {
				out.Depts = org.Depts
			}
		}()
	}

	if s.mdm != nil {
		if need("items") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				items, err := s.mdm.ListActiveItems(ctx, itemKeyword, 500)
				if err != nil {
					recordErr(err)
					return
				}
				if items != nil {
					out.Items = items
				}
			}()
		}
		if need("categories") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				cats, err := s.mdm.ListActiveCategories(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				if cats != nil {
					out.Categories = cats
				}
			}()
		}
		if need("warehouses") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				scope, err := s.mdm.UserWarehouses(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				whs, err := s.mdm.ListActiveWarehouses(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				if scope.All {
					if whs != nil {
						out.Warehouses = whs
					}
				} else {
					allow := make(map[uuid.UUID]struct{}, len(scope.WarehouseIDs))
					for _, id := range scope.WarehouseIDs {
						allow[id] = struct{}{}
					}
					filtered := make([]mdmapi.WarehouseInfo, 0, len(whs))
					for _, wh := range whs {
						if _, ok := allow[wh.ID]; ok {
							filtered = append(filtered, wh)
						}
					}
					out.Warehouses = filtered
				}
			}()
		}
		if need("locations") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				locs, err := s.mdm.ListActiveLocations(ctx, warehouseID)
				if err != nil {
					recordErr(err)
					return
				}
				if locs != nil {
					out.Locations = locs
				}
			}()
		}
		if need("taxRates") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rates, err := s.mdm.ListActiveTaxRates(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				if rates != nil {
					out.TaxRates = rates
				}
			}()
		}
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// PageItemOptions 分页检索启用中的物料精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageItemOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.ItemOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.ItemOption, 0), 0, nil
	}
	return s.mdm.PageActiveItems(ctx, keyword, page, pageSize)
}

// ListBatchOptions 供 BatchSerialInput 在出入库/领退料/盘点单据中选批，无需 inv:stock/batch:list 权限。
// inv_stock 与 inv_batch 通过 batch_id 关联；现存量累加全部状态 on_hand_qty，可用量按 normal 状态 (on_hand_qty - reserved_qty) 计算。
func (s *Service) ListBatchOptions(ctx context.Context, itemID uuid.UUID, warehouseID *uuid.UUID, keyword string) ([]invtypes.BatchStockOption, error) {
	type stockRow struct {
		BatchNo      string          `gorm:"column:batch_no"`
		Qty          decimal.Decimal `gorm:"column:qty"`
		AvailableQty decimal.Decimal `gorm:"column:available_qty"`
		ProdDate     *time.Time      `gorm:"column:prod_date"`
		ExpiryDate   *time.Time      `gorm:"column:expiry_date"`
	}
	db := pgdb.DB(ctx).Model(&model.InvStock{}).
		Joins("JOIN inv_batch ON inv_batch.id = inv_stock.batch_id").
		Select(`inv_batch.batch_no AS batch_no,
			COALESCE(SUM(inv_stock.on_hand_qty), 0) AS qty,
			COALESCE(SUM(CASE WHEN inv_stock.stock_status = ? THEN inv_stock.on_hand_qty - inv_stock.reserved_qty ELSE 0 END), 0) AS available_qty,
			inv_batch.prod_date AS prod_date,
			inv_batch.expiry_date AS expiry_date`, invapi.StockStatusNormal).
		Where("inv_stock.item_id = ? AND inv_stock.batch_id <> ?", itemID, uuid.Nil).
		Group("inv_batch.id, inv_batch.batch_no, inv_batch.prod_date, inv_batch.expiry_date")
	if warehouseID != nil && *warehouseID != uuid.Nil {
		if s.mdm != nil {
			allowed, err := s.mdm.AllowsWarehouse(ctx, *warehouseID)
			if err != nil {
				return nil, err
			}
			if !allowed {
				return []invtypes.BatchStockOption{}, nil
			}
		}
		db = db.Where("inv_stock.warehouse_id = ?", *warehouseID)
	} else if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "inv_stock.warehouse_id")
		if err != nil {
			return nil, err
		}
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		db = db.Where("inv_batch.batch_no ILIKE ?", "%"+kw+"%")
	}
	var sRows []stockRow
	if err := db.Order("inv_batch.batch_no ASC").Limit(200).Scan(&sRows).Error; err != nil {
		return nil, httpx.Internal("查询批次库存选项失败", err)
	}

	bMap := make(map[string]invtypes.BatchStockOption, len(sRows))
	order := make([]string, 0, len(sRows))
	for _, r := range sRows {
		opt := invtypes.BatchStockOption{
			BatchNo:      r.BatchNo,
			Qty:          r.Qty,
			AvailableQty: r.AvailableQty,
		}
		if r.ProdDate != nil {
			opt.MfgDate = r.ProdDate.Format("2006-01-02")
		}
		if r.ExpiryDate != nil {
			opt.ExpDate = r.ExpiryDate.Format("2006-01-02")
		}
		bMap[r.BatchNo] = opt
		order = append(order, r.BatchNo)
	}

	// 补充批次档案中尚无库存记录的历史批次
	bdb := pgdb.DB(ctx).Model(&model.InvBatch{}).Where("item_id = ?", itemID)
	if kw := strings.TrimSpace(keyword); kw != "" {
		bdb = bdb.Where("batch_no ILIKE ?", "%"+kw+"%")
	}
	var batches []model.InvBatch
	if err := bdb.Order("created_at DESC").Limit(100).Find(&batches).Error; err == nil {
		for _, b := range batches {
			opt, exists := bMap[b.BatchNo]
			if !exists {
				opt = invtypes.BatchStockOption{BatchNo: b.BatchNo}
				order = append(order, b.BatchNo)
			}
			if b.ProdDate != nil {
				opt.MfgDate = b.ProdDate.Format("2006-01-02")
			}
			if b.ExpiryDate != nil {
				opt.ExpDate = b.ExpiryDate.Format("2006-01-02")
			}
			bMap[b.BatchNo] = opt
		}
	}

	out := make([]invtypes.BatchStockOption, 0, len(order))
	for _, no := range order {
		out = append(out, bMap[no])
	}
	return out, nil
}

// ListSerialOptions 供 BatchSerialInput 在单据中选串号，无需 inv:serial:list 权限。
// inv_serial 通过 batch_id 左连接 inv_batch 获取批次号。
func (s *Service) ListSerialOptions(ctx context.Context, itemID uuid.UUID, warehouseID *uuid.UUID, status, keyword string) ([]invtypes.SerialOption, error) {
	db := pgdb.DB(ctx).Model(&model.InvSerial{}).
		Joins("LEFT JOIN inv_batch ON inv_batch.id = inv_serial.batch_id").
		Select("inv_serial.serial_no AS serial_no, COALESCE(inv_batch.batch_no, '') AS batch_no, inv_serial.status AS status").
		Where("inv_serial.item_id = ?", itemID)
	if warehouseID != nil && *warehouseID != uuid.Nil {
		if s.mdm != nil {
			allowed, err := s.mdm.AllowsWarehouse(ctx, *warehouseID)
			if err != nil {
				return nil, err
			}
			if !allowed {
				return []invtypes.SerialOption{}, nil
			}
		}
		db = db.Where("inv_serial.warehouse_id = ?", *warehouseID)
	} else if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "inv_serial.warehouse_id")
		if err != nil {
			return nil, err
		}
	}
	if st := strings.TrimSpace(status); st != "" {
		db = db.Where("inv_serial.status = ?", st)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		db = db.Where("inv_serial.serial_no ILIKE ?", "%"+kw+"%")
	}
	var rows []invtypes.SerialOption
	if err := db.Order("inv_serial.serial_no ASC").Limit(200).Scan(&rows).Error; err != nil {
		return nil, httpx.Internal("查询序列号选项失败", err)
	}
	if rows == nil {
		rows = []invtypes.SerialOption{}
	}
	return rows, nil
}
