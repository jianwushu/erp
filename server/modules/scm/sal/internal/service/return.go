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
// 销售退货单（sal_return）：良品入普通仓 / 不良品入不良品仓，按原出库成本 inv.Post(in) 冲回
// ============================================================================

type ReturnFilter struct {
	BillNo      string
	CustomerID  *uuid.UUID
	WarehouseID *uuid.UUID
	ReturnType  string
	DocStatus   string
	Status      string
	Page        int
	PageSize    int
}

type ReturnItemReq struct {
	OutboundID     *uuid.UUID      `json:"outboundId"`
	OutboundItemID *uuid.UUID      `json:"outboundItemId"`
	SOID           *uuid.UUID      `json:"soId"`
	SOItemID       *uuid.UUID      `json:"soItemId"`
	ItemID         uuid.UUID       `json:"itemId"`
	UnitID         uuid.UUID       `json:"unitId"`
	Qty            decimal.Decimal `json:"qty"`
	WarehouseID    uuid.UUID       `json:"warehouseId"`
	LocationID     *uuid.UUID      `json:"locationId"`
	BatchNo        string          `json:"batchNo"`
	SerialNos      string          `json:"serialNos"`
	SerialPoolID   *uuid.UUID      `json:"serialPoolId"`
	Price          decimal.Decimal `json:"price"`
	TaxRate        decimal.Decimal `json:"taxRate"`
	PriceWithTax   decimal.Decimal `json:"priceWithTax"`
	CostUnitPrice  decimal.Decimal `json:"costUnitPrice"`
	Remark         string          `json:"remark"`
}

type SaveReturnReq struct {
	BillDate       time.Time       `json:"billDate"`
	CustomerID     uuid.UUID       `json:"customerId"`
	WarehouseID    uuid.UUID       `json:"warehouseId"`
	ReturnType     string          `json:"returnType"` // good | defect
	OutboundID     *uuid.UUID      `json:"outboundId"`
	OrderID        *uuid.UUID      `json:"orderId"`
	CurrencyCode   string          `json:"currencyCode"`
	ExchangeRate   decimal.Decimal `json:"exchangeRate"`
	TaxIncluded    bool            `json:"taxIncluded"`
	ReturnReason   string          `json:"returnReason"`
	IsQualityIssue bool            `json:"isQualityIssue"`
	SourceChannel  string          `json:"sourceChannel"`
	Remark         string          `json:"remark"`
	Items          []ReturnItemReq `json:"items"`
}

type ReturnItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	ReturnID          uuid.UUID        `json:"returnId"`
	LineNo            int              `json:"lineNo"`
	OutboundID        *uuid.UUID       `json:"outboundId,omitempty"`
	OutboundItemID    *uuid.UUID       `json:"outboundItemId,omitempty"`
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
	WarehouseID       uuid.UUID        `json:"warehouseId"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	LocationID        *uuid.UUID       `json:"locationId,omitempty"`
	BatchNo           string           `json:"batchNo"`
	SerialNos         string           `json:"serialNos"`
	SerialPoolID      *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount       int              `json:"serialCount"`
	SerialPreview     []string         `json:"serialPreview,omitempty"`
	OutboundSerialNos []string         `json:"outboundSerialNos,omitempty"`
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
	Remark            string           `json:"remark"`
}

type ReturnDTO struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	CustomerID         uuid.UUID        `json:"customerId"`
	CustomerCode       string           `json:"customerCode,omitempty"`
	CustomerName       string           `json:"customerName,omitempty"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	WarehouseNames     []string         `json:"warehouseNames,omitempty"`
	ReturnType         string           `json:"returnType"`
	OutboundID         *uuid.UUID       `json:"outboundId,omitempty"`
	OutboundBillNo     string           `json:"outboundBillNo,omitempty"`
	OrderID            *uuid.UUID       `json:"orderId,omitempty"`
	OrderBillNo        string           `json:"orderBillNo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	ReturnReason       string           `json:"returnReason"`
	IsQualityIssue     bool             `json:"isQualityIssue"`
	SourceChannel      string           `json:"sourceChannel"`
	DocStatus          string           `json:"docStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	PostSeq            int              `json:"postSeq"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount         *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalCostAmount    *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedBy         *uuid.UUID       `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	auditmeta.Names
	Items              []ReturnItemDTO  `json:"items,omitempty"`
}

func (s *Service) ListReturns(ctx context.Context, f ReturnFilter) ([]ReturnDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.SalReturn{})
	var err error
	if q, err = s.applyMultiWarehouseScope(ctx, q, "sal_return", "sal_return_item", "return_id"); err != nil {
		return nil, 0, err
	}
	if kw := strings.TrimSpace(f.BillNo); kw != "" {
		q = q.Where("bill_no ILIKE ?", "%"+kw+"%")
	}
	if f.CustomerID != nil && *f.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *f.CustomerID)
	}
	if f.WarehouseID != nil && *f.WarehouseID != uuid.Nil {
		q = applyMultiWarehouseFilter(q, "sal_return", "sal_return_item", "return_id", *f.WarehouseID)
	}
	if rt := strings.TrimSpace(f.ReturnType); rt != "" {
		q = q.Where("return_type = ?", rt)
	}
	if st := strings.TrimSpace(f.DocStatus); st != "" {
		q = q.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalReturn, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		q = q.Where(cond)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalReturn
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	docWhMap, _ := loadDocWarehouseIDs(ctx, &model.SalReturnItem{}, "return_id", ids)
	allWhIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		allWhIDs = append(allWhIDs, r.WarehouseID)
		allWhIDs = append(allWhIDs, docWhMap[r.ID]...)
	}
	var whMap map[uuid.UUID]mdmapi.WarehouseInfo
	if s.mdm != nil && len(allWhIDs) > 0 {
		whMap, _ = s.mdm.GetWarehouses(ctx, allWhIDs)
	}
	out := make([]ReturnDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toReturnDTO(ctx, &r, false)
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

func (s *Service) GetReturn(ctx context.Context, id uuid.UUID) (*ReturnDTO, error) {
	var row model.SalReturn
	if err := pgdb.DB(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("line_no ASC")
	}).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售退货单不存在")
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
	dto := s.toReturnDTO(ctx, &row, true)
	dto.UpdatedAt = row.UpdatedAt
	dto.Names = auditmeta.ResolveNames(ctx, nil, row.CreatedBy, row.UpdatedBy, row.ApprovedBy)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

// validateReturnSourceConsistency 校验销售退货单与上游销售出库单的一致性（严格模式：锁定物料、计量单位与客户，禁止混入无源行）。
func (s *Service) validateReturnSourceConsistency(txCtx context.Context, headOutboundID *uuid.UUID, headCustomerID uuid.UUID, items []model.SalReturnItem) error {
	hasSource := headOutboundID != nil && *headOutboundID != uuid.Nil
	if !hasSource {
		for _, it := range items {
			if (it.OutboundID != nil && *it.OutboundID != uuid.Nil) || (it.OutboundItemID != nil && *it.OutboundItemID != uuid.Nil) {
				hasSource = true
				break
			}
		}
	}
	if !hasSource {
		return nil
	}

	outLineIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if it.OutboundItemID == nil || *it.OutboundItemID == uuid.Nil {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联销售出库行，关联源单的退货单禁止追加无源明细行", it.LineNo))
		}
		if _, ok := seen[*it.OutboundItemID]; !ok {
			seen[*it.OutboundItemID] = struct{}{}
			outLineIDs = append(outLineIDs, *it.OutboundItemID)
		}
	}

	db := pgdb.DB(txCtx)
	var outLines []model.SalOutboundItem
	if err := db.Where("id IN ?", outLineIDs).Find(&outLines).Error; err != nil {
		return err
	}
	outLineMap := make(map[uuid.UUID]model.SalOutboundItem, len(outLines))
	outIDs := make([]uuid.UUID, 0, len(outLines))
	seenOut := make(map[uuid.UUID]struct{}, len(outLines))
	for _, ol := range outLines {
		outLineMap[ol.ID] = ol
		if _, ok := seenOut[ol.OutboundID]; !ok {
			seenOut[ol.OutboundID] = struct{}{}
			outIDs = append(outIDs, ol.OutboundID)
		}
	}
	var outbounds []model.SalOutbound
	if len(outIDs) > 0 {
		if err := db.Select("id, customer_id").Where("id IN ?", outIDs).Find(&outbounds).Error; err != nil {
			return err
		}
	}
	outMap := make(map[uuid.UUID]model.SalOutbound, len(outbounds))
	for _, ob := range outbounds {
		outMap[ob.ID] = ob
	}

	for _, it := range items {
		ol, ok := outLineMap[*it.OutboundItemID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的原销售出库行不存在", it.LineNo))
		}
		if it.OutboundID != nil && *it.OutboundID != uuid.Nil && *it.OutboundID != ol.OutboundID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的销售出库单与出库行不匹配", it.LineNo))
		}
		if headOutboundID != nil && *headOutboundID != uuid.Nil && ol.OutboundID != *headOutboundID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的销售出库行不属于当前源销售出库单", it.LineNo))
		}
		if it.ItemID != ol.ItemID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与原销售出库单第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, ol.LineNo))
		}
		if it.UnitID != ol.UnitID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与原销售出库单第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, ol.LineNo))
		}
		if ob, ok := outMap[ol.OutboundID]; ok && headCustomerID != uuid.Nil && ob.CustomerID != headCustomerID {
			return httpx.BadRequest("退货单客户与关联销售出库单客户不一致，禁止修改客户")
		}
	}
	return nil
}

func (s *Service) CreateReturn(ctx context.Context, req SaveReturnReq) (*ReturnDTO, error) {
	if err := validateReturnReq(req); err != nil {
		return nil, err
	}
	if err := s.assertWarehouseAllowed(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.SalReturn, "SRT")
		if err != nil {
			return err
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = time.Now().Truncate(24 * time.Hour)
		}
		rt := strings.TrimSpace(req.ReturnType)
		if rt == "" {
			rt = salapi.ReturnTypeGood
		}
		channel := strings.TrimSpace(req.SourceChannel)
		if channel == "" {
			channel = docstate.ChannelManual
		}
		hdr := model.SalReturn{
			BillNo:         billNo,
			BillDate:       billDate,
			CustomerID:     req.CustomerID,
			WarehouseID:    req.WarehouseID,
			ReturnType:     rt,
			OutboundID:     req.OutboundID,
			OrderID:        req.OrderID,
			CurrencyCode:   cur,
			ExchangeRate:   rate,
			TaxIncluded:    req.TaxIncluded,
			ReturnReason:   strings.TrimSpace(req.ReturnReason),
			IsQualityIssue: req.IsQualityIssue,
			SourceChannel:  channel,
			DocStatus:      docstate.Draft,
			Remark:         strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		items, totals, totalCost, err := s.buildReturnItems(txCtx, hdr.ID, req.WarehouseID, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := s.validateReturnSourceConsistency(txCtx, hdr.OutboundID, hdr.CustomerID, items); err != nil {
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
			"total_cost_amount":     totalCost,
		}).Error; err != nil {
			return err
		}
		if err := s.linkReturnSources(txCtx, hdr.ID, hdr.DocStatus, items); err != nil {
			return err
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, createdID)
}

func (s *Service) UpdateReturn(ctx context.Context, id uuid.UUID, req SaveReturnReq) (*ReturnDTO, error) {
	if err := validateReturnReq(req); err != nil {
		return nil, err
	}
	if err := s.assertWarehouseAllowed(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalReturn
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售退货单不存在")
			}
			return err
		}
		if !docstate.CanEdit(hdr.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的销售退货单允许编辑")
		}
		if hdr.OutboundID != nil && *hdr.OutboundID != uuid.Nil {
			if req.OutboundID != nil && *req.OutboundID != *hdr.OutboundID {
				return httpx.BadRequest("已关联销售出库单的退货单禁止变更源销售出库单")
			}
		}
		cur, rate := s.resolveExchangeRate(txCtx, req.CurrencyCode, req.ExchangeRate)
		if err := pgdb.DB(txCtx).Where("return_id = ?", id).Delete(&model.SalReturnItem{}).Error; err != nil {
			return err
		}
		items, totals, totalCost, err := s.buildReturnItems(txCtx, id, req.WarehouseID, req.TaxIncluded, rate, req.Items)
		if err != nil {
			return err
		}
		if err := s.validateReturnSourceConsistency(txCtx, hdr.OutboundID, req.CustomerID, items); err != nil {
			return err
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
			"return_type":           req.ReturnType,
			"currency_code":         cur,
			"exchange_rate":         rate,
			"tax_included":          req.TaxIncluded,
			"return_reason":         strings.TrimSpace(req.ReturnReason),
			"is_quality_issue":      req.IsQualityIssue,
			"total_qty":             totals.TotalQty,
			"total_amount":          totals.Amount,
			"total_tax_amount":      totals.TaxAmount,
			"total_amount_with_tax": totals.AmountWithTax,
			"base_amount":           totals.AmountLocal,
			"base_amount_with_tax":  totals.AmountWithTaxLocal,
			"total_cost_amount":     totalCost,
			"remark":                strings.TrimSpace(req.Remark),
			"version":               hdr.Version + 1,
		}).Error; err != nil {
			return err
		}
		return s.linkReturnSources(txCtx, id, hdr.DocStatus, items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

func (s *Service) DeleteReturn(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalReturn
		if err := pgdb.DB(txCtx).Preload("Items").First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("销售退货单不存在")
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
			return httpx.BadRequest("已审核销售退货单不可删除，请先反审核")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.SalReturn, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("return_id = ?", id).Delete(&model.SalReturnItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

// AuditReturn 审核销售退货单：按原出库成本调 inv.Post(in) 入库冲回、反写原出库与订单、发 bill_outbox 冲减应收。
// AuditReturn 直审销售退货单（跳过审批流，需具备 sal:return:audit 权限）。
func (s *Service) AuditReturn(ctx context.Context, id uuid.UUID) (*ReturnDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法审核", nil)
	}
	if _, err := s.bill.Audit(ctx, billapi.ActionReq{
		BillType: billtype.SalReturn,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

// UnauditReturn 反审核销售退货单（同事务 inv.Reverse 冲销入库流水）。
func (s *Service) UnauditReturn(ctx context.Context, id uuid.UUID) (*ReturnDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.SalReturn,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

// onReturnApprove 销售退货单审核生效的同事务业务效果：按原出库成本 inv.Post(in) 入库冲回并重算订单实际额。
func (s *Service) onReturnApprove(txCtx context.Context, id uuid.UUID) error {
	var hdr model.SalReturn
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("line_no ASC") }).
		First(&hdr, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("销售退货单不存在")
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
	// 校验良品/不良品仓匹配提示：不良品退货优先入不良品仓
	if s.mdm != nil && hdr.ReturnType == salapi.ReturnTypeDefect {
		if wh, err := s.mdm.GetWarehouse(txCtx, hdr.WarehouseID); err == nil && wh != nil && wh.WhType != mdmapi.WhTypeDefect {
			return httpx.BadRequest("不良品退货必须入不良品仓（仓库类型应为 defect）")
		}
	}

	nextSeq := hdr.PostSeq + 1
	postLines := make([]invapi.PostLine, 0, len(hdr.Items))
	soIDs := make(map[uuid.UUID]struct{})
	for _, it := range hdr.Items {
		locID := invapi.ZeroUUID
		if it.LocationID != nil && *it.LocationID != uuid.Nil {
			locID = *it.LocationID
		}
		postLines = append(postLines, invapi.PostLine{
			BillLineID:   it.ID,
			Direction:    invapi.DirectionIn,
			WarehouseID:  it.WarehouseID,
			LocationID:   locID,
			ItemID:       it.ItemID,
			BatchID:      invapi.ZeroUUID,
			BatchNo:      it.BatchNo,
			StockStatus:  invapi.StockStatusNormal,
			Qty:          it.BaseQty,
			UnitCost:     it.CostUnitPrice,
			Amount:       it.CostAmount,
			SerialPoolID: uuidPtrValue(it.SerialPoolID),
			Remark:       it.Remark,
		})
		if it.SOID != nil && *it.SOID != uuid.Nil {
			soIDs[*it.SOID] = struct{}{}
		}
	}
	if s.inv != nil && len(postLines) > 0 {
		if _, err := s.inv.Post(txCtx, invapi.PostCmd{
			BillType: billtype.SalReturn,
			BillID:   hdr.ID,
			BillNo:   hdr.BillNo,
			BillDate: hdr.BillDate,
			PostSeq:  nextSeq,
			Lines:    postLines,
		}); err != nil {
			return err
		}
	}

	if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
		"post_seq": nextSeq,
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

// onReturnUnaudit 销售退货单反审核的同事务业务效果：inv.Reverse 冲销入库流水并重算订单实际额。
func (s *Service) onReturnUnaudit(txCtx context.Context, id uuid.UUID) error {
	var hdr model.SalReturn
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items").First(&hdr, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("销售退货单不存在")
		}
		return err
	}
	if s.inv != nil && hdr.PostSeq > 0 {
		if _, err := s.inv.Reverse(txCtx, billtype.SalReturn, hdr.ID, hdr.PostSeq); err != nil {
			return err
		}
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


func (s *Service) linkReturnSources(txCtx context.Context, returnID uuid.UUID, status string, items []model.SalReturnItem) error {
	if s.bill == nil {
		return nil
	}
	links := make([]billapi.LinkInput, 0)
	for _, it := range items {
		if it.OutboundID != nil && it.OutboundItemID != nil {
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.SalOutbound,
				SrcID:     *it.OutboundID,
				SrcLineID: *it.OutboundItemID,
				TgtLineID: it.ID,
				ItemID:    it.ItemID,
				UnitID:    it.UnitID,
				Qty:       it.Qty,
				RuleCode:  "sal_outbound_to_return",
			})
		}
	}
	if len(links) == 0 {
		return s.bill.UnlinkTarget(txCtx, billtype.SalReturn, returnID)
	}
	return s.bill.Link(txCtx, billtype.SalReturn, returnID, status, links)
}

func (s *Service) buildReturnItems(ctx context.Context, hdrID, defaultWh uuid.UUID, taxIncluded bool, rate decimal.Decimal, reqs []ReturnItemReq) ([]model.SalReturnItem, oppTotals, decimal.Decimal, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	obItemIDs := make([]uuid.UUID, 0)
	soItemIDs := make([]uuid.UUID, 0)
	for _, it := range reqs {
		itemIDs = append(itemIDs, it.ItemID)
		if it.OutboundItemID != nil && *it.OutboundItemID != uuid.Nil {
			obItemIDs = append(obItemIDs, *it.OutboundItemID)
		}
		if it.SOItemID != nil && *it.SOItemID != uuid.Nil {
			soItemIDs = append(soItemIDs, *it.SOItemID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	canEditPrice := mask.HasFieldPerm(ctx, mask.PermSalPrice, "S2")
	obPriceMap := make(map[uuid.UUID]model.SalOutboundItem)
	soPriceMap := make(map[uuid.UUID]model.SalOrderItem)
	if !canEditPrice {
		if len(obItemIDs) > 0 {
			var obLines []model.SalOutboundItem
			if err := pgdb.DB(ctx).Select("id, price, tax_rate, price_with_tax").Where("id IN ?", obItemIDs).Find(&obLines).Error; err == nil {
				for _, ol := range obLines {
					obPriceMap[ol.ID] = ol
				}
			}
		}
		if len(soItemIDs) > 0 {
			var soLines []model.SalOrderItem
			if err := pgdb.DB(ctx).Select("id, price, tax_rate, price_with_tax").Where("id IN ?", soItemIDs).Find(&soLines).Error; err == nil {
				for _, sl := range soLines {
					soPriceMap[sl.ID] = sl
				}
			}
		}
	}
	items := make([]model.SalReturnItem, 0, len(reqs))
	lineResults := make([]pricing.LineResult, 0, len(reqs))
	locPairs := make([]whLocPair, 0, len(reqs))
	totalQty := decimal.Zero
	totalCost := decimal.Zero

	for i, it := range reqs {
		baseQty, err := s.convertBaseQty(ctx, it.ItemID, it.UnitID, it.Qty)
		if err != nil {
			return nil, oppTotals{}, decimal.Zero, err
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
		price, priceWithTax, taxRate := it.Price, it.PriceWithTax, it.TaxRate
		if !canEditPrice {
			if it.OutboundItemID != nil {
				if ol, ok := obPriceMap[*it.OutboundItemID]; ok {
					price, priceWithTax, taxRate = ol.Price, ol.PriceWithTax, ol.TaxRate
				}
			}
			if it.SOItemID != nil && price.IsZero() && priceWithTax.IsZero() {
				if sl, ok := soPriceMap[*it.SOItemID]; ok {
					price, priceWithTax, taxRate = sl.Price, sl.PriceWithTax, sl.TaxRate
				}
			}
		}
		lr := calcPricingLine(it.Qty, price, priceWithTax, taxRate, decimal.Zero, taxIncluded, rate)
		lineResults = append(lineResults, lr)
		totalQty = totalQty.Add(it.Qty)

		// 优先取原出库行单位成本，其次手工传入，最后查库存均价
		unitCost := it.CostUnitPrice
		if !unitCost.IsPositive() && it.OutboundItemID != nil && *it.OutboundItemID != uuid.Nil {
			var obLine model.SalOutboundItem
			if err := pgdb.DB(ctx).Select("cost_unit_price").First(&obLine, "id = ?", *it.OutboundItemID).Error; err == nil {
				unitCost = obLine.CostUnitPrice
			}
		}
		if !unitCost.IsPositive() && s.inv != nil {
			if c, err := s.inv.GetAvgCost(ctx, whID, it.ItemID); err == nil {
				unitCost = c
			}
		}
		unitCost = money.RoundPrice(unitCost)
		costAmt := money.RoundAmount(baseQty.Mul(unitCost))
		totalCost = totalCost.Add(costAmt)

		var linePoolID *uuid.UUID
		lineSerialCount := 0
		if s.inv != nil {
			var sErr error
			linePoolID, lineSerialCount, sErr = s.inv.SyncSerialPool(ctx, it.SerialPoolID, splitSerialNos(it.SerialNos))
			if sErr != nil {
				return nil, oppTotals{}, decimal.Zero, sErr
			}
		} else if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			pid := *it.SerialPoolID
			linePoolID = &pid
		}

		items = append(items, model.SalReturnItem{
			ReturnID:          hdrID,
			LineNo:            i + 1,
			OutboundID:        it.OutboundID,
			OutboundItemID:    it.OutboundItemID,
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
			CostUnitPrice:     unitCost,
			CostAmount:        costAmt,
			Remark:            strings.TrimSpace(it.Remark),
		})
	}
	if err := s.validateLineLocations(ctx, locPairs); err != nil {
		return nil, oppTotals{}, decimal.Zero, err
	}
	return items, oppTotals{TotalQty: totalQty, DocResult: sumPricingLines(lineResults)}, totalCost, nil
}

func validateReturnReq(req SaveReturnReq) error {
	if req.CustomerID == uuid.Nil {
		return httpx.BadRequest("客户不能为空")
	}
	if req.WarehouseID == uuid.Nil {
		return httpx.BadRequest("退货入库仓库不能为空")
	}
	if len(req.Items) == 0 {
		return httpx.BadRequest("销售退货单至少需要一条明细")
	}
	for i, it := range req.Items {
		if it.ItemID == uuid.Nil || !it.Qty.IsPositive() {
			return httpx.BadRequest("第 " + decimal.NewFromInt(int64(i+1)).String() + " 行物料与数量不能为空")
		}
	}
	return nil
}

func (s *Service) toReturnDTO(ctx context.Context, hdr *model.SalReturn, withItems bool) ReturnDTO {
	proj := docstate.Project(billtype.SalReturn, docstate.Facts{DocStatus: hdr.DocStatus})
	dto := ReturnDTO{
		ID:                 hdr.ID,
		BillNo:             hdr.BillNo,
		BillDate:           hdr.BillDate,
		CustomerID:         hdr.CustomerID,
		WarehouseID:        hdr.WarehouseID,
		ReturnType:         hdr.ReturnType,
		OutboundID:         hdr.OutboundID,
		OrderID:            hdr.OrderID,
		CurrencyCode:       hdr.CurrencyCode,
		ExchangeRate:       hdr.ExchangeRate,
		TaxIncluded:        hdr.TaxIncluded,
		ReturnReason:       hdr.ReturnReason,
		IsQualityIssue:     hdr.IsQualityIssue,
		SourceChannel:      hdr.SourceChannel,
		DocStatus:          hdr.DocStatus,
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
	srcOutID := hdr.OutboundID
	if srcOutID == nil && withItems {
		for _, it := range hdr.Items {
			if it.OutboundID != nil && *it.OutboundID != uuid.Nil {
				srcOutID = it.OutboundID
				break
			}
		}
	}
	if srcOutID != nil && *srcOutID != uuid.Nil {
		var ob struct{ BillNo string }
		if err := pgdb.DB(ctx).Model(&model.SalOutbound{}).Select("bill_no").Where("id = ?", *srcOutID).Take(&ob).Error; err == nil {
			dto.OutboundID = srcOutID
			dto.OutboundBillNo = ob.BillNo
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
		// 批量查询来源出库单行已发序列号（供前端销售退货一键勾选）
		outboundSerialMap := make(map[uuid.UUID][]string)
		var outItemIDs []uuid.UUID
		for _, it := range hdr.Items {
			if it.OutboundItemID != nil && *it.OutboundItemID != uuid.Nil {
				outItemIDs = append(outItemIDs, *it.OutboundItemID)
			}
		}
		if len(outItemIDs) > 0 {
			var outItems []struct {
				ID           uuid.UUID  `gorm:"column:id"`
				SerialPoolID *uuid.UUID `gorm:"column:serial_pool_id"`
			}
			if err := pgdb.DB(ctx).Model(&model.SalOutboundItem{}).
				Select("id, serial_pool_id").
				Where("id IN ?", outItemIDs).
				Find(&outItems).Error; err == nil && len(outItems) > 0 {
				var outPoolIDs []uuid.UUID
				for _, oi := range outItems {
					if oi.SerialPoolID != nil && *oi.SerialPoolID != uuid.Nil {
						outPoolIDs = append(outPoolIDs, *oi.SerialPoolID)
					}
				}
				var outPoolMap map[uuid.UUID][]string
				if s.inv != nil && len(outPoolIDs) > 0 {
					outPoolMap, _ = s.inv.ListSerialPoolValues(ctx, outPoolIDs, 500)
				}
				for _, oi := range outItems {
					if oi.SerialPoolID != nil && *oi.SerialPoolID != uuid.Nil {
						if sns := outPoolMap[*oi.SerialPoolID]; len(sns) > 0 {
							outboundSerialMap[oi.ID] = sns
						}
					}
				}
			}
		}
		dto.Items = make([]ReturnItemDTO, 0, len(hdr.Items))
		for _, it := range hdr.Items {
			serialCount := it.SerialCount
			var serialPreview []string
			if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
				if sum, ok := poolSummaries[*it.SerialPoolID]; ok {
					serialCount = sum.Count
					serialPreview = sum.Preview
				}
			}
			var outSerials []string
			if it.OutboundItemID != nil && *it.OutboundItemID != uuid.Nil {
				outSerials = outboundSerialMap[*it.OutboundItemID]
			}
			line := ReturnItemDTO{
				ID:                it.ID,
				ReturnID:          it.ReturnID,
				LineNo:            it.LineNo,
				OutboundID:        it.OutboundID,
				OutboundItemID:    it.OutboundItemID,
				SOID:              it.SOID,
				SOItemID:          it.SOItemID,
				ItemID:            it.ItemID,
				UnitID:            it.UnitID,
				Qty:               it.Qty,
				BaseQty:           it.BaseQty,
				WarehouseID:       it.WarehouseID,
				WarehouseName:     whMap[it.WarehouseID].WhName,
				LocationID:        it.LocationID,
				BatchNo:           it.BatchNo,
				SerialPoolID:      it.SerialPoolID,
				SerialCount:       serialCount,
				SerialPreview:     serialPreview,
				OutboundSerialNos: outSerials,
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
