package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BatchPushSourceAlloc 单条下游明细行对应的一个源单行分摊量（支持 N:1 合并行精确溯源与反审核撤销）。
type BatchPushSourceAlloc struct {
	SrcID     uuid.UUID       `json:"srcId" binding:"required"`
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty" binding:"required"`
}

// BatchPushLineReq 手动拆合单工作台提交的单条目标单明细行。
type BatchPushLineReq struct {
	ItemID       uuid.UUID              `json:"itemId"`
	UnitID       uuid.UUID              `json:"unitId"`
	Qty          decimal.Decimal        `json:"qty"`
	Price        decimal.Decimal        `json:"price"`
	TaxRate      decimal.Decimal        `json:"taxRate"`
	PriceWithTax decimal.Decimal        `json:"priceWithTax"`
	WarehouseID  *uuid.UUID             `json:"warehouseId"`
	ExpectedDate *time.Time             `json:"expectedDate"`
	BatchNo      string                 `json:"batchNo"`
	Remark       string                 `json:"remark"`
	Sources      []BatchPushSourceAlloc `json:"sources" binding:"required,min=1"`
}

// BatchPushTargetReq 手动拆合单工作台提交的单张目标单草稿。
type BatchPushTargetReq struct {
	SupplierID   *uuid.UUID         `json:"supplierId"`
	WarehouseID  *uuid.UUID         `json:"warehouseId"`
	BillDate     *time.Time         `json:"billDate"`
	ExpectedDate *time.Time         `json:"expectedDate"`
	Remark       string             `json:"remark"`
	Items        []BatchPushLineReq `json:"items" binding:"required,min=1"`
}

// BatchPushReq 批量拆合单下推请求（支持 1 对 1、1 拆 N、N 合 1 及混合拆合单，单事务原子执行）。
type BatchPushReq struct {
	Targets []BatchPushTargetReq `json:"targets" binding:"required,min=1"`
}

// BatchPushBillSummary 单张生成的下游草稿单摘要。
type BatchPushBillSummary struct {
	ID          uuid.UUID       `json:"id"`
	BillNo      string          `json:"billNo"`
	DocStatus   string          `json:"docStatus"`
	SupplierID  *uuid.UUID      `json:"supplierId,omitempty"`
	WarehouseID *uuid.UUID      `json:"warehouseId,omitempty"`
	LineCount   int             `json:"lineCount"`
	TotalQty    decimal.Decimal `json:"totalQty"`
}

// BatchPushResp 批量拆合单响应。
type BatchPushResp struct {
	Bills []BatchPushBillSummary `json:"bills"`
}

func sumBatchSourceQty(sources []BatchPushSourceAlloc) (decimal.Decimal, error) {
	if len(sources) == 0 {
		return decimal.Zero, httpx.BadRequest("明细行缺少来源单据分配记录")
	}
	total := decimal.Zero
	seen := make(map[uuid.UUID]struct{}, len(sources))
	for _, src := range sources {
		if src.SrcID == uuid.Nil || src.SrcLineID == uuid.Nil {
			return decimal.Zero, httpx.BadRequest("来源单据 ID 与来源行 ID 不能为空")
		}
		if !src.Qty.IsPositive() {
			return decimal.Zero, httpx.BadRequest("来源行分摊数量必须大于 0")
		}
		if _, dup := seen[src.SrcLineID]; dup {
			return decimal.Zero, httpx.BadRequest("同一明细行内存在重复的来源单据行")
		}
		seen[src.SrcLineID] = struct{}{}
		total = total.Add(src.Qty)
	}
	return total, nil
}

func mergeBatchSourcesLinks(srcType, ruleCode string, tgtLineID, itemID, unitID uuid.UUID, sources []BatchPushSourceAlloc) []billapi.LinkInput {
	links := make([]billapi.LinkInput, 0, len(sources))
	for _, src := range sources {
		links = append(links, billapi.LinkInput{
			SrcType:   srcType,
			SrcID:     src.SrcID,
			SrcLineID: src.SrcLineID,
			TgtLineID: tgtLineID,
			ItemID:    itemID,
			UnitID:    unitID,
			Qty:       src.Qty,
			RuleCode:  ruleCode,
		})
	}
	return links
}

func distinctSourceIDs(targets []BatchPushTargetReq) ([]uuid.UUID, []uuid.UUID) {
	docSet := make(map[uuid.UUID]struct{})
	lineSet := make(map[uuid.UUID]struct{})
	docIDs := make([]uuid.UUID, 0)
	lineIDs := make([]uuid.UUID, 0)
	for _, t := range targets {
		for _, it := range t.Items {
			for _, src := range it.Sources {
				if src.SrcID != uuid.Nil {
					if _, ok := docSet[src.SrcID]; !ok {
						docSet[src.SrcID] = struct{}{}
						docIDs = append(docIDs, src.SrcID)
					}
				}
				if src.SrcLineID != uuid.Nil {
					if _, ok := lineSet[src.SrcLineID]; !ok {
						lineSet[src.SrcLineID] = struct{}{}
						lineIDs = append(lineIDs, src.SrcLineID)
					}
				}
			}
		}
	}
	return docIDs, lineIDs
}

// BatchPushRequisitionsToOrders 前台手动拆合单：由 1~N 张已审核采购申请生成 1~M 张采购订单草稿（单事务原子性 + N:1 bill_link）。
func (s *Service) BatchPushRequisitionsToOrders(ctx context.Context, req BatchPushReq) (*BatchPushResp, error) {
	if len(req.Targets) == 0 {
		return nil, httpx.BadRequest("目标采购订单列表不能为空")
	}
	docIDs, lineIDs := distinctSourceIDs(req.Targets)
	if len(docIDs) == 0 || len(lineIDs) == 0 {
		return nil, httpx.BadRequest("缺少来源采购申请明细行")
	}

	resp := &BatchPushResp{Bills: make([]BatchPushBillSummary, 0, len(req.Targets))}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var prs []model.PurRequisition
		if err := applyDataScope(txCtx, db, "dept_id", "applicant_id").Where("id IN ?", docIDs).Find(&prs).Error; err != nil {
			return err
		}
		prMap := make(map[uuid.UUID]model.PurRequisition, len(prs))
		for _, pr := range prs {
			if pr.DocStatus != docstate.Approved || pr.Closed {
				return httpx.BadRequest(fmt.Sprintf("采购申请 %s 未审核或已关闭，禁止下推", pr.BillNo))
			}
			prMap[pr.ID] = pr
		}
		if len(prMap) != len(docIDs) {
			return httpx.BadRequest("部分来源采购申请不存在或无权限访问")
		}

		var prItems []model.PurRequisitionItem
		if err := db.Where("id IN ?", lineIDs).Find(&prItems).Error; err != nil {
			return err
		}
		prItemMap := make(map[uuid.UUID]model.PurRequisitionItem, len(prItems))
		for _, pi := range prItems {
			if pi.Closed {
				return httpx.BadRequest("包含已关闭的采购申请明细行，禁止下推")
			}
			prItemMap[pi.ID] = pi
		}
		if len(prItemMap) != len(lineIDs) {
			return httpx.BadRequest("部分来源采购申请明细行不存在")
		}

		buyerID := currentUserID(txCtx)
		var deptID *uuid.UUID
		if buyerID != nil {
			deptID = auditmeta.UserDeptID(txCtx, *buyerID)
		}
		taxIncluded := true
		if s.bill != nil {
			taxIncluded = s.bill.GetBool(txCtx, "bill.price.tax_included", true)
		}

		for idx, tgt := range req.Targets {
			if tgt.SupplierID == nil || *tgt.SupplierID == uuid.Nil {
				return httpx.BadRequest(fmt.Sprintf("目标采购订单 #%d 未指定供应商", idx+1))
			}
			if _, err := s.validateSupplierActive(txCtx, *tgt.SupplierID); err != nil {
				return err
			}
			billDate := time.Now().Truncate(24 * time.Hour)
			if tgt.BillDate != nil && !tgt.BillDate.IsZero() {
				billDate = tgt.BillDate.Truncate(24 * time.Hour)
			}

			orderItemReqs := make([]OrderItemReq, 0, len(tgt.Items))
			lineSources := make([][]BatchPushSourceAlloc, 0, len(tgt.Items))
			srcDocSet := make(map[uuid.UUID]struct{})
			var firstPR *model.PurRequisition

			for _, ln := range tgt.Items {
				sumQty, err := sumBatchSourceQty(ln.Sources)
				if err != nil {
					return err
				}
				var baseItemID, baseUnitID uuid.UUID
				var fallbackPrice, fallbackPriceWithTax, fallbackTaxRate decimal.Decimal
				var fallbackReqDate *time.Time
				var fallbackRemark string

				for si, sa := range ln.Sources {
					pi, ok := prItemMap[sa.SrcLineID]
					if !ok || pi.RequisitionID != sa.SrcID {
						return httpx.BadRequest("来源采购申请行与单据不匹配")
					}
					pr := prMap[sa.SrcID]
					srcDocSet[pr.ID] = struct{}{}
					if firstPR == nil {
						prCopy := pr
						firstPR = &prCopy
					}
					if si == 0 {
						baseItemID = pi.ItemID
						baseUnitID = pi.UnitID
						fallbackPrice = pi.EstPrice
						fallbackPriceWithTax = pi.EstPriceWithTax
						fallbackTaxRate = pi.TaxRate
						fallbackReqDate = pi.RequiredDate
						fallbackRemark = pi.Remark
					} else if pi.ItemID != baseItemID || pi.UnitID != baseUnitID {
						return httpx.BadRequest("同一合并明细行内的来源物料与计量单位必须一致")
					}
				}

				price := ln.Price
				priceWithTax := ln.PriceWithTax
				taxRate := ln.TaxRate
				if price.IsZero() && priceWithTax.IsZero() {
					price = fallbackPrice
					priceWithTax = fallbackPriceWithTax
				}
				if taxRate.IsZero() {
					taxRate = fallbackTaxRate
				}
				expectedDate := ln.ExpectedDate
				if expectedDate == nil {
					expectedDate = fallbackReqDate
				}
				remark := strings.TrimSpace(ln.Remark)
				if remark == "" {
					remark = fallbackRemark
				}
				lineWh := cleanOptUUID(ln.WarehouseID)
				if lineWh == nil {
					lineWh = cleanOptUUID(tgt.WarehouseID)
				}

				itemReq := OrderItemReq{
					ItemID:       baseItemID,
					UnitID:       baseUnitID,
					Qty:          sumQty,
					Price:        price,
					TaxRate:      taxRate,
					PriceWithTax: priceWithTax,
					ExpectedDate: expectedDate,
					WarehouseID:  lineWh,
					SrcType:      billtype.PurRequisition,
					Remark:       remark,
				}
				if len(ln.Sources) == 1 {
					sid := ln.Sources[0].SrcID
					slid := ln.Sources[0].SrcLineID
					itemReq.SrcID = &sid
					itemReq.SrcLineID = &slid
				}
				orderItemReqs = append(orderItemReqs, itemReq)
				lineSources = append(lineSources, ln.Sources)
			}

			billNo, err := s.nextCode(txCtx, billtype.PurOrder, "PO")
			if err != nil {
				return err
			}
			var sourcePrID *uuid.UUID
			if len(srcDocSet) == 1 && firstPR != nil {
				id := firstPR.ID
				sourcePrID = &id
			}
			var reqID, reqDeptID *uuid.UUID
			if firstPR != nil {
				reqID = firstPR.ApplicantID
				if reqID == nil {
					reqID = firstPR.CreatedBy
				}
				reqDeptID = firstPR.DeptID
			}
			remark := strings.TrimSpace(tgt.Remark)
			if remark == "" && firstPR != nil {
				if len(srcDocSet) == 1 {
					remark = "由采购申请 " + firstPR.BillNo + " 下推生成"
				} else {
					remark = fmt.Sprintf("由 %d 张采购申请合并下推生成", len(srcDocSet))
				}
			}

			head := model.PurOrder{
				BillNo:          billNo,
				BillDate:        billDate,
				SupplierID:      *tgt.SupplierID,
				BuyerID:         buyerID,
				DeptID:          deptID,
				RequesterID:     reqID,
				RequesterDeptID: reqDeptID,
				WarehouseID:     cleanOptUUID(tgt.WarehouseID),
				CurrencyCode:    "CNY",
				ExchangeRate:    decimal.NewFromInt(1),
				TaxIncluded:     taxIncluded,
				ExpectedDate:    tgt.ExpectedDate,
				SourcePrID:      sourcePrID,
				SourceChannel:   docstate.ChannelPush,
				DocStatus:       docstate.Draft,
				ExecStatus:      docstate.ExecNone,
				ExtraFee:        decimal.Zero,
				Remark:          remark,
				Version:         1,
			}
			head.ID = pgdb.NewID()

			items, totalQty, totals, err := s.buildOrderItems(txCtx, head.ID, head.SupplierID, head.BillDate, taxIncluded, head.ExchangeRate, head.WarehouseID, head.ExpectedDate, orderItemReqs)
			if err != nil {
				return err
			}
			head.TotalQty = totalQty
			head.TotalAmount = totals.Amount
			head.TotalTaxAmount = totals.TaxAmount
			head.TotalAmountWithTax = totals.AmountWithTax
			head.BaseAmount = totals.AmountLocal
			head.BaseAmountWithTax = totals.AmountWithTaxLocal

			if err := db.Create(&head).Error; err != nil {
				return err
			}
			if err := db.Create(&items).Error; err != nil {
				return err
			}

			links := make([]billapi.LinkInput, 0, len(items))
			for i, it := range items {
				links = append(links, mergeBatchSourcesLinks(billtype.PurRequisition, "pur_req_to_po", it.ID, it.ItemID, it.UnitID, lineSources[i])...)
			}
			if len(links) > 0 && s.bill != nil {
				if err := s.bill.Link(txCtx, billtype.PurOrder, head.ID, head.DocStatus, links); err != nil {
					return err
				}
			}

			supID := head.SupplierID
			resp.Bills = append(resp.Bills, BatchPushBillSummary{
				ID:          head.ID,
				BillNo:      head.BillNo,
				DocStatus:   head.DocStatus,
				SupplierID:  &supID,
				WarehouseID: head.WarehouseID,
				LineCount:   len(items),
				TotalQty:    head.TotalQty,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// BatchPushOrdersToReceives 前台手动拆合单：由 1~N 张同供应商采购订单生成 1~M 张采购收料单草稿。
func (s *Service) BatchPushOrdersToReceives(ctx context.Context, req BatchPushReq) (*BatchPushResp, error) {
	if len(req.Targets) == 0 {
		return nil, httpx.BadRequest("目标采购收料单列表不能为空")
	}
	docIDs, lineIDs := distinctSourceIDs(req.Targets)
	if len(docIDs) == 0 || len(lineIDs) == 0 {
		return nil, httpx.BadRequest("缺少来源采购订单明细行")
	}

	resp := &BatchPushResp{Bills: make([]BatchPushBillSummary, 0, len(req.Targets))}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var pos []model.PurOrder
		if err := applyDataScope(txCtx, db, "dept_id", "buyer_id").Where("id IN ?", docIDs).Find(&pos).Error; err != nil {
			return err
		}
		poMap := make(map[uuid.UUID]model.PurOrder, len(pos))
		for _, po := range pos {
			if po.DocStatus != docstate.Approved || po.Closed {
				return httpx.BadRequest(fmt.Sprintf("采购订单 %s 未审核或已关闭，禁止下推", po.BillNo))
			}
			poMap[po.ID] = po
		}
		if len(poMap) != len(docIDs) {
			return httpx.BadRequest("部分来源采购订单不存在或无权限访问")
		}

		var poItems []model.PurOrderItem
		if err := db.Where("id IN ?", lineIDs).Find(&poItems).Error; err != nil {
			return err
		}
		poItemMap := make(map[uuid.UUID]model.PurOrderItem, len(poItems))
		itemIDs := make([]uuid.UUID, 0, len(poItems))
		for _, pi := range poItems {
			if pi.Closed {
				return httpx.BadRequest("包含已关闭的采购订单明细行，禁止下推")
			}
			poItemMap[pi.ID] = pi
			itemIDs = append(itemIDs, pi.ItemID)
		}
		if len(poItemMap) != len(lineIDs) {
			return httpx.BadRequest("部分来源采购订单明细行不存在")
		}

		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil && len(itemIDs) > 0 {
			itemMap, _ = s.mdm.GetItems(txCtx, itemIDs)
		}

		for idx, tgt := range req.Targets {
			var targetSupID uuid.UUID
			var firstPO *model.PurOrder
			srcDocSet := make(map[uuid.UUID]struct{})
			receiveItemReqs := make([]ReceiveItemReq, 0, len(tgt.Items))
			lineSources := make([][]BatchPushSourceAlloc, 0, len(tgt.Items))

			for _, ln := range tgt.Items {
				sumQty, err := sumBatchSourceQty(ln.Sources)
				if err != nil {
					return err
				}
				var baseItemID, baseUnitID uuid.UUID
				var fallbackPrice, fallbackPriceWithTax, fallbackTaxRate decimal.Decimal
				var fallbackWh *uuid.UUID
				var fallbackRemark string

				for si, sa := range ln.Sources {
					pi, ok := poItemMap[sa.SrcLineID]
					if !ok || pi.OrderID != sa.SrcID {
						return httpx.BadRequest("来源采购订单行与单据不匹配")
					}
					po := poMap[sa.SrcID]
					if targetSupID == uuid.Nil {
						targetSupID = po.SupplierID
					} else if po.SupplierID != targetSupID {
						return httpx.BadRequest(fmt.Sprintf("目标收料单 #%d 包含不同供应商的采购订单，禁止合并", idx+1))
					}
					srcDocSet[po.ID] = struct{}{}
					if firstPO == nil {
						poCopy := po
						firstPO = &poCopy
					}
					if si == 0 {
						baseItemID = pi.ItemID
						baseUnitID = pi.UnitID
						fallbackPrice = pi.Price
						fallbackPriceWithTax = pi.PriceWithTax
						fallbackTaxRate = pi.TaxRate
						fallbackWh = pi.WarehouseID
						fallbackRemark = pi.Remark
					} else if pi.ItemID != baseItemID || pi.UnitID != baseUnitID {
						return httpx.BadRequest("同一合并明细行内的来源物料与计量单位必须一致")
					}
				}

				needStock := true
				if info, ok := itemMap[baseItemID]; ok {
					needStock = info.NeedStock
				}
				lineWh := cleanOptUUID(ln.WarehouseID)
				if lineWh == nil && needStock {
					lineWh = cleanOptUUID(tgt.WarehouseID)
					if lineWh == nil {
						lineWh = fallbackWh
					}
					if lineWh == nil && firstPO != nil {
						lineWh = firstPO.WarehouseID
					}
				}
				price := ln.Price
				priceWithTax := ln.PriceWithTax
				taxRate := ln.TaxRate
				if price.IsZero() && priceWithTax.IsZero() {
					price = fallbackPrice
					priceWithTax = fallbackPriceWithTax
				}
				if taxRate.IsZero() {
					taxRate = fallbackTaxRate
				}
				remark := strings.TrimSpace(ln.Remark)
				if remark == "" {
					remark = fallbackRemark
				}
				ns := needStock
				itemReq := ReceiveItemReq{
					ItemID:       baseItemID,
					UnitID:       baseUnitID,
					NeedStock:    &ns,
					Qty:          sumQty,
					WarehouseID:  lineWh,
					Price:        price,
					TaxRate:      taxRate,
					PriceWithTax: priceWithTax,
					Remark:       remark,
				}
				if len(ln.Sources) == 1 {
					sid := ln.Sources[0].SrcID
					slid := ln.Sources[0].SrcLineID
					itemReq.PoID = &sid
					itemReq.PoItemID = &slid
				}
				receiveItemReqs = append(receiveItemReqs, itemReq)
				lineSources = append(lineSources, ln.Sources)
			}

			if firstPO == nil || targetSupID == uuid.Nil {
				return httpx.BadRequest("无法识别目标采购收料单供应商")
			}
			billNo, err := s.nextCode(txCtx, billtype.PurReceive, "PRV")
			if err != nil {
				return err
			}
			billDate := time.Now().Truncate(24 * time.Hour)
			if tgt.BillDate != nil && !tgt.BillDate.IsZero() {
				billDate = tgt.BillDate.Truncate(24 * time.Hour)
			}
			var orderID *uuid.UUID
			if len(srcDocSet) == 1 {
				id := firstPO.ID
				orderID = &id
			}
			headWh := cleanOptUUID(tgt.WarehouseID)
			if headWh == nil {
				headWh = firstPO.WarehouseID
			}
			remark := strings.TrimSpace(tgt.Remark)
			if remark == "" {
				if len(srcDocSet) == 1 {
					remark = "由采购订单 " + firstPO.BillNo + " 下推生成"
				} else {
					remark = fmt.Sprintf("由 %d 张采购订单合并下推生成", len(srcDocSet))
				}
			}

			supID := targetSupID
			head := model.PurReceive{
				BillNo:        billNo,
				BillDate:      billDate,
				SupplierID:    &supID,
				OrderID:       orderID,
				WarehouseID:   headWh,
				ReceiveDeptID: firstPO.RequesterDeptID,
				ReceiverID:    firstPO.RequesterID,
				PurchaseMode:  model.PurchaseModeFormal,
				BuyerID:       firstPO.BuyerID,
				CurrencyCode:  firstPO.CurrencyCode,
				ExchangeRate:  firstPO.ExchangeRate,
				TaxIncluded:   firstPO.TaxIncluded,
				SourceChannel: docstate.ChannelPush,
				DocStatus:     docstate.Draft,
				ExecStatus:    docstate.ExecNone,
				Remark:        remark,
				Version:       1,
			}
			head.ID = pgdb.NewID()

			items, totalQty, stockQty, nonStockQty, totals, err := s.buildReceiveItems(
				txCtx, head.ID, head.WarehouseID, head.ReceiveDeptID, head.ReceiverID, head.TaxIncluded, head.ExchangeRate, receiveItemReqs,
			)
			if err != nil {
				return err
			}
			head.TotalQty = totalQty
			head.StockQty = stockQty
			head.NonStockQty = nonStockQty
			head.TotalAmount = totals.Amount
			head.TotalTaxAmount = totals.TaxAmount
			head.TotalAmountWithTax = totals.AmountWithTax
			head.BaseAmount = totals.AmountLocal
			head.BaseAmountWithTax = totals.AmountWithTaxLocal

			if err := db.Create(&head).Error; err != nil {
				return err
			}
			if err := db.Create(&items).Error; err != nil {
				return err
			}

			links := make([]billapi.LinkInput, 0, len(items))
			for i, it := range items {
				links = append(links, mergeBatchSourcesLinks(billtype.PurOrder, "pur_po_to_receive", it.ID, it.ItemID, it.UnitID, lineSources[i])...)
			}
			if len(links) > 0 && s.bill != nil {
				if err := s.bill.Link(txCtx, billtype.PurReceive, head.ID, head.DocStatus, links); err != nil {
					return err
				}
			}

			resp.Bills = append(resp.Bills, BatchPushBillSummary{
				ID:          head.ID,
				BillNo:      head.BillNo,
				DocStatus:   head.DocStatus,
				SupplierID:  head.SupplierID,
				WarehouseID: head.WarehouseID,
				LineCount:   len(items),
				TotalQty:    head.TotalQty,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// BatchPushOrdersToReceipts 前台手动拆合单：由 1~N 张同供应商采购订单生成 1~M 张采购入库单草稿。
func (s *Service) BatchPushOrdersToReceipts(ctx context.Context, req BatchPushReq) (*BatchPushResp, error) {
	if len(req.Targets) == 0 {
		return nil, httpx.BadRequest("目标采购入库单列表不能为空")
	}
	docIDs, lineIDs := distinctSourceIDs(req.Targets)
	if len(docIDs) == 0 || len(lineIDs) == 0 {
		return nil, httpx.BadRequest("缺少来源采购订单明细行")
	}

	resp := &BatchPushResp{Bills: make([]BatchPushBillSummary, 0, len(req.Targets))}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var pos []model.PurOrder
		if err := applyDataScope(txCtx, db, "dept_id", "buyer_id").Where("id IN ?", docIDs).Find(&pos).Error; err != nil {
			return err
		}
		poMap := make(map[uuid.UUID]model.PurOrder, len(pos))
		for _, po := range pos {
			if po.DocStatus != docstate.Approved || po.Closed {
				return httpx.BadRequest(fmt.Sprintf("采购订单 %s 未审核或已关闭，禁止下推", po.BillNo))
			}
			poMap[po.ID] = po
		}
		if len(poMap) != len(docIDs) {
			return httpx.BadRequest("部分来源采购订单不存在或无权限访问")
		}

		var poItems []model.PurOrderItem
		if err := db.Where("id IN ?", lineIDs).Find(&poItems).Error; err != nil {
			return err
		}
		poItemMap := make(map[uuid.UUID]model.PurOrderItem, len(poItems))
		itemIDs := make([]uuid.UUID, 0, len(poItems))
		for _, pi := range poItems {
			if pi.Closed {
				return httpx.BadRequest("包含已关闭的采购订单明细行，禁止下推")
			}
			poItemMap[pi.ID] = pi
			itemIDs = append(itemIDs, pi.ItemID)
		}
		if len(poItemMap) != len(lineIDs) {
			return httpx.BadRequest("部分来源采购订单明细行不存在")
		}

		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil && len(itemIDs) > 0 {
			itemMap, _ = s.mdm.GetItems(txCtx, itemIDs)
		}
		deductible := true
		if s.bill != nil {
			deductible = s.bill.GetBool(txCtx, "pur.tax.deductible", true)
		}

		for idx, tgt := range req.Targets {
			var targetSupID uuid.UUID
			var firstPO *model.PurOrder
			srcDocSet := make(map[uuid.UUID]struct{})
			receiptItemReqs := make([]ReceiptItemReq, 0, len(tgt.Items))
			lineSources := make([][]BatchPushSourceAlloc, 0, len(tgt.Items))
			headWh := uuid.Nil
			if tgt.WarehouseID != nil && *tgt.WarehouseID != uuid.Nil {
				headWh = *tgt.WarehouseID
			}

			for _, ln := range tgt.Items {
				sumQty, err := sumBatchSourceQty(ln.Sources)
				if err != nil {
					return err
				}
				var baseItemID, baseUnitID uuid.UUID
				var fallbackPrice, fallbackPriceWithTax, fallbackTaxRate decimal.Decimal
				var fallbackWh *uuid.UUID
				var fallbackRemark string

				for si, sa := range ln.Sources {
					pi, ok := poItemMap[sa.SrcLineID]
					if !ok || pi.OrderID != sa.SrcID {
						return httpx.BadRequest("来源采购订单行与单据不匹配")
					}
					po := poMap[sa.SrcID]
					if targetSupID == uuid.Nil {
						targetSupID = po.SupplierID
					} else if po.SupplierID != targetSupID {
						return httpx.BadRequest(fmt.Sprintf("目标入库单 #%d 包含不同供应商的采购订单，禁止合并", idx+1))
					}
					srcDocSet[po.ID] = struct{}{}
					if firstPO == nil {
						poCopy := po
						firstPO = &poCopy
					}
					if si == 0 {
						baseItemID = pi.ItemID
						baseUnitID = pi.UnitID
						fallbackPrice = pi.Price
						fallbackPriceWithTax = pi.PriceWithTax
						fallbackTaxRate = pi.TaxRate
						fallbackWh = pi.WarehouseID
						fallbackRemark = pi.Remark
					} else if pi.ItemID != baseItemID || pi.UnitID != baseUnitID {
						return httpx.BadRequest("同一合并明细行内的来源物料与计量单位必须一致")
					}
				}

				info := itemMap[baseItemID]
				if s.mdm != nil && !info.NeedStock {
					return httpx.BadRequest("非入库物料不允许直接下推采购入库单，请下推采购收料单")
				}
				lineWh := resolveLineWarehouse(ln.WarehouseID, nil, uuid.Nil)
				if lineWh == uuid.Nil {
					fallbackHeadWh := headWh
					if fallbackHeadWh == uuid.Nil && firstPO != nil && firstPO.WarehouseID != nil {
						fallbackHeadWh = *firstPO.WarehouseID
					}
					lineWh = resolveLineWarehouse(fallbackWh, info.DefaultWhID, fallbackHeadWh)
				}
				if lineWh == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("目标入库单 #%d 请指定收货仓库", idx+1))
				}
				if headWh == uuid.Nil {
					headWh = lineWh
				}
				price := ln.Price
				priceWithTax := ln.PriceWithTax
				taxRate := ln.TaxRate
				if price.IsZero() && priceWithTax.IsZero() {
					price = fallbackPrice
					priceWithTax = fallbackPriceWithTax
				}
				if taxRate.IsZero() {
					taxRate = fallbackTaxRate
				}
				remark := strings.TrimSpace(ln.Remark)
				if remark == "" {
					remark = fallbackRemark
				}
				whCopy := lineWh
				itemReq := ReceiptItemReq{
					ItemID:       baseItemID,
					UnitID:       baseUnitID,
					Qty:          sumQty,
					WarehouseID:  &whCopy,
					BatchNo:      strings.TrimSpace(ln.BatchNo),
					Price:        price,
					TaxRate:      taxRate,
					PriceWithTax: priceWithTax,
					Remark:       remark,
				}
				if len(ln.Sources) == 1 {
					sid := ln.Sources[0].SrcID
					slid := ln.Sources[0].SrcLineID
					itemReq.PoID = &sid
					itemReq.PoItemID = &slid
				}
				receiptItemReqs = append(receiptItemReqs, itemReq)
				lineSources = append(lineSources, ln.Sources)
			}

			if firstPO == nil || targetSupID == uuid.Nil {
				return httpx.BadRequest("无法识别目标采购入库单供应商")
			}
			if err := s.checkWarehousePerm(txCtx, headWh); err != nil {
				return err
			}
			for _, ir := range receiptItemReqs {
				if ir.WarehouseID != nil && *ir.WarehouseID != uuid.Nil && *ir.WarehouseID != headWh {
					if err := s.checkWarehousePerm(txCtx, *ir.WarehouseID); err != nil {
						return err
					}
				}
			}
			billNo, err := s.nextCode(txCtx, billtype.PurReceipt, "GRN")
			if err != nil {
				return err
			}
			billDate := time.Now().Truncate(24 * time.Hour)
			if tgt.BillDate != nil && !tgt.BillDate.IsZero() {
				billDate = tgt.BillDate.Truncate(24 * time.Hour)
			}
			var orderID *uuid.UUID
			if len(srcDocSet) == 1 {
				id := firstPO.ID
				orderID = &id
			}
			remark := strings.TrimSpace(tgt.Remark)
			if remark == "" {
				if len(srcDocSet) == 1 {
					remark = "由采购订单 " + firstPO.BillNo + " 下推生成"
				} else {
					remark = fmt.Sprintf("由 %d 张采购订单合并下推生成", len(srcDocSet))
				}
			}

			supID := targetSupID
			head := model.PurReceipt{
				BillNo:        billNo,
				BillDate:      billDate,
				SupplierID:    &supID,
				WarehouseID:   headWh,
				OrderID:       orderID,
				PurchaseMode:  model.PurchaseModeFormal,
				BuyerID:       firstPO.BuyerID,
				CurrencyCode:  firstPO.CurrencyCode,
				ExchangeRate:  firstPO.ExchangeRate,
				TaxIncluded:   firstPO.TaxIncluded,
				SourceChannel: docstate.ChannelPush,
				DocStatus:     docstate.Draft,
				ExecStatus:    docstate.ExecNone,
				Remark:        remark,
				Version:       1,
			}
			head.ID = pgdb.NewID()

			items, totalQty, totals, err := s.buildReceiptItems(txCtx, head.ID, head.WarehouseID, head.TaxIncluded, head.ExchangeRate, deductible, receiptItemReqs)
			if err != nil {
				return err
			}
			if err := s.checkReceiptBatchDuplicates(txCtx, uuid.Nil, items); err != nil {
				return err
			}
			head.TotalQty = totalQty
			head.TotalAmount = totals.Amount
			head.TotalTaxAmount = totals.TaxAmount
			head.TotalAmountWithTax = totals.AmountWithTax
			head.BaseAmount = totals.AmountLocal
			head.BaseAmountWithTax = totals.AmountWithTaxLocal

			if err := db.Create(&head).Error; err != nil {
				return err
			}
			if err := db.Create(&items).Error; err != nil {
				return err
			}

			links := make([]billapi.LinkInput, 0, len(items))
			for i, it := range items {
				links = append(links, mergeBatchSourcesLinks(billtype.PurOrder, "pur_po_to_receipt", it.ID, it.ItemID, it.UnitID, lineSources[i])...)
			}
			if len(links) > 0 && s.bill != nil {
				if err := s.bill.Link(txCtx, billtype.PurReceipt, head.ID, head.DocStatus, links); err != nil {
					return err
				}
			}

			whOut := head.WarehouseID
			resp.Bills = append(resp.Bills, BatchPushBillSummary{
				ID:          head.ID,
				BillNo:      head.BillNo,
				DocStatus:   head.DocStatus,
				SupplierID:  head.SupplierID,
				WarehouseID: &whOut,
				LineCount:   len(items),
				TotalQty:    head.TotalQty,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// BatchPushReceivesToReceipts 前台手动拆合单：由 1~N 张同供应商采购收料单生成 1~M 张采购入库单草稿。
func (s *Service) BatchPushReceivesToReceipts(ctx context.Context, req BatchPushReq) (*BatchPushResp, error) {
	if len(req.Targets) == 0 {
		return nil, httpx.BadRequest("目标采购入库单列表不能为空")
	}
	docIDs, lineIDs := distinctSourceIDs(req.Targets)
	if len(docIDs) == 0 || len(lineIDs) == 0 {
		return nil, httpx.BadRequest("缺少来源采购收料明细行")
	}

	resp := &BatchPushResp{Bills: make([]BatchPushBillSummary, 0, len(req.Targets))}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var recvs []model.PurReceive
		if err := db.Where("id IN ?", docIDs).Find(&recvs).Error; err != nil {
			return err
		}
		recvMap := make(map[uuid.UUID]model.PurReceive, len(recvs))
		for _, rv := range recvs {
			if rv.DocStatus != docstate.Approved {
				return httpx.BadRequest(fmt.Sprintf("采购收料单 %s 未审核，禁止下推", rv.BillNo))
			}
			recvMap[rv.ID] = rv
		}
		if len(recvMap) != len(docIDs) {
			return httpx.BadRequest("部分来源采购收料单不存在")
		}

		var rvItems []model.PurReceiveItem
		if err := db.Where("id IN ?", lineIDs).Find(&rvItems).Error; err != nil {
			return err
		}
		rvItemMap := make(map[uuid.UUID]model.PurReceiveItem, len(rvItems))
		itemIDs := make([]uuid.UUID, 0, len(rvItems))
		for _, ri := range rvItems {
			if !ri.NeedStock {
				return httpx.BadRequest("非入库物料行不允许下推采购入库单")
			}
			rvItemMap[ri.ID] = ri
			itemIDs = append(itemIDs, ri.ItemID)
		}
		if len(rvItemMap) != len(lineIDs) {
			return httpx.BadRequest("部分来源采购收料明细行不存在")
		}

		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil && len(itemIDs) > 0 {
			itemMap, _ = s.mdm.GetItems(txCtx, itemIDs)
		}
		deductible := true
		if s.bill != nil {
			deductible = s.bill.GetBool(txCtx, "pur.tax.deductible", true)
		}

		for idx, tgt := range req.Targets {
			var targetSupID *uuid.UUID
			var firstRv *model.PurReceive
			srcDocSet := make(map[uuid.UUID]struct{})
			receiptItemReqs := make([]ReceiptItemReq, 0, len(tgt.Items))
			lineSources := make([][]BatchPushSourceAlloc, 0, len(tgt.Items))
			headWh := uuid.Nil
			if tgt.WarehouseID != nil && *tgt.WarehouseID != uuid.Nil {
				headWh = *tgt.WarehouseID
			}

			for _, ln := range tgt.Items {
				sumQty, err := sumBatchSourceQty(ln.Sources)
				if err != nil {
					return err
				}
				var baseItemID, baseUnitID uuid.UUID
				var fallbackPrice, fallbackPriceWithTax, fallbackTaxRate decimal.Decimal
				var fallbackWh *uuid.UUID
				var fallbackRemark string

				for si, sa := range ln.Sources {
					ri, ok := rvItemMap[sa.SrcLineID]
					if !ok || ri.ReceiveID != sa.SrcID {
						return httpx.BadRequest("来源采购收料行与单据不匹配")
					}
					rv := recvMap[sa.SrcID]
					if firstRv == nil {
						rvCopy := rv
						firstRv = &rvCopy
						targetSupID = rv.SupplierID
					} else if !sameOptUUID(targetSupID, rv.SupplierID) {
						return httpx.BadRequest(fmt.Sprintf("目标入库单 #%d 包含不同供应商的收料单，禁止合并", idx+1))
					}
					srcDocSet[rv.ID] = struct{}{}
					if si == 0 {
						baseItemID = ri.ItemID
						baseUnitID = ri.UnitID
						fallbackPrice = ri.Price
						fallbackPriceWithTax = ri.PriceWithTax
						fallbackTaxRate = ri.TaxRate
						fallbackWh = ri.WarehouseID
						fallbackRemark = ri.Remark
					} else if ri.ItemID != baseItemID || ri.UnitID != baseUnitID {
						return httpx.BadRequest("同一合并明细行内的来源物料与计量单位必须一致")
					}
				}

				info := itemMap[baseItemID]
				lineWh := resolveLineWarehouse(ln.WarehouseID, nil, uuid.Nil)
				if lineWh == uuid.Nil {
					fallbackHeadWh := headWh
					if fallbackHeadWh == uuid.Nil && firstRv != nil && firstRv.WarehouseID != nil {
						fallbackHeadWh = *firstRv.WarehouseID
					}
					lineWh = resolveLineWarehouse(fallbackWh, info.DefaultWhID, fallbackHeadWh)
				}
				if lineWh == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("目标入库单 #%d 请指定收货仓库", idx+1))
				}
				if headWh == uuid.Nil {
					headWh = lineWh
				}
				price := ln.Price
				priceWithTax := ln.PriceWithTax
				taxRate := ln.TaxRate
				if price.IsZero() && priceWithTax.IsZero() {
					price = fallbackPrice
					priceWithTax = fallbackPriceWithTax
				}
				if taxRate.IsZero() {
					taxRate = fallbackTaxRate
				}
				remark := strings.TrimSpace(ln.Remark)
				if remark == "" {
					remark = fallbackRemark
				}
				whCopy := lineWh
				itemReq := ReceiptItemReq{
					ItemID:       baseItemID,
					UnitID:       baseUnitID,
					Qty:          sumQty,
					WarehouseID:  &whCopy,
					BatchNo:      strings.TrimSpace(ln.BatchNo),
					Price:        price,
					TaxRate:      taxRate,
					PriceWithTax: priceWithTax,
					Remark:       remark,
				}
				if len(ln.Sources) == 1 {
					sid := ln.Sources[0].SrcID
					slid := ln.Sources[0].SrcLineID
					itemReq.ReceiveID = &sid
					itemReq.ReceiveItemID = &slid
				}
				receiptItemReqs = append(receiptItemReqs, itemReq)
				lineSources = append(lineSources, ln.Sources)
			}

			if firstRv == nil {
				return httpx.BadRequest("无法识别来源采购收料单")
			}
			if err := s.checkWarehousePerm(txCtx, headWh); err != nil {
				return err
			}
			for _, ir := range receiptItemReqs {
				if ir.WarehouseID != nil && *ir.WarehouseID != uuid.Nil && *ir.WarehouseID != headWh {
					if err := s.checkWarehousePerm(txCtx, *ir.WarehouseID); err != nil {
						return err
					}
				}
			}
			billNo, err := s.nextCode(txCtx, billtype.PurReceipt, "GRN")
			if err != nil {
				return err
			}
			billDate := time.Now().Truncate(24 * time.Hour)
			if tgt.BillDate != nil && !tgt.BillDate.IsZero() {
				billDate = tgt.BillDate.Truncate(24 * time.Hour)
			}
			var receiveID *uuid.UUID
			if len(srcDocSet) == 1 {
				id := firstRv.ID
				receiveID = &id
			}
			var commonOrderID *uuid.UUID
			if firstRv.OrderID != nil {
				allSameOrder := true
				for id := range srcDocSet {
					if !sameOptUUID(recvMap[id].OrderID, firstRv.OrderID) {
						allSameOrder = false
						break
					}
				}
				if allSameOrder {
					oid := *firstRv.OrderID
					commonOrderID = &oid
				}
			}
			remark := strings.TrimSpace(tgt.Remark)
			if remark == "" {
				if len(srcDocSet) == 1 {
					remark = "由采购收料单 " + firstRv.BillNo + " 下推生成"
				} else {
					remark = fmt.Sprintf("由 %d 张采购收料单合并下推生成", len(srcDocSet))
				}
			}

			head := model.PurReceipt{
				BillNo:        billNo,
				BillDate:      billDate,
				SupplierID:    targetSupID,
				WarehouseID:   headWh,
				OrderID:       commonOrderID,
				ReceiveID:     receiveID,
				PurchaseMode:  firstRv.PurchaseMode,
				BuyerID:       firstRv.BuyerID,
				CurrencyCode:  firstRv.CurrencyCode,
				ExchangeRate:  firstRv.ExchangeRate,
				TaxIncluded:   firstRv.TaxIncluded,
				SourceChannel: docstate.ChannelPush,
				DocStatus:     docstate.Draft,
				ExecStatus:    docstate.ExecNone,
				Remark:        remark,
				Version:       1,
			}
			head.ID = pgdb.NewID()

			items, totalQty, totals, err := s.buildReceiptItems(txCtx, head.ID, head.WarehouseID, head.TaxIncluded, head.ExchangeRate, deductible, receiptItemReqs)
			if err != nil {
				return err
			}
			if err := s.checkReceiptBatchDuplicates(txCtx, uuid.Nil, items); err != nil {
				return err
			}
			head.TotalQty = totalQty
			head.TotalAmount = totals.Amount
			head.TotalTaxAmount = totals.TaxAmount
			head.TotalAmountWithTax = totals.AmountWithTax
			head.BaseAmount = totals.AmountLocal
			head.BaseAmountWithTax = totals.AmountWithTaxLocal

			if err := db.Create(&head).Error; err != nil {
				return err
			}
			if err := db.Create(&items).Error; err != nil {
				return err
			}

			links := make([]billapi.LinkInput, 0, len(items))
			for i, it := range items {
				links = append(links, mergeBatchSourcesLinks(billtype.PurReceive, "pur_receive_to_receipt", it.ID, it.ItemID, it.UnitID, lineSources[i])...)
			}
			if len(links) > 0 && s.bill != nil {
				if err := s.bill.Link(txCtx, billtype.PurReceipt, head.ID, head.DocStatus, links); err != nil {
					return err
				}
			}

			whOut := head.WarehouseID
			resp.Bills = append(resp.Bills, BatchPushBillSummary{
				ID:          head.ID,
				BillNo:      head.BillNo,
				DocStatus:   head.DocStatus,
				SupplierID:  head.SupplierID,
				WarehouseID: &whOut,
				LineCount:   len(items),
				TotalQty:    head.TotalQty,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func sameOptUUID(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

type mergedLineSnapshot struct {
	ID      uuid.UUID
	LineNo  int
	ItemID  uuid.UUID
	UnitID  uuid.UUID
	Qty     decimal.Decimal
	HasLink bool
}

// preserveMergedLineLinks 在草稿单更新（删旧行建新行）时，识别并继承原有的 N:1 多源合并行 bill_link：
// - 允许用户修改批次号、库位、效期、单价、备注等字段；
// - 禁止直接修改多源合并行的汇总数量（避免无法确定各源单分摊量）；
// - 返回需追加的 bill_link 列表与被识别为多源合并行的新行 ID 集合。
func (s *Service) preserveMergedLineLinks(
	txCtx context.Context,
	tgtType string,
	tgtID uuid.UUID,
	oldLines []mergedLineSnapshot,
	newLines []mergedLineSnapshot,
) ([]billapi.LinkInput, map[uuid.UUID]bool, error) {
	preservedSet := make(map[uuid.UUID]bool)
	if s.bill == nil || tgtID == uuid.Nil || len(oldLines) == 0 {
		return nil, preservedSet, nil
	}
	existing, err := s.bill.ListTargetLinks(txCtx, tgtType, tgtID)
	if err != nil || len(existing) == 0 {
		return nil, preservedSet, err
	}
	byOldLine := make(map[uuid.UUID][]billapi.TargetLineLink)
	for _, ln := range existing {
		byOldLine[ln.TgtLineID] = append(byOldLine[ln.TgtLineID], ln)
	}

	type oldMergedEntry struct {
		itemID uuid.UUID
		unitID uuid.UUID
		qty    decimal.Decimal
		links  []billapi.TargetLineLink
		used   bool
	}
	mergedPool := make([]*oldMergedEntry, 0)
	for _, ol := range oldLines {
		lns := byOldLine[ol.ID]
		if len(lns) > 1 {
			mergedPool = append(mergedPool, &oldMergedEntry{
				itemID: ol.ItemID,
				unitID: ol.UnitID,
				qty:    ol.Qty,
				links:  lns,
			})
		}
	}
	if len(mergedPool) == 0 {
		return nil, preservedSet, nil
	}

	preservedLinks := make([]billapi.LinkInput, 0)
	for _, nl := range newLines {
		if nl.HasLink {
			continue
		}
		var exactMatch *oldMergedEntry
		var itemMatch *oldMergedEntry
		for _, entry := range mergedPool {
			if entry.used || entry.itemID != nl.ItemID || entry.unitID != nl.UnitID {
				continue
			}
			if entry.qty.Equal(nl.Qty) {
				exactMatch = entry
				break
			}
			if itemMatch == nil {
				itemMatch = entry
			}
		}
		if exactMatch != nil {
			exactMatch.used = true
			preservedSet[nl.ID] = true
			for _, ln := range exactMatch.links {
				preservedLinks = append(preservedLinks, billapi.LinkInput{
					SrcType:   ln.SrcType,
					SrcID:     ln.SrcID,
					SrcLineID: ln.SrcLineID,
					TgtLineID: nl.ID,
					ItemID:    nl.ItemID,
					UnitID:    nl.UnitID,
					Qty:       ln.Qty,
					RuleCode:  ln.RuleCode,
					TraceOnly: ln.TraceOnly,
				})
			}
		} else if itemMatch != nil {
			return nil, nil, httpx.BadRequest(fmt.Sprintf("第 %d 行为多源合并行，禁止直接修改数量（原汇总数量 %s）；如需调整请删除草稿后重新拆合单", nl.LineNo, itemMatch.qty.String()))
		}
	}
	return preservedLinks, preservedSet, nil
}
