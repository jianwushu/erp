package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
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

type RequisitionQuery struct {
	BillNo     string
	DocStatus  string
	ExecStatus string
	Closed     *bool
	Page       int
	PageSize   int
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
	EstPrice            *decimal.Decimal `json:"estPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate             decimal.Decimal  `json:"taxRate"`
	EstPriceWithTax     *decimal.Decimal `json:"estPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmount           *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax    *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	RequiredDate        *time.Time       `json:"requiredDate,omitempty"`
	Closed              bool             `json:"closed"`
	Remark              string           `json:"remark"`
}

type RequisitionView struct {
	ID               uuid.UUID        `json:"id"`
	BillNo           string           `json:"billNo"`
	BillDate         time.Time        `json:"billDate"`
	DeptID           *uuid.UUID       `json:"deptId,omitempty"`
	ApplicantID      *uuid.UUID       `json:"applicantId,omitempty"`
	RequiredDate     *time.Time       `json:"requiredDate,omitempty"`
	DocStatus        string           `json:"docStatus"`
	ExecStatus       string           `json:"execStatus"`
	Closed           bool             `json:"closed"`
	CloseReason      string           `json:"closeReason,omitempty"`
	SourceChannel    string           `json:"sourceChannel"`
	TotalQty         decimal.Decimal  `json:"totalQty"`
	EstAmount        *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark           string           `json:"remark"`
	Version          int              `json:"version"`
	ApprovedAt       *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt        time.Time        `json:"createdAt"`
	UpdatedAt        time.Time        `json:"updatedAt"`
}

type RequisitionDetailResp struct {
	RequisitionView
	Items []RequisitionItemView `json:"items"`
}

type CloseRequisitionReq struct {
	Reason string `json:"reason"`
}

type PushToRFQLineReq struct {
	PrLineID uuid.UUID       `json:"prLineId" binding:"required"`
	Qty      decimal.Decimal `json:"qty"`
}

type PushToRFQReq struct {
	Title       string             `json:"title"`
	Deadline    *time.Time         `json:"deadline"`
	SupplierIDs []uuid.UUID        `json:"supplierIds"`
	Lines       []PushToRFQLineReq `json:"lines"`
	Remark      string             `json:"remark"`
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
	db := pgdb.DB(ctx).Model(&model.PurRequisition{})
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if q.ExecStatus != "" {
		db = db.Where("exec_status = ?", q.ExecStatus)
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
	out := make([]RequisitionView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRequisitionView(r))
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurRequisition
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurRequisitionItem
	if err := db.Where("requisition_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	resp := &RequisitionDetailResp{
		RequisitionView: toRequisitionView(head),
		Items:           make([]RequisitionItemView, 0, len(items)),
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		resp.Items = append(resp.Items, RequisitionItemView{
			ID:                  it.ID,
			RequisitionID:       it.RequisitionID,
			LineNo:              it.LineNo,
			ItemID:              it.ItemID,
			ItemCode:            info.ItemCode,
			ItemName:            info.ItemName,
			Spec:                info.Spec,
			UnitID:              it.UnitID,
			UnitName:            info.BaseUnitName,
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
			DeptID:           req.DeptID,
			ApplicantID:      applicantID,
			RequiredDate:     req.RequiredDate,
			DocStatus:        docstate.Draft,
			ExecStatus:       docstate.ExecNone,
			Closed:           false,
			SourceChannel:    channel,
			TotalQty:         totalQty,
			EstAmount:        docRes.Amount,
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
		var head model.PurRequisition
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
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
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":           billDate,
			"dept_id":             req.DeptID,
			"applicant_id":        req.ApplicantID,
			"required_date":       req.RequiredDate,
			"total_qty":           totalQty,
			"est_amount":          docRes.Amount,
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
		var head model.PurRequisition
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		return db.Delete(&head).Error
	})
}

func (s *Service) AuditRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurRequisition
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.DocStatus != docstate.Draft && head.DocStatus != docstate.Pending {
			return httpx.BadRequestKey("pur.error.doc_not_auditable")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"doc_status":  docstate.Approved,
			"approved_by": uid,
			"approved_at": &now,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) UnauditRequisition(ctx context.Context, id uuid.UUID) (*RequisitionDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurRequisition
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanUnaudit(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_unauditable")
		}
		if s.bill != nil {
			hasDown, err := s.bill.HasActiveDownstream(txCtx, billtype.PurRequisition, head.ID)
			if err != nil {
				return err
			}
			if hasDown {
				return httpx.BadRequestKey("pur.error.has_downstream")
			}
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

func (s *Service) CloseRequisition(ctx context.Context, id uuid.UUID, reason string) (*RequisitionDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurRequisition
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.Closed {
			return nil
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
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
		return db.Model(&model.PurRequisitionItem{}).Where("requisition_id = ?", head.ID).Update("closed", true).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetRequisition(ctx, id)
}

// ensureNoOpenRFQ 校验待下推的采购申请行没有进行中的询价单。
// “进行中”指询价单未删除且 rfq_status <> closed；询价单关闭后可对该行重新发起询价。
func (s *Service) ensureNoOpenRFQ(
	ctx context.Context,
	pushLines []PushToRFQLineReq,
	prItemMap map[uuid.UUID]model.PurRequisitionItem,
) error {
	if len(pushLines) == 0 {
		return nil
	}
	db := pgdb.DB(ctx)
	lineIDs := make([]uuid.UUID, 0, len(pushLines))
	for _, pl := range pushLines {
		lineIDs = append(lineIDs, pl.PrLineID)
	}

	var rfqItems []model.PurRFQItem
	if err := db.Where("src_pr_line_id IN ?", lineIDs).Find(&rfqItems).Error; err != nil {
		return err
	}
	if len(rfqItems) == 0 {
		return nil
	}
	rfqIDs := make([]uuid.UUID, 0, len(rfqItems))
	lineByRFQ := make(map[uuid.UUID][]uuid.UUID, len(rfqItems))
	for _, it := range rfqItems {
		if it.SrcPrLineID == nil {
			continue
		}
		rfqIDs = append(rfqIDs, it.RfqID)
		lineByRFQ[it.RfqID] = append(lineByRFQ[it.RfqID], *it.SrcPrLineID)
	}
	if len(rfqIDs) == 0 {
		return nil
	}

	var openRFQs []model.PurRFQ
	if err := db.Where("id IN ? AND rfq_status <> ?", rfqIDs, model.RFQStatusClosed).
		Order("bill_no ASC").Find(&openRFQs).Error; err != nil {
		return err
	}
	if len(openRFQs) == 0 {
		return nil
	}

	// 同一行可能被多张询价单引用，按行去重并保留最早的一张单号
	lineRFQ := make(map[uuid.UUID]string, len(lineIDs))
	for _, rfq := range openRFQs {
		for _, lineID := range lineByRFQ[rfq.ID] {
			if _, ok := lineRFQ[lineID]; !ok {
				lineRFQ[lineID] = rfq.BillNo
			}
		}
	}
	msgs := make([]string, 0, len(lineIDs))
	for _, lineID := range lineIDs {
		billNo, ok := lineRFQ[lineID]
		if !ok {
			continue
		}
		lineNo := 0
		if it, exist := prItemMap[lineID]; exist {
			lineNo = it.LineNo
		}
		msgs = append(msgs, fmt.Sprintf("第 %d 行（询价单 %s）", lineNo, billNo))
	}
	if len(msgs) == 0 {
		return nil
	}
	return httpx.BadRequest("以下采购申请行已有进行中的询价单，请先完成或关闭该询价单后再重新询价：" + strings.Join(msgs, "、"))
}

// PushRequisitionToRFQ 将已审核采购申请下推为询价单（通过 bill.Link 写入上下游关系，禁止业务代码直接改 linked_qty/exec_status）。
func (s *Service) PushRequisitionToRFQ(ctx context.Context, prID uuid.UUID, req PushToRFQReq) (*RFQDetailResp, error) {
	var rfqID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var pr model.PurRequisition
		if err := db.Where("id = ?", prID).First(&pr).Error; err != nil {
			return err
		}
		if pr.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的采购申请允许下推询价单")
		}
		if pr.Closed {
			return httpx.BadRequest("已关闭的采购申请不允许下推")
		}

		var prItems []model.PurRequisitionItem
		if err := db.Where("requisition_id = ?", pr.ID).Order("line_no ASC").Find(&prItems).Error; err != nil {
			return err
		}
		prItemMap := make(map[uuid.UUID]model.PurRequisitionItem, len(prItems))
		for _, it := range prItems {
			prItemMap[it.ID] = it
		}

		// 若未显式指定下推明细，则默认下推全部未关闭且有剩余可推数量的行
		pushLines := req.Lines
		if len(pushLines) == 0 {
			for _, it := range prItems {
				if it.Closed {
					continue
				}
				rem := it.Qty.Sub(it.LinkedQty)
				if rem.GreaterThan(decimal.Zero) {
					pushLines = append(pushLines, PushToRFQLineReq{
						PrLineID: it.ID,
						Qty:      rem,
					})
				}
			}
		}
		if len(pushLines) == 0 {
			return httpx.BadRequest("没有可下推的采购申请明细行")
		}

		// 守卫：同一申请行若已有进行中的询价单（未关闭、未删除），不允许重复发起询价。
		// 询价关系为 TraceOnly（不占用申请数量），没有此守卫时重复下推会产生多张内容相同的询价单。
		if err := s.ensureNoOpenRFQ(txCtx, pushLines, prItemMap); err != nil {
			return err
		}

		billNo, err := s.nextCode(txCtx, billtype.PurRFQ, "RFQ")
		if err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = fmt.Sprintf("来自采购申请 %s 的询价", pr.BillNo)
		}
		rfq := model.PurRFQ{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:     billNo,
			BillDate:   now.Truncate(24 * time.Hour),
			Title:      title,
			Deadline:   req.Deadline,
			RfqStatus:  model.RFQStatusDraft,
			SourcePrID: &pr.ID,
			Remark:     strings.TrimSpace(req.Remark),
			Version:    1,
		}

		rfqItems := make([]model.PurRFQItem, 0, len(pushLines))
		links := make([]billapi.LinkInput, 0, len(pushLines))
		for i, pl := range pushLines {
			src, ok := prItemMap[pl.PrLineID]
			if !ok {
				return httpx.BadRequest("采购申请行不存在")
			}
			if src.Closed {
				return httpx.BadRequest("采购申请行已关闭，无法下推")
			}
			qty := pl.Qty
			if qty.IsZero() {
				qty = src.Qty.Sub(src.LinkedQty)
			}
			if !qty.GreaterThan(decimal.Zero) {
				return httpx.BadRequest("下推数量必须大于 0")
			}
			srcLineID := src.ID
			tgtLineID := pgdb.NewID()
			rfqItems = append(rfqItems, model.PurRFQItem{
				ID:           tgtLineID,
				RfqID:        rfq.ID,
				LineNo:       i + 1,
				ItemID:       src.ItemID,
				UnitID:       src.UnitID,
				Qty:          qty,
				RequiredDate: src.RequiredDate,
				SrcPrLineID:  &srcLineID,
				Remark:       src.Remark,
			})
			// 询价只表示“该申请行已发起询价”，不消耗申请数量：
			// 关系仅用于全链路追溯（TraceOnly），申请表 linked_qty / executed_qty 只由真正下推的订单/询价结果变动。
			links = append(links, billapi.LinkInput{
				SrcType:   billtype.PurRequisition,
				SrcID:     pr.ID,
				SrcLineID: src.ID,
				TgtLineID: tgtLineID,
				Qty:       qty,
				RuleCode:  "pur_req_to_rfq",
				TraceOnly: true,
			})
		}

		if err := db.Create(&rfq).Error; err != nil {
			return err
		}
		if err := db.Create(&rfqItems).Error; err != nil {
			return err
		}
		if len(req.SupplierIDs) > 0 {
			sups := make([]model.PurRFQSupplier, 0, len(req.SupplierIDs))
			seen := make(map[uuid.UUID]struct{}, len(req.SupplierIDs))
			for _, sid := range req.SupplierIDs {
				if sid == uuid.Nil {
					continue
				}
				if _, dup := seen[sid]; dup {
					continue
				}
				if _, err := s.validateSupplierActive(txCtx, sid); err != nil {
					return err
				}
				seen[sid] = struct{}{}
				sups = append(sups, model.PurRFQSupplier{
					ID:         pgdb.NewID(),
					RfqID:      rfq.ID,
					SupplierID: sid,
					Quoted:     false,
				})
			}
			if len(sups) > 0 {
				if err := db.Create(&sups).Error; err != nil {
					return err
				}
			}
		}

		// 经 bill_link 写入上下游关系，由 bill 引擎反写 PR 的 linked_qty / exec_status
		if s.bill != nil {
			if err := s.bill.Link(txCtx, billtype.PurRFQ, rfq.ID, docstate.Draft, links); err != nil {
				return err
			}
		}

		rfqID = rfq.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, rfqID)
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
	return &billapi.DocSummary{
		BillType:      billtype.PurRequisition,
		BillID:        pr.ID.String(),
		BillNo:        pr.BillNo,
		DocStatus:     pr.DocStatus,
		BillDate:      pr.BillDate.Format("2006-01-02"),
		AmountWithTax: pr.EstAmountWithTax.StringFixed(2),
	}, nil
}
