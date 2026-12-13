package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/modules/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 销售订单（sal_order）：信用控制、底价/毛利红线、审核锁库、预估 vs 实际毛利、下推出库
// ============================================================================

type OrderFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	DocStatus  string
	ExecStatus string
	Page       int
	PageSize   int
}

type OrderItemReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	PriceSource  string          `json:"priceSource"`
	ExpectedDate *time.Time      `json:"expectedDate"`
	WarehouseID  *uuid.UUID      `json:"warehouseId"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type SaveOrderReq struct {
	BillDate      time.Time       `json:"billDate"`
	CustomerID    uuid.UUID       `json:"customerId"`
	OwnerID       *uuid.UUID      `json:"ownerId"`
	DeptID        *uuid.UUID      `json:"deptId"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	CurrencyCode  string          `json:"currencyCode"`
	ExchangeRate  decimal.Decimal `json:"exchangeRate"`
	TaxIncluded   bool            `json:"taxIncluded"`
	PaymentTermID *uuid.UUID      `json:"paymentTermId"`
	ExpectedDate  *time.Time      `json:"expectedDate"`
	SourceQuoteID *uuid.UUID      `json:"sourceQuoteId"`
	SourceOppID   *uuid.UUID      `json:"sourceOppId"`
	PlanTrackNo   string          `json:"planTrackNo"`
	SourceChannel string          `json:"sourceChannel"`
	Remark        string          `json:"remark"`
	Items         []OrderItemReq  `json:"items"`
}

type OrderItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	OrderID           uuid.UUID        `json:"orderId"`
	LineNo            int              `json:"lineNo"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	PlannedQty        decimal.Decimal  `json:"plannedQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ExecutedQty       decimal.Decimal  `json:"executedQty"`
	ReturnedQty       decimal.Decimal  `json:"returnedQty"`
	ReservedQty       decimal.Decimal  `json:"reservedQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	DiscountRate      decimal.Decimal  `json:"discountRate"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	PriceSource       string           `json:"priceSource"`
	FloorPrice        *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BelowFloor        bool             `json:"belowFloor"`
	ExpectedDate      *time.Time       `json:"expectedDate,omitempty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
	SrcType           string           `json:"srcType,omitempty"`
	SrcID             *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID       `json:"srcLineId,omitempty"`
	Closed            bool             `json:"closed"`
	Remark            string           `json:"remark"`
}

type OrderDTO struct {
	ID                         uuid.UUID        `json:"id"`
	BillNo                     string           `json:"billNo"`
	BillDate                   time.Time        `json:"billDate"`
	CustomerID                 uuid.UUID        `json:"customerId"`
	CustomerCode               string           `json:"customerCode,omitempty"`
	CustomerName               string           `json:"customerName,omitempty"`
	OwnerID                    *uuid.UUID       `json:"ownerId,omitempty"`
	DeptID                     *uuid.UUID       `json:"deptId,omitempty"`
	WarehouseID                *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName              string           `json:"warehouseName,omitempty"`
	CurrencyCode               string           `json:"currencyCode"`
	ExchangeRate               decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded                bool             `json:"taxIncluded"`
	PaymentTermID              *uuid.UUID       `json:"paymentTermId,omitempty"`
	ExpectedDate               *time.Time       `json:"expectedDate,omitempty"`
	SourceQuoteID              *uuid.UUID       `json:"sourceQuoteId,omitempty"`
	SourceOppID                *uuid.UUID       `json:"sourceOppId,omitempty"`
	PlanTrackNo                string           `json:"planTrackNo"`
	CreditExceeded             bool             `json:"creditExceeded"`
	CreditWarning              string           `json:"creditWarning"`
	BelowFloorPrice            bool             `json:"belowFloorPrice"`
	LowMargin                  bool             `json:"lowMargin"`
	Reserved                   bool             `json:"reserved"`
	SourceChannel              string           `json:"sourceChannel"`
	DocStatus                  string           `json:"docStatus"`
	ExecStatus                 string           `json:"execStatus"`
	Closed                     bool             `json:"closed"`
	TotalQty                   decimal.Decimal  `json:"totalQty"`
	TotalAmount                *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount             *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax         *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount                 *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax          *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstRevenue                 *decimal.Decimal `json:"estRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstCost                    *decimal.Decimal `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstProfit                  *decimal.Decimal `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate              *decimal.Decimal `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	ActualOutRevenue           *decimal.Decimal `json:"actualOutRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualOutRevenueWithTax    *decimal.Decimal `json:"actualOutRevenueWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualOutCost              *decimal.Decimal `json:"actualOutCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualReturnRevenue        *decimal.Decimal `json:"actualReturnRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualReturnRevenueWithTax *decimal.Decimal `json:"actualReturnRevenueWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualReturnCost           *decimal.Decimal `json:"actualReturnCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualNetRevenue           *decimal.Decimal `json:"actualNetRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualNetCost              *decimal.Decimal `json:"actualNetCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualNetProfit            *decimal.Decimal `json:"actualNetProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	ProfitVariance             *decimal.Decimal `json:"profitVariance,omitempty" mask:"erp:field:margin" sens:"S2"`
	Remark                     string           `json:"remark"`
	Version                    int              `json:"version"`
	ApprovedBy                 *uuid.UUID       `json:"approvedBy,omitempty"`
	ApprovedAt                 *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt                  time.Time        `json:"createdAt"`
	Items                      []OrderItemDTO   `json:"items,omitempty"`
}

func (s *Service) ListOrders(ctx context.Context, f OrderFilter) ([]OrderDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.SalOrder{})
	if kw := strings.TrimSpace(f.BillNo); kw != "" {
		q = q.Where("bill_no ILIKE ?", "%"+kw+"%")
	}
	if f.CustomerID != nil && *f.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *f.CustomerID)
	}
	if st := strings.TrimSpace(f.DocStatus); st != "" {
		q = q.Where("doc_status = ?", st)
	}
	if es := strings.TrimSpace(f.ExecStatus); es != "" {
		q = q.Where("exec_status = ?", es)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalOrder
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]OrderDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toOrderDTO(ctx, &r, false)
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*OrderDTO, error) {
	var row model.SalOrder
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售订单不存在")
		}
		return nil, err
	}
	dto := s.toOrderDTO(ctx, &row, true)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

func (s *Service) CreateOrder(ctx context.Context, req SaveOrderReq) (*OrderDTO, error) {
	if err := validateOrderReq(req); err != nil {
		return nil, err
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.SalOrder, "SO")
		if err != nil {
			return err
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = time.Now().Truncate(24 * time.Hour)
		}
		channel := strings.TrimSpace(req.SourceChannel)
		if channel == "" {
			channel = docstate.ChannelManual
		}
		trackNo := strings.TrimSpace(req.PlanTrackNo)
		if trackNo == "" {
			trackNo = billNo
		}
		hdr := model.SalOrder{
			BillNo:        billNo,
			BillDate:      billDate,
			CustomerID:    req.CustomerID,
			OwnerID:       req.OwnerID,
			DeptID:        req.DeptID,
			WarehouseID:   req.WarehouseID,
			CurrencyCode:  cur,
			ExchangeRate:  rate,
			TaxIncluded:   req.TaxIncluded,
			PaymentTermID: req.PaymentTermID,
			ExpectedDate:  req.ExpectedDate,
			SourceQuoteID: req.SourceQuoteID,
			SourceOppID:   req.SourceOppID,
			PlanTrackNo:   trackNo,
			SourceChannel: channel,
			DocStatus:     docstate.Draft,
			ExecStatus:    docstate.ExecNone,
			Remark:        strings.TrimSpace(req.Remark),
		}
		if hdr.OwnerID == nil {
			hdr.OwnerID = currentUserID(txCtx)
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items, totals, belowFloor, err := s.buildOrderItems(txCtx, hdr.ID, req.CustomerID, req.WarehouseID, billDate, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		credit, _ := s.CheckCredit(txCtx, req.CustomerID, totals.AmountWithTaxLocal, &hdr.ID)
		estCost, estProfit, estMargin := s.estimateMarginQuick(txCtx, req.CustomerID, cur, rate, req.TaxIncluded, itemsToOrderPreviewLines(items))
		lowMargin := totals.AmountLocal.IsPositive() && estMargin.LessThan(s.getMinMarginRate(txCtx))
		creditExceeded := credit != nil && credit.Exceeded
		creditWarn := ""
		if credit != nil {
			creditWarn = credit.Message
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"credit_exceeded":       creditExceeded,
			"credit_warning":        creditWarn,
			"below_floor_price":     belowFloor,
			"low_margin":            lowMargin,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"est_revenue":           totals.AmountLocal,
			"est_cost":              estCost,
			"est_profit":            estProfit,
			"est_margin_rate":       estMargin,
		}).Error; err != nil {
			return err
		}
		if err := s.linkOrderSources(txCtx, hdr.ID, hdr.DocStatus, items); err != nil {
			return err
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, createdID)
}

func (s *Service) UpdateOrder(ctx context.Context, id uuid.UUID, req SaveOrderReq) (*OrderDTO, error) {
	if err := validateOrderReq(req); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOrder
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售订单不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的销售订单允许编辑")
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		if err := pgdb.DB(txCtx).Where("order_id = ?", id).Delete(&model.SalOrderItem{}).Error; err != nil {
			return err
		}
		items, totals, belowFloor, err := s.buildOrderItems(txCtx, id, req.CustomerID, req.WarehouseID, req.BillDate, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		credit, _ := s.CheckCredit(txCtx, req.CustomerID, totals.AmountWithTaxLocal, &id)
		estCost, estProfit, estMargin := s.estimateMarginQuick(txCtx, req.CustomerID, cur, rate, req.TaxIncluded, itemsToOrderPreviewLines(items))
		lowMargin := totals.AmountLocal.IsPositive() && estMargin.LessThan(s.getMinMarginRate(txCtx))
		creditExceeded := credit != nil && credit.Exceeded
		creditWarn := ""
		if credit != nil {
			creditWarn = credit.Message
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"bill_date":             req.BillDate,
			"customer_id":           req.CustomerID,
			"owner_id":              req.OwnerID,
			"dept_id":               req.DeptID,
			"warehouse_id":          req.WarehouseID,
			"currency_code":         cur,
			"exchange_rate":         rate,
			"tax_included":          req.TaxIncluded,
			"payment_term_id":       req.PaymentTermID,
			"expected_date":         req.ExpectedDate,
			"credit_exceeded":       creditExceeded,
			"credit_warning":        creditWarn,
			"below_floor_price":     belowFloor,
			"low_margin":            lowMargin,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"est_revenue":           totals.AmountLocal,
			"est_cost":              estCost,
			"est_profit":            estProfit,
			"est_margin_rate":       estMargin,
			"remark":                strings.TrimSpace(req.Remark),
			"version":               hdr.Version + 1,
		}).Error; err != nil {
			return err
		}
		return s.linkOrderSources(txCtx, id, hdr.DocStatus, items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) DeleteOrder(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOrder
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售订单不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("已审核销售订单不可删除，请先反审核")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.SalOrder, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("order_id = ?", id).Delete(&model.SalOrderItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

// AuditOrder 审核销售订单：强校验客户信用（block 拦截）、固化预估毛利快照、同事务按参数执行 inv.Reserve(hard) 锁库。
func (s *Service) AuditOrder(ctx context.Context, id uuid.UUID) (*OrderDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOrder
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("line_no ASC") }).
			First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售订单不存在")
			}
			return err
		}
		if hdr.DocStatus == docstate.Approved {
			return httpx.BadRequest("该销售订单已审核")
		}

		// 1. 客户信用强校验
		credit, err := s.CheckCredit(txCtx, hdr.CustomerID, hdr.BaseAmountWithTax, &hdr.ID)
		if err != nil {
			return err
		}
		if credit != nil && credit.Exceeded && credit.ControlMode == "block" {
			return httpx.BadRequest("信用控制拦截：" + credit.Message)
		}

		// 2. 固化预估毛利快照
		estCost, estProfit, estMargin := s.estimateMarginQuick(txCtx, hdr.CustomerID, hdr.CurrencyCode, hdr.ExchangeRate, hdr.TaxIncluded, itemsToOrderPreviewLines(hdr.Items))
		lowMargin := hdr.BaseAmount.IsPositive() && estMargin.LessThan(s.getMinMarginRate(txCtx))

		// 3. 审核锁库（默认开启，允许部分锁库）
		reserveOnApprove := true
		partialAllowed := true
		if s.bill != nil {
			reserveOnApprove = s.bill.GetBool(txCtx, "sal.order.reserve_on_approve", true)
			partialAllowed = s.bill.GetBool(txCtx, "sal.order.reserve_partial", true)
		}
		reserved := false
		if reserveOnApprove && s.inv != nil {
			rLines := make([]invapi.ReserveLine, 0, len(hdr.Items))
			for _, it := range hdr.Items {
				whID := uuid.Nil
				if it.WarehouseID != nil && *it.WarehouseID != uuid.Nil {
					whID = *it.WarehouseID
				} else if hdr.WarehouseID != nil && *hdr.WarehouseID != uuid.Nil {
					whID = *hdr.WarehouseID
				}
				if whID == uuid.Nil {
					continue
				}
				rLines = append(rLines, invapi.ReserveLine{
					BillLineID:  it.ID,
					WarehouseID: whID,
					LocationID:  invapi.ZeroUUID,
					ItemID:      it.ItemID,
					BatchID:     invapi.ZeroUUID,
					StockStatus: invapi.StockStatusNormal,
					PlanTrackNo: hdr.PlanTrackNo,
					Qty:         it.BaseQty,
					ReserveType: invapi.ReserveTypeHard,
				})
			}
			if len(rLines) > 0 {
				res, err := s.inv.Reserve(txCtx, invapi.ReserveCmd{
					BillType:       billtype.SalOrder,
					BillID:         hdr.ID,
					BillNo:         hdr.BillNo,
					PartialAllowed: partialAllowed,
					Lines:          rLines,
				})
				if err != nil {
					return err
				}
				if res != nil && len(res.ReservedIDs) > 0 {
					reserved = true
					shortMap := make(map[uuid.UUID]decimal.Decimal)
					for _, sh := range res.Shortages {
						shortMap[sh.BillLineID] = sh.ShortageQty
					}
					for _, it := range hdr.Items {
						rQty := it.BaseQty.Sub(shortMap[it.ID])
						if rQty.IsNegative() {
							rQty = decimal.Zero
						}
						if err := pgdb.DB(txCtx).Model(&model.SalOrderItem{}).Where("id = ?", it.ID).
							Update("reserved_qty", rQty).Error; err != nil {
							return err
						}
					}
				}
			}
		}

		now := time.Now()
		creditExceeded := credit != nil && credit.Exceeded
		creditWarn := ""
		if credit != nil {
			creditWarn = credit.Message
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"doc_status":      docstate.Approved,
			"approved_by":     currentUserID(txCtx),
			"approved_at":     &now,
			"credit_exceeded": creditExceeded,
			"credit_warning":  creditWarn,
			"low_margin":      lowMargin,
			"reserved":        reserved,
			"est_revenue":     hdr.BaseAmount,
			"est_cost":        estCost,
			"est_profit":      estProfit,
			"est_margin_rate": estMargin,
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.SalOrder, id, docstate.Approved); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// UnauditOrder 反审核销售订单：校验无下游出库单，释放全部库存预留。
func (s *Service) UnauditOrder(ctx context.Context, id uuid.UUID) (*OrderDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOrder
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售订单不存在")
			}
			return err
		}
		if hdr.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核销售订单允许反审核")
		}
		if s.bill != nil {
			if has, err := s.bill.HasActiveDownstream(txCtx, billtype.SalOrder, id); err != nil {
				return err
			} else if has {
				return httpx.BadRequest("该销售订单已存在下游出库单，不可反审核")
			}
		}
		if hdr.Reserved && s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.SalOrder, id, nil); err != nil {
				return err
			}
			if err := pgdb.DB(txCtx).Model(&model.SalOrderItem{}).Where("order_id = ?", id).
				Update("reserved_qty", decimal.Zero).Error; err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
			"reserved":    false,
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			return s.bill.Execute(txCtx, billtype.SalOrder, id, docstate.Draft)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// CloseOrder 关闭销售订单并释放剩余库存预留。
func (s *Service) CloseOrder(ctx context.Context, id uuid.UUID, reason string) (*OrderDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOrder
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售订单不存在")
			}
			return err
		}
		if hdr.Reserved && s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.SalOrder, id, nil); err != nil {
				return err
			}
		}
		now := time.Now()
		return pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"closed":       true,
			"closed_by":    currentUserID(txCtx),
			"closed_at":    &now,
			"close_reason": strings.TrimSpace(reason),
			"reserved":     false,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) ReopenOrder(ctx context.Context, id uuid.UUID) (*OrderDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		return pgdb.DB(txCtx).Model(&model.SalOrder{}).Where("id = ?", id).Updates(map[string]any{
			"closed":       false,
			"closed_by":    nil,
			"closed_at":    nil,
			"close_reason": "",
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// PushOrderToOutbound 销售订单下推生成销售出库单草稿（自动带出剩余未出库行）。
func (s *Service) PushOrderToOutbound(ctx context.Context, orderID uuid.UUID, warehouseID *uuid.UUID) (*OutboundDTO, error) {
	var so model.SalOrder
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&so, "id = ?", orderID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售订单不存在")
		}
		return nil, err
	}
	if so.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核销售订单允许下推出库")
	}
	if so.Closed {
		return nil, httpx.BadRequest("已关闭销售订单不可下推出库")
	}
	whID := uuid.Nil
	if warehouseID != nil && *warehouseID != uuid.Nil {
		whID = *warehouseID
	} else if so.WarehouseID != nil && *so.WarehouseID != uuid.Nil {
		whID = *so.WarehouseID
	}
	outItems := make([]OutboundItemReq, 0, len(so.Items))
	for _, it := range so.Items {
		if it.Closed {
			continue
		}
		rem := it.Qty.Sub(it.LinkedQty)
		if !rem.IsPositive() {
			continue
		}
		lineWh := whID
		if it.WarehouseID != nil && *it.WarehouseID != uuid.Nil {
			lineWh = *it.WarehouseID
		}
		if lineWh == uuid.Nil {
			return nil, httpx.BadRequest("请先指定发货仓库")
		}
		if whID == uuid.Nil {
			whID = lineWh
		}
		soID := so.ID
		soItemID := it.ID
		outItems = append(outItems, OutboundItemReq{
			SOID:         &soID,
			SOItemID:     &soItemID,
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          rem,
			WarehouseID:  lineWh,
			Price:        it.Price,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.PriceWithTax,
			Remark:       it.Remark,
		})
	}
	if len(outItems) == 0 {
		return nil, httpx.BadRequest("该销售订单无剩余待出库数量")
	}
	return s.CreateOutbound(ctx, SaveOutboundReq{
		BillDate:      time.Now().Truncate(24 * time.Hour),
		CustomerID:    so.CustomerID,
		WarehouseID:   whID,
		OrderID:       &so.ID,
		CurrencyCode:  so.CurrencyCode,
		ExchangeRate:  so.ExchangeRate,
		TaxIncluded:   so.TaxIncluded,
		SourceChannel: docstate.ChannelPush,
		Remark:        "由销售订单 " + so.BillNo + " 下推生成",
		Items:         outItems,
	})
}

func (s *Service) linkOrderSources(txCtx context.Context, orderID uuid.UUID, status string, items []model.SalOrderItem) error {
	if s.bill == nil {
		return nil
	}
	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.SrcType != "" && it.SrcID != nil && it.SrcLineID != nil {
			rule := "sq_to_so"
			if it.SrcType == billtype.SalOpportunity {
				rule = "opp_to_so"
			}
			links = append(links, billapi.LinkInput{
				SrcType:   it.SrcType,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				Qty:       it.Qty,
				RuleCode:  rule,
			})
		}
	}
	if len(links) == 0 {
		return nil
	}
	return s.bill.Link(txCtx, billtype.SalOrder, orderID, status, links)
}

func (s *Service) buildOrderItems(ctx context.Context, hdrID, customerID uuid.UUID, defaultWh *uuid.UUID, billDate time.Time, taxIncluded bool, rate decimal.Decimal, reqs []OrderItemReq) ([]model.SalOrderItem, oppTotals, bool, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
	}
	floorMap := s.loadFloorPricesBatch(ctx, &customerID, itemIDs, billDate)

	items := make([]model.SalOrderItem, 0, len(reqs))
	lineResults := make([]pricing.LineResult, 0, len(reqs))
	totalQty := decimal.Zero
	anyBelow := false

	for i, it := range reqs {
		baseQty, err := s.convertBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, oppTotals{}, false, err
		}
		lr := calcPricingLine(it.Qty, it.Price, it.PriceWithTax, it.TaxRate, it.DiscountRate, taxIncluded, rate)
		lineResults = append(lineResults, lr)
		totalQty = totalQty.Add(it.Qty)

		floorPrice := floorMap[it.ItemID]
		effPrice := lr.Price
		if it.DiscountRate.IsPositive() {
			effPrice = effPrice.Mul(hundred.Sub(it.DiscountRate)).Div(hundred)
		}
		below := floorPrice.IsPositive() && effPrice.LessThan(floorPrice)
		if below {
			anyBelow = true
		}
		wh := it.WarehouseID
		if wh == nil {
			wh = defaultWh
		}
		ps := strings.TrimSpace(it.PriceSource)
		if ps == "" {
			ps = salapi.PriceSourceManual
		}
		items = append(items, model.SalOrderItem{
			OrderID:           hdrID,
			LineNo:            i + 1,
			ItemID:            it.ItemID,
			UnitID:            it.UnitID,
			Qty:               it.Qty,
			BaseQty:           baseQty,
			Price:             lr.Price,
			TaxRate:           it.TaxRate,
			PriceWithTax:      lr.PriceWithTax,
			DiscountRate:      it.DiscountRate,
			Amount:            lr.Amount,
			TaxAmount:         lr.TaxAmount,
			AmountWithTax:     lr.AmountWithTax,
			BaseAmount:        lr.AmountLocal,
			BaseAmountWithTax: lr.AmountWithTaxLocal,
			PriceSource:       ps,
			FloorPrice:        floorPrice,
			BelowFloor:        below,
			ExpectedDate:      it.ExpectedDate,
			WarehouseID:       wh,
			SrcType:           it.SrcType,
			SrcID:             it.SrcID,
			SrcLineID:         it.SrcLineID,
			Remark:            strings.TrimSpace(it.Remark),
		})
	}
	return items, oppTotals{TotalQty: totalQty, DocResult: sumPricingLines(lineResults)}, anyBelow, nil
}

func itemsToOrderPreviewLines(items []model.SalOrderItem) []salapi.PreviewLineReq {
	out := make([]salapi.PreviewLineReq, 0, len(items))
	for _, it := range items {
		out = append(out, salapi.PreviewLineReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			Price:        it.Price,
			TaxRate:      it.TaxRate,
			PriceWithTax: it.PriceWithTax,
			DiscountRate: it.DiscountRate,
			WarehouseID:  it.WarehouseID,
		})
	}
	return out
}

func validateOrderReq(req SaveOrderReq) error {
	if req.CustomerID == uuid.Nil {
		return httpx.BadRequest("客户不能为空")
	}
	if len(req.Items) == 0 {
		return httpx.BadRequest("销售订单至少需要一条明细")
	}
	for i, it := range req.Items {
		if it.ItemID == uuid.Nil || !it.Qty.IsPositive() {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行物料与数量不能为空")
		}
	}
	return nil
}

// recalcOrderActuals 根据已审核出库与退货单重算销售订单实际出库销售额、结转成本与退货冲减。
func (s *Service) recalcOrderActuals(txCtx context.Context, orderID uuid.UUID) error {
	type sumRow struct {
		Rev    decimal.Decimal
		RevTax decimal.Decimal
		Cost   decimal.Decimal
	}
	var outSum sumRow
	if err := pgdb.DB(txCtx).Table("sal_outbound_item AS i").
		Select("COALESCE(SUM(i.base_amount), 0) AS rev, COALESCE(SUM(i.base_amount_with_tax), 0) AS rev_tax, COALESCE(SUM(i.cost_amount), 0) AS cost").
		Joins("JOIN sal_outbound AS h ON h.id = i.outbound_id AND h.deleted_at IS NULL").
		Where("i.so_id = ? AND h.doc_status = ?", orderID, docstate.Approved).
		Scan(&outSum).Error; err != nil {
		return err
	}
	var retSum sumRow
	if err := pgdb.DB(txCtx).Table("sal_return_item AS i").
		Select("COALESCE(SUM(i.base_amount), 0) AS rev, COALESCE(SUM(i.base_amount_with_tax), 0) AS rev_tax, COALESCE(SUM(i.cost_amount), 0) AS cost").
		Joins("JOIN sal_return AS h ON h.id = i.return_id AND h.deleted_at IS NULL").
		Where("i.so_id = ? AND h.doc_status = ?", orderID, docstate.Approved).
		Scan(&retSum).Error; err != nil {
		return err
	}
	return pgdb.DB(txCtx).Model(&model.SalOrder{}).Where("id = ?", orderID).Updates(map[string]any{
		"actual_out_revenue":             money.RoundAmount(outSum.Rev),
		"actual_out_revenue_with_tax":    money.RoundAmount(outSum.RevTax),
		"actual_out_cost":                money.RoundAmount(outSum.Cost),
		"actual_return_revenue":          money.RoundAmount(retSum.Rev),
		"actual_return_revenue_with_tax": money.RoundAmount(retSum.RevTax),
		"actual_return_cost":             money.RoundAmount(retSum.Cost),
	}).Error
}

func (s *Service) toOrderDTO(ctx context.Context, hdr *model.SalOrder, withItems bool) OrderDTO {
	netRev := money.RoundAmount(hdr.ActualOutRevenue.Sub(hdr.ActualReturnRevenue))
	netCost := money.RoundAmount(hdr.ActualOutCost.Sub(hdr.ActualReturnCost))
	netProfit := money.RoundAmount(netRev.Sub(netCost))
	profitVar := money.RoundAmount(netProfit.Sub(hdr.EstProfit))

	dto := OrderDTO{
		ID:                         hdr.ID,
		BillNo:                     hdr.BillNo,
		BillDate:                   hdr.BillDate,
		CustomerID:                 hdr.CustomerID,
		OwnerID:                    hdr.OwnerID,
		DeptID:                     hdr.DeptID,
		WarehouseID:                hdr.WarehouseID,
		CurrencyCode:               hdr.CurrencyCode,
		ExchangeRate:               hdr.ExchangeRate,
		TaxIncluded:                hdr.TaxIncluded,
		PaymentTermID:              hdr.PaymentTermID,
		ExpectedDate:               hdr.ExpectedDate,
		SourceQuoteID:              hdr.SourceQuoteID,
		SourceOppID:                hdr.SourceOppID,
		PlanTrackNo:                hdr.PlanTrackNo,
		CreditExceeded:             hdr.CreditExceeded,
		CreditWarning:              hdr.CreditWarning,
		BelowFloorPrice:            hdr.BelowFloorPrice,
		LowMargin:                  hdr.LowMargin,
		Reserved:                   hdr.Reserved,
		SourceChannel:              hdr.SourceChannel,
		DocStatus:                  hdr.DocStatus,
		ExecStatus:                 hdr.ExecStatus,
		Closed:                     hdr.Closed,
		TotalQty:                   hdr.TotalQty,
		TotalAmount:                decPtr(hdr.TotalAmount),
		TotalTaxAmount:             decPtr(hdr.TotalTaxAmount),
		TotalAmountWithTax:         decPtr(hdr.TotalAmountWithTax),
		BaseAmount:                 decPtr(hdr.BaseAmount),
		BaseAmountWithTax:          decPtr(hdr.BaseAmountWithTax),
		EstRevenue:                 decPtr(hdr.EstRevenue),
		EstCost:                    decPtr(hdr.EstCost),
		EstProfit:                  decPtr(hdr.EstProfit),
		EstMarginRate:              decPtr(hdr.EstMarginRate),
		ActualOutRevenue:           decPtr(hdr.ActualOutRevenue),
		ActualOutRevenueWithTax:    decPtr(hdr.ActualOutRevenueWithTax),
		ActualOutCost:              decPtr(hdr.ActualOutCost),
		ActualReturnRevenue:        decPtr(hdr.ActualReturnRevenue),
		ActualReturnRevenueWithTax: decPtr(hdr.ActualReturnRevenueWithTax),
		ActualReturnCost:           decPtr(hdr.ActualReturnCost),
		ActualNetRevenue:           decPtr(netRev),
		ActualNetCost:              decPtr(netCost),
		ActualNetProfit:            decPtr(netProfit),
		ProfitVariance:             decPtr(profitVar),
		Remark:                     hdr.Remark,
		Version:                    hdr.Version,
		ApprovedBy:                 hdr.ApprovedBy,
		ApprovedAt:                 hdr.ApprovedAt,
		CreatedAt:                  hdr.CreatedAt,
	}
	if s.mdm != nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, hdr.CustomerID); err == nil && c != nil {
			dto.CustomerCode = c.Code
			dto.CustomerName = c.Name
		}
		if hdr.WarehouseID != nil && *hdr.WarehouseID != uuid.Nil {
			if w, err := s.mdm.GetWarehouse(ctx, *hdr.WarehouseID); err == nil && w != nil {
				dto.WarehouseName = w.WhName
			}
		}
	}
	if withItems && len(hdr.Items) > 0 {
		ids := make([]uuid.UUID, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			ids = append(ids, it.ItemID)
		}
		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil {
			itemMap, _ = s.mdm.GetItems(ctx, ids)
		}
		dto.Items = make([]OrderItemDTO, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			line := OrderItemDTO{
				ID:                it.ID,
				OrderID:           it.OrderID,
				LineNo:            it.LineNo,
				ItemID:            it.ItemID,
				UnitID:            it.UnitID,
				Qty:               it.Qty,
				BaseQty:           it.BaseQty,
				PlannedQty:        it.PlannedQty,
				LinkedQty:         it.LinkedQty,
				ExecutedQty:       it.ExecutedQty,
				ReturnedQty:       it.ReturnedQty,
				ReservedQty:       it.ReservedQty,
				Price:             decPtr(it.Price),
				TaxRate:           it.TaxRate,
				PriceWithTax:      decPtr(it.PriceWithTax),
				DiscountRate:      it.DiscountRate,
				Amount:            decPtr(it.Amount),
				TaxAmount:         decPtr(it.TaxAmount),
				AmountWithTax:     decPtr(it.AmountWithTax),
				BaseAmount:        decPtr(it.BaseAmount),
				BaseAmountWithTax: decPtr(it.BaseAmountWithTax),
				PriceSource:       it.PriceSource,
				FloorPrice:        decPtr(it.FloorPrice),
				BelowFloor:        it.BelowFloor,
				ExpectedDate:      it.ExpectedDate,
				WarehouseID:       it.WarehouseID,
				SrcType:           it.SrcType,
				SrcID:             it.SrcID,
				SrcLineID:         it.SrcLineID,
				Closed:            it.Closed,
				Remark:            it.Remark,
			}
			if info, ok := itemMap[it.ItemID]; ok {
				line.ItemCode = info.ItemCode
				line.ItemName = info.ItemName
				line.Spec = info.Spec
				line.UnitName = info.BaseUnitName
			}
			dto.Items = append(dto.Items, line)
		}
	}
	return dto
}

// soSourceProvider 实现 billapi.SourceProvider（SO 被出库单反写）。
type soSourceProvider struct{}

func (p *soSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	var lines []model.SalOrderItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{SrcID: l.OrderID, LineID: l.ID, LineNo: l.LineNo, Qty: l.Qty, Closed: l.Closed}
	}
	return out, nil
}

func (p *soSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	hdrIDs := make(map[uuid.UUID]struct{})
	for _, wb := range items {
		if err := pgdb.DB(txCtx).Model(&model.SalOrderItem{}).Where("id = ?", wb.SrcLineID).Updates(map[string]any{
			"linked_qty":   wb.LinkedQty,
			"executed_qty": wb.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		hdrIDs[wb.SrcID] = struct{}{}
	}
	for hid := range hdrIDs {
		var lines []model.SalOrderItem
		if err := pgdb.DB(txCtx).Where("order_id = ?", hid).Find(&lines).Error; err != nil {
			return err
		}
		qtys := make([]decimal.Decimal, len(lines))
		execs := make([]decimal.Decimal, len(lines))
		for i, l := range lines {
			qtys[i] = l.Qty
			execs[i] = l.ExecutedQty
		}
		if err := pgdb.DB(txCtx).Model(&model.SalOrder{}).Where("id = ?", hid).
			Update("exec_status", computeExecStatus(qtys, execs)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *soSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var hdr model.SalOrder
	if err := pgdb.DB(ctx).First(&hdr, "id = ?", billID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &billapi.DocSummary{
		BillType:      billtype.SalOrder,
		BillID:        hdr.ID.String(),
		BillNo:        hdr.BillNo,
		DocStatus:     hdr.DocStatus,
		BillDate:      hdr.BillDate.Format("2006-01-02"),
		AmountWithTax: hdr.TotalAmountWithTax.StringFixed(2),
	}, nil
}

// soSupplyDemandProvider 实现 invapi.SupplyDemandProvider（向库存推演提供未出库销售订单的预计出库需求）。
type soSupplyDemandProvider struct{}

func (p *soSupplyDemandProvider) Name() string { return "sal.order" }

func (p *soSupplyDemandProvider) ListSupplyDemand(ctx context.Context, filter invapi.SupplyDemandFilter) ([]invapi.SupplyDemandItem, error) {
	type sdRow struct {
		BillID       uuid.UUID
		BillNo       string
		DocStatus    string
		PlanTrackNo  string
		OwnerID      *uuid.UUID
		LineID       uuid.UUID
		ItemID       uuid.UUID
		WarehouseID  *uuid.UUID
		HdrWhID      *uuid.UUID
		Qty          decimal.Decimal
		BaseQty      decimal.Decimal
		ExecutedQty  decimal.Decimal
		ReservedQty  decimal.Decimal
		ExpectedDate *time.Time
		BillDate     time.Time
	}
	statuses := []string{docstate.Approved}
	if filter.IncludeDraft {
		statuses = append(statuses, docstate.Draft, docstate.Pending)
	}
	q := pgdb.DB(ctx).Table("sal_order_item AS i").
		Select("h.id AS bill_id, h.bill_no, h.doc_status, h.plan_track_no, h.owner_id, i.id AS line_id, i.item_id, i.warehouse_id, h.warehouse_id AS hdr_wh_id, i.qty, i.base_qty, i.executed_qty, i.reserved_qty, COALESCE(i.expected_date, h.expected_date) AS expected_date, h.bill_date").
		Joins("JOIN sal_order AS h ON h.id = i.order_id AND h.deleted_at IS NULL").
		Where("h.closed = FALSE AND i.closed = FALSE AND h.doc_status IN ? AND i.executed_qty < i.qty", statuses)
	if len(filter.ItemIDs) > 0 {
		q = q.Where("i.item_id IN ?", filter.ItemIDs)
	}
	var rows []sdRow
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	whSet := make(map[uuid.UUID]struct{}, len(filter.WarehouseIDs))
	for _, id := range filter.WarehouseIDs {
		whSet[id] = struct{}{}
	}
	out := make([]invapi.SupplyDemandItem, 0, len(rows))
	for _, r := range rows {
		whID := invapi.ZeroUUID
		if r.WarehouseID != nil && *r.WarehouseID != uuid.Nil {
			whID = *r.WarehouseID
		} else if r.HdrWhID != nil && *r.HdrWhID != uuid.Nil {
			whID = *r.HdrWhID
		}
		if len(whSet) > 0 {
			if _, ok := whSet[whID]; !ok {
				continue
			}
		}
		expDate := r.BillDate
		if r.ExpectedDate != nil {
			expDate = *r.ExpectedDate
		}
		if filter.FromDate != nil && expDate.Before(*filter.FromDate) {
			continue
		}
		if filter.ToDate != nil && expDate.After(*filter.ToDate) {
			continue
		}
		remQty := r.Qty.Sub(r.ExecutedQty)
		if !remQty.IsPositive() {
			continue
		}
		ratio := decimal.NewFromInt(1)
		if r.Qty.IsPositive() {
			ratio = r.BaseQty.Div(r.Qty)
		}
		remBase := remQty.Mul(ratio)
		unreserved := remBase.Sub(r.ReservedQty)
		if unreserved.IsNegative() {
			unreserved = decimal.Zero
		}
		stage := invapi.SupplyDemandStageOpenOrder
		if r.DocStatus == docstate.Draft {
			stage = invapi.SupplyDemandStageDraft
		} else if r.DocStatus == docstate.Pending {
			stage = invapi.SupplyDemandStagePendingAudit
		}
		out = append(out, invapi.SupplyDemandItem{
			Direction:     invapi.DirectionOut,
			Stage:         stage,
			BillType:      billtype.SalOrder,
			BillID:        r.BillID,
			BillNo:        r.BillNo,
			BillLineID:    r.LineID,
			WarehouseID:   whID,
			ItemID:        r.ItemID,
			ExpectedDate:  expDate,
			Qty:           remBase,
			UnreservedQty: unreserved,
			OwnerID:       r.OwnerID,
			PlanTrackNo:   r.PlanTrackNo,
		})
	}
	return out, nil
}
