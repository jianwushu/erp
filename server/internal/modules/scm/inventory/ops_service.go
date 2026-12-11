package inventory

import (
	"context"
	"time"

	"github.com/erp-base/appkit/coderule"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ==================== 库内作业单据模型 ====================

type OtherIO struct {
	pgdb.TenantModel
	IONo        string          `json:"ioNo" gorm:"type:varchar(64);not null"`
	Direction   string          `json:"direction" gorm:"type:varchar(8);not null"` // in / out
	ReasonCode  string          `json:"reasonCode" gorm:"type:varchar(32);not null"`
	WarehouseID uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	BizDate     time.Time       `json:"bizDate" gorm:"type:date;not null"`
	TotalCost   decimal.Decimal `json:"totalCost" gorm:"type:numeric(18,2);not null;default:0"`
	Status      string          `json:"status" gorm:"type:varchar(24);not null;default:'draft'"`
	PostedAt    *time.Time      `json:"postedAt" gorm:"type:timestamptz"`
	PostedBy    string          `json:"postedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark      string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Items       []OtherIOItem   `json:"items" gorm:"-"`
}

func (OtherIO) TableName() string { return "inv_other_io" }

type OtherIOItem struct {
	ID             uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID       uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	IOID           uuid.UUID       `json:"ioId" gorm:"type:uuid;not null"`
	ItemID         uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	LocationID     uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	BatchNo        string          `json:"batchNo" gorm:"type:varchar(64);not null;default:''"`
	UnitID         uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty            decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty        decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	UnitCost       decimal.Decimal `json:"unitCost" gorm:"type:numeric(18,6);not null;default:0"`
	TotalCost      decimal.Decimal `json:"totalCost" gorm:"type:numeric(18,2);not null;default:0"`
	Remark         string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt      time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (OtherIOItem) TableName() string  { return "inv_other_io_item" }
func (OtherIOItem) TenantScoped() bool { return true }

type Transfer struct {
	pgdb.TenantModel
	TransferNo   string         `json:"transferNo" gorm:"type:varchar(64);not null"`
	Mode         string         `json:"mode" gorm:"type:varchar(16);not null;default:'one_step'"` // one_step / two_step
	FromWhID     uuid.UUID      `json:"fromWhId" gorm:"type:uuid;not null"`
	ToWhID       uuid.UUID      `json:"toWhId" gorm:"type:uuid;not null"`
	TransferDate time.Time      `json:"transferDate" gorm:"type:date;not null"`
	Status       string         `json:"status" gorm:"type:varchar(24);not null;default:'draft'"` // draft / in_transit / completed
	ShippedAt    *time.Time     `json:"shippedAt" gorm:"type:timestamptz"`
	ReceivedAt   *time.Time     `json:"receivedAt" gorm:"type:timestamptz"`
	Remark       string         `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Items        []TransferItem `json:"items" gorm:"-"`
}

func (Transfer) TableName() string { return "inv_transfer" }

type TransferItem struct {
	ID             uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID       uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	TransferID     uuid.UUID       `json:"transferId" gorm:"type:uuid;not null"`
	ItemID         uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	FromLocationID uuid.UUID       `json:"fromLocationId" gorm:"type:uuid;not null"`
	ToLocationID   uuid.UUID       `json:"toLocationId" gorm:"type:uuid;not null"`
	BatchID        uuid.UUID       `json:"batchId" gorm:"type:uuid;not null"`
	UnitID         uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty            decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty        decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	UnitCost       decimal.Decimal `json:"unitCost" gorm:"type:numeric(18,6);not null;default:0"`
	Remark         string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt      time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (TransferItem) TableName() string  { return "inv_transfer_item" }
func (TransferItem) TenantScoped() bool { return true }

type Stocktake struct {
	pgdb.TenantModel
	StocktakeNo   string          `json:"stocktakeNo" gorm:"type:varchar(64);not null"`
	WarehouseID   uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	ScopeType     string          `json:"scopeType" gorm:"type:varchar(16);not null;default:'all'"`
	BlindMode     bool            `json:"blindMode" gorm:"not null;default:false"`
	StocktakeDate time.Time       `json:"stocktakeDate" gorm:"type:date;not null"`
	DiffTotalCost decimal.Decimal `json:"diffTotalCost" gorm:"type:numeric(18,2);not null;default:0"`
	Status        string          `json:"status" gorm:"type:varchar(24);not null;default:'counting'"` // counting / posted
	PostedAt      *time.Time      `json:"postedAt" gorm:"type:timestamptz"`
	PostedBy      string          `json:"postedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark        string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Items         []StocktakeItem `json:"items" gorm:"-"`
}

func (Stocktake) TableName() string { return "inv_stocktake" }

type StocktakeItem struct {
	ID          uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID    uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	StocktakeID uuid.UUID       `json:"stocktakeId" gorm:"type:uuid;not null"`
	ItemID      uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	LocationID  uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	BatchID     uuid.UUID       `json:"batchId" gorm:"type:uuid;not null"`
	BookQty     decimal.Decimal `json:"bookQty" gorm:"type:numeric(18,4);not null;default:0"`
	ActualQty   decimal.Decimal `json:"actualQty" gorm:"type:numeric(18,4);not null;default:0"`
	DiffQty     decimal.Decimal `json:"diffQty" gorm:"type:numeric(18,4);not null;default:0"`
	UnitCost    decimal.Decimal `json:"unitCost" gorm:"type:numeric(18,6);not null;default:0"`
	DiffCost    decimal.Decimal `json:"diffCost" gorm:"type:numeric(18,2);not null;default:0"`
	Remark      string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt   time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (StocktakeItem) TableName() string  { return "inv_stocktake_item" }
func (StocktakeItem) TenantScoped() bool { return true }

// ==================== 库内作业服务 ====================

type OpsService struct {
	tx      *pgdb.TxManager
	core    *Core
	codeGen *coderule.Generator
}

func NewOpsService(tx *pgdb.TxManager, core *Core, codeGen *coderule.Generator) *OpsService {
	return &OpsService{tx: tx, core: core, codeGen: codeGen}
}

// ---------- 1. 其他出入库 ----------

type CreateOtherIOReq struct {
	Direction   string `json:"direction" binding:"required"` // in / out
	ReasonCode  string `json:"reasonCode" binding:"required"`
	WarehouseID uuid.UUID `json:"warehouseId" binding:"required"`
	Remark      string `json:"remark"`
	Items       []struct {
		ItemID   uuid.UUID       `json:"itemId" binding:"required"`
		UnitID   uuid.UUID       `json:"unitId"`
		BatchNo  string          `json:"batchNo"`
		Qty      decimal.Decimal `json:"qty" binding:"required"`
		UnitCost decimal.Decimal `json:"unitCost"`
	} `json:"items" binding:"required,min=1"`
}

func (s *OpsService) ListOtherIO(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[OtherIO], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&OtherIO{})
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []OtherIO
	err = tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error
	return &httpx.PageResult[OtherIO]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, err
}

func (s *OpsService) CreateAndPostOtherIO(ctx context.Context, req CreateOtherIOReq) (*OtherIO, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	ioNo, err := s.codeGen.Next(ctx, "IO")
	if err != nil {
		return nil, err
	}
	op := s.core.operator(ctx)
	now := time.Now().UTC()

	doc := &OtherIO{
		TenantModel: pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: op, UpdatedBy: op},
		IONo:        ioNo,
		Direction:   req.Direction,
		ReasonCode:  req.ReasonCode,
		WarehouseID: req.WarehouseID,
		BizDate:     now,
		Status:      "posted",
		PostedAt:    &now,
		PostedBy:    op,
		Remark:      req.Remark,
	}

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		items := make([]OtherIOItem, 0, len(req.Items))
		mvLines := make([]MovementLine, 0, len(req.Items))

		for _, it := range req.Items {
			baseQty, rate, err := s.core.masterSvc.ConvertToBaseQty(txCtx, it.ItemID, it.UnitID, it.Qty)
			if err != nil {
				return err
			}
			lineID := pgdb.NewUUIDv7()
			items = append(items, OtherIOItem{
				ID:             lineID,
				TenantID:       tid,
				IOID:           doc.ID,
				ItemID:         it.ItemID,
				BatchNo:        it.BatchNo,
				UnitID:         it.UnitID,
				Qty:            it.Qty,
				ConversionRate: rate,
				BaseQty:        baseQty,
				UnitCost:       it.UnitCost,
				TotalCost:      baseQty.Mul(it.UnitCost).Round(2),
				CreatedAt:      now,
			})
			mvLines = append(mvLines, MovementLine{
				BizItemID:   lineID,
				WarehouseID: req.WarehouseID,
				ItemID:      it.ItemID,
				BatchNo:     it.BatchNo,
				BaseQty:     baseQty,
				UnitCost:    it.UnitCost,
				Remark:      req.Remark,
			})
		}

		var postRes *PostResult
		if req.Direction == "in" {
			postRes, err = s.core.PostStockIn(txCtx, PostMovementCmd{BizType: "other_in", BizID: doc.ID, BizNo: doc.IONo, Lines: mvLines})
		} else {
			postRes, err = s.core.PostStockOut(txCtx, PostMovementCmd{BizType: "other_out", BizID: doc.ID, BizNo: doc.IONo, Lines: mvLines})
		}
		if err != nil {
			return err
		}
		doc.TotalCost = postRes.TotalCost
		if err := db.Create(doc).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	return doc, err
}

// ---------- 2. 库存调拨（支持一步调拨 & 两步在途调拨） ----------

type CreateTransferReq struct {
	Mode     string    `json:"mode"` // one_step / two_step
	FromWhID uuid.UUID `json:"fromWhId" binding:"required"`
	ToWhID   uuid.UUID `json:"toWhId" binding:"required"`
	Remark   string    `json:"remark"`
	Items    []struct {
		ItemID uuid.UUID       `json:"itemId" binding:"required"`
		UnitID uuid.UUID       `json:"unitId"`
		Qty    decimal.Decimal `json:"qty" binding:"required"`
	} `json:"items" binding:"required,min=1"`
}

func (s *OpsService) ListTransfers(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Transfer], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Transfer{})
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Transfer
	err = tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error
	return &httpx.PageResult[Transfer]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, err
}

func (s *OpsService) CreateTransfer(ctx context.Context, req CreateTransferReq) (*Transfer, error) {
	if req.FromWhID == req.ToWhID {
		return nil, httpx.BadRequest("调出仓库与调入仓库不能相同")
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	trNo, err := s.codeGen.Next(ctx, "TR")
	if err != nil {
		return nil, err
	}
	mode := req.Mode
	if mode == "" {
		mode = "one_step"
	}
	op := s.core.operator(ctx)
	now := time.Now().UTC()

	tr := &Transfer{
		TenantModel:  pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: op, UpdatedBy: op},
		TransferNo:   trNo,
		Mode:         mode,
		FromWhID:     req.FromWhID,
		ToWhID:       req.ToWhID,
		TransferDate: now,
		Status:       "draft",
		Remark:       req.Remark,
	}

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		items := make([]TransferItem, 0, len(req.Items))
		for _, it := range req.Items {
			baseQty, rate, err := s.core.masterSvc.ConvertToBaseQty(txCtx, it.ItemID, it.UnitID, it.Qty)
			if err != nil {
				return err
			}
			items = append(items, TransferItem{
				ID:             pgdb.NewUUIDv7(),
				TenantID:       tid,
				TransferID:     tr.ID,
				ItemID:         it.ItemID,
				UnitID:         it.UnitID,
				Qty:            it.Qty,
				ConversionRate: rate,
				BaseQty:        baseQty,
				CreatedAt:      now,
			})
		}
		tr.Items = items
		if err := db.Create(tr).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	return tr, err
}

// ShipTransfer 调拨发出：一步调拨直接完成出+入；两步调拨出库并增加调入仓 in_transit_qty。
func (s *OpsService) ShipTransfer(ctx context.Context, transferID uuid.UUID) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var tr Transfer
		if err := db.Where("id = ?", transferID).First(&tr).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		if tr.Status != "draft" {
			return httpx.BizErr("仅草稿状态的调拨单允许发出")
		}
		var items []TransferItem
		if err := db.Where("transfer_id = ?", tr.ID).Find(&items).Error; err != nil {
			return err
		}

		outLines := make([]MovementLine, 0, len(items))
		for _, it := range items {
			outLines = append(outLines, MovementLine{
				BizItemID:   it.ID,
				WarehouseID: tr.FromWhID,
				ItemID:      it.ItemID,
				BatchID:     it.BatchID,
				BaseQty:     it.BaseQty,
			})
		}
		outRes, err := s.core.PostStockOut(txCtx, PostMovementCmd{BizType: "tr_out", BizID: tr.ID, BizNo: tr.TransferNo, Lines: outLines})
		if err != nil {
			return err
		}
		costMap := make(map[uuid.UUID]decimal.Decimal, len(outRes.Lines))
		for _, lr := range outRes.Lines {
			costMap[lr.BizItemID] = lr.UnitCost
			_ = db.Model(&TransferItem{}).Where("id = ?", lr.BizItemID).Update("unit_cost", lr.UnitCost).Error
		}

		now := time.Now().UTC()
		if tr.Mode == "one_step" {
			inLines := make([]MovementLine, 0, len(items))
			for _, it := range items {
				inLines = append(inLines, MovementLine{
					BizItemID:   it.ID,
					WarehouseID: tr.ToWhID,
					ItemID:      it.ItemID,
					BatchID:     it.BatchID,
					BaseQty:     it.BaseQty,
					UnitCost:    costMap[it.ID],
				})
			}
			if _, err := s.core.PostStockIn(txCtx, PostMovementCmd{BizType: "tr_in", BizID: tr.ID, BizNo: tr.TransferNo, Lines: inLines}); err != nil {
				return err
			}
			return db.Model(&Transfer{}).Where("id = ?", tr.ID).Updates(map[string]any{
				"status": "completed", "shipped_at": now, "received_at": now,
			}).Error
		}

		// 两步在途调拨：增加调入仓在途数量
		for _, it := range items {
			st, err := s.core.lockOrCreateStock(db, tid, tr.ToWhID, it.ToLocationID, it.ItemID, it.BatchID)
			if err != nil {
				return err
			}
			if err := db.Model(&Stock{}).Where("id = ?", st.ID).Updates(map[string]any{
				"in_transit_qty": st.InTransitQty.Add(it.BaseQty),
				"version":        gorm.Expr("version + 1"),
				"updated_at":     now,
			}).Error; err != nil {
				return err
			}
		}
		return db.Model(&Transfer{}).Where("id = ?", tr.ID).Updates(map[string]any{
			"status": "in_transit", "shipped_at": now,
		}).Error
	})
}

// ReceiveTransfer 两步调拨签收：扣减在途并正式入库调入仓。
func (s *OpsService) ReceiveTransfer(ctx context.Context, transferID uuid.UUID) error {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return err
	}
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var tr Transfer
		if err := db.Where("id = ?", transferID).First(&tr).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		if tr.Status != "in_transit" {
			return httpx.BizErr("仅在途状态的调拨单允许签收")
		}
		var items []TransferItem
		if err := db.Where("transfer_id = ?", tr.ID).Find(&items).Error; err != nil {
			return err
		}

		now := time.Now().UTC()
		inLines := make([]MovementLine, 0, len(items))
		for _, it := range items {
			st, err := s.core.lockOrCreateStock(db, tid, tr.ToWhID, it.ToLocationID, it.ItemID, it.BatchID)
			if err != nil {
				return err
			}
			newTransit := st.InTransitQty.Sub(it.BaseQty)
			if newTransit.IsNegative() {
				newTransit = decimal.Zero
			}
			if err := db.Model(&Stock{}).Where("id = ?", st.ID).Updates(map[string]any{
				"in_transit_qty": newTransit, "updated_at": now,
			}).Error; err != nil {
				return err
			}
			inLines = append(inLines, MovementLine{
				BizItemID:   it.ID,
				WarehouseID: tr.ToWhID,
				ItemID:      it.ItemID,
				BatchID:     it.BatchID,
				BaseQty:     it.BaseQty,
				UnitCost:    it.UnitCost,
			})
		}
		if _, err := s.core.PostStockIn(txCtx, PostMovementCmd{BizType: "tr_in", BizID: tr.ID, BizNo: tr.TransferNo, Lines: inLines}); err != nil {
			return err
		}
		return db.Model(&Transfer{}).Where("id = ?", tr.ID).Updates(map[string]any{
			"status": "completed", "received_at": now,
		}).Error
	})
}

// ---------- 3. 库存盘点（支持盲盘 + 一键过账调平账面） ----------

func (s *OpsService) ListStocktakes(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Stocktake], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Stocktake{})
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Stocktake
	err = tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error
	return &httpx.PageResult[Stocktake]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, err
}

func (s *OpsService) GetStocktake(ctx context.Context, id uuid.UUID) (*Stocktake, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	var st Stocktake
	if err := db.Where("id = ?", id).First(&st).Error; err != nil {
		return nil, pgdb.TranslateError(err)
	}
	if err := db.Where("stocktake_id = ?", st.ID).Find(&st.Items).Error; err != nil {
		return nil, err
	}
	return &st, nil
}

// CreateStocktake 按仓库当前实时库存自动生成盘点账面快照。
func (s *OpsService) CreateStocktake(ctx context.Context, warehouseID uuid.UUID, blindMode bool, remark string) (*Stocktake, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	stNo, err := s.codeGen.Next(ctx, "ST")
	if err != nil {
		return nil, err
	}
	op := s.core.operator(ctx)
	now := time.Now().UTC()

	st := &Stocktake{
		TenantModel:   pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: op, UpdatedBy: op},
		StocktakeNo:   stNo,
		WarehouseID:   warehouseID,
		ScopeType:     "all",
		BlindMode:     blindMode,
		StocktakeDate: now,
		Status:        "counting",
		Remark:        remark,
	}

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var stocks []Stock
		if err := db.Where("warehouse_id = ? AND on_hand_qty <> 0", warehouseID).Find(&stocks).Error; err != nil {
			return err
		}
		items := make([]StocktakeItem, 0, len(stocks))
		for _, sk := range stocks {
			items = append(items, StocktakeItem{
				ID:          pgdb.NewUUIDv7(),
				TenantID:    tid,
				StocktakeID: st.ID,
				ItemID:      sk.ItemID,
				LocationID:  sk.LocationID,
				BatchID:     sk.BatchID,
				BookQty:     sk.OnHandQty,
				ActualQty:   sk.OnHandQty,
				DiffQty:     decimal.Zero,
				UnitCost:    sk.AvgCost,
				DiffCost:    decimal.Zero,
				CreatedAt:   now,
			})
		}
		st.Items = items
		if err := db.Create(st).Error; err != nil {
			return err
		}
		if len(items) > 0 {
			return db.Create(&items).Error
		}
		return nil
	})
	return st, err
}

type StocktakeCountInput struct {
	ItemRowID uuid.UUID       `json:"id" binding:"required"`
	ActualQty decimal.Decimal `json:"actualQty" binding:"required"`
}

// PostStocktake 录入实盘数量并立即过账调账（正差盘盈入库、负差盘亏出库）。
func (s *OpsService) PostStocktake(ctx context.Context, stID uuid.UUID, counts []StocktakeCountInput) error {
	op := s.core.operator(ctx)
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var st Stocktake
		if err := db.Where("id = ?", stID).First(&st).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		if st.Status != "counting" {
			return httpx.BizErr("该盘点单已过账")
		}
		countMap := make(map[uuid.UUID]decimal.Decimal, len(counts))
		for _, c := range counts {
			countMap[c.ItemRowID] = c.ActualQty
		}

		var items []StocktakeItem
		if err := db.Where("stocktake_id = ?", st.ID).Find(&items).Error; err != nil {
			return err
		}

		var gainLines, lossLines []MovementLine
		var diffTotalCost decimal.Decimal
		for _, it := range items {
			actual := it.ActualQty
			if v, ok := countMap[it.ID]; ok {
				actual = v
			}
			diff := actual.Sub(it.BookQty)
			diffCost := diff.Mul(it.UnitCost).Round(2)
			diffTotalCost = diffTotalCost.Add(diffCost)

			if err := db.Model(&StocktakeItem{}).Where("id = ?", it.ID).Updates(map[string]any{
				"actual_qty": actual, "diff_qty": diff, "diff_cost": diffCost,
			}).Error; err != nil {
				return err
			}
			if diff.GreaterThan(decimal.Zero) {
				gainLines = append(gainLines, MovementLine{
					BizItemID: it.ID, WarehouseID: st.WarehouseID, LocationID: it.LocationID,
					ItemID: it.ItemID, BatchID: it.BatchID, BaseQty: diff, UnitCost: it.UnitCost,
				})
			} else if diff.LessThan(decimal.Zero) {
				lossLines = append(lossLines, MovementLine{
					BizItemID: it.ID, WarehouseID: st.WarehouseID, LocationID: it.LocationID,
					ItemID: it.ItemID, BatchID: it.BatchID, BaseQty: diff.Abs(),
				})
			}
		}

		if len(gainLines) > 0 {
			if _, err := s.core.PostStockIn(txCtx, PostMovementCmd{BizType: "st_gain", BizID: st.ID, BizNo: st.StocktakeNo, Lines: gainLines}); err != nil {
				return err
			}
		}
		if len(lossLines) > 0 {
			if _, err := s.core.PostStockOut(txCtx, PostMovementCmd{BizType: "st_loss", BizID: st.ID, BizNo: st.StocktakeNo, Lines: lossLines}); err != nil {
				return err
			}
		}

		now := time.Now().UTC()
		return db.Model(&Stocktake{}).Where("id = ?", st.ID).Updates(map[string]any{
			"status": "posted", "diff_total_cost": diffTotalCost, "posted_at": now, "posted_by": op,
		}).Error
	})
}

// ---------- 4. 批次 / 单据全链路追溯 ----------

func (s *OpsService) TraceByKeyword(ctx context.Context, keyword string) ([]Ledger, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	var list []Ledger
	err = db.Table("inv_stock_ledger l").
		Joins("LEFT JOIN inv_batch b ON b.id = l.batch_id AND b.tenant_id = l.tenant_id").
		Where("l.tenant_id = ? AND (b.batch_no = ? OR l.biz_no = ? OR l.ledger_no = ?)", tid, keyword, keyword, keyword).
		Order("l.posted_at ASC").
		Find(&list).Error
	return list, err
}
