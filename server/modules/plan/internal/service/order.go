package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	mfgapi "base-admin/modules/mfg/api"
	planapi "base-admin/modules/plan/api"
	"base-admin/modules/plan/model"
	purapi "base-admin/modules/pur/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 计划订单确认、调整、投放（MO/PR/RFQ）与销售一键下达生产（docs/25 §5）
// ============================================================================

type PlanOrderQuery struct {
	MrpRunID     string
	SupplyType   string
	Status       string
	PlanStrategy string
	PlanTrackNo  string
	Page         int
	PageSize     int
}

type PlanOrderView struct {
	model.PlanOrder
	ItemCode    string     `json:"itemCode,omitempty"`
	ItemName    string     `json:"itemName,omitempty"`
	Spec        string     `json:"spec,omitempty"`
	UnitName    string     `json:"unitName,omitempty"`
	CoverFileID *uuid.UUID `json:"coverFileId,omitempty"`
}

type UpdatePlanOrderReq struct {
	Qty           *decimal.Decimal `json:"qty"`
	PlanStartDate *time.Time       `json:"planStartDate"`
	PlanEndDate   *time.Time       `json:"planEndDate"`
	BomID         *uuid.UUID       `json:"bomId"`
	Priority      *int             `json:"priority"`
	Remark        *string          `json:"remark"`
}

type ReleaseOrdersReq struct {
	OrderIDs           []uuid.UUID          `json:"orderIds" binding:"required,min=1"`
	BuyTarget          string               `json:"buyTarget"` // pr (默认) | rfq
	MergeBuy           bool                 `json:"mergeBuy"`  // true 时多条外购计划订单合并为一张 PR/RFQ
	SupplierOverrides  map[string]uuid.UUID `json:"supplierOverrides,omitempty"` // itemId -> supplierId
	TargetWhID         *uuid.UUID           `json:"targetWhId,omitempty"`
	AutoAuditMO        bool                 `json:"autoAuditMo"`
}

type ReleasedBillInfo struct {
	PlanOrderIDs []uuid.UUID     `json:"planOrderIds"`
	TargetType   string          `json:"targetType"`
	TargetBillID uuid.UUID       `json:"targetBillId"`
	TargetBillNo string          `json:"targetBillNo"`
	DocStatus    string          `json:"docStatus"`
	Qty          decimal.Decimal `json:"qty"`
}

func (s *Service) ListPlanOrders(ctx context.Context, q PlanOrderQuery) ([]PlanOrderView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PlanOrder{})
	if q.MrpRunID != "" {
		if id, err := uuid.Parse(q.MrpRunID); err == nil {
			db = db.Where("mrp_run_id = ?", id)
		}
	}
	if q.SupplyType != "" {
		db = db.Where("supply_type = ?", q.SupplyType)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.PlanStrategy != "" {
		db = db.Where("plan_strategy = ?", q.PlanStrategy)
	}
	if trk := strings.TrimSpace(q.PlanTrackNo); trk != "" {
		db = db.Where("plan_track_no ILIKE ?", "%"+trk+"%")
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PlanOrder
	if err := db.Order("plan_start_date ASC, priority ASC, created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return s.enrichPlanOrders(ctx, rows), total, nil
}

func (s *Service) UpdatePlanOrder(ctx context.Context, id uuid.UUID, req UpdatePlanOrderReq) (*PlanOrderView, error) {
	db := pgdb.DB(ctx)
	var row model.PlanOrder
	if err := db.Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("plan.err.orderNotFound")
		}
		return nil, err
	}
	if row.Status == model.PlanOrderReleased || row.Status == model.PlanOrderCancelled {
		return nil, httpx.BadRequest("已投放或已取消的计划订单不可编辑")
	}
	updates := map[string]any{"updated_by": currentUserID(ctx), "updated_at": time.Now()}
	if req.Qty != nil {
		if !req.Qty.IsPositive() {
			return nil, httpx.BadRequest("计划数量必须大于 0")
		}
		updates["qty"] = *req.Qty
	}
	if req.PlanStartDate != nil {
		updates["plan_start_date"] = *req.PlanStartDate
	}
	if req.PlanEndDate != nil {
		updates["plan_end_date"] = *req.PlanEndDate
	}
	if req.BomID != nil {
		updates["bom_id"] = req.BomID
	}
	if req.Priority != nil && *req.Priority > 0 {
		updates["priority"] = *req.Priority
	}
	if req.Remark != nil {
		updates["remark"] = strings.TrimSpace(*req.Remark)
	}
	if err := db.Model(&row).Updates(updates).Error; err != nil {
		return nil, err
	}
	_ = db.Where("id = ?", id).First(&row).Error
	views := s.enrichPlanOrders(ctx, []model.PlanOrder{row})
	return &views[0], nil
}

func (s *Service) ConfirmPlanOrders(ctx context.Context, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, httpx.BadRequest("请选择需要确认的计划订单")
	}
	res := pgdb.DB(ctx).Model(&model.PlanOrder{}).
		Where("id IN ? AND status = ?", ids, model.PlanOrderSuggested).
		Updates(map[string]any{
			"status":     model.PlanOrderConfirmed,
			"updated_by": currentUserID(ctx),
			"updated_at": time.Now(),
		})
	return res.RowsAffected, res.Error
}

func (s *Service) CancelPlanOrders(ctx context.Context, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, httpx.BadRequest("请选择需要取消的计划订单")
	}
	res := pgdb.DB(ctx).Model(&model.PlanOrder{}).
		Where("id IN ? AND status IN ?", ids, []string{model.PlanOrderSuggested, model.PlanOrderConfirmed}).
		Updates(map[string]any{
			"status":     model.PlanOrderCancelled,
			"updated_by": currentUserID(ctx),
			"updated_at": time.Now(),
		})
	return res.RowsAffected, res.Error
}

// ReleaseOrders 将计划订单投放为生产订单（make→mfg_order）或采购申请/询价单（buy→pur_requisition / pur_rfq）。
func (s *Service) ReleaseOrders(ctx context.Context, req ReleaseOrdersReq) ([]ReleasedBillInfo, error) {
	db := pgdb.DB(ctx)
	var rows []model.PlanOrder
	if err := db.Where("id IN ? AND status IN ?", req.OrderIDs, []string{model.PlanOrderSuggested, model.PlanOrderConfirmed}).
		Order("plan_start_date ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, httpx.BadRequest("没有可投放的计划订单（仅建议/已确认状态可投放）")
	}

	makeOrders := make([]model.PlanOrder, 0)
	buyOrders := make([]model.PlanOrder, 0)
	for _, r := range rows {
		if r.SupplyType == mdmapi.SupplyTypeMake {
			makeOrders = append(makeOrders, r)
		} else {
			buyOrders = append(buyOrders, r)
		}
	}

	results := make([]ReleasedBillInfo, 0)

	// 1. 投放自制计划订单 → 生产订单（mfg_order）
	for _, mo := range makeOrders {
		if s.mfg == nil {
			return nil, httpx.BadRequest("生产模块未启用，无法投放生产订单")
		}
		start := mo.PlanStartDate
		end := mo.PlanEndDate
		srcID := mo.ID
		resp, err := s.mfg.CreateOrderDraft(ctx, mfgapi.CreateOrderDraftReq{
			BillDate:      time.Now(),
			ItemID:        mo.ItemID,
			BomID:         mo.BomID,
			UnitID:        mo.UnitID,
			PlanQty:       mo.Qty,
			PlanStartDate: &start,
			PlanEndDate:   &end,
			TargetWhID:    req.TargetWhID,
			PlanTrackNo:   mo.PlanTrackNo,
			Priority:      mo.Priority,
			SourceChannel: docstate.ChannelPush,
			SrcType:       billtype.PlanOrder,
			SrcID:         &srcID,
			SrcLineID:     &srcID,
			RuleCode:      "plan_order_to_mfg",
			AutoAudit:     req.AutoAuditMO,
			Remark:        fmt.Sprintf("由计划订单 %s 投放", mo.BillNo),
		})
		if err != nil {
			return nil, err
		}
		targetID := resp.OrderID
		_ = db.Model(&model.PlanOrder{}).Where("id = ?", mo.ID).Updates(map[string]any{
			"status":           model.PlanOrderReleased,
			"target_bill_type": billtype.MfgOrder,
			"target_bill_id":   &targetID,
			"target_bill_no":   resp.BillNo,
			"updated_by":       currentUserID(ctx),
			"updated_at":       time.Now(),
		}).Error
		results = append(results, ReleasedBillInfo{
			PlanOrderIDs: []uuid.UUID{mo.ID},
			TargetType:   billtype.MfgOrder,
			TargetBillID: resp.OrderID,
			TargetBillNo: resp.BillNo,
			DocStatus:    resp.DocStatus,
			Qty:          mo.Qty,
		})
	}

	// 2. 投放外购计划订单 → 采购申请（pur_requisition）或询价单（pur_rfq）
	if len(buyOrders) > 0 {
		if s.pur == nil {
			return nil, httpx.BadRequest("采购模块未启用，无法投放采购单据")
		}
		buyTarget := strings.TrimSpace(req.BuyTarget)
		if buyTarget == "" {
			buyTarget = "pr"
		}

		// 若开启 mergeBuy，合并同物料数量为一张 PR/RFQ
		if buyTarget == "rfq" {
			rfqLines := make([]purapi.DraftRfqLineReq, 0, len(buyOrders))
			planIDs := make([]uuid.UUID, 0, len(buyOrders))
			totalQty := decimal.Zero
			for _, bo := range buyOrders {
				d := bo.PlanEndDate
				rfqLines = append(rfqLines, purapi.DraftRfqLineReq{
					ItemID:       bo.ItemID,
					UnitID:       bo.UnitID,
					Qty:          bo.Qty,
					RequiredDate: &d,
					Remark:       fmt.Sprintf("来自计划订单 %s", bo.BillNo),
				})
				planIDs = append(planIDs, bo.ID)
				totalQty = totalQty.Add(bo.Qty)
			}
			rfqRes, err := s.pur.CreateRfqDraft(ctx, purapi.CreateRfqDraftReq{
				BillDate: time.Now(),
				Title:    fmt.Sprintf("计划需求合并询价（%d 条计划）", len(buyOrders)),
				Remark:   "MRP 外购计划订单合并投放询价",
				Lines:    rfqLines,
			})
			if err != nil {
				return nil, err
			}
			targetID := rfqRes.BillID
			_ = db.Model(&model.PlanOrder{}).Where("id IN ?", planIDs).Updates(map[string]any{
				"status":           model.PlanOrderReleased,
				"target_bill_type": billtype.PurRFQ,
				"target_bill_id":   &targetID,
				"target_bill_no":   rfqRes.BillNo,
				"updated_by":       currentUserID(ctx),
				"updated_at":       time.Now(),
			}).Error
			results = append(results, ReleasedBillInfo{
				PlanOrderIDs: planIDs,
				TargetType:   billtype.PurRFQ,
				TargetBillID: rfqRes.BillID,
				TargetBillNo: rfqRes.BillNo,
				DocStatus:    rfqRes.DocStatus,
				Qty:          totalQty,
			})
		} else {
			// 默认投放采购申请（合并为一张 PR，保留每行 bill_link）
			prLines := make([]purapi.DraftRequisitionLineReq, 0, len(buyOrders))
			planIDs := make([]uuid.UUID, 0, len(buyOrders))
			totalQty := decimal.Zero
			var trackNo string
			var earliest time.Time

			for _, bo := range buyOrders {
				if trackNo == "" && bo.PlanTrackNo != "" {
					trackNo = bo.PlanTrackNo
				}
				if earliest.IsZero() || bo.PlanEndDate.Before(earliest) {
					earliest = bo.PlanEndDate
				}
				d := bo.PlanEndDate
				var sugSup *uuid.UUID
				if supID, ok := req.SupplierOverrides[bo.ItemID.String()]; ok && supID != uuid.Nil {
					idCopy := supID
					sugSup = &idCopy
				}
				prLines = append(prLines, purapi.DraftRequisitionLineReq{
					ItemID:              bo.ItemID,
					UnitID:              bo.UnitID,
					Qty:                 bo.Qty,
					SuggestedSupplierID: sugSup,
					TaxRate:             decimal.NewFromInt(13),
					RequiredDate:        &d,
					SrcType:             billtype.PlanOrder,
					SrcID:               bo.ID,
					SrcLineID:           bo.ID,
					RuleCode:            "plan_order_to_pr",
					Remark:              fmt.Sprintf("来自计划订单 %s", bo.BillNo),
				})
				planIDs = append(planIDs, bo.ID)
				totalQty = totalQty.Add(bo.Qty)
			}
			prRes, err := s.pur.CreateRequisitionDraft(ctx, purapi.CreateRequisitionDraftReq{
				BillDate:      time.Now(),
				RequiredDate:  &earliest,
				SourceChannel: docstate.ChannelPush,
				PlanTrackNo:   trackNo,
				Remark:        fmt.Sprintf("由 %d 条外购计划订单合并投放", len(buyOrders)),
				Lines:         prLines,
			})
			if err != nil {
				return nil, err
			}
			targetID := prRes.BillID
			_ = db.Model(&model.PlanOrder{}).Where("id IN ?", planIDs).Updates(map[string]any{
				"status":           model.PlanOrderReleased,
				"target_bill_type": billtype.PurRequisition,
				"target_bill_id":   &targetID,
				"target_bill_no":   prRes.BillNo,
				"updated_by":       currentUserID(ctx),
				"updated_at":       time.Now(),
			}).Error
			results = append(results, ReleasedBillInfo{
				PlanOrderIDs: planIDs,
				TargetType:   billtype.PurRequisition,
				TargetBillID: prRes.BillID,
				TargetBillNo: prRes.BillNo,
				DocStatus:    prRes.DocStatus,
				Qty:          totalQty,
			})
		}
	}

	return results, nil
}

// QuickPlanFromSales 实现 planapi.Service：销售一键“下达生产”快捷通道（docs/25 §5）。
// 一次操作完成：读取销售单 → 建需求 → 跑单据级 MRP → 估算采购成本 → 投放 MO（及可选缺料 PR）。
func (s *Service) QuickPlanFromSales(ctx context.Context, req planapi.QuickPlanFromSalesReq) (*planapi.QuickPlanFromSalesResp, error) {
	if s.sal == nil {
		return nil, httpx.BadRequest("销售模块未启用")
	}
	doc, err := s.sal.GetDemandSource(ctx, req.SourceType, req.SourceID)
	if err != nil {
		return nil, err
	}
	if len(doc.Lines) == 0 {
		return nil, httpx.BadRequest("来源单据无有效物料明细")
	}

	strategy := strings.TrimSpace(req.PlanStrategy)
	if strategy == "" {
		strategy = model.StrategyMTO
	}
	trackNo := strings.TrimSpace(doc.PlanTrackNo)
	if strategy == model.StrategyMTO && trackNo == "" {
		trackNo = "TRK-" + doc.BillNo
	}

	resp := &planapi.QuickPlanFromSalesResp{
		DryRun:       req.DryRun,
		SourceType:   doc.SourceType,
		SourceID:     doc.SourceID,
		SourceBillNo: doc.BillNo,
		PlanTrackNo:  trackNo,
	}

	// DryRun 预览模式：直接展开各成品并估算采购成本，不落库
	if req.DryRun {
		itemReqs := make([]purapi.PriceCandidateLineReq, 0)
		for _, ln := range doc.Lines {
			remain := ln.BaseQty.Sub(ln.DeliveredQty)
			if !remain.IsPositive() {
				continue
			}
			resp.MakePlanCount++
			if s.mdm != nil {
				if bomSum, err := s.mdm.GetDefaultBom(ctx, ln.ItemID); err == nil && bomSum != nil {
					if exploded, err := s.mdm.ExplodeBom(ctx, bomSum.ID, remain, mdmapi.BomExplodeOpts{
						MultiLevel:   true,
						MergeSame:    true,
						IncludeScrap: true,
					}); err == nil {
						for _, ex := range exploded {
							if ex.SupplyType != mdmapi.SupplyTypeMake {
								resp.BuyPlanCount++
								itemReqs = append(itemReqs, purapi.PriceCandidateLineReq{ItemID: ex.ChildItemID, Qty: ex.NetQty})
							}
						}
					}
				}
			}
		}
		if s.pur != nil && len(itemReqs) > 0 {
			if pc, err := s.pur.PriceCandidates(ctx, purapi.PriceCandidatesReq{Lines: itemReqs}); err == nil && pc != nil {
				resp.EstPurExclTax = pc.RecommendedPlan.Amount
				resp.EstPurInclTax = pc.RecommendedPlan.AmountWithTax
			}
		}
		mask.Apply(ctx, resp)
		return resp, nil
	}

	// 正式落地：1. 写入需求池 2. 执行单据级 MRP 3. 投放 MO（与可选 PR）
	demandIDs := make([]uuid.UUID, 0, len(doc.Lines))
	for _, ln := range doc.Lines {
		remain := ln.BaseQty.Sub(ln.DeliveredQty)
		if !remain.IsPositive() {
			continue
		}
		reqDate := doc.BillDate.AddDate(0, 0, 7)
		if ln.ExpectedDate != nil {
			reqDate = *ln.ExpectedDate
		}
		billNo, _ := s.nextCode(ctx, billtype.PlanDemand, "DMD")
		srcID := doc.SourceID
		srcLineID := ln.LineID
		d := &model.PlanDemand{
			BillNo:       billNo,
			DemandType:   doc.SourceType,
			SourceType:   doc.SourceType,
			SourceID:     &srcID,
			SourceLineID: &srcLineID,
			SourceBillNo: doc.BillNo,
			CustomerID:   doc.CustomerID,
			ItemID:       ln.ItemID,
			UnitID:       ln.UnitID,
			Qty:          remain,
			NetQty:       remain,
			RequiredDate: reqDate,
			PlanStrategy: strategy,
			PlanTrackNo:  trackNo,
			Priority:     3,
			Status:       "open",
			Remark:       fmt.Sprintf("销售一键下达生产：%s", doc.BillNo),
		}
		if err := pgdb.DB(ctx).Create(d).Error; err != nil {
			return nil, err
		}
		demandIDs = append(demandIDs, d.ID)
	}

	mrpRes, err := s.RunMRP(ctx, RunMRPReq{
		RunMode:           strategy,
		DemandIDs:         demandIDs,
		IncludeExpectedIn: true,
		ScopeDesc:         fmt.Sprintf("销售单 %s 一键下达生产", doc.BillNo),
	})
	if err != nil {
		return nil, err
	}
	runID := mrpRes.Run.ID
	resp.MrpRunID = &runID
	resp.MakePlanCount = mrpRes.Run.MakeCount
	resp.BuyPlanCount = mrpRes.Run.BuyCount

	// 收集需要投放的计划订单
	toRelease := make([]uuid.UUID, 0, len(mrpRes.Orders))
	for _, o := range mrpRes.Orders {
		if o.SupplyType == mdmapi.SupplyTypeMake || req.AutoCreateShortPR {
			toRelease = append(toRelease, o.ID)
		}
	}
	if len(toRelease) > 0 {
		released, err := s.ReleaseOrders(ctx, ReleaseOrdersReq{
			OrderIDs:    toRelease,
			BuyTarget:   "pr",
			MergeBuy:    true,
			TargetWhID:  req.TargetWhID,
			AutoAuditMO: req.AutoAuditMO,
		})
		if err != nil {
			return nil, err
		}
		for _, r := range released {
			resp.GeneratedOrders = append(resp.GeneratedOrders, planapi.QuickPlanOrderSummary{
				BillType:  r.TargetType,
				BillID:    r.TargetBillID,
				BillNo:    r.TargetBillNo,
				Qty:       r.Qty,
				DocStatus: r.DocStatus,
			})
		}
	}

	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) enrichPlanOrders(ctx context.Context, rows []model.PlanOrder) []PlanOrderView {
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]PlanOrderView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		out = append(out, PlanOrderView{
			PlanOrder:   r,
			ItemCode:    it.ItemCode,
			ItemName:    it.ItemName,
			Spec:        it.Spec,
			UnitName:    it.BaseUnitName,
			CoverFileID: it.CoverFileID,
		})
	}
	return out
}
