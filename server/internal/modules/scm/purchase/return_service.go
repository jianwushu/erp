package purchase

import (
	"context"
	"time"

	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/erp-base/erp-server/internal/modules/scm/inventory"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Return struct {
	pgdb.TenantModel
	ReturnNo        string          `json:"returnNo" gorm:"type:varchar(64);not null"`
	SourceReceiptID *uuid.UUID      `json:"sourceReceiptId" gorm:"type:uuid"`
	SourceOrderID   *uuid.UUID      `json:"sourceOrderId" gorm:"type:uuid"`
	SupplierID      uuid.UUID       `json:"supplierId" gorm:"type:uuid;not null"`
	WarehouseID     uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	ReturnDate      time.Time       `json:"returnDate" gorm:"type:date;not null"`
	ReturnReason    string          `json:"returnReason" gorm:"type:varchar(255);not null;default:''"`
	AmountExclTax   decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount       decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax   decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	Status          string          `json:"status" gorm:"type:varchar(24);not null;default:'posted'"`
	PostedAt        *time.Time      `json:"postedAt" gorm:"type:timestamptz"`
	PostedBy        string          `json:"postedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark          string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (Return) TableName() string { return "pur_return" }

type ReturnItem struct {
	ID                  uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID            uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	ReturnID            uuid.UUID       `json:"returnId" gorm:"type:uuid;not null"`
	SourceReceiptItemID *uuid.UUID      `json:"sourceReceiptItemId" gorm:"type:uuid"`
	SourceOrderItemID   *uuid.UUID      `json:"sourceOrderItemId" gorm:"type:uuid"`
	ItemID              uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	LocationID          uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	BatchID             uuid.UUID       `json:"batchId" gorm:"type:uuid;not null"`
	UnitID              uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty                 decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate      decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty             decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	UnitCostExclTax     decimal.Decimal `json:"unitCostExclTax" gorm:"type:numeric(18,6);not null;default:0"`
	TaxRate             decimal.Decimal `json:"taxRate" gorm:"type:numeric(5,2);not null;default:13"`
	AmountExclTax       decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount           decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax       decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	CreatedAt           time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (ReturnItem) TableName() string  { return "pur_return_item" }
func (ReturnItem) TenantScoped() bool { return true }

type CreateReturnReq struct {
	SourceReceiptID *uuid.UUID `json:"sourceReceiptId"`
	SourceOrderID   *uuid.UUID `json:"sourceOrderId"`
	SupplierID      uuid.UUID  `json:"supplierId" binding:"required"`
	WarehouseID     uuid.UUID  `json:"warehouseId" binding:"required"`
	ReturnReason    string     `json:"returnReason"`
	Items           []struct {
		SourceOrderItemID *uuid.UUID      `json:"sourceOrderItemId"`
		ItemID            uuid.UUID       `json:"itemId" binding:"required"`
		UnitID            uuid.UUID       `json:"unitId"`
		Qty               decimal.Decimal `json:"qty" binding:"required"`
		UnitCostExclTax   decimal.Decimal `json:"unitCostExclTax"`
		TaxRate           decimal.Decimal `json:"taxRate"`
	} `json:"items" binding:"required,min=1"`
}

func (s *Service) ListReturns(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Return], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Return{})
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Return
	err = tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error
	return &httpx.PageResult[Return]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, err
}

// CreateAndPostReturn 创建采购退货单并同事务扣减库存与回写 PO 退货量。
func (s *Service) CreateAndPostReturn(ctx context.Context, req CreateReturnReq) (*Return, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	retNo, err := s.codeGen.Next(ctx, "PRET")
	if err != nil {
		return nil, err
	}
	_, uname := s.operator(ctx)
	now := time.Now().UTC()
	hundred := decimal.NewFromInt(100)

	ret := &Return{
		TenantModel:     pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: uname, UpdatedBy: uname},
		ReturnNo:        retNo,
		SourceReceiptID: req.SourceReceiptID,
		SourceOrderID:   req.SourceOrderID,
		SupplierID:      req.SupplierID,
		WarehouseID:     req.WarehouseID,
		ReturnDate:      now,
		ReturnReason:    req.ReturnReason,
		Status:          "posted",
		PostedAt:        &now,
		PostedBy:        uname,
	}

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var sumExcl, sumTax, sumIncl decimal.Decimal
		items := make([]ReturnItem, 0, len(req.Items))
		mvLines := make([]inventory.MovementLine, 0, len(req.Items))

		for _, it := range req.Items {
			baseQty, rate, err := s.masterSvc.ConvertToBaseQty(txCtx, it.ItemID, it.UnitID, it.Qty)
			if err != nil {
				return err
			}
			if it.SourceOrderItemID != nil && *it.SourceOrderItemID != uuid.Nil {
				var poItem OrderItem
				if err := db.Where("id = ?", *it.SourceOrderItemID).First(&poItem).Error; err != nil {
					return httpx.BadRequest("来源采购订单明细不存在")
				}
				if poItem.ReturnedQty.Add(baseQty).GreaterThan(poItem.ReceivedQty) {
					return httpx.BizErr("退货数量超出已收货可退数量")
				}
				if err := db.Model(&OrderItem{}).Where("id = ?", poItem.ID).
					Update("returned_qty", poItem.ReturnedQty.Add(baseQty)).Error; err != nil {
					return err
				}
			}

			amtExcl := baseQty.Mul(it.UnitCostExclTax).Round(2)
			taxAmt := amtExcl.Mul(it.TaxRate.Div(hundred)).Round(2)
			amtIncl := amtExcl.Add(taxAmt)
			sumExcl = sumExcl.Add(amtExcl)
			sumTax = sumTax.Add(taxAmt)
			sumIncl = sumIncl.Add(amtIncl)

			lineID := pgdb.NewUUIDv7()
			items = append(items, ReturnItem{
				ID:                lineID,
				TenantID:          tid,
				ReturnID:          ret.ID,
				SourceOrderItemID: it.SourceOrderItemID,
				ItemID:            it.ItemID,
				UnitID:            it.UnitID,
				Qty:               it.Qty,
				ConversionRate:    rate,
				BaseQty:           baseQty,
				UnitCostExclTax:   it.UnitCostExclTax,
				TaxRate:           it.TaxRate,
				AmountExclTax:     amtExcl,
				TaxAmount:         taxAmt,
				AmountInclTax:     amtIncl,
				CreatedAt:         now,
			})
			mvLines = append(mvLines, inventory.MovementLine{
				BizItemID:   lineID,
				WarehouseID: req.WarehouseID,
				ItemID:      it.ItemID,
				BaseQty:     baseQty,
				UnitCost:    it.UnitCostExclTax,
				Remark:      req.ReturnReason,
			})
		}

		ret.AmountExclTax = sumExcl
		ret.TaxAmount = sumTax
		ret.AmountInclTax = sumIncl

		if _, err := s.invCore.PostStockOut(txCtx, inventory.PostMovementCmd{
			BizType: "pur_ret", BizID: ret.ID, BizNo: ret.ReturnNo, Lines: mvLines,
		}); err != nil {
			return err
		}
		if err := db.Create(ret).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if s.evBus != nil {
			s.evBus.PublishAfterCommit(txCtx, "scm.pur.return.posted", map[string]any{
				"returnId": ret.ID, "returnNo": ret.ReturnNo, "supplierId": ret.SupplierID, "amountInclTax": ret.AmountInclTax,
			})
		}
		return nil
	})
	return ret, err
}
