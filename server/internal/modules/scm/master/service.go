package master

import (
	"context"

	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Service struct {
	tx *pgdb.TxManager
}

func NewService(tx *pgdb.TxManager) *Service {
	return &Service{tx: tx}
}

func currentUser(ctx context.Context) string {
	if id, ok := auth.FromContext(ctx); ok {
		return id.Username
	}
	return ""
}

// ==================== 计量单位 ====================

func (s *Service) ListUnits(ctx context.Context) ([]Unit, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []Unit
	err = db.Order("unit_code ASC").Find(&list).Error
	return list, err
}

func (s *Service) CreateUnit(ctx context.Context, u *Unit) error {
	u.CreatedBy = currentUser(ctx)
	u.UpdatedBy = u.CreatedBy
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Create(u).Error)
}

// ==================== 物料主数据 ====================

func (s *Service) ListItems(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Item], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Item{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("item_code ILIKE ? OR item_name ILIKE ? OR spec ILIKE ? OR barcode = ?", like, like, like, q.Keyword)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Item
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[Item]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

func isValidItemType(t string) bool {
	switch t {
	case "goods", "raw", "semi", "service":
		return true
	default:
		return false
	}
}

func (s *Service) CreateItem(ctx context.Context, item *Item) error {
	item.CreatedBy = currentUser(ctx)
	item.UpdatedBy = item.CreatedBy
	if item.ItemType == "" {
		item.ItemType = "goods"
	} else if !isValidItemType(item.ItemType) {
		return httpx.BadRequest("无效物料类型，仅支持 goods/raw/semi/service")
	}
	if item.TrackMode == "" {
		item.TrackMode = "none"
	}
	if item.Status == 0 {
		item.Status = 1
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Create(item).Error)
}

func (s *Service) UpdateItem(ctx context.Context, id uuid.UUID, patch map[string]any) error {
	allowed := map[string]string{
		"itemName":       "item_name",
		"item_name":      "item_name",
		"spec":           "spec",
		"barcode":        "barcode",
		"itemType":       "item_type",
		"item_type":      "item_type",
		"trackMode":      "track_mode",
		"track_mode":     "track_mode",
		"minStock":       "min_stock",
		"min_stock":      "min_stock",
		"maxStock":       "max_stock",
		"max_stock":      "max_stock",
		"refPurPrice":    "ref_pur_price",
		"ref_pur_price":  "ref_pur_price",
		"refSalPrice":    "ref_sal_price",
		"ref_sal_price":  "ref_sal_price",
		"defaultTaxRate": "default_tax_rate",
		"default_tax_rate": "default_tax_rate",
		"status":         "status",
		"remark":         "remark",
	}
	updates := map[string]any{
		"updated_by": currentUser(ctx),
	}
	for k, v := range patch {
		col, ok := allowed[k]
		if !ok {
			continue
		}
		if col == "item_type" {
			sVal, _ := v.(string)
			if !isValidItemType(sVal) {
				return httpx.BadRequest("无效物料类型，仅支持 goods/raw/semi/service")
			}
		}
		updates[col] = v
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Model(&Item{}).Where("id = ?", id).Updates(updates).Error)
}

func (s *Service) ConvertToBaseQty(ctx context.Context, itemID, unitID uuid.UUID, qty decimal.Decimal) (decimal.Decimal, decimal.Decimal, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	var item Item
	if err := db.Where("id = ?", itemID).First(&item).Error; err != nil {
		return decimal.Zero, decimal.Zero, pgdb.TranslateError(err)
	}
	if unitID == uuid.Nil || unitID == item.BaseUnitID {
		return qty, decimal.NewFromInt(1), nil
	}
	var uom ItemUOM
	if err := db.Where("item_id = ? AND unit_id = ?", itemID, unitID).First(&uom).Error; err != nil {
		return decimal.Zero, decimal.Zero, httpx.BadRequest("未配置该物料的辅助单位换算关系")
	}
	return qty.Mul(uom.ConversionRate).Round(4), uom.ConversionRate, nil
}

// ==================== 供应商 / 客户 / 仓库 ====================

func (s *Service) ListSuppliers(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Supplier], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Supplier{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("supplier_code ILIKE ? OR supplier_name ILIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Supplier
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[Supplier]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

func (s *Service) CreateSupplier(ctx context.Context, sup *Supplier) error {
	sup.CreatedBy = currentUser(ctx)
	sup.UpdatedBy = sup.CreatedBy
	if sup.Status == 0 {
		sup.Status = 1
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Create(sup).Error)
}

func (s *Service) ListCustomers(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Customer], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Customer{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("customer_code ILIKE ? OR customer_name ILIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Customer
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[Customer]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

func (s *Service) CreateCustomer(ctx context.Context, cust *Customer) error {
	cust.CreatedBy = currentUser(ctx)
	cust.UpdatedBy = cust.CreatedBy
	if cust.Status == 0 {
		cust.Status = 1
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Create(cust).Error)
}

func (s *Service) ListWarehouses(ctx context.Context) ([]Warehouse, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []Warehouse
	err = db.Order("is_default DESC, wh_code ASC").Find(&list).Error
	return list, err
}

func (s *Service) GetWarehouse(ctx context.Context, id uuid.UUID) (*Warehouse, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var wh Warehouse
	if err := db.Where("id = ?", id).First(&wh).Error; err != nil {
		return nil, pgdb.TranslateError(err)
	}
	return &wh, nil
}

func (s *Service) CreateWarehouse(ctx context.Context, wh *Warehouse) error {
	wh.CreatedBy = currentUser(ctx)
	wh.UpdatedBy = wh.CreatedBy
	if wh.WhType == "" {
		wh.WhType = "normal"
	}
	if wh.Status == 0 {
		wh.Status = 1
	}
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	return pgdb.TranslateError(db.Create(wh).Error)
}
