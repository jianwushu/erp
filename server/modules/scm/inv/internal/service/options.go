package service

import (
	"context"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// InvOptionsResp 库存业务页面下拉精简聚合选项（避免前端直接调用受权限码保护的 mdm 列表接口）。
type InvOptionsResp struct {
	Items      []mdmapi.ItemOption     `json:"items"`
	Warehouses []mdmapi.WarehouseInfo  `json:"warehouses"`
	Categories []mdmapi.CategoryOption `json:"categories"`
	Locations  []mdmapi.LocationOption `json:"locations"`
}

// GetInvOptions 聚合库存业务页面所需的启用物料/仓库/分类/库位精简只读选项。
func (s *Service) GetInvOptions(ctx context.Context, warehouseID *uuid.UUID, itemKeyword string) (*InvOptionsResp, error) {
	out := &InvOptionsResp{
		Items:      []mdmapi.ItemOption{},
		Warehouses: []mdmapi.WarehouseInfo{},
		Categories: []mdmapi.CategoryOption{},
		Locations:  []mdmapi.LocationOption{},
	}
	if s.mdm == nil {
		return out, nil
	}
	items, err := s.mdm.ListActiveItems(ctx, itemKeyword, 500)
	if err != nil {
		return nil, err
	}
	out.Items = items

	cats, err := s.mdm.ListActiveCategories(ctx)
	if err != nil {
		return nil, err
	}
	out.Categories = cats

	whs, err := s.mdm.ListActiveWarehouses(ctx)
	if err != nil {
		return nil, err
	}
	scope, err := s.mdm.UserWarehouses(ctx)
	if err != nil {
		return nil, err
	}
	if scope.All {
		out.Warehouses = whs
	} else {
		allow := make(map[uuid.UUID]struct{}, len(scope.WarehouseIDs))
		for _, id := range scope.WarehouseIDs {
			allow[id] = struct{}{}
		}
		for _, wh := range whs {
			if _, ok := allow[wh.ID]; ok {
				out.Warehouses = append(out.Warehouses, wh)
			}
		}
	}

	locs, err := s.mdm.ListActiveLocations(ctx, warehouseID)
	if err != nil {
		return nil, err
	}
	out.Locations = locs
	return out, nil
}

// BatchStockOption 选批辅助选项（不含单价成本，严格受 L4 仓库过滤）。
type BatchStockOption struct {
	BatchNo      string          `json:"batchNo"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	Qty          decimal.Decimal `json:"qty"`
	MfgDate      string          `json:"mfgDate,omitempty"`
	ExpDate      string          `json:"expDate,omitempty"`
}

// ListBatchOptions 供 BatchSerialInput 在出入库/领退料/盘点单据中选批，无需 inv:stock/batch:list 权限。
// inv_stock 与 inv_batch 通过 batch_id 关联；现存量累加全部状态 on_hand_qty，可用量按 normal 状态 (on_hand_qty - reserved_qty) 计算。
func (s *Service) ListBatchOptions(ctx context.Context, itemID uuid.UUID, warehouseID *uuid.UUID, keyword string) ([]BatchStockOption, error) {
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
				return []BatchStockOption{}, nil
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

	bMap := make(map[string]BatchStockOption, len(sRows))
	order := make([]string, 0, len(sRows))
	for _, r := range sRows {
		opt := BatchStockOption{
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
				opt = BatchStockOption{BatchNo: b.BatchNo}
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

	out := make([]BatchStockOption, 0, len(order))
	for _, no := range order {
		out = append(out, bMap[no])
	}
	return out, nil
}

// SerialOption 选序列号辅助选项（不含成本，受 L4 仓库过滤）。
type SerialOption struct {
	SerialNo string `gorm:"column:serial_no" json:"serialNo"`
	BatchNo  string `gorm:"column:batch_no" json:"batchNo,omitempty"`
	Status   string `gorm:"column:status" json:"status"`
}

// ListSerialOptions 供 BatchSerialInput 在单据中选串号，无需 inv:serial:list 权限。
// inv_serial 通过 batch_id 左连接 inv_batch 获取批次号。
func (s *Service) ListSerialOptions(ctx context.Context, itemID uuid.UUID, warehouseID *uuid.UUID, status, keyword string) ([]SerialOption, error) {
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
				return []SerialOption{}, nil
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
	var rows []SerialOption
	if err := db.Order("inv_serial.serial_no ASC").Limit(200).Scan(&rows).Error; err != nil {
		return nil, httpx.Internal("查询序列号选项失败", err)
	}
	if rows == nil {
		rows = []SerialOption{}
	}
	return rows, nil
}
