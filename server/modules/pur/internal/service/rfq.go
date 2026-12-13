package service

import (
	"context"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 询价单（pur_rfq / pur_rfq_item / pur_rfq_supplier）
// ============================================================================

type RFQQuery struct {
	BillNo    string
	Keyword   string
	RfqStatus string
	Page      int
	PageSize  int
}

type RFQItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	RequiredDate *time.Time      `json:"requiredDate"`
	SrcPrLineID  *uuid.UUID      `json:"srcPrLineId"`
	Remark       string          `json:"remark"`
}

type SaveRFQReq struct {
	BillDate    time.Time    `json:"billDate"`
	Title       string       `json:"title" binding:"required"`
	Deadline    *time.Time   `json:"deadline"`
	SourcePrID  *uuid.UUID   `json:"sourcePrId"`
	Remark      string       `json:"remark"`
	Items       []RFQItemReq `json:"items" binding:"required,min=1"`
	SupplierIDs []uuid.UUID  `json:"supplierIds"`
}

type RFQItemView struct {
	model.PurRFQItem
	ItemCode string `json:"itemCode,omitempty"`
	ItemName string `json:"itemName,omitempty"`
	Spec     string `json:"spec,omitempty"`
	UnitName string `json:"unitName,omitempty"`
}

type RFQSupplierView struct {
	model.PurRFQSupplier
	SupplierCode string          `json:"supplierCode,omitempty"`
	SupplierName string          `json:"supplierName,omitempty"`
	Grade        string          `json:"grade,omitempty"`
	CreditScore  decimal.Decimal `json:"creditScore"`
}

type RFQView struct {
	model.PurRFQ
	ItemCount           int        `json:"itemCount"`
	SupplierCount       int        `json:"supplierCount"`
	QuotedCount         int        `json:"quotedCount"`
	ConfirmedQuoteCount int        `json:"confirmedQuoteCount"`
	SentAt              *time.Time `json:"sentAt,omitempty"`
}

type RFQDetailResp struct {
	RFQView
	Items     []RFQItemView     `json:"items"`
	Suppliers []RFQSupplierView `json:"suppliers"`
}

func computeRFQViewStats(
	rfq model.PurRFQ,
	itemCount, supplierCount, supQuotedCount int,
	minInvitedAt *time.Time,
	totalQuotes, confirmedQuotes int,
) RFQView {
	confirmed := confirmedQuotes
	if supQuotedCount > confirmed {
		confirmed = supQuotedCount
	}
	quoted := totalQuotes
	if confirmed > quoted {
		quoted = confirmed
	}
	sentAt := minInvitedAt
	if sentAt == nil && rfq.RfqStatus != model.RFQStatusDraft && !rfq.UpdatedAt.IsZero() {
		t := rfq.UpdatedAt
		sentAt = &t
	}
	return RFQView{
		PurRFQ:              rfq,
		ItemCount:           itemCount,
		SupplierCount:       supplierCount,
		QuotedCount:         quoted,
		ConfirmedQuoteCount: confirmed,
		SentAt:              sentAt,
	}
}

func (s *Service) loadRFQMap(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]model.PurRFQ, error) {
	rfqMap := make(map[uuid.UUID]model.PurRFQ)
	if len(ids) == 0 {
		return rfqMap, nil
	}
	uniq := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return rfqMap, nil
	}
	var rfqs []model.PurRFQ
	if err := pgdb.DB(ctx).Model(&model.PurRFQ{}).Select("id, bill_no, title").Where("id IN ?", uniq).Find(&rfqs).Error; err != nil {
		return nil, err
	}
	for _, rfq := range rfqs {
		rfqMap[rfq.ID] = rfq
	}
	return rfqMap, nil
}

func (s *Service) enrichRFQViews(ctx context.Context, rows []model.PurRFQ) ([]RFQView, error) {
	if len(rows) == 0 {
		return []RFQView{}, nil
	}
	db := pgdb.DB(ctx)
	rfqIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		rfqIDs = append(rfqIDs, r.ID)
	}

	type rfqCountRow struct {
		RfqID uuid.UUID `gorm:"column:rfq_id"`
		Cnt   int       `gorm:"column:cnt"`
	}
	var itemRows []rfqCountRow
	if err := db.Model(&model.PurRFQItem{}).
		Select("rfq_id, COUNT(*) AS cnt").
		Where("rfq_id IN ?", rfqIDs).
		Group("rfq_id").
		Scan(&itemRows).Error; err != nil {
		return nil, err
	}
	itemCountMap := make(map[uuid.UUID]int, len(itemRows))
	for _, r := range itemRows {
		itemCountMap[r.RfqID] = r.Cnt
	}

	type rfqSupAggRow struct {
		RfqID     uuid.UUID  `gorm:"column:rfq_id"`
		Cnt       int        `gorm:"column:cnt"`
		QuotedCnt int        `gorm:"column:quoted_cnt"`
		MinSentAt *time.Time `gorm:"column:min_sent_at"`
	}
	var supRows []rfqSupAggRow
	if err := db.Model(&model.PurRFQSupplier{}).
		Select("rfq_id, COUNT(*) AS cnt, SUM(CASE WHEN quoted THEN 1 ELSE 0 END) AS quoted_cnt, MIN(invited_at) AS min_sent_at").
		Where("rfq_id IN ?", rfqIDs).
		Group("rfq_id").
		Scan(&supRows).Error; err != nil {
		return nil, err
	}
	supAggMap := make(map[uuid.UUID]rfqSupAggRow, len(supRows))
	for _, r := range supRows {
		supAggMap[r.RfqID] = r
	}

	type rfqQuoteAggRow struct {
		RfqID        uuid.UUID `gorm:"column:rfq_id"`
		TotalCnt     int       `gorm:"column:total_cnt"`
		ConfirmedCnt int       `gorm:"column:confirmed_cnt"`
	}
	var quoteRows []rfqQuoteAggRow
	if err := db.Model(&model.PurQuote{}).
		Select("rfq_id, SUM(CASE WHEN quote_status NOT IN ('expired','voided') THEN 1 ELSE 0 END) AS total_cnt, SUM(CASE WHEN quote_status = ? THEN 1 ELSE 0 END) AS confirmed_cnt", model.QuoteStatusConfirmed).
		Where("rfq_id IN ?", rfqIDs).
		Group("rfq_id").
		Scan(&quoteRows).Error; err != nil {
		return nil, err
	}
	quoteAggMap := make(map[uuid.UUID]rfqQuoteAggRow, len(quoteRows))
	for _, r := range quoteRows {
		quoteAggMap[r.RfqID] = r
	}

	out := make([]RFQView, 0, len(rows))
	for _, r := range rows {
		sa := supAggMap[r.ID]
		qa := quoteAggMap[r.ID]
		out = append(out, computeRFQViewStats(
			r,
			itemCountMap[r.ID],
			sa.Cnt,
			sa.QuotedCnt,
			sa.MinSentAt,
			qa.TotalCnt,
			qa.ConfirmedCnt,
		))
	}
	return out, nil
}

func (s *Service) ListRFQs(ctx context.Context, q RFQQuery) ([]RFQView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurRFQ{})
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		db = db.Where("(bill_no ILIKE ? OR title ILIKE ? OR remark ILIKE ?)", kw, kw, kw)
	}
	if q.RfqStatus != "" {
		db = db.Where("rfq_status = ?", q.RfqStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurRFQ
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out, err := s.enrichRFQViews(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (s *Service) GetRFQ(ctx context.Context, id uuid.UUID) (*RFQDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurRFQ
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurRFQItem
	if err := db.Where("rfq_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	var sups []model.PurRFQSupplier
	if err := db.Where("rfq_id = ?", id).Find(&sups).Error; err != nil {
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

	views, err := s.enrichRFQViews(ctx, []model.PurRFQ{head})
	if err != nil {
		return nil, err
	}
	resp := &RFQDetailResp{
		RFQView:   views[0],
		Items:     make([]RFQItemView, 0, len(items)),
		Suppliers: make([]RFQSupplierView, 0, len(sups)),
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		resp.Items = append(resp.Items, RFQItemView{
			PurRFQItem: it,
			ItemCode:   info.ItemCode,
			ItemName:   info.ItemName,
			Spec:       info.Spec,
			UnitName:   info.BaseUnitName,
		})
	}
	for _, sup := range sups {
		sv := RFQSupplierView{PurRFQSupplier: sup}
		if s.mdm != nil {
			if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, sup.SupplierID); err == nil && p != nil {
				sv.SupplierCode = p.Code
				sv.SupplierName = p.Name
				sv.Grade = p.Grade
				sv.CreditScore = p.CreditScore
			}
		}
		resp.Suppliers = append(resp.Suppliers, sv)
	}
	return resp, nil
}

func (s *Service) buildRFQItemsAndSuppliers(ctx context.Context, rfqID uuid.UUID, req SaveRFQReq) ([]model.PurRFQItem, []model.PurRFQSupplier, error) {
	itemIDs := make([]uuid.UUID, 0, len(req.Items))
	for _, it := range req.Items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, nil, err
		}
		itemMap = m
	}

	items := make([]model.PurRFQItem, 0, len(req.Items))
	for i, it := range req.Items {
		if !it.Qty.GreaterThan(decimal.Zero) {
			return nil, nil, httpx.BadRequest("询价数量必须大于 0")
		}
		unitID := it.UnitID
		if unitID == uuid.Nil {
			if info, ok := itemMap[it.ItemID]; ok {
				unitID = info.BaseUnitID
			}
		}
		items = append(items, model.PurRFQItem{
			ID:           pgdb.NewID(),
			RfqID:        rfqID,
			LineNo:       i + 1,
			ItemID:       it.ItemID,
			UnitID:       unitID,
			Qty:          it.Qty,
			RequiredDate: it.RequiredDate,
			SrcPrLineID:  it.SrcPrLineID,
			Remark:       strings.TrimSpace(it.Remark),
		})
	}

	sups := make([]model.PurRFQSupplier, 0, len(req.SupplierIDs))
	seen := make(map[uuid.UUID]struct{}, len(req.SupplierIDs))
	for _, sid := range req.SupplierIDs {
		if sid == uuid.Nil {
			continue
		}
		if _, dup := seen[sid]; dup {
			continue
		}
		if _, err := s.validateSupplierActive(ctx, sid); err != nil {
			return nil, nil, err
		}
		seen[sid] = struct{}{}
		sups = append(sups, model.PurRFQSupplier{
			ID:         pgdb.NewID(),
			RfqID:      rfqID,
			SupplierID: sid,
			Quoted:     false,
		})
	}
	return items, sups, nil
}

func (s *Service) CreateRFQ(ctx context.Context, req SaveRFQReq) (*RFQDetailResp, error) {
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}
	var id uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.PurRFQ, "RFQ")
		if err != nil {
			return err
		}
		rfqID := pgdb.NewID()
		items, sups, err := s.buildRFQItemsAndSuppliers(txCtx, rfqID, req)
		if err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		head := model.PurRFQ{
			BaseModel: pgdb.BaseModel{
				ID:        rfqID,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:     billNo,
			BillDate:   billDate,
			Title:      strings.TrimSpace(req.Title),
			Deadline:   req.Deadline,
			RfqStatus:  model.RFQStatusDraft,
			SourcePrID: req.SourcePrID,
			Remark:     strings.TrimSpace(req.Remark),
			Version:    1,
		}
		db := pgdb.DB(txCtx)
		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if len(sups) > 0 {
			if err := db.Create(&sups).Error; err != nil {
				return err
			}
		}
		id = head.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, id)
}

func (s *Service) UpdateRFQ(ctx context.Context, id uuid.UUID, req SaveRFQReq) (*RFQDetailResp, error) {
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now().Truncate(24 * time.Hour)
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurRFQ
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.RfqStatus != model.RFQStatusDraft {
			return httpx.BadRequest("仅草稿状态的询价单允许编辑")
		}
		items, sups, err := s.buildRFQItemsAndSuppliers(txCtx, head.ID, req)
		if err != nil {
			return err
		}
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"bill_date":  billDate,
			"title":      strings.TrimSpace(req.Title),
			"deadline":   req.Deadline,
			"remark":     strings.TrimSpace(req.Remark),
			"updated_by": uid,
			"updated_at": time.Now(),
			"version":    gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("rfq_id = ?", head.ID).Delete(&model.PurRFQItem{}).Error; err != nil {
			return err
		}
		if err := db.Where("rfq_id = ?", head.ID).Delete(&model.PurRFQSupplier{}).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		if len(sups) > 0 {
			if err := db.Create(&sups).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, id)
}

func (s *Service) DeleteRFQ(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurRFQ
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.RfqStatus != model.RFQStatusDraft {
			return httpx.BadRequest("仅草稿状态的询价单允许删除")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurRFQ, head.ID); err != nil {
				return err
			}
		}
		return db.Delete(&head).Error
	})
}

func (s *Service) SendRFQ(ctx context.Context, id uuid.UUID) (*RFQDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurRFQ
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.RfqStatus != model.RFQStatusDraft {
			return httpx.BadRequest("仅草稿状态的询价单允许发出")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"rfq_status": model.RFQStatusSent,
			"updated_by": uid,
			"updated_at": now,
			"version":    gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Model(&model.PurRFQSupplier{}).
			Where("rfq_id = ? AND invited_at IS NULL", head.ID).
			Update("invited_at", now).Error; err != nil {
			return err
		}
		if s.bill != nil && head.SourcePrID != nil {
			if err := s.bill.Execute(txCtx, billtype.PurRFQ, head.ID, docstate.Approved); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, id)
}

func (s *Service) CloseRFQ(ctx context.Context, id uuid.UUID) (*RFQDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurRFQ
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.RfqStatus == model.RFQStatusClosed {
			return nil
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"rfq_status": model.RFQStatusClosed,
			"updated_by": uid,
			"updated_at": now,
			"version":    gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, id)
}
