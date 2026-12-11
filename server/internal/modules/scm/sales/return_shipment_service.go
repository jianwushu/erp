package sales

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

// ==================== 客户退货模型 ====================

type Return struct {
	pgdb.TenantModel
	ReturnNo         string          `json:"returnNo" gorm:"type:varchar(64);not null"`
	SourceDeliveryID *uuid.UUID      `json:"sourceDeliveryId" gorm:"type:uuid"`
	SourceOrderID    *uuid.UUID      `json:"sourceOrderId" gorm:"type:uuid"`
	CustomerID       uuid.UUID       `json:"customerId" gorm:"type:uuid;not null"`
	WarehouseID      uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	ReturnDate       time.Time       `json:"returnDate" gorm:"type:date;not null"`
	ReturnReason     string          `json:"returnReason" gorm:"type:varchar(255);not null;default:''"`
	AmountExclTax    decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount        decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax    decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	Status           string          `json:"status" gorm:"type:varchar(24);not null;default:'posted'"`
	PostedAt         *time.Time      `json:"postedAt" gorm:"type:timestamptz"`
	PostedBy         string          `json:"postedBy" gorm:"type:varchar(64);not null;default:''"`
}

func (Return) TableName() string { return "sal_return" }

type ReturnItem struct {
	ID                   uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID             uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	ReturnID             uuid.UUID       `json:"returnId" gorm:"type:uuid;not null"`
	SourceDeliveryItemID *uuid.UUID      `json:"sourceDeliveryItemId" gorm:"type:uuid"`
	SourceOrderItemID    *uuid.UUID      `json:"sourceOrderItemId" gorm:"type:uuid"`
	ItemID               uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	QualityGrade         string          `json:"qualityGrade" gorm:"type:varchar(16);not null;default:'good'"` // good / defect
	TargetWarehouseID    uuid.UUID       `json:"targetWarehouseId" gorm:"type:uuid;not null"`
	LocationID           uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	BatchNo              string          `json:"batchNo" gorm:"type:varchar(64);not null;default:''"`
	UnitID               uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty                  decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate       decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty              decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	CostUnitPrice        decimal.Decimal `json:"costUnitPrice" gorm:"type:numeric(18,6);not null;default:0"`
	TaxRate              decimal.Decimal `json:"taxRate" gorm:"type:numeric(5,2);not null;default:13"`
	AmountExclTax        decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount            decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax        decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	CreatedAt            time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (ReturnItem) TableName() string  { return "sal_return_item" }
func (ReturnItem) TenantScoped() bool { return true }

// ==================== 发货物流记录 ====================

type CreateShipmentReq struct {
	DeliveryID   uuid.UUID `json:"deliveryId" binding:"required"`
	CarrierName  string    `json:"carrierName" binding:"required"`
	TrackingNo   string    `json:"trackingNo" binding:"required"`
	PackageCount int       `json:"packageCount"`
	Remark       string    `json:"remark"`
}

func (s *Service) ListShipments(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Shipment], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Shipment{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("shipment_no ILIKE ? OR delivery_no ILIKE ? OR tracking_no ILIKE ?", like, like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Shipment
	err = tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error
	return &httpx.PageResult[Shipment]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, err
}

func (s *Service) CreateShipment(ctx context.Context, req CreateShipmentReq) (*Shipment, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	shipNo, err := s.codeGen.Next(ctx, "SHIP")
	if err != nil {
		return nil, err
	}
	_, uname := s.operator(ctx)
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return nil, err
	}
	var deliv Delivery
	if err := db.Where("id = ?", req.DeliveryID).First(&deliv).Error; err != nil {
		return nil, httpx.BadRequest("出库单不存在")
	}
	pkgCnt := req.PackageCount
	if pkgCnt <= 0 {
		pkgCnt = 1
	}
	ship := &Shipment{
		TenantModel:  pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: uname, UpdatedBy: uname},
		ShipmentNo:   shipNo,
		DeliveryID:   deliv.ID,
		DeliveryNo:   deliv.DeliveryNo,
		CustomerID:   deliv.CustomerID,
		CarrierName:  req.CarrierName,
		TrackingNo:   req.TrackingNo,
		PackageCount: pkgCnt,
		ShippedAt:    time.Now().UTC(),
		Status:       "shipped",
		Remark:       req.Remark,
	}
	if err := db.Create(ship).Error; err != nil {
		return nil, pgdb.TranslateError(err)
	}
	return ship, nil
}

func (s *Service) SignShipment(ctx context.Context, id uuid.UUID, signedBy string) error {
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return db.Model(&Shipment{}).Where("id = ?", id).Updates(map[string]any{
		"status":    "signed",
		"signed_at": now,
		"signed_by": signedBy,
	}).Error
}

// ==================== 客户退货入库 ====================

type CreateReturnReq struct {
	SourceDeliveryID *uuid.UUID `json:"sourceDeliveryId"`
	SourceOrderID    *uuid.UUID `json:"sourceOrderId"`
	CustomerID       uuid.UUID  `json:"customerId" binding:"required"`
	WarehouseID      uuid.UUID  `json:"warehouseId" binding:"required"`
	ReturnReason     string     `json:"returnReason"`
	Items            []struct {
		SourceOrderItemID *uuid.UUID      `json:"sourceOrderItemId"`
		ItemID            uuid.UUID       `json:"itemId" binding:"required"`
		QualityGrade      string          `json:"qualityGrade"` // good / defect
		TargetWarehouseID uuid.UUID       `json:"targetWarehouseId"`
		UnitID            uuid.UUID       `json:"unitId"`
		Qty               decimal.Decimal `json:"qty" binding:"required"`
		CostUnitPrice     decimal.Decimal `json:"costUnitPrice"`
		SalePriceExclTax  decimal.Decimal `json:"salePriceExclTax"`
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

func (s *Service) CreateAndPostReturn(ctx context.Context, req CreateReturnReq) (*Return, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	retNo, err := s.codeGen.Next(ctx, "SRET")
	if err != nil {
		return nil, err
	}
	_, uname := s.operator(ctx)
	now := time.Now().UTC()
	hundred := decimal.NewFromInt(100)

	ret := &Return{
		TenantModel:      pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: uname, UpdatedBy: uname},
		ReturnNo:         retNo,
		SourceDeliveryID: req.SourceDeliveryID,
		SourceOrderID:    req.SourceOrderID,
		CustomerID:       req.CustomerID,
		WarehouseID:      req.WarehouseID,
		ReturnDate:       now,
		ReturnReason:     req.ReturnReason,
		Status:           "posted",
		PostedAt:         &now,
		PostedBy:         uname,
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
			targetWh := it.TargetWarehouseID
			if targetWh == uuid.Nil {
				targetWh = req.WarehouseID
			}
			grade := it.QualityGrade
			if grade == "" {
				grade = "good"
			}
			amtExcl := it.Qty.Mul(it.SalePriceExclTax).Round(2)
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
				QualityGrade:      grade,
				TargetWarehouseID: targetWh,
				UnitID:            it.UnitID,
				Qty:               it.Qty,
				ConversionRate:    rate,
				BaseQty:           baseQty,
				CostUnitPrice:     it.CostUnitPrice,
				TaxRate:           it.TaxRate,
				AmountExclTax:     amtExcl,
				TaxAmount:         taxAmt,
				AmountInclTax:     amtIncl,
				CreatedAt:         now,
			})
			mvLines = append(mvLines, inventory.MovementLine{
				BizItemID:   lineID,
				WarehouseID: targetWh,
				ItemID:      it.ItemID,
				BaseQty:     baseQty,
				UnitCost:    it.CostUnitPrice,
				Remark:      "客户退货(" + grade + "): " + req.ReturnReason,
			})
		}

		ret.AmountExclTax = sumExcl
		ret.TaxAmount = sumTax
		ret.AmountInclTax = sumIncl

		if _, err := s.invCore.PostStockIn(txCtx, inventory.PostMovementCmd{
			BizType: "sal_ret", BizID: ret.ID, BizNo: ret.ReturnNo, Lines: mvLines,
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
			s.evBus.PublishAfterCommit(txCtx, "scm.sal.return.posted", map[string]any{
				"returnId": ret.ID, "returnNo": ret.ReturnNo, "customerId": ret.CustomerID, "amountInclTax": ret.AmountInclTax,
			})
		}
		return nil
	})
	return ret, err
}
