package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 生产退料（mfg_return / mfg_return_item，docs/26 §5）
// 余料退库 / 来料不良退库，审核过账 inv.Post(in) 并冲减工单 actual_material_cost。
// ============================================================================

type ReturnQuery struct {
	BillNo    string
	OrderID   string
	DocStatus string
	Page      int
	PageSize  int
}

type ReturnItemReq struct {
	OrderBomID  *uuid.UUID      `json:"orderBomId"`
	ItemID      uuid.UUID       `json:"itemId" binding:"required"`
	UnitID      uuid.UUID       `json:"unitId"`
	Qty         decimal.Decimal `json:"qty" binding:"required"`
	WarehouseID uuid.UUID       `json:"warehouseId" binding:"required"`
	LocationID  *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	SerialNos    []string        `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Remark       string          `json:"remark"`
}

type SaveReturnReq struct {
	BillDate      time.Time       `json:"billDate"`
	OrderID       uuid.UUID       `json:"orderId" binding:"required"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	ReturnType    string          `json:"returnType"` // surplus | defect
	ReturnReason  string          `json:"returnReason"`
	SourceChannel string          `json:"sourceChannel"`
	Remark        string          `json:"remark"`
	Items         []ReturnItemReq `json:"items" binding:"required,min=1"`
}

type ReturnItemView struct {
	ID            uuid.UUID        `json:"id"`
	ReturnID      uuid.UUID        `json:"returnId"`
	LineNo        int              `json:"lineNo"`
	OrderID       uuid.UUID        `json:"orderId"`
	OrderBomID    *uuid.UUID       `json:"orderBomId,omitempty"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	TrackMode     string           `json:"trackMode,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	BaseQty       decimal.Decimal  `json:"baseQty"`
	WarehouseID   uuid.UUID        `json:"warehouseId"`
	WarehouseName string           `json:"warehouseName,omitempty"`
	LocationID    *uuid.UUID       `json:"locationId,omitempty"`
	BatchNo       string           `json:"batchNo"`
	SerialNos     []string         `json:"serialNos,omitempty"`
	SerialPoolID  *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount   int              `json:"serialCount"`
	SerialPreview []string         `json:"serialPreview,omitempty"`
	CostUnitPrice *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount    *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
}

type ReturnView struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	WarehouseID          *uuid.UUID       `json:"warehouseId,omitempty"`
	ReturnType           string           `json:"returnType"`
	ReturnReason         string           `json:"returnReason"`
	PlanTrackNo          string           `json:"planTrackNo"`
	DocStatus            string           `json:"docStatus"`
	PostSeq              int              `json:"postSeq"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark               string           `json:"remark"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type ReturnDetailResp struct {
	ReturnView
	auditmeta.Names
	UpdatedAt time.Time        `json:"updatedAt"`
	Items     []ReturnItemView `json:"items"`
}

func (s *Service) ListReturns(ctx context.Context, q ReturnQuery) ([]ReturnView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.MfgReturn{})
	if kw := strings.TrimSpace(q.BillNo); kw != "" {
		db = db.Where("bill_no ILIKE ? OR order_bill_no ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if q.OrderID != "" {
		if id, err := uuid.Parse(q.OrderID); err == nil {
			db = db.Where("order_id = ?", id)
		}
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.MfgReturn
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := s.enrichReturnViews(ctx, rows)
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetReturn(ctx context.Context, id uuid.UUID) (*ReturnDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.MfgReturn
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("生产退料单不存在")
		}
		return nil, err
	}
	var items []model.MfgReturnItem
	if err := db.Where("return_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	resp := &ReturnDetailResp{
		ReturnView: s.enrichReturnViews(ctx, []model.MfgReturn{head})[0],
		Names:      auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt:  head.UpdatedAt,
		Items:      s.enrichReturnItems(ctx, items),
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildReturnLines(
	ctx context.Context,
	order model.MfgOrder,
	req SaveReturnReq,
	bomByID map[uuid.UUID]model.MfgOrderBom,
) ([]model.MfgReturnItem, decimal.Decimal, error) {
	totalQty := decimal.Zero
	accumByBom := make(map[uuid.UUID]decimal.Decimal, len(bomByID))
	lines := make([]model.MfgReturnItem, 0, len(req.Items))
	for i, it := range req.Items {
		if !it.Qty.IsPositive() {
			return nil, decimal.Zero, httpx.BadRequest("退料数量必须大于 0")
		}
		if s.mdm != nil {
			if ok, err := s.mdm.AllowsWarehouse(ctx, it.WarehouseID); err == nil && !ok {
				return nil, decimal.Zero, httpx.Forbidden("无该退料仓库的操作权限")
			}
		}
		baseQty := it.Qty
		unitID := it.UnitID
		if s.mdm != nil && unitID != uuid.Nil {
			if q, err := s.mdm.ConvertUom(ctx, it.ItemID, unitID, it.Qty); err == nil && q.IsPositive() {
				baseQty = q
			}
		}
		if unitID == uuid.Nil && s.mdm != nil {
			if im, _ := s.mdm.GetItems(ctx, []uuid.UUID{it.ItemID}); im != nil {
				unitID = im[it.ItemID].BaseUnitID
			}
		}
		// 校验可退量 <= 已领量 - 已退量（支持同用料行拆多批累计校验）
		if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil {
			bom, ok := bomByID[*it.OrderBomID]
			if !ok {
				return nil, decimal.Zero, httpx.BadRequest(fmt.Sprintf("第 %d 行关联的工单用料行不存在或不属于当前生产订单", i+1))
			}
			if it.ItemID != bom.ChildItemID {
				return nil, decimal.Zero, httpx.BadRequest(fmt.Sprintf("第 %d 行子件物料与工单用料第 %d 行不一致，禁止更换物料", i+1, bom.LineNo))
			}
			if unitID != uuid.Nil && bom.UnitID != uuid.Nil && unitID != bom.UnitID {
				return nil, decimal.Zero, httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与工单用料第 %d 行不一致，禁止更换计量单位", i+1, bom.LineNo))
			}
			accum := accumByBom[*it.OrderBomID].Add(baseQty)
			returnable := bom.IssuedQty.Sub(bom.ReturnedQty)
			if accum.GreaterThan(returnable) {
				return nil, decimal.Zero, httpx.BadRequest("退料数量超过该用料行可退数量")
			}
			accumByBom[*it.OrderBomID] = accum
		} else if len(bomByID) > 0 {
			return nil, decimal.Zero, httpx.BadRequest(fmt.Sprintf("第 %d 行缺少工单用料行关联，生产退料单禁止追加无源明细行", i+1))
		}
		totalQty = totalQty.Add(baseQty)
		var lineSerialNos string
		var linePoolID *uuid.UUID
		lineSerialCnt := 0
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			pid := *it.SerialPoolID
			linePoolID = &pid
		} else if norm := normalizeSerialNos(it.SerialNos); len(norm) > 0 {
			lineSerialNos = strings.Join(norm, ",")
			lineSerialCnt = len(norm)
		}
		lines = append(lines, model.MfgReturnItem{
			LineNo:       i + 1,
			OrderID:      order.ID,
			OrderBomID:   it.OrderBomID,
			ItemID:       it.ItemID,
			UnitID:       unitID,
			Qty:          it.Qty,
			BaseQty:      baseQty,
			WarehouseID:  it.WarehouseID,
			LocationID:   it.LocationID,
			BatchNo:      strings.TrimSpace(it.BatchNo),
			SerialNos:    lineSerialNos,
			SerialPoolID: linePoolID,
			SerialCount:  lineSerialCnt,
			Remark:       strings.TrimSpace(it.Remark),
		})
	}
	if s.inv != nil {
		var poolIDs []uuid.UUID
		for _, ln := range lines {
			if ln.SerialPoolID != nil && *ln.SerialPoolID != uuid.Nil {
				poolIDs = append(poolIDs, *ln.SerialPoolID)
			}
		}
		if len(poolIDs) > 0 {
			sums, err := s.inv.GetSerialPoolSummaries(ctx, poolIDs)
			if err != nil {
				return nil, decimal.Zero, err
			}
			for i := range lines {
				if lines[i].SerialPoolID != nil {
					lines[i].SerialCount = sums[*lines[i].SerialPoolID].Count
				}
			}
		}
	}
	return lines, totalQty, nil
}

// normalizeSerialNos 去空格、去空值并去重，保证序列号与过账数量一致性校验可控。
func normalizeSerialNos(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		sn := strings.TrimSpace(item)
		if sn == "" {
			continue
		}
		if _, ok := seen[sn]; ok {
			continue
		}
		seen[sn] = struct{}{}
		out = append(out, sn)
	}
	return out
}

// splitSerialNos 将逗号分隔的序列号文本还原为切片。
func splitSerialNos(raw string) []string {
	return normalizeSerialNos(strings.Split(raw, ","))
}

func (s *Service) CreateReturn(ctx context.Context, req SaveReturnReq) (*ReturnDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("退料明细不能为空")
	}
	db := pgdb.DB(ctx)
	var order model.MfgOrder
	if err := db.Where("id = ?", req.OrderID).First(&order).Error; err != nil {
		return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
	}
	if order.Closed {
		return nil, httpx.BadRequest("关联生产订单已结案，禁止退料")
	}
	var boms []model.MfgOrderBom
	_ = db.Where("order_id = ?", order.ID).Find(&boms).Error
	bomByID := make(map[uuid.UUID]model.MfgOrderBom, len(boms))
	for _, b := range boms {
		bomByID[b.ID] = b
	}

	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	retType := strings.TrimSpace(req.ReturnType)
	if retType == "" {
		retType = model.ReturnTypeSurplus
	}
	srcChan := strings.TrimSpace(req.SourceChannel)
	if srcChan == "" {
		srcChan = docstate.ChannelManual
	}

	lines, totalQty, err := s.buildReturnLines(ctx, order, req, bomByID)
	if err != nil {
		return nil, err
	}

	billNo, err := s.nextCode(ctx, billtype.MfgReturn, "MRT")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	head := &model.MfgReturn{
		BillNo:        billNo,
		BillDate:      billDate,
		OrderID:       order.ID,
		OrderBillNo:   order.BillNo,
		WarehouseID:   req.WarehouseID,
		ReturnType:    retType,
		ReturnReason:  strings.TrimSpace(req.ReturnReason),
		PlanTrackNo:   order.PlanTrackNo,
		SourceChannel: srcChan,
		DocStatus:     docstate.Draft,
		TotalQty:      totalQty,
		Remark:        strings.TrimSpace(req.Remark),
		Version:       1,
	}
	head.CreatedBy = uid
	head.UpdatedBy = uid

	err = s.inTx(ctx, func(txCtx context.Context) error {
		tdb := pgdb.DB(txCtx)
		if err := tdb.Create(head).Error; err != nil {
			return err
		}
		for i := range lines {
			lines[i].ReturnID = head.ID
		}
		return tdb.Create(&lines).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, head.ID)
}

// UpdateReturn 编辑草稿/已驳回状态的生产退料单。
func (s *Service) UpdateReturn(ctx context.Context, id uuid.UUID, req SaveReturnReq) (*ReturnDetailResp, error) {
	if len(req.Items) == 0 {
		return nil, httpx.BadRequest("退料明细不能为空")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReturn
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产退料单不存在")
		}
		if !docstate.CanEdit(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgReturn, head.ID, "单据", "编辑"); err != nil {
			return err
		}
		var order model.MfgOrder
		if err := db.Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止编辑退料单")
		}
		var boms []model.MfgOrderBom
		_ = db.Where("order_id = ?", order.ID).Find(&boms).Error
		bomByID := make(map[uuid.UUID]model.MfgOrderBom, len(boms))
		for _, b := range boms {
			bomByID[b.ID] = b
		}

		lines, totalQty, err := s.buildReturnLines(txCtx, order, req, bomByID)
		if err != nil {
			return err
		}
		billDate := head.BillDate
		if !req.BillDate.IsZero() {
			billDate = req.BillDate
		}
		retType := strings.TrimSpace(req.ReturnType)
		if retType == "" {
			retType = head.ReturnType
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":     billDate,
			"warehouse_id":  req.WarehouseID,
			"return_type":   retType,
			"return_reason": strings.TrimSpace(req.ReturnReason),
			"total_qty":     totalQty,
			"remark":        strings.TrimSpace(req.Remark),
			"updated_by":    uid,
			"updated_at":    now,
			"version":       gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("return_id = ?", head.ID).Delete(&model.MfgReturnItem{}).Error; err != nil {
			return err
		}
		for i := range lines {
			lines[i].ReturnID = head.ID
		}
		return db.Create(&lines).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

func (s *Service) DeleteReturn(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReturn
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产退料单不存在")
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgReturn, head.ID, "单据", "删除"); err != nil {
			return err
		}
		if err := db.Delete(&head).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.MfgReturn, head.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// AuditReturn 审核过账生产退料单：inv.Post(in) 入库并冲减工单 actual_material_cost。
func (s *Service) AuditReturn(ctx context.Context, id uuid.UUID) (*ReturnDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReturn
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产退料单不存在")
		}
		if head.DocStatus != docstate.Draft && head.DocStatus != docstate.Pending {
			return httpx.BadRequest("当前状态不允许审核")
		}
		var order model.MfgOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if order.DocStatus != docstate.Approved {
			return httpx.BadRequest("关联生产订单未审核，禁止退料过账")
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止退料过账")
		}
		var items []model.MfgReturnItem
		if err := db.Where("return_id = ?", head.ID).Order("line_no ASC").Find(&items).Error; err != nil {
			return err
		}
		// 审核时重新校验可退量：草稿保存后上游领料可能已被反审核导致 issued_qty 减少
		accumByBom := make(map[uuid.UUID]decimal.Decimal)
		bomByID := make(map[uuid.UUID]model.MfgOrderBom)
		for _, it := range items {
			if it.OrderBomID == nil || *it.OrderBomID == uuid.Nil {
				continue
			}
			bom, ok := bomByID[*it.OrderBomID]
			if !ok {
				if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", *it.OrderBomID).First(&bom).Error; err != nil {
					return err
				}
				bomByID[bom.ID] = bom
			}
			accum := accumByBom[bom.ID].Add(it.BaseQty)
			if err := checkReturnableQty(bom, accum); err != nil {
				return err
			}
			accumByBom[bom.ID] = accum
		}

		postLines := make([]invapi.PostLine, 0, len(items))
		unitCostByLine := make(map[uuid.UUID]decimal.Decimal, len(items))
		for _, it := range items {
			if s.mdm != nil {
				if ok, err := s.mdm.AllowsWarehouse(txCtx, it.WarehouseID); err == nil && !ok {
					return httpx.Forbidden("无该退料仓库的操作权限")
				}
			}
			var uCost decimal.Decimal
			if s.inv != nil {
				if avg, err := s.inv.GetAvgCost(txCtx, it.WarehouseID, it.ItemID); err == nil && avg.IsPositive() {
					uCost = avg
				}
			}
			unitCostByLine[it.ID] = uCost
			locID := invapi.ZeroUUID
			if it.LocationID != nil {
				locID = *it.LocationID
			}
			postLines = append(postLines, invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   invapi.DirectionIn,
				WarehouseID: it.WarehouseID,
				LocationID:  locID,
				ItemID:      it.ItemID,
				BatchID:     invapi.ZeroUUID,
				BatchNo:     it.BatchNo,
				StockStatus: invapi.StockStatusNormal,
				Qty:         it.BaseQty,
				UnitCost:     uCost,
				Amount:       money.RoundAmount(it.BaseQty.Mul(uCost)),
				SerialNos:    splitSerialNos(it.SerialNos),
				SerialPoolID: mfgUUIDPtrVal(it.SerialPoolID),
				PlanTrackNo:  head.PlanTrackNo,
				Remark:      it.Remark,
			})
		}

		nextSeq := head.PostSeq + 1
		costByLine := make(map[uuid.UUID]invapi.LedgerResult, len(items))
		if s.inv != nil {
			ledgers, err := s.inv.Post(txCtx, invapi.PostCmd{
				BillType: billtype.MfgReturn,
				BillID:   head.ID,
				BillNo:   head.BillNo,
				BillDate: head.BillDate,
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

		totalCost := decimal.Zero
		totalTax := decimal.Zero
		totalCostWT := decimal.Zero
		now := time.Now()
		for _, it := range items {
			uCost := unitCostByLine[it.ID]
			amt := money.RoundAmount(it.BaseQty.Mul(uCost))
			taxRate := decimal.Zero
			uCostWT := uCost
			taxAmt := decimal.Zero
			amtWT := amt
			if lg, ok := costByLine[it.ID]; ok {
				uCost = lg.UnitCost
				amt = lg.Amount
				taxRate = lg.TaxRate
				uCostWT = lg.UnitCostWithTax
				taxAmt = lg.TaxAmount
				amtWT = lg.AmountWithTax
			}
			totalCost = totalCost.Add(amt)
			totalTax = totalTax.Add(taxAmt)
			totalCostWT = totalCostWT.Add(amtWT)
			_ = db.Model(&model.MfgReturnItem{}).Where("id = ?", it.ID).Updates(map[string]any{
				"cost_unit_price":          uCost,
				"cost_amount":              amt,
				"tax_rate":                 taxRate,
				"cost_unit_price_with_tax": uCostWT,
				"tax_amount":               taxAmt,
				"cost_amount_with_tax":     amtWT,
				"updated_at":               now,
			}).Error
			if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil {
				_ = db.Model(&model.MfgOrderBom{}).Where("id = ?", *it.OrderBomID).
					Update("returned_qty", gorm.Expr("returned_qty + ?", it.BaseQty)).Error
			}
		}

		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"doc_status":                 docstate.Approved,
			"post_seq":                   nextSeq,
			"total_cost_amount":          totalCost,
			"total_tax_amount":           money.RoundAmount(totalTax),
			"total_cost_amount_with_tax": money.RoundAmount(totalCostWT),
			"approved_by":                uid,
			"approved_at":       &now,
			"updated_by":        uid,
			"updated_at":        now,
			"version":           gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 冲减工单实际材料成本
		newMatCost := money.RoundAmount(order.ActualMaterialCost.Sub(totalCost))
		if newMatCost.IsNegative() {
			newMatCost = decimal.Zero
		}
		newTotalCost := money.RoundAmount(newMatCost.Add(order.ActualLaborCost).Add(order.ActualOverheadCost))
		if err := db.Model(&model.MfgOrder{}).Where("id = ?", order.ID).Updates(map[string]any{
			"actual_material_cost": newMatCost,
			"actual_total_cost":    newTotalCost,
			"updated_at":           now,
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.MfgReturn, head.ID, docstate.Approved); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

func (s *Service) UnauditReturn(ctx context.Context, id uuid.UUID) (*ReturnDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgReturn
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFound("生产退料单不存在")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的退料单允许反审核")
		}
		if err := s.assertNoActiveDownstream(txCtx, billtype.MfgReturn, head.ID, "单据", "反审核"); err != nil {
			return err
		}
		var order model.MfgOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", head.OrderID).First(&order).Error; err != nil {
			return err
		}
		if order.DocStatus != docstate.Approved {
			return httpx.BadRequest("关联生产订单未审核，禁止反审核退料单")
		}
		if order.Closed {
			return httpx.BadRequest("关联生产订单已结案，禁止反审核退料单")
		}
		if err := s.assertOrderNoApprovedReceipt(txCtx, order.ID, "反审核退料单"); err != nil {
			return err
		}
		var items []model.MfgReturnItem
		_ = db.Where("return_id = ?", head.ID).Find(&items).Error

		if s.inv != nil && head.PostSeq > 0 {
			if _, err := s.inv.Reverse(txCtx, billtype.MfgReturn, head.ID, head.PostSeq); err != nil {
				return err
			}
		}
		now := time.Now()
		for _, it := range items {
			if it.OrderBomID != nil && *it.OrderBomID != uuid.Nil {
				_ = db.Model(&model.MfgOrderBom{}).Where("id = ?", *it.OrderBomID).
					Update("returned_qty", gorm.Expr("GREATEST(0, returned_qty - ?)", it.BaseQty)).Error
			}
		}
		newMatCost := money.RoundAmount(order.ActualMaterialCost.Add(head.TotalCostAmount))
		newTotalCost := money.RoundAmount(newMatCost.Add(order.ActualLaborCost).Add(order.ActualOverheadCost))
		_ = db.Model(&model.MfgOrder{}).Where("id = ?", order.ID).Updates(map[string]any{
			"actual_material_cost": newMatCost,
			"actual_total_cost":    newTotalCost,
			"updated_at":           now,
		}).Error

		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"doc_status":        docstate.Draft,
			"total_cost_amount": decimal.Zero,
			"approved_by":       nil,
			"approved_at":       nil,
			"updated_by":        uid,
			"updated_at":        now,
			"version":           gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.Execute(txCtx, billtype.MfgReturn, head.ID, docstate.Draft); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetReturn(ctx, id)
}

func (s *Service) enrichReturnViews(ctx context.Context, rows []model.MfgReturn) []ReturnView {
	out := make([]ReturnView, 0, len(rows))
	if len(rows) == 0 {
		return out
	}
	ids := make([]uuid.UUID, 0, len(rows))
	orderIDSeen := make(map[uuid.UUID]struct{}, len(rows))
	orderIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.OrderID != uuid.Nil {
			if _, ok := orderIDSeen[r.OrderID]; !ok {
				orderIDSeen[r.OrderID] = struct{}{}
				orderIDs = append(orderIDs, r.OrderID)
			}
		}
	}
	ordersByID := s.loadOrdersByID(ctx, orderIDs)
	approvedReceiptOrders := s.approvedReceiptOrderSet(ctx, orderIDs)
	downstream := s.activeDownstreamSet(ctx, billtype.MfgReturn, ids)
	for _, r := range rows {
		v := toReturnView(r)
		if r.DocStatus == docstate.Approved {
			order, ok := ordersByID[r.OrderID]
			reason := ""
			switch {
			case downstream[r.ID]:
				reason = "存在未作废的下游单据，请先反审核或删除下游单据"
			case approvedReceiptOrders[r.OrderID]:
				reason = "关联工单已存在已审核完工入库单，请先反审核入库单"
			default:
				reason = orderUnauditBlockReason(order, ok)
			}
			v.CanUnaudit = reason == ""
			v.UnauditBlockedReason = reason
		}
		out = append(out, v)
	}
	return out
}

func toReturnView(r model.MfgReturn) ReturnView {
	return ReturnView{
		ID:              r.ID,
		BillNo:          r.BillNo,
		BillDate:        r.BillDate,
		OrderID:         r.OrderID,
		OrderBillNo:     r.OrderBillNo,
		WarehouseID:     r.WarehouseID,
		ReturnType:      r.ReturnType,
		ReturnReason:    r.ReturnReason,
		PlanTrackNo:     r.PlanTrackNo,
		DocStatus:       r.DocStatus,
		PostSeq:         r.PostSeq,
		TotalQty:        r.TotalQty,
		TotalCostAmount: decPtr(r.TotalCostAmount),
		Remark:          r.Remark,
		ApprovedAt:      r.ApprovedAt,
		CreatedAt:       r.CreatedAt,
	}
}

func (s *Service) enrichReturnItems(ctx context.Context, rows []model.MfgReturnItem) []ReturnItemView {
	itemIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
		whIDs = append(whIDs, r.WarehouseID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	var whMap map[uuid.UUID]mdmapi.WarehouseInfo
	if s.mdm != nil {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
	}
	var poolIDs []uuid.UUID
	for _, r := range rows {
		if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			poolIDs = append(poolIDs, *r.SerialPoolID)
		}
	}
	var poolSums map[uuid.UUID]invapi.SerialPoolSummary
	if s.inv != nil && len(poolIDs) > 0 {
		poolSums, _ = s.inv.GetSerialPoolSummaries(ctx, poolIDs)
	}
	out := make([]ReturnItemView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		sns := splitSerialNos(r.SerialNos)
		snCnt := r.SerialCount
		var snPreview []string
		if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			if sum, ok := poolSums[*r.SerialPoolID]; ok {
				snCnt = sum.Count
				snPreview = sum.Preview
			}
		} else if len(sns) > 0 {
			snCnt = len(sns)
			snPreview = mfgPreviewSerials(sns)
		}
		out = append(out, ReturnItemView{
			ID:            r.ID,
			ReturnID:      r.ReturnID,
			LineNo:        r.LineNo,
			OrderID:       r.OrderID,
			OrderBomID:    r.OrderBomID,
			ItemID:        r.ItemID,
			ItemCode:      it.ItemCode,
			ItemName:      it.ItemName,
			Spec:          it.Spec,
			TrackMode:     it.TrackMode,
			UnitID:        r.UnitID,
			UnitName:      it.BaseUnitName,
			Qty:           r.Qty,
			BaseQty:       r.BaseQty,
			WarehouseID:   r.WarehouseID,
			WarehouseName: whMap[r.WarehouseID].WhName,
			LocationID:    r.LocationID,
			BatchNo:       r.BatchNo,
			SerialNos:     sns,
			SerialPoolID:  r.SerialPoolID,
			SerialCount:   snCnt,
			SerialPreview: snPreview,
			CostUnitPrice: decPtr(r.CostUnitPrice),
			CostAmount:    decPtr(r.CostAmount),
			Remark:        r.Remark,
		})
	}
	return out
}
