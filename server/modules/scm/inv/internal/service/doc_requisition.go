package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	"base-admin/pkg/appkit/authz"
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
// 领用申请单（inv_requisition / inv_requisition_item）
// 支持个人领用、部门消耗、研发试制、设备维保、样品领用等非生产通用领用；
// 接入 bill 生命周期 + workflow V2 审批流 + BOTP 行级下推至 inv_other_out。
// ============================================================================

const (
	PurposePersonal    = "personal"
	PurposeDeptConsume = "dept_consume"
	PurposeRDTrial     = "rd_trial"
	PurposeMaintSpare  = "maint_spare"
	PurposeSample      = "sample"
	PurposeOther       = "other"
)

type RequisitionQuery struct {
	BillNo           string
	DeptID           *uuid.UUID
	ApplicantID      *uuid.UUID
	ApplicantKeyword string
	WarehouseID      *uuid.UUID
	PurposeCode      string
	DocStatus        string
	ExecStatus       string
	Status           string
	Closed           *bool
	DateFrom         *time.Time
	DateTo           *time.Time
	Page             int
	PageSize         int
}

type RequisitionItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	RequiredDate *time.Time      `json:"requiredDate"`
	Remark       string          `json:"remark"`
}

type SaveRequisitionReq struct {
	BillDate      time.Time            `json:"billDate"`
	DeptID        *uuid.UUID           `json:"deptId"`
	ApplicantID   *uuid.UUID           `json:"applicantId"`
	WarehouseID   *uuid.UUID           `json:"warehouseId"`
	PurposeCode   string               `json:"purposeCode"`
	RequiredDate  *time.Time           `json:"requiredDate"`
	SourceChannel string               `json:"sourceChannel"`
	Remark        string               `json:"remark"`
	Items         []RequisitionItemReq `json:"items" binding:"required,min=1"`
}

type SubmitRequisitionReq struct {
	Comment string `json:"comment"`
}

type CloseRequisitionReq struct {
	Reason string `json:"reason"`
}

type PushRequisitionLineReq struct {
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty"`
}

type PushRequisitionToOtherOutReq struct {
	WarehouseID uuid.UUID                `json:"warehouseId" binding:"required"`
	BillDate    *time.Time               `json:"billDate"`
	HandlerID   *uuid.UUID               `json:"handlerId"`
	Remark      string                   `json:"remark"`
	Lines       []PushRequisitionLineReq `json:"lines"`
}

type RequisitionItemView struct {
	ID            uuid.UUID        `json:"id"`
	RequisitionID uuid.UUID        `json:"requisitionId"`
	LineNo        int              `json:"lineNo"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	LinkedQty     decimal.Decimal  `json:"linkedQty"`
	ExecutedQty   decimal.Decimal  `json:"executedQty"`
	RemainQty     decimal.Decimal  `json:"remainQty"`
	EstUnitCost   *decimal.Decimal `json:"estUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstAmount     *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	RequiredDate  *time.Time       `json:"requiredDate,omitempty"`
	Closed        bool             `json:"closed"`
	Remark        string           `json:"remark"`
}

type RequisitionDownstreamDoc struct {
	TgtType   string          `json:"tgtType"`
	TgtID     uuid.UUID       `json:"tgtId"`
	TgtBillNo string          `json:"tgtBillNo"`
	TgtStatus string          `json:"tgtStatus"`
	Qty       decimal.Decimal `json:"qty"`
}

type RequisitionView struct {
	ID            uuid.UUID        `json:"id"`
	BillNo        string           `json:"billNo"`
	BillDate      time.Time        `json:"billDate"`
	DeptID        *uuid.UUID       `json:"deptId,omitempty"`
	DeptName      string           `json:"deptName,omitempty"`
	ApplicantID   *uuid.UUID       `json:"applicantId,omitempty"`
	ApplicantName string           `json:"applicantName,omitempty"`
	WarehouseID   *uuid.UUID       `json:"warehouseId,omitempty"`
	WhName        string           `json:"whName,omitempty"`
	PurposeCode   string           `json:"purposeCode"`
	RequiredDate  *time.Time       `json:"requiredDate,omitempty"`
	DocStatus     string           `json:"docStatus"`
	ExecStatus    string           `json:"execStatus"`
	Status        string           `json:"status"`
	StatusLabel   string           `json:"statusLabel"`
	StatusTag     string           `json:"statusTag"`
	Closed        bool             `json:"closed"`
	CloseReason   string           `json:"closeReason,omitempty"`
	SourceChannel string           `json:"sourceChannel"`
	TotalQty      decimal.Decimal  `json:"totalQty"`
	LinkedQty     decimal.Decimal  `json:"linkedQty"`
	ExecutedQty   decimal.Decimal  `json:"executedQty"`
	RemainQty     decimal.Decimal  `json:"remainQty"`
	EstAmount     *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
	Version       int              `json:"version"`
	WfInstanceID  *uuid.UUID       `json:"wfInstanceId,omitempty"`
	ApprovedAt    *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
}

type RequisitionDetailResp struct {
	RequisitionView
	CreatedByName  string                     `json:"createdByName,omitempty"`
	UpdatedByName  string                     `json:"updatedByName,omitempty"`
	ApprovedByName string                     `json:"approvedByName,omitempty"`
	Items          []RequisitionItemView      `json:"items"`
	DownstreamDocs []RequisitionDownstreamDoc `json:"downstreamDocs,omitempty"`
}

// RequisitionOptionsResp 领用申请专属下拉选项（聚合部门/人员/全部启用仓库/启用物料，供无仓权的普通员工提报申请）。
type RequisitionOptionsResp struct {
	Depts      []auditmeta.DeptOption `json:"depts"`
	Users      []auditmeta.UserOption `json:"users"`
	Warehouses []mdmapi.WarehouseInfo `json:"warehouses"`
	Items      []mdmapi.ItemOption    `json:"items"`
}

func decPtr(v decimal.Decimal) *decimal.Decimal {
	c := v
	return &c
}

func normalizePurposeCode(code string) string {
	switch strings.TrimSpace(code) {
	case PurposePersonal, PurposeDeptConsume, PurposeRDTrial, PurposeMaintSpare, PurposeSample, PurposeOther:
		return strings.TrimSpace(code)
	default:
		return PurposeDeptConsume
	}
}

func purposeLabel(code string) string {
	switch strings.TrimSpace(code) {
	case PurposePersonal:
		return "个人领用"
	case PurposeDeptConsume:
		return "部门消耗"
	case PurposeRDTrial:
		return "研发试制"
	case PurposeMaintSpare:
		return "设备维保"
	case PurposeSample:
		return "样品领用"
	case PurposeOther:
		return "其他领用"
	default:
		return code
	}
}

// GetRequisitionOptions 返回领用申请单下拉选项（并发拉取以降低 RTT；lite=true 时仅返回部门与仓库供列表筛选）。
func (s *Service) GetRequisitionOptions(ctx context.Context, itemKeyword string, lite bool) (*RequisitionOptionsResp, error) {
	out := &RequisitionOptionsResp{
		Depts:      []auditmeta.DeptOption{},
		Users:      []auditmeta.UserOption{},
		Warehouses: []mdmapi.WarehouseInfo{},
		Items:      []mdmapi.ItemOption{},
	}

	var (
		wg       sync.WaitGroup
		org      auditmeta.OrgOptions
		orgErr   error
		whs      []mdmapi.WarehouseInfo
		items    []mdmapi.ItemOption
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		org, orgErr = auditmeta.ListOrgOptions(ctx)
	}()

	if s.mdm != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w, err := s.mdm.ListActiveWarehouses(ctx); err == nil {
				whs = w
			}
		}()
		if !lite {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if it, err := s.mdm.ListActiveItems(ctx, itemKeyword, 500); err == nil {
					items = it
				}
			}()
		}
	}

	wg.Wait()
	if orgErr != nil {
		return nil, orgErr
	}
	out.Depts = org.Depts
	if !lite {
		out.Users = org.Users
		if items != nil {
			out.Items = items
		}
	}
	if whs != nil {
		out.Warehouses = whs
	}
	return out, nil
}

// RequisitionStockSummary 单据行实时库存摘要（仅数量、不含任何成本敏感字段）。
type RequisitionStockSummary struct {
	AvailableQty          decimal.Decimal `json:"availableQty"`
	OnHandQty             decimal.Decimal `json:"onHandQty"`
	ReservedQty           decimal.Decimal `json:"reservedQty"`
	InTransitQty          decimal.Decimal `json:"inTransitQty"`
	ExpectedInQty         decimal.Decimal `json:"expectedInQty"`
	ProjectedAvailableQty decimal.Decimal `json:"projectedAvailableQty"`
}

// QueryRequisitionAvailable 供领用申请及库内出入库单据实时查询物料可用/现存/预留/调拨在途/预计入库（仅数量、无成本敏感字段）。
func (s *Service) QueryRequisitionAvailable(ctx context.Context, warehouseID *uuid.UUID, itemIDs []uuid.UUID) (map[string]RequisitionStockSummary, error) {
	out := make(map[string]RequisitionStockSummary, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	filter := invapi.AvailableFilter{
		ItemIDs:             itemIDs,
		IncludeSupplyDemand: true,
	}
	if warehouseID != nil && *warehouseID != uuid.Nil {
		filter.WarehouseIDs = []uuid.UUID{*warehouseID}
	}
	summaries, err := s.QueryAvailable(ctx, filter)
	if err != nil {
		return nil, err
	}
	for _, sm := range summaries {
		k := sm.ItemID.String()
		cur := out[k]
		cur.AvailableQty = cur.AvailableQty.Add(sm.AvailableQty)
		cur.OnHandQty = cur.OnHandQty.Add(sm.OnHandQty)
		cur.ReservedQty = cur.ReservedQty.Add(sm.ReservedQty)
		cur.InTransitQty = cur.InTransitQty.Add(sm.InTransitQty)
		cur.ExpectedInQty = cur.ExpectedInQty.Add(sm.ExpectedInQty)
		cur.ProjectedAvailableQty = cur.ProjectedAvailableQty.Add(sm.ProjectedAvailableQty)
		out[k] = cur
	}
	return out, nil
}

// applyRequisitionScope 对领用申请单应用可见范围：
// 1. 基础按 authz.DataScope(dept_id, applicant_id) 过滤；
// 2. 若用户具备仓库发料权限（或 L4 仓库权限且处于仓管岗位），允许额外查看已审核且归属其管辖仓库（或未指定仓库）的领用申请，便于仓库统一发料。
func (s *Service) applyRequisitionScope(ctx context.Context, db *gorm.DB) (*gorm.DB, error) {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return db.Where("1 = 0"), nil
	}
	if sc.IsAdmin || sc.AllData {
		return db, nil
	}

	// 汇总本角色可见部门集合
	deptSet := make(map[uuid.UUID]struct{})
	for _, id := range sc.CustomDeptIDs {
		if id != uuid.Nil {
			deptSet[id] = struct{}{}
		}
	}
	if sc.DeptID != nil && *sc.DeptID != uuid.Nil {
		if sc.OwnDeptAndSub {
			if subIDs, err := auditmeta.DeptAndDescendantIDs(ctx, *sc.DeptID); err == nil {
				for _, id := range subIDs {
					deptSet[id] = struct{}{}
				}
			}
		} else if sc.OwnDeptOnly {
			deptSet[*sc.DeptID] = struct{}{}
		}
	}

	var selfCond string
	var selfArgs []any
	if len(deptSet) > 0 {
		deptIDs := make([]uuid.UUID, 0, len(deptSet))
		for id := range deptSet {
			deptIDs = append(deptIDs, id)
		}
		selfCond = "dept_id IN ? OR applicant_id = ? OR created_by = ?"
		selfArgs = []any{deptIDs, sc.UserID, sc.UserID}
	} else {
		selfCond = "applicant_id = ? OR created_by = ?"
		selfArgs = []any{sc.UserID, sc.UserID}
	}

	// 具备发料权限的仓管角色，可额外查看已审核且归属其管辖仓库（或未指定仓库）的申请单以便发料
	if sc.HasPerm("inv:requisition:push") && s.mdm != nil {
		whScope, err := s.mdm.UserWarehouses(ctx)
		if err == nil && (whScope.All || len(whScope.WarehouseIDs) > 0) {
			if whScope.All {
				return db.Where("("+selfCond+") OR doc_status = ?", append(selfArgs, docstate.Approved)...), nil
			}
			return db.Where(
				"("+selfCond+") OR (doc_status = ? AND (warehouse_id IS NULL OR warehouse_id IN ?))",
				append(selfArgs, docstate.Approved, whScope.WarehouseIDs)...,
			), nil
		}
	}

	return db.Where(selfCond, selfArgs...), nil
}

func (s *Service) visibleRequisition(ctx context.Context, db *gorm.DB, id uuid.UUID) (*model.InvRequisition, error) {
	scoped, err := s.applyRequisitionScope(ctx, db.Model(&model.InvRequisition{}))
	if err != nil {
		return nil, err
	}
	var doc model.InvRequisition
	if err := scoped.Where("id = ?", id).First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("领用申请单不存在或无权访问")
		}
		return nil, httpx.Internal("查询领用申请单失败", err)
	}
	return &doc, nil
}

func (s *Service) ListRequisitions(ctx context.Context, q RequisitionQuery) ([]RequisitionView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db, err := s.applyRequisitionScope(ctx, pgdb.DB(ctx).Model(&model.InvRequisition{}))
	if err != nil {
		return nil, 0, err
	}
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+strings.TrimSpace(q.BillNo)+"%")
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
	if q.WarehouseID != nil && *q.WarehouseID != uuid.Nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if pc := strings.TrimSpace(q.PurposeCode); pc != "" {
		db = db.Where("purpose_code = ?", pc)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.ExecStatus != "" {
		db = db.Where("exec_status = ?", q.ExecStatus)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.InvRequisition, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	if q.Closed != nil {
		db = db.Where("closed = ?", *q.Closed)
	}
	if q.DateFrom != nil {
		db = db.Where("bill_date >= ?", *q.DateFrom)
	}
	if q.DateTo != nil {
		db = db.Where("bill_date <= ?", *q.DateTo)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计领用申请单失败", err)
	}
	var rows []model.InvRequisition
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询领用申请单失败", err)
	}
	if len(rows) == 0 {
		return []RequisitionView{}, total, nil
	}

	ids := make([]uuid.UUID, 0, len(rows))
	userIDs := make([]uuid.UUID, 0, len(rows))
	deptIDs := make([]uuid.UUID, 0, len(rows))
	whIDSet := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.ApplicantID != nil {
			userIDs = append(userIDs, *r.ApplicantID)
		}
		if r.DeptID != nil {
			deptIDs = append(deptIDs, *r.DeptID)
		}
		if r.WarehouseID != nil && *r.WarehouseID != uuid.Nil {
			whIDSet[*r.WarehouseID] = struct{}{}
		}
	}

	// 聚合行级 linked_qty / executed_qty / remain_qty
	type lineAgg struct {
		RequisitionID uuid.UUID       `gorm:"column:requisition_id"`
		LinkedQty     decimal.Decimal `gorm:"column:linked_qty"`
		ExecutedQty   decimal.Decimal `gorm:"column:executed_qty"`
		RemainQty     decimal.Decimal `gorm:"column:remain_qty"`
	}
	var aggs []lineAgg
	_ = pgdb.DB(ctx).Model(&model.InvRequisitionItem{}).
		Select(`requisition_id,
			COALESCE(SUM(linked_qty), 0) AS linked_qty,
			COALESCE(SUM(executed_qty), 0) AS executed_qty,
			COALESCE(SUM(CASE WHEN closed = false AND qty > linked_qty THEN qty - linked_qty ELSE 0 END), 0) AS remain_qty`).
		Where("requisition_id IN ?", ids).
		Group("requisition_id").
		Scan(&aggs).Error
	aggMap := make(map[uuid.UUID]lineAgg, len(aggs))
	for _, a := range aggs {
		aggMap[a.RequisitionID] = a
	}

	userMap, deptMap := auditmeta.ResolveUserDeptMaps(ctx, userIDs, deptIDs)
	whMap := make(map[uuid.UUID]string, len(whIDSet))
	if s.mdm != nil && len(whIDSet) > 0 {
		if whs, err := s.mdm.ListActiveWarehouses(ctx); err == nil {
			for _, w := range whs {
				whMap[w.ID] = w.WhName
			}
		}
	}

	views := make([]RequisitionView, 0, len(rows))
	for _, r := range rows {
		agg := aggMap[r.ID]
		proj := docstate.Project(billtype.InvRequisition, docstate.Facts{
			DocStatus:   r.DocStatus,
			Closed:      r.Closed,
			ExecStatus:  r.ExecStatus,
			TotalQty:    r.TotalQty,
			LinkedQty:   agg.LinkedQty,
			ExecutedQty: agg.ExecutedQty,
			RemainQty:   agg.RemainQty,
		})
		v := RequisitionView{
			ID:            r.ID,
			BillNo:        r.BillNo,
			BillDate:      r.BillDate,
			DeptID:        r.DeptID,
			ApplicantID:   r.ApplicantID,
			WarehouseID:   r.WarehouseID,
			PurposeCode:   r.PurposeCode,
			RequiredDate:  r.RequiredDate,
			DocStatus:     r.DocStatus,
			ExecStatus:    r.ExecStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			Closed:        r.Closed,
			CloseReason:   r.CloseReason,
			SourceChannel: r.SourceChannel,
			TotalQty:      r.TotalQty,
			LinkedQty:     agg.LinkedQty,
			ExecutedQty:   agg.ExecutedQty,
			RemainQty:     agg.RemainQty,
			EstAmount:     decPtr(r.EstAmount),
			Remark:        r.Remark,
			Version:       r.Version,
			WfInstanceID:  r.WfInstanceID,
			ApprovedAt:    r.ApprovedAt,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
		}
		if r.DeptID != nil {
			v.DeptName = deptMap[*r.DeptID]
		}
		if r.ApplicantID != nil {
			if u, ok := userMap[*r.ApplicantID]; ok {
				v.ApplicantName = u.DisplayName()
			}
		}
		if r.WarehouseID != nil {
			v.WhName = whMap[*r.WarehouseID]
		}
		views = append(views, v)
	}

	mask.Apply(ctx, &views)
	return views, total, nil
}

func (s *Service) GetRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	doc, err := s.visibleRequisition(ctx, pgdb.DB(ctx), id)
	if err != nil {
		return nil, err
	}
	var items []model.InvRequisitionItem
	if err := pgdb.DB(ctx).Where("requisition_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, httpx.Internal("查询领用申请明细失败", err)
	}

	// 并发拉取物料信息、用户/部门名称、仓库名称与下游出库单摘要，降低 DB RTT 叠加
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var userIDs []uuid.UUID
	var deptIDs []uuid.UUID
	if doc.ApplicantID != nil {
		userIDs = append(userIDs, *doc.ApplicantID)
	}
	if doc.DeptID != nil {
		deptIDs = append(deptIDs, *doc.DeptID)
	}

	var (
		wg          sync.WaitGroup
		itemInfoMap = make(map[uuid.UUID]mdmapi.ItemInfo, len(itemIDs))
		userMap     map[uuid.UUID]auditmeta.UserOption
		deptMap     map[uuid.UUID]string
		names       auditmeta.Names
		whName      string
		downDocs    []RequisitionDownstreamDoc
	)

	if s.mdm != nil && len(itemIDs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if infos, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
				itemInfoMap = infos
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		userMap, deptMap = auditmeta.ResolveUserDeptMaps(ctx, userIDs, deptIDs)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		names = auditmeta.ResolveNames(ctx, doc.DeptID, doc.CreatedBy, doc.UpdatedBy, doc.ApprovedBy)
	}()

	if s.mdm != nil && doc.WarehouseID != nil && *doc.WarehouseID != uuid.Nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if wh, err := s.mdm.GetWarehouse(ctx, *doc.WarehouseID); err == nil && wh != nil {
				whName = wh.WhName
			}
		}()
	}

	if s.bill != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if linksMap, err := s.bill.ListDownstreamLineLinks(ctx, billtype.InvRequisition, []uuid.UUID{doc.ID}, billtype.InvOtherOut); err == nil {
				byDoc := make(map[uuid.UUID]*RequisitionDownstreamDoc)
				order := make([]uuid.UUID, 0)
				for _, lnk := range linksMap[doc.ID] {
					agg, ok := byDoc[lnk.TgtID]
					if !ok {
						agg = &RequisitionDownstreamDoc{
							TgtType:   lnk.TgtType,
							TgtID:     lnk.TgtID,
							TgtBillNo: lnk.TgtBillNo,
							TgtStatus: lnk.TgtStatus,
							Qty:       decimal.Zero,
						}
						byDoc[lnk.TgtID] = agg
						order = append(order, lnk.TgtID)
					}
					agg.Qty = agg.Qty.Add(lnk.Qty)
				}
				for _, tid := range order {
					downDocs = append(downDocs, *byDoc[tid])
				}
			}
		}()
	}

	wg.Wait()

	linkedSum := decimal.Zero
	executedSum := decimal.Zero
	remainSum := decimal.Zero
	itemViews := make([]RequisitionItemView, 0, len(items))
	for _, it := range items {
		linkedSum = linkedSum.Add(it.LinkedQty)
		executedSum = executedSum.Add(it.ExecutedQty)
		rem := decimal.Zero
		if !it.Closed && it.Qty.GreaterThan(it.LinkedQty) {
			rem = it.Qty.Sub(it.LinkedQty)
		}
		remainSum = remainSum.Add(rem)
		iv := RequisitionItemView{
			ID:            it.ID,
			RequisitionID: it.RequisitionID,
			LineNo:        it.LineNo,
			ItemID:        it.ItemID,
			UnitID:        it.UnitID,
			Qty:           it.Qty,
			LinkedQty:     it.LinkedQty,
			ExecutedQty:   it.ExecutedQty,
			RemainQty:     rem,
			EstUnitCost:   decPtr(it.EstUnitCost),
			EstAmount:     decPtr(it.EstAmount),
			RequiredDate:  it.RequiredDate,
			Closed:        it.Closed,
			Remark:        it.Remark,
		}
		if info, ok := itemInfoMap[it.ItemID]; ok {
			iv.ItemCode = info.ItemCode
			iv.ItemName = info.ItemName
			iv.Spec = info.Spec
			iv.UnitName = info.BaseUnitName
		}
		itemViews = append(itemViews, iv)
	}

	proj := docstate.Project(billtype.InvRequisition, docstate.Facts{
		DocStatus:   doc.DocStatus,
		Closed:      doc.Closed,
		ExecStatus:  doc.ExecStatus,
		TotalQty:    doc.TotalQty,
		LinkedQty:   linkedSum,
		ExecutedQty: executedSum,
		RemainQty:   remainSum,
	})

	resp := &RequisitionDetailResp{
		RequisitionView: RequisitionView{
			ID:            doc.ID,
			BillNo:        doc.BillNo,
			BillDate:      doc.BillDate,
			DeptID:        doc.DeptID,
			DeptName:      names.DeptName,
			ApplicantID:   doc.ApplicantID,
			WarehouseID:   doc.WarehouseID,
			WhName:        whName,
			PurposeCode:   doc.PurposeCode,
			RequiredDate:  doc.RequiredDate,
			DocStatus:     doc.DocStatus,
			ExecStatus:    doc.ExecStatus,
			Status:        string(proj.Status),
			StatusLabel:   proj.Label,
			StatusTag:     proj.Tag,
			Closed:        doc.Closed,
			CloseReason:   doc.CloseReason,
			SourceChannel: doc.SourceChannel,
			TotalQty:      doc.TotalQty,
			LinkedQty:     linkedSum,
			ExecutedQty:   executedSum,
			RemainQty:     remainSum,
			EstAmount:     decPtr(doc.EstAmount),
			Remark:        doc.Remark,
			Version:       doc.Version,
			WfInstanceID:  doc.WfInstanceID,
			ApprovedAt:    doc.ApprovedAt,
			CreatedAt:     doc.CreatedAt,
			UpdatedAt:     doc.UpdatedAt,
		},
		CreatedByName:  names.CreatedByName,
		UpdatedByName:  names.UpdatedByName,
		ApprovedByName: names.ApprovedByName,
		Items:          itemViews,
		DownstreamDocs: downDocs,
	}
	if doc.DeptID != nil && resp.DeptName == "" {
		resp.DeptName = deptMap[*doc.DeptID]
	}
	if doc.ApplicantID != nil {
		if u, ok := userMap[*doc.ApplicantID]; ok {
			resp.ApplicantName = u.DisplayName()
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildRequisitionItems(ctx context.Context, reqID uuid.UUID, whID *uuid.UUID, reqItems []RequisitionItemReq) ([]model.InvRequisitionItem, decimal.Decimal, decimal.Decimal, error) {
	if len(reqItems) == 0 {
		return nil, decimal.Zero, decimal.Zero, httpx.BadRequest("领用申请明细不能为空")
	}
	itemIDs := make([]uuid.UUID, 0, len(reqItems))
	for _, it := range reqItems {
		itemIDs = append(itemIDs, it.ItemID)
	}
	itemInfoMap := make(map[uuid.UUID]mdmapi.ItemInfo, len(itemIDs))
	if s.mdm != nil {
		if infos, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
			itemInfoMap = infos
		}
	}
	costWhID := uuid.Nil
	if whID != nil {
		costWhID = *whID
	}

	totalQty := decimal.Zero
	totalEstAmt := decimal.Zero
	items := make([]model.InvRequisitionItem, 0, len(reqItems))
	for i, it := range reqItems {
		if it.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, decimal.Zero, decimal.Zero, httpx.BadRequest(fmt.Sprintf("第 %d 行申请数量必须大于 0", i+1))
		}
		unitID := it.UnitID
		if unitID == uuid.Nil {
			if info, ok := itemInfoMap[it.ItemID]; ok {
				unitID = info.BaseUnitID
			}
		}
		estCost, _ := s.GetAvgCost(ctx, costWhID, it.ItemID)
		estAmt := money.RoundAmount(it.Qty.Mul(estCost))
		totalQty = totalQty.Add(it.Qty)
		totalEstAmt = totalEstAmt.Add(estAmt)
		items = append(items, model.InvRequisitionItem{
			ID:            pgdb.NewID(),
			RequisitionID: reqID,
			LineNo:        i + 1,
			ItemID:        it.ItemID,
			UnitID:        unitID,
			Qty:           it.Qty,
			LinkedQty:     decimal.Zero,
			ExecutedQty:   decimal.Zero,
			EstUnitCost:   estCost,
			EstAmount:     estAmt,
			RequiredDate:  it.RequiredDate,
			Closed:        false,
			Remark:        strings.TrimSpace(it.Remark),
		})
	}
	return items, totalQty, money.RoundAmount(totalEstAmt), nil
}

func (s *Service) CreateRequisition(ctx context.Context, req SaveRequisitionReq) (*RequisitionDetailResp, error) {
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	uid := currentUserID(ctx)
	applicantID := req.ApplicantID
	if applicantID == nil || *applicantID == uuid.Nil {
		applicantID = uid
	}
	deptID := req.DeptID
	if (deptID == nil || *deptID == uuid.Nil) && applicantID != nil {
		deptID = auditmeta.UserDeptID(ctx, *applicantID)
	}
	billNo, err := s.nextBillNo(ctx, billtype.InvRequisition, "IRQ")
	if err != nil {
		return nil, err
	}
	docID := pgdb.NewID()
	now := time.Now()

	items, totalQty, estAmt, err := s.buildRequisitionItems(ctx, docID, req.WarehouseID, req.Items)
	if err != nil {
		return nil, err
	}

	doc := model.InvRequisition{
		BaseModel: pgdb.BaseModel{
			ID:        docID,
			CreatedBy: uid,
			UpdatedBy: uid,
			CreatedAt: now,
			UpdatedAt: now,
		},
		BillNo:        billNo,
		BillDate:      billDate,
		DeptID:        deptID,
		ApplicantID:   applicantID,
		WarehouseID:   req.WarehouseID,
		PurposeCode:   normalizePurposeCode(req.PurposeCode),
		RequiredDate:  req.RequiredDate,
		DocStatus:     docstate.Draft,
		ExecStatus:    docstate.ExecNone,
		Closed:        false,
		SourceChannel: normalizeSourceChannel(req.SourceChannel),
		TotalQty:      totalQty,
		EstAmount:     estAmt,
		Remark:        strings.TrimSpace(req.Remark),
		Version:       1,
	}

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		if err := db.Create(&doc).Error; err != nil {
			return httpx.Internal("创建领用申请单失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("创建领用申请明细失败", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvRequisition, doc.ID, doc.BillNo, docstate.ActionSave, "", doc.DocStatus, "")
	return s.GetRequisition(ctx, doc.ID)
}

func (s *Service) UpdateRequisition(ctx context.Context, id uuid.UUID, req SaveRequisitionReq) (*RequisitionDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		visible, err := s.visibleRequisition(txCtx, db, id)
		if err != nil {
			return err
		}
		var doc model.InvRequisition
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", visible.ID).First(&doc).Error; err != nil {
			return httpx.NotFound("领用申请单不存在")
		}
		if !docstate.CanEdit(doc.DocStatus) || doc.Closed {
			return httpx.Conflict("只有草稿或已驳回状态的领用申请单允许修改")
		}
		items, totalQty, estAmt, err := s.buildRequisitionItems(txCtx, doc.ID, req.WarehouseID, req.Items)
		if err != nil {
			return err
		}
		if err := db.Where("requisition_id = ?", doc.ID).Delete(&model.InvRequisitionItem{}).Error; err != nil {
			return httpx.Internal("清理旧领用申请明细失败", err)
		}
		if err := db.Create(&items).Error; err != nil {
			return httpx.Internal("写入领用申请明细失败", err)
		}
		billDate := req.BillDate
		if billDate.IsZero() {
			billDate = doc.BillDate
		}
		applicantID := req.ApplicantID
		if applicantID == nil || *applicantID == uuid.Nil {
			applicantID = doc.ApplicantID
		}
		deptID := req.DeptID
		if (deptID == nil || *deptID == uuid.Nil) && applicantID != nil {
			deptID = auditmeta.UserDeptID(txCtx, *applicantID)
		}
		return db.Model(&doc).Updates(map[string]any{
			"bill_date":     billDate,
			"dept_id":       deptID,
			"applicant_id":  applicantID,
			"warehouse_id":  req.WarehouseID,
			"purpose_code":  normalizePurposeCode(req.PurposeCode),
			"required_date": req.RequiredDate,
			"total_qty":     totalQty,
			"est_amount":    estAmt,
			"remark":        strings.TrimSpace(req.Remark),
			"version":       gorm.Expr("version + 1"),
			"updated_by":    uid,
			"updated_at":    now,
		}).Error
	}); err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) DeleteRequisition(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		visible, err := s.visibleRequisition(txCtx, db, id)
		if err != nil {
			return err
		}
		var doc model.InvRequisition
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", visible.ID).First(&doc).Error; err != nil {
			return httpx.NotFound("领用申请单不存在")
		}
		if !docstate.CanDelete(doc.DocStatus) {
			return httpx.Conflict("当前单据状态不允许删除")
		}
		return db.Delete(&doc).Error
	})
}

func (s *Service) SubmitRequisition(ctx context.Context, id uuid.UUID, comment string) (*RequisitionDetailResp, error) {
	if _, err := s.visibleRequisition(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if s.bill == nil {
		return nil, httpx.Internal("单据中台服务未就绪", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.InvRequisition,
		BillID:   id,
		Comment:  strings.TrimSpace(comment),
	}); err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) UnauditRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	if _, err := s.visibleRequisition(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if s.bill == nil {
		return nil, httpx.Internal("单据中台服务未就绪", nil)
	}
	if _, err := s.bill.Unaudit(ctx, billapi.ActionReq{
		BillType: billtype.InvRequisition,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) CloseRequisition(ctx context.Context, id uuid.UUID, reason string) (*RequisitionDetailResp, error) {
	if _, err := s.visibleRequisition(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if s.bill == nil {
		return nil, httpx.Internal("单据中台服务未就绪", nil)
	}
	if _, err := s.bill.Close(ctx, billapi.ActionReq{
		BillType: billtype.InvRequisition,
		BillID:   id,
		Comment:  strings.TrimSpace(reason),
	}); err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) ReopenRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	if _, err := s.visibleRequisition(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if s.bill == nil {
		return nil, httpx.Internal("单据中台服务未就绪", nil)
	}
	if _, err := s.bill.Reopen(ctx, billapi.ActionReq{
		BillType: billtype.InvRequisition,
		BillID:   id,
	}); err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

// PushRequisitionToOtherOut 将已审核的领用申请单下推生成其他出库单草稿，同事务写 bill_link 反写 linked_qty。
func (s *Service) PushRequisitionToOtherOut(ctx context.Context, id uuid.UUID, req PushRequisitionToOtherOutReq) (*OtherOutDetailResp, error) {
	if req.WarehouseID == uuid.Nil {
		return nil, httpx.BadRequest("请选择发料出库仓库")
	}
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	now := time.Now()
	billDate := now
	if req.BillDate != nil && !req.BillDate.IsZero() {
		billDate = *req.BillDate
	}

	var outID uuid.UUID
	var outBillNo string
	var srcBillNo string
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		visible, err := s.visibleRequisition(txCtx, db, id)
		if err != nil {
			return err
		}
		var src model.InvRequisition
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", visible.ID).First(&src).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("领用申请单不存在")
			}
			return httpx.Internal("查询领用申请单失败", err)
		}
		srcBillNo = src.BillNo
		if src.DocStatus != docstate.Approved {
			return httpx.Conflict("只有已审核的领用申请单允许下推发料")
		}
		if src.Closed {
			return httpx.Conflict("领用申请单已关闭，不允许下推发料")
		}

		var srcItems []model.InvRequisitionItem
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("requisition_id = ?", id).Order("line_no ASC").Find(&srcItems).Error; err != nil {
			return httpx.Internal("查询领用申请明细失败", err)
		}
		srcMap := make(map[uuid.UUID]model.InvRequisitionItem, len(srcItems))
		for _, it := range srcItems {
			srcMap[it.ID] = it
		}

		// 若未传 lines 则自动带入全部剩余未推量行
		type pushLine struct {
			srcItem model.InvRequisitionItem
			qty     decimal.Decimal
		}
		chosen := make([]pushLine, 0, len(srcItems))
		if len(req.Lines) == 0 {
			for _, it := range srcItems {
				if it.Closed {
					continue
				}
				rem := it.Qty.Sub(it.LinkedQty)
				if rem.IsPositive() {
					chosen = append(chosen, pushLine{srcItem: it, qty: rem})
				}
			}
		} else {
			for _, l := range req.Lines {
				it, ok := srcMap[l.SrcLineID]
				if !ok {
					return httpx.BadRequest("下推明细行不属于当前领用申请单")
				}
				if it.Closed {
					return httpx.Conflict(fmt.Sprintf("第 %d 行已关闭，不可下推", it.LineNo))
				}
				qty := l.Qty
				if qty.LessThanOrEqual(decimal.Zero) {
					qty = it.Qty.Sub(it.LinkedQty)
				}
				if qty.LessThanOrEqual(decimal.Zero) {
					continue
				}
				chosen = append(chosen, pushLine{srcItem: it, qty: qty})
			}
		}
		if len(chosen) == 0 {
			return httpx.Conflict("当前领用申请单已无剩余可下推数量")
		}

		no, err := s.nextBillNo(txCtx, billtype.InvOtherOut, "OOT")
		if err != nil {
			return err
		}
		outID = pgdb.NewID()
		outBillNo = no

		handlerID := req.HandlerID
		if handlerID == nil || *handlerID == uuid.Nil {
			handlerID = src.ApplicantID
		}
		remark := strings.TrimSpace(req.Remark)
		if remark == "" {
			remark = fmt.Sprintf("由领用申请单 %s 下推发料", src.BillNo)
		}

		totalQty := decimal.Zero
		outItems := make([]model.InvOtherOutItem, 0, len(chosen))
		links := make([]billapi.LinkInput, 0, len(chosen))
		for idx, ch := range chosen {
			lineID := pgdb.NewID()
			srcIDCopy := src.ID
			srcLineIDCopy := ch.srcItem.ID
			totalQty = totalQty.Add(ch.qty)
			outItems = append(outItems, model.InvOtherOutItem{
				ID:          lineID,
				OtherOutID:  outID,
				LineNo:      idx + 1,
				ItemID:      ch.srcItem.ItemID,
				LocationID:  uuid.Nil,
				BatchID:     uuid.Nil,
				BatchNo:     "",
				StockStatus: invapi.StockStatusNormal,
				Qty:         ch.qty,
				UnitCost:    decimal.Zero,
				Amount:      decimal.Zero,
				SrcType:     billtype.InvRequisition,
				SrcID:       &srcIDCopy,
				SrcLineID:   &srcLineIDCopy,
				Remark:      ch.srcItem.Remark,
			})
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.InvRequisition,
				SrcID:     src.ID,
				SrcLineID: ch.srcItem.ID,
				TgtLineID: lineID,
				ItemID:    ch.srcItem.ItemID,
				Qty:       ch.qty,
				RuleCode:  "inv_req_to_other_out",
			})
		}

		outDoc := model.InvOtherOut{
			BaseModel: pgdb.BaseModel{
				ID:        outID,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:        outBillNo,
			BillDate:      billDate,
			WarehouseID:   req.WarehouseID,
			ReasonCode:    src.PurposeCode,
			DeptID:        src.DeptID,
			HandlerID:     handlerID,
			DocStatus:     docstate.Draft,
			PostSeq:       0,
			TotalQty:      totalQty,
			TotalAmount:   decimal.Zero,
			SourceChannel: docstate.ChannelPush,
			Remark:        remark,
			Version:       1,
		}
		if err := db.Create(&outDoc).Error; err != nil {
			return httpx.Internal("下推创建其他出库单失败", err)
		}
		if err := db.Create(&outItems).Error; err != nil {
			return httpx.Internal("下推创建其他出库明细失败", err)
		}
		if s.bill != nil {
			if err := s.bill.Link(txCtx, billtype.InvOtherOut, outID, docstate.Draft, links); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	s.logDocAction(ctx, billtype.InvRequisition, id, srcBillNo, docstate.ActionPush, docstate.Approved, docstate.Approved, fmt.Sprintf("下推其他出库单 %s", outBillNo))
	s.logDocAction(ctx, billtype.InvOtherOut, outID, outBillNo, docstate.ActionSave, "", docstate.Draft, "领用申请下推生成")
	return s.GetOtherOut(ctx, outID)
}

// ============================================================================
// bill 单据中台注册（生命周期 + 审批流 + BOTP SourceProvider + 追溯速览）
// ============================================================================

// RegisterRequisitionLifecycle 向 bill 中台注册领用申请单的生命周期、审批流表单及 BOTP 提供者。
func (s *Service) RegisterRequisitionLifecycle() {
	if s.bill == nil {
		return
	}

	p2 := 2
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.InvRequisition,
		Name:     "领用申请单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "申请单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "purposeLabel", Label: "领用用途", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "deptId", Label: "领用部门", Type: "dept", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "applicantId", Label: "领用人", Type: "user", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "whName", Label: "期望仓库", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "totalQty", Label: "申请总数", Type: "number", Precision: &p2, Readonly: true, Group: "数量与估价", Span: 1},
			{Key: "estAmount", Label: "预估金额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "数量与估价", Span: 1},
			{Key: "remark", Label: "领用说明", Type: "textarea", Readonly: true, Group: "基本信息", Span: 2},
		},
		LoadState:     s.loadRequisitionState,
		UpdateState:   s.updateRequisitionState,
		BuildWfVars:   s.buildRequisitionWfVars,
		BeforeSubmit:  s.beforeRequisitionSubmit,
		BeforeUnaudit: s.beforeRequisitionUnaudit,
		BeforeClose:   s.beforeRequisitionClose,
	})

	reqSrc := &invRequisitionSource{svc: s}
	s.bill.RegisterSource(billtype.InvRequisition, reqSrc)
	s.bill.RegisterDetailProvider(billtype.InvRequisition, reqSrc)

	otherOutSrc := &invOtherOutSource{svc: s}
	s.bill.RegisterSource(billtype.InvOtherOut, otherOutSrc)
	s.bill.RegisterDetailProvider(billtype.InvOtherOut, otherOutSrc)
}

func (s *Service) loadRequisitionState(ctx context.Context, id uuid.UUID, forUpdate bool) (*billapi.BillState, error) {
	db := pgdb.DB(ctx)
	if forUpdate {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var m model.InvRequisition
	if err := db.Where("id = ?", id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("领用申请单不存在")
		}
		return nil, httpx.Internal("查询领用申请单状态失败", err)
	}
	return &billapi.BillState{
		ID:            m.ID,
		BillNo:        m.BillNo,
		BillDate:      m.BillDate,
		DocStatus:     m.DocStatus,
		SourceChannel: m.SourceChannel,
		Closed:        m.Closed,
		WfInstanceID:  m.WfInstanceID,
		Version:       m.Version,
	}, nil
}

func (s *Service) updateRequisitionState(txCtx context.Context, id uuid.UUID, patch billapi.StatePatch) error {
	updates := map[string]any{
		"version":    gorm.Expr("version + 1"),
		"updated_at": time.Now(),
	}
	if uid := currentUserID(txCtx); uid != nil {
		updates["updated_by"] = uid
	}
	if patch.DocStatus != nil {
		updates["doc_status"] = *patch.DocStatus
	}
	if patch.WfInstanceID != nil {
		if *patch.WfInstanceID == uuid.Nil {
			updates["wf_instance_id"] = nil
		} else {
			updates["wf_instance_id"] = *patch.WfInstanceID
		}
	}
	if patch.ApprovedAt != nil {
		updates["approved_at"] = patch.ApprovedAt
	} else if patch.DocStatus != nil && *patch.DocStatus == docstate.Draft {
		updates["approved_at"] = nil
		updates["approved_by"] = nil
	}
	if patch.ApprovedBy != nil {
		updates["approved_by"] = patch.ApprovedBy
	}
	if patch.Closed != nil {
		updates["closed"] = *patch.Closed
		if !*patch.Closed {
			updates["closed_at"] = nil
			updates["closed_by"] = nil
			updates["close_reason"] = ""
		}
	}
	if patch.ClosedAt != nil {
		updates["closed_at"] = patch.ClosedAt
	}
	if patch.ClosedBy != nil {
		updates["closed_by"] = patch.ClosedBy
	}
	if patch.CloseReason != nil {
		updates["close_reason"] = *patch.CloseReason
	}
	return pgdb.DB(txCtx).Model(&model.InvRequisition{}).Where("id = ?", id).Updates(updates).Error
}

func (s *Service) buildRequisitionWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.InvRequisition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, err
	}
	whName := "未指定（发料时选择）"
	if s.mdm != nil && m.WarehouseID != nil && *m.WarehouseID != uuid.Nil {
		if wh, err := s.mdm.GetWarehouse(ctx, *m.WarehouseID); err == nil && wh != nil {
			whName = wh.WhName
		}
	}
	estFloat, _ := m.EstAmount.Float64()
	qtyFloat, _ := m.TotalQty.Float64()
	vars := map[string]any{
		"billNo":        m.BillNo,
		"purposeCode":   m.PurposeCode,
		"purposeLabel":  purposeLabel(m.PurposeCode),
		"whName":        whName,
		"totalQty":      qtyFloat,
		"estAmount":     estFloat,
		"sourceChannel": m.SourceChannel,
		"remark":        m.Remark,
	}
	if m.DeptID != nil {
		vars["deptId"] = m.DeptID.String()
	}
	if m.ApplicantID != nil {
		vars["applicantId"] = m.ApplicantID.String()
	}
	if m.WarehouseID != nil {
		vars["warehouseId"] = m.WarehouseID.String()
	}
	return vars, nil
}

func (s *Service) beforeRequisitionSubmit(ctx context.Context, id uuid.UUID) error {
	var doc model.InvRequisition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&doc).Error; err != nil {
		return httpx.NotFound("领用申请单不存在")
	}
	var items []model.InvRequisitionItem
	if err := pgdb.DB(ctx).Where("requisition_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return httpx.Internal("查询领用申请明细失败", err)
	}
	if len(items) == 0 {
		return httpx.BadRequest("领用申请明细不能为空")
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	stockMap, err := s.QueryRequisitionAvailable(ctx, doc.WarehouseID, itemIDs)
	if err != nil {
		return err
	}
	// 汇总同物料申请量，校验：当前可用 + 调拨在途 + 预计入库 >= 申请量（含在途放行）
	reqQtyByItem := make(map[uuid.UUID]decimal.Decimal, len(items))
	firstLineByItem := make(map[uuid.UUID]int, len(items))
	for _, it := range items {
		reqQtyByItem[it.ItemID] = reqQtyByItem[it.ItemID].Add(it.Qty)
		if _, ok := firstLineByItem[it.ItemID]; !ok {
			firstLineByItem[it.ItemID] = it.LineNo
		}
	}
	for itemID, reqQty := range reqQtyByItem {
		sm := stockMap[itemID.String()]
		supply := sm.AvailableQty.Add(sm.InTransitQty).Add(sm.ExpectedInQty)
		if reqQty.GreaterThan(supply) {
			return httpx.Conflict(fmt.Sprintf(
				"第 %d 行物料当前可用库存（%s）与在途/预计入库（%s）合计不足申请数量（%s），无法提交审批",
				firstLineByItem[itemID],
				sm.AvailableQty.String(),
				sm.InTransitQty.Add(sm.ExpectedInQty).String(),
				reqQty.String(),
			))
		}
	}
	return nil
}

func (s *Service) beforeRequisitionUnaudit(ctx context.Context, id uuid.UUID) error {
	if s.bill != nil {
		has, err := s.bill.HasActiveDownstream(ctx, billtype.InvRequisition, id)
		if err != nil {
			return err
		}
		if has {
			return httpx.Conflict("该领用申请单已下推其他出库单，请先删除或作废下游出库单后再反审核")
		}
	}
	return nil
}

func (s *Service) beforeRequisitionClose(ctx context.Context, id uuid.UUID) error {
	var m model.InvRequisition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return httpx.NotFound("领用申请单不存在")
	}
	if m.DocStatus != docstate.Approved {
		return httpx.Conflict("只有已审核的领用申请单允许关闭")
	}
	return nil
}

// ============================================================================
// BOTP SourceProvider & Trace DetailProvider
// ============================================================================

type invRequisitionSource struct {
	svc *Service
}

func (p *invRequisitionSource) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	if len(lineIDs) == 0 {
		return map[uuid.UUID]billapi.SourceLineInfo{}, nil
	}
	var items []model.InvRequisitionItem
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", lineIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(items))
	for _, it := range items {
		out[it.ID] = billapi.SourceLineInfo{
			SrcID:  it.RequisitionID,
			LineID: it.ID,
			LineNo: it.LineNo,
			ItemID: it.ItemID,
			Qty:    it.Qty,
			Closed: it.Closed,
		}
	}
	return out, nil
}

func (p *invRequisitionSource) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	db := pgdb.DB(txCtx)
	reqIDs := make(map[uuid.UUID]struct{})
	for _, it := range items {
		if err := db.Model(&model.InvRequisitionItem{}).Where("id = ?", it.SrcLineID).Updates(map[string]any{
			"linked_qty":   it.LinkedQty,
			"executed_qty": it.ExecutedQty,
		}).Error; err != nil {
			return err
		}
		reqIDs[it.SrcID] = struct{}{}
	}
	for reqID := range reqIDs {
		var lines []model.InvRequisitionItem
		if err := db.Where("requisition_id = ?", reqID).Find(&lines).Error; err != nil {
			return err
		}
		execStatus := docstate.ExecNone
		allDone := len(lines) > 0
		anyExec := false
		for _, l := range lines {
			if l.ExecutedQty.IsPositive() {
				anyExec = true
			}
			if !l.Closed && l.ExecutedQty.LessThan(l.Qty) {
				allDone = false
			}
		}
		if allDone && anyExec {
			execStatus = docstate.ExecDone
		} else if anyExec {
			execStatus = docstate.ExecPartial
		}
		if err := db.Model(&model.InvRequisition{}).Where("id = ?", reqID).Update("exec_status", execStatus).Error; err != nil {
			return err
		}
	}
	return nil
}

func (p *invRequisitionSource) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var m model.InvRequisition
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var execSum decimal.Decimal
	_ = pgdb.DB(ctx).Model(&model.InvRequisitionItem{}).
		Select("COALESCE(SUM(executed_qty), 0)").
		Where("requisition_id = ?", billID).
		Scan(&execSum).Error
	proj := docstate.Project(billtype.InvRequisition, docstate.Facts{
		DocStatus:  m.DocStatus,
		Closed:     m.Closed,
		ExecStatus: m.ExecStatus,
	})
	return &billapi.DocSummary{
		BillType:      billtype.InvRequisition,
		BillID:        m.ID.String(),
		BillNo:        m.BillNo,
		DocStatus:     m.DocStatus,
		ExecStatus:    m.ExecStatus,
		Closed:        m.Closed,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      m.BillDate.Format("2006-01-02"),
		AmountWithTax: m.EstAmount.StringFixed(2),
		TotalQty:      m.TotalQty.String(),
		CompletedQty:  execSum.String(),
		Remark:        m.Remark,
		Extra: map[string]string{
			"purpose": purposeLabel(m.PurposeCode),
		},
	}, nil
}

func (p *invRequisitionSource) TraceDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	if maxLines <= 0 {
		maxLines = 5
	}
	var m model.InvRequisition
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var items []model.InvRequisitionItem
	_ = pgdb.DB(ctx).Where("requisition_id = ?", billID).Order("line_no ASC").Find(&items).Error
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	infoMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if p.svc.mdm != nil && len(itemIDs) > 0 {
		if infos, err := p.svc.mdm.GetItems(ctx, itemIDs); err == nil {
			infoMap = infos
		}
	}
	proj := docstate.Project(billtype.InvRequisition, docstate.Facts{
		DocStatus:  m.DocStatus,
		Closed:     m.Closed,
		ExecStatus: m.ExecStatus,
	})
	amtStr := m.EstAmount.StringFixed(2)
	lines := make([]billapi.TraceDetailLine, 0, min(len(items), maxLines))
	for i, it := range items {
		if i >= maxLines {
			break
		}
		info := infoMap[it.ItemID]
		la := it.EstAmount.StringFixed(2)
		lines = append(lines, billapi.TraceDetailLine{
			LineNo:   it.LineNo,
			ItemCode: info.ItemCode,
			ItemName: info.ItemName,
			Spec:     info.Spec,
			UnitName: info.BaseUnitName,
			Qty:      it.Qty.String(),
			Amount:   &la,
		})
	}
	return &billapi.TraceDetail{
		BillType:      billtype.InvRequisition,
		BillTypeName:  "领用申请单",
		BillID:        m.ID.String(),
		BillNo:        m.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      m.BillDate.Format("2006-01-02"),
		AmountWithTax: &amtStr,
		AmountPerm:    "erp:field:inv_cost",
		TotalQty:      m.TotalQty.String(),
		Fields: []billapi.TraceDetailField{
			{Label: "领用用途", Value: purposeLabel(m.PurposeCode)},
		},
		Lines:     lines,
		LineCount: len(items),
		Remark:    m.Remark,
	}, nil
}

type invOtherOutSource struct {
	svc *Service
}

func (p *invOtherOutSource) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	return map[uuid.UUID]billapi.SourceLineInfo{}, nil
}

func (p *invOtherOutSource) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	return nil
}

func (p *invOtherOutSource) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var m model.InvOtherOut
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	proj := docstate.Project(billtype.InvOtherOut, docstate.Facts{DocStatus: m.DocStatus})
	return &billapi.DocSummary{
		BillType:      billtype.InvOtherOut,
		BillID:        m.ID.String(),
		BillNo:        m.BillNo,
		DocStatus:     m.DocStatus,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      m.BillDate.Format("2006-01-02"),
		AmountWithTax: m.TotalAmountWithTax.StringFixed(2),
		TotalQty:      m.TotalQty.String(),
		Remark:        m.Remark,
	}, nil
}

func (p *invOtherOutSource) TraceDetail(ctx context.Context, billID uuid.UUID, maxLines int) (*billapi.TraceDetail, error) {
	if maxLines <= 0 {
		maxLines = 5
	}
	var m model.InvOtherOut
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var items []model.InvOtherOutItem
	_ = pgdb.DB(ctx).Where("other_out_id = ?", billID).Order("line_no ASC").Find(&items).Error
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	infoMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if p.svc.mdm != nil && len(itemIDs) > 0 {
		if infos, err := p.svc.mdm.GetItems(ctx, itemIDs); err == nil {
			infoMap = infos
		}
	}
	proj := docstate.Project(billtype.InvOtherOut, docstate.Facts{DocStatus: m.DocStatus})
	amtStr := m.TotalAmountWithTax.StringFixed(2)
	lines := make([]billapi.TraceDetailLine, 0, min(len(items), maxLines))
	for i, it := range items {
		if i >= maxLines {
			break
		}
		info := infoMap[it.ItemID]
		la := it.AmountWithTax.StringFixed(2)
		lines = append(lines, billapi.TraceDetailLine{
			LineNo:   it.LineNo,
			ItemCode: info.ItemCode,
			ItemName: info.ItemName,
			Spec:     info.Spec,
			UnitName: info.BaseUnitName,
			Qty:      it.Qty.String(),
			Amount:   &la,
		})
	}
	return &billapi.TraceDetail{
		BillType:      billtype.InvOtherOut,
		BillTypeName:  "其他出库单",
		BillID:        m.ID.String(),
		BillNo:        m.BillNo,
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      m.BillDate.Format("2006-01-02"),
		AmountWithTax: &amtStr,
		AmountPerm:    "erp:field:inv_cost",
		TotalQty:      m.TotalQty.String(),
		Lines:         lines,
		LineCount:     len(items),
		Remark:        m.Remark,
	}, nil
}

// ReconcileRequisitionLinks 校验领用申请单行级 linked_qty / executed_qty 与 bill_link 实时聚合一致。
func (s *Service) ReconcileRequisitionLinks(ctx context.Context) (billapi.ReconcileCheckResult, error) {
	res := billapi.ReconcileCheckResult{
		Code:   "I4_INV_REQ",
		Name:   "领用申请单 BOTP 数量反写一致性",
		Module: "inv",
		Status: "passed",
	}
	if s.bill == nil {
		return res, nil
	}
	aggMap, err := s.bill.AggregateSourceLinks(ctx, billtype.InvRequisition)
	if err != nil {
		res.Status = "failed"
		res.Error = err.Error()
		return res, nil
	}
	var items []model.InvRequisitionItem
	if err := pgdb.DB(ctx).Find(&items).Error; err != nil {
		res.Status = "failed"
		res.Error = err.Error()
		return res, nil
	}
	for _, it := range items {
		agg := aggMap[it.ID]
		if !it.LinkedQty.Equal(agg.LinkedQty) || !it.ExecutedQty.Equal(agg.ExecutedQty) {
			res.Status = "failed"
			res.DiffCount++
			if len(res.Samples) < 10 {
				res.Samples = append(res.Samples, billapi.ReconcileDiff{
					Key:      it.ID.String(),
					Summary:  fmt.Sprintf("领用申请明细行#%d 反写数量不一致", it.LineNo),
					Expected: fmt.Sprintf("linked=%s, executed=%s", agg.LinkedQty, agg.ExecutedQty),
					Actual:   fmt.Sprintf("linked=%s, executed=%s", it.LinkedQty, it.ExecutedQty),
				})
			}
		}
	}
	return res, nil
}
