package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	invapi "base-admin/modules/scm/inv/api"
	salapi "base-admin/modules/scm/sal/api"
	"base-admin/modules/scm/sal/model"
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
// 销售订单（sal_order）：信用控制、底价/毛利红线、审核锁库、预估 vs 实际毛利、下推出库
// ============================================================================

type OrderFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	OwnerID    *uuid.UUID
	DeptID     *uuid.UUID
	DocStatus  string
	ExecStatus string
	Closed     *bool
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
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
	// ChangeStatus 变更状态：none 原始 / add 新增 / modify 变更 / cancel 取消（取最新已审核变更单）。
	ChangeStatus string     `json:"changeStatus"`
	ChangeBillNo string     `json:"changeBillNo,omitempty"`
	ChangeSeq    int        `json:"changeSeq,omitempty"`
	ChangeAt     *time.Time `json:"changeAt,omitempty"`
	ChangeCount  int        `json:"changeCount"`
	Remark       string     `json:"remark"`
}

// OrderListItemDTO 销售订单列表轻量行模型：仅返回列表表格展示与行操作必需字段，详情字段由 GetOrder 按需加载。
type OrderListItemDTO struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	CustomerID         uuid.UUID        `json:"customerId"`
	CustomerName       string           `json:"customerName,omitempty"`
	DeptID             *uuid.UUID       `json:"deptId,omitempty"`
	DeptName           string           `json:"deptName,omitempty"`
	WarehouseID        *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstProfit          *decimal.Decimal `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate      *decimal.Decimal `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	ActualNetProfit    *decimal.Decimal `json:"actualNetProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	BelowFloorPrice    bool             `json:"belowFloorPrice"`
	LowMargin          bool             `json:"lowMargin"`
	DocStatus          string           `json:"docStatus"`
	ExecStatus         string           `json:"execStatus"`
	Closed             bool             `json:"closed"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	Changed            bool             `json:"changed"`
	LastChangeBillNo   string           `json:"lastChangeBillNo,omitempty"`
	LastChangeType     string           `json:"lastChangeType,omitempty"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type OrderDTO struct {
	ID              uuid.UUID       `json:"id"`
	BillNo          string          `json:"billNo"`
	BillDate        time.Time       `json:"billDate"`
	CustomerID      uuid.UUID       `json:"customerId"`
	CustomerCode    string          `json:"customerCode,omitempty"`
	CustomerName    string          `json:"customerName,omitempty"`
	OwnerID         *uuid.UUID      `json:"ownerId,omitempty"`
	OwnerName       string          `json:"ownerName,omitempty"`
	OwnerDeptName   string          `json:"ownerDeptName,omitempty"`
	DeptID          *uuid.UUID      `json:"deptId,omitempty"`
	WarehouseID     *uuid.UUID      `json:"warehouseId,omitempty"`
	WarehouseName   string          `json:"warehouseName,omitempty"`
	CurrencyCode    string          `json:"currencyCode"`
	ExchangeRate    decimal.Decimal `json:"exchangeRate"`
	TaxIncluded     bool            `json:"taxIncluded"`
	PaymentTermID   *uuid.UUID      `json:"paymentTermId,omitempty"`
	PaymentTermCode string          `json:"paymentTermCode,omitempty"`
	PaymentTermName string          `json:"paymentTermName,omitempty"`
	ExpectedDate    *time.Time      `json:"expectedDate,omitempty"`
	SourceQuoteID   *uuid.UUID      `json:"sourceQuoteId,omitempty"`
	SourceQuoteNo   string          `json:"sourceQuoteNo,omitempty"`
	PlanTrackNo     string          `json:"planTrackNo"`
	BelowFloorPrice bool            `json:"belowFloorPrice"`
	LowMargin       bool            `json:"lowMargin"`
	Reserved        bool            `json:"reserved"`
	SourceChannel   string          `json:"sourceChannel"`
	DocStatus       string          `json:"docStatus"`
	ExecStatus      string          `json:"execStatus"`
	Closed          bool            `json:"closed"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status                     string           `json:"status"`
	StatusLabel                string           `json:"statusLabel"`
	StatusTag                  string           `json:"statusTag"`
	CloseReason                string           `json:"closeReason,omitempty"`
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
	// Changed 该订单是否被已审核的变更单反写过（列表标记）。
	Changed          bool            `json:"changed"`
	LastChangeBillNo string          `json:"lastChangeBillNo,omitempty"`
	LastChangeType   string          `json:"lastChangeType,omitempty"`
	RemainQty        decimal.Decimal `json:"remainQty"`
	WfInstanceID     *uuid.UUID      `json:"wfInstanceId,omitempty"`
	ApprovedBy       *uuid.UUID      `json:"approvedBy,omitempty"`
	ApprovedAt       *time.Time      `json:"approvedAt,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
	auditmeta.Names
	Items []OrderItemDTO `json:"items,omitempty"`
}

// OrderStockLookupResp 销售订单录单时的单行实时可用量（只读，来自 inv 库存核心）。
type OrderStockLookupResp struct {
	ItemID       uuid.UUID       `json:"itemId"`
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	OnHandQty    decimal.Decimal `json:"onHandQty"`
	ReservedQty  decimal.Decimal `json:"reservedQty"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	InTransitQty decimal.Decimal `json:"inTransitQty"`
}

// OrderStockQueryItem 批量库存查询入参项。
type OrderStockQueryItem struct {
	ItemID      uuid.UUID `json:"itemId"`
	WarehouseID uuid.UUID `json:"warehouseId"`
}

// BatchLookupOrderStockReq 销售订单批量可用量查询请求。
type BatchLookupOrderStockReq struct {
	Items []OrderStockQueryItem `json:"items"`
}

// LookupOrderStock 录单辅助：查询指定物料在指定仓库的实时可用量（遵循 L4 仓库权限）。
func (s *Service) LookupOrderStock(ctx context.Context, itemID, warehouseID uuid.UUID) (*OrderStockLookupResp, error) {
	if itemID == uuid.Nil {
		return nil, httpx.BadRequest("物料不能为空")
	}
	if warehouseID == uuid.Nil {
		return nil, httpx.BadRequest("请先选择发货仓库")
	}
	list, err := s.LookupOrderStockBatch(ctx, []OrderStockQueryItem{{ItemID: itemID, WarehouseID: warehouseID}})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return &OrderStockLookupResp{
			ItemID:       itemID,
			WarehouseID:  warehouseID,
			OnHandQty:    decimal.Zero,
			ReservedQty:  decimal.Zero,
			AvailableQty: decimal.Zero,
			InTransitQty: decimal.Zero,
		}, nil
	}
	res := list[0]
	return &res, nil
}

// LookupOrderStockBatch 录单/详情辅助：按 (warehouseId, itemId) 批量查询实时可用量（遵循 L4 仓库权限）。
func (s *Service) LookupOrderStockBatch(ctx context.Context, items []OrderStockQueryItem) ([]OrderStockLookupResp, error) {
	if len(items) == 0 {
		return []OrderStockLookupResp{}, nil
	}
	if len(items) > 200 {
		return nil, httpx.BadRequest("单次批量查询最多支持 200 条明细")
	}
	if s.inv == nil {
		return nil, httpx.Internal("库存模块未就绪，无法查询库存", nil)
	}
	type pairKey struct {
		whID   uuid.UUID
		itemID uuid.UUID
	}
	seenPair := make(map[pairKey]struct{}, len(items))
	orderedPairs := make([]pairKey, 0, len(items))
	seenWh := make(map[uuid.UUID]struct{})
	seenItem := make(map[uuid.UUID]struct{})
	whIDs := make([]uuid.UUID, 0)
	itemIDs := make([]uuid.UUID, 0)

	for _, it := range items {
		if it.ItemID == uuid.Nil || it.WarehouseID == uuid.Nil {
			continue
		}
		pk := pairKey{whID: it.WarehouseID, itemID: it.ItemID}
		if _, dup := seenPair[pk]; dup {
			continue
		}
		seenPair[pk] = struct{}{}
		orderedPairs = append(orderedPairs, pk)
		if _, ok := seenWh[it.WarehouseID]; !ok {
			if err := s.assertWarehouseAllowed(ctx, it.WarehouseID); err != nil {
				return nil, err
			}
			seenWh[it.WarehouseID] = struct{}{}
			whIDs = append(whIDs, it.WarehouseID)
		}
		if _, ok := seenItem[it.ItemID]; !ok {
			seenItem[it.ItemID] = struct{}{}
			itemIDs = append(itemIDs, it.ItemID)
		}
	}
	if len(orderedPairs) == 0 {
		return []OrderStockLookupResp{}, nil
	}

	sums, err := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
		WarehouseIDs: whIDs,
		ItemIDs:      itemIDs,
	})
	if err != nil {
		return nil, err
	}
	agg := make(map[pairKey]*OrderStockLookupResp, len(orderedPairs))
	for _, pk := range orderedPairs {
		agg[pk] = &OrderStockLookupResp{
			ItemID:       pk.itemID,
			WarehouseID:  pk.whID,
			OnHandQty:    decimal.Zero,
			ReservedQty:  decimal.Zero,
			AvailableQty: decimal.Zero,
			InTransitQty: decimal.Zero,
		}
	}
	for _, sm := range sums {
		pk := pairKey{whID: sm.WarehouseID, itemID: sm.ItemID}
		if dst, ok := agg[pk]; ok {
			dst.OnHandQty = dst.OnHandQty.Add(sm.OnHandQty)
			dst.ReservedQty = dst.ReservedQty.Add(sm.ReservedQty)
			dst.AvailableQty = dst.AvailableQty.Add(sm.AvailableQty)
			dst.InTransitQty = dst.InTransitQty.Add(sm.InTransitQty)
		}
	}
	out := make([]OrderStockLookupResp, 0, len(orderedPairs))
	for _, pk := range orderedPairs {
		out = append(out, *agg[pk])
	}
	return out, nil
}

func (s *Service) ListOrders(ctx context.Context, f OrderFilter) ([]OrderListItemDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := applyDataScope(ctx, pgdb.DB(ctx).Model(&model.SalOrder{}), "dept_id", "owner_id")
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
	if f.OwnerID != nil && *f.OwnerID != uuid.Nil {
		q = q.Where("owner_id = ?", *f.OwnerID)
	}
	if f.DeptID != nil && *f.DeptID != uuid.Nil {
		q = q.Where("dept_id = ?", *f.DeptID)
	}
	if f.Closed != nil {
		q = q.Where("closed = ?", *f.Closed)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalOrder, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		q = q.Where(cond)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return make([]OrderListItemDTO, 0), 0, nil
	}
	var rows []model.SalOrder
	if err := q.Select(
		"id", "bill_no", "bill_date", "customer_id", "dept_id", "warehouse_id", "currency_code",
		"total_qty", "total_amount_with_tax", "est_profit", "est_margin_rate",
		"actual_out_revenue", "actual_return_revenue", "actual_out_cost", "actual_return_cost",
		"below_floor_price", "low_margin", "doc_status", "exec_status", "closed", "created_at",
	).Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	ids := make([]uuid.UUID, 0, len(rows))
	custIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	deptIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.CustomerID != uuid.Nil {
			custIDs = append(custIDs, r.CustomerID)
		}
		if r.WarehouseID != nil && *r.WarehouseID != uuid.Nil {
			whIDs = append(whIDs, *r.WarehouseID)
		}
		if r.DeptID != nil && *r.DeptID != uuid.Nil {
			deptIDs = append(deptIDs, *r.DeptID)
		}
	}

	flags, _ := loadSalOrderChangeFlags(ctx, ids)
	remainMap, err := loadSalRemainQty(ctx, &model.SalOrderItem{}, "order_id", ids, true)
	if err != nil {
		return nil, 0, err
	}
	var custMap map[uuid.UUID]mdmapi.PartnerInfo
	var whMap map[uuid.UUID]mdmapi.WarehouseInfo
	if s.mdm != nil {
		if len(custIDs) > 0 {
			custMap, _ = s.mdm.GetPartners(ctx, mdmapi.PartnerTypeCustomer, custIDs)
		}
		if len(whIDs) > 0 {
			whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
		}
	}
	deptMap := make(map[uuid.UUID]string, len(deptIDs))
	if len(deptIDs) > 0 {
		var depts []struct {
			ID   uuid.UUID `gorm:"column:id"`
			Name string    `gorm:"column:name"`
		}
		if err := pgdb.DB(ctx).Table("sys_dept").Select("id, name").Where("id IN ?", deptIDs).Scan(&depts).Error; err == nil {
			for _, d := range depts {
				deptMap[d.ID] = d.Name
			}
		}
	}

	out := make([]OrderListItemDTO, 0, len(rows))
	for _, r := range rows {
		netRev := money.RoundAmount(r.ActualOutRevenue.Sub(r.ActualReturnRevenue))
		netCost := money.RoundAmount(r.ActualOutCost.Sub(r.ActualReturnCost))
		netProfit := money.RoundAmount(netRev.Sub(netCost))
		statusProj := docstate.Project(billtype.SalOrder, docstate.Facts{
			DocStatus:  r.DocStatus,
			ExecStatus: r.ExecStatus,
			Closed:     r.Closed,
		})
		dto := OrderListItemDTO{
			ID:                 r.ID,
			BillNo:             r.BillNo,
			BillDate:           r.BillDate,
			CustomerID:         r.CustomerID,
			DeptID:             r.DeptID,
			WarehouseID:        r.WarehouseID,
			CurrencyCode:       r.CurrencyCode,
			TotalQty:           r.TotalQty,
			TotalAmountWithTax: decPtr(r.TotalAmountWithTax),
			EstProfit:          decPtr(r.EstProfit),
			EstMarginRate:      decPtr(r.EstMarginRate),
			ActualNetProfit:    decPtr(netProfit),
			BelowFloorPrice:    r.BelowFloorPrice,
			LowMargin:          r.LowMargin,
			DocStatus:          r.DocStatus,
			ExecStatus:         r.ExecStatus,
			Closed:             r.Closed,
			Status:             string(statusProj.Status),
			StatusLabel:        statusProj.Label,
			StatusTag:          statusProj.Tag,
			RemainQty:          remainMap[r.ID],
			CreatedAt:          r.CreatedAt,
		}
		if c, ok := custMap[r.CustomerID]; ok {
			dto.CustomerName = c.Name
		}
		if r.WarehouseID != nil {
			if w, ok := whMap[*r.WarehouseID]; ok {
				dto.WarehouseName = w.WhName
			}
		}
		if r.DeptID != nil {
			dto.DeptName = deptMap[*r.DeptID]
		}
		if fl, ok := flags[r.ID]; ok {
			dto.Changed = true
			dto.LastChangeBillNo = fl.BillNo
			dto.LastChangeType = fl.Status
		}
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

type salRemainRow struct {
	DocID     uuid.UUID       `gorm:"column:doc_id"`
	RemainQty decimal.Decimal `gorm:"column:remain_qty"`
}

// loadSalRemainQty 批量聚合销售单据行的剩余可下推数量。
func loadSalRemainQty(ctx context.Context, lineModel any, fkCol string, docIDs []uuid.UUID, hasClosed bool) (map[uuid.UUID]decimal.Decimal, error) {
	out := make(map[uuid.UUID]decimal.Decimal, len(docIDs))
	if len(docIDs) == 0 {
		return out, nil
	}
	expr := "CASE WHEN qty > linked_qty THEN qty - linked_qty ELSE 0 END"
	if hasClosed {
		expr = "CASE WHEN closed = false AND qty > linked_qty THEN qty - linked_qty ELSE 0 END"
	}
	var rows []salRemainRow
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

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*OrderDTO, error) {
	var row model.SalOrder
	if err := applyDataScope(ctx, pgdb.DB(ctx), "dept_id", "owner_id").Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售订单不存在")
		}
		return nil, err
	}
	dto := s.toOrderDTO(ctx, &row, true)
	for _, it := range row.Items {
		if !it.Closed && it.Qty.GreaterThan(it.LinkedQty) {
			dto.RemainQty = dto.RemainQty.Add(it.Qty.Sub(it.LinkedQty))
		}
	}
	dto.UpdatedAt = row.UpdatedAt
	dto.Names = auditmeta.ResolveNames(ctx, row.DeptID, row.CreatedBy, row.UpdatedBy, row.ApprovedBy)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

// validateOrderSourceConsistency 校验销售订单与上游报价单的一致性（严格模式：锁定物料与计量单位，禁止混入无源行）。
func (s *Service) validateOrderSourceConsistency(txCtx context.Context, sourceQuoteID *uuid.UUID, items []model.SalOrderItem) error {
	hasSource := sourceQuoteID != nil && *sourceQuoteID != uuid.Nil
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

	quoteLineIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		if it.SrcLineID == nil || *it.SrcLineID == uuid.Nil || it.SrcID == nil || *it.SrcID == uuid.Nil || strings.TrimSpace(it.SrcType) == "" {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少上游源单关联，关联源单的销售订单禁止追加无源明细行", it.LineNo))
		}
		if it.SrcType == billtype.SalQuotation {
			quoteLineIDs = append(quoteLineIDs, *it.SrcLineID)
		}
	}
	if len(quoteLineIDs) == 0 {
		return nil
	}
	var rows []model.SalQuotationItem
	if err := pgdb.DB(txCtx).Where("id IN ?", quoteLineIDs).Find(&rows).Error; err != nil {
		return err
	}
	qMap := make(map[uuid.UUID]model.SalQuotationItem, len(rows))
	for _, r := range rows {
		qMap[r.ID] = r
	}
	for _, it := range items {
		if it.SrcType != billtype.SalQuotation {
			continue
		}
		qi, ok := qMap[*it.SrcLineID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的销售报价行不存在", it.LineNo))
		}
		if *it.SrcID != qi.QuotationID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的销售报价单与明细行不匹配", it.LineNo))
		}
		if it.ItemID != qi.ItemID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游销售报价单第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, qi.LineNo))
		}
		if it.UnitID != qi.UnitID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游销售报价单第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, qi.LineNo))
		}
	}
	return nil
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
			PlanTrackNo:   trackNo,
			SourceChannel: channel,
			DocStatus:     docstate.Draft,
			ExecStatus:    docstate.ExecNone,
			Remark:        strings.TrimSpace(req.Remark),
		}
		if hdr.OwnerID == nil {
			hdr.OwnerID = currentUserID(txCtx)
		}
		if hdr.DeptID == nil && hdr.OwnerID != nil && *hdr.OwnerID != uuid.Nil {
			hdr.DeptID = auditmeta.UserDeptID(txCtx, *hdr.OwnerID)
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items, totals, belowFloor, err := s.buildOrderItems(txCtx, hdr.ID, req.CustomerID, req.WarehouseID, billDate, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := s.validateOrderSourceConsistency(txCtx, hdr.SourceQuoteID, items); err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		margin := s.calcOrderEstimateMargin(txCtx, req.WarehouseID, totals.AmountLocal, items)
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"below_floor_price":     belowFloor,
			"low_margin":            margin.LowMargin,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"est_cost":              margin.EstCost,
			"est_profit":            margin.EstProfit,
			"est_margin_rate":       margin.EstMarginRate,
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
		hdrPtr, err := visibleOrder(txCtx, pgdb.DB(txCtx), id)
		if err != nil {
			return err
		}
		hdr := *hdrPtr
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
		if err := s.validateOrderSourceConsistency(txCtx, hdr.SourceQuoteID, items); err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		margin := s.calcOrderEstimateMargin(txCtx, req.WarehouseID, totals.AmountLocal, items)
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
			"below_floor_price":     belowFloor,
			"low_margin":            margin.LowMargin,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"est_cost":              margin.EstCost,
			"est_profit":            margin.EstProfit,
			"est_margin_rate":       margin.EstMarginRate,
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
		hdrPtr, err := visibleOrder(txCtx, pgdb.DB(txCtx), id)
		if err != nil {
			return err
		}
		hdr := *hdrPtr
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

// UnauditOrder 反审核销售订单（守卫：已审核 + 无未作废下游；同事务释放预留）。
func (s *Service) UnauditOrder(ctx context.Context, id uuid.UUID) (*OrderDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := visibleOrder(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.SalOrder,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

type orderMarginSummary struct {
	EstRevenue    decimal.Decimal
	EstCost       decimal.Decimal
	EstProfit     decimal.Decimal
	EstMarginRate decimal.Decimal
	LowMargin     bool
}

// calcOrderEstimateMargin 计算销售订单预估收入/成本/毛利与低毛利标记（成本口径：移动均价 → 最近均价 → 标准成本/参考采购价）。
func (s *Service) calcOrderEstimateMargin(ctx context.Context, defaultWh *uuid.UUID, baseAmount decimal.Decimal, items []model.SalOrderItem) orderMarginSummary {
	estCost := decimal.Zero
	for _, it := range items {
		unitCost := decimal.Zero
		whID := uuid.Nil
		if it.WarehouseID != nil && *it.WarehouseID != uuid.Nil {
			whID = *it.WarehouseID
		} else if defaultWh != nil && *defaultWh != uuid.Nil {
			whID = *defaultWh
		}
		if s.inv != nil {
			if c, err := s.inv.GetAvgCost(ctx, whID, it.ItemID); err == nil && c.IsPositive() {
				unitCost = c
			}
		}
		estCost = estCost.Add(money.RoundAmount(unitCost.Mul(it.BaseQty)))
	}
	estRevenue := money.RoundAmount(baseAmount)
	estProfit := money.RoundAmount(estRevenue.Sub(estCost))
	estMargin := decimal.Zero
	if estRevenue.IsPositive() {
		estMargin = estProfit.Div(estRevenue).Mul(hundred).Round(2)
	}
	lowMargin := estRevenue.IsPositive() && estMargin.LessThan(s.getMinMarginRate(ctx))
	return orderMarginSummary{
		EstRevenue:    estRevenue,
		EstCost:       estCost,
		EstProfit:     estProfit,
		EstMarginRate: estMargin,
		LowMargin:     lowMargin,
	}
}

// beforeOrderSubmit 提交审批前按最新成本重算预估毛利与低毛利标记，供审批流路由与审批人查看。
func (s *Service) beforeOrderSubmit(txCtx context.Context, id uuid.UUID) error {
	var hdr model.SalOrder
	if err := pgdb.DB(txCtx).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("line_no ASC") }).
		First(&hdr, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("销售订单不存在")
		}
		return err
	}
	margin := s.calcOrderEstimateMargin(txCtx, hdr.WarehouseID, hdr.BaseAmount, hdr.Items)
	return pgdb.DB(txCtx).Model(&model.SalOrder{}).Where("id = ?", hdr.ID).Updates(map[string]any{
		"low_margin":      margin.LowMargin,
		"est_cost":        margin.EstCost,
		"est_profit":      margin.EstProfit,
		"est_margin_rate": margin.EstMarginRate,
	}).Error
}

// onOrderApprove 销售订单审核生效的同事务业务效果（由 bill 引擎在状态置 approved 后调用）：
// 以审核时点最新成本重新固化预估收入/成本/毛利快照，并按参数执行 inv.Reserve(hard) 锁库。
func (s *Service) onOrderApprove(txCtx context.Context, id uuid.UUID) error {
	var hdr model.SalOrder
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("line_no ASC") }).
		First(&hdr, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("销售订单不存在")
		}
		return err
	}

	// 1. 预估成本与毛利快照（审核瞬间成本固化为后续实际偏差对比基准）
	margin := s.calcOrderEstimateMargin(txCtx, hdr.WarehouseID, hdr.BaseAmount, hdr.Items)

	// 2. 审核锁库（默认开启，允许部分锁库）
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
			if it.Closed {
				continue
			}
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

	return pgdb.DB(txCtx).Model(&model.SalOrder{}).Where("id = ?", hdr.ID).Updates(map[string]any{
		"low_margin":      margin.LowMargin,
		"reserved":        reserved,
		"est_cost":        margin.EstCost,
		"est_profit":      margin.EstProfit,
		"est_margin_rate": margin.EstMarginRate,
	}).Error
}

// beforeOrderUnaudit 反审核前业务守卫：兜底检查是否已有出库单直接关联。
func (s *Service) beforeOrderUnaudit(ctx context.Context, id uuid.UUID) error {
	var cnt int64
	if err := pgdb.DB(ctx).Model(&model.SalOutboundItem{}).Where("so_id = ?", id).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("该销售订单已存在下游出库单，不可反审核")
	}
	return nil
}

// onOrderUnaudit 反审核销售订单的同事务业务效果：释放全部库存预留并清空行预留量。
func (s *Service) onOrderUnaudit(txCtx context.Context, id uuid.UUID) error {
	var hdr model.SalOrder
	if err := pgdb.DB(txCtx).Where("id = ?", id).First(&hdr).Error; err != nil {
		return err
	}
	if hdr.Reserved && s.inv != nil {
		if err := s.inv.ReleaseReserve(txCtx, billtype.SalOrder, id, nil); err != nil {
			return err
		}
	}
	if err := pgdb.DB(txCtx).Model(&model.SalOrderItem{}).Where("order_id = ?", id).
		Update("reserved_qty", decimal.Zero).Error; err != nil {
		return err
	}
	return pgdb.DB(txCtx).Model(&model.SalOrder{}).Where("id = ?", id).Update("reserved", false).Error
}

func (s *Service) orderOpenRemainQty(ctx context.Context, orderID uuid.UUID) (decimal.Decimal, error) {
	rm, err := loadSalRemainQty(ctx, &model.SalOrderItem{}, "order_id", []uuid.UUID{orderID}, true)
	if err != nil {
		return decimal.Zero, err
	}
	return rm[orderID], nil
}

func (s *Service) loadOpenOrderDownstreamNos(ctx context.Context, orderID uuid.UUID) ([]string, []string, error) {
	var outboundNos, returnNos []string
	pendingStatuses := []string{docstate.Draft, docstate.Pending, docstate.Rejected}
	linkedOutIDs := make([]uuid.UUID, 0)
	if s.bill != nil {
		if linkMap, err := s.bill.ListDownstreamLineLinks(ctx, billtype.SalOrder, []uuid.UUID{orderID}, billtype.SalOutbound); err == nil {
			seen := make(map[uuid.UUID]struct{})
			for _, ln := range linkMap[orderID] {
				if _, ok := seen[ln.TgtID]; !ok {
					seen[ln.TgtID] = struct{}{}
					linkedOutIDs = append(linkedOutIDs, ln.TgtID)
				}
			}
		}
	}
	outDB := pgdb.DB(ctx).Model(&model.SalOutbound{}).Select("bill_no")
	if len(linkedOutIDs) > 0 {
		outDB = outDB.Where("(order_id = ? OR id IN ?) AND doc_status IN ?", orderID, linkedOutIDs, pendingStatuses)
	} else {
		outDB = outDB.Where("order_id = ? AND doc_status IN ?", orderID, pendingStatuses)
	}
	if err := outDB.Order("bill_no ASC").Pluck("bill_no", &outboundNos).Error; err != nil {
		return nil, nil, err
	}
	if err := pgdb.DB(ctx).Model(&model.SalReturn{}).
		Select("bill_no").
		Where("order_id = ? AND doc_status IN ?", orderID, pendingStatuses).
		Order("bill_no ASC").
		Pluck("bill_no", &returnNos).Error; err != nil {
		return nil, nil, err
	}
	return outboundNos, returnNos, nil
}

// CloseOrder 关闭销售订单剩余未出库数量并释放剩余库存预留。
func (s *Service) CloseOrder(ctx context.Context, id uuid.UUID, reason string) (*OrderDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		hdr, err := visibleOrder(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if hdr.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的销售订单允许关闭")
		}
		if hdr.Closed {
			return httpx.BadRequest("销售订单已关闭")
		}
		remain, err := s.orderOpenRemainQty(txCtx, hdr.ID)
		if err != nil {
			return err
		}
		if !remain.IsPositive() {
			return httpx.BadRequest("销售订单已无剩余可执行数量，无需关闭")
		}
		outboundNos, returnNos, err := s.loadOpenOrderDownstreamNos(txCtx, hdr.ID)
		if err != nil {
			return err
		}
		if len(outboundNos) > 0 || len(returnNos) > 0 {
			parts := make([]string, 0, 2)
			if len(outboundNos) > 0 {
				parts = append(parts, "销售出库单（"+strings.Join(outboundNos, "、")+"）")
			}
			if len(returnNos) > 0 {
				parts = append(parts, "销售退货单（"+strings.Join(returnNos, "、")+"）")
			}
			return httpx.BadRequest("该销售订单存在未完成的" + strings.Join(parts, "、") + "，请先处理后再关闭")
		}
		if hdr.Reserved && s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.SalOrder, id, nil); err != nil {
				return err
			}
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(hdr).Updates(map[string]any{
			"closed":       true,
			"closed_by":    uid,
			"closed_at":    &now,
			"close_reason": strings.TrimSpace(reason),
			"reserved":     false,
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			comment := strings.TrimSpace(reason)
			if comment == "" {
				comment = "手工关闭销售订单剩余未出库数量"
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.SalOrder,
				BillID:        hdr.ID,
				BillNo:        hdr.BillNo,
				Action:        docstate.ActionClose,
				FromStatus:    hdr.DocStatus,
				ToStatus:      hdr.DocStatus,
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

// ReopenOrder 重新打开已手工关闭的销售订单；仅仍有剩余未出库数量时允许。
func (s *Service) ReopenOrder(ctx context.Context, id uuid.UUID) (*OrderDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		hdr, err := visibleOrder(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if hdr.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的销售订单允许重新打开")
		}
		if !hdr.Closed {
			return httpx.BadRequest("销售订单未关闭，无需重新打开")
		}
		remain, err := s.orderOpenRemainQty(txCtx, hdr.ID)
		if err != nil {
			return err
		}
		if !remain.IsPositive() {
			return httpx.BadRequest("销售订单已无剩余可执行数量，不可重新打开")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(hdr).Updates(map[string]any{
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
				BillType:      billtype.SalOrder,
				BillID:        hdr.ID,
				BillNo:        hdr.BillNo,
				Action:        docstate.ActionReopen,
				FromStatus:    hdr.DocStatus,
				ToStatus:      hdr.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       "重新打开销售订单",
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

// PushOrderToOutbound 销售订单下推生成销售出库单草稿（自动带出剩余未出库行）。
func (s *Service) PushOrderToOutbound(ctx context.Context, orderID uuid.UUID, warehouseID *uuid.UUID) (*OutboundDTO, error) {
	var so model.SalOrder
	if err := applyDataScope(ctx, pgdb.DB(ctx), "dept_id", "owner_id").Preload("Items", func(db *gorm.DB) *gorm.DB {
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
			rule := "sal_quote_to_order"
			if it.SrcType != billtype.SalQuotation {
				rule = it.SrcType + "_to_" + billtype.SalOrder
			}
			links = append(links, billapi.LinkInput{
				SrcType:   it.SrcType,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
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
	// 补充多订单合并下推（i.so_id IS NULL）按 bill_link 数量比例分摊的实际收入与成本
	if s.bill != nil {
		if linkMap, err := s.bill.ListDownstreamLineLinks(txCtx, billtype.SalOrder, []uuid.UUID{orderID}, billtype.SalOutbound); err == nil {
			qtyByOut := make(map[uuid.UUID]decimal.Decimal)
			outIDs := make([]uuid.UUID, 0)
			for _, ln := range linkMap[orderID] {
				if ln.TgtStatus != docstate.Approved || !ln.Qty.IsPositive() {
					continue
				}
				if _, ok := qtyByOut[ln.TgtID]; !ok {
					outIDs = append(outIDs, ln.TgtID)
				}
				qtyByOut[ln.TgtID] = qtyByOut[ln.TgtID].Add(ln.Qty)
			}
			if len(outIDs) > 0 {
				var mergedItems []model.SalOutboundItem
				if err := pgdb.DB(txCtx).
					Joins("JOIN sal_outbound AS h ON h.id = sal_outbound_item.outbound_id AND h.deleted_at IS NULL").
					Where("sal_outbound_item.outbound_id IN ? AND sal_outbound_item.so_id IS NULL AND h.doc_status = ?", outIDs, docstate.Approved).
					Find(&mergedItems).Error; err != nil {
					return err
				}
				type outAgg struct {
					qty, rev, revTax, cost decimal.Decimal
				}
				aggMap := make(map[uuid.UUID]*outAgg)
				for _, mi := range mergedItems {
					a := aggMap[mi.OutboundID]
					if a == nil {
						a = &outAgg{}
						aggMap[mi.OutboundID] = a
					}
					a.qty = a.qty.Add(mi.Qty)
					a.rev = a.rev.Add(mi.BaseAmount)
					a.revTax = a.revTax.Add(mi.BaseAmountWithTax)
					a.cost = a.cost.Add(mi.CostAmount)
				}
				for outID, a := range aggMap {
					if !a.qty.IsPositive() {
						continue
					}
					share := qtyByOut[outID]
					if share.GreaterThan(a.qty) {
						share = a.qty
					}
					ratio := share.Div(a.qty)
					outSum.Rev = outSum.Rev.Add(a.rev.Mul(ratio))
					outSum.RevTax = outSum.RevTax.Add(a.revTax.Mul(ratio))
					outSum.Cost = outSum.Cost.Add(a.cost.Mul(ratio))
				}
			}
		}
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
		PlanTrackNo:                hdr.PlanTrackNo,
		BelowFloorPrice:            hdr.BelowFloorPrice,
		LowMargin:                  hdr.LowMargin,
		Reserved:                   hdr.Reserved,
		SourceChannel:              hdr.SourceChannel,
		DocStatus:                  hdr.DocStatus,
		ExecStatus:                 hdr.ExecStatus,
		Closed:                     hdr.Closed,
		CloseReason:                hdr.CloseReason,
		TotalQty:                   hdr.TotalQty,
		TotalAmount:                decPtr(hdr.TotalAmount),
		TotalTaxAmount:             decPtr(hdr.TotalTaxAmount),
		TotalAmountWithTax:         decPtr(hdr.TotalAmountWithTax),
		BaseAmount:                 decPtr(hdr.BaseAmount),
		BaseAmountWithTax:          decPtr(hdr.BaseAmountWithTax),
		EstRevenue:                 decPtr(hdr.BaseAmount),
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
		WfInstanceID:               hdr.WfInstanceID,
		ApprovedBy:                 hdr.ApprovedBy,
		ApprovedAt:                 hdr.ApprovedAt,
		CreatedAt:                  hdr.CreatedAt,
	}
	statusProj := docstate.Project(billtype.SalOrder, docstate.Facts{
		DocStatus:  hdr.DocStatus,
		ExecStatus: hdr.ExecStatus,
		Closed:     hdr.Closed,
	})
	dto.Status = string(statusProj.Status)
	dto.StatusLabel = statusProj.Label
	dto.StatusTag = statusProj.Tag
	if hdr.SourceQuoteID != nil && *hdr.SourceQuoteID != uuid.Nil {
		var sq struct{ BillNo string }
		if err := pgdb.DB(ctx).Model(&model.SalQuotation{}).Select("bill_no").Where("id = ?", *hdr.SourceQuoteID).Take(&sq).Error; err == nil {
			dto.SourceQuoteNo = sq.BillNo
		}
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
		if hdr.PaymentTermID != nil && *hdr.PaymentTermID != uuid.Nil {
			if pt, err := s.mdm.GetPaymentTerm(ctx, *hdr.PaymentTermID); err == nil && pt != nil {
				dto.PaymentTermCode = pt.TermCode
				dto.PaymentTermName = pt.TermName
			}
		}
	}
	if hdr.OwnerID != nil && *hdr.OwnerID != uuid.Nil {
		var u struct {
			Nickname string     `gorm:"column:nickname"`
			Username string     `gorm:"column:username"`
			DeptID   *uuid.UUID `gorm:"column:dept_id"`
		}
		if err := pgdb.DB(ctx).Table("sys_user").
			Select("nickname, username, dept_id").
			Where("id = ?", *hdr.OwnerID).
			Take(&u).Error; err == nil {
			if u.Nickname != "" {
				dto.OwnerName = u.Nickname
			} else {
				dto.OwnerName = u.Username
			}
			if u.DeptID != nil && *u.DeptID != uuid.Nil {
				var d struct{ Name string }
				if err := pgdb.DB(ctx).Table("sys_dept").
					Select("name").
					Where("id = ?", *u.DeptID).
					Take(&d).Error; err == nil {
					dto.OwnerDeptName = d.Name
				}
			}
		}
	}
	if withItems && len(hdr.Items) > 0 {
		itemIDs := make([]uuid.UUID, 0, len(hdr.Items))
		lineIDs := make([]uuid.UUID, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			itemIDs = append(itemIDs, it.ItemID)
			lineIDs = append(lineIDs, it.ID)
		}
		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil {
			itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		}
		lineChanges, _ := loadSalOrderLineChanges(ctx, lineIDs)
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
				ChangeStatus:      LineChangeNone,
				Remark:            it.Remark,
			}
			if recs := lineChanges[it.ID]; len(recs) > 0 {
				sum := summarizeSalLineChanges(recs)
				line.ChangeStatus = sum.Status
				line.ChangeBillNo = sum.BillNo
				line.ChangeSeq = sum.Seq
				line.ChangeAt = sum.ChangeAt
				line.ChangeCount = sum.Count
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
		out[l.ID] = billapi.SourceLineInfo{SrcID: l.OrderID, LineID: l.ID, LineNo: l.LineNo, ItemID: l.ItemID, UnitID: l.UnitID, Qty: l.Qty, Closed: l.Closed}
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
		qtys := make([]decimal.Decimal, 0, len(lines))
		execs := make([]decimal.Decimal, 0, len(lines))
		for _, l := range lines {
			if l.Closed {
				continue
			}
			qtys = append(qtys, l.Qty)
			execs = append(execs, l.ExecutedQty)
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
	extra := map[string]string{}
	if hdr.CurrencyCode != "" {
		extra["币种"] = hdr.CurrencyCode
	}
	if hdr.ExpectedDate != nil {
		extra["预计交期"] = hdr.ExpectedDate.Format("2006-01-02")
	}
	proj := docstate.Project(billtype.SalOrder, docstate.Facts{
		DocStatus:  hdr.DocStatus,
		ExecStatus: hdr.ExecStatus,
		Closed:     hdr.Closed,
	})
	return &billapi.DocSummary{
		BillType:      billtype.SalOrder,
		BillID:        hdr.ID.String(),
		BillNo:        hdr.BillNo,
		DocStatus:     hdr.DocStatus,
		ExecStatus:    hdr.ExecStatus,
		Closed:        hdr.Closed,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      hdr.BillDate.Format("2006-01-02"),
		AmountWithTax: hdr.TotalAmountWithTax.StringFixed(2),
		TotalQty:      hdr.TotalQty.String(),
		Extra:         extra,
	}, nil
}
