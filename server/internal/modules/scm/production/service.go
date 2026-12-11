package production

import (
	"context"
	"time"

	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/coderule"
	"github.com/erp-base/appkit/event"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/erp-base/erp-server/internal/modules/scm/inventory"
	"github.com/erp-base/erp-server/internal/modules/scm/master"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ==================== BOM 与轻量生产模型 ====================

type BOM struct {
	pgdb.TenantModel
	BOMCode      string          `json:"bomCode" gorm:"type:varchar(64);not null"`
	ParentItemID uuid.UUID       `json:"parentItemId" gorm:"type:uuid;not null"`
	Version      string          `json:"version" gorm:"type:varchar(32);not null;default:'V1.0'"`
	BaseQty      decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null;default:1"`
	IsDefault    bool            `json:"isDefault" gorm:"not null;default:true"`
	Status       int16           `json:"status" gorm:"not null;default:1"`
	Remark       string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Items        []BOMItem       `json:"items" gorm:"-"`
}

func (BOM) TableName() string { return "scm_bom" }

type BOMItem struct {
	ID             uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID       uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	BOMID          uuid.UUID       `json:"bomId" gorm:"type:uuid;not null"`
	ChildItemID    uuid.UUID       `json:"childItemId" gorm:"type:uuid;not null"`
	UnitID         uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty            decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty        decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	ScrapRate      decimal.Decimal `json:"scrapRate" gorm:"type:numeric(5,2);not null;default:0"`
	Sort           int             `json:"sort" gorm:"not null;default:0"`
	CreatedAt      time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
	UpdatedAt      time.Time       `json:"updatedAt" gorm:"type:timestamptz;not null"`
}

func (BOMItem) TableName() string  { return "scm_bom_item" }
func (BOMItem) TenantScoped() bool { return true }

type Order struct {
	pgdb.TenantModel
	OrderNo            string          `json:"orderNo" gorm:"type:varchar(64);not null"`
	ItemID             uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	BOMID              *uuid.UUID      `json:"bomId" gorm:"type:uuid"`
	WarehouseID        uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	PlanQty            decimal.Decimal `json:"planQty" gorm:"type:numeric(18,4);not null"`
	CompletedQty       decimal.Decimal `json:"completedQty" gorm:"type:numeric(18,4);not null;default:0"`
	ActualMaterialCost decimal.Decimal `json:"actualMaterialCost" gorm:"type:numeric(18,2);not null;default:0"`
	Status             string          `json:"status" gorm:"type:varchar(24);not null;default:'released'"` // released / in_progress / completed
	Remark             string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	BOMLines           []OrderBOM      `json:"bomLines" gorm:"-"`
}

func (Order) TableName() string { return "mfg_order" }

type OrderBOM struct {
	ID          uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID    uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	OrderID     uuid.UUID       `json:"orderId" gorm:"type:uuid;not null"`
	ChildItemID uuid.UUID       `json:"childItemId" gorm:"type:uuid;not null"`
	WarehouseID *uuid.UUID      `json:"warehouseId" gorm:"type:uuid"`
	RequiredQty decimal.Decimal `json:"requiredQty" gorm:"type:numeric(18,4);not null"`
	IssuedQty   decimal.Decimal `json:"issuedQty" gorm:"type:numeric(18,4);not null;default:0"`
	ReturnedQty decimal.Decimal `json:"returnedQty" gorm:"type:numeric(18,4);not null;default:0"`
	CreatedAt   time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (OrderBOM) TableName() string  { return "mfg_order_bom" }
func (OrderBOM) TenantScoped() bool { return true }

// ==================== 轻量生产服务 ====================

type Service struct {
	tx        *pgdb.TxManager
	codeGen   *coderule.Generator
	masterSvc *master.Service
	invCore   *inventory.Core
	evBus     *event.Bus
}

func NewService(tx *pgdb.TxManager, codeGen *coderule.Generator, mSvc *master.Service, invCore *inventory.Core, evBus *event.Bus) *Service {
	return &Service{tx: tx, codeGen: codeGen, masterSvc: mSvc, invCore: invCore, evBus: evBus}
}

func (s *Service) operator(ctx context.Context) string {
	if id, ok := auth.FromContext(ctx); ok {
		return id.Username
	}
	return "system"
}

type CreateBOMReq struct {
	BOMCode      string          `json:"bomCode" binding:"required"`
	ParentItemID uuid.UUID       `json:"parentItemId" binding:"required"`
	Version      string          `json:"version"`
	BaseQty      decimal.Decimal `json:"baseQty"`
	Remark       string          `json:"remark"`
	Items        []struct {
		ChildItemID uuid.UUID       `json:"childItemId" binding:"required"`
		UnitID      uuid.UUID       `json:"unitId"`
		Qty         decimal.Decimal `json:"qty" binding:"required"`
		ScrapRate   decimal.Decimal `json:"scrapRate"`
	} `json:"items" binding:"required,min=1"`
}

func (s *Service) ListBOMs(ctx context.Context) ([]BOM, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var list []BOM
	if err := db.Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	for i := range list {
		_ = db.Where("bom_id = ?", list[i].ID).Order("sort ASC").Find(&list[i].Items).Error
	}
	return list, nil
}

func (s *Service) CreateBOM(ctx context.Context, req CreateBOMReq) (*BOM, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	op := s.operator(ctx)
	ver := req.Version
	if ver == "" {
		ver = "V1.0"
	}
	baseQty := req.BaseQty
	if baseQty.LessThanOrEqual(decimal.Zero) {
		baseQty = decimal.NewFromInt(1)
	}
	bom := &BOM{
		TenantModel:  pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: op, UpdatedBy: op},
		BOMCode:      req.BOMCode,
		ParentItemID: req.ParentItemID,
		Version:      ver,
		BaseQty:      baseQty,
		IsDefault:    true,
		Status:       1,
		Remark:       req.Remark,
	}
	now := time.Now().UTC()

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		items := make([]BOMItem, 0, len(req.Items))
		for idx, it := range req.Items {
			if it.ChildItemID == req.ParentItemID {
				return httpx.BadRequest("BOM 子件不能与父件相同（禁止循环引用）")
			}
			bQty, rate, err := s.masterSvc.ConvertToBaseQty(txCtx, it.ChildItemID, it.UnitID, it.Qty)
			if err != nil {
				return err
			}
			items = append(items, BOMItem{
				ID:             pgdb.NewUUIDv7(),
				TenantID:       tid,
				BOMID:          bom.ID,
				ChildItemID:    it.ChildItemID,
				UnitID:         it.UnitID,
				Qty:            it.Qty,
				ConversionRate: rate,
				BaseQty:        bQty,
				ScrapRate:      it.ScrapRate,
				Sort:           idx + 1,
				CreatedAt:      now,
				UpdatedAt:      now,
			})
		}
		bom.Items = items
		if err := db.Create(bom).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	return bom, err
}

// expandOrderBOM 按指定或默认 BOM 展开工单用料明细。
func (s *Service) expandOrderBOM(db *gorm.DB, tid uuid.UUID, mo *Order, bomID *uuid.UUID, now time.Time) (*uuid.UUID, []OrderBOM, error) {
	var bom BOM
	q := db.Where("parent_item_id = ? AND status = 1", mo.ItemID)
	if bomID != nil && *bomID != uuid.Nil {
		q = db.Where("id = ?", *bomID)
	}
	if err := q.Order("is_default DESC, created_at DESC").First(&bom).Error; err != nil {
		return nil, nil, nil
	}
	var bItems []BOMItem
	if err := db.Where("bom_id = ?", bom.ID).Order("sort ASC").Find(&bItems).Error; err != nil {
		return nil, nil, err
	}
	if len(bItems) == 0 {
		return &bom.ID, nil, nil
	}
	baseQty := bom.BaseQty
	if baseQty.LessThanOrEqual(decimal.Zero) {
		baseQty = decimal.NewFromInt(1)
	}
	ratio := mo.PlanQty.Div(baseQty)
	hundred := decimal.NewFromInt(100)
	whCopy := mo.WarehouseID
	bomLines := make([]OrderBOM, 0, len(bItems))
	for _, bi := range bItems {
		scrapFactor := decimal.NewFromInt(1).Add(bi.ScrapRate.Div(hundred))
		reqQty := bi.BaseQty.Mul(ratio).Mul(scrapFactor).Round(4)
		bomLines = append(bomLines, OrderBOM{
			ID:          pgdb.NewUUIDv7(),
			TenantID:    tid,
			OrderID:     mo.ID,
			ChildItemID: bi.ChildItemID,
			WarehouseID: &whCopy,
			RequiredQty: reqQty,
			CreatedAt:   now,
		})
	}
	return &bom.ID, bomLines, nil
}

// CreateOrder 按默认 BOM 自动展开用料并下达生产工单。
func (s *Service) CreateOrder(ctx context.Context, itemID, warehouseID uuid.UUID, bomID *uuid.UUID, planQty decimal.Decimal, remark string) (*Order, error) {
	if planQty.LessThanOrEqual(decimal.Zero) {
		return nil, httpx.BadRequest("计划生产数量必须大于 0")
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	orderNo, err := s.codeGen.Next(ctx, "MO")
	if err != nil {
		return nil, err
	}
	op := s.operator(ctx)
	now := time.Now().UTC()

	mo := &Order{
		TenantModel: pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: op, UpdatedBy: op},
		OrderNo:     orderNo,
		ItemID:      itemID,
		BOMID:       bomID,
		WarehouseID: warehouseID,
		PlanQty:     planQty,
		Status:      "released",
		Remark:      remark,
	}

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		resolvedBOMID, bomLines, err := s.expandOrderBOM(db, tid, mo, bomID, now)
		if err != nil {
			return err
		}
		if resolvedBOMID != nil {
			mo.BOMID = resolvedBOMID
		}
		mo.BOMLines = bomLines
		if err := db.Create(mo).Error; err != nil {
			return err
		}
		if len(bomLines) > 0 {
			return db.Create(&bomLines).Error
		}
		return nil
	})
	return mo, err
}

func (s *Service) ListOrders(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Order], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Order{})
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Order
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	for i := range list {
		_ = db.Where("order_id = ?", list[i].ID).Find(&list[i].BOMLines).Error
	}
	return &httpx.PageResult[Order]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

// IssueMaterials 一键按工单未领用料出库，并将领料成本归集至工单 actual_material_cost。
func (s *Service) IssueMaterials(ctx context.Context, orderID uuid.UUID) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	issueNo, err := s.codeGen.Next(ctx, "MI")
	if err != nil {
		return err
	}
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var mo Order
		if err := db.Where("id = ?", orderID).First(&mo).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		var boms []OrderBOM
		if err := db.Where("order_id = ?", mo.ID).Find(&boms).Error; err != nil {
			return err
		}
		// 若下达工单时产成品尚未建 BOM，领料前自动按当前默认 BOM 补展开用料
		if len(boms) == 0 {
			resolvedBOMID, expanded, err := s.expandOrderBOM(db, tid, &mo, mo.BOMID, time.Now().UTC())
			if err != nil {
				return err
			}
			if len(expanded) == 0 {
				return httpx.BizErr("该产成品尚未配置启用中的 BOM，请先在「BOM 物料清单」中配置子件用料")
			}
			if err := db.Create(&expanded).Error; err != nil {
				return err
			}
			if resolvedBOMID != nil {
				if err := db.Model(&Order{}).Where("id = ?", mo.ID).Update("bom_id", resolvedBOMID).Error; err != nil {
					return err
				}
			}
			boms = expanded
		}
		mvLines := make([]inventory.MovementLine, 0)
		for _, b := range boms {
			remain := b.RequiredQty.Sub(b.IssuedQty)
			if remain.LessThanOrEqual(decimal.Zero) {
				continue
			}
			whID := mo.WarehouseID
			if b.WarehouseID != nil && *b.WarehouseID != uuid.Nil {
				whID = *b.WarehouseID
			}
			mvLines = append(mvLines, inventory.MovementLine{
				BizItemID: b.ID, WarehouseID: whID, ItemID: b.ChildItemID, BaseQty: remain,
			})
			if err := db.Model(&OrderBOM{}).Where("id = ?", b.ID).Update("issued_qty", b.RequiredQty).Error; err != nil {
				return err
			}
		}
		if len(mvLines) == 0 {
			return httpx.BizErr("该工单用料已全部领完，可直接进行完工入库")
		}
		res, err := s.invCore.PostStockOut(txCtx, inventory.PostMovementCmd{
			BizType: "mfg_issue", BizID: pgdb.NewUUIDv7(), BizNo: issueNo, Lines: mvLines,
		})
		if err != nil {
			return err
		}
		return db.Model(&Order{}).Where("id = ?", mo.ID).Updates(map[string]any{
			"actual_material_cost": mo.ActualMaterialCost.Add(res.TotalCost),
			"status":               "in_progress",
		}).Error
	})
}

// CompleteReceipt 生产完工入库：按工单归集单位材料成本入库产成品。
func (s *Service) CompleteReceipt(ctx context.Context, orderID uuid.UUID, qty decimal.Decimal, batchNo string) error {
	if qty.LessThanOrEqual(decimal.Zero) {
		return httpx.BadRequest("完工数量必须大于 0")
	}
	recNo, err := s.codeGen.Next(ctx, "MFGR")
	if err != nil {
		return err
	}
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var mo Order
		if err := db.Where("id = ?", orderID).First(&mo).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		newCompleted := mo.CompletedQty.Add(qty)
		if newCompleted.GreaterThan(mo.PlanQty) {
			return httpx.BizErr("完工入库数量超出工单计划数量")
		}
		unitCost := decimal.Zero
		if mo.PlanQty.GreaterThan(decimal.Zero) {
			unitCost = mo.ActualMaterialCost.Div(mo.PlanQty).Round(6)
		}
		if _, err := s.invCore.PostStockIn(txCtx, inventory.PostMovementCmd{
			BizType: "mfg_receipt",
			BizID:   pgdb.NewUUIDv7(),
			BizNo:   recNo,
			Lines: []inventory.MovementLine{{
				BizItemID:   mo.ID,
				WarehouseID: mo.WarehouseID,
				ItemID:      mo.ItemID,
				BatchNo:     batchNo,
				BaseQty:     qty,
				UnitCost:    unitCost,
				Remark:      "工单完工入库 " + mo.OrderNo,
			}},
		}); err != nil {
			return err
		}
		status := "in_progress"
		if newCompleted.GreaterThanOrEqual(mo.PlanQty) {
			status = "completed"
		}
		if err := db.Model(&Order{}).Where("id = ?", mo.ID).Updates(map[string]any{
			"completed_qty": newCompleted,
			"status":        status,
		}).Error; err != nil {
			return err
		}
		if s.evBus != nil {
			s.evBus.PublishAfterCommit(txCtx, "scm.mfg.receipt.posted", map[string]any{
				"orderId": mo.ID, "orderNo": mo.OrderNo, "receiptNo": recNo, "qty": qty, "unitCost": unitCost,
			})
		}
		return nil
	})
}
