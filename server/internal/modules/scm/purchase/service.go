package purchase

import (
	"context"
	"time"

	"github.com/erp-base/appkit/approval"
	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/authz"
	"github.com/erp-base/appkit/coderule"
	"github.com/erp-base/appkit/event"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/erp-base/erp-server/internal/modules/scm/inventory"
	"github.com/erp-base/erp-server/internal/modules/scm/master"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const BizTypePurOrder = "pur_order"

type Service struct {
	tx        *pgdb.TxManager
	codeGen   *coderule.Generator
	masterSvc *master.Service
	invCore   *inventory.Core
	approval  approval.Gateway
	evBus     *event.Bus
}

func NewService(
	tx *pgdb.TxManager,
	codeGen *coderule.Generator,
	masterSvc *master.Service,
	invCore *inventory.Core,
	gw approval.Gateway,
	evBus *event.Bus,
) *Service {
	svc := &Service{
		tx:        tx,
		codeGen:   codeGen,
		masterSvc: masterSvc,
		invCore:   invCore,
		approval:  gw,
		evBus:     evBus,
	}
	gw.RegisterCallback(BizTypePurOrder, svc.handleOrderApproval)
	return svc
}

func (s *Service) operator(ctx context.Context) (uuid.UUID, string) {
	if id, ok := auth.FromContext(ctx); ok {
		return id.UserID, id.Username
	}
	return uuid.Nil, "system"
}

type CreateOrderReq struct {
	SupplierID   uuid.UUID             `json:"supplierId" binding:"required"`
	WarehouseID  *uuid.UUID            `json:"warehouseId"`
	OrderDate    *time.Time            `json:"orderDate"`
	ExpectedDate *time.Time            `json:"expectedDate"`
	CurrencyCode string                `json:"currencyCode"`
	Remark       string                `json:"remark"`
	Items        []CreateOrderItemReq  `json:"items" binding:"required,min=1"`
}

type CreateOrderItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	WarehouseID  *uuid.UUID      `json:"warehouseId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty" binding:"required"`
	PriceExclTax decimal.Decimal `json:"priceExclTax"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	Remark       string          `json:"remark"`
}

func (s *Service) CreateOrder(ctx context.Context, req CreateOrderReq) (*Order, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	orderNo, err := s.codeGen.Next(ctx, "PO")
	if err != nil {
		return nil, err
	}
	uid, uname := s.operator(ctx)
	var deptPtr *uuid.UUID
	if id, ok := auth.FromContext(ctx); ok && id.DeptID != uuid.Nil {
		d := id.DeptID
		deptPtr = &d
	}
	orderDate := time.Now().UTC()
	if req.OrderDate != nil {
		orderDate = *req.OrderDate
	}
	cur := req.CurrencyCode
	if cur == "" {
		cur = "CNY"
	}
	hundred := decimal.NewFromInt(100)
	var sumExcl, sumTax, sumIncl decimal.Decimal

	order := &Order{
		TenantModel:  pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: uname, UpdatedBy: uname},
		OrderNo:      orderNo,
		SupplierID:   req.SupplierID,
		WarehouseID:  req.WarehouseID,
		BuyerID:      &uid,
		DeptID:       deptPtr,
		OrderDate:    orderDate,
		ExpectedDate: req.ExpectedDate,
		CurrencyCode: cur,
		ExchangeRate: decimal.NewFromInt(1),
		Status:       "draft",
		Remark:       req.Remark,
		Version:      1,
	}

	items := make([]OrderItem, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest("采购数量必须大于 0")
		}
		baseQty, rate, err := s.masterSvc.ConvertToBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, err
		}
		taxFactor := decimal.NewFromInt(1).Add(it.TaxRate.Div(hundred))
		priceIncl := it.PriceExclTax.Mul(taxFactor).Round(6)
		amtExcl := it.Qty.Mul(it.PriceExclTax).Round(2)
		amtIncl := it.Qty.Mul(priceIncl).Round(2)
		taxAmt := amtIncl.Sub(amtExcl)

		sumExcl = sumExcl.Add(amtExcl)
		sumTax = sumTax.Add(taxAmt)
		sumIncl = sumIncl.Add(amtIncl)

		whID := it.WarehouseID
		if whID == nil {
			whID = req.WarehouseID
		}
		items = append(items, OrderItem{
			ID:             pgdb.NewUUIDv7(),
			TenantID:       tid,
			OrderID:        order.ID,
			ItemID:         it.ItemID,
			WarehouseID:    whID,
			UnitID:         it.UnitID,
			Qty:            it.Qty,
			ConversionRate: rate,
			BaseQty:        baseQty,
			PriceExclTax:   it.PriceExclTax,
			TaxRate:        it.TaxRate,
			PriceInclTax:   priceIncl,
			AmountExclTax:  amtExcl,
			TaxAmount:      taxAmt,
			AmountInclTax:  amtIncl,
			Remark:         it.Remark,
			CreatedAt:      time.Now().UTC(),
		})
	}
	order.AmountExclTax = sumExcl
	order.TaxAmount = sumTax
	order.AmountInclTax = sumIncl
	order.Items = items

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		if err := db.Create(order).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}

func (s *Service) ListOrders(ctx context.Context, q httpx.PageQuery, status string) (*httpx.PageResult[Order], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	sc, _ := authz.FromContext(ctx)
	tx := authz.ApplyDeptScope(db.Model(&Order{}), sc, "", "dept_id")
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("order_no ILIKE ? OR remark ILIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Order
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	if sc != nil && !sc.HasPerm("scm:pur_price:view") {
		for i := range list {
			list[i].AmountExclTax = decimal.Zero
			list[i].TaxAmount = decimal.Zero
			list[i].AmountInclTax = decimal.Zero
		}
	}
	return &httpx.PageResult[Order]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*Order, error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	sc, _ := authz.FromContext(ctx)
	var order Order
	if err := authz.ApplyDeptScope(db, sc, "", "dept_id").Where("id = ?", id).First(&order).Error; err != nil {
		return nil, pgdb.TranslateError(err)
	}
	if err := db.Where("order_id = ?", order.ID).Order("created_at ASC").Find(&order.Items).Error; err != nil {
		return nil, err
	}
	if sc != nil && !sc.HasPerm("scm:pur_price:view") {
		order.AmountExclTax, order.TaxAmount, order.AmountInclTax = decimal.Zero, decimal.Zero, decimal.Zero
		for i := range order.Items {
			order.Items[i].PriceExclTax = decimal.Zero
			order.Items[i].PriceInclTax = decimal.Zero
			order.Items[i].AmountExclTax = decimal.Zero
			order.Items[i].TaxAmount = decimal.Zero
			order.Items[i].AmountInclTax = decimal.Zero
		}
	}
	return &order, nil
}

// SubmitOrder 提交审核（走底座 ApprovalGateway，一期直审、二期无缝切入工作流）
func (s *Service) SubmitOrder(ctx context.Context, id uuid.UUID) error {
	uid, uname := s.operator(ctx)
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var order Order
		if err := db.Where("id = ?", id).First(&order).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		if order.Status != "draft" && order.Status != "rejected" {
			return httpx.BizErr("仅草稿或已驳回状态的订单允许提交审核")
		}
		instID, err := s.approval.Submit(txCtx, approval.SubmitInput{
			BizType:       BizTypePurOrder,
			BizID:         order.ID,
			BizNo:         order.OrderNo,
			BizTitle:      "采购订单 " + order.OrderNo,
			Variables:     map[string]any{"totalAmount": order.AmountInclTax.String()},
			InitiatorID:   uid,
			InitiatorName: uname,
		})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		updates := map[string]any{"status": "pending", "submitted_at": now, "updated_by": uname}
		if instID != uuid.Nil {
			updates["wf_instance_id"] = instID
		}
		return db.Model(&Order{}).Where("id = ?", order.ID).Updates(updates).Error
	})
}

func (s *Service) DecideOrder(ctx context.Context, id uuid.UUID, decision, comment string) error {
	uid, uname := s.operator(ctx)
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		return s.approval.Decide(txCtx, approval.ResultEvent{
			BizType:      BizTypePurOrder,
			BizID:        id,
			Decision:     decision,
			OperatorID:   uid,
			OperatorName: uname,
			Comment:      comment,
		})
	})
}

func (s *Service) handleOrderApproval(ctx context.Context, ev approval.ResultEvent) error {
	db, err := s.tx.WriteDB(ctx)
	if err != nil {
		return err
	}
	var order Order
	if err := db.Where("id = ?", ev.BizID).First(&order).Error; err != nil {
		return pgdb.TranslateError(err)
	}
	if order.Status != "pending" {
		return httpx.BizErr("当前单据不在待审核状态")
	}
	now := time.Now().UTC()
	updates := map[string]any{"updated_by": ev.OperatorName}
	switch ev.Decision {
	case approval.DecisionApproved:
		updates["status"] = "approved"
		updates["approved_at"] = now
		updates["approved_by"] = ev.OperatorName
	case approval.DecisionRejected:
		updates["status"] = "rejected"
	case approval.DecisionWithdrawn:
		updates["status"] = "draft"
	default:
		return httpx.BadRequest("无效审核动作")
	}
	return db.Model(&Order{}).Where("id = ?", order.ID).Updates(updates).Error
}

// ==================== 采购收货单（GRN）与同事务入库过账 ====================

type CreateReceiptReq struct {
	SourceOrderID *uuid.UUID              `json:"sourceOrderId"`
	SupplierID    uuid.UUID               `json:"supplierId" binding:"required"`
	WarehouseID   uuid.UUID               `json:"warehouseId" binding:"required"`
	Remark        string                  `json:"remark"`
	Items         []CreateReceiptItemReq  `json:"items" binding:"required,min=1"`
}

type CreateReceiptItemReq struct {
	SourceOrderItemID *uuid.UUID      `json:"sourceOrderItemId"`
	ItemID            uuid.UUID       `json:"itemId" binding:"required"`
	LocationID        uuid.UUID       `json:"locationId"`
	BatchNo           string          `json:"batchNo"`
	ProdDate          *time.Time      `json:"prodDate"`
	ExpiryDate        *time.Time      `json:"expiryDate"`
	UnitID            uuid.UUID       `json:"unitId"`
	Qty               decimal.Decimal `json:"qty" binding:"required"`
	UnitCostExclTax   decimal.Decimal `json:"unitCostExclTax"`
	TaxRate           decimal.Decimal `json:"taxRate"`
}

func (s *Service) CreateReceipt(ctx context.Context, req CreateReceiptReq) (*Receipt, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	receiptNo, err := s.codeGen.Next(ctx, "GRN")
	if err != nil {
		return nil, err
	}
	_, uname := s.operator(ctx)
	hundred := decimal.NewFromInt(100)
	var sumExcl, sumTax, sumIncl decimal.Decimal

	rec := &Receipt{
		TenantModel:   pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: uname, UpdatedBy: uname},
		ReceiptNo:     receiptNo,
		SourceOrderID: req.SourceOrderID,
		SupplierID:    req.SupplierID,
		WarehouseID:   req.WarehouseID,
		ReceiptDate:   time.Now().UTC(),
		CurrencyCode:  "CNY",
		ExchangeRate:  decimal.NewFromInt(1),
		Status:        "draft",
		Remark:        req.Remark,
		Version:       1,
	}

	items := make([]ReceiptItem, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest("收货数量必须大于 0")
		}
		baseQty, rate, err := s.masterSvc.ConvertToBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, err
		}
		amtExcl := baseQty.Mul(it.UnitCostExclTax).Round(2)
		taxFactor := decimal.NewFromInt(1).Add(it.TaxRate.Div(hundred))
		priceIncl := it.UnitCostExclTax.Mul(taxFactor).Round(6)
		amtIncl := baseQty.Mul(priceIncl).Round(2)
		taxAmt := amtIncl.Sub(amtExcl)

		sumExcl = sumExcl.Add(amtExcl)
		sumTax = sumTax.Add(taxAmt)
		sumIncl = sumIncl.Add(amtIncl)

		items = append(items, ReceiptItem{
			ID:                pgdb.NewUUIDv7(),
			TenantID:          tid,
			ReceiptID:         rec.ID,
			SourceOrderItemID: it.SourceOrderItemID,
			ItemID:            it.ItemID,
			WarehouseID:       req.WarehouseID,
			LocationID:        it.LocationID,
			BatchNo:           it.BatchNo,
			ProdDate:          it.ProdDate,
			ExpiryDate:        it.ExpiryDate,
			UnitID:            it.UnitID,
			Qty:               it.Qty,
			ConversionRate:    rate,
			BaseQty:           baseQty,
			UnitCostExclTax:   it.UnitCostExclTax,
			TaxRate:           it.TaxRate,
			PriceInclTax:      priceIncl,
			AmountExclTax:     amtExcl,
			TaxAmount:         taxAmt,
			AmountInclTax:     amtIncl,
			CreatedAt:         time.Now().UTC(),
		})
	}
	rec.AmountExclTax = sumExcl
	rec.TaxAmount = sumTax
	rec.AmountInclTax = sumIncl
	rec.Items = items

	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		if req.SourceOrderID != nil && *req.SourceOrderID != uuid.Nil {
			var po Order
			if err := db.Where("id = ?", *req.SourceOrderID).First(&po).Error; err != nil {
				return httpx.BadRequest("来源采购订单不存在")
			}
			if po.Status != "approved" && po.Status != "partial_received" {
				return httpx.BizErr("仅已审核或部分收货状态的采购订单允许下推收货")
			}
			rec.SourceOrderNo = po.OrderNo
		}
		if err := db.Create(rec).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// PostReceipt 采购收货单过账：同事务内更新 PO 收货进度 + 调用库存业务核心 PostStockIn + 发布财务应付事件。
func (s *Service) PostReceipt(ctx context.Context, receiptID uuid.UUID) error {
	_, uname := s.operator(ctx)
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var rec Receipt
		if err := db.Where("id = ?", receiptID).First(&rec).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		if rec.Status != "draft" {
			return httpx.BizErr("该收货单已过账，不可重复过账")
		}
		var items []ReceiptItem
		if err := db.Where("receipt_id = ?", rec.ID).Find(&items).Error; err != nil {
			return err
		}

		// 1. 回写采购订单已收货数量与状态
		if rec.SourceOrderID != nil && *rec.SourceOrderID != uuid.Nil {
			for _, it := range items {
				if it.SourceOrderItemID == nil || *it.SourceOrderItemID == uuid.Nil {
					continue
				}
				var poItem OrderItem
				if err := db.Where("id = ?", *it.SourceOrderItemID).First(&poItem).Error; err != nil {
					return httpx.BadRequest("来源采购订单明细不存在")
				}
				newRecQty := poItem.ReceivedQty.Add(it.BaseQty)
				if newRecQty.GreaterThan(poItem.BaseQty) {
					return httpx.BizErr("收货数量超出采购订单未收数量")
				}
				if err := db.Model(&OrderItem{}).Where("id = ?", poItem.ID).Update("received_qty", newRecQty).Error; err != nil {
					return err
				}
			}
			// 检查整张 PO 是否全部收齐
			var allPOItems []OrderItem
			if err := db.Where("order_id = ?", *rec.SourceOrderID).Find(&allPOItems).Error; err != nil {
				return err
			}
			allDone := true
			for _, pi := range allPOItems {
				if pi.ReceivedQty.LessThan(pi.BaseQty) {
					allDone = false
					break
				}
			}
			poStatus := "partial_received"
			if allDone {
				poStatus = "completed"
			}
			if err := db.Model(&Order{}).Where("id = ?", *rec.SourceOrderID).Update("status", poStatus).Error; err != nil {
				return err
			}
		}

		// 2. 调用库存业务核心写入不可变流水与实时库存（按未税单位成本入账）
		invLines := make([]inventory.MovementLine, 0, len(items))
		for _, it := range items {
			invLines = append(invLines, inventory.MovementLine{
				BizItemID:   it.ID,
				WarehouseID: it.WarehouseID,
				LocationID:  it.LocationID,
				ItemID:      it.ItemID,
				BatchNo:     it.BatchNo,
				ProdDate:    it.ProdDate,
				ExpiryDate:  it.ExpiryDate,
				BaseQty:     it.BaseQty,
				UnitCost:    it.UnitCostExclTax,
			})
		}
		if _, err := s.invCore.PostStockIn(txCtx, inventory.PostMovementCmd{
			BizType: "pur_in",
			BizID:   rec.ID,
			BizNo:   rec.ReceiptNo,
			Lines:   invLines,
		}); err != nil {
			return err
		}

		// 3. 标记收货单过账完成（过账不可逆）
		now := time.Now().UTC()
		if err := db.Model(&Receipt{}).Where("id = ?", rec.ID).Updates(map[string]any{
			"status":     "posted",
			"posted_at":  now,
			"posted_by":  uname,
			"updated_by": uname,
		}).Error; err != nil {
			return err
		}

		// 4. 事务提交后发布标准财务应付事件
		if s.evBus != nil {
			s.evBus.PublishAfterCommit(txCtx, "scm.pur.receipt.posted", map[string]any{
				"receiptId":     rec.ID,
				"receiptNo":     rec.ReceiptNo,
				"supplierId":    rec.SupplierID,
				"amountExclTax": rec.AmountExclTax,
				"taxAmount":     rec.TaxAmount,
				"amountInclTax": rec.AmountInclTax,
				"currencyCode":  rec.CurrencyCode,
			})
		}
		return nil
	})
}

func (s *Service) ListReceipts(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Receipt], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Receipt{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("receipt_no ILIKE ? OR source_order_no ILIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Receipt
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[Receipt]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}
