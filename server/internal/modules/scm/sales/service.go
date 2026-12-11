package sales

import (
	"context"
	"encoding/json"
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

const BizTypeSalOrder = "sal_order"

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
	gw.RegisterCallback(BizTypeSalOrder, svc.handleOrderApproval)
	return svc
}

func (s *Service) operator(ctx context.Context) (uuid.UUID, string) {
	if id, ok := auth.FromContext(ctx); ok {
		return id.UserID, id.Username
	}
	return uuid.Nil, "system"
}

type CreateOrderReq struct {
	CustomerID      uuid.UUID            `json:"customerId" binding:"required"`
	WarehouseID     uuid.UUID            `json:"warehouseId" binding:"required"`
	DeliveryDate    *time.Time           `json:"deliveryDate"`
	ShippingAddress json.RawMessage      `json:"shippingAddress"`
	LockStock       *bool                `json:"lockStock"`
	Remark          string               `json:"remark"`
	Items           []CreateOrderItemReq `json:"items" binding:"required,min=1"`
}

type CreateOrderItemReq struct {
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty" binding:"required"`
	PriceExclTax decimal.Decimal `json:"priceExclTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	Remark       string          `json:"remark"`
}

func (s *Service) CreateOrder(ctx context.Context, req CreateOrderReq) (*Order, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	orderNo, err := s.codeGen.Next(ctx, "SO")
	if err != nil {
		return nil, err
	}
	uid, uname := s.operator(ctx)
	var deptPtr *uuid.UUID
	if id, ok := auth.FromContext(ctx); ok && id.DeptID != uuid.Nil {
		d := id.DeptID
		deptPtr = &d
	}
	lockStock := true
	if req.LockStock != nil {
		lockStock = *req.LockStock
	}
	addr := req.ShippingAddress
	if len(addr) == 0 {
		addr = json.RawMessage(`{}`)
	}

	hundred := decimal.NewFromInt(100)
	var sumExcl, sumTax, sumIncl decimal.Decimal
	wh := req.WarehouseID

	order := &Order{
		TenantModel:     pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: uname, UpdatedBy: uname},
		OrderNo:         orderNo,
		CustomerID:      req.CustomerID,
		WarehouseID:     &wh,
		SalesmanID:      &uid,
		DeptID:          deptPtr,
		OrderDate:       time.Now().UTC(),
		DeliveryDate:    req.DeliveryDate,
		ShippingAddress: addr,
		CurrencyCode:    "CNY",
		ExchangeRate:    decimal.NewFromInt(1),
		LockStock:       lockStock,
		Status:          "draft",
		Remark:          req.Remark,
		Version:         1,
	}

	items := make([]OrderItem, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest("销售数量必须大于 0")
		}
		baseQty, rate, err := s.masterSvc.ConvertToBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, err
		}
		discFactor := decimal.NewFromInt(1).Sub(it.DiscountRate.Div(hundred))
		netPrice := it.PriceExclTax.Mul(discFactor).Round(6)
		taxFactor := decimal.NewFromInt(1).Add(it.TaxRate.Div(hundred))
		priceIncl := netPrice.Mul(taxFactor).Round(6)
		amtExcl := it.Qty.Mul(netPrice).Round(2)
		amtIncl := it.Qty.Mul(priceIncl).Round(2)
		taxAmt := amtIncl.Sub(amtExcl)

		sumExcl = sumExcl.Add(amtExcl)
		sumTax = sumTax.Add(taxAmt)
		sumIncl = sumIncl.Add(amtIncl)

		lineWh := it.WarehouseID
		if lineWh == uuid.Nil {
			lineWh = req.WarehouseID
		}
		items = append(items, OrderItem{
			ID:             pgdb.NewUUIDv7(),
			TenantID:       tid,
			OrderID:        order.ID,
			WarehouseID:    lineWh,
			ItemID:         it.ItemID,
			UnitID:         it.UnitID,
			Qty:            it.Qty,
			ConversionRate: rate,
			BaseQty:        baseQty,
			PriceExclTax:   it.PriceExclTax,
			DiscountRate:   it.DiscountRate,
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
	if sc != nil && !sc.HasPerm("scm:sal_price:view") {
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
	if sc != nil && !sc.HasPerm("scm:sal_price:view") {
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
			return httpx.BizErr("仅草稿或已驳回状态的销售订单允许提交")
		}
		instID, err := s.approval.Submit(txCtx, approval.SubmitInput{
			BizType:       BizTypeSalOrder,
			BizID:         order.ID,
			BizNo:         order.OrderNo,
			BizTitle:      "销售订单 " + order.OrderNo,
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
			BizType:      BizTypeSalOrder,
			BizID:        id,
			Decision:     decision,
			OperatorID:   uid,
			OperatorName: uname,
			Comment:      comment,
		})
	})
}

// handleOrderApproval 销售订单审核通过时同事务自动锁库；若可用库存不足则整个审批回滚并返回缺口明细。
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
		return httpx.BizErr("当前销售订单不在待审核状态")
	}
	now := time.Now().UTC()
	updates := map[string]any{"updated_by": ev.OperatorName}

	switch ev.Decision {
	case approval.DecisionApproved:
		if order.LockStock {
			var items []OrderItem
			if err := db.Where("order_id = ?", order.ID).Find(&items).Error; err != nil {
				return err
			}
			reserveLines := make([]inventory.ReserveLine, 0, len(items))
			for _, it := range items {
				reserveLines = append(reserveLines, inventory.ReserveLine{
					BizItemID:   it.ID,
					WarehouseID: it.WarehouseID,
					ItemID:      it.ItemID,
					Qty:         it.BaseQty,
				})
			}
			if err := s.invCore.ReserveStock(ctx, inventory.ReserveCmd{
				BizType: BizTypeSalOrder,
				BizID:   order.ID,
				BizNo:   order.OrderNo,
				Lines:   reserveLines,
			}); err != nil {
				return err
			}
		}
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

// CloseOrder 手动结案/取消订单，并自动释放剩余未发货的库存预留。
func (s *Service) CloseOrder(ctx context.Context, id uuid.UUID) error {
	_, uname := s.operator(ctx)
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var order Order
		if err := db.Where("id = ?", id).First(&order).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		if order.Status == "completed" || order.Status == "closed" {
			return httpx.BizErr("订单已完成或已关闭")
		}
		if err := s.invCore.ReleaseReserve(txCtx, BizTypeSalOrder, order.ID); err != nil {
			return err
		}
		return db.Model(&Order{}).Where("id = ?", order.ID).Updates(map[string]any{
			"status":     "closed",
			"updated_by": uname,
		}).Error
	})
}

// ==================== 销售出库单（DN）与核销锁库过账 ====================

type CreateDeliveryReq struct {
	SourceOrderID uuid.UUID                `json:"sourceOrderId" binding:"required"`
	WarehouseID   uuid.UUID                `json:"warehouseId" binding:"required"`
	Remark        string                   `json:"remark"`
	Items         []CreateDeliveryItemReq  `json:"items" binding:"required,min=1"`
}

type CreateDeliveryItemReq struct {
	SourceOrderItemID uuid.UUID       `json:"sourceOrderItemId" binding:"required"`
	ItemID            uuid.UUID       `json:"itemId" binding:"required"`
	LocationID        uuid.UUID       `json:"locationId"`
	BatchID           uuid.UUID       `json:"batchId"`
	UnitID            uuid.UUID       `json:"unitId"`
	Qty               decimal.Decimal `json:"qty" binding:"required"`
}

func (s *Service) CreateDelivery(ctx context.Context, req CreateDeliveryReq) (*Delivery, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return nil, err
	}
	delivNo, err := s.codeGen.Next(ctx, "DN")
	if err != nil {
		return nil, err
	}
	_, uname := s.operator(ctx)

	var delivery *Delivery
	err = s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var so Order
		if err := db.Where("id = ?", req.SourceOrderID).First(&so).Error; err != nil {
			return httpx.BadRequest("来源销售订单不存在")
		}
		if so.Status != "approved" && so.Status != "partial_shipped" {
			return httpx.BizErr("仅已审核或部分发货状态的销售订单允许下推出库")
		}
		deliv := &Delivery{
			TenantModel:     pgdb.TenantModel{ID: pgdb.NewUUIDv7(), TenantID: tid, CreatedBy: uname, UpdatedBy: uname},
			DeliveryNo:      delivNo,
			SourceOrderID:   so.ID,
			SourceOrderNo:   so.OrderNo,
			CustomerID:      so.CustomerID,
			WarehouseID:     req.WarehouseID,
			DeliveryDate:    time.Now().UTC(),
			ShippingAddress: so.ShippingAddress,
			Status:          "draft",
			Remark:          req.Remark,
			Version:         1,
		}
		items := make([]DeliveryItem, 0, len(req.Items))
		var sumExcl, sumTax, sumIncl decimal.Decimal
		hundred := decimal.NewFromInt(100)

		for _, it := range req.Items {
			var soItem OrderItem
			if err := db.Where("id = ? AND order_id = ?", it.SourceOrderItemID, so.ID).First(&soItem).Error; err != nil {
				return httpx.BadRequest("销售订单明细行不存在")
			}
			baseQty, rate, err := s.masterSvc.ConvertToBaseQty(txCtx, it.ItemID, it.UnitID, it.Qty)
			if err != nil {
				return err
			}
			amtExcl := it.Qty.Mul(soItem.PriceExclTax).Round(2)
			taxAmt := amtExcl.Mul(soItem.TaxRate.Div(hundred)).Round(2)
			amtIncl := amtExcl.Add(taxAmt)
			sumExcl = sumExcl.Add(amtExcl)
			sumTax = sumTax.Add(taxAmt)
			sumIncl = sumIncl.Add(amtIncl)

			items = append(items, DeliveryItem{
				ID:                pgdb.NewUUIDv7(),
				TenantID:          tid,
				DeliveryID:        deliv.ID,
				SourceOrderItemID: soItem.ID,
				ItemID:            it.ItemID,
				WarehouseID:       req.WarehouseID,
				LocationID:        it.LocationID,
				BatchID:           it.BatchID,
				UnitID:            it.UnitID,
				Qty:               it.Qty,
				ConversionRate:    rate,
				BaseQty:           baseQty,
				SalePriceExclTax:  soItem.PriceExclTax,
				TaxRate:           soItem.TaxRate,
				AmountExclTax:     amtExcl,
				TaxAmount:         taxAmt,
				AmountInclTax:     amtIncl,
				CreatedAt:         time.Now().UTC(),
			})
		}
		deliv.AmountExclTax = sumExcl
		deliv.TaxAmount = sumTax
		deliv.AmountInclTax = sumIncl
		deliv.Items = items

		if err := db.Create(deliv).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		delivery = deliv
		return nil
	})
	return delivery, err
}

// PostDelivery 销售出库过账：扣减实际库存 + 核销 SO 预留锁库 + 固化结转成本 + 发布应收与成本事件。
func (s *Service) PostDelivery(ctx context.Context, deliveryID uuid.UUID) error {
	_, uname := s.operator(ctx)
	return s.tx.InTx(ctx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}
		var deliv Delivery
		if err := db.Where("id = ?", deliveryID).First(&deliv).Error; err != nil {
			return pgdb.TranslateError(err)
		}
		if deliv.Status != "draft" {
			return httpx.BizErr("该出库单已过账，不可重复过账")
		}
		var items []DeliveryItem
		if err := db.Where("delivery_id = ?", deliv.ID).Find(&items).Error; err != nil {
			return err
		}

		// 1. 校验并回写 SO 已发数量
		invLines := make([]inventory.MovementLine, 0, len(items))
		for _, it := range items {
			var soItem OrderItem
			if err := db.Where("id = ?", it.SourceOrderItemID).First(&soItem).Error; err != nil {
				return httpx.BadRequest("来源销售订单行不存在")
			}
			newShipped := soItem.ShippedQty.Add(it.BaseQty)
			if newShipped.GreaterThan(soItem.BaseQty) {
				return httpx.BizErr("出库数量超出销售订单未发数量")
			}
			if err := db.Model(&OrderItem{}).Where("id = ?", soItem.ID).Update("shipped_qty", newShipped).Error; err != nil {
				return err
			}
			invLines = append(invLines, inventory.MovementLine{
				BizItemID:   it.ID,
				WarehouseID: it.WarehouseID,
				LocationID:  it.LocationID,
				ItemID:      it.ItemID,
				BatchID:     it.BatchID,
				BaseQty:     it.BaseQty,
				ConsumeLock: true,
				LockBizType: BizTypeSalOrder,
				LockBizID:   deliv.SourceOrderID,
			})
		}

		// 2. 调用库存核心扣减库存并核销预留，获取真实结转成本
		postRes, err := s.invCore.PostStockOut(txCtx, inventory.PostMovementCmd{
			BizType: "sal_out",
			BizID:   deliv.ID,
			BizNo:   deliv.DeliveryNo,
			Lines:   invLines,
		})
		if err != nil {
			return err
		}

		// 3. 回写出库明细结转成本（供毛利分析与财务成本结转）
		for _, lr := range postRes.Lines {
			if err := db.Model(&DeliveryItem{}).Where("id = ?", lr.BizItemID).Updates(map[string]any{
				"cost_unit_price": lr.UnitCost,
				"cost_total":      lr.TotalCost,
			}).Error; err != nil {
				return err
			}
		}

		// 4. 更新 SO 状态
		var allSOItems []OrderItem
		if err := db.Where("order_id = ?", deliv.SourceOrderID).Find(&allSOItems).Error; err != nil {
			return err
		}
		allDone := true
		for _, si := range allSOItems {
			if si.ShippedQty.LessThan(si.BaseQty) {
				allDone = false
				break
			}
		}
		soStatus := "partial_shipped"
		if allDone {
			soStatus = "completed"
		}
		if err := db.Model(&Order{}).Where("id = ?", deliv.SourceOrderID).Update("status", soStatus).Error; err != nil {
			return err
		}

		// 5. 标记出库单已过账
		now := time.Now().UTC()
		if err := db.Model(&Delivery{}).Where("id = ?", deliv.ID).Updates(map[string]any{
			"status":     "posted",
			"total_cost": postRes.TotalCost,
			"posted_at":  now,
			"posted_by":  uname,
			"updated_by": uname,
		}).Error; err != nil {
			return err
		}

		if s.evBus != nil {
			s.evBus.PublishAfterCommit(txCtx, "scm.sal.delivery.posted", map[string]any{
				"deliveryId":    deliv.ID,
				"deliveryNo":    deliv.DeliveryNo,
				"customerId":    deliv.CustomerID,
				"amountInclTax": deliv.AmountInclTax,
				"totalCost":     postRes.TotalCost,
			})
		}
		return nil
	})
}

func (s *Service) ListDeliveries(ctx context.Context, q httpx.PageQuery) (*httpx.PageResult[Delivery], error) {
	db, err := s.tx.ReadDB(ctx)
	if err != nil {
		return nil, err
	}
	tx := db.Model(&Delivery{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("delivery_no ILIKE ? OR source_order_no ILIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	offset, limit := q.Normalize()
	var list []Delivery
	if err := tx.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return &httpx.PageResult[Delivery]{List: list, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}
