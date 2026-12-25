package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/scm/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BatchPushSourceAlloc 单条销售出库明细行对应的来源销售订单行分摊量（支持 N:1 合并行精确溯源与反审核撤销）。
type BatchPushSourceAlloc struct {
	SrcID     uuid.UUID       `json:"srcId" binding:"required"`
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty" binding:"required"`
}

// BatchPushOutboundLineReq 工作台提交的单条出库明细行。
type BatchPushOutboundLineReq struct {
	ItemID       uuid.UUID              `json:"itemId"`
	UnitID       uuid.UUID              `json:"unitId"`
	Qty          decimal.Decimal        `json:"qty"`
	Price        decimal.Decimal        `json:"price"`
	TaxRate      decimal.Decimal        `json:"taxRate"`
	PriceWithTax decimal.Decimal        `json:"priceWithTax"`
	WarehouseID  *uuid.UUID             `json:"warehouseId"`
	BatchNo      string                 `json:"batchNo"`
	Remark       string                 `json:"remark"`
	Sources      []BatchPushSourceAlloc `json:"sources" binding:"required,min=1"`
}

// BatchPushOutboundTargetReq 工作台提交的单张销售出库草稿。
type BatchPushOutboundTargetReq struct {
	WarehouseID *uuid.UUID                 `json:"warehouseId"`
	BillDate    *time.Time                 `json:"billDate"`
	Remark      string                     `json:"remark"`
	Items       []BatchPushOutboundLineReq `json:"items" binding:"required,min=1"`
}

// BatchPushOutboundReq 批量拆合单下推销售出库请求。
type BatchPushOutboundReq struct {
	Targets []BatchPushOutboundTargetReq `json:"targets" binding:"required,min=1"`
}

// BatchPushBillSummary 单张生成的下游草稿摘要。
type BatchPushBillSummary struct {
	ID          uuid.UUID       `json:"id"`
	BillNo      string          `json:"billNo"`
	DocStatus   string          `json:"docStatus"`
	CustomerID  *uuid.UUID      `json:"customerId,omitempty"`
	WarehouseID *uuid.UUID      `json:"warehouseId,omitempty"`
	LineCount   int             `json:"lineCount"`
	TotalQty    decimal.Decimal `json:"totalQty"`
}

// BatchPushResp 批量拆合单响应。
type BatchPushResp struct {
	Bills []BatchPushBillSummary `json:"bills"`
}

func sumSalBatchSourceQty(sources []BatchPushSourceAlloc) (decimal.Decimal, error) {
	if len(sources) == 0 {
		return decimal.Zero, httpx.BadRequest("明细行缺少来源销售订单分配记录")
	}
	total := decimal.Zero
	seen := make(map[uuid.UUID]struct{}, len(sources))
	for _, src := range sources {
		if src.SrcID == uuid.Nil || src.SrcLineID == uuid.Nil {
			return decimal.Zero, httpx.BadRequest("来源订单 ID 与来源行 ID 不能为空")
		}
		if !src.Qty.IsPositive() {
			return decimal.Zero, httpx.BadRequest("来源行分摊数量必须大于 0")
		}
		if _, dup := seen[src.SrcLineID]; dup {
			return decimal.Zero, httpx.BadRequest("同一明细行内存在重复的来源销售订单行")
		}
		seen[src.SrcLineID] = struct{}{}
		total = total.Add(src.Qty)
	}
	return total, nil
}

// BatchPushOrdersToOutbounds 前台手动拆合单：由 1~N 张同客户已审核销售订单生成 1~M 张销售出库草稿（单事务原子性 + N:1 bill_link）。
func (s *Service) BatchPushOrdersToOutbounds(ctx context.Context, req BatchPushOutboundReq) (*BatchPushResp, error) {
	if len(req.Targets) == 0 {
		return nil, httpx.BadRequest("目标销售出库单列表不能为空")
	}
	docSet := make(map[uuid.UUID]struct{})
	lineSet := make(map[uuid.UUID]struct{})
	docIDs := make([]uuid.UUID, 0)
	lineIDs := make([]uuid.UUID, 0)
	for _, t := range req.Targets {
		for _, it := range t.Items {
			for _, src := range it.Sources {
				if _, ok := docSet[src.SrcID]; !ok && src.SrcID != uuid.Nil {
					docSet[src.SrcID] = struct{}{}
					docIDs = append(docIDs, src.SrcID)
				}
				if _, ok := lineSet[src.SrcLineID]; !ok && src.SrcLineID != uuid.Nil {
					lineSet[src.SrcLineID] = struct{}{}
					lineIDs = append(lineIDs, src.SrcLineID)
				}
			}
		}
	}
	if len(docIDs) == 0 || len(lineIDs) == 0 {
		return nil, httpx.BadRequest("缺少来源销售订单明细行")
	}

	resp := &BatchPushResp{Bills: make([]BatchPushBillSummary, 0, len(req.Targets))}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var orders []model.SalOrder
		if err := applyDataScope(txCtx, db, "dept_id", "owner_id").Where("id IN ?", docIDs).Find(&orders).Error; err != nil {
			return err
		}
		soMap := make(map[uuid.UUID]model.SalOrder, len(orders))
		for _, so := range orders {
			if so.DocStatus != docstate.Approved || so.Closed {
				return httpx.BadRequest(fmt.Sprintf("销售订单 %s 未审核或已关闭，禁止下推", so.BillNo))
			}
			soMap[so.ID] = so
		}
		if len(soMap) != len(docIDs) {
			return httpx.BadRequest("部分来源销售订单不存在或无权限访问")
		}

		var soItems []model.SalOrderItem
		if err := db.Where("id IN ?", lineIDs).Find(&soItems).Error; err != nil {
			return err
		}
		soItemMap := make(map[uuid.UUID]model.SalOrderItem, len(soItems))
		for _, si := range soItems {
			if si.Closed {
				return httpx.BadRequest("包含已关闭的销售订单明细行，禁止下推")
			}
			soItemMap[si.ID] = si
		}
		if len(soItemMap) != len(lineIDs) {
			return httpx.BadRequest("部分来源销售订单明细行不存在")
		}

		for idx, tgt := range req.Targets {
			var targetCustID uuid.UUID
			var firstSO *model.SalOrder
			srcDocSet := make(map[uuid.UUID]struct{})
			outItemReqs := make([]OutboundItemReq, 0, len(tgt.Items))
			lineSources := make([][]BatchPushSourceAlloc, 0, len(tgt.Items))
			headWh := uuid.Nil
			if tgt.WarehouseID != nil && *tgt.WarehouseID != uuid.Nil {
				headWh = *tgt.WarehouseID
			}

			for _, ln := range tgt.Items {
				sumQty, err := sumSalBatchSourceQty(ln.Sources)
				if err != nil {
					return err
				}
				var baseItemID, baseUnitID uuid.UUID
				var fallbackPrice, fallbackPriceWithTax, fallbackTaxRate decimal.Decimal
				var fallbackWh *uuid.UUID
				var fallbackRemark string

				for si, sa := range ln.Sources {
					soi, ok := soItemMap[sa.SrcLineID]
					if !ok || soi.OrderID != sa.SrcID {
						return httpx.BadRequest("来源销售订单行与单据不匹配")
					}
					so := soMap[sa.SrcID]
					if targetCustID == uuid.Nil {
						targetCustID = so.CustomerID
					} else if so.CustomerID != targetCustID {
						return httpx.BadRequest(fmt.Sprintf("目标销售出库单 #%d 包含不同客户的销售订单，禁止合并", idx+1))
					}
					srcDocSet[so.ID] = struct{}{}
					if firstSO == nil {
						soCopy := so
						firstSO = &soCopy
					}
					if si == 0 {
						baseItemID = soi.ItemID
						baseUnitID = soi.UnitID
						fallbackPrice = soi.Price
						fallbackPriceWithTax = soi.PriceWithTax
						fallbackTaxRate = soi.TaxRate
						fallbackWh = soi.WarehouseID
						fallbackRemark = soi.Remark
					} else if soi.ItemID != baseItemID || soi.UnitID != baseUnitID {
						return httpx.BadRequest("同一合并明细行内的来源物料与计量单位必须一致")
					}
				}

				lineWh := uuid.Nil
				if ln.WarehouseID != nil && *ln.WarehouseID != uuid.Nil {
					lineWh = *ln.WarehouseID
				} else if headWh != uuid.Nil {
					lineWh = headWh
				} else if fallbackWh != nil && *fallbackWh != uuid.Nil {
					lineWh = *fallbackWh
				} else if firstSO != nil && firstSO.WarehouseID != nil && *firstSO.WarehouseID != uuid.Nil {
					lineWh = *firstSO.WarehouseID
				}
				if lineWh == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("目标销售出库单 #%d 请先指定发货仓库", idx+1))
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
				itemReq := OutboundItemReq{
					ItemID:       baseItemID,
					UnitID:       baseUnitID,
					Qty:          sumQty,
					WarehouseID:  lineWh,
					BatchNo:      strings.TrimSpace(ln.BatchNo),
					Price:        price,
					TaxRate:      taxRate,
					PriceWithTax: priceWithTax,
					Remark:       remark,
				}
				if len(ln.Sources) == 1 {
					sid := ln.Sources[0].SrcID
					slid := ln.Sources[0].SrcLineID
					itemReq.SOID = &sid
					itemReq.SOItemID = &slid
				}
				outItemReqs = append(outItemReqs, itemReq)
				lineSources = append(lineSources, ln.Sources)
			}

			if firstSO == nil || targetCustID == uuid.Nil {
				return httpx.BadRequest("无法识别目标销售出库单客户")
			}
			no, err := s.nextCode(txCtx, billtype.SalOutbound, "DO")
			if err != nil {
				return err
			}
			billDate := time.Now().Truncate(24 * time.Hour)
			if tgt.BillDate != nil && !tgt.BillDate.IsZero() {
				billDate = tgt.BillDate.Truncate(24 * time.Hour)
			}
			var orderID *uuid.UUID
			if len(srcDocSet) == 1 {
				id := firstSO.ID
				orderID = &id
			}
			remark := strings.TrimSpace(tgt.Remark)
			if remark == "" {
				if len(srcDocSet) == 1 {
					remark = "由销售订单 " + firstSO.BillNo + " 下推生成"
				} else {
					remark = fmt.Sprintf("由 %d 张销售订单合并下推生成", len(srcDocSet))
				}
			}

			hdr := model.SalOutbound{
				BillNo:        no,
				BillDate:      billDate,
				CustomerID:    targetCustID,
				WarehouseID:   headWh,
				OrderID:       orderID,
				CurrencyCode:  firstSO.CurrencyCode,
				ExchangeRate:  firstSO.ExchangeRate,
				TaxIncluded:   firstSO.TaxIncluded,
				SourceChannel: docstate.ChannelPush,
				DocStatus:     docstate.Draft,
				ExecStatus:    docstate.ExecNone,
				Remark:        remark,
			}
			if err := db.Create(&hdr).Error; err != nil {
				return err
			}
			items, totals, err := s.buildOutboundItems(txCtx, hdr.ID, headWh, hdr.TaxIncluded, hdr.ExchangeRate, outItemReqs)
			if err != nil {
				return err
			}
			whIDs := make([]uuid.UUID, 0, len(items)+1)
			whIDs = append(whIDs, headWh)
			for _, it := range items {
				whIDs = append(whIDs, it.WarehouseID)
			}
			if err := s.checkWarehousesPerm(txCtx, whIDs...); err != nil {
				return err
			}
			if err := db.Create(&items).Error; err != nil {
				return err
			}
			if err := db.Model(&hdr).Updates(map[string]any{
				"total_qty":             totals.TotalQty,
				"total_amount":          totals.Amount,
				"total_tax_amount":      totals.TaxAmount,
				"total_amount_with_tax": totals.AmountWithTax,
				"base_amount":           totals.AmountLocal,
				"base_amount_with_tax":  totals.AmountWithTaxLocal,
			}).Error; err != nil {
				return err
			}

			links := make([]billapi.LinkInput, 0, len(items))
			for i, it := range items {
				for _, sa := range lineSources[i] {
					links = append(links, billapi.LinkInput{
						SrcType:   billtype.SalOrder,
						SrcID:     sa.SrcID,
						SrcLineID: sa.SrcLineID,
						TgtLineID: it.ID,
						ItemID:    it.ItemID,
						UnitID:    it.UnitID,
						Qty:       sa.Qty,
						RuleCode:  "sal_order_to_outbound",
					})
				}
			}
			if len(links) > 0 && s.bill != nil {
				if err := s.bill.Link(txCtx, billtype.SalOutbound, hdr.ID, hdr.DocStatus, links); err != nil {
					return err
				}
			}

			custOut := hdr.CustomerID
			whOut := hdr.WarehouseID
			resp.Bills = append(resp.Bills, BatchPushBillSummary{
				ID:          hdr.ID,
				BillNo:      hdr.BillNo,
				DocStatus:   hdr.DocStatus,
				CustomerID:  &custOut,
				WarehouseID: &whOut,
				LineCount:   len(items),
				TotalQty:    totals.TotalQty,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (s *Service) preserveSalMergedOutboundLinks(
	txCtx context.Context,
	outboundID uuid.UUID,
	oldItems []model.SalOutboundItem,
	newItems []model.SalOutboundItem,
) ([]billapi.LinkInput, map[uuid.UUID]bool, error) {
	preservedSet := make(map[uuid.UUID]bool)
	if s.bill == nil || outboundID == uuid.Nil || len(oldItems) == 0 {
		return nil, preservedSet, nil
	}
	existing, err := s.bill.ListTargetLinks(txCtx, billtype.SalOutbound, outboundID)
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
	pool := make([]*oldMergedEntry, 0)
	for _, oi := range oldItems {
		lns := byOldLine[oi.ID]
		if len(lns) > 1 {
			pool = append(pool, &oldMergedEntry{itemID: oi.ItemID, unitID: oi.UnitID, qty: oi.Qty, links: lns})
		}
	}
	if len(pool) == 0 {
		return nil, preservedSet, nil
	}
	out := make([]billapi.LinkInput, 0)
	for _, ni := range newItems {
		if ni.SOItemID != nil && *ni.SOItemID != uuid.Nil {
			continue
		}
		var exact, byItem *oldMergedEntry
		for _, e := range pool {
			if e.used || e.itemID != ni.ItemID || e.unitID != ni.UnitID {
				continue
			}
			if e.qty.Equal(ni.Qty) {
				exact = e
				break
			}
			if byItem == nil {
				byItem = e
			}
		}
		if exact != nil {
			exact.used = true
			preservedSet[ni.ID] = true
			for _, ln := range exact.links {
				out = append(out, billapi.LinkInput{
					SrcType:   ln.SrcType,
					SrcID:     ln.SrcID,
					SrcLineID: ln.SrcLineID,
					TgtLineID: ni.ID,
					ItemID:    ni.ItemID,
					UnitID:    ni.UnitID,
					Qty:       ln.Qty,
					RuleCode:  ln.RuleCode,
					TraceOnly: ln.TraceOnly,
				})
			}
		} else if byItem != nil {
			return nil, nil, httpx.BadRequest(fmt.Sprintf("第 %d 行为多源合并行，禁止直接修改数量（原汇总数量 %s）；如需调整请删除草稿后重新拆合单", ni.LineNo, byItem.qty.String()))
		}
	}
	return out, preservedSet, nil
}
