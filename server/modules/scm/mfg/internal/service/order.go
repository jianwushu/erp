package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	invapi "base-admin/modules/scm/inv/api"
	mfgapi "base-admin/modules/scm/mfg/api"
	"base-admin/modules/scm/mfg/model"
	purapi "base-admin/modules/scm/pur/api"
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
)

// ============================================================================
// 生产订单（mfg_order）DTO 与 CRUD
// ============================================================================

type OrderQuery struct {
	BillNo      string
	DocStatus   string
	MfgStatus   string
	PlanTrackNo string
	ItemID      string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
}

type OrderBomInput struct {
	BomItemID   *uuid.UUID      `json:"bomItemId"`
	ChildItemID uuid.UUID       `json:"childItemId" binding:"required"`
	UnitID      uuid.UUID       `json:"unitId"`
	QtyPer      decimal.Decimal `json:"qtyPer"`
	ScrapRate   decimal.Decimal `json:"scrapRate"`
	RequiredQty decimal.Decimal `json:"requiredQty"`
	IssueWhID   *uuid.UUID      `json:"issueWhId"`
	IsKey       bool            `json:"isKey"`
	Remark      string          `json:"remark"`
}

type SaveOrderReq struct {
	BillDate      time.Time       `json:"billDate"`
	ItemID        uuid.UUID       `json:"itemId" binding:"required"`
	BomID         *uuid.UUID      `json:"bomId"`
	UnitID        uuid.UUID       `json:"unitId"`
	PlanQty       decimal.Decimal `json:"planQty" binding:"required"`
	PlanStartDate *time.Time      `json:"planStartDate"`
	PlanEndDate   *time.Time      `json:"planEndDate"`
	PlanTrackNo   string          `json:"planTrackNo"`
	TargetWhID    *uuid.UUID      `json:"targetWhId"`
	OwnerID       *uuid.UUID      `json:"ownerId"`
	DeptID        *uuid.UUID      `json:"deptId"`
	Priority      int             `json:"priority"`
	SourceChannel string          `json:"sourceChannel"`
	SrcType       string          `json:"srcType"`
	SrcID         *uuid.UUID      `json:"srcId"`
	SrcLineID     *uuid.UUID      `json:"srcLineId"`
	Remark        string          `json:"remark"`
	Boms          []OrderBomInput `json:"boms"`
}

// BomRelatedDoc 用料行缺口已生成的关联单据（采购申请 / 下级生产订单）。
type BomRelatedDoc struct {
	DocType   string          `json:"docType"` // pur_requisition | mfg_order
	DocID     uuid.UUID       `json:"docId"`
	BillNo    string          `json:"billNo"`
	DocStatus string          `json:"docStatus"`
	Qty       decimal.Decimal `json:"qty"`
	Active    bool            `json:"active"` // 未删除、未作废、未关闭
}

type OrderBomView struct {
	model.MfgOrderBom
	ItemCode     string          `json:"itemCode,omitempty"`
	ItemName     string          `json:"itemName,omitempty"`
	Spec         string          `json:"spec,omitempty"`
	UnitName     string          `json:"unitName,omitempty"`
	SupplyType   string          `json:"supplyType"`
	OnHandQty    decimal.Decimal `json:"onHandQty"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	InTransitQty decimal.Decimal `json:"inTransitQty"`
	PendingQty   decimal.Decimal `json:"pendingQty"`
	RelatedDocs  []BomRelatedDoc `json:"relatedDocs"`
	CoverFileID  *uuid.UUID      `json:"coverFileId,omitempty"`
	IssueWhName  string          `json:"issueWhName,omitempty"`
}

type OrderView struct {
	ID             uuid.UUID       `json:"id"`
	BillNo         string          `json:"billNo"`
	BillDate       time.Time       `json:"billDate"`
	ItemID         uuid.UUID       `json:"itemId"`
	ItemCode       string          `json:"itemCode,omitempty"`
	ItemName       string          `json:"itemName,omitempty"`
	Spec           string          `json:"spec,omitempty"`
	UnitName       string          `json:"unitName,omitempty"`
	BomID          *uuid.UUID      `json:"bomId,omitempty"`
	BomVersion     string          `json:"bomVersion"`
	BomCoverFileID *uuid.UUID      `json:"bomCoverFileId,omitempty"`
	UnitID         uuid.UUID       `json:"unitId"`
	PlanQty        decimal.Decimal `json:"planQty"`
	CompletedQty   decimal.Decimal `json:"completedQty"`
	ScrapQty       decimal.Decimal `json:"scrapQty"`
	PlanStartDate  *time.Time      `json:"planStartDate,omitempty"`
	PlanEndDate    *time.Time      `json:"planEndDate,omitempty"`
	PlanTrackNo    string          `json:"planTrackNo"`
	TargetWhID     *uuid.UUID      `json:"targetWhId,omitempty"`
	TargetWhName   string          `json:"targetWhName,omitempty"`
	OwnerID        *uuid.UUID      `json:"ownerId,omitempty"`
	DeptID         *uuid.UUID      `json:"deptId,omitempty"`
	Priority       int             `json:"priority"`
	DocStatus      string          `json:"docStatus"`
	MfgStatus      string          `json:"mfgStatus"`
	ExecStatus     string          `json:"execStatus"`
	Closed         bool            `json:"closed"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status             string                  `json:"status"`
	StatusLabel        string                  `json:"statusLabel"`
	StatusTag          string                  `json:"statusTag"`
	CloseReason        string                  `json:"closeReason,omitempty"`
	SourceChannel      string                  `json:"sourceChannel"`
	StockLines         []mfgapi.OrderStockLine `json:"stockLines,omitempty"`
	EstMaterialCost    *decimal.Decimal        `json:"estMaterialCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstLaborCost       *decimal.Decimal        `json:"estLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstOverheadCost    *decimal.Decimal        `json:"estOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstTotalCost       *decimal.Decimal        `json:"estTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstUnitCost        *decimal.Decimal        `json:"estUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualMaterialCost *decimal.Decimal        `json:"actualMaterialCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualLaborCost    *decimal.Decimal        `json:"actualLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualOverheadCost *decimal.Decimal        `json:"actualOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualTotalCost    *decimal.Decimal        `json:"actualTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualReceiptCost  *decimal.Decimal        `json:"actualReceiptCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark             string                  `json:"remark"`
	Version            int                     `json:"version"`
	RemainPickQty      decimal.Decimal         `json:"remainPickQty"`
	ApprovedAt         *time.Time              `json:"approvedAt,omitempty"`
	ReleasedAt         *time.Time              `json:"releasedAt,omitempty"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
}

type OrderDetailResp struct {
	OrderView
	auditmeta.Names
	Boms      []OrderBomView    `json:"boms"`
	Shortages []ShortageLogView `json:"shortages"`
}

func (s *Service) ListOrders(ctx context.Context, q OrderQuery) ([]OrderView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.MfgOrder{})
	if kw := strings.TrimSpace(q.BillNo); kw != "" {
		db = db.Where("bill_no ILIKE ?", "%"+kw+"%")
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.MfgStatus != "" {
		db = db.Where("mfg_status = ?", q.MfgStatus)
	}
	if trk := strings.TrimSpace(q.PlanTrackNo); trk != "" {
		db = db.Where("plan_track_no ILIKE ?", "%"+trk+"%")
	}
	if q.ItemID != "" {
		if id, err := uuid.Parse(q.ItemID); err == nil {
			db = db.Where("item_id = ?", id)
		}
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.MfgOrder, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.MfgOrder
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	views := s.enrichOrderViews(ctx, rows)
	mask.Apply(ctx, &views)
	return views, total, nil
}

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.MfgOrder
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		return nil, err
	}
	var boms []model.MfgOrderBom
	if err := db.Where("order_id = ?", id).Order("line_no ASC").Find(&boms).Error; err != nil {
		return nil, err
	}
	var logs []model.MfgShortageLog
	if err := db.Where("order_id = ?", id).Order("created_at DESC").Find(&logs).Error; err != nil {
		return nil, err
	}

	views := s.enrichOrderViews(ctx, []model.MfgOrder{head})
	bomViews := s.enrichBomViews(ctx, boms)
	s.fillBomInventoryInfo(ctx, head, bomViews)
	s.fillBomShortageInfo(ctx, head.ID, bomViews)
	resp := &OrderDetailResp{
		OrderView: views[0],
		Names:     auditmeta.ResolveNames(ctx, head.DeptID, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		Boms:      bomViews,
		Shortages: s.enrichShortageViews(ctx, logs),
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// BuildOrderDraftSourceLink 构建跨模块/下级生产订单的上游 bill_link 关系；
// 生产订单缺料补产（mfg_order -> mfg_order）属于子件补料关系，强制 TraceOnly=true，避免占用或反写父工单完工进度。
func BuildOrderDraftSourceLink(req mfgapi.CreateOrderDraftReq, orderID uuid.UUID) (billapi.LinkInput, bool) {
	if req.SrcType == "" || req.SrcID == nil || *req.SrcID == uuid.Nil {
		return billapi.LinkInput{}, false
	}
	srcLineID := *req.SrcID
	if req.SrcLineID != nil && *req.SrcLineID != uuid.Nil {
		srcLineID = *req.SrcLineID
	}
	ruleCode := req.RuleCode
	if ruleCode == "" {
		ruleCode = req.SrcType + "_to_mfg"
	}
	return billapi.LinkInput{
		SrcType:   req.SrcType,
		SrcID:     *req.SrcID,
		SrcLineID: srcLineID,
		TgtLineID: orderID,
		Qty:       req.PlanQty,
		RuleCode:  ruleCode,
		TraceOnly: req.TraceOnly || req.SrcType == billtype.MfgOrder,
	}, true
}

// CreateOrderDraft 实现 mfgapi.Service，供销售一键下达生产、缺料补产和 MCP 调用。
func (s *Service) CreateOrderDraft(ctx context.Context, req mfgapi.CreateOrderDraftReq) (*mfgapi.CreateOrderDraftResp, error) {
	srcChan := strings.TrimSpace(req.SourceChannel)
	if srcChan == "" {
		srcChan = docstate.ChannelSystem
	}
	detail, err := s.CreateOrder(ctx, SaveOrderReq{
		BillDate:      req.BillDate,
		ItemID:        req.ItemID,
		BomID:         req.BomID,
		UnitID:        req.UnitID,
		PlanQty:       req.PlanQty,
		PlanStartDate: req.PlanStartDate,
		PlanEndDate:   req.PlanEndDate,
		PlanTrackNo:   req.PlanTrackNo,
		TargetWhID:    req.TargetWhID,
		Priority:      req.Priority,
		SourceChannel: srcChan,
		SrcType:       req.SrcType,
		SrcID:         req.SrcID,
		SrcLineID:     req.SrcLineID,
		Remark:        req.Remark,
	})
	if err != nil {
		return nil, err
	}

	// 建立上游 bill_link（如 sal_order -> mfg_order；mfg_order -> mfg_order 仅追溯 TraceOnly）
	if s.bill != nil {
		if linkIn, ok := BuildOrderDraftSourceLink(req, detail.ID); ok {
			_ = s.inTx(ctx, func(txCtx context.Context) error {
				return s.bill.Link(txCtx, billtype.MfgOrder, detail.ID, detail.DocStatus, []billapi.LinkInput{linkIn})
			})
		}
	}

	if req.AutoAudit {
		if audited, err := s.AuditOrder(ctx, detail.ID); err == nil && audited != nil {
			detail = audited
		}
	}
	return &mfgapi.CreateOrderDraftResp{
		OrderID:    detail.ID,
		BillNo:     detail.BillNo,
		DocStatus:  detail.DocStatus,
		MfgStatus:  detail.MfgStatus,
		StockLines: detail.StockLines,
	}, nil
}

// CreateSubOrderFromShortage 把一条自制件缺料行按净缺口（缺口量 − 已下达生产量）生成下级生产订单草稿。
func (s *Service) CreateSubOrderFromShortage(ctx context.Context, orderID, bomID uuid.UUID) (*mfgapi.CreateOrderDraftResp, error) {
	db := pgdb.DB(ctx)
	var head model.MfgOrder
	if err := db.Where("id = ?", orderID).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		return nil, err
	}
	if head.Closed || head.MfgStatus == docstate.MfgClosed || head.MfgStatus == docstate.MfgFinished {
		return nil, httpx.BadRequest("已完工或已结案的生产订单禁止缺料补产")
	}
	var bom model.MfgOrderBom
	if err := db.Where("id = ? AND order_id = ?", bomID, orderID).First(&bom).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.BadRequest("生产订单用料行不存在")
		}
		return nil, err
	}
	if s.mdm != nil {
		items, err := s.mdm.GetItems(ctx, []uuid.UUID{bom.ChildItemID})
		if err != nil {
			return nil, err
		}
		if it, ok := items[bom.ChildItemID]; ok && it.SupplyType != mdmapi.SupplyTypeMake {
			return nil, httpx.BadRequest("该用料为非自制件，请走采购补料")
		}
	}
	arr := s.collectBomArrangement(ctx, head.ID, []model.MfgOrderBom{bom})
	net := bom.ShortageQty.Sub(arr.prQty[bom.ID]).Sub(arr.moQty[bom.ID])
	if !net.IsPositive() {
		return nil, httpx.BadRequest("该用料缺口已全部安排补料，无需重复建单")
	}
	req := mfgapi.CreateOrderDraftReq{
		BillDate:      time.Now(),
		ItemID:        bom.ChildItemID,
		PlanQty:       net,
		PlanTrackNo:   head.PlanTrackNo,
		SourceChannel: docstate.ChannelSystem,
		SrcType:       billtype.MfgOrder,
		SrcID:         &head.ID,
		SrcLineID:     &bom.ID,
		RuleCode:      "mfg_shortage_to_mo",
		TraceOnly:     true,
		Remark:        "工单 " + head.BillNo + " 缺料自制补产",
	}
	if head.PlanStartDate != nil {
		end := *head.PlanStartDate
		start := end.AddDate(0, 0, -7)
		req.PlanEndDate = &end
		req.PlanStartDate = &start
	}
	return s.CreateOrderDraft(ctx, req)
}

func (s *Service) CreateOrder(ctx context.Context, req SaveOrderReq) (*OrderDetailResp, error) {
	if !req.PlanQty.IsPositive() {
		return nil, httpx.BadRequest("计划生产数量必须大于 0")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	priority := req.Priority
	if priority <= 0 {
		priority = 5
	}
	srcChan := strings.TrimSpace(req.SourceChannel)
	if srcChan == "" {
		srcChan = docstate.ChannelManual
	}

	// 解析物料与默认 BOM
	var itemInfo mdmapi.ItemInfo
	if s.mdm != nil {
		items, err := s.mdm.GetItems(ctx, []uuid.UUID{req.ItemID})
		if err != nil {
			return nil, err
		}
		var ok bool
		itemInfo, ok = items[req.ItemID]
		if !ok {
			return nil, httpx.BadRequest("产成品物料不存在")
		}
	}
	unitID := req.UnitID
	if unitID == uuid.Nil {
		unitID = itemInfo.BaseUnitID
	}
	targetWhID := req.TargetWhID
	if targetWhID == nil && itemInfo.DefaultWhID != nil {
		targetWhID = itemInfo.DefaultWhID
	}

	bomID := req.BomID
	var bomVersion string
	var bomCoverFileID *uuid.UUID
	if s.mdm != nil {
		var bomSum *mdmapi.BomSummary
		if bomID != nil && *bomID != uuid.Nil {
			bomSum, _ = s.mdm.GetBomSummary(ctx, *bomID)
		} else {
			bomSum, _ = s.mdm.GetDefaultBom(ctx, req.ItemID)
			if bomSum != nil {
				idCopy := bomSum.ID
				bomID = &idCopy
			}
		}
		if bomSum != nil {
			bomVersion = bomSum.Version
			bomCoverFileID = bomSum.CoverFileID
		}
	}

	// 展开 BOM 或使用前端手工微调行
	bomLines, err := s.buildOrderBomLines(ctx, bomID, req.PlanQty, req.Boms)
	if err != nil {
		return nil, err
	}

	// 估算材料、人工、制费与预计单位成本
	estMatCost, estLabor, estOverhead, estTotal, estUnit := s.estimateOrderCost(ctx, itemInfo, req.PlanQty, bomLines)

	billNo, err := s.nextCode(ctx, billtype.MfgOrder, "MO")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	head := &model.MfgOrder{
		BillNo:          billNo,
		BillDate:        billDate,
		ItemID:          req.ItemID,
		BomID:           bomID,
		BomVersion:      bomVersion,
		BomCoverFileID:  bomCoverFileID,
		UnitID:          unitID,
		PlanQty:         req.PlanQty,
		PlanStartDate:   req.PlanStartDate,
		PlanEndDate:     req.PlanEndDate,
		PlanTrackNo:     strings.TrimSpace(req.PlanTrackNo),
		TargetWhID:      targetWhID,
		OwnerID:         req.OwnerID,
		DeptID:          req.DeptID,
		Priority:        priority,
		DocStatus:       docstate.Draft,
		MfgStatus:       docstate.MfgPlanned,
		ExecStatus:      docstate.ExecNone,
		SourceChannel:   srcChan,
		SrcType:         strings.TrimSpace(req.SrcType),
		SrcID:           req.SrcID,
		SrcLineID:       req.SrcLineID,
		EstMaterialCost: estMatCost,
		EstLaborCost:    estLabor,
		EstOverheadCost: estOverhead,
		EstTotalCost:    estTotal,
		EstUnitCost:     estUnit,
		Remark:          strings.TrimSpace(req.Remark),
		Version:         1,
	}
	head.CreatedBy = uid
	head.UpdatedBy = uid

	err = s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Create(head).Error; err != nil {
			return err
		}
		for i := range bomLines {
			bomLines[i].OrderID = head.ID
			bomLines[i].LineNo = i + 1
		}
		if len(bomLines) > 0 {
			if err := db.Create(&bomLines).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, head.ID)
}

func (s *Service) UpdateOrder(ctx context.Context, id uuid.UUID, req SaveOrderReq) (*OrderDetailResp, error) {
	if !req.PlanQty.IsPositive() {
		return nil, httpx.BadRequest("计划生产数量必须大于 0")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if !docstate.CanEdit(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		if head.SrcType != "" && head.SrcLineID != nil && *head.SrcLineID != uuid.Nil {
			if req.ItemID != head.ItemID {
				return httpx.BadRequest("关联上游单据的生产订单禁止更换产成品物料")
			}
			if req.UnitID != uuid.Nil && req.UnitID != head.UnitID {
				return httpx.BadRequest("关联上游单据的生产订单禁止更换计量单位")
			}
		}

		var itemInfo mdmapi.ItemInfo
		if s.mdm != nil {
			items, _ := s.mdm.GetItems(txCtx, []uuid.UUID{req.ItemID})
			itemInfo = items[req.ItemID]
		}
		unitID := req.UnitID
		if unitID == uuid.Nil {
			if itemInfo.BaseUnitID != uuid.Nil {
				unitID = itemInfo.BaseUnitID
			} else {
				unitID = head.UnitID
			}
		}
		bomID := req.BomID
		bomVersion := head.BomVersion
		bomCoverFileID := head.BomCoverFileID
		if s.mdm != nil {
			if bomID != nil && *bomID != uuid.Nil {
				if bs, _ := s.mdm.GetBomSummary(txCtx, *bomID); bs != nil {
					bomVersion = bs.Version
					bomCoverFileID = bs.CoverFileID
				}
			} else if bs, _ := s.mdm.GetDefaultBom(txCtx, req.ItemID); bs != nil {
				idCopy := bs.ID
				bomID = &idCopy
				bomVersion = bs.Version
				bomCoverFileID = bs.CoverFileID
			} else {
				bomVersion = ""
				bomCoverFileID = nil
			}
		}

		bomLines, err := s.buildOrderBomLines(txCtx, bomID, req.PlanQty, req.Boms)
		if err != nil {
			return err
		}
		estMatCost, estLabor, estOverhead, estTotal, estUnit := s.estimateOrderCost(txCtx, itemInfo, req.PlanQty, bomLines)

		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = head.BillDate
		}
		priority := req.Priority
		if priority <= 0 {
			priority = head.Priority
		}
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":         billDate,
			"item_id":           req.ItemID,
			"bom_id":            bomID,
			"bom_version":       bomVersion,
			"bom_cover_file_id": bomCoverFileID,
			"unit_id":           unitID,
			"plan_qty":          req.PlanQty,
			"plan_start_date":   req.PlanStartDate,
			"plan_end_date":     req.PlanEndDate,
			"plan_track_no":     strings.TrimSpace(req.PlanTrackNo),
			"target_wh_id":      req.TargetWhID,
			"owner_id":          req.OwnerID,
			"dept_id":           req.DeptID,
			"priority":          priority,
			"est_material_cost": estMatCost,
			"est_labor_cost":    estLabor,
			"est_overhead_cost": estOverhead,
			"est_total_cost":    estTotal,
			"est_unit_cost":     estUnit,
			"remark":            strings.TrimSpace(req.Remark),
			"updated_by":        uid,
			"updated_at":        time.Now(),
			"version":           gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("order_id = ?", head.ID).Delete(&model.MfgOrderBom{}).Error; err != nil {
			return err
		}
		for i := range bomLines {
			bomLines[i].OrderID = head.ID
			bomLines[i].LineNo = i + 1
		}
		if len(bomLines) > 0 {
			if err := db.Create(&bomLines).Error; err != nil {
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

func (s *Service) DeleteOrder(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("mfg.err.docNotEditable")
		}
		if head.Closed {
			return httpx.BadRequest("已结案的生产订单不允许删除")
		}
		for _, ds := range []struct {
			table string
			label string
		}{
			{"mfg_pick", "生产领料单"},
			{"mfg_return", "生产退料单"},
			{"mfg_receipt", "生产完工入库单"},
		} {
			var cnt int64
			if err := db.Table(ds.table).Where("order_id = ? AND deleted_at IS NULL", head.ID).Count(&cnt).Error; err != nil {
				return err
			}
			if cnt > 0 {
				return httpx.BadRequest("生产订单已存在下游" + ds.label + "，请先删除或作废后再删除")
			}
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.MfgOrder, head.ID); err != nil {
				return err
			}
		}
		return db.Delete(&head).Error
	})
}

// SubmitOrder 提交生产订单审批：命中启用审批流则进入 pending，否则同事务直审。
func (s *Service) SubmitOrder(ctx context.Context, id uuid.UUID, comment string) (*OrderDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.MfgOrder,
		BillID:   id,
		Comment:  comment,
	}); err != nil {
		return nil, err
	}
	if err := s.autoReleaseOnApprove(ctx, id); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// AuditOrder 直审生产订单（跳过审批流）；若参数 mfg.order.auto_release_on_approve=true 则自动执行下达与库存预扣。
func (s *Service) AuditOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法审核", nil)
	}
	if _, err := s.bill.Audit(ctx, billapi.ActionReq{
		BillType: billtype.MfgOrder,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	if err := s.autoReleaseOnApprove(ctx, id); err != nil {
		// strict 模式下缺料被拒绝时，保留已审核(planned)状态并把错误透传给前端提示
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// autoReleaseOnApprove 审核通过后按参数自动下达预扣；保留 strict 缺料拒绝时已审核 planned 状态。
func (s *Service) autoReleaseOnApprove(ctx context.Context, id uuid.UUID) error {
	var head model.MfgOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return mfgStateErr(err)
	}
	if head.DocStatus != docstate.Approved || head.Closed || head.MfgStatus != docstate.MfgPlanned {
		return nil
	}
	autoRelease := true
	if s.bill != nil {
		autoRelease = s.bill.GetBool(ctx, "mfg.order.auto_release_on_approve", true)
	}
	if !autoRelease {
		return nil
	}
	_, err := s.ReleaseOrder(ctx, id)
	return err
}

// UnauditOrder 反审核生产订单（若已下达则先自动释放预扣），仅未开工/无下游单据允许反审核。
func (s *Service) UnauditOrder(ctx context.Context, id uuid.UUID) (*OrderDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.MfgOrder,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

// CloseOrder 关闭/结案生产订单并释放全部剩余库存预扣。
func (s *Service) CloseOrder(ctx context.Context, id uuid.UUID, reason string) (*OrderDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.Closed {
			return nil
		}
		if s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.MfgOrder, head.ID, nil); err != nil {
				return err
			}
		}
		if err := db.Model(&model.MfgOrderBom{}).Where("order_id = ?", head.ID).Update("reserved_qty", decimal.Zero).Error; err != nil {
			return err
		}
		now := time.Now()
		_ = db.Model(&model.MfgShortageLog{}).
			Where("order_id = ? AND resolved = false", head.ID).
			Updates(map[string]any{"resolved": true, "resolved_at": &now, "updated_at": now}).Error
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"closed":       true,
			"mfg_status":   docstate.MfgClosed,
			"closed_by":    uid,
			"closed_at":    &now,
			"close_reason": strings.TrimSpace(reason),
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) buildOrderBomLines(ctx context.Context, bomID *uuid.UUID, planQty decimal.Decimal, inputs []OrderBomInput) ([]model.MfgOrderBom, error) {
	if len(inputs) > 0 {
		out := make([]model.MfgOrderBom, 0, len(inputs))
		for i, in := range inputs {
			reqQty := in.RequiredQty
			if !reqQty.IsPositive() && in.QtyPer.IsPositive() {
				factor := decimal.NewFromInt(1).Add(in.ScrapRate.Div(hundred))
				reqQty = money.RoundQty(in.QtyPer.Mul(planQty).Mul(factor), 6)
			}
			qtyPer := in.QtyPer
			if !qtyPer.IsPositive() && reqQty.IsPositive() && planQty.IsPositive() {
				qtyPer = reqQty.Div(planQty).Round(6)
			}
			out = append(out, model.MfgOrderBom{
				LineNo:      i + 1,
				BomItemID:   in.BomItemID,
				ChildItemID: in.ChildItemID,
				UnitID:      in.UnitID,
				QtyPer:      qtyPer,
				ScrapRate:   in.ScrapRate,
				RequiredQty: reqQty,
				IssueWhID:   in.IssueWhID,
				IsKey:       in.IsKey,
				Remark:      strings.TrimSpace(in.Remark),
			})
		}
		return out, nil
	}
	if s.mdm == nil || bomID == nil || *bomID == uuid.Nil {
		return nil, nil
	}
	exploded, err := s.mdm.ExplodeBom(ctx, *bomID, planQty, mdmapi.BomExplodeOpts{
		MultiLevel:   false,
		MergeSame:    false,
		IncludeScrap: true,
	})
	if err != nil {
		return nil, err
	}
	out := make([]model.MfgOrderBom, 0, len(exploded))
	for i, ln := range exploded {
		bomItemID := ln.BomItemID
		qtyPer := decimal.Zero
		if planQty.IsPositive() {
			qtyPer = ln.NetQty.Div(planQty).Round(6)
		}
		out = append(out, model.MfgOrderBom{
			LineNo:      i + 1,
			BomItemID:   &bomItemID,
			ChildItemID: ln.ChildItemID,
			UnitID:      ln.UnitID,
			QtyPer:      qtyPer,
			ScrapRate:   ln.ScrapRate,
			RequiredQty: money.RoundQty(ln.NetQty, 6),
			IssueWhID:   ln.IssueWhID,
			IsKey:       ln.IsKey,
		})
	}
	return out, nil
}

func (s *Service) estimateOrderCost(ctx context.Context, item mdmapi.ItemInfo, planQty decimal.Decimal, boms []model.MfgOrderBom) (mat, labor, overhead, total, unit decimal.Decimal) {
	childIDs := make([]uuid.UUID, 0, len(boms))
	for _, b := range boms {
		childIDs = append(childIDs, b.ChildItemID)
	}
	var childMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(childIDs) > 0 {
		childMap, _ = s.mdm.GetItems(ctx, childIDs)
	}
	for _, b := range boms {
		var uCost decimal.Decimal
		if s.inv != nil {
			whID := uuid.Nil
			if b.IssueWhID != nil {
				whID = *b.IssueWhID
			}
			if avg, err := s.inv.GetAvgCost(ctx, whID, b.ChildItemID); err == nil && avg.IsPositive() {
				uCost = avg
			}
		}
		if !uCost.IsPositive() {
			ci := childMap[b.ChildItemID]
			if ci.RefPurPrice.IsPositive() {
				uCost = ci.RefPurPrice
			} else if ci.StdCost.IsPositive() {
				uCost = ci.StdCost
			}
		}
		mat = mat.Add(money.RoundAmount(b.RequiredQty.Mul(uCost)))
	}
	labor = money.RoundAmount(item.StdLaborCost.Mul(planQty))
	overhead = money.RoundAmount(item.StdOverheadCost.Mul(planQty))
	total = money.RoundAmount(mat.Add(labor).Add(overhead))
	if planQty.IsPositive() {
		unit = total.Div(planQty).Round(6)
	}
	return
}

func (s *Service) enrichOrderViews(ctx context.Context, rows []model.MfgOrder) []OrderView {
	orderIDs := make([]uuid.UUID, 0, len(rows))
	itemIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		orderIDs = append(orderIDs, r.ID)
		itemIDs = append(itemIDs, r.ItemID)
		if r.TargetWhID != nil {
			whIDs = append(whIDs, *r.TargetWhID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	var whMap map[uuid.UUID]mdmapi.WarehouseInfo
	if s.mdm != nil {
		if len(itemIDs) > 0 {
			itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		}
		if len(whIDs) > 0 {
			whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
		}
	}

	unapprovedPickByBom := make(map[uuid.UUID]decimal.Decimal)
	if s.bill != nil && len(orderIDs) > 0 {
		if pickLinks, err := s.bill.ListDownstreamLineLinks(ctx, billtype.MfgOrder, orderIDs, billtype.MfgPick); err == nil {
			for _, links := range pickLinks {
				for _, ln := range links {
					if ln.TgtStatus != docstate.Approved {
						unapprovedPickByBom[ln.SrcLineID] = unapprovedPickByBom[ln.SrcLineID].Add(ln.Qty)
					}
				}
			}
		}
	}

	remainPickByOrder := make(map[uuid.UUID]decimal.Decimal, len(orderIDs))
	bomsByOrder := make(map[uuid.UUID][]model.MfgOrderBom, len(orderIDs))
	if len(orderIDs) > 0 {
		var boms []model.MfgOrderBom
		if err := pgdb.DB(ctx).Where("order_id IN ?", orderIDs).Order("line_no ASC").Find(&boms).Error; err == nil {
			for _, b := range boms {
				bomsByOrder[b.OrderID] = append(bomsByOrder[b.OrderID], b)
			}
			remainPickByOrder = calcOrderRemainPickMap(boms, unapprovedPickByBom)
		}
	}
	stockByOrder := s.calcOrderStockLines(ctx, rows, bomsByOrder)

	out := make([]OrderView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		whName := ""
		if r.TargetWhID != nil {
			whName = whMap[*r.TargetWhID].WhName
		}
		var remainPick decimal.Decimal
		if r.DocStatus == docstate.Approved && !r.Closed &&
			r.MfgStatus != docstate.MfgPlanned &&
			r.MfgStatus != docstate.MfgFinished &&
			r.MfgStatus != docstate.MfgClosed {
			remainPick = remainPickByOrder[r.ID]
		}
		statusProj := docstate.Project(billtype.MfgOrder, docstate.Facts{
			DocStatus:  r.DocStatus,
			MfgStatus:  r.MfgStatus,
			ExecStatus: r.ExecStatus,
			Closed:     r.Closed,
		})
		out = append(out, OrderView{
			ID:                 r.ID,
			BillNo:             r.BillNo,
			BillDate:           r.BillDate,
			ItemID:             r.ItemID,
			ItemCode:           it.ItemCode,
			ItemName:           it.ItemName,
			Spec:               it.Spec,
			UnitName:           it.BaseUnitName,
			BomID:              r.BomID,
			BomVersion:         r.BomVersion,
			BomCoverFileID:     r.BomCoverFileID,
			UnitID:             r.UnitID,
			PlanQty:            r.PlanQty,
			CompletedQty:       r.CompletedQty,
			ScrapQty:           r.ScrapQty,
			PlanStartDate:      r.PlanStartDate,
			PlanEndDate:        r.PlanEndDate,
			PlanTrackNo:        r.PlanTrackNo,
			TargetWhID:         r.TargetWhID,
			TargetWhName:       whName,
			OwnerID:            r.OwnerID,
			DeptID:             r.DeptID,
			Priority:           r.Priority,
			DocStatus:          r.DocStatus,
			MfgStatus:          r.MfgStatus,
			ExecStatus:         r.ExecStatus,
			Closed:             r.Closed,
			Status:             string(statusProj.Status),
			StatusLabel:        statusProj.Label,
			StatusTag:          statusProj.Tag,
			CloseReason:        r.CloseReason,
			SourceChannel:      r.SourceChannel,
			StockLines:         stockByOrder[r.ID],
			EstMaterialCost:    decPtr(r.EstMaterialCost),
			EstLaborCost:       decPtr(r.EstLaborCost),
			EstOverheadCost:    decPtr(r.EstOverheadCost),
			EstTotalCost:       decPtr(r.EstTotalCost),
			EstUnitCost:        decPtr(r.EstUnitCost),
			ActualMaterialCost: decPtr(r.ActualMaterialCost),
			ActualLaborCost:    decPtr(r.ActualLaborCost),
			ActualOverheadCost: decPtr(r.ActualOverheadCost),
			ActualTotalCost:    decPtr(r.ActualTotalCost),
			ActualReceiptCost:  decPtr(r.ActualReceiptCost),
			Remark:             r.Remark,
			Version:            r.Version,
			RemainPickQty:      remainPick,
			ApprovedAt:         r.ApprovedAt,
			ReleasedAt:         r.ReleasedAt,
			CreatedAt:          r.CreatedAt,
			UpdatedAt:          r.UpdatedAt,
		})
	}
	return out
}

// calcOrderRemainPickMap 纯函数：按工单聚合各 BOM 行剩余可下推领料量（扣除已领净额与未审核领料草稿量）。
func calcOrderRemainPickMap(boms []model.MfgOrderBom, unapprovedPickByBom map[uuid.UUID]decimal.Decimal) map[uuid.UUID]decimal.Decimal {
	out := make(map[uuid.UUID]decimal.Decimal)
	for _, b := range boms {
		rem := b.RequiredQty.Sub(b.IssuedQty).Add(b.ReturnedQty).Sub(unapprovedPickByBom[b.ID])
		if rem.IsPositive() {
			out[b.OrderID] = out[b.OrderID].Add(rem)
		}
	}
	return out
}

// calcOrderStockLines 批量回填当前页工单用料行的实时可用库存（一次批量查询，缺料由前台按需求 − 可用 − 本单已预扣计算）。
func (s *Service) calcOrderStockLines(ctx context.Context, rows []model.MfgOrder, bomsByOrder map[uuid.UUID][]model.MfgOrderBom) map[uuid.UUID][]mfgapi.OrderStockLine {
	out := make(map[uuid.UUID][]mfgapi.OrderStockLine, len(rows))
	if s.inv == nil || len(bomsByOrder) == 0 {
		return out
	}
	itemSeen := make(map[uuid.UUID]struct{})
	itemIDs := make([]uuid.UUID, 0)
	whSeen := make(map[uuid.UUID]struct{})
	whIDs := make([]uuid.UUID, 0)
	appendWh := func(id uuid.UUID) {
		if id == uuid.Nil {
			return
		}
		if _, ok := whSeen[id]; !ok {
			whSeen[id] = struct{}{}
			whIDs = append(whIDs, id)
		}
	}
	for _, w := range s.resolveActiveWhIDs(ctx, nil) {
		appendWh(w)
	}
	for _, r := range rows {
		for _, b := range bomsByOrder[r.ID] {
			if _, ok := itemSeen[b.ChildItemID]; !ok {
				itemSeen[b.ChildItemID] = struct{}{}
				itemIDs = append(itemIDs, b.ChildItemID)
			}
			if b.IssueWhID != nil {
				appendWh(*b.IssueWhID)
			}
		}
		if len(whIDs) == 0 && r.TargetWhID != nil {
			appendWh(*r.TargetWhID)
		}
	}
	if len(itemIDs) == 0 {
		return out
	}
	sums, err := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
		WarehouseIDs:        whIDs,
		ItemIDs:             itemIDs,
		IncludeSupplyDemand: true,
	})
	if err != nil {
		return out
	}
	type whItem struct {
		whID   uuid.UUID
		itemID uuid.UUID
	}
	byWhItem := make(map[whItem]invapi.AvailableSummary, len(sums))
	aggByItem := make(map[uuid.UUID]invapi.AvailableSummary, len(itemIDs))
	for _, sm := range sums {
		byWhItem[whItem{whID: sm.WarehouseID, itemID: sm.ItemID}] = sm
		agg := aggByItem[sm.ItemID]
		agg.AvailableQty = agg.AvailableQty.Add(sm.AvailableQty)
		aggByItem[sm.ItemID] = agg
	}
	for _, r := range rows {
		boms := bomsByOrder[r.ID]
		if len(boms) == 0 {
			continue
		}
		lines := make([]mfgapi.OrderStockLine, 0, len(boms))
		for _, b := range boms {
			var avail decimal.Decimal
			if b.IssueWhID != nil && *b.IssueWhID != uuid.Nil {
				avail = byWhItem[whItem{whID: *b.IssueWhID, itemID: b.ChildItemID}].AvailableQty
			} else {
				avail = aggByItem[b.ChildItemID].AvailableQty
			}
			if avail.IsNegative() {
				avail = decimal.Zero
			}
			need := b.RequiredQty.Sub(b.IssuedQty).Add(b.ReturnedQty)
			if need.IsNegative() {
				need = decimal.Zero
			}
			lines = append(lines, mfgapi.OrderStockLine{
				OrderBomID:   b.ID,
				ItemID:       b.ChildItemID,
				NeedQty:      need,
				AvailableQty: avail,
				ReservedQty:  b.ReservedQty,
			})
		}
		out[r.ID] = lines
	}
	return out
}

func (s *Service) enrichBomViews(ctx context.Context, rows []model.MfgOrderBom) []OrderBomView {
	itemIDs := make([]uuid.UUID, 0, len(rows))
	whIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ChildItemID)
		if r.IssueWhID != nil {
			whIDs = append(whIDs, *r.IssueWhID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	var whMap map[uuid.UUID]mdmapi.WarehouseInfo
	if s.mdm != nil {
		if len(itemIDs) > 0 {
			itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		}
		if len(whIDs) > 0 {
			whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
		}
	}
	out := make([]OrderBomView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ChildItemID]
		whName := ""
		if r.IssueWhID != nil {
			whName = whMap[*r.IssueWhID].WhName
		}
		out = append(out, OrderBomView{
			MfgOrderBom: r,
			ItemCode:    it.ItemCode,
			ItemName:    it.ItemName,
			Spec:        it.Spec,
			UnitName:    it.BaseUnitName,
			SupplyType:  it.SupplyType,
			PendingQty:  decimal.Zero,
			CoverFileID: it.CoverFileID,
			IssueWhName: whName,
		})
	}
	return out
}

// fillBomInventoryInfo 实时回填工单用料行的现存量、实际可用库存与在途预计入库量（区分现货与在途）。
func (s *Service) fillBomInventoryInfo(ctx context.Context, head model.MfgOrder, views []OrderBomView) {
	if s.inv == nil || len(views) == 0 {
		return
	}
	itemIDs := make([]uuid.UUID, 0, len(views))
	itemSeen := make(map[uuid.UUID]struct{}, len(views))
	whIDs := s.resolveActiveWhIDs(ctx, head.TargetWhID)
	whSeen := make(map[uuid.UUID]struct{}, len(whIDs))
	for _, w := range whIDs {
		whSeen[w] = struct{}{}
	}
	for _, v := range views {
		if _, ok := itemSeen[v.ChildItemID]; !ok {
			itemSeen[v.ChildItemID] = struct{}{}
			itemIDs = append(itemIDs, v.ChildItemID)
		}
		if v.IssueWhID != nil && *v.IssueWhID != uuid.Nil {
			if _, ok := whSeen[*v.IssueWhID]; !ok {
				whSeen[*v.IssueWhID] = struct{}{}
				whIDs = append(whIDs, *v.IssueWhID)
			}
		}
	}
	sums, err := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
		WarehouseIDs:        whIDs,
		ItemIDs:             itemIDs,
		IncludeSupplyDemand: true,
	})
	if err != nil {
		return
	}
	type whItem struct {
		whID   uuid.UUID
		itemID uuid.UUID
	}
	byWhItem := make(map[whItem]invapi.AvailableSummary, len(sums))
	aggByItem := make(map[uuid.UUID]invapi.AvailableSummary, len(itemIDs))
	for _, sm := range sums {
		byWhItem[whItem{whID: sm.WarehouseID, itemID: sm.ItemID}] = sm
		agg := aggByItem[sm.ItemID]
		agg.OnHandQty = agg.OnHandQty.Add(sm.OnHandQty)
		agg.AvailableQty = agg.AvailableQty.Add(sm.AvailableQty)
		agg.InTransitQty = agg.InTransitQty.Add(sm.InTransitQty)
		agg.ExpectedInQty = agg.ExpectedInQty.Add(sm.ExpectedInQty)
		aggByItem[sm.ItemID] = agg
	}
	for i := range views {
		v := &views[i]
		var sm invapi.AvailableSummary
		if v.IssueWhID != nil && *v.IssueWhID != uuid.Nil {
			sm = byWhItem[whItem{whID: *v.IssueWhID, itemID: v.ChildItemID}]
		} else {
			sm = aggByItem[v.ChildItemID]
		}
		avail := sm.AvailableQty
		if avail.IsNegative() {
			avail = decimal.Zero
		}
		v.OnHandQty = sm.OnHandQty
		v.AvailableQty = avail
		v.InTransitQty = sm.InTransitQty.Add(sm.ExpectedInQty)
	}
}

// bomArrangement 用料行的补料安排：按仍有效的关联单据汇总（采购申请被删除/作废/关闭后不计入）。
type bomArrangement struct {
	prDocs map[uuid.UUID][]BomRelatedDoc
	moDocs map[uuid.UUID][]BomRelatedDoc
	prQty  map[uuid.UUID]decimal.Decimal
	moQty  map[uuid.UUID]decimal.Decimal
}

func newBomArrangement() bomArrangement {
	return bomArrangement{
		prDocs: make(map[uuid.UUID][]BomRelatedDoc),
		moDocs: make(map[uuid.UUID][]BomRelatedDoc),
		prQty:  make(map[uuid.UUID]decimal.Decimal),
		moQty:  make(map[uuid.UUID]decimal.Decimal),
	}
}

// collectBomArrangement 查询用料行已生成的采购申请与下级生产订单（自动过滤已删除/已作废单据）。
func (s *Service) collectBomArrangement(ctx context.Context, parentID uuid.UUID, boms []model.MfgOrderBom) bomArrangement {
	out := newBomArrangement()
	if len(boms) == 0 {
		return out
	}
	bomIDs := make([]uuid.UUID, 0, len(boms))
	bomSet := make(map[uuid.UUID]struct{}, len(boms))
	for _, b := range boms {
		bomIDs = append(bomIDs, b.ID)
		bomSet[b.ID] = struct{}{}
	}
	db := pgdb.DB(ctx)

	type prEntry struct {
		bomID     uuid.UUID
		prID      uuid.UUID
		billNo    string
		docStatus string
		qty       decimal.Decimal
	}
	entries := make([]prEntry, 0)
	entryIdx := make(map[string]int)
	prIDSet := make(map[uuid.UUID]struct{})
	addEntry := func(bomID, prID uuid.UUID, billNo, docStatus string, qty decimal.Decimal, accum bool) {
		if _, ok := bomSet[bomID]; !ok || prID == uuid.Nil {
			return
		}
		k := bomID.String() + "|" + prID.String()
		if idx, exists := entryIdx[k]; exists {
			if accum {
				entries[idx].qty = entries[idx].qty.Add(qty)
			}
			if entries[idx].billNo == "" {
				entries[idx].billNo = billNo
			}
			if entries[idx].docStatus == "" {
				entries[idx].docStatus = docStatus
			}
			return
		}
		entryIdx[k] = len(entries)
		entries = append(entries, prEntry{
			bomID:     bomID,
			prID:      prID,
			billNo:    billNo,
			docStatus: docStatus,
			qty:       qty,
		})
		prIDSet[prID] = struct{}{}
	}

	// 1) 主路径：从 bill_link 读取仍活跃的行级关联（可精确支持同一行多张补料单且已过滤软删/作废）
	if s.bill != nil && parentID != uuid.Nil {
		if linkMap, err := s.bill.ListDownstreamLineLinks(ctx, billtype.MfgOrder, []uuid.UUID{parentID}, billtype.PurRequisition); err == nil {
			for _, ln := range linkMap[parentID] {
				addEntry(ln.SrcLineID, ln.TgtID, ln.TgtBillNo, ln.TgtStatus, ln.Qty, true)
			}
		}
	}

	// 2) 兜底：兼容未经过 bill_link 的历史缺料记录，同样实时校验是否仍有效
	var logs []model.MfgShortageLog
	_ = db.Where("order_bom_id IN ? AND pr_id IS NOT NULL", bomIDs).Order("created_at DESC").Find(&logs).Error
	seenLogBom := make(map[uuid.UUID]struct{}, len(logs))
	for _, l := range logs {
		if _, ok := seenLogBom[l.OrderBomID]; ok {
			continue
		}
		seenLogBom[l.OrderBomID] = struct{}{}
		if l.PrID == nil {
			continue
		}
		k := l.OrderBomID.String() + "|" + l.PrID.String()
		if _, hasLink := entryIdx[k]; hasLink {
			continue
		}
		addEntry(l.OrderBomID, *l.PrID, l.PrBillNo, "", l.PrQty, false)
	}

	prIDs := make([]uuid.UUID, 0, len(prIDSet))
	for id := range prIDSet {
		prIDs = append(prIDs, id)
	}
	briefs := map[uuid.UUID]purapi.RequisitionBrief{}
	hasBriefs := false
	if s.pur != nil && len(prIDs) > 0 {
		if res, err := s.pur.RequisitionBriefs(ctx, prIDs); err == nil {
			briefs = res
			hasBriefs = true
		}
	}

	for _, e := range entries {
		doc := BomRelatedDoc{
			DocType:   billtype.PurRequisition,
			DocID:     e.prID,
			BillNo:    e.billNo,
			DocStatus: e.docStatus,
			Qty:       e.qty,
			Active:    e.docStatus != docstate.Voided,
		}
		if hasBriefs {
			b, ok := briefs[e.prID]
			// 采购申请已删除或已作废：关联追溯同步移除
			if !ok || b.DocStatus == docstate.Voided {
				continue
			}
			if b.BillNo != "" {
				doc.BillNo = b.BillNo
			}
			doc.DocStatus = b.DocStatus
			doc.Active = !b.Closed
		} else if doc.DocStatus == docstate.Voided {
			continue
		}
		out.prDocs[e.bomID] = append(out.prDocs[e.bomID], doc)
		if doc.Active {
			out.prQty[e.bomID] = out.prQty[e.bomID].Add(doc.Qty)
		}
	}

	// 下级生产订单：按 src_line_id 归属到用料行（已删除或已作废的不展示、不计入有效补产）
	var mos []model.MfgOrder
	_ = db.Where("src_type = ? AND src_id = ? AND src_line_id IN ?", billtype.MfgOrder, parentID, bomIDs).
		Order("created_at ASC").Find(&mos).Error
	for _, mo := range mos {
		if mo.SrcLineID == nil || mo.DocStatus == docstate.Voided {
			continue
		}
		active := !mo.Closed
		out.moDocs[*mo.SrcLineID] = append(out.moDocs[*mo.SrcLineID], BomRelatedDoc{
			DocType:   billtype.MfgOrder,
			DocID:     mo.ID,
			BillNo:    mo.BillNo,
			DocStatus: mo.DocStatus,
			Qty:       mo.PlanQty,
			Active:    active,
		})
		if active {
			out.moQty[*mo.SrcLineID] = out.moQty[*mo.SrcLineID].Add(mo.PlanQty)
		}
	}
	return out
}

// fillBomShortageInfo 回填用料行的有效补料安排与待安排缺口。
func (s *Service) fillBomShortageInfo(ctx context.Context, parentID uuid.UUID, views []OrderBomView) {
	if len(views) == 0 {
		return
	}
	boms := make([]model.MfgOrderBom, 0, len(views))
	for _, v := range views {
		boms = append(boms, v.MfgOrderBom)
	}
	arr := s.collectBomArrangement(ctx, parentID, boms)
	for i := range views {
		id := views[i].ID
		docs := make([]BomRelatedDoc, 0, len(arr.prDocs[id])+len(arr.moDocs[id]))
		docs = append(docs, arr.prDocs[id]...)
		docs = append(docs, arr.moDocs[id]...)
		views[i].RelatedDocs = docs
		pending := views[i].ShortageQty.Sub(arr.prQty[id]).Sub(arr.moQty[id])
		if pending.IsNegative() {
			pending = decimal.Zero
		}
		views[i].PendingQty = pending
	}
}
