package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/scm/pur/api"
	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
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
// 采购订单（pur_order）+ bill.SourceProvider + inv.SupplyDemandProvider
// ============================================================================

type OrderQuery struct {
	BillNo           string
	SupplierID       *uuid.UUID
	RequesterID      *uuid.UUID
	RequesterDeptID  *uuid.UUID
	RequesterKeyword string
	BuyerID          *uuid.UUID
	DocStatus        string
	ExecStatus       string
	Closed           *bool
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
}

type OrderItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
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
	BillDate        time.Time       `json:"billDate"`
	SupplierID      uuid.UUID       `json:"supplierId" binding:"required"`
	BuyerID         *uuid.UUID      `json:"buyerId"`
	DeptID          *uuid.UUID      `json:"deptId"`
	RequesterID     *uuid.UUID      `json:"requesterId"`
	RequesterDeptID *uuid.UUID      `json:"requesterDeptId"`
	WarehouseID     *uuid.UUID      `json:"warehouseId"`
	CurrencyCode    string          `json:"currencyCode"`
	ExchangeRate    decimal.Decimal `json:"exchangeRate"`
	TaxIncluded     *bool           `json:"taxIncluded"`
	ExpectedDate    *time.Time      `json:"expectedDate"`
	SourcePrID      *uuid.UUID      `json:"sourcePrId"`
	SourceChannel   string          `json:"sourceChannel"`
	ExtraFee        decimal.Decimal `json:"extraFee"`
	Remark          string          `json:"remark"`
	Items           []OrderItemReq  `json:"items" binding:"required,min=1"`
}

type OrderItemView struct {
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
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ExecutedQty       decimal.Decimal  `json:"executedQty"`
	ReturnedQty       decimal.Decimal  `json:"returnedQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiscountRate      decimal.Decimal  `json:"discountRate"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PriceSource       string           `json:"priceSource"`
	ExpectedDate      *time.Time       `json:"expectedDate,omitempty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	SrcType           string           `json:"srcType,omitempty"`
	SrcID             *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID       `json:"srcLineId,omitempty"`
	Closed            bool             `json:"closed"`
	// ChangeStatus 变更状态：none 原始 / add 新增 / modify 变更 / cancel 取消（取最新已审核变更单）。
	ChangeStatus string     `json:"changeStatus"`
	ChangeBillNo string     `json:"changeBillNo,omitempty"`
	ChangeSeq    int        `json:"changeSeq,omitempty"`
	ChangeAt     *time.Time `json:"changeAt,omitempty"`
	ChangeCount  int        `json:"changeCount"`
	Remark       string     `json:"remark"`
}

type OrderView struct {
	ID                uuid.UUID       `json:"id"`
	BillNo            string          `json:"billNo"`
	BillDate          time.Time       `json:"billDate"`
	SupplierID        uuid.UUID       `json:"supplierId"`
	SupplierCode      string          `json:"supplierCode,omitempty"`
	SupplierName      string          `json:"supplierName,omitempty"`
	BuyerID           *uuid.UUID      `json:"buyerId,omitempty"`
	BuyerName         string          `json:"buyerName,omitempty"`
	DeptID            *uuid.UUID      `json:"deptId,omitempty"`
	RequesterID       *uuid.UUID      `json:"requesterId,omitempty"`
	RequesterName     string          `json:"requesterName,omitempty"`
	RequesterDeptID   *uuid.UUID      `json:"requesterDeptId,omitempty"`
	RequesterDeptName string          `json:"requesterDeptName,omitempty"`
	WarehouseID       *uuid.UUID      `json:"warehouseId,omitempty"`
	WarehouseName     string          `json:"warehouseName,omitempty"`
	WarehouseNames    []string        `json:"warehouseNames,omitempty"`
	CurrencyCode      string          `json:"currencyCode"`
	ExchangeRate      decimal.Decimal `json:"exchangeRate"`
	TaxIncluded       bool            `json:"taxIncluded"`
	ExpectedDate      *time.Time      `json:"expectedDate,omitempty"`
	SourcePrID        *uuid.UUID      `json:"sourcePrId,omitempty"`
	SourcePrBillNo    string          `json:"sourcePrBillNo,omitempty"`
	SourceChannel     string          `json:"sourceChannel"`
	DocStatus         string          `json:"docStatus"`
	ExecStatus        string          `json:"execStatus"`
	Closed            bool            `json:"closed"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status                     string           `json:"status"`
	StatusLabel                string           `json:"statusLabel"`
	StatusTag                  string           `json:"statusTag"`
	CloseReason                string           `json:"closeReason,omitempty"`
	TotalQty                   decimal.Decimal  `json:"totalQty"`
	TotalAmount                *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount             *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax         *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount                 *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax          *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ExtraFee                   *decimal.Decimal `json:"extraFee,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax           *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmount        *decimal.Decimal `json:"actualReceiptAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmountWithTax *decimal.Decimal `json:"actualReceiptAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmount         *decimal.Decimal `json:"actualReturnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmountWithTax  *decimal.Decimal `json:"actualReturnAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualNetSpendWithTax      *decimal.Decimal `json:"actualNetSpendWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark                     string           `json:"remark"`
	Version                    int              `json:"version"`
	// Changed 该订单是否被已审核的变更单反写过（列表标记）。
	Changed          bool            `json:"changed"`
	LastChangeBillNo string          `json:"lastChangeBillNo,omitempty"`
	LastChangeType   string          `json:"lastChangeType,omitempty"`
	RemainQty        decimal.Decimal `json:"remainQty"`
	RemainStockQty   decimal.Decimal `json:"remainStockQty"`
	ApprovedAt       *time.Time      `json:"approvedAt,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

type OrderDetailResp struct {
	OrderView
	auditmeta.Names
	Items []OrderItemView `json:"items"`
}

type CloseOrderReq struct {
	Reason string `json:"reason"`
}

type PushPRToOrderLineReq struct {
	PrLineID     uuid.UUID       `json:"prLineId" binding:"required"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
}

type PushPRToOrderReq struct {
	SupplierID      uuid.UUID              `json:"supplierId" binding:"required"`
	WarehouseID     *uuid.UUID             `json:"warehouseId"`
	BuyerID         *uuid.UUID             `json:"buyerId"`
	DeptID          *uuid.UUID             `json:"deptId"`
	RequesterID     *uuid.UUID             `json:"requesterId"`
	RequesterDeptID *uuid.UUID             `json:"requesterDeptId"`
	CurrencyCode    string                 `json:"currencyCode"`
	ExchangeRate    decimal.Decimal        `json:"exchangeRate"`
	TaxIncluded     *bool                  `json:"taxIncluded"`
	ExpectedDate    *time.Time             `json:"expectedDate"`
	Remark          string                 `json:"remark"`
	Lines           []PushPRToOrderLineReq `json:"lines"`
}

func (s *Service) resolveExchangeRate(ctx context.Context, currencyCode string, inputRate decimal.Decimal) (string, decimal.Decimal) {
	code := strings.ToUpper(strings.TrimSpace(currencyCode))
	if code == "" {
		code = "CNY"
	}
	if inputRate.GreaterThan(decimal.Zero) {
		return code, inputRate
	}
	if s.mdm != nil && code != "CNY" {
		if cur, err := s.mdm.GetCurrency(ctx, code); err == nil && cur != nil && cur.ExchangeRate.GreaterThan(decimal.Zero) {
			return code, cur.ExchangeRate
		}
	}
	return code, money.One
}

func (s *Service) resolveBaseQty(ctx context.Context, itemID, unitID uuid.UUID, qty decimal.Decimal, info mdmapi.ItemInfo) decimal.Decimal {
	if qty.IsZero() {
		return decimal.Zero
	}
	if s.mdm == nil || unitID == uuid.Nil || (info.BaseUnitID != uuid.Nil && unitID == info.BaseUnitID) {
		return qty
	}
	converted, err := s.mdm.ConvertUom(ctx, itemID, unitID, qty)
	if err != nil || converted.LessThanOrEqual(decimal.Zero) {
		return qty
	}
	return converted
}

func (s *Service) toOrderView(r model.PurOrder, supMap map[uuid.UUID]mdmapi.PartnerInfo, whMap map[uuid.UUID]mdmapi.WarehouseInfo) OrderView {
	netSpend := money.RoundAmount(r.ActualReceiptAmountWithTx.Sub(r.ActualReturnAmountWithTx))
	v := OrderView{
		ID:                         r.ID,
		BillNo:                     r.BillNo,
		BillDate:                   r.BillDate,
		SupplierID:                 r.SupplierID,
		BuyerID:                    r.BuyerID,
		DeptID:                     r.DeptID,
		RequesterID:                r.RequesterID,
		RequesterDeptID:            r.RequesterDeptID,
		WarehouseID:                r.WarehouseID,
		CurrencyCode:               r.CurrencyCode,
		ExchangeRate:               r.ExchangeRate,
		TaxIncluded:                r.TaxIncluded,
		ExpectedDate:               r.ExpectedDate,
		SourcePrID:                 r.SourcePrID,
		SourceChannel:              r.SourceChannel,
		DocStatus:                  r.DocStatus,
		ExecStatus:                 r.ExecStatus,
		Closed:                     r.Closed,
		CloseReason:                r.CloseReason,
		TotalQty:                   r.TotalQty,
		TotalAmount:                decPtr(r.TotalAmount),
		TotalTaxAmount:             decPtr(r.TotalTaxAmount),
		TotalAmountWithTax:         decPtr(r.TotalAmountWithTax),
		BaseAmount:                 decPtr(r.BaseAmount),
		BaseAmountWithTax:          decPtr(r.BaseAmountWithTax),
		ExtraFee:                   decPtr(r.ExtraFee),
		EstAmountWithTax:           decPtr(money.RoundAmount(r.BaseAmountWithTax.Add(r.ExtraFee))),
		ActualReceiptAmount:        decPtr(r.ActualReceiptAmount),
		ActualReceiptAmountWithTax: decPtr(r.ActualReceiptAmountWithTx),
		ActualReturnAmount:         decPtr(r.ActualReturnAmount),
		ActualReturnAmountWithTax:  decPtr(r.ActualReturnAmountWithTx),
		ActualNetSpendWithTax:      decPtr(netSpend),
		Remark:                     r.Remark,
		Version:                    r.Version,
		ApprovedAt:                 r.ApprovedAt,
		CreatedAt:                  r.CreatedAt,
		UpdatedAt:                  r.UpdatedAt,
	}
	statusProj := docstate.Project(billtype.PurOrder, docstate.Facts{
		DocStatus:  r.DocStatus,
		ExecStatus: r.ExecStatus,
		Closed:     r.Closed,
	})
	v.Status = string(statusProj.Status)
	v.StatusLabel = statusProj.Label
	v.StatusTag = statusProj.Tag
	if sup, ok := supMap[r.SupplierID]; ok {
		v.SupplierCode = sup.Code
		v.SupplierName = sup.Name
	}
	if r.WarehouseID != nil && *r.WarehouseID != uuid.Nil {
		if wh, ok := whMap[*r.WarehouseID]; ok {
			v.WarehouseName = wh.WhName
		}
	}
	return v
}

func (s *Service) ListOrders(ctx context.Context, q OrderQuery) ([]OrderView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := applyDataScope(ctx, pgdb.DB(ctx).Model(&model.PurOrder{}), "dept_id", "buyer_id")
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.RequesterID != nil && *q.RequesterID != uuid.Nil {
		db = db.Where("requester_id = ?", *q.RequesterID)
	}
	if q.RequesterDeptID != nil && *q.RequesterDeptID != uuid.Nil {
		deptIDs, err := auditmeta.DeptAndDescendantIDs(ctx, *q.RequesterDeptID)
		if err != nil {
			return nil, 0, err
		}
		db = db.Where("requester_dept_id IN ?", deptIDs)
	}
	if kw := strings.TrimSpace(q.RequesterKeyword); kw != "" {
		userIDs, err := auditmeta.SearchUserIDsByKeyword(ctx, kw)
		if err != nil {
			return nil, 0, err
		}
		if len(userIDs) == 0 {
			return []OrderView{}, 0, nil
		}
		db = db.Where("requester_id IN ?", userIDs)
	}
	if q.BuyerID != nil && *q.BuyerID != uuid.Nil {
		db = db.Where("buyer_id = ?", *q.BuyerID)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.ExecStatus != "" {
		db = db.Where("exec_status = ?", q.ExecStatus)
	}
	if q.Closed != nil {
		db = db.Where("closed = ?", *q.Closed)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurOrder, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurOrder
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	orderIDs := make([]uuid.UUID, 0, len(rows))
	userIDs := make([]uuid.UUID, 0, len(rows)*2)
	deptIDs := make([]uuid.UUID, 0, len(rows))
	prIDs := make([]uuid.UUID, 0)
	supplierIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		orderIDs = append(orderIDs, r.ID)
		supplierIDs = append(supplierIDs, r.SupplierID)
		if r.WarehouseID != nil && *r.WarehouseID != uuid.Nil {
			whIDs = append(whIDs, *r.WarehouseID)
		}
		if r.RequesterID != nil {
			userIDs = append(userIDs, *r.RequesterID)
		}
		if r.BuyerID != nil {
			userIDs = append(userIDs, *r.BuyerID)
		}
		if r.RequesterDeptID != nil {
			deptIDs = append(deptIDs, *r.RequesterDeptID)
		}
		if r.SourcePrID != nil && *r.SourcePrID != uuid.Nil {
			prIDs = append(prIDs, *r.SourcePrID)
		}
	}
	docWhMap, err := loadDocWarehouseIDs(ctx, &model.PurOrderItem{}, "order_id", orderIDs)
	if err != nil {
		return nil, 0, err
	}
	for _, ids := range docWhMap {
		whIDs = append(whIDs, ids...)
	}
	userMap, deptMap := auditmeta.ResolveUserDeptMaps(ctx, userIDs, deptIDs)
	prBillMap := loadPrBillNoMap(ctx, prIDs)
	supMap := s.prefetchSuppliers(ctx, supplierIDs)
	whMap := s.prefetchWarehouses(ctx, whIDs)
	flags, err := loadOrderChangeFlags(ctx, orderIDs)
	if err != nil {
		return nil, 0, err
	}
	remainMap, err := loadPurRemainQty(ctx, &model.PurOrderItem{}, "order_id", orderIDs, true)
	if err != nil {
		return nil, 0, err
	}
	remainStockMap := s.loadOrderRemainStockQty(ctx, orderIDs)
	out := make([]OrderView, 0, len(rows))
	for _, r := range rows {
		v := s.toOrderView(r, supMap, whMap)
		if names := collectWarehouseNames(docWhMap[r.ID], whMap); len(names) > 0 {
			v.WarehouseNames = names
			if v.WarehouseName == "" {
				v.WarehouseName = names[0]
			}
		}
		if r.BuyerID != nil {
			if u, ok := userMap[*r.BuyerID]; ok {
				v.BuyerName = u.DisplayName()
			}
		}
		if r.RequesterID != nil {
			if u, ok := userMap[*r.RequesterID]; ok {
				v.RequesterName = u.DisplayName()
				if v.RequesterDeptID == nil && u.DeptID != nil {
					v.RequesterDeptID = u.DeptID
					v.RequesterDeptName = u.DeptName
				}
			}
		}
		if v.RequesterDeptID != nil && v.RequesterDeptName == "" {
			v.RequesterDeptName = deptMap[*v.RequesterDeptID]
		}
		if r.SourcePrID != nil {
			v.SourcePrBillNo = prBillMap[*r.SourcePrID]
		}
		v.RemainQty = remainMap[r.ID]
		v.RemainStockQty = remainStockMap[r.ID]
		if r.Closed {
			v.RemainQty = decimal.Zero
			v.RemainStockQty = decimal.Zero
		}
		if f, ok := flags[r.ID]; ok {
			v.Changed = true
			v.LastChangeBillNo = f.BillNo
			v.LastChangeType = f.Status
		}
		out = append(out, v)
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

type purRemainRow struct {
	DocID     uuid.UUID       `gorm:"column:doc_id"`
	RemainQty decimal.Decimal `gorm:"column:remain_qty"`
}

// loadOrderRemainStockQty 批量计算采购订单中「需入库物料（mdm_item.need_stock=true）」的剩余可下推数量。
func (s *Service) loadOrderRemainStockQty(ctx context.Context, orderIDs []uuid.UUID) map[uuid.UUID]decimal.Decimal {
	out := make(map[uuid.UUID]decimal.Decimal, len(orderIDs))
	if len(orderIDs) == 0 {
		return out
	}
	var lines []model.PurOrderItem
	if err := pgdb.DB(ctx).
		Select("order_id, item_id, qty, linked_qty").
		Where("order_id IN ? AND closed = false AND qty > linked_qty", orderIDs).
		Find(&lines).Error; err != nil || len(lines) == 0 {
		return out
	}
	itemIDs := make([]uuid.UUID, 0, len(lines))
	seen := make(map[uuid.UUID]struct{}, len(lines))
	for _, l := range lines {
		if _, ok := seen[l.ItemID]; !ok {
			seen[l.ItemID] = struct{}{}
			itemIDs = append(itemIDs, l.ItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	for _, l := range lines {
		needStock := true
		if info, ok := itemMap[l.ItemID]; ok {
			needStock = info.NeedStock
		}
		if needStock {
			out[l.OrderID] = out[l.OrderID].Add(l.Qty.Sub(l.LinkedQty))
		}
	}
	return out
}

// loadPurRemainQty 批量聚合采购单据行的剩余可下推数量。
func loadPurRemainQty(ctx context.Context, lineModel any, fkCol string, docIDs []uuid.UUID, hasClosed bool) (map[uuid.UUID]decimal.Decimal, error) {
	out := make(map[uuid.UUID]decimal.Decimal, len(docIDs))
	if len(docIDs) == 0 {
		return out, nil
	}
	expr := "CASE WHEN qty > linked_qty THEN qty - linked_qty ELSE 0 END"
	if hasClosed {
		expr = "CASE WHEN closed = false AND qty > linked_qty THEN qty - linked_qty ELSE 0 END"
	}
	var rows []purRemainRow
	if err := pgdb.DB(ctx).Model(lineModel).
		Select(fkCol+" AS doc_id, COALESCE(SUM("+expr+"), 0) AS remain_qty").
		Where(fkCol+" IN ?", docIDs).
		Group(fkCol).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.DocID] = r.RemainQty
	}
	return out, nil
}

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	db := pgdb.DB(ctx)
	head, err := visibleOrder(ctx, db, id)
	if err != nil {
		return nil, err
	}
	var items []model.PurOrderItem
	if err := db.Where("order_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	lineIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
		lineIDs = append(lineIDs, it.ID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	changeMap, err := loadOrderLineChanges(ctx, lineIDs)
	if err != nil {
		return nil, err
	}

	var whIDs []uuid.UUID
	if head.WarehouseID != nil && *head.WarehouseID != uuid.Nil {
		whIDs = append(whIDs, *head.WarehouseID)
	}
	lineWhIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		if it.WarehouseID != nil && *it.WarehouseID != uuid.Nil {
			whIDs = append(whIDs, *it.WarehouseID)
			lineWhIDs = append(lineWhIDs, *it.WarehouseID)
		}
	}
	whMap := s.prefetchWarehouses(ctx, whIDs)
	resp := &OrderDetailResp{
		OrderView: s.toOrderView(*head, s.prefetchSuppliers(ctx, []uuid.UUID{head.SupplierID}), whMap),
		Names:     auditmeta.ResolveNames(ctx, head.DeptID, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		Items:     make([]OrderItemView, 0, len(items)),
	}
	if names := collectWarehouseNames(lineWhIDs, whMap); len(names) > 0 {
		resp.WarehouseNames = names
	}
	var uIDs, dIDs []uuid.UUID
	if head.BuyerID != nil {
		uIDs = append(uIDs, *head.BuyerID)
	}
	if head.RequesterID != nil {
		uIDs = append(uIDs, *head.RequesterID)
	}
	if head.RequesterDeptID != nil {
		dIDs = append(dIDs, *head.RequesterDeptID)
	}
	uMap, dMap := auditmeta.ResolveUserDeptMaps(ctx, uIDs, dIDs)
	if head.BuyerID != nil {
		if u, ok := uMap[*head.BuyerID]; ok {
			resp.BuyerName = u.DisplayName()
		}
	}
	if head.RequesterID != nil {
		if u, ok := uMap[*head.RequesterID]; ok {
			resp.RequesterName = u.DisplayName()
			if resp.RequesterDeptID == nil && u.DeptID != nil {
				resp.RequesterDeptID = u.DeptID
				resp.RequesterDeptName = u.DeptName
			}
		}
	}
	if resp.RequesterDeptID != nil && resp.RequesterDeptName == "" {
		resp.RequesterDeptName = dMap[*resp.RequesterDeptID]
	}
	if head.SourcePrID != nil && *head.SourcePrID != uuid.Nil {
		prMap := loadPrBillNoMap(ctx, []uuid.UUID{*head.SourcePrID})
		resp.SourcePrBillNo = prMap[*head.SourcePrID]
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		if !head.Closed && !it.Closed && it.Qty.GreaterThan(it.LinkedQty) {
			rem := it.Qty.Sub(it.LinkedQty)
			resp.RemainQty = resp.RemainQty.Add(rem)
			if s.mdm == nil || info.NeedStock {
				resp.RemainStockQty = resp.RemainStockQty.Add(rem)
			}
		}
		summary := summarizeLineChanges(changeMap[it.ID])
		resp.Items = append(resp.Items, OrderItemView{
			ID:                it.ID,
			OrderID:           it.OrderID,
			LineNo:            it.LineNo,
			ItemID:            it.ItemID,
			ItemCode:          info.ItemCode,
			ItemName:          info.ItemName,
			Spec:              info.Spec,
			UnitID:            it.UnitID,
			UnitName:          info.BaseUnitName,
			Qty:               it.Qty,
			BaseQty:           it.BaseQty,
			LinkedQty:         it.LinkedQty,
			ExecutedQty:       it.ExecutedQty,
			ReturnedQty:       it.ReturnedQty,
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
			ExpectedDate:      it.ExpectedDate,
			WarehouseID:       it.WarehouseID,
			WarehouseName: func() string {
				if it.WarehouseID != nil {
					return whMap[*it.WarehouseID].WhName
				}
				return ""
			}(),
			SrcType:           it.SrcType,
			SrcID:             it.SrcID,
			SrcLineID:         it.SrcLineID,
			Closed:            it.Closed,
			ChangeStatus:      summary.Status,
			ChangeBillNo:      summary.BillNo,
			ChangeSeq:         summary.Seq,
			ChangeAt:          summary.ChangeAt,
			ChangeCount:       summary.Count,
			Remark:            it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildOrderItems(
	ctx context.Context,
	orderID uuid.UUID,
	supplierID uuid.UUID,
	billDate time.Time,
	taxIncluded bool,
	exchangeRate decimal.Decimal,
	defaultWhID *uuid.UUID,
	defaultExpected *time.Time,
	reqs []OrderItemReq,
) ([]model.PurOrderItem, decimal.Decimal, pricing.DocResult, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		var err error
		itemMap, err = s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, err
		}
	}

	out := make([]model.PurOrderItem, 0, len(reqs))
	calcs := make([]pricing.LineResult, 0, len(reqs))
	totalQty := decimal.Zero

	for idx, r := range reqs {
		if r.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest("采购数量必须大于 0")
		}
		info := itemMap[r.ItemID]
		unitID := r.UnitID
		if unitID == uuid.Nil {
			unitID = info.BaseUnitID
		}
		if unitID == uuid.Nil {
			unitID = pgdb.NewID()
		}
		baseQty := s.resolveBaseQty(ctx, r.ItemID, unitID, r.Qty, info)

		taxRate := r.TaxRate
		if taxRate.IsZero() && info.DefaultTaxRateID != nil {
			taxRate = s.resolveTaxRate(ctx, info.DefaultTaxRateID, defaultTaxRatePct)
		}
		price := r.Price
		priceWithTax := r.PriceWithTax
		priceSource := strings.TrimSpace(r.PriceSource)
		if price.IsZero() && priceWithTax.IsZero() {
			if best, err := s.LookupBestPrice(ctx, supplierID, r.ItemID, r.Qty, billDate); err == nil && best != nil {
				price = best.Price
				priceWithTax = best.PriceWithTax
				if taxRate.IsZero() {
					taxRate = best.TaxRate
				}
				if priceSource == "" {
					priceSource = best.PriceSource
				}
			}
		}
		if priceSource == "" {
			priceSource = purapi.PriceSourceManual
		}

		li := pricing.LineInput{
			Qty:          r.Qty,
			Price:        price,
			PriceWithTax: priceWithTax,
			TaxRate:      taxRate,
			DiscountRate: r.DiscountRate,
		}
		calc, err := pricing.CalcLine(li, taxIncluded, exchangeRate)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest(err.Error())
		}
		calcs = append(calcs, calc)
		totalQty = totalQty.Add(r.Qty)

		whID := resolveOrderLineWarehouse(r.WarehouseID, info.DefaultWhID, defaultWhID)
		expDate := r.ExpectedDate
		if expDate == nil {
			expDate = defaultExpected
		}

		out = append(out, model.PurOrderItem{
			ID:                pgdb.NewID(),
			OrderID:           orderID,
			LineNo:            idx + 1,
			ItemID:            r.ItemID,
			UnitID:            unitID,
			Qty:               r.Qty,
			BaseQty:           baseQty,
			Price:             calc.Price,
			TaxRate:           calc.TaxRate,
			PriceWithTax:      calc.PriceWithTax,
			DiscountRate:      r.DiscountRate,
			Amount:            calc.Amount,
			TaxAmount:         calc.TaxAmount,
			AmountWithTax:     calc.AmountWithTax,
			BaseAmount:        calc.AmountLocal,
			BaseAmountWithTax: calc.AmountWithTaxLocal,
			PriceSource:       priceSource,
			ExpectedDate:      expDate,
			WarehouseID:       whID,
			SrcType:           r.SrcType,
			SrcID:             r.SrcID,
			SrcLineID:         r.SrcLineID,
			Remark:            r.Remark,
		})
	}

	return out, totalQty, sumPricingLines(calcs), nil
}

// validateOrderSourceConsistency 校验采购订单与上游源单（采购申请 / 供应商报价）的物料与计量单位一致性（严格模式）。
func (s *Service) validateOrderSourceConsistency(txCtx context.Context, sourcePrID *uuid.UUID, items []model.PurOrderItem) error {
	hasSource := sourcePrID != nil && *sourcePrID != uuid.Nil
	if !hasSource {
		for _, it := range items {
			if (it.SrcID != nil && *it.SrcID != uuid.Nil) || (it.SrcLineID != nil && *it.SrcLineID != uuid.Nil) {
				hasSource = true
				break
			}
		}
	}
	if !hasSource {
		return nil
	}

	prLineIDs := make([]uuid.UUID, 0)
	quoteLineIDs := make([]uuid.UUID, 0)
	for _, it := range items {
		if it.SrcLineID == nil || *it.SrcLineID == uuid.Nil || it.SrcID == nil || *it.SrcID == uuid.Nil || strings.TrimSpace(it.SrcType) == "" {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少上游源单关联，关联源单的采购订单禁止追加无源明细行", it.LineNo))
		}
		switch it.SrcType {
		case billtype.PurRequisition:
			prLineIDs = append(prLineIDs, *it.SrcLineID)
		case billtype.PurQuote:
			quoteLineIDs = append(quoteLineIDs, *it.SrcLineID)
		}
	}

	db := pgdb.DB(txCtx)
	prMap := make(map[uuid.UUID]model.PurRequisitionItem, len(prLineIDs))
	if len(prLineIDs) > 0 {
		var rows []model.PurRequisitionItem
		if err := db.Where("id IN ?", prLineIDs).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			prMap[r.ID] = r
		}
	}
	quoteMap := make(map[uuid.UUID]model.PurQuoteItem, len(quoteLineIDs))
	if len(quoteLineIDs) > 0 {
		var rows []model.PurQuoteItem
		if err := db.Where("id IN ?", quoteLineIDs).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			quoteMap[r.ID] = r
		}
	}

	for _, it := range items {
		switch it.SrcType {
		case billtype.PurRequisition:
			pr, ok := prMap[*it.SrcLineID]
			if !ok {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购申请行不存在", it.LineNo))
			}
			if *it.SrcID != pr.RequisitionID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购申请单与明细行不匹配", it.LineNo))
			}
			if it.ItemID != pr.ItemID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游采购申请第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, pr.LineNo))
			}
			if it.UnitID != pr.UnitID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游采购申请第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, pr.LineNo))
			}
		case billtype.PurQuote:
			qi, ok := quoteMap[*it.SrcLineID]
			if !ok {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的供应商报价行不存在", it.LineNo))
			}
			if *it.SrcID != qi.QuoteID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的供应商报价单与明细行不匹配", it.LineNo))
			}
			if it.ItemID != qi.ItemID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游供应商报价第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, qi.LineNo))
			}
			if it.UnitID != qi.UnitID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游供应商报价第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, qi.LineNo))
			}
		}
	}
	return nil
}

func (s *Service) CreateOrder(ctx context.Context, req SaveOrderReq) (*OrderDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	} else if s.bill != nil {
		taxIncluded = s.bill.GetBool(ctx, "bill.price.tax_included", true)
	}
	currencyCode, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)
	ch := strings.TrimSpace(req.SourceChannel)
	if ch == "" {
		ch = docstate.ChannelManual
	}
	billNo, err := s.nextCode(ctx, billtype.PurOrder, "PO")
	if err != nil {
		return nil, err
	}

	buyerID := req.BuyerID
	if buyerID == nil {
		buyerID = currentUserID(ctx)
	}
	deptID := req.DeptID
	if deptID == nil && buyerID != nil {
		deptID = auditmeta.UserDeptID(ctx, *buyerID)
	}
	requesterDeptID := req.RequesterDeptID
	if requesterDeptID == nil && req.RequesterID != nil {
		requesterDeptID = auditmeta.UserDeptID(ctx, *req.RequesterID)
	}

	head := model.PurOrder{
		BillNo:          billNo,
		BillDate:        billDate.Truncate(24 * time.Hour),
		SupplierID:      req.SupplierID,
		BuyerID:         buyerID,
		DeptID:          deptID,
		RequesterID:     req.RequesterID,
		RequesterDeptID: requesterDeptID,
		WarehouseID:     req.WarehouseID,
		CurrencyCode:    currencyCode,
		ExchangeRate:    exchangeRate,
		TaxIncluded:     taxIncluded,
		ExpectedDate:    req.ExpectedDate,
		SourcePrID:      req.SourcePrID,
		SourceChannel:   ch,
		DocStatus:       docstate.Draft,
		ExecStatus:      docstate.ExecNone,
		ExtraFee:        money.RoundAmount(req.ExtraFee),
		Remark:          req.Remark,
		Version:         1,
	}
	head.ID = pgdb.NewID()

	items, totalQty, totals, err := s.buildOrderItems(ctx, head.ID, head.SupplierID, head.BillDate, taxIncluded, exchangeRate, head.WarehouseID, head.ExpectedDate, req.Items)
	if err != nil {
		return nil, err
	}
	head.TotalQty = totalQty
	head.TotalAmount = totals.Amount
	head.TotalTaxAmount = totals.TaxAmount
	head.TotalAmountWithTax = totals.AmountWithTax
	head.BaseAmount = totals.AmountLocal
	head.BaseAmountWithTax = totals.AmountWithTaxLocal

	// 构建上游单据关联（支持采购申请计入型关联与供应商报价仅追溯关联）
	links := buildOrderBillLinks(items, false)

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := s.validateOrderSourceConsistency(txCtx, head.SourcePrID, items); err != nil {
			return err
		}
		db := pgdb.DB(txCtx)
		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if len(links) > 0 && s.bill != nil {
			if err := s.bill.Link(txCtx, billtype.PurOrder, head.ID, head.DocStatus, links); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return s.GetOrder(ctx, head.ID)
}

func (s *Service) UpdateOrder(ctx context.Context, id uuid.UUID, req SaveOrderReq) (*OrderDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	head, err := visibleOrder(ctx, pgdb.DB(ctx), id)
	if err != nil {
		return nil, err
	}
	if !docstate.CanEdit(head.DocStatus) {
		return nil, httpx.BadRequestKey("pur.error.doc_not_editable")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = head.BillDate
	}
	taxIncluded := head.TaxIncluded
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currencyCode, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)

	items, totalQty, totals, err := s.buildOrderItems(ctx, head.ID, req.SupplierID, billDate, taxIncluded, exchangeRate, req.WarehouseID, req.ExpectedDate, req.Items)
	if err != nil {
		return nil, err
	}

	links := buildOrderBillLinks(items, false)

	buyerID := req.BuyerID
	if buyerID == nil {
		buyerID = head.BuyerID
	}
	deptID := req.DeptID
	if deptID == nil {
		deptID = head.DeptID
	}
	requesterDeptID := req.RequesterDeptID
	if requesterDeptID == nil && req.RequesterID != nil {
		requesterDeptID = auditmeta.UserDeptID(ctx, *req.RequesterID)
	}
	extraFee := money.RoundAmount(req.ExtraFee)
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var oldItems []model.PurOrderItem
		if err := db.Where("order_id = ?", id).Order("line_no ASC").Find(&oldItems).Error; err != nil {
			return err
		}
		oldSnaps := make([]mergedLineSnapshot, 0, len(oldItems))
		for _, oi := range oldItems {
			oldSnaps = append(oldSnaps, mergedLineSnapshot{ID: oi.ID, LineNo: oi.LineNo, ItemID: oi.ItemID, UnitID: oi.UnitID, Qty: oi.Qty})
		}
		newSnaps := make([]mergedLineSnapshot, 0, len(items))
		for _, ni := range items {
			newSnaps = append(newSnaps, mergedLineSnapshot{
				ID: ni.ID, LineNo: ni.LineNo, ItemID: ni.ItemID, UnitID: ni.UnitID, Qty: ni.Qty,
				HasLink: ni.SrcLineID != nil && *ni.SrcLineID != uuid.Nil,
			})
		}
		mergedLinks, mergedLineSet, err := s.preserveMergedLineLinks(txCtx, billtype.PurOrder, id, oldSnaps, newSnaps)
		if err != nil {
			return err
		}
		checkItems := make([]model.PurOrderItem, 0, len(items))
		for _, it := range items {
			if !mergedLineSet[it.ID] {
				checkItems = append(checkItems, it)
			}
		}
		allLinks := append(append([]billapi.LinkInput(nil), links...), mergedLinks...)

		if len(checkItems) > 0 {
			if err := s.validateOrderSourceConsistency(txCtx, head.SourcePrID, checkItems); err != nil {
				return err
			}
		}
		if err := db.Model(&model.PurOrder{}).Where("id = ?", id).Updates(map[string]any{
			"bill_date":             billDate.Truncate(24 * time.Hour),
			"supplier_id":           req.SupplierID,
			"buyer_id":              buyerID,
			"dept_id":               deptID,
			"requester_id":          req.RequesterID,
			"requester_dept_id":     requesterDeptID,
			"warehouse_id":          req.WarehouseID,
			"currency_code":         currencyCode,
			"exchange_rate":         exchangeRate,
			"tax_included":          taxIncluded,
			"expected_date":         req.ExpectedDate,
			"extra_fee":             extraFee,
			"total_qty":             totalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"remark":                req.Remark,
			"version":               gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("order_id = ?", id).Delete(&model.PurOrderItem{}).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if len(allLinks) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurOrder, id, head.DocStatus, allLinks); err != nil {
					return err
				}
			} else {
				if err := s.bill.UnlinkTarget(txCtx, billtype.PurOrder, id); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) DeleteOrder(ctx context.Context, id uuid.UUID) error {
	head, err := visibleOrder(ctx, pgdb.DB(ctx), id)
	if err != nil {
		return err
	}
	if !docstate.CanDelete(head.DocStatus) {
		return httpx.BadRequestKey("pur.error.doc_not_editable")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurOrder, id); err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Delete(&model.PurOrder{}, "id = ?", id).Error
	})
}

// SubmitOrder 提交采购订单审批：命中启用审批流则进入 pending，否则同事务直审（docs/12 §5）。
func (s *Service) SubmitOrder(ctx context.Context, id uuid.UUID, comment string) (*OrderDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := visibleOrder(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.PurOrder,
		BillID:   id,
		Comment:  comment,
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// UnauditOrder 反审核采购订单（守卫：已审核 + 无未作废下游 + 无入库单关联）。
func (s *Service) UnauditOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := visibleOrder(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.PurOrder,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// onOrderApprove 采购订单审核生效的同事务业务效果（由 bill 引擎在状态置 approved 后调用）。
// 反写上游 executed_qty 已由 bill.Execute 完成，此处无需额外落库。
func (s *Service) onOrderApprove(_ context.Context, _ uuid.UUID) error {
	return nil
}

// beforeOrderUnaudit 反审核前的业务守卫：兜底检查是否已有未删除的收料单或入库单直接关联。
func (s *Service) beforeOrderUnaudit(ctx context.Context, id uuid.UUID) error {
	db := pgdb.DB(ctx)
	var recCount int64
	if err := db.Table("pur_receive_item AS i").
		Joins("JOIN pur_receive AS h ON h.id = i.receive_id").
		Where("h.deleted_at IS NULL AND i.po_id = ?", id).
		Count(&recCount).Error; err != nil {
		return err
	}
	if recCount > 0 {
		return httpx.BadRequestKey("pur.error.has_downstream")
	}
	var grnCount int64
	if err := db.Table("pur_receipt_item AS i").
		Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
		Where("h.deleted_at IS NULL AND i.po_id = ?", id).
		Count(&grnCount).Error; err != nil {
		return err
	}
	if grnCount > 0 {
		return httpx.BadRequestKey("pur.error.has_downstream")
	}
	var chgCount int64
	if err := pgdb.DB(ctx).Model(&model.PurOrderChange{}).
		Where("order_id = ? AND doc_status <> ?", id, docstate.Voided).
		Count(&chgCount).Error; err != nil {
		return err
	}
	if chgCount > 0 {
		return httpx.BadRequest("该采购订单存在关联的订单变更单，禁止反审核")
	}
	return nil
}

// orderOpenRemainQtyFromItems 汇总未关闭行的剩余可收货数量（行级 closed 表达变更取消等业务终止）。
func orderOpenRemainQtyFromItems(items []model.PurOrderItem) decimal.Decimal {
	remain := decimal.Zero
	for _, it := range items {
		if !it.Closed && it.Qty.GreaterThan(it.LinkedQty) {
			remain = remain.Add(it.Qty.Sub(it.LinkedQty))
		}
	}
	return remain
}

// orderOpenRemainQty 计算采购订单尚未关闭行且未转单的剩余数量（不受表头 closed 影响，供关闭/重新打开校验）。
func (s *Service) orderOpenRemainQty(txCtx context.Context, orderID uuid.UUID) (decimal.Decimal, error) {
	var items []model.PurOrderItem
	if err := pgdb.DB(txCtx).Where("order_id = ? AND closed = false", orderID).Find(&items).Error; err != nil {
		return decimal.Zero, err
	}
	return orderOpenRemainQtyFromItems(items), nil
}

// loadOpenOrderDownstreamNos 查询采购订单关联的未完成下游单据（草稿/审批中/驳回）单号。
func (s *Service) loadOpenOrderDownstreamNos(txCtx context.Context, orderID uuid.UUID) ([]string, []string, error) {
	db := pgdb.DB(txCtx)
	openStatuses := []string{docstate.Draft, docstate.Pending, docstate.Rejected}
	receiptNos := make([]string, 0)
	if err := db.Model(&model.PurReceive{}).
		Where("deleted_at IS NULL AND doc_status IN ? AND (order_id = ? OR id IN (SELECT receive_id FROM pur_receive_item WHERE po_id = ?))",
			openStatuses, orderID, orderID).
		Order("bill_no ASC").Pluck("bill_no", &receiptNos).Error; err != nil {
		return nil, nil, err
	}
	var directGrnNos []string
	if err := db.Model(&model.PurReceipt{}).
		Where("deleted_at IS NULL AND doc_status IN ? AND (order_id = ? OR id IN (SELECT receipt_id FROM pur_receipt_item WHERE po_id = ?))",
			openStatuses, orderID, orderID).
		Order("bill_no ASC").Pluck("bill_no", &directGrnNos).Error; err != nil {
		return nil, nil, err
	}
	receiptNos = append(receiptNos, directGrnNos...)
	returnNos := make([]string, 0)
	if err := db.Model(&model.PurReturn{}).
		Where("deleted_at IS NULL AND doc_status IN ? AND (order_id = ? OR id IN (SELECT return_id FROM pur_return_item WHERE po_id = ?))",
			openStatuses, orderID, orderID).
		Order("bill_no ASC").Pluck("bill_no", &returnNos).Error; err != nil {
		return nil, nil, err
	}
	return receiptNos, returnNos, nil
}

// CloseOrder 关闭采购订单剩余未收货数量。仅关闭表头，不覆盖行级变更取消状态，已收货历史不受影响。
func (s *Service) CloseOrder(ctx context.Context, id uuid.UUID, reason string) (*OrderDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleOrder(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的采购订单允许关闭")
		}
		if head.Closed {
			return httpx.BadRequest("采购订单已关闭")
		}
		remain, err := s.orderOpenRemainQty(txCtx, head.ID)
		if err != nil {
			return err
		}
		if !remain.IsPositive() {
			return httpx.BadRequest("采购订单已无剩余可执行数量，无需关闭")
		}
		receiptNos, returnNos, err := s.loadOpenOrderDownstreamNos(txCtx, head.ID)
		if err != nil {
			return err
		}
		if len(receiptNos) > 0 || len(returnNos) > 0 {
			parts := make([]string, 0, 2)
			if len(receiptNos) > 0 {
				parts = append(parts, "采购入库单（"+strings.Join(receiptNos, "、")+"）")
			}
			if len(returnNos) > 0 {
				parts = append(parts, "采购退料单（"+strings.Join(returnNos, "、")+"）")
			}
			return httpx.BadRequest("该采购订单存在未完成的" + strings.Join(parts, "、") + "，请先处理后再关闭")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"closed":       true,
			"closed_by":    uid,
			"closed_at":    &now,
			"close_reason": strings.TrimSpace(reason),
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			comment := strings.TrimSpace(reason)
			if comment == "" {
				comment = "手工关闭采购订单剩余未收货数量"
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurOrder,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionClose,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       comment,
			}); err != nil {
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

// ReopenOrder 重新打开已手工关闭的采购订单；仅仍有剩余未收货数量时允许，保留行级变更取消状态。
func (s *Service) ReopenOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleOrder(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的采购订单允许重新打开")
		}
		if !head.Closed {
			return httpx.BadRequest("采购订单未关闭，无需重新打开")
		}
		remain, err := s.orderOpenRemainQty(txCtx, head.ID)
		if err != nil {
			return err
		}
		if !remain.IsPositive() {
			return httpx.BadRequest("采购订单已无剩余可执行数量，不可重新打开")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"closed":       false,
			"closed_by":    nil,
			"closed_at":    nil,
			"close_reason": "",
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurOrder,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionReopen,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       "重新打开采购订单",
			}); err != nil {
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

// PushRequisitionToOrder 快捷路径：由已审核采购申请单直接下推采购订单（docs/23 §1）。
func (s *Service) PushRequisitionToOrder(ctx context.Context, prID uuid.UUID, req PushPRToOrderReq) (*OrderDetailResp, error) {
	db := pgdb.DB(ctx)
	pr, err := visibleRequisition(ctx, db, prID)
	if err != nil {
		return nil, err
	}
	if pr.DocStatus != docstate.Approved || pr.Closed {
		return nil, httpx.BadRequest("仅已审核且未关闭的采购申请单允许下推采购订单")
	}
	var prItems []model.PurRequisitionItem
	if err := db.Where("requisition_id = ?", prID).Order("line_no ASC").Find(&prItems).Error; err != nil {
		return nil, err
	}
	prItemMap := make(map[uuid.UUID]model.PurRequisitionItem, len(prItems))
	for _, pi := range prItems {
		prItemMap[pi.ID] = pi
	}

	orderItems := make([]OrderItemReq, 0)
	if len(req.Lines) > 0 {
		for _, l := range req.Lines {
			pi, ok := prItemMap[l.PrLineID]
			if !ok {
				return nil, httpx.BadRequest("采购申请明细行不存在")
			}
			if pi.Closed {
				return nil, httpx.BadRequest("采购申请明细行已关闭，不可下推采购订单")
			}
			qty := l.Qty
			if qty.LessThanOrEqual(decimal.Zero) {
				qty = pi.Qty.Sub(pi.LinkedQty)
			}
			if qty.LessThanOrEqual(decimal.Zero) {
				continue
			}
			price := l.Price
			priceWithTax := l.PriceWithTax
			taxRate := l.TaxRate
			if price.IsZero() && priceWithTax.IsZero() {
				price = pi.EstPrice
				priceWithTax = pi.EstPriceWithTax
			}
			if taxRate.IsZero() {
				taxRate = pi.TaxRate
			}
			lineID := pi.ID
			orderItems = append(orderItems, OrderItemReq{
				ItemID:       pi.ItemID,
				UnitID:       pi.UnitID,
				Qty:          qty,
				Price:        price,
				TaxRate:      taxRate,
				PriceWithTax: priceWithTax,
				ExpectedDate: pi.RequiredDate,
				WarehouseID:  req.WarehouseID,
				SrcType:      billtype.PurRequisition,
				SrcID:        &pr.ID,
				SrcLineID:    &lineID,
				Remark:       pi.Remark,
			})
		}
	} else {
		for _, pi := range prItems {
			rem := pi.Qty.Sub(pi.LinkedQty)
			if pi.Closed || rem.LessThanOrEqual(decimal.Zero) {
				continue
			}
			lineID := pi.ID
			orderItems = append(orderItems, OrderItemReq{
				ItemID:       pi.ItemID,
				UnitID:       pi.UnitID,
				Qty:          rem,
				Price:        pi.EstPrice,
				TaxRate:      pi.TaxRate,
				PriceWithTax: pi.EstPriceWithTax,
				ExpectedDate: pi.RequiredDate,
				WarehouseID:  req.WarehouseID,
				SrcType:      billtype.PurRequisition,
				SrcID:        &pr.ID,
				SrcLineID:    &lineID,
				Remark:       pi.Remark,
			})
		}
	}

	if len(orderItems) == 0 {
		return nil, httpx.BadRequest("没有可下推的剩余采购申请明细")
	}

	requesterID := req.RequesterID
	if requesterID == nil {
		requesterID = pr.ApplicantID
	}
	if requesterID == nil {
		requesterID = pr.CreatedBy
	}
	requesterDeptID := req.RequesterDeptID
	if requesterDeptID == nil {
		requesterDeptID = pr.DeptID
	}
	if requesterDeptID == nil && requesterID != nil {
		requesterDeptID = auditmeta.UserDeptID(ctx, *requesterID)
	}
	buyerID := req.BuyerID
	if buyerID == nil {
		buyerID = currentUserID(ctx)
	}
	deptID := req.DeptID
	if deptID == nil && buyerID != nil {
		deptID = auditmeta.UserDeptID(ctx, *buyerID)
	}

	remark := req.Remark
	if remark == "" {
		remark = fmt.Sprintf("由采购申请 %s 下推生成", pr.BillNo)
	}
	return s.CreateOrder(ctx, SaveOrderReq{
		BillDate:        time.Now(),
		SupplierID:      req.SupplierID,
		BuyerID:         buyerID,
		DeptID:          deptID,
		RequesterID:     requesterID,
		RequesterDeptID: requesterDeptID,
		WarehouseID:     req.WarehouseID,
		CurrencyCode:    req.CurrencyCode,
		ExchangeRate:    req.ExchangeRate,
		TaxIncluded:     req.TaxIncluded,
		ExpectedDate:    req.ExpectedDate,
		SourcePrID:      &pr.ID,
		SourceChannel:   docstate.ChannelPush,
		Remark:          remark,
		Items:           orderItems,
	})
}

func loadPrBillNoMap(ctx context.Context, prIDs []uuid.UUID) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string)
	if len(prIDs) == 0 {
		return out
	}
	var rows []struct {
		ID     uuid.UUID `gorm:"column:id"`
		BillNo string    `gorm:"column:bill_no"`
	}
	if err := pgdb.DB(ctx).Model(&model.PurRequisition{}).
		Select("id, bill_no").
		Where("id IN ?", prIDs).
		Scan(&rows).Error; err == nil {
		for _, r := range rows {
			out[r.ID] = r.BillNo
		}
	}
	return out
}

// recalcOrderActuals 重算采购订单的实际入库金额、实际退料金额及行退料量（由 GRN/PRT 审核/反审核调用）。
func (s *Service) recalcOrderActuals(txCtx context.Context, poIDs []uuid.UUID) error {
	if len(poIDs) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(poIDs))
	unique := make([]uuid.UUID, 0, len(poIDs))
	for _, id := range poIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			unique = append(unique, id)
		}
	}
	db := pgdb.DB(txCtx)
	for _, poID := range unique {
		// 合并已审核收料单 + 未经收料单直推的已审核入库单（避免双算）
		var recAgg struct {
			BaseAmt    decimal.Decimal
			BaseAmtTax decimal.Decimal
		}
		if err := db.Table("pur_receive_item AS i").
			Select("COALESCE(SUM(i.base_amount), 0) AS base_amt, COALESCE(SUM(i.base_amount_with_tax), 0) AS base_amt_tax").
			Joins("JOIN pur_receive AS h ON h.id = i.receive_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.po_id = ?", docstate.Approved, poID).
			Scan(&recAgg).Error; err != nil {
			return err
		}

		var grnAgg struct {
			BaseAmt    decimal.Decimal
			BaseAmtTax decimal.Decimal
		}
		if err := db.Table("pur_receipt_item AS i").
			Select("COALESCE(SUM(i.base_amount), 0) AS base_amt, COALESCE(SUM(i.base_amount_with_tax), 0) AS base_amt_tax").
			Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.receive_item_id IS NULL AND i.po_id = ?", docstate.Approved, poID).
			Scan(&grnAgg).Error; err != nil {
			return err
		}
		actualBaseAmt := recAgg.BaseAmt.Add(grnAgg.BaseAmt)
		actualBaseAmtTax := recAgg.BaseAmtTax.Add(grnAgg.BaseAmtTax)

		var prtAgg struct {
			BaseAmt    decimal.Decimal
			BaseAmtTax decimal.Decimal
		}
		if err := db.Table("pur_return_item AS i").
			Select("COALESCE(SUM(i.base_amount), 0) AS base_amt, COALESCE(SUM(i.base_amount_with_tax), 0) AS base_amt_tax").
			Joins("JOIN pur_return AS h ON h.id = i.return_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.po_id = ?", docstate.Approved, poID).
			Scan(&prtAgg).Error; err != nil {
			return err
		}

		if err := db.Model(&model.PurOrder{}).Where("id = ?", poID).Updates(map[string]any{
			"actual_receipt_amount":          money.RoundAmount(actualBaseAmt),
			"actual_receipt_amount_with_tax": money.RoundAmount(actualBaseAmtTax),
			"actual_return_amount":           money.RoundAmount(prtAgg.BaseAmt),
			"actual_return_amount_with_tax":  money.RoundAmount(prtAgg.BaseAmtTax),
		}).Error; err != nil {
			return err
		}

		// 重算订单行 returned_qty
		var poLines []model.PurOrderItem
		if err := db.Where("order_id = ?", poID).Find(&poLines).Error; err != nil {
			return err
		}
		for _, pl := range poLines {
			var retQty decimal.Decimal
			if err := db.Table("pur_return_item AS i").
				Select("COALESCE(SUM(i.qty), 0)").
				Joins("JOIN pur_return AS h ON h.id = i.return_id").
				Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.po_item_id = ?", docstate.Approved, pl.ID).
				Scan(&retQty).Error; err != nil {
				return err
			}
			if err := db.Model(&model.PurOrderItem{}).Where("id = ?", pl.ID).Update("returned_qty", retQty).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ============================================================================
// bill.SourceProvider 实现：pur_order
// ============================================================================

type poSourceProvider struct{}

func (p *poSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	if len(lineIDs) == 0 {
		return map[uuid.UUID]billapi.SourceLineInfo{}, nil
	}
	var lines []model.PurOrderItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{
			SrcID:  l.OrderID,
			LineID: l.ID,
			LineNo: l.LineNo,
			ItemID: l.ItemID,
			UnitID: l.UnitID,
			Qty:    l.Qty,
			Closed: l.Closed,
		}
	}
	return out, nil
}

func (p *poSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	db := pgdb.DB(txCtx)
	orderIDs := make(map[uuid.UUID]struct{})
	for _, it := range items {
		if err := db.Model(&model.PurOrderItem{}).Where("id = ?", it.SrcLineID).Updates(map[string]any{
			"linked_qty":   it.LinkedQty,
			"executed_qty": it.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		orderIDs[it.SrcID] = struct{}{}
	}
	for oid := range orderIDs {
		var lines []model.PurOrderItem
		if err := db.Where("order_id = ?", oid).Find(&lines).Error; err != nil {
			return err
		}
		status := calcOrderExecStatus(lines)
		if err := db.Model(&model.PurOrder{}).Where("id = ?", oid).Update("exec_status", status).Error; err != nil {
			return err
		}
	}
	return nil
}

// calcOrderExecStatus 根据订单有效行（未关闭）的收货进度推导主表 exec_status。
// 被变更单取消关闭的行不计入未完成校验；若所有行均被取消关闭且无实际执行，保持 none。
func calcOrderExecStatus(lines []model.PurOrderItem) string {
	activeLines := 0
	allDone := true
	anyExec := false
	for _, l := range lines {
		if l.ExecutedQty.GreaterThan(decimal.Zero) {
			anyExec = true
		}
		if l.Closed {
			continue
		}
		activeLines++
		if l.ExecutedQty.LessThan(l.Qty) {
			allDone = false
		}
	}
	if activeLines > 0 && allDone {
		return docstate.ExecDone
	}
	if anyExec {
		return docstate.ExecPartial
	}
	return docstate.ExecNone
}

func (p *poSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var head model.PurOrder
	err := pgdb.DB(ctx).Where("id = ?", billID).First(&head).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	extra := map[string]string{}
	if head.CurrencyCode != "" {
		extra["币种"] = head.CurrencyCode
	}
	if head.ExpectedDate != nil {
		extra["预计交期"] = head.ExpectedDate.Format("2006-01-02")
	}
	proj := docstate.Project(billtype.PurOrder, docstate.Facts{
		DocStatus:  head.DocStatus,
		ExecStatus: head.ExecStatus,
		Closed:     head.Closed,
	})
	return &billapi.DocSummary{
		BillType:      billtype.PurOrder,
		BillID:        head.ID.String(),
		BillNo:        head.BillNo,
		DocStatus:     head.DocStatus,
		ExecStatus:    head.ExecStatus,
		Closed:        head.Closed,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      head.BillDate.Format("2006-01-02"),
		AmountWithTax: head.BaseAmountWithTax.StringFixed(2),
		TotalQty:      head.TotalQty.String(),
		Remark:        head.Remark,
		Extra:         extra,
	}, nil
}

// buildOrderBillLinks 按采购订单明细来源构建上游 bill_link：
// - 采购申请来源行默认计入上游关联量；当 keepClosedTraceOnly=true（订单变更生效）时，已关闭行降级为仅追溯。
// - 供应商报价来源行始终按仅追溯（TraceOnly=true）写入，保证 采购申请 -> 询价单 -> 报价单 -> 采购订单 全链路不断开。
func buildOrderBillLinks(items []model.PurOrderItem, keepClosedTraceOnly bool) []billapi.LinkInput {
	links := make([]billapi.LinkInput, 0, len(items))
	for _, it := range items {
		if it.SrcID == nil || *it.SrcID == uuid.Nil || it.SrcLineID == nil || *it.SrcLineID == uuid.Nil {
			continue
		}
		if !it.Qty.IsPositive() {
			continue
		}
		switch it.SrcType {
		case billtype.PurRequisition:
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurRequisition,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_req_to_po",
				TraceOnly: keepClosedTraceOnly && it.Closed,
			})
		case billtype.PurQuote:
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurQuote,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "pur_quote_to_po",
				TraceOnly: true,
			})
		}
	}
	return links
}
