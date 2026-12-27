package service

import (
	"context"
	"fmt"
	"sort"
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
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 采购申请（pur_requisition）+ bill.SourceProvider
// ============================================================================

// 采购申请单的转单进度（与统一状态投影同源，聚焦 PR→PO 自身职责）：
// pending_order 尚未转单；partial_ordered 部分转单（仍有剩余可下推量）；ordered 已全部转单。
const (
	RequisitionStagePendingOrder   = "pending_order"
	RequisitionStagePartialOrdered = "partial_ordered"
	RequisitionStageOrdered        = "ordered"
)

type RequisitionQuery struct {
	BillNo           string
	DeptID           *uuid.UUID
	ApplicantID      *uuid.UUID
	ApplicantKeyword string
	DocStatus        string
	ExecStatus       string
	// ExecStage 按转单进度过滤（pending_order / partial_ordered / ordered）
	ExecStage string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Closed   *bool
	Page     int
	PageSize int
}

type RequisitionItemReq struct {
	ItemID              uuid.UUID       `json:"itemId" binding:"required"`
	UnitID              uuid.UUID       `json:"unitId"`
	Qty                 decimal.Decimal `json:"qty"`
	SuggestedSupplierID *uuid.UUID      `json:"suggestedSupplierId"`
	EstPrice            decimal.Decimal `json:"estPrice"`
	TaxRate             decimal.Decimal `json:"taxRate"`
	EstPriceWithTax     decimal.Decimal `json:"estPriceWithTax"`
	RequiredDate        *time.Time      `json:"requiredDate"`
	Remark              string          `json:"remark"`
}

type SaveRequisitionReq struct {
	BillDate      time.Time            `json:"billDate"`
	DeptID        *uuid.UUID           `json:"deptId"`
	ApplicantID   *uuid.UUID           `json:"applicantId"`
	RequiredDate  *time.Time           `json:"requiredDate"`
	TaxIncluded   bool                 `json:"taxIncluded"`
	SourceChannel string               `json:"sourceChannel"`
	Remark        string               `json:"remark"`
	Items         []RequisitionItemReq `json:"items" binding:"required,min=1"`
}

type RequisitionItemView struct {
	ID                  uuid.UUID        `json:"id"`
	RequisitionID       uuid.UUID        `json:"requisitionId"`
	LineNo              int              `json:"lineNo"`
	ItemID              uuid.UUID        `json:"itemId"`
	ItemCode            string           `json:"itemCode,omitempty"`
	ItemName            string           `json:"itemName,omitempty"`
	Spec                string           `json:"spec,omitempty"`
	UnitID              uuid.UUID        `json:"unitId"`
	UnitName            string           `json:"unitName,omitempty"`
	Qty                 decimal.Decimal  `json:"qty"`
	LinkedQty           decimal.Decimal  `json:"linkedQty"`
	ExecutedQty         decimal.Decimal  `json:"executedQty"`
	SuggestedSupplierID *uuid.UUID       `json:"suggestedSupplierId,omitempty"`
	EstPrice            *decimal.Decimal `json:"estPrice,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	TaxRate             decimal.Decimal  `json:"taxRate"`
	EstPriceWithTax     *decimal.Decimal `json:"estPriceWithTax,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	EstAmount           *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	EstAmountWithTax    *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	RequiredDate        *time.Time       `json:"requiredDate,omitempty"`
	Closed              bool             `json:"closed"`
	// ChangeStatus 变更状态：none 原始 / modify 变更 / cancel 取消（变更单新增行不反写申请单）。
	ChangeStatus string     `json:"changeStatus"`
	ChangeBillNo string     `json:"changeBillNo,omitempty"`
	ChangeSeq    int        `json:"changeSeq,omitempty"`
	ChangeAt     *time.Time `json:"changeAt,omitempty"`
	ChangeCount  int        `json:"changeCount"`
	Remark       string     `json:"remark"`
}

type RequisitionView struct {
	ID            uuid.UUID  `json:"id"`
	BillNo        string     `json:"billNo"`
	BillDate      time.Time  `json:"billDate"`
	DeptID        *uuid.UUID `json:"deptId,omitempty"`
	DeptName      string     `json:"deptName,omitempty"`
	ApplicantID   *uuid.UUID `json:"applicantId,omitempty"`
	ApplicantName string     `json:"applicantName,omitempty"`
	RequiredDate  *time.Time `json:"requiredDate,omitempty"`
	DocStatus     string     `json:"docStatus"`
	ExecStatus    string     `json:"execStatus"`
	// ExecStage 转单进度：pending_order(待下单) / partial_ordered(部分转单) / ordered(已转订单)
	ExecStage string `json:"execStage"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status      string `json:"status"`
	StatusLabel string `json:"statusLabel"`
	StatusTag   string `json:"statusTag"`
	// LinkedQty 已转订单量（各行 linked_qty 之和，含草稿/审批中/已审核 PO）
	LinkedQty decimal.Decimal `json:"linkedQty"`
	// RemainQty 剩余可下推量（未关闭行 qty - linked_qty 之和）
	RemainQty decimal.Decimal `json:"remainQty"`
	// OrderedQty 已审核订单量（各行 executed_qty 之和，由 bill_link 在下游 PO 审核时反写）
	OrderedQty decimal.Decimal `json:"orderedQty"`
	Closed           bool             `json:"closed"`
	CloseReason      string           `json:"closeReason,omitempty"`
	SourceChannel    string           `json:"sourceChannel"`
	TotalQty         decimal.Decimal  `json:"totalQty"`
	EstAmount        *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	EstAmountWithTax *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	Remark           string           `json:"remark"`
	Version          int              `json:"version"`
	// Changed 该申请单是否被已审核的采购订单变更单反写过（列表标记）。
	Changed          bool       `json:"changed"`
	LastChangeBillNo string     `json:"lastChangeBillNo,omitempty"`
	LastChangeType   string     `json:"lastChangeType,omitempty"`
	ApprovedAt       *time.Time `json:"approvedAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type RequisitionDetailResp struct {
	RequisitionView
	CreatedByName  string                `json:"createdByName,omitempty"`
	UpdatedByName  string                `json:"updatedByName,omitempty"`
	ApprovedByName string                `json:"approvedByName,omitempty"`
	Items          []RequisitionItemView `json:"items"`
}

type CloseRequisitionReq struct {
	Reason string `json:"reason"`
}

func toRequisitionView(r model.PurRequisition) RequisitionView {
	return RequisitionView{
		ID:               r.ID,
		BillNo:           r.BillNo,
		BillDate:         r.BillDate,
		DeptID:           r.DeptID,
		ApplicantID:      r.ApplicantID,
		RequiredDate:     r.RequiredDate,
		DocStatus:        r.DocStatus,
		ExecStatus:       r.ExecStatus,
		Closed:           r.Closed,
		CloseReason:      r.CloseReason,
		SourceChannel:    r.SourceChannel,
		TotalQty:         r.TotalQty,
		EstAmount:        decPtr(r.EstAmount),
		EstAmountWithTax: decPtr(r.EstAmountWithTax),
		Remark:           r.Remark,
		Version:          r.Version,
		ApprovedAt:       r.ApprovedAt,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

func (s *Service) ListRequisitions(ctx context.Context, q RequisitionQuery) ([]RequisitionView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := applyDataScope(ctx, pgdb.DB(ctx).Model(&model.PurRequisition{}), "dept_id", "applicant_id")
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.DeptID != nil && *q.DeptID != uuid.Nil {
		deptIDs, err := auditmeta.DeptAndDescendantIDs(ctx, *q.DeptID)
		if err != nil {
			return nil, 0, err
		}
		db = db.Where("dept_id IN ?", deptIDs)
	}
	if q.ApplicantID != nil && *q.ApplicantID != uuid.Nil {
		db = db.Where("applicant_id = ?", *q.ApplicantID)
	}
	if kw := strings.TrimSpace(q.ApplicantKeyword); kw != "" {
		userIDs, err := auditmeta.SearchUserIDsByKeyword(ctx, kw)
		if err != nil {
			return nil, 0, err
		}
		if len(userIDs) == 0 {
			return []RequisitionView{}, 0, nil
		}
		db = db.Where("applicant_id IN ?", userIDs)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.ExecStatus != "" {
		db = db.Where("exec_status = ?", q.ExecStatus)
	}
	if stage := strings.TrimSpace(q.ExecStage); stage != "" {
		cond, err := requisitionStageCond(stage)
		if err != nil {
			return nil, 0, err
		}
		db = db.Where(cond)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurRequisition, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	if q.Closed != nil {
		db = db.Where("closed = ?", *q.Closed)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurRequisition
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	userIDs := make([]uuid.UUID, 0, len(rows))
	deptIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.ApplicantID != nil {
			userIDs = append(userIDs, *r.ApplicantID)
		}
		if r.DeptID != nil {
			deptIDs = append(deptIDs, *r.DeptID)
		}
	}
	userMap, deptMap := auditmeta.ResolveUserDeptMaps(ctx, userIDs, deptIDs)
	aggs, err := loadRequisitionAggs(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	flags, err := loadRequisitionChangeFlags(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	out := make([]RequisitionView, 0, len(rows))
	for _, r := range rows {
		v := toRequisitionView(r)
		if r.ApplicantID != nil {
			if u, ok := userMap[*r.ApplicantID]; ok {
				v.ApplicantName = u.DisplayName()
				if v.DeptID == nil && u.DeptID != nil {
					v.DeptID = u.DeptID
					v.DeptName = u.DeptName
				}
			}
		}
		if v.DeptID != nil && v.DeptName == "" {
			v.DeptName = deptMap[*v.DeptID]
		}
		applyRequisitionStage(&v, aggs[r.ID])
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

// requisitionAgg 采购申请单的行级汇总，用于推导转单进度（待下单/部分转单/已转订单）。
type requisitionAgg struct {
	RequisitionID uuid.UUID       `gorm:"column:requisition_id"`
	TotalQty      decimal.Decimal `gorm:"column:total_qty"`
	RemainQty     decimal.Decimal `gorm:"column:remain_qty"`
	LinkedQty     decimal.Decimal `gorm:"column:linked_qty"`
	ExecutedQty   decimal.Decimal `gorm:"column:executed_qty"`
}

func loadRequisitionAggs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]requisitionAgg, error) {
	out := make(map[uuid.UUID]requisitionAgg, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []requisitionAgg
	if err := pgdb.DB(ctx).Table("pur_requisition_item AS i").
		Joins("JOIN pur_requisition AS h ON h.id = i.requisition_id").
		Select(`i.requisition_id,
			COALESCE(SUM(i.qty), 0) AS total_qty,
			COALESCE(SUM(CASE WHEN h.closed = false AND i.closed = false AND i.qty > i.linked_qty THEN i.qty - i.linked_qty ELSE 0 END), 0) AS remain_qty,
			COALESCE(SUM(i.linked_qty), 0) AS linked_qty,
			COALESCE(SUM(i.executed_qty), 0) AS executed_qty`).
		Where("h.deleted_at IS NULL AND i.requisition_id IN ?", ids).
		Group("i.requisition_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.RequisitionID] = r
	}
	return out, nil
}

// applyRequisitionStage 按行级汇总填充转单进度与统一状态投影。
func applyRequisitionStage(v *RequisitionView, agg requisitionAgg) {
	v.LinkedQty = agg.LinkedQty
	v.RemainQty = agg.RemainQty
	v.OrderedQty = agg.ExecutedQty
	switch {
	case agg.LinkedQty.IsPositive() && agg.RemainQty.IsPositive():
		v.ExecStage = RequisitionStagePartialOrdered
	case agg.LinkedQty.IsPositive():
		v.ExecStage = RequisitionStageOrdered
	default:
		v.ExecStage = RequisitionStagePendingOrder
	}
	p := docstate.Project(billtype.PurRequisition, docstate.Facts{
		DocStatus:   v.DocStatus,
		Closed:      v.Closed,
		TotalQty:    agg.TotalQty,
		LinkedQty:   agg.LinkedQty,
		ExecutedQty: agg.ExecutedQty,
		RemainQty:   agg.RemainQty,
	})
	v.Status = string(p.Status)
	v.StatusLabel = p.Label
	v.StatusTag = p.Tag
}

// requisitionStageCond 生成按转单进度过滤的 SQL 条件（子查询聚合行数量，与 docstate.FilterCond 同源）。
func requisitionStageCond(stage string) (string, error) {
	const (
		remainSub = `(SELECT COALESCE(SUM(CASE WHEN pur_requisition.closed = false AND i.closed = false AND i.qty > i.linked_qty THEN i.qty - i.linked_qty ELSE 0 END), 0) FROM pur_requisition_item i WHERE i.requisition_id = pur_requisition.id)`
		linkedSub = `(SELECT COALESCE(SUM(i.linked_qty), 0) FROM pur_requisition_item i WHERE i.requisition_id = pur_requisition.id)`
	)
	switch stage {
	case RequisitionStagePendingOrder:
		return linkedSub + " = 0", nil
	case RequisitionStagePartialOrdered:
		return linkedSub + " > 0 AND " + remainSub + " > 0", nil
	case RequisitionStageOrdered:
		return linkedSub + " > 0 AND " + remainSub + " = 0", nil
	default:
		return "", httpx.BadRequest("转单进度过滤值无效，仅支持 pending_order / partial_ordered / ordered")
	}
}

func (s *Service) GetRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	db := pgdb.DB(ctx)
	head, err := visibleRequisition(ctx, db, id)
	if err != nil {
		return nil, err
	}
	var items []model.PurRequisitionItem
	if err := db.Where("requisition_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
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
	changeMap, err := loadRequisitionLineChanges(ctx, lineIDs)
	if err != nil {
		return nil, err
	}
	names := auditmeta.ResolveNames(ctx, head.DeptID, head.CreatedBy, head.UpdatedBy, head.ApprovedBy)
	resp := &RequisitionDetailResp{
		RequisitionView: toRequisitionView(*head),
		CreatedByName:   names.CreatedByName,
		UpdatedByName:   names.UpdatedByName,
		ApprovedByName:  names.ApprovedByName,
		Items:           make([]RequisitionItemView, 0, len(items)),
	}
	if head.ApplicantID != nil {
		var deptIDs []uuid.UUID
		if head.DeptID != nil {
			deptIDs = append(deptIDs, *head.DeptID)
		}
		uMap, dMap := auditmeta.ResolveUserDeptMaps(ctx, []uuid.UUID{*head.ApplicantID}, deptIDs)
		if u, ok := uMap[*head.ApplicantID]; ok {
			resp.ApplicantName = u.DisplayName()
			if resp.DeptID == nil && u.DeptID != nil {
				resp.DeptID = u.DeptID
				resp.DeptName = u.DeptName
			}
		}
		if resp.DeptID != nil && resp.DeptName == "" {
			resp.DeptName = dMap[*resp.DeptID]
		}
	}
	if resp.DeptName == "" {
		resp.DeptName = names.DeptName
	}
	agg := requisitionAgg{RequisitionID: head.ID}
	for _, it := range items {
		agg.TotalQty = agg.TotalQty.Add(it.Qty)
		agg.LinkedQty = agg.LinkedQty.Add(it.LinkedQty)
		agg.ExecutedQty = agg.ExecutedQty.Add(it.ExecutedQty)
		if !head.Closed && !it.Closed && it.Qty.GreaterThan(it.LinkedQty) {
			agg.RemainQty = agg.RemainQty.Add(it.Qty.Sub(it.LinkedQty))
		}
	}
	unitNameMap := make(map[uuid.UUID]string)
	if s.mdm != nil && len(items) > 0 {
		if activeItems, err := s.mdm.ListActiveItems(ctx, "", 500); err == nil {
			for _, ai := range activeItems {
				if ai.BaseUnitID != uuid.Nil && ai.BaseUnitName != "" {
					unitNameMap[ai.BaseUnitID] = ai.BaseUnitName
				}
				for _, u := range ai.Uoms {
					if u.UnitID != uuid.Nil && u.UnitName != "" {
						unitNameMap[u.UnitID] = u.UnitName
					}
				}
			}
		}
	}
	applyRequisitionStage(&resp.RequisitionView, agg)
	for _, it := range items {
		info := itemMap[it.ItemID]
		summary := summarizeLineChanges(changeMap[it.ID])
		uName := unitNameMap[it.UnitID]
		if uName == "" {
			uName = info.BaseUnitName
		}
		resp.Items = append(resp.Items, RequisitionItemView{
			ID:                  it.ID,
			RequisitionID:       it.RequisitionID,
			LineNo:              it.LineNo,
			ItemID:              it.ItemID,
			ItemCode:            info.ItemCode,
			ItemName:            info.ItemName,
			Spec:                info.Spec,
			UnitID:              it.UnitID,
			UnitName:            uName,
			Qty:                 it.Qty,
			LinkedQty:           it.LinkedQty,
			ExecutedQty:         it.ExecutedQty,
			SuggestedSupplierID: it.SuggestedSupplierID,
			EstPrice:            decPtr(it.EstPrice),
			TaxRate:             it.TaxRate,
			EstPriceWithTax:     decPtr(it.EstPriceWithTax),
			EstAmount:           decPtr(it.EstAmount),
			EstAmountWithTax:    decPtr(it.EstAmountWithTax),
			RequiredDate:        it.RequiredDate,
			Closed:              it.Closed,
			ChangeStatus:        summary.Status,
			ChangeBillNo:        summary.BillNo,
			ChangeSeq:           summary.Seq,
			ChangeAt:            summary.ChangeAt,
			ChangeCount:         summary.Count,
			Remark:              it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildRequisitionLines(ctx context.Context, prID uuid.UUID, taxIncluded bool, reqs []RequisitionItemReq) ([]model.PurRequisitionItem, decimal.Decimal, pricing.DocResult, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, decimal.Zero, pricing.DocResult{}, err
		}
		itemMap = m
	}

	lineInputs := make([]pricing.LineInput, 0, len(reqs))
	totalQty := decimal.Zero
	for _, r := range reqs {
		if !r.Qty.GreaterThan(decimal.Zero) {
			return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest("申请数量必须大于 0")
		}
		totalQty = totalQty.Add(r.Qty)
		lineInputs = append(lineInputs, pricing.LineInput{
			Qty:          r.Qty,
			Price:        r.EstPrice,
			PriceWithTax: r.EstPriceWithTax,
			TaxRate:      r.TaxRate,
		})
	}

	docRes, err := pricing.CalcDoc(pricing.DocInput{
		TaxIncluded:  taxIncluded,
		ExchangeRate: money.One,
		Lines:        lineInputs,
	})
	if err != nil {
		return nil, decimal.Zero, pricing.DocResult{}, httpx.BadRequest("价税计算失败: " + err.Error())
	}

	items := make([]model.PurRequisitionItem, 0, len(reqs))
	for i, r := range reqs {
		unitID := r.UnitID
		if unitID == uuid.Nil {
			if info, ok := itemMap[r.ItemID]; ok {
				unitID = info.BaseUnitID
			}
		}
		lr := docRes.Lines[i]
		items = append(items, model.PurRequisitionItem{
			ID:                  pgdb.NewID(),
			RequisitionID:       prID,
			LineNo:              i + 1,
			ItemID:              r.ItemID,
			UnitID:              unitID,
			Qty:                 r.Qty,
			LinkedQty:           decimal.Zero,
			ExecutedQty:         decimal.Zero,
			SuggestedSupplierID: r.SuggestedSupplierID,
			EstPrice:            lr.Price,
			TaxRate:             lr.TaxRate,
			EstPriceWithTax:     lr.PriceWithTax,
			EstAmount:           lr.Amount,
			EstTaxAmount:        lr.TaxAmount,
			EstAmountWithTax:    lr.AmountWithTax,
			RequiredDate:        r.RequiredDate,
			Closed:              false,
			Remark:              strings.TrimSpace(r.Remark),
		})
	}
	return items, totalQty, docRes, nil
}

func (s *Service) CreateRequisition(ctx context.Context, req SaveRequisitionReq) (*RequisitionDetailResp, error) {
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}
	channel := strings.TrimSpace(req.SourceChannel)
	if channel == "" {
		channel = docstate.ChannelManual
	}
	var id uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.PurRequisition, "PR")
		if err != nil {
			return err
		}
		prID := pgdb.NewID()
		items, totalQty, docRes, err := s.buildRequisitionLines(txCtx, prID, req.TaxIncluded, req.Items)
		if err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		applicantID := req.ApplicantID
		if applicantID == nil {
			applicantID = uid
		}
		deptID := req.DeptID
		if deptID == nil && applicantID != nil {
			deptID = auditmeta.UserDeptID(txCtx, *applicantID)
		}
		head := model.PurRequisition{
			BaseModel: pgdb.BaseModel{
				ID:        prID,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:           billNo,
			BillDate:         billDate,
			DeptID:           deptID,
			ApplicantID:      applicantID,
			RequiredDate:     req.RequiredDate,
			DocStatus:        docstate.Draft,
			ExecStatus:       docstate.ExecNone,
			Closed:           false,
			SourceChannel:    channel,
			TotalQty:         totalQty,
			TaxIncluded:      req.TaxIncluded,
			EstAmount:        docRes.Amount,
			EstTaxAmount:     docRes.TaxAmount,
			EstAmountWithTax: docRes.AmountWithTax,
			Remark:           strings.TrimSpace(req.Remark),
			Version:          1,
		}
		db := pgdb.DB(txCtx)
		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		id = head.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) UpdateRequisition(ctx context.Context, id uuid.UUID, req SaveRequisitionReq) (*RequisitionDetailResp, error) {
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRequisition(txCtx, db, id)
		if err != nil {
			return err
		}
		if !docstate.CanEdit(head.DocStatus) || head.Closed {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		items, totalQty, docRes, err := s.buildRequisitionLines(txCtx, head.ID, req.TaxIncluded, req.Items)
		if err != nil {
			return err
		}
		uid := currentUserID(txCtx)
		applicantID := req.ApplicantID
		if applicantID == nil {
			applicantID = head.ApplicantID
		}
		deptID := req.DeptID
		if deptID == nil && applicantID != nil {
			deptID = auditmeta.UserDeptID(txCtx, *applicantID)
		}
		if err := db.Model(head).Updates(map[string]any{
			"bill_date":           billDate,
			"dept_id":             deptID,
			"applicant_id":        applicantID,
			"required_date":       req.RequiredDate,
			"total_qty":           totalQty,
			"tax_included":        req.TaxIncluded,
			"est_amount":          docRes.Amount,
			"est_tax_amount":      docRes.TaxAmount,
			"est_amount_with_tax": docRes.AmountWithTax,
			"remark":              strings.TrimSpace(req.Remark),
			"updated_by":          uid,
			"updated_at":          time.Now(),
			"version":             gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("requisition_id = ?", head.ID).Delete(&model.PurRequisitionItem{}).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) DeleteRequisition(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRequisition(txCtx, db, id)
		if err != nil {
			return err
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		if s.bill != nil {
			hasDown, err := s.bill.HasActiveDownstream(txCtx, billtype.PurRequisition, id)
			if err != nil {
				return err
			}
			if hasDown {
				return httpx.BadRequest("存在下游单据关联，不允许删除")
			}
		}
		if err := db.Where("requisition_id = ?", id).Delete(&model.PurRequisitionItem{}).Error; err != nil {
			return err
		}
		if err := db.Delete(head).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurRequisition, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// SubmitRequisition 提交采购申请审批：命中启用审批流则进入 pending，否则同事务直审（docs/12 §5）。
func (s *Service) SubmitRequisition(ctx context.Context, id uuid.UUID, comment string) (*RequisitionDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := visibleRequisition(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.PurRequisition,
		BillID:   id,
		Comment:  comment,
	}); err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

// UnauditRequisition 反审核采购申请（守卫：已审核 + 无未作废下游）。
func (s *Service) UnauditRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法反审核", nil)
	}
	if _, err := visibleRequisition(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.PurRequisition,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

type prRelatedRFQ struct {
	ID        uuid.UUID `gorm:"column:id"`
	BillNo    string    `gorm:"column:bill_no"`
	RFQStatus string    `gorm:"column:rfq_status"`
	Closed    bool      `gorm:"column:closed"`
}

// collectBlockingRFQsForPRClose 筛选阻止采购申请关闭的关联询价单号。
// 已关闭的询价单，或已定标且已下推未作废采购订单的询价单视为寻源完结，不阻止关闭采购申请。
func collectBlockingRFQsForPRClose(rfqs []prRelatedRFQ, pushedOrderNos map[uuid.UUID][]string) []string {
	if len(rfqs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(rfqs))
	blocking := make([]string, 0, len(rfqs))
	for _, r := range rfqs {
		if r.Closed {
			continue
		}
		if r.RFQStatus == RFQStatusAwarded && len(pushedOrderNos[r.ID]) > 0 {
			continue
		}
		no := strings.TrimSpace(r.BillNo)
		if no == "" {
			no = r.ID.String()
		}
		if _, dup := seen[no]; dup {
			continue
		}
		seen[no] = struct{}{}
		blocking = append(blocking, no)
	}
	sort.Strings(blocking)
	return blocking
}

// requisitionOpenRemainQty 计算采购申请尚未关闭且未转单的剩余数量（不受表头 closed 影响，供关闭/重新打开校验）。
func requisitionOpenRemainQty(items []model.PurRequisitionItem) decimal.Decimal {
	remain := decimal.Zero
	for _, it := range items {
		if !it.Closed && it.Qty.GreaterThan(it.LinkedQty) {
			remain = remain.Add(it.Qty.Sub(it.LinkedQty))
		}
	}
	return remain
}

// CloseRequisition 关闭采购申请剩余数量。仅关闭表头，不触碰行级业务终止（变更单取消行保持 closed）。
func (s *Service) CloseRequisition(ctx context.Context, id uuid.UUID, reason string) (*RequisitionDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRequisition(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的采购申请允许关闭，草稿请直接删除")
		}
		if head.Closed {
			return httpx.BadRequest("采购申请已关闭")
		}
		var items []model.PurRequisitionItem
		if err := db.Where("requisition_id = ?", head.ID).Find(&items).Error; err != nil {
			return err
		}
		if !requisitionOpenRemainQty(items).IsPositive() {
			return httpx.BadRequest("采购申请已无剩余可执行数量，无需关闭")
		}
		var relatedRFQs []prRelatedRFQ
		if err := db.Model(&model.PurRFQ{}).
			Select("id, bill_no, rfq_status, closed").
			Where("closed = false AND (source_pr_id = ? OR EXISTS (SELECT 1 FROM pur_rfq_item i WHERE i.rfq_id = pur_rfq.id AND i.src_type = ? AND i.src_id = ?))",
				head.ID, billtype.PurRequisition, head.ID).
			Find(&relatedRFQs).Error; err != nil {
			return err
		}
		if len(relatedRFQs) > 0 {
			rfqIDs := make([]uuid.UUID, 0, len(relatedRFQs))
			for _, r := range relatedRFQs {
				rfqIDs = append(rfqIDs, r.ID)
			}
			pushedOrderNos := s.loadRFQPushedOrderNos(txCtx, rfqIDs)
			if blockingNos := collectBlockingRFQsForPRClose(relatedRFQs, pushedOrderNos); len(blockingNos) > 0 {
				return httpx.BadRequest(fmt.Sprintf("该采购申请存在未关闭的采购询价单（%s），请先关闭关联询价单后再关闭采购申请", strings.Join(blockingNos, "、")))
			}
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
				comment = "手工关闭采购申请剩余数量"
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurRequisition,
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
	return s.GetRequisition(ctx, id)
}

// ReopenRequisition 重新打开已手工关闭的采购申请；仍有剩余可执行数量时恢复可下推状态。
func (s *Service) ReopenRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRequisition(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的采购申请允许重新打开")
		}
		if !head.Closed {
			return httpx.BadRequest("采购申请未关闭，无需重新打开")
		}
		var items []model.PurRequisitionItem
		if err := db.Where("requisition_id = ?", head.ID).Find(&items).Error; err != nil {
			return err
		}
		if !requisitionOpenRemainQty(items).IsPositive() {
			return httpx.BadRequest("采购申请已无剩余可执行数量，不可重新打开")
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
				BillType:      billtype.PurRequisition,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionReopen,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       "重新打开采购申请",
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

// prSourceProvider 向 bill 中台注册的采购申请反写提供者。
type prSourceProvider struct{}

var _ billapi.SourceProvider = (*prSourceProvider)(nil)

func (p *prSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	if len(lineIDs) == 0 {
		return map[uuid.UUID]billapi.SourceLineInfo{}, nil
	}
	var rows []model.PurRequisitionItem
	if err := pgdb.DB(txCtx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", lineIDs).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(rows))
	for _, r := range rows {
		out[r.ID] = billapi.SourceLineInfo{
			SrcID:  r.RequisitionID,
			LineID: r.ID,
			LineNo: r.LineNo,
			ItemID: r.ItemID,
			UnitID: r.UnitID,
			Qty:    r.Qty,
			Closed: r.Closed,
		}
	}
	return out, nil
}

func (p *prSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	if len(items) == 0 {
		return nil
	}
	db := pgdb.DB(txCtx)
	affectedPRs := make(map[uuid.UUID]struct{})
	for _, it := range items {
		if err := db.Model(&model.PurRequisitionItem{}).
			Where("id = ?", it.SrcLineID).
			Updates(map[string]any{
				"linked_qty":   it.LinkedQty,
				"executed_qty": it.ExecutedQty,
			}).Error; err != nil {
			return err
		}
		affectedPRs[it.SrcID] = struct{}{}
	}

	for prID := range affectedPRs {
		var lines []model.PurRequisitionItem
		if err := db.Where("requisition_id = ?", prID).Find(&lines).Error; err != nil {
			return err
		}
		allDone := len(lines) > 0
		anyActive := false
		for _, l := range lines {
			if l.LinkedQty.GreaterThan(decimal.Zero) || l.ExecutedQty.GreaterThan(decimal.Zero) {
				anyActive = true
			}
			if !l.Closed && l.ExecutedQty.LessThan(l.Qty) {
				allDone = false
			}
		}
		execStatus := docstate.ExecNone
		if allDone {
			execStatus = docstate.ExecDone
		} else if anyActive {
			execStatus = docstate.ExecPartial
		}
		if err := db.Model(&model.PurRequisition{}).
			Where("id = ?", prID).
			Updates(map[string]any{
				"exec_status": execStatus,
				"updated_at":  time.Now(),
			}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *prSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var pr model.PurRequisition
	err := pgdb.DB(ctx).Where("id = ?", billID).First(&pr).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	extra := map[string]string{}
	if pr.RequiredDate != nil {
		extra["需求日期"] = pr.RequiredDate.Format("2006-01-02")
	}
	agg := requisitionAgg{}
	if aggs, err := loadRequisitionAggs(ctx, []uuid.UUID{pr.ID}); err == nil {
		agg = aggs[pr.ID]
	}
	proj := docstate.Project(billtype.PurRequisition, docstate.Facts{
		DocStatus:   pr.DocStatus,
		Closed:      pr.Closed,
		TotalQty:    agg.TotalQty,
		LinkedQty:   agg.LinkedQty,
		ExecutedQty: agg.ExecutedQty,
		RemainQty:   agg.RemainQty,
	})
	return &billapi.DocSummary{
		BillType:      billtype.PurRequisition,
		BillID:        pr.ID.String(),
		BillNo:        pr.BillNo,
		DocStatus:     pr.DocStatus,
		ExecStatus:    pr.ExecStatus,
		Closed:        pr.Closed,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      pr.BillDate.Format("2006-01-02"),
		AmountWithTax: pr.EstAmountWithTax.StringFixed(2),
		TotalQty:      pr.TotalQty.String(),
		Remark:        pr.Remark,
		Extra:         extra,
	}, nil
}
