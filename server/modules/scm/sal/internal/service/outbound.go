package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/scm/inv/api"
	mdmapi "base-admin/modules/mdm/api"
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
// 销售出库单（sal_outbound）：审核即调 inv.Post(out) 核销锁库、回写实际出库成本与毛利
// ============================================================================

type OutboundFilter struct {
	BillNo      string
	CustomerID  *uuid.UUID
	WarehouseID *uuid.UUID
	DocStatus   string
	Status      string
	Page        int
	PageSize    int
}

type OutboundItemReq struct {
	SOID         *uuid.UUID      `json:"soId"`
	SOItemID     *uuid.UUID      `json:"soItemId"`
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	LocationID   *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	SerialNos    string          `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	Remark       string          `json:"remark"`
}

type SaveOutboundReq struct {
	BillDate      time.Time         `json:"billDate"`
	CustomerID    uuid.UUID         `json:"customerId"`
	WarehouseID   uuid.UUID         `json:"warehouseId"`
	OrderID       *uuid.UUID        `json:"orderId"`
	CurrencyCode  string            `json:"currencyCode"`
	ExchangeRate  decimal.Decimal   `json:"exchangeRate"`
	TaxIncluded   bool              `json:"taxIncluded"`
	SourceChannel string            `json:"sourceChannel"`
	Remark        string            `json:"remark"`
	Items         []OutboundItemReq `json:"items"`
}

type OutboundItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	OutboundID        uuid.UUID        `json:"outboundId"`
	LineNo            int              `json:"lineNo"`
	SOID              *uuid.UUID       `json:"soId,omitempty"`
	SOItemID          *uuid.UUID       `json:"soItemId,omitempty"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ReturnedQty       decimal.Decimal  `json:"returnedQty"`
	WarehouseID       uuid.UUID        `json:"warehouseId"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	LocationID        *uuid.UUID       `json:"locationId,omitempty"`
	BatchNo           string           `json:"batchNo"`
	SerialNos         string           `json:"serialNos"`
	SerialPoolID      *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount       int              `json:"serialCount"`
	SerialPreview     []string         `json:"serialPreview,omitempty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	CostUnitPrice     *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount        *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	LineProfit        *decimal.Decimal `json:"lineProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	OnTime            *bool            `json:"onTime,omitempty"`
	Remark            string           `json:"remark"`
}

type OutboundDTO struct {
	ID                 uuid.UUID         `json:"id"`
	BillNo             string            `json:"billNo"`
	BillDate           time.Time         `json:"billDate"`
	CustomerID         uuid.UUID         `json:"customerId"`
	CustomerCode       string            `json:"customerCode,omitempty"`
	CustomerName       string            `json:"customerName,omitempty"`
	WarehouseID        uuid.UUID         `json:"warehouseId"`
	WarehouseName      string            `json:"warehouseName,omitempty"`
	WarehouseNames     []string          `json:"warehouseNames,omitempty"`
	OrderID            *uuid.UUID        `json:"orderId,omitempty"`
	OrderBillNo        string            `json:"orderBillNo,omitempty"`
	CurrencyCode       string            `json:"currencyCode"`
	ExchangeRate       decimal.Decimal   `json:"exchangeRate"`
	TaxIncluded        bool              `json:"taxIncluded"`
	SourceChannel      string            `json:"sourceChannel"`
	DocStatus          string            `json:"docStatus"`
	ExecStatus         string            `json:"execStatus"`
	Status             string            `json:"status"`
	StatusLabel        string            `json:"statusLabel"`
	StatusTag          string            `json:"statusTag"`
	PostSeq            int               `json:"postSeq"`
	TotalQty           decimal.Decimal   `json:"totalQty"`
	TotalAmount        *decimal.Decimal  `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal  `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal  `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount         *decimal.Decimal  `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal  `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalCostAmount    *decimal.Decimal  `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualProfit       *decimal.Decimal  `json:"actualProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	ActualMarginRate   *decimal.Decimal  `json:"actualMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	OnTimeDelivery *bool                   `json:"onTimeDelivery,omitempty"`
	RemainQty      decimal.Decimal `json:"remainQty"`
	Remark         string          `json:"remark"`
	Version        int                     `json:"version"`
	ApprovedBy     *uuid.UUID              `json:"approvedBy,omitempty"`
	ApprovedAt     *time.Time              `json:"approvedAt,omitempty"`
	CreatedAt      time.Time               `json:"createdAt"`
	UpdatedAt      time.Time               `json:"updatedAt"`
	auditmeta.Names
	Items          []OutboundItemDTO       `json:"items,omitempty"`
}

func (s *Service) ListOutbounds(ctx context.Context, f OutboundFilter) ([]OutboundDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.SalOutbound{})
	var err error
	if q, err = s.applyMultiWarehouseScope(ctx, q, "sal_outbound", "sal_outbound_item", "outbound_id"); err != nil {
		return nil, 0, err
	}
	if kw := strings.TrimSpace(f.BillNo); kw != "" {
		q = q.Where("bill_no ILIKE ?", "%"+kw+"%")
	}
	if f.CustomerID != nil && *f.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *f.CustomerID)
	}
	if f.WarehouseID != nil && *f.WarehouseID != uuid.Nil {
		q = applyMultiWarehouseFilter(q, "sal_outbound", "sal_outbound_item", "outbound_id", *f.WarehouseID)
	}
	if st := strings.TrimSpace(f.DocStatus); st != "" {
		q = q.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalOutbound, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		q = q.Where(cond)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalOutbound
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	remainMap, err := loadSalRemainQty(ctx, &model.SalOutboundItem{}, "outbound_id", ids, false)
	if err != nil {
		return nil, 0, err
	}
	docWhMap, _ := loadDocWarehouseIDs(ctx, &model.SalOutboundItem{}, "outbound_id", ids)
	allWhIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		allWhIDs = append(allWhIDs, r.WarehouseID)
		allWhIDs = append(allWhIDs, docWhMap[r.ID]...)
	}
	var whMap map[uuid.UUID]mdmapi.WarehouseInfo
	if s.mdm != nil && len(allWhIDs) > 0 {
		whMap, _ = s.mdm.GetWarehouses(ctx, allWhIDs)
	}
	out := make([]OutboundDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toOutboundDTO(ctx, &r, false)
		dto.RemainQty = remainMap[r.ID]
		whIDs := docWhMap[r.ID]
		if len(whIDs) == 0 && r.WarehouseID != uuid.Nil {
			whIDs = []uuid.UUID{r.WarehouseID}
		}
		dto.WarehouseNames = collectWarehouseNames(whIDs, whMap)
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetOutbound(ctx context.Context, id uuid.UUID) (*OutboundDTO, error) {
	var row model.SalOutbound
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售出库单不存在")
		}
		return nil, err
	}
	whIDs := make([]uuid.UUID, 0, len(row.Items)+1)
	whIDs = append(whIDs, row.WarehouseID)
	for _, it := range row.Items {
		whIDs = append(whIDs, it.WarehouseID)
	}
	if err := s.checkAnyWarehousePerm(ctx, whIDs...); err != nil {
		return nil, err
	}
	dto := s.toOutboundDTO(ctx, &row, true)
	for _, it := range row.Items {
		if it.Qty.GreaterThan(it.LinkedQty) {
			dto.RemainQty = dto.RemainQty.Add(it.Qty.Sub(it.LinkedQty))
		}
	}
	dto.UpdatedAt = row.UpdatedAt
	dto.Names = auditmeta.ResolveNames(ctx, nil, row.CreatedBy, row.UpdatedBy, row.ApprovedBy)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

// validateOutboundSourceConsistency 校验销售出库单与上游销售订单的一致性（严格模式：锁定物料、计量单位与客户，禁止混入无源行）。
func (s *Service) validateOutboundSourceConsistency(txCtx context.Context, headOrderID *uuid.UUID, headCustomerID uuid.UUID, items []model.SalOutboundItem) error {
	hasSource := headOrderID != nil && *headOrderID != uuid.Nil
	if !hasSource {
		for _, it := range items {
			if (it.SOID != nil && *it.SOID != uuid.Nil) || (it.SOItemID != nil && *it.SOItemID != uuid.Nil) {
				hasSource = true
				break
			}
		}
	}
	if !hasSource {
		return nil
	}

	soLineIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if it.SOItemID == nil || *it.SOItemID == uuid.Nil {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联销售订单行，关联源单的出库单禁止追加无源明细行", it.LineNo))
		}
		if _, ok := seen[*it.SOItemID]; !ok {
			seen[*it.SOItemID] = struct{}{}
			soLineIDs = append(soLineIDs, *it.SOItemID)
		}
	}

	db := pgdb.DB(txCtx)
	var soLines []model.SalOrderItem
	if err := db.Where("id IN ?", soLineIDs).Find(&soLines).Error; err != nil {
		return err
	}
	soLineMap := make(map[uuid.UUID]model.SalOrderItem, len(soLines))
	orderIDs := make([]uuid.UUID, 0, len(soLines))
	seenOrder := make(map[uuid.UUID]struct{}, len(soLines))
	for _, sl := range soLines {
		soLineMap[sl.ID] = sl
		if _, ok := seenOrder[sl.OrderID]; !ok {
			seenOrder[sl.OrderID] = struct{}{}
			orderIDs = append(orderIDs, sl.OrderID)
		}
	}
	var orders []model.SalOrder
	if len(orderIDs) > 0 {
		if err := db.Select("id, customer_id").Where("id IN ?", orderIDs).Find(&orders).Error; err != nil {
			return err
		}
	}
	orderMap := make(map[uuid.UUID]model.SalOrder, len(orders))
	for _, o := range orders {
		orderMap[o.ID] = o
	}

	for _, it := range items {
		sl, ok := soLineMap[*it.SOItemID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的销售订单行不存在", it.LineNo))
		}
		if it.SOID != nil && *it.SOID != uuid.Nil && *it.SOID != sl.OrderID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的销售订单与订单行不匹配", it.LineNo))
		}
		if it.ItemID != sl.ItemID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游销售订单第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, sl.LineNo))
		}
		if it.UnitID != sl.UnitID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游销售订单第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, sl.LineNo))
		}
		if so, ok := orderMap[sl.OrderID]; ok && headCustomerID != uuid.Nil && so.CustomerID != headCustomerID {
			return httpx.BadRequest("出库单客户与关联销售订单客户不一致，禁止修改客户")
		}
	}
	return nil
}

func (s *Service) CreateOutbound(ctx context.Context, req SaveOutboundReq) (*OutboundDTO, error) {
	if err := validateOutboundReq(req); err != nil {
		return nil, err
	}
	if err := s.assertWarehouseAllowed(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.SalOutbound, "SOT")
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
		hdr := model.SalOutbound{
			BillNo:        billNo,
			BillDate:      billDate,
			CustomerID:    req.CustomerID,
			WarehouseID:   req.WarehouseID,
			OrderID:       req.OrderID,
			CurrencyCode:  cur,
			ExchangeRate:  rate,
			TaxIncluded:   req.TaxIncluded,
			SourceChannel: channel,
			DocStatus:     docstate.Draft,
			ExecStatus:    docstate.ExecNone,
			Remark:        strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items, totals, err := s.buildOutboundItems(txCtx, hdr.ID, req.WarehouseID, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := s.validateOutboundSourceConsistency(txCtx, hdr.OrderID, hdr.CustomerID, items); err != nil {
			return err
		}
		whIDs := make([]uuid.UUID, 0, len(items)+1)
		whIDs = append(whIDs, req.WarehouseID)
		for _, it := range items {
			whIDs = append(whIDs, it.WarehouseID)
		}
		if err := s.checkWarehousesPerm(txCtx, whIDs...); err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
		}).Error; err != nil {
			return err
		}
		if err := s.linkOutboundSources(txCtx, hdr.ID, hdr.DocStatus, items); err != nil {
			return err
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOutbound(ctx, createdID)
}

func (s *Service) UpdateOutbound(ctx context.Context, id uuid.UUID, req SaveOutboundReq) (*OutboundDTO, error) {
	if err := validateOutboundReq(req); err != nil {
		return nil, err
	}
	if err := s.assertWarehouseAllowed(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOutbound
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售出库单不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的销售出库单允许编辑")
		}
		headOrderID := hdr.OrderID
		// 若请求明细来自多张同客户销售订单（手动合并下推），单头 order_id 置空，由行级 so_id 与 bill_link 承载多源关系
		distinctSO := make(map[uuid.UUID]struct{})
		for _, it := range req.Items {
			if it.SOID != nil && *it.SOID != uuid.Nil {
				distinctSO[*it.SOID] = struct{}{}
			}
		}
		if len(distinctSO) > 1 {
			headOrderID = nil
		} else if headOrderID != nil && *headOrderID != uuid.Nil {
			if req.OrderID != nil && *req.OrderID != uuid.Nil && *req.OrderID != *headOrderID {
				return httpx.BadRequest("已关联销售订单的出库单禁止变更源销售订单")
			}
		} else if len(distinctSO) == 1 {
			for onlyID := range distinctSO {
				idCopy := onlyID
				headOrderID = &idCopy
			}
		} else {
			headOrderID = req.OrderID
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		var oldItems []model.SalOutboundItem
		if err := pgdb.DB(txCtx).Where("outbound_id = ?", id).Order("line_no ASC").Find(&oldItems).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("outbound_id = ?", id).Delete(&model.SalOutboundItem{}).Error; err != nil {
			return err
		}
		items, totals, err := s.buildOutboundItems(txCtx, id, req.WarehouseID, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		mergedLinks, mergedSet, err := s.preserveSalMergedOutboundLinks(txCtx, id, oldItems, items)
		if err != nil {
			return err
		}
		checkItems := make([]model.SalOutboundItem, 0, len(items))
		for _, it := range items {
			if !mergedSet[it.ID] {
				checkItems = append(checkItems, it)
			}
		}
		if len(checkItems) > 0 {
			if err := s.validateOutboundSourceConsistency(txCtx, headOrderID, req.CustomerID, checkItems); err != nil {
				return err
			}
		}
		whIDs := make([]uuid.UUID, 0, len(items)+2)
		whIDs = append(whIDs, hdr.WarehouseID, req.WarehouseID)
		for _, it := range items {
			whIDs = append(whIDs, it.WarehouseID)
		}
		if err := s.checkWarehousesPerm(txCtx, whIDs...); err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Create(&items).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"bill_date":             req.BillDate,
			"customer_id":           req.CustomerID,
			"warehouse_id":          req.WarehouseID,
			"order_id":              headOrderID,
			"currency_code":         cur,
			"exchange_rate":         rate,
			"tax_included":          req.TaxIncluded,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"remark":                strings.TrimSpace(req.Remark),
			"version":               hdr.Version + 1,
		}).Error; err != nil {
			return err
		}
		if s.bill != nil && len(mergedLinks) > 0 {
			allLinks := make([]billapi.LinkInput, 0, len(items)+len(mergedLinks))
			for _, it := range items {
				if it.SOID != nil && it.SOItemID != nil {
					allLinks = append(allLinks, billapi.LinkInput{
						SrcType:   billtype.SalOrder,
						SrcID:     *it.SOID,
						SrcLineID: *it.SOItemID,
						TgtLineID: it.ID,
						ItemID:    it.ItemID,
						UnitID:    it.UnitID,
						Qty:       it.Qty,
						RuleCode:  "sal_order_to_outbound",
					})
				}
			}
			allLinks = append(allLinks, mergedLinks...)
			return s.bill.Link(txCtx, billtype.SalOutbound, id, hdr.DocStatus, allLinks)
		}
		return s.linkOutboundSources(txCtx, id, hdr.DocStatus, items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetOutbound(ctx, id)
}

func (s *Service) DeleteOutbound(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalOutbound
		if err := pgdb.DB(txCtx).Preload("Items").First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售出库单不存在")
			}
			return err
		}
		whIDs := make([]uuid.UUID, 0, len(hdr.Items)+1)
		whIDs = append(whIDs, hdr.WarehouseID)
		for _, it := range hdr.Items {
			whIDs = append(whIDs, it.WarehouseID)
		}
		if err := s.checkWarehousesPerm(txCtx, whIDs...); err != nil {
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("已审核销售出库单不可删除，请先反审核")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.SalOutbound, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("outbound_id = ?", id).Delete(&model.SalOutboundItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

// AuditOutbound 审核销售出库单：同事务调用 inv.Post(out) 核销锁库并回写实际出库成本与毛利、反写 SO、写 bill_outbox。
// AuditOutbound 直审销售出库单（跳过审批流，需具备 sal:outbound:audit 权限）。
func (s *Service) AuditOutbound(ctx context.Context, id uuid.UUID) (*OutboundDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法审核", nil)
	}
	if _, err := s.bill.Audit(ctx, billapi.ActionReq{
		BillType: billtype.SalOutbound,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetOutbound(ctx, id)
}

// UnauditOutbound 反审核销售出库单（守卫：已审核 + 无未作废下游退货单；同事务冲销库存）。
func (s *Service) UnauditOutbound(ctx context.Context, id uuid.UUID) (*OutboundDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.SalOutbound,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetOutbound(ctx, id)
}

// onOutboundApprove 销售出库单审核生效的同事务业务效果：inv.Post(out) 核销锁库、
// 回写实际出库成本与毛利并重算销售订单实际额。
func (s *Service) onOutboundApprove(txCtx context.Context, id uuid.UUID) error {
	var hdr model.SalOutbound
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("line_no ASC") }).
		First(&hdr, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("销售出库单不存在")
		}
		return err
	}
	whIDs := make([]uuid.UUID, 0, len(hdr.Items)+1)
	whIDs = append(whIDs, hdr.WarehouseID)
	for _, it := range hdr.Items {
		whIDs = append(whIDs, it.WarehouseID)
	}
	if err := s.checkWarehousesPerm(txCtx, whIDs...); err != nil {
		return err
	}

	nextSeq := hdr.PostSeq + 1
	postLines := make([]invapi.PostLine, 0, len(hdr.Items))
	soIDs := make(map[uuid.UUID]struct{})
	for _, it := range hdr.Items {
		locID := invapi.ZeroUUID
		if it.LocationID != nil && *it.LocationID != uuid.Nil {
			locID = *it.LocationID
		}
		pl := invapi.PostLine{
			BillLineID:   it.ID,
			Direction:    invapi.DirectionOut,
			WarehouseID:  it.WarehouseID,
			LocationID:   locID,
			ItemID:       it.ItemID,
			BatchID:      invapi.ZeroUUID,
			BatchNo:      it.BatchNo,
			StockStatus:  invapi.StockStatusNormal,
			Qty:          it.BaseQty,
			SerialPoolID: uuidPtrValue(it.SerialPoolID),
			Remark:       it.Remark,
		}
		if it.SOID != nil && *it.SOID != uuid.Nil && it.SOItemID != nil && *it.SOItemID != uuid.Nil {
			pl.ReserveBillType = billtype.SalOrder
			pl.ReserveBillID = *it.SOID
			pl.ReserveLineID = *it.SOItemID
			soIDs[*it.SOID] = struct{}{}
		}
		postLines = append(postLines, pl)
	}

	// 调用唯一库存入口过账并获取结转成本
	costByLine := make(map[uuid.UUID]invapi.LedgerResult)
	if s.inv != nil && len(postLines) > 0 {
		ledgers, err := s.inv.Post(txCtx, invapi.PostCmd{
			BillType: billtype.SalOutbound,
			BillID:   hdr.ID,
			BillNo:   hdr.BillNo,
			BillDate: hdr.BillDate,
			PostSeq:  nextSeq,
			Lines:    postLines,
		})
		if err != nil {
			return err
		}
		for _, lg := range ledgers {
			costByLine[lg.BillLineID] = lg
		}
	}

	// 回写每行实际出库成本与行毛利
	totalCost := decimal.Zero
	allOnTime := true
	hasExpected := false
	for _, it := range hdr.Items {
		lg := costByLine[it.ID]
		lineCost := money.RoundAmount(lg.Amount)
		lineUnitCost := money.RoundPrice(lg.UnitCost)
		lineProfit := money.RoundAmount(it.BaseAmount.Sub(lineCost))
		totalCost = totalCost.Add(lineCost)

		var lineOnTime *bool
		if it.SOItemID != nil && *it.SOItemID != uuid.Nil {
			var soLine model.SalOrderItem
			if err := pgdb.DB(txCtx).Select("expected_date").First(&soLine, "id = ?", *it.SOItemID).Error; err == nil && soLine.ExpectedDate != nil {
				hasExpected = true
				ok := !hdr.BillDate.After(*soLine.ExpectedDate)
				lineOnTime = &ok
				if !ok {
					allOnTime = false
				}
			}
		}
		if err := pgdb.DB(txCtx).Model(&model.SalOutboundItem{}).Where("id = ?", it.ID).Updates(map[string]any{
			"cost_unit_price": lineUnitCost,
			"cost_amount":     lineCost,
			"line_profit":     lineProfit,
			"on_time":         lineOnTime,
		}).Error; err != nil {
			return err
		}
	}

	actualProfit := money.RoundAmount(hdr.BaseAmount.Sub(totalCost))
	actualMargin := decimal.Zero
	if hdr.BaseAmount.IsPositive() {
		actualMargin = actualProfit.Div(hdr.BaseAmount).Mul(hundred).Round(2)
	}
	var hdrOnTime *bool
	if hasExpected {
		hdrOnTime = &allOnTime
	}
	if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
		"post_seq":           nextSeq,
		"total_cost_amount":  totalCost,
		"actual_profit":      actualProfit,
		"actual_margin_rate": actualMargin,
		"on_time_delivery":   hdrOnTime,
	}).Error; err != nil {
		return err
	}

	for soID := range soIDs {
		if err := s.recalcOrderActuals(txCtx, soID); err != nil {
			return err
		}
	}
	return nil
}

// beforeOutboundUnaudit 反审核前业务守卫：兜底检查是否已有销售退货单直接关联。
func (s *Service) beforeOutboundUnaudit(ctx context.Context, id uuid.UUID) error {
	var cnt int64
	if err := pgdb.DB(ctx).Model(&model.SalReturnItem{}).Where("outbound_id = ?", id).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("该出库单已存在销售退货单，不可反审核")
	}
	return nil
}

// onOutboundUnaudit 销售出库单反审核的同事务业务效果：inv.Reverse 冲销流水并重算订单实际额。
func (s *Service) onOutboundUnaudit(txCtx context.Context, id uuid.UUID) error {
	var hdr model.SalOutbound
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items").First(&hdr, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("销售出库单不存在")
		}
		return err
	}
	if s.bill != nil {
		if has, err := s.bill.HasActiveDownstream(txCtx, billtype.SalOutbound, id); err != nil {
			return err
		} else if has {
			return httpx.BadRequest("该出库单已存在销售退货单，不可反审核")
		}
	}
	if s.inv != nil && hdr.PostSeq > 0 {
		if _, err := s.inv.Reverse(txCtx, billtype.SalOutbound, hdr.ID, hdr.PostSeq); err != nil {
			return err
		}
	}
	if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
		"total_cost_amount":  decimal.Zero,
		"actual_profit":      decimal.Zero,
		"actual_margin_rate": decimal.Zero,
	}).Error; err != nil {
		return err
	}
	if err := pgdb.DB(txCtx).Model(&model.SalOutboundItem{}).Where("outbound_id = ?", id).Updates(map[string]any{
		"cost_unit_price": decimal.Zero,
		"cost_amount":     decimal.Zero,
		"line_profit":     decimal.Zero,
	}).Error; err != nil {
		return err
	}
	soIDs := make(map[uuid.UUID]struct{})
	for _, it := range hdr.Items {
		if it.SOID != nil && *it.SOID != uuid.Nil {
			soIDs[*it.SOID] = struct{}{}
		}
	}
	for soID := range soIDs {
		if err := s.recalcOrderActuals(txCtx, soID); err != nil {
			return err
		}
	}
	return nil
}


// PushOutboundToReturn 销售出库单下推生成销售退货单草稿（自动带出可退量与原出库成本）。
func (s *Service) PushOutboundToReturn(ctx context.Context, outboundID uuid.UUID, returnType string, warehouseID *uuid.UUID) (*ReturnDTO, error) {
	var ob model.SalOutbound
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&ob, "id = ?", outboundID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售出库单不存在")
		}
		return nil, err
	}
	if ob.DocStatus != docstate.Approved {
		return nil, httpx.BadRequest("仅已审核销售出库单允许下推退货")
	}
	rt := strings.TrimSpace(returnType)
	if rt == "" {
		rt = salapi.ReturnTypeGood
	}
	whID := ob.WarehouseID
	if warehouseID != nil && *warehouseID != uuid.Nil {
		whID = *warehouseID
	}
	retItems := make([]ReturnItemReq, 0, len(ob.Items))
	for _, it := range ob.Items {
		rem := it.Qty.Sub(it.LinkedQty)
		if !rem.IsPositive() {
			continue
		}
		obID := ob.ID
		obItemID := it.ID
		retItems = append(retItems, ReturnItemReq{
			OutboundID:     &obID,
			OutboundItemID: &obItemID,
			SOID:           it.SOID,
			SOItemID:       it.SOItemID,
			ItemID:         it.ItemID,
			UnitID:         it.UnitID,
			Qty:            rem,
			WarehouseID:    whID,
			LocationID:     it.LocationID,
			BatchNo:        it.BatchNo,
			Price:          it.Price,
			TaxRate:        it.TaxRate,
			PriceWithTax:   it.PriceWithTax,
			CostUnitPrice:  it.CostUnitPrice,
			Remark:         it.Remark,
		})
	}
	if len(retItems) == 0 {
		return nil, httpx.BadRequest("该出库单无可退数量")
	}
	return s.CreateReturn(ctx, SaveReturnReq{
		BillDate:       time.Now().Truncate(24 * time.Hour),
		CustomerID:     ob.CustomerID,
		WarehouseID:    whID,
		ReturnType:     rt,
		OutboundID:     &ob.ID,
		OrderID:        ob.OrderID,
		CurrencyCode:   ob.CurrencyCode,
		ExchangeRate:   ob.ExchangeRate,
		TaxIncluded:    ob.TaxIncluded,
		IsQualityIssue: rt == salapi.ReturnTypeDefect,
		SourceChannel:  docstate.ChannelPush,
		Remark:         "由销售出库单 " + ob.BillNo + " 下推退货",
		Items:          retItems,
	})
}

func (s *Service) linkOutboundSources(txCtx context.Context, outboundID uuid.UUID, status string, items []model.SalOutboundItem) error {
	if s.bill == nil {
		return nil
	}
	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.SOID != nil && it.SOItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.SalOrder,
				SrcID:     *it.SOID,
				SrcLineID: *it.SOItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "sal_order_to_outbound",
			})
		}
	}
	if len(links) == 0 {
		return s.bill.UnlinkTarget(txCtx, billtype.SalOutbound, outboundID)
	}
	return s.bill.Link(txCtx, billtype.SalOutbound, outboundID, status, links)
}

func (s *Service) buildOutboundItems(ctx context.Context, hdrID, defaultWh uuid.UUID, taxIncluded bool, rate decimal.Decimal, reqs []OutboundItemReq) ([]model.SalOutboundItem, oppTotals, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	soItemIDs := make([]uuid.UUID, 0)
	for _, it := range reqs {
		itemIDs = append(itemIDs, it.ItemID)
		if it.SOItemID != nil && *it.SOItemID != uuid.Nil {
			soItemIDs = append(soItemIDs, *it.SOItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	// L5 脱敏角色（无 erp:field:sal_price 权限，如仓库主管/仓管员）保存出库单时，
	// 忽略前端回传的脱敏零价，强制从源销售订单行回填真实成交单价与税率。
	canEditPrice := mask.HasFieldPerm(ctx, mask.PermSalPrice, "S2")
	soPriceMap := make(map[uuid.UUID]model.SalOrderItem)
	if !canEditPrice && len(soItemIDs) > 0 {
		var soLines []model.SalOrderItem
		if err := pgdb.DB(ctx).Select("id, price, tax_rate, price_with_tax").Where("id IN ?", soItemIDs).Find(&soLines).Error; err == nil {
			for _, sl := range soLines {
				soPriceMap[sl.ID] = sl
			}
		}
	}
	items := make([]model.SalOutboundItem, 0, len(reqs))
	lineResults := make([]pricing.LineResult, 0, len(reqs))
	locPairs := make([]whLocPair, 0, len(reqs))
	totalQty := decimal.Zero
	for i, it := range reqs {
		baseQty, err := s.convertBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, oppTotals{}, err
		}
		var lineWhPtr *uuid.UUID
		if it.WarehouseID != uuid.Nil {
			id := it.WarehouseID
			lineWhPtr = &id
		}
		var itemDefaultWh *uuid.UUID
		if info, ok := itemMap[it.ItemID]; ok {
			itemDefaultWh = info.DefaultWhID
		}
		whID := resolveLineWarehouse(lineWhPtr, itemDefaultWh, defaultWh)
		if it.LocationID != nil && *it.LocationID != uuid.Nil {
			locPairs = append(locPairs, whLocPair{LineNo: i + 1, WhID: whID, LocID: *it.LocationID})
		}
		var linePoolID *uuid.UUID
		lineSerialCount := 0
		if s.inv != nil {
			var sErr error
			linePoolID, lineSerialCount, sErr = s.inv.SyncSerialPool(ctx, it.SerialPoolID, splitSerialNos(it.SerialNos))
			if sErr != nil {
				return nil, oppTotals{}, sErr
			}
		} else if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			pid := *it.SerialPoolID
			linePoolID = &pid
		}
		price, priceWithTax, taxRate := it.Price, it.PriceWithTax, it.TaxRate
		if !canEditPrice && it.SOItemID != nil {
			if sl, ok := soPriceMap[*it.SOItemID]; ok {
				price, priceWithTax, taxRate = sl.Price, sl.PriceWithTax, sl.TaxRate
			}
		}
		lr := calcPricingLine(it.Qty, price, priceWithTax, taxRate, decimal.Zero, taxIncluded, rate)
		lineResults = append(lineResults, lr)
		totalQty = totalQty.Add(it.Qty)
		items = append(items, model.SalOutboundItem{
			OutboundID:        hdrID,
			LineNo:            i + 1,
			SOID:              it.SOID,
			SOItemID:          it.SOItemID,
			ItemID:            it.ItemID,
			UnitID:            it.UnitID,
			Qty:               it.Qty,
			BaseQty:           baseQty,
			WarehouseID:       whID,
			LocationID:        it.LocationID,
			BatchNo:           strings.TrimSpace(it.BatchNo),
			SerialPoolID:      linePoolID,
			SerialCount:       lineSerialCount,
			Price:             lr.Price,
			TaxRate:           taxRate,
			PriceWithTax:      lr.PriceWithTax,
			Amount:            lr.Amount,
			TaxAmount:         lr.TaxAmount,
			AmountWithTax:     lr.AmountWithTax,
			BaseAmount:        lr.AmountLocal,
			BaseAmountWithTax: lr.AmountWithTaxLocal,
			Remark:            strings.TrimSpace(it.Remark),
		})
	}
	if err := s.validateLineLocations(ctx, locPairs); err != nil {
		return nil, oppTotals{}, err
	}
	if s.inv != nil {
		serialLines := make([]invapi.SerialLineRef, 0, len(items))
		for _, it := range items {
			serialLines = append(serialLines, invapi.SerialLineRef{
				LineNo:       it.LineNo,
				ItemID:       it.ItemID,
				SerialPoolID: it.SerialPoolID,
			})
		}
		if err := s.inv.CheckDuplicateSerialsAcrossLines(ctx, serialLines); err != nil {
			return nil, oppTotals{}, err
		}
	}
	return items, oppTotals{TotalQty: totalQty, DocResult: sumPricingLines(lineResults)}, nil
}

func validateOutboundReq(req SaveOutboundReq) error {
	if req.CustomerID == uuid.Nil {
		return httpx.BadRequest("客户不能为空")
	}
	if req.WarehouseID == uuid.Nil {
		return httpx.BadRequest("发货仓库不能为空")
	}
	if len(req.Items) == 0 {
		return httpx.BadRequest("销售出库单至少需要一条明细")
	}
	for i, it := range req.Items {
		if it.ItemID == uuid.Nil || !it.Qty.IsPositive() {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行物料与数量不能为空")
		}
	}
	return nil
}

func (s *Service) toOutboundDTO(ctx context.Context, hdr *model.SalOutbound, withItems bool) OutboundDTO {
	proj := docstate.Project(billtype.SalOutbound, docstate.Facts{
		DocStatus:  hdr.DocStatus,
		ExecStatus: hdr.ExecStatus,
	})
	dto := OutboundDTO{
		ID:                 hdr.ID,
		BillNo:             hdr.BillNo,
		BillDate:           hdr.BillDate,
		CustomerID:         hdr.CustomerID,
		WarehouseID:        hdr.WarehouseID,
		OrderID:            hdr.OrderID,
		CurrencyCode:       hdr.CurrencyCode,
		ExchangeRate:       hdr.ExchangeRate,
		TaxIncluded:        hdr.TaxIncluded,
		SourceChannel:      hdr.SourceChannel,
		DocStatus:          hdr.DocStatus,
		ExecStatus:         hdr.ExecStatus,
		Status:             string(proj.Status),
		StatusLabel:        proj.Label,
		StatusTag:          proj.Tag,
		PostSeq:            hdr.PostSeq,
		TotalQty:           hdr.TotalQty,
		TotalAmount:        decPtr(hdr.TotalAmount),
		TotalTaxAmount:     decPtr(hdr.TotalTaxAmount),
		TotalAmountWithTax: decPtr(hdr.TotalAmountWithTax),
		BaseAmount:         decPtr(hdr.BaseAmount),
		BaseAmountWithTax:  decPtr(hdr.BaseAmountWithTax),
		TotalCostAmount:    decPtr(hdr.TotalCostAmount),
		ActualProfit:       decPtr(hdr.ActualProfit),
		ActualMarginRate:   decPtr(hdr.ActualMarginRate),
		OnTimeDelivery:     hdr.OnTimeDelivery,
		Remark:             hdr.Remark,
		Version:            hdr.Version,
		ApprovedBy:         hdr.ApprovedBy,
		ApprovedAt:         hdr.ApprovedAt,
		CreatedAt:          hdr.CreatedAt,
	}
	if s.mdm != nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, hdr.CustomerID); err == nil && c != nil {
			dto.CustomerCode = c.Code
			dto.CustomerName = c.Name
		}
		if w, err := s.mdm.GetWarehouse(ctx, hdr.WarehouseID); err == nil && w != nil {
			dto.WarehouseName = w.WhName
		}
	}
	srcOrderID := hdr.OrderID
	if srcOrderID == nil && withItems {
		for _, it := range hdr.Items {
			if it.SOID != nil && *it.SOID != uuid.Nil {
				srcOrderID = it.SOID
				break
			}
		}
	}
	if srcOrderID != nil && *srcOrderID != uuid.Nil {
		var so struct{ BillNo string }
		if err := pgdb.DB(ctx).Model(&model.SalOrder{}).Select("bill_no").Where("id = ?", *srcOrderID).Take(&so).Error; err == nil {
			dto.OrderID = srcOrderID
			dto.OrderBillNo = so.BillNo
		}
	}
	if withItems && len(hdr.Items) > 0 {
		ids := make([]uuid.UUID, 0, len(hdr.Items))
		whIDs := make([]uuid.UUID, 0, len(hdr.Items))
		var poolIDs []uuid.UUID
		for _, it := range hdr.Items {
			ids = append(ids, it.ItemID)
			if it.WarehouseID != uuid.Nil {
				whIDs = append(whIDs, it.WarehouseID)
			}
			if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
				poolIDs = append(poolIDs, *it.SerialPoolID)
			}
		}
		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		var whMap map[uuid.UUID]mdmapi.WarehouseInfo
		if s.mdm != nil {
			itemMap, _ = s.mdm.GetItems(ctx, ids)
			if len(whIDs) > 0 {
				whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
			}
		}
		var poolSummaries map[uuid.UUID]invapi.SerialPoolSummary
		if s.inv != nil && len(poolIDs) > 0 {
			poolSummaries, _ = s.inv.GetSerialPoolSummaries(ctx, poolIDs)
		}
		dto.Items = make([]OutboundItemDTO, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			serialCount := it.SerialCount
			var serialPreview []string
			if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
				if sum, ok := poolSummaries[*it.SerialPoolID]; ok {
					serialCount = sum.Count
					serialPreview = sum.Preview
				}
			}
			line := OutboundItemDTO{
				ID:                it.ID,
				OutboundID:        it.OutboundID,
				LineNo:            it.LineNo,
				SOID:              it.SOID,
				SOItemID:          it.SOItemID,
				ItemID:            it.ItemID,
				UnitID:            it.UnitID,
				Qty:               it.Qty,
				BaseQty:           it.BaseQty,
				LinkedQty:         it.LinkedQty,
				ReturnedQty:       it.ReturnedQty,
				WarehouseID:       it.WarehouseID,
				WarehouseName:     whMap[it.WarehouseID].WhName,
				LocationID:        it.LocationID,
				BatchNo:           it.BatchNo,
				SerialPoolID:      it.SerialPoolID,
				SerialCount:       serialCount,
				SerialPreview:     serialPreview,
				Price:             decPtr(it.Price),
				TaxRate:           it.TaxRate,
				PriceWithTax:      decPtr(it.PriceWithTax),
				Amount:            decPtr(it.Amount),
				TaxAmount:         decPtr(it.TaxAmount),
				AmountWithTax:     decPtr(it.AmountWithTax),
				BaseAmount:        decPtr(it.BaseAmount),
				BaseAmountWithTax: decPtr(it.BaseAmountWithTax),
				CostUnitPrice:     decPtr(it.CostUnitPrice),
				CostAmount:        decPtr(it.CostAmount),
				LineProfit:        decPtr(it.LineProfit),
				OnTime:            it.OnTime,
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

// outboundSourceProvider 实现 billapi.SourceProvider（出库单被退货单反写）。
type outboundSourceProvider struct{}

func (p *outboundSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	var lines []model.SalOutboundItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", lineIDs).Find(&lines).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lines))
	for _, l := range lines {
		out[l.ID] = billapi.SourceLineInfo{SrcID: l.OutboundID, LineID: l.ID, LineNo: l.LineNo, ItemID: l.ItemID, UnitID: l.UnitID, Qty: l.Qty}
	}
	return out, nil
}

func (p *outboundSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	hdrIDs := make(map[uuid.UUID]struct{})
	for _, wb := range items {
		if err := pgdb.DB(txCtx).Model(&model.SalOutboundItem{}).Where("id = ?", wb.SrcLineID).Updates(map[string]any{
			"linked_qty":   wb.LinkedQty,
			"returned_qty": wb.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		hdrIDs[wb.SrcID] = struct{}{}
	}
	for hid := range hdrIDs {
		var lines []model.SalOutboundItem
		if err := pgdb.DB(txCtx).Where("outbound_id = ?", hid).Find(&lines).Error; err != nil {
			return err
		}
		qtys := make([]decimal.Decimal, len(lines))
		rets := make([]decimal.Decimal, len(lines))
		for i, l := range lines {
			qtys[i] = l.Qty
			rets[i] = l.ReturnedQty
		}
		if err := pgdb.DB(txCtx).Model(&model.SalOutbound{}).Where("id = ?", hid).
			Update("exec_status", computeExecStatus(qtys, rets)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *outboundSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var hdr model.SalOutbound
	if err := pgdb.DB(ctx).First(&hdr, "id = ?", billID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	// 出库单审核即过账，exec_status 仅记录退货回流进度，不参与统一状态（见 docs/供应链单据统一状态定义.md §4.5）
	proj := docstate.Project(billtype.SalOutbound, docstate.Facts{
		DocStatus: hdr.DocStatus,
	})
	return &billapi.DocSummary{
		BillType:      billtype.SalOutbound,
		BillID:        hdr.ID.String(),
		BillNo:        hdr.BillNo,
		DocStatus:     hdr.DocStatus,
		ExecStatus:    hdr.ExecStatus,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      hdr.BillDate.Format("2006-01-02"),
		AmountWithTax: hdr.TotalAmountWithTax.StringFixed(2),
		TotalQty:      hdr.TotalQty.String(),
		Remark:        hdr.Remark,
	}, nil
}
