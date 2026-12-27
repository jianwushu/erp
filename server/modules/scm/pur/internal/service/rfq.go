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
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	RFQStatusDraft      = "draft"
	RFQStatusInquiring  = "inquiring"
	RFQStatusEvaluating = "evaluating"
	RFQStatusAwarded    = "awarded"
	RFQStatusClosed     = "closed"

	RFQInviteInvited  = "invited"
	RFQInviteQuoted   = "quoted"
	RFQInviteDeclined = "declined"
)

type RFQQuery struct {
	BillNo    string
	Title     string
	DocStatus string
	RFQStatus string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	BuyerID  *uuid.UUID
	Page     int
	PageSize int
}

type RFQItemReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	RequiredDate *time.Time      `json:"requiredDate"`
	TargetPrice  decimal.Decimal `json:"targetPrice"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type RFQSupplierReq struct {
	SupplierID   uuid.UUID `json:"supplierId"`
	ContactName  string    `json:"contactName"`
	ContactPhone string    `json:"contactPhone"`
	Remark       string    `json:"remark"`
}

type SaveRFQReq struct {
	Title        string           `json:"title"`
	BillDate     *time.Time       `json:"billDate"`
	DeadlineAt   *time.Time       `json:"deadlineAt"`
	BuyerID      *uuid.UUID       `json:"buyerId"`
	DeptID       *uuid.UUID       `json:"deptId"`
	CurrencyCode string           `json:"currencyCode"`
	TaxIncluded  *bool            `json:"taxIncluded"`
	SourcePRID   *uuid.UUID       `json:"sourcePrId"`
	Remark       string           `json:"remark"`
	Items        []RFQItemReq     `json:"items"`
	Suppliers    []RFQSupplierReq `json:"suppliers"`
}

type RFQView struct {
	ID             uuid.UUID  `json:"id"`
	BillNo         string     `json:"billNo"`
	Title          string     `json:"title"`
	BillDate       string     `json:"billDate"`
	DeadlineAt     *time.Time `json:"deadlineAt,omitempty"`
	BuyerID        *uuid.UUID `json:"buyerId,omitempty"`
	DeptID         *uuid.UUID `json:"deptId,omitempty"`
	CurrencyCode   string     `json:"currencyCode"`
	TaxIncluded    bool       `json:"taxIncluded"`
	SourcePRID     *uuid.UUID `json:"sourcePrId,omitempty"`
	SourcePRNo     string     `json:"sourcePrNo,omitempty"`
	DocStatus         string     `json:"docStatus"`
	RFQStatus         string     `json:"rfqStatus"`
	AwardStatus       string     `json:"awardStatus"`
	AwardWfInstanceID *uuid.UUID `json:"awardWfInstanceId,omitempty"`
	Status            string     `json:"status"`
	StatusLabel    string     `json:"statusLabel"`
	StatusTag      string     `json:"statusTag"`
	AwardedAt      *time.Time `json:"awardedAt,omitempty"`
	AwardReason    string     `json:"awardReason"`
	Closed         bool       `json:"closed"`
	ClosedAt       *time.Time `json:"closedAt,omitempty"`
	CloseReason    string     `json:"closeReason"`
	ItemCount      int        `json:"itemCount"`
	SupplierCount  int        `json:"supplierCount"`
	QuotedCount    int        `json:"quotedCount"`
	PushedOrderNos []string   `json:"pushedOrderNos,omitempty"`
	Remark         string     `json:"remark"`
	ApprovedAt     *time.Time `json:"approvedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type RFQItemView struct {
	ID                  uuid.UUID        `json:"id"`
	RFQID               uuid.UUID        `json:"rfqId"`
	LineNo              int              `json:"lineNo"`
	ItemID              uuid.UUID        `json:"itemId"`
	ItemCode            string           `json:"itemCode,omitempty"`
	ItemName            string           `json:"itemName,omitempty"`
	Spec                string           `json:"spec,omitempty"`
	UnitID              uuid.UUID        `json:"unitId"`
	UnitName            string           `json:"unitName,omitempty"`
	Qty                 decimal.Decimal  `json:"qty"`
	RequiredDate        *time.Time       `json:"requiredDate,omitempty"`
	TargetPrice         *decimal.Decimal `json:"targetPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	SrcType             string           `json:"srcType,omitempty"`
	SrcID               *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID           *uuid.UUID       `json:"srcLineId,omitempty"`
	AwardedQuoteItemID  *uuid.UUID       `json:"awardedQuoteItemId,omitempty"`
	AwardedSupplierID   *uuid.UUID       `json:"awardedSupplierId,omitempty"`
	AwardedSupplierName string           `json:"awardedSupplierName,omitempty"`
	AwardedPrice        *decimal.Decimal `json:"awardedPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark              string           `json:"remark"`
}

type RFQSupplierView struct {
	ID                 uuid.UUID        `json:"id"`
	RFQID              uuid.UUID        `json:"rfqId"`
	SupplierID         uuid.UUID        `json:"supplierId"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	InviteStatus       string           `json:"inviteStatus"`
	QuoteID            *uuid.UUID       `json:"quoteId,omitempty"`
	QuoteBillNo        string           `json:"quoteBillNo,omitempty"`
	QuoteStatus        string           `json:"quoteStatus,omitempty"`
	QuoteAmountWithTax *decimal.Decimal `json:"quoteAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	QuotedAt           *time.Time       `json:"quotedAt,omitempty"`
	ContactName        string           `json:"contactName"`
	ContactPhone       string           `json:"contactPhone" mask:"erp:field:partner_contact" sens:"S2"`
	Remark             string           `json:"remark"`
}

type RFQDetailResp struct {
	RFQView
	auditmeta.Names
	UpdatedAt time.Time         `json:"updatedAt"`
	Items     []RFQItemView     `json:"items"`
	Suppliers []RFQSupplierView `json:"suppliers"`
}

// CompareMatrixQuoteCell 比价矩阵中单个供应商对某询价行的报价单元格。
type CompareMatrixQuoteCell struct {
	QuoteID           uuid.UUID        `json:"quoteId"`
	QuoteBillNo       string           `json:"quoteBillNo"`
	QuoteItemID       uuid.UUID        `json:"quoteItemId"`
	SupplierID        uuid.UUID        `json:"supplierId"`
	SupplierCode      string           `json:"supplierCode"`
	SupplierName      string           `json:"supplierName"`
	CurrencyCode      string           `json:"currencyCode"`
	MinQty            decimal.Decimal  `json:"minQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays      int              `json:"leadTimeDays"`
	MeetsMOQ          bool             `json:"meetsMoq"`
	IsMatchedTier     bool             `json:"isMatchedTier"`
	IsLowest          bool             `json:"isLowest"`
	IsWinner          bool             `json:"isWinner"`
	WinQty            decimal.Decimal  `json:"winQty"`
	DiffFromLowest    *decimal.Decimal `json:"diffFromLowest,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiffFromLowestPct string           `json:"diffFromLowestPct,omitempty"`
	DiffFromRefPct    string           `json:"diffFromRefPct,omitempty"`
	Remark            string           `json:"remark"`
}

type CompareMatrixRow struct {
	RFQItemID          uuid.UUID                `json:"rfqItemId"`
	LineNo             int                      `json:"lineNo"`
	ItemID             uuid.UUID                `json:"itemId"`
	ItemCode           string                   `json:"itemCode"`
	ItemName           string                   `json:"itemName"`
	Spec               string                   `json:"spec"`
	UnitName           string                   `json:"unitName"`
	Qty                decimal.Decimal          `json:"qty"`
	TargetPrice        *decimal.Decimal         `json:"targetPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	CurrentListPrice   *decimal.Decimal         `json:"currentListPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LowestPriceWithTax *decimal.Decimal         `json:"lowestPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AwardedQuoteItemID *uuid.UUID               `json:"awardedQuoteItemId,omitempty"`
	AwardedSupplierID  *uuid.UUID               `json:"awardedSupplierId,omitempty"`
	Quotes             []CompareMatrixQuoteCell `json:"quotes"`
}

type RFQCompareMatrixResp struct {
	RFQID          uuid.UUID          `json:"rfqId"`
	BillNo         string             `json:"billNo"`
	Title          string             `json:"title"`
	RFQStatus         string             `json:"rfqStatus"`
	AwardStatus       string             `json:"awardStatus"`
	AwardWfInstanceID *uuid.UUID         `json:"awardWfInstanceId,omitempty"`
	TaxIncluded       bool               `json:"taxIncluded"`
	Closed         bool               `json:"closed"`
	AwardedAt      *time.Time         `json:"awardedAt,omitempty"`
	AwardReason    string             `json:"awardReason"`
	SupplierCount  int                `json:"supplierCount"`
	QuotedCount    int                `json:"quotedCount"`
	PushedOrderNos []string           `json:"pushedOrderNos,omitempty"`
	Rows           []CompareMatrixRow `json:"rows"`
}

type AwardLineReq struct {
	RFQItemID   uuid.UUID       `json:"rfqItemId"`
	QuoteItemID uuid.UUID       `json:"quoteItemId"`
	WinQty      decimal.Decimal `json:"winQty"`
}

type AwardRFQReq struct {
	AwardReason string         `json:"awardReason"`
	Lines       []AwardLineReq `json:"lines"`
}

type PushRFQToPriceListReq struct {
	Mode          string     `json:"mode"` // new | change (default: new)
	EffectiveFrom *time.Time `json:"effectiveFrom"`
	EffectiveTo   *time.Time `json:"effectiveTo"`
	Remark        string     `json:"remark"`
}

type PushRFQResult struct {
	CreatedIDs     []uuid.UUID `json:"createdIds"`
	CreatedBillNos []string    `json:"createdBillNos"`
	TargetType     string      `json:"targetType"`
}

// loadRFQPushedOrderNos 批量查询询价单已下推且未作废的采购订单号列表。
func (s *Service) loadRFQPushedOrderNos(ctx context.Context, rfqIDs []uuid.UUID) map[uuid.UUID][]string {
	res := make(map[uuid.UUID][]string)
	if len(rfqIDs) == 0 {
		return res
	}
	db := pgdb.DB(ctx)
	var qs []struct {
		ID    uuid.UUID `gorm:"column:id"`
		RFQID uuid.UUID `gorm:"column:rfq_id"`
	}
	if err := db.Model(&model.PurQuote{}).Select("id, rfq_id").Where("rfq_id IN ?", rfqIDs).Scan(&qs).Error; err != nil || len(qs) == 0 {
		return res
	}
	quoteToRFQ := make(map[uuid.UUID]uuid.UUID, len(qs))
	quoteIDs := make([]uuid.UUID, 0, len(qs))
	for _, q := range qs {
		quoteToRFQ[q.ID] = q.RFQID
		quoteIDs = append(quoteIDs, q.ID)
	}
	var links []struct {
		SrcID  uuid.UUID `gorm:"column:src_id"`
		BillNo string    `gorm:"column:bill_no"`
	}
	if err := db.Table("pur_order_item AS oi").
		Select("DISTINCT oi.src_id, o.bill_no").
		Joins("JOIN pur_order AS o ON o.id = oi.order_id").
		Where("oi.src_type = ? AND oi.src_id IN ? AND o.deleted_at IS NULL AND o.doc_status <> ?", billtype.PurQuote, quoteIDs, docstate.Voided).
		Order("o.bill_no ASC").
		Scan(&links).Error; err != nil {
		return res
	}
	seen := make(map[uuid.UUID]map[string]struct{})
	for _, lk := range links {
		rfqID, ok := quoteToRFQ[lk.SrcID]
		if !ok || lk.BillNo == "" {
			continue
		}
		if seen[rfqID] == nil {
			seen[rfqID] = make(map[string]struct{})
		}
		if _, dup := seen[rfqID][lk.BillNo]; dup {
			continue
		}
		seen[rfqID][lk.BillNo] = struct{}{}
		res[rfqID] = append(res[rfqID], lk.BillNo)
	}
	return res
}

func (s *Service) ListRFQs(ctx context.Context, q RFQQuery) ([]RFQView, int64, error) {
	page, size := NormalizePage(q.Page, q.PageSize)
	db := applyDataScope(ctx, pgdb.DB(ctx).Model(&model.PurRFQ{}), "dept_id", "buyer_id")
	if kw := strings.TrimSpace(q.BillNo); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(bill_no ILIKE ? OR title ILIKE ?)", like, like)
	}
	if kw := strings.TrimSpace(q.Title); kw != "" {
		db = db.Where("title ILIKE ?", "%"+kw+"%")
	}
	if st := strings.TrimSpace(q.DocStatus); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	if st := strings.TrimSpace(q.RFQStatus); st != "" {
		// 兼容旧数据与前端筛选：rfqStatus=closed 映射为 closed 标志；其余按生命周期状态过滤
		if st == RFQStatusClosed {
			db = db.Where("closed = true")
		} else {
			db = db.Where("rfq_status = ?", st)
		}
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurRFQ, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	if q.BuyerID != nil && *q.BuyerID != uuid.Nil {
		db = db.Where("buyer_id = ?", *q.BuyerID)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurRFQ
	if err := db.Order("created_at DESC, bill_no DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	ids := make([]uuid.UUID, 0, len(rows))
	prIDs := make([]uuid.UUID, 0)
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.SourcePRID != nil && *r.SourcePRID != uuid.Nil {
			prIDs = append(prIDs, *r.SourcePRID)
		}
	}

	itemCounts := make(map[uuid.UUID]int, len(ids))
	supCounts := make(map[uuid.UUID]int, len(ids))
	quotedCounts := make(map[uuid.UUID]int, len(ids))
	if len(ids) > 0 {
		var ic []struct {
			RFQID uuid.UUID `gorm:"column:rfq_id"`
			Cnt   int       `gorm:"column:cnt"`
		}
		_ = pgdb.DB(ctx).Model(&model.PurRFQItem{}).Select("rfq_id, COUNT(*) AS cnt").Where("rfq_id IN ?", ids).Group("rfq_id").Scan(&ic).Error
		for _, c := range ic {
			itemCounts[c.RFQID] = c.Cnt
		}

		var sc []struct {
			RFQID  uuid.UUID `gorm:"column:rfq_id"`
			Total  int       `gorm:"column:total"`
			Quoted int       `gorm:"column:quoted"`
		}
		_ = pgdb.DB(ctx).Model(&model.PurRFQSupplier{}).
			Select("rfq_id, COUNT(*) AS total, COUNT(*) FILTER (WHERE invite_status = 'quoted') AS quoted").
			Where("rfq_id IN ?", ids).Group("rfq_id").Scan(&sc).Error
		for _, c := range sc {
			supCounts[c.RFQID] = c.Total
			quotedCounts[c.RFQID] = c.Quoted
		}
	}

	prMap := make(map[uuid.UUID]string, len(prIDs))
	if len(prIDs) > 0 {
		var prs []struct {
			ID     uuid.UUID `gorm:"column:id"`
			BillNo string    `gorm:"column:bill_no"`
		}
		_ = pgdb.DB(ctx).Model(&model.PurRequisition{}).Select("id, bill_no").Where("id IN ?", prIDs).Scan(&prs).Error
		for _, p := range prs {
			prMap[p.ID] = p.BillNo
		}
	}

	pushedOrdersMap := s.loadRFQPushedOrderNos(ctx, ids)

	out := make([]RFQView, 0, len(rows))
	for _, r := range rows {
		proj := docstate.Project(billtype.PurRFQ, docstate.Facts{
			DocStatus:   r.DocStatus,
			RFQStatus:   r.RFQStatus,
			AwardStatus: r.AwardStatus,
			Closed:      r.Closed,
		})
		v := RFQView{
			ID:                r.ID,
			BillNo:            r.BillNo,
			Title:             r.Title,
			BillDate:          r.BillDate.Format("2006-01-02"),
			DeadlineAt:        r.DeadlineAt,
			BuyerID:           r.BuyerID,
			DeptID:            r.DeptID,
			CurrencyCode:      r.CurrencyCode,
			TaxIncluded:       r.TaxIncluded,
			SourcePRID:        r.SourcePRID,
			DocStatus:         r.DocStatus,
			RFQStatus:         r.RFQStatus,
			AwardStatus:       r.AwardStatus,
			AwardWfInstanceID: r.AwardWfInstanceID,
			Status:            string(proj.Status),
			StatusLabel:    proj.Label,
			StatusTag:      proj.Tag,
			AwardedAt:      r.AwardedAt,
			AwardReason:    r.AwardReason,
			Closed:         r.Closed,
			ClosedAt:       r.ClosedAt,
			CloseReason:    r.CloseReason,
			ItemCount:      itemCounts[r.ID],
			SupplierCount:  supCounts[r.ID],
			QuotedCount:    quotedCounts[r.ID],
			PushedOrderNos: pushedOrdersMap[r.ID],
			Remark:         r.Remark,
			ApprovedAt:     r.ApprovedAt,
			CreatedAt:      r.CreatedAt,
		}
		if r.SourcePRID != nil {
			v.SourcePRNo = prMap[*r.SourcePRID]
		}
		out = append(out, v)
	}
	return out, total, nil
}

func (s *Service) GetRFQ(ctx context.Context, id uuid.UUID) (*RFQDetailResp, error) {
	db := pgdb.DB(ctx)
	head, err := visibleRFQ(ctx, db, id)
	if err != nil {
		return nil, httpx.NotFound("采购询价单不存在")
	}
	var items []model.PurRFQItem
	if err := db.Where("rfq_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	var sups []model.PurRFQSupplier
	if err := db.Where("rfq_id = ?", id).Order("id ASC").Find(&sups).Error; err != nil {
		return nil, err
	}

	itemIDs := make([]uuid.UUID, 0, len(items))
	supIDs := make([]uuid.UUID, 0, len(sups))
	quoteIDs := make([]uuid.UUID, 0)
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
		if it.AwardedSupplierID != nil && *it.AwardedSupplierID != uuid.Nil {
			supIDs = append(supIDs, *it.AwardedSupplierID)
		}
	}
	for _, sp := range sups {
		supIDs = append(supIDs, sp.SupplierID)
		if sp.QuoteID != nil && *sp.QuoteID != uuid.Nil {
			quoteIDs = append(quoteIDs, *sp.QuoteID)
		}
	}

	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	supMap := s.prefetchSuppliers(ctx, supIDs)

	// 查询该询价单关联的全部未删除报价单（含草稿），用于展示报价状态与金额
	var rfqQuotes []model.PurQuote
	_ = db.Where("rfq_id = ?", id).Order("created_at DESC").Find(&rfqQuotes).Error
	quoteByID := make(map[uuid.UUID]model.PurQuote, len(rfqQuotes))
	quoteBySup := make(map[uuid.UUID]model.PurQuote, len(rfqQuotes))
	for _, q := range rfqQuotes {
		quoteByID[q.ID] = q
		if _, exists := quoteBySup[q.SupplierID]; !exists {
			quoteBySup[q.SupplierID] = q
		}
	}
	_ = quoteIDs

	sourcePRNo := ""
	if head.SourcePRID != nil && *head.SourcePRID != uuid.Nil {
		var pr struct {
			BillNo string `gorm:"column:bill_no"`
		}
		_ = db.Model(&model.PurRequisition{}).Select("bill_no").Where("id = ?", *head.SourcePRID).First(&pr).Error
		sourcePRNo = pr.BillNo
	}

	itemViews := make([]RFQItemView, 0, len(items))
	for _, it := range items {
		info := itemMap[it.ItemID]
		awSupName := ""
		if it.AwardedSupplierID != nil {
			if p, ok := supMap[*it.AwardedSupplierID]; ok {
				awSupName = p.Name
			}
		}
		var targetPtr *decimal.Decimal
		if it.TargetPrice.IsPositive() {
			targetPtr = decPtr(it.TargetPrice)
		}
		itemViews = append(itemViews, RFQItemView{
			ID:                  it.ID,
			RFQID:               it.RFQID,
			LineNo:              it.LineNo,
			ItemID:              it.ItemID,
			ItemCode:            info.ItemCode,
			ItemName:            info.ItemName,
			Spec:                info.Spec,
			UnitID:              it.UnitID,
			UnitName:            info.BaseUnitName,
			Qty:                 it.Qty,
			RequiredDate:        it.RequiredDate,
			TargetPrice:         targetPtr,
			SrcType:             it.SrcType,
			SrcID:               it.SrcID,
			SrcLineID:           it.SrcLineID,
			AwardedQuoteItemID:  it.AwardedQuoteItemID,
			AwardedSupplierID:   it.AwardedSupplierID,
			AwardedSupplierName: awSupName,
			AwardedPrice:        it.AwardedPrice,
			Remark:              it.Remark,
		})
	}

	quotedCnt := 0
	supViews := make([]RFQSupplierView, 0, len(sups))
	for _, sp := range sups {
		if sp.InviteStatus == RFQInviteQuoted {
			quotedCnt++
		}
		code, name := "", ""
		if p, ok := supMap[sp.SupplierID]; ok {
			code, name = p.Code, p.Name
		}
		var qID *uuid.UUID = sp.QuoteID
		qNo, qStatus := "", ""
		var qAmt *decimal.Decimal
		if sp.QuoteID != nil {
			if q, ok := quoteByID[*sp.QuoteID]; ok {
				qNo = q.BillNo
				qStatus = q.QuoteStatus
				qAmt = decPtr(q.TotalAmountWithTax)
			}
		}
		if qNo == "" {
			if q, ok := quoteBySup[sp.SupplierID]; ok {
				qCopy := q.ID
				qID = &qCopy
				qNo = q.BillNo
				qStatus = q.QuoteStatus
				qAmt = decPtr(q.TotalAmountWithTax)
			}
		}
		supViews = append(supViews, RFQSupplierView{
			ID:                 sp.ID,
			RFQID:              sp.RFQID,
			SupplierID:         sp.SupplierID,
			SupplierCode:       code,
			SupplierName:       name,
			InviteStatus:       sp.InviteStatus,
			QuoteID:            qID,
			QuoteBillNo:        qNo,
			QuoteStatus:        qStatus,
			QuoteAmountWithTax: qAmt,
			QuotedAt:           sp.QuotedAt,
			ContactName:        sp.ContactName,
			ContactPhone:       sp.ContactPhone,
			Remark:             sp.Remark,
		})
	}

	pushedOrdersMap := s.loadRFQPushedOrderNos(ctx, []uuid.UUID{head.ID})

	proj := docstate.Project(billtype.PurRFQ, docstate.Facts{
		DocStatus:   head.DocStatus,
		RFQStatus:   head.RFQStatus,
		AwardStatus: head.AwardStatus,
		Closed:      head.Closed,
	})
	resp := &RFQDetailResp{
		RFQView: RFQView{
			ID:                head.ID,
			BillNo:            head.BillNo,
			Title:             head.Title,
			BillDate:          head.BillDate.Format("2006-01-02"),
			DeadlineAt:        head.DeadlineAt,
			BuyerID:           head.BuyerID,
			DeptID:            head.DeptID,
			CurrencyCode:      head.CurrencyCode,
			TaxIncluded:       head.TaxIncluded,
			SourcePRID:        head.SourcePRID,
			SourcePRNo:        sourcePRNo,
			DocStatus:         head.DocStatus,
			RFQStatus:         head.RFQStatus,
			AwardStatus:       head.AwardStatus,
			AwardWfInstanceID: head.AwardWfInstanceID,
			Status:            string(proj.Status),
			StatusLabel:    proj.Label,
			StatusTag:      proj.Tag,
			AwardedAt:      head.AwardedAt,
			AwardReason:    head.AwardReason,
			Closed:         head.Closed,
			ClosedAt:       head.ClosedAt,
			CloseReason:    head.CloseReason,
			ItemCount:      len(itemViews),
			SupplierCount:  len(supViews),
			QuotedCount:    quotedCnt,
			PushedOrderNos: pushedOrdersMap[head.ID],
			Remark:         head.Remark,
			ApprovedAt:     head.ApprovedAt,
			CreatedAt:      head.CreatedAt,
		},
		Names:     auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt: head.UpdatedAt,
		Items:     itemViews,
		Suppliers: supViews,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildRFQChildren(
	ctx context.Context,
	rfqID uuid.UUID,
	itemReqs []RFQItemReq,
	supReqs []RFQSupplierReq,
) ([]model.PurRFQItem, []model.PurRFQSupplier, error) {
	if len(itemReqs) == 0 {
		return nil, nil, httpx.BadRequest("询价明细不能为空")
	}
	itemIDs := make([]uuid.UUID, 0, len(itemReqs))
	for _, r := range itemReqs {
		if r.ItemID == uuid.Nil {
			return nil, nil, httpx.BadRequest("询价行物料不能为空")
		}
		if !r.Qty.IsPositive() {
			return nil, nil, httpx.BadRequest("询价数量必须大于 0")
		}
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, nil, err
		}
		itemMap = m
	}

	items := make([]model.PurRFQItem, 0, len(itemReqs))
	for i, r := range itemReqs {
		unitID := r.UnitID
		if unitID == uuid.Nil {
			if info, ok := itemMap[r.ItemID]; ok {
				unitID = info.BaseUnitID
			}
		}
		if unitID == uuid.Nil {
			return nil, nil, httpx.BadRequest(fmt.Sprintf("第 %d 行缺少计量单位", i+1))
		}
		tp := r.TargetPrice
		if tp.IsNegative() {
			tp = decimal.Zero
		}
		items = append(items, model.PurRFQItem{
			ID:           pgdb.NewID(),
			RFQID:        rfqID,
			LineNo:       i + 1,
			ItemID:       r.ItemID,
			UnitID:       unitID,
			Qty:          r.Qty,
			RequiredDate: r.RequiredDate,
			TargetPrice:  tp,
			SrcType:      strings.TrimSpace(r.SrcType),
			SrcID:        r.SrcID,
			SrcLineID:    r.SrcLineID,
			Remark:       strings.TrimSpace(r.Remark),
		})
	}

	seenSup := make(map[uuid.UUID]struct{}, len(supReqs))
	sups := make([]model.PurRFQSupplier, 0, len(supReqs))
	for _, sr := range supReqs {
		if sr.SupplierID == uuid.Nil {
			continue
		}
		if _, dup := seenSup[sr.SupplierID]; dup {
			continue
		}
		seenSup[sr.SupplierID] = struct{}{}
		if _, err := s.validateSupplierActive(ctx, sr.SupplierID); err != nil {
			return nil, nil, err
		}
		sups = append(sups, model.PurRFQSupplier{
			ID:           pgdb.NewID(),
			RFQID:        rfqID,
			SupplierID:   sr.SupplierID,
			InviteStatus: RFQInviteInvited,
			ContactName:  strings.TrimSpace(sr.ContactName),
			ContactPhone: strings.TrimSpace(sr.ContactPhone),
			Remark:       strings.TrimSpace(sr.Remark),
		})
	}
	return items, sups, nil
}

// validateRFQSourceConsistency 校验采购询价单与上游采购申请的一致性（严格模式：锁定物料与计量单位，禁止混入无源行）。
func (s *Service) validateRFQSourceConsistency(txCtx context.Context, sourcePRID *uuid.UUID, items []model.PurRFQItem) error {
	hasSource := sourcePRID != nil && *sourcePRID != uuid.Nil
	if !hasSource {
		for _, it := range items {
			if (it.SrcID != nil && *it.SrcID != uuid.Nil) || (it.SrcLineID != nil && *it.SrcLineID != uuid.Nil) {
				hasSource = true
				break
			}
		}
	}
	if !hasSource {
		return nil
	}

	prLineIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		if it.SrcLineID == nil || *it.SrcLineID == uuid.Nil || it.SrcID == nil || *it.SrcID == uuid.Nil {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少关联采购申请行，关联采购申请的询价单禁止追加无源明细行", it.LineNo))
		}
		if it.SrcType == billtype.PurRequisition {
			prLineIDs = append(prLineIDs, *it.SrcLineID)
		}
	}
	if len(prLineIDs) == 0 {
		return nil
	}
	var rows []model.PurRequisitionItem
	if err := pgdb.DB(txCtx).Where("id IN ?", prLineIDs).Find(&rows).Error; err != nil {
		return err
	}
	prMap := make(map[uuid.UUID]model.PurRequisitionItem, len(rows))
	for _, r := range rows {
		prMap[r.ID] = r
	}
	for _, it := range items {
		if it.SrcType != billtype.PurRequisition {
			continue
		}
		pr, ok := prMap[*it.SrcLineID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购申请行不存在", it.LineNo))
		}
		if *it.SrcID != pr.RequisitionID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行关联的采购申请单与明细行不匹配", it.LineNo))
		}
		if it.ItemID != pr.ItemID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行物料与上游采购申请第 %d 行不一致，关联源单行禁止更换物料", it.LineNo, pr.LineNo))
		}
		if it.UnitID != pr.UnitID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行计量单位与上游采购申请第 %d 行不一致，关联源单行禁止更换计量单位", it.LineNo, pr.LineNo))
		}
	}
	return nil
}

func (s *Service) CreateRFQ(ctx context.Context, req SaveRFQReq) (*RFQDetailResp, error) {
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.PurRFQ, "RFQ")
		if err != nil {
			return err
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		cur := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
		if cur == "" {
			cur = "CNY"
		}
		taxIncl := true
		if req.TaxIncluded != nil {
			taxIncl = *req.TaxIncluded
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		buyerID := req.BuyerID
		if buyerID == nil {
			buyerID = uid
		}
		deptID := req.DeptID
		if deptID == nil && buyerID != nil {
			deptID = auditmeta.UserDeptID(txCtx, *buyerID)
		}
		head := model.PurRFQ{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:       billNo,
			Title:        strings.TrimSpace(req.Title),
			BillDate:     billDate,
			DeadlineAt:   req.DeadlineAt,
			BuyerID:      buyerID,
			DeptID:       deptID,
			CurrencyCode: cur,
			TaxIncluded:  taxIncl,
			SourcePRID:   req.SourcePRID,
			DocStatus:    docstate.Draft,
			RFQStatus:    RFQStatusDraft,
			Remark:       strings.TrimSpace(req.Remark),
			Version:      1,
		}
		items, sups, err := s.buildRFQChildren(txCtx, head.ID, req.Items, req.Suppliers)
		if err != nil {
			return err
		}
		if err := s.validateRFQSourceConsistency(txCtx, head.SourcePRID, items); err != nil {
			return err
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

		// 若来源于采购申请，写 TraceOnly 追溯关系（不占用 PR 数量）
		if s.bill != nil {
			prLinks := buildRFQPRLinks(head.ID, head.SourcePRID, items)
			if len(prLinks) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurRFQ, head.ID, head.DocStatus, prLinks); err != nil {
					return err
				}
			}
		}

		createdID = head.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, createdID)
}

func (s *Service) UpdateRFQ(ctx context.Context, id uuid.UUID, req SaveRFQReq) (*RFQDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRFQ(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return httpx.NotFound("采购询价单不存在")
		}
		if !docstate.CanEdit(head.DocStatus) || head.Closed {
			return httpx.BadRequest("仅草稿或驳回且未关闭的询价单允许修改")
		}
		items, sups, err := s.buildRFQChildren(txCtx, head.ID, req.Items, req.Suppliers)
		if err != nil {
			return err
		}
		if err := s.validateRFQSourceConsistency(txCtx, head.SourcePRID, items); err != nil {
			return err
		}
		billDate := head.BillDate
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		cur := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
		if cur == "" {
			cur = head.CurrencyCode
		}
		taxIncl := head.TaxIncluded
		if req.TaxIncluded != nil {
			taxIncl = *req.TaxIncluded
		}
		buyerID := req.BuyerID
		if buyerID == nil {
			buyerID = head.BuyerID
		}
		deptID := req.DeptID
		if deptID == nil {
			deptID = head.DeptID
		}
		if deptID == nil && buyerID != nil {
			deptID = auditmeta.UserDeptID(txCtx, *buyerID)
		}
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"title":         strings.TrimSpace(req.Title),
			"bill_date":     billDate,
			"deadline_at":   req.DeadlineAt,
			"buyer_id":      buyerID,
			"dept_id":       deptID,
			"currency_code": cur,
			"tax_included":  taxIncl,
			"remark":        strings.TrimSpace(req.Remark),
			"updated_by":    uid,
			"updated_at":    time.Now(),
			"version":       gorm.Expr("version + 1"),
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
		// 明细重建后同步重建源自采购申请的 TraceOnly 追溯链接，避免旧行 ID 断链
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurRFQ, head.ID); err != nil {
				return err
			}
			prLinks := buildRFQPRLinks(head.ID, head.SourcePRID, items)
			if len(prLinks) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurRFQ, head.ID, head.DocStatus, prLinks); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, id)
}

// buildRFQPRLinks 构造询价单指向源采购申请的 TraceOnly 追溯链接。
// 优先按明细行 src_type/src_id/src_line_id 建立行级追溯；若明细未携带源行但单头存在 source_pr_id，则兜底建立单头级追溯。
func buildRFQPRLinks(headID uuid.UUID, sourcePRID *uuid.UUID, items []model.PurRFQItem) []billapi.LinkInput {
	prLinks := make([]billapi.LinkInput, 0, len(items))
	for _, it := range items {
		if it.SrcType == billtype.PurRequisition && it.SrcID != nil && *it.SrcID != uuid.Nil && it.SrcLineID != nil && *it.SrcLineID != uuid.Nil {
			prLinks = append(prLinks, billapi.LinkInput{
				SrcType:   billtype.PurRequisition,
				SrcID:     *it.SrcID,
				SrcLineID: *it.SrcLineID,
				TgtLineID: it.ID,
				Qty:       it.Qty,
				RuleCode:  "pur_pr_to_rfq",
				TraceOnly: true,
			})
		}
	}
	if len(prLinks) == 0 && sourcePRID != nil && *sourcePRID != uuid.Nil {
		prLinks = append(prLinks, billapi.LinkInput{
			SrcType:   billtype.PurRequisition,
			SrcID:     *sourcePRID,
			SrcLineID: *sourcePRID,
			TgtLineID: headID,
			Qty:       decimal.Zero,
			RuleCode:  "pur_pr_to_rfq",
			TraceOnly: true,
		})
	}
	return prLinks
}

func validateRFQSupplierManageable(head model.PurRFQ) error {
	if head.DocStatus != docstate.Approved {
		return httpx.BadRequest("仅已发布进入询价阶段的询价单允许中途增减供应商，草稿请直接编辑")
	}
	if head.Closed {
		return httpx.BadRequest("已关闭的询价单不允许调整受邀供应商")
	}
	if head.RFQStatus == RFQStatusAwarded {
		return httpx.BadRequest("已完成定标的询价单不允许调整受邀供应商")
	}
	if head.AwardStatus == docstate.Pending {
		return httpx.BadRequest("定标审批中的询价单不允许调整受邀供应商")
	}
	return nil
}

// AddRFQSuppliers 询价发布后中途增补受邀供应商（不影响已冻结的询价物料与已有报价）。
func (s *Service) AddRFQSuppliers(ctx context.Context, id uuid.UUID, supReqs []RFQSupplierReq) (*RFQDetailResp, error) {
	if len(supReqs) == 0 {
		return nil, httpx.BadRequest("请至少选择一家要增补的供应商")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRFQ(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return httpx.NotFound("采购询价单不存在")
		}
		if err := validateRFQSupplierManageable(*head); err != nil {
			return err
		}

		var existIDs []uuid.UUID
		if err := db.Model(&model.PurRFQSupplier{}).Where("rfq_id = ?", head.ID).Pluck("supplier_id", &existIDs).Error; err != nil {
			return err
		}
		existSet := make(map[uuid.UUID]struct{}, len(existIDs))
		for _, sid := range existIDs {
			existSet[sid] = struct{}{}
		}

		toAdd := make([]model.PurRFQSupplier, 0, len(supReqs))
		addedNames := make([]string, 0, len(supReqs))
		seen := make(map[uuid.UUID]struct{}, len(supReqs))
		for _, sr := range supReqs {
			if sr.SupplierID == uuid.Nil {
				continue
			}
			if _, dup := seen[sr.SupplierID]; dup {
				continue
			}
			seen[sr.SupplierID] = struct{}{}
			if _, exists := existSet[sr.SupplierID]; exists {
				continue
			}
			partner, err := s.validateSupplierActive(txCtx, sr.SupplierID)
			if err != nil {
				return err
			}
			toAdd = append(toAdd, model.PurRFQSupplier{
				ID:           pgdb.NewID(),
				RFQID:        head.ID,
				SupplierID:   sr.SupplierID,
				InviteStatus: RFQInviteInvited,
				ContactName:  strings.TrimSpace(sr.ContactName),
				ContactPhone: strings.TrimSpace(sr.ContactPhone),
				Remark:       strings.TrimSpace(sr.Remark),
			})
			if partner != nil && partner.Name != "" {
				addedNames = append(addedNames, partner.Name)
			}
		}
		if len(toAdd) == 0 {
			return httpx.BadRequest("所选供应商均已在受邀名单中")
		}
		if err := db.Create(&toAdd).Error; err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"updated_by": uid,
			"updated_at": now,
			"version":    gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			comment := fmt.Sprintf("增补受邀供应商（%d 家）", len(toAdd))
			if len(addedNames) > 0 {
				comment = "增补受邀供应商：" + strings.Join(addedNames, "、")
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurRFQ,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionEdit,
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
	return s.GetRFQ(ctx, id)
}

// RemoveRFQSupplier 询价发布后移出尚未录入报价的受邀供应商。
func (s *Service) RemoveRFQSupplier(ctx context.Context, id uuid.UUID, supplierID uuid.UUID) (*RFQDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRFQ(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return httpx.NotFound("采购询价单不存在")
		}
		if err := validateRFQSupplierManageable(*head); err != nil {
			return err
		}
		var sup model.PurRFQSupplier
		if err := db.Where("rfq_id = ? AND supplier_id = ?", head.ID, supplierID).First(&sup).Error; err != nil {
			return httpx.NotFound("该供应商不在当前询价单受邀名单中")
		}
		if sup.InviteStatus == RFQInviteQuoted || (sup.QuoteID != nil && *sup.QuoteID != uuid.Nil) {
			return httpx.BadRequest("该供应商已有报价记录，无法移出受邀名单")
		}
		var quoteCnt int64
		if err := db.Model(&model.PurQuote{}).Where("rfq_id = ? AND supplier_id = ?", head.ID, supplierID).Count(&quoteCnt).Error; err != nil {
			return err
		}
		if quoteCnt > 0 {
			return httpx.BadRequest("该供应商已录入报价单，无法移出受邀名单")
		}
		if err := db.Delete(&sup).Error; err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"updated_by": uid,
			"updated_at": now,
			"version":    gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			supName := supplierID.String()
			if m := s.prefetchSuppliers(txCtx, []uuid.UUID{supplierID}); m[supplierID].Name != "" {
				supName = m[supplierID].Name
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurRFQ,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionEdit,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       "移出受邀供应商：" + supName,
			}); err != nil {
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
	head, err := visibleRFQ(ctx, pgdb.DB(ctx), id)
	if err != nil {
		return httpx.NotFound("采购询价单不存在")
	}
	if !docstate.CanDelete(head.DocStatus) {
		return httpx.BadRequest("仅草稿或驳回状态的询价单允许删除")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurRFQ, id); err != nil {
				return err
			}
		}
		db := pgdb.DB(txCtx)
		if err := db.Where("rfq_id = ?", id).Delete(&model.PurRFQItem{}).Error; err != nil {
			return err
		}
		if err := db.Where("rfq_id = ?", id).Delete(&model.PurRFQSupplier{}).Error; err != nil {
			return err
		}
		return db.Delete(head).Error
	})
}

func (s *Service) SubmitRFQ(ctx context.Context, id uuid.UUID, comment string) (*RFQDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪", nil)
	}
	if _, err := visibleRFQ(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, httpx.NotFound("采购询价单不存在")
	}
	// 采购询价单发布无需审批流，直接审核生效进入「询价中」。
	if _, err := s.bill.Audit(ctx, billapi.ActionReq{BillType: billtype.PurRFQ, BillID: id, Comment: comment}); err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, id)
}

// onRFQApprove 询价单审核通过后自动进入「询价中（inquiring）」状态，等待供应商报价。
func (s *Service) onRFQApprove(txCtx context.Context, id uuid.UUID) error {
	return pgdb.DB(txCtx).Model(&model.PurRFQ{}).Where("id = ? AND rfq_status = ?", id, RFQStatusDraft).
		Updates(map[string]any{"rfq_status": RFQStatusInquiring, "updated_at": time.Now()}).Error
}

// CloseRFQ 关闭采购询价单：未定标表示终止寻源，已定标表示寻源完结归档。
// 关闭只置 closed 标志，不覆盖 rfq_status（定标结果保留），也不影响已生成的下游订单/价目。
func (s *Service) CloseRFQ(ctx context.Context, id uuid.UUID, reason string) (*RFQDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRFQ(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return httpx.NotFound("采购询价单不存在")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核发布的询价单允许关闭，草稿请直接删除")
		}
		if head.Closed {
			return httpx.BadRequest("询价单已关闭")
		}
		if head.AwardStatus == docstate.Pending {
			return httpx.BadRequest("询价单定标审批中，请等待审批完成或撤回后再关闭")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(head).Updates(map[string]any{
			"closed":       true,
			"closed_by":    uid,
			"closed_at":    now,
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
				if head.RFQStatus == RFQStatusAwarded {
					comment = "询价定标完结"
				} else {
					comment = "终止询价"
				}
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurRFQ,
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
	return s.GetRFQ(ctx, id)
}

// hasRFQPriceListDownstream 判断询价单是否已沉淀价目表或价目变更单。
func (s *Service) hasRFQPriceListDownstream(ctx context.Context, rfqID uuid.UUID) (bool, error) {
	if s.bill == nil {
		return false, nil
	}
	var quoteIDs []uuid.UUID
	if err := pgdb.DB(ctx).Model(&model.PurQuote{}).Where("rfq_id = ?", rfqID).Pluck("id", &quoteIDs).Error; err != nil {
		return false, err
	}
	if len(quoteIDs) == 0 {
		return false, nil
	}
	links, err := s.bill.ListDownstreamLineLinks(ctx, billtype.PurQuote, quoteIDs, billtype.PurPriceList, billtype.PurPriceChange)
	if err != nil {
		return false, err
	}
	for _, ls := range links {
		if len(ls) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// ReopenRFQ 重新打开已关闭的询价单；仅未产生下游订单/价目时允许恢复，保留原定标状态。
func (s *Service) ReopenRFQ(ctx context.Context, id uuid.UUID) (*RFQDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRFQ(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return httpx.NotFound("采购询价单不存在")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核发布的询价单允许重新打开")
		}
		if !head.Closed {
			return httpx.BadRequest("询价单未关闭，无需重新打开")
		}
		if nos := s.loadRFQPushedOrderNos(txCtx, []uuid.UUID{head.ID})[head.ID]; len(nos) > 0 {
			return httpx.BadRequest(fmt.Sprintf("该询价单已下推采购订单（%s），不可重新打开", strings.Join(nos, "、")))
		}
		hasPriceList, err := s.hasRFQPriceListDownstream(txCtx, head.ID)
		if err != nil {
			return err
		}
		if hasPriceList {
			return httpx.BadRequest("该询价单已沉淀采购价目表/价目变更单，不可重新打开")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		upd := map[string]any{
			"closed":       false,
			"closed_by":    nil,
			"closed_at":    nil,
			"close_reason": "",
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}
		// 兼容历史数据：旧逻辑关闭时会把 rfq_status 覆盖为 closed，重新打开时按中标结果恢复
		if head.RFQStatus == RFQStatusClosed {
			var wonCount int64
			_ = db.Model(&model.PurQuote{}).Where("rfq_id = ? AND quote_status = ?", head.ID, QuoteStatusAwarded).Count(&wonCount).Error
			if wonCount == 0 {
				_ = db.Model(&model.PurRFQItem{}).Where("rfq_id = ? AND awarded_quote_item_id IS NOT NULL", head.ID).Count(&wonCount).Error
			}
			if wonCount > 0 {
				upd["rfq_status"] = RFQStatusAwarded
			} else {
				upd["rfq_status"] = RFQStatusInquiring
			}
		}
		if err := db.Model(head).Updates(upd).Error; err != nil {
			return err
		}
		if s.bill != nil {
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurRFQ,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionReopen,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       "重新打开询价单",
			}); err != nil {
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

// PushRequisitionToRFQ 从已审核采购申请单下推生成采购询价单（TraceOnly，不占用 PR 数量）。
func (s *Service) PushRequisitionToRFQ(ctx context.Context, prID uuid.UUID, supplierIDs []uuid.UUID, title string) (*RFQDetailResp, error) {
	db := pgdb.DB(ctx)
	pr, err := visibleRequisition(ctx, db, prID)
	if err != nil {
		return nil, httpx.NotFound("采购申请单不存在")
	}
	if pr.DocStatus != docstate.Approved || pr.Closed {
		return nil, httpx.BadRequest("仅已审核且未关闭的采购申请允许下推询价单")
	}
	// 若该采购申请下已有未关闭的关联询价单（草稿/询价中/评标中/已定标），拦截重复下推
	var existRFQs []string
	_ = db.Model(&model.PurRFQ{}).Where("source_pr_id = ? AND closed = false", prID).Pluck("bill_no", &existRFQs).Error
	if len(existRFQs) > 0 {
		return nil, httpx.BadRequest(fmt.Sprintf("该采购申请已有关联的未关闭询价单（%s），如需重新询价请先关闭原询价单", strings.Join(existRFQs, "、")))
	}
	var prItems []model.PurRequisitionItem
	if err := db.Where("requisition_id = ? AND closed = false", prID).Order("line_no ASC").Find(&prItems).Error; err != nil {
		return nil, err
	}
	if len(prItems) == 0 {
		return nil, httpx.BadRequest("采购申请单无有效明细行可下推询价")
	}

	rfqItems := make([]RFQItemReq, 0, len(prItems))
	for _, it := range prItems {
		remain := it.Qty.Sub(it.LinkedQty)
		if !remain.IsPositive() {
			continue
		}
		srcID := pr.ID
		srcLineID := it.ID
		rfqItems = append(rfqItems, RFQItemReq{
			ItemID:       it.ItemID,
			UnitID:       it.UnitID,
			Qty:          remain,
			RequiredDate: it.RequiredDate,
			TargetPrice:  it.EstPriceWithTax,
			SrcType:      billtype.PurRequisition,
			SrcID:        &srcID,
			SrcLineID:    &srcLineID,
			Remark:       it.Remark,
		})
	}
	if len(rfqItems) == 0 {
		return nil, httpx.BadRequest("采购申请单已全部转单，无剩余数量可下推询价")
	}
	sups := make([]RFQSupplierReq, 0, len(supplierIDs))
	for _, sid := range supplierIDs {
		if sid != uuid.Nil {
			sups = append(sups, RFQSupplierReq{SupplierID: sid})
		}
	}
	if strings.TrimSpace(title) == "" {
		title = "采购申请 " + pr.BillNo + " 询价"
	}
	return s.CreateRFQ(ctx, SaveRFQReq{
		Title:        title,
		DeptID:       pr.DeptID,
		SourcePRID:   &pr.ID,
		CurrencyCode: "CNY",
		Remark:       "由采购申请 " + pr.BillNo + " 下推生成",
		Items:        rfqItems,
		Suppliers:    sups,
	})
}

// GetRFQCompareMatrix 获取询价单横向比价矩阵（聚合所有已确认/中标报价单）。
func (s *Service) GetRFQCompareMatrix(ctx context.Context, rfqID uuid.UUID) (*RFQCompareMatrixResp, error) {
	db := pgdb.DB(ctx)
	head, err := visibleRFQ(ctx, db, rfqID)
	if err != nil {
		return nil, httpx.NotFound("采购询价单不存在")
	}
	var rfqItems []model.PurRFQItem
	if err := db.Where("rfq_id = ?", rfqID).Order("line_no ASC").Find(&rfqItems).Error; err != nil {
		return nil, err
	}
	var quotes []model.PurQuote
	if err := db.Where("rfq_id = ? AND quote_status IN ?", rfqID, []string{QuoteStatusConfirmed, QuoteStatusAwarded}).
		Order("quote_date DESC, created_at DESC").Find(&quotes).Error; err != nil {
		return nil, err
	}

	quoteMap := make(map[uuid.UUID]model.PurQuote, len(quotes))
	quoteIDs := make([]uuid.UUID, 0, len(quotes))
	supIDs := make([]uuid.UUID, 0, len(quotes))
	for _, q := range quotes {
		quoteMap[q.ID] = q
		quoteIDs = append(quoteIDs, q.ID)
		supIDs = append(supIDs, q.SupplierID)
	}

	var quoteItems []model.PurQuoteItem
	if len(quoteIDs) > 0 {
		if err := db.Where("quote_id IN ?", quoteIDs).Order("line_no ASC").Find(&quoteItems).Error; err != nil {
			return nil, err
		}
	}

	itemIDs := make([]uuid.UUID, 0, len(rfqItems))
	for _, it := range rfqItems {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	supMap := s.prefetchSuppliers(ctx, supIDs)

	// 按 rfq_item_id（或回退 item_id）归组报价行
	byRFQItem := make(map[uuid.UUID][]model.PurQuoteItem)
	byItem := make(map[uuid.UUID][]model.PurQuoteItem)
	for _, qi := range quoteItems {
		if qi.RFQItemID != nil && *qi.RFQItemID != uuid.Nil {
			byRFQItem[*qi.RFQItemID] = append(byRFQItem[*qi.RFQItemID], qi)
		} else {
			byItem[qi.ItemID] = append(byItem[qi.ItemID], qi)
		}
	}

	today := time.Now().Truncate(24 * time.Hour)
	rows := make([]CompareMatrixRow, 0, len(rfqItems))
	for _, ri := range rfqItems {
		info := itemMap[ri.ItemID]
		matched := append([]model.PurQuoteItem{}, byRFQItem[ri.ID]...)
		if len(matched) == 0 {
			matched = append(matched, byItem[ri.ItemID]...)
		}

		// 查找当前通用/有效价目表参考价：优先通用价目表，无通用价目表时回退有效供应商价目表最低含税价
		var refListPrice *decimal.Decimal
		if bp, err := s.LookupBestPrice(ctx, uuid.Nil, ri.ItemID, ri.Qty, today); err == nil && bp != nil && bp.PriceWithTax.IsPositive() {
			refListPrice = decPtr(bp.PriceWithTax)
		} else {
			var supHit struct {
				PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
			}
			if err := db.Table("pur_price_list_item AS i").
				Select("i.price_with_tax").
				Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
				Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.closed = false AND i.closed = false AND h.price_type = ? AND i.item_id = ? AND i.min_qty <= ? AND h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?)",
					docstate.Approved, PriceTypePurchase, ri.ItemID, ri.Qty, today, today).
				Order("i.price_with_tax ASC, h.is_default DESC, h.effective_from DESC").
				Limit(1).
				Take(&supHit).Error; err == nil && supHit.PriceWithTax.IsPositive() {
				refListPrice = decPtr(supHit.PriceWithTax)
			}
		}

		// 找出同一报价单对当前询价行的「最优命中阶梯」（满足 min_qty <= ri.Qty 中 min_qty 最大者）
		matchedTierByQuote := make(map[uuid.UUID]uuid.UUID)
		matchedMinQtyByQuote := make(map[uuid.UUID]decimal.Decimal)
		for _, qi := range matched {
			if qi.MinQty.LessThanOrEqual(ri.Qty) {
				if prev, ok := matchedMinQtyByQuote[qi.QuoteID]; !ok || qi.MinQty.GreaterThan(prev) {
					matchedMinQtyByQuote[qi.QuoteID] = qi.MinQty
					matchedTierByQuote[qi.QuoteID] = qi.ID
				}
			}
		}

		// 最低价基准：优先在满足起订量（min_qty <= ri.Qty）的报价行中取最低价；全都不满足时再回退全部报价行
		var lowest *decimal.Decimal
		for _, qi := range matched {
			if qi.PriceWithTax.IsPositive() && qi.MinQty.LessThanOrEqual(ri.Qty) {
				if lowest == nil || qi.PriceWithTax.LessThan(*lowest) {
					v := qi.PriceWithTax
					lowest = &v
				}
			}
		}
		if lowest == nil {
			for _, qi := range matched {
				if qi.PriceWithTax.IsPositive() {
					if lowest == nil || qi.PriceWithTax.LessThan(*lowest) {
						v := qi.PriceWithTax
						lowest = &v
					}
				}
			}
		}

		cells := make([]CompareMatrixQuoteCell, 0, len(matched))
		for _, qi := range matched {
			q := quoteMap[qi.QuoteID]
			code, name := "", ""
			if p, ok := supMap[q.SupplierID]; ok {
				code, name = p.Code, p.Name
			}
			meetsMoq := qi.MinQty.LessThanOrEqual(ri.Qty)
			isMatchedTier := matchedTierByQuote[qi.QuoteID] == qi.ID
			isLowest := lowest != nil && qi.PriceWithTax.Equal(*lowest) && (meetsMoq || len(matchedTierByQuote) == 0)
			var diffLowest *decimal.Decimal
			diffLowestPct := ""
			if lowest != nil && lowest.IsPositive() {
				d := qi.PriceWithTax.Sub(*lowest)
				diffLowest = &d
				pct := d.Div(*lowest).Mul(decimal.NewFromInt(100))
				diffLowestPct = pct.StringFixed(2)
			}
			diffRefPct := ""
			if refListPrice != nil && refListPrice.IsPositive() {
				pct := qi.PriceWithTax.Sub(*refListPrice).Div(*refListPrice).Mul(decimal.NewFromInt(100))
				diffRefPct = pct.StringFixed(2)
			}
			cells = append(cells, CompareMatrixQuoteCell{
				QuoteID:           q.ID,
				QuoteBillNo:       q.BillNo,
				QuoteItemID:       qi.ID,
				SupplierID:        q.SupplierID,
				SupplierCode:      code,
				SupplierName:      name,
				CurrencyCode:      q.CurrencyCode,
				MinQty:            qi.MinQty,
				Price:             decPtr(qi.Price),
				TaxRate:           qi.TaxRate,
				PriceWithTax:      decPtr(qi.PriceWithTax),
				AmountWithTax:     decPtr(qi.AmountWithTax),
				LeadTimeDays:      qi.LeadTimeDays,
				MeetsMOQ:          meetsMoq,
				IsMatchedTier:     isMatchedTier,
				IsLowest:          isLowest,
				IsWinner:          qi.IsWinner,
				WinQty:            qi.WinQty,
				DiffFromLowest:    diffLowest,
				DiffFromLowestPct: diffLowestPct,
				DiffFromRefPct:    diffRefPct,
				Remark:            qi.Remark,
			})
		}
		sort.Slice(cells, func(i, j int) bool {
			if cells[i].MeetsMOQ != cells[j].MeetsMOQ {
				return cells[i].MeetsMOQ
			}
			if cells[i].PriceWithTax == nil || cells[j].PriceWithTax == nil {
				return false
			}
			if !cells[i].PriceWithTax.Equal(*cells[j].PriceWithTax) {
				return cells[i].PriceWithTax.LessThan(*cells[j].PriceWithTax)
			}
			return cells[i].MinQty.LessThan(cells[j].MinQty)
		})

		var targetPtr *decimal.Decimal
		if ri.TargetPrice.IsPositive() {
			targetPtr = decPtr(ri.TargetPrice)
		}
		rows = append(rows, CompareMatrixRow{
			RFQItemID:          ri.ID,
			LineNo:             ri.LineNo,
			ItemID:             ri.ItemID,
			ItemCode:           info.ItemCode,
			ItemName:           info.ItemName,
			Spec:               info.Spec,
			UnitName:           info.BaseUnitName,
			Qty:                ri.Qty,
			TargetPrice:        targetPtr,
			CurrentListPrice:   refListPrice,
			LowestPriceWithTax: lowest,
			AwardedQuoteItemID: ri.AwardedQuoteItemID,
			AwardedSupplierID:  ri.AwardedSupplierID,
			Quotes:             cells,
		})
	}

	var supStat struct {
		Total  int `gorm:"column:total"`
		Quoted int `gorm:"column:quoted"`
	}
	_ = db.Model(&model.PurRFQSupplier{}).
		Select("COUNT(*) AS total, COUNT(*) FILTER (WHERE invite_status = 'quoted') AS quoted").
		Where("rfq_id = ?", rfqID).Scan(&supStat).Error
	pushedOrdersMap := s.loadRFQPushedOrderNos(ctx, []uuid.UUID{head.ID})

	resp := &RFQCompareMatrixResp{
		RFQID:             head.ID,
		BillNo:            head.BillNo,
		Title:             head.Title,
		RFQStatus:         head.RFQStatus,
		AwardStatus:       head.AwardStatus,
		AwardWfInstanceID: head.AwardWfInstanceID,
		TaxIncluded:       head.TaxIncluded,
		Closed:         head.Closed,
		AwardedAt:      head.AwardedAt,
		AwardReason:    head.AwardReason,
		SupplierCount:  supStat.Total,
		QuotedCount:    supStat.Quoted,
		PushedOrderNos: pushedOrdersMap[head.ID],
		Rows:           rows,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// AwardRFQ 比价定标：选定各询价行的中标报价行（支持拆单中标，非最低价须填定标理由）。
func (s *Service) AwardRFQ(ctx context.Context, rfqID uuid.UUID, req AwardRFQReq) (*RFQDetailResp, error) {
	if len(req.Lines) == 0 {
		return nil, httpx.BadRequest("请至少选择一个中标报价行")
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		head, err := visibleRFQ(txCtx, db.Clauses(clause.Locking{Strength: "UPDATE"}), rfqID)
		if err != nil {
			return httpx.NotFound("采购询价单不存在")
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核发布的询价单允许比价定标")
		}
		if head.Closed {
			return httpx.BadRequest("已关闭的询价单不允许定标")
		}
		if head.RFQStatus == RFQStatusAwarded {
			return httpx.BadRequest("该询价单已完成定标，不允许重复修改中标结果")
		}
		if head.AwardStatus == docstate.Pending {
			return httpx.BadRequest("该询价单定标审批中，请等待审批完成或撤回后再修改")
		}

		var rfqItems []model.PurRFQItem
		if err := db.Where("rfq_id = ?", rfqID).Find(&rfqItems).Error; err != nil {
			return err
		}
		rfqItemMap := make(map[uuid.UUID]model.PurRFQItem, len(rfqItems))
		for _, ri := range rfqItems {
			rfqItemMap[ri.ID] = ri
		}

		var quotes []model.PurQuote
		if err := db.Where("rfq_id = ? AND quote_status IN ?", rfqID, []string{QuoteStatusConfirmed, QuoteStatusAwarded}).Find(&quotes).Error; err != nil {
			return err
		}
		quoteMap := make(map[uuid.UUID]model.PurQuote, len(quotes))
		quoteIDs := make([]uuid.UUID, 0, len(quotes))
		for _, q := range quotes {
			quoteMap[q.ID] = q
			quoteIDs = append(quoteIDs, q.ID)
		}
		if len(quoteIDs) == 0 {
			return httpx.BadRequest("当前询价单尚无已确认的供应商报价，无法定标")
		}
		var quoteItems []model.PurQuoteItem
		if err := db.Where("quote_id IN ?", quoteIDs).Find(&quoteItems).Error; err != nil {
			return err
		}
		qiMap := make(map[uuid.UUID]model.PurQuoteItem, len(quoteItems))
		lowestByItem := make(map[uuid.UUID]decimal.Decimal)
		for _, qi := range quoteItems {
			qiMap[qi.ID] = qi
			if qi.PriceWithTax.IsPositive() {
				if cur, ok := lowestByItem[qi.ItemID]; !ok || qi.PriceWithTax.LessThan(cur) {
					lowestByItem[qi.ItemID] = qi.PriceWithTax
				}
			}
		}

		// 重置该询价单旧中标标记（含询价行旧预选字段，避免驳回重选时残留）
		if err := db.Model(&model.PurQuoteItem{}).Where("quote_id IN ?", quoteIDs).
			Updates(map[string]any{"is_winner": false, "win_qty": decimal.Zero}).Error; err != nil {
			return err
		}
		if err := db.Model(&model.PurRFQItem{}).Where("rfq_id = ?", rfqID).
			Updates(map[string]any{
				"awarded_quote_item_id": nil,
				"awarded_supplier_id":   nil,
				"awarded_price":         nil,
			}).Error; err != nil {
			return err
		}

		hasNonLowest := false
		for _, ln := range req.Lines {
			ri, ok := rfqItemMap[ln.RFQItemID]
			if !ok {
				return httpx.BadRequest("询价明细行不存在")
			}
			qi, ok := qiMap[ln.QuoteItemID]
			if !ok {
				return httpx.BadRequest("所选报价明细行不存在或不属于当前询价单")
			}
			q := quoteMap[qi.QuoteID]
			winQty := ln.WinQty
			if !winQty.IsPositive() {
				winQty = ri.Qty
			}
			if qi.MinQty.IsPositive() && winQty.LessThan(qi.MinQty) {
				return httpx.BadRequest(fmt.Sprintf("所选报价阶梯起订量为 %s，中标数量 %s 不能低于起订量", qi.MinQty.String(), winQty.String()))
			}
			if low, ok := lowestByItem[qi.ItemID]; ok && qi.PriceWithTax.GreaterThan(low) {
				hasNonLowest = true
			}
			if err := db.Model(&model.PurQuoteItem{}).Where("id = ?", qi.ID).
				Updates(map[string]any{"is_winner": true, "win_qty": winQty}).Error; err != nil {
				return err
			}
			if err := db.Model(&model.PurRFQItem{}).Where("id = ?", ri.ID).Updates(map[string]any{
				"awarded_quote_item_id": qi.ID,
				"awarded_supplier_id":   q.SupplierID,
				"awarded_price":         qi.PriceWithTax,
			}).Error; err != nil {
				return err
			}
		}

		reason := strings.TrimSpace(req.AwardReason)
		if hasNonLowest && reason == "" {
			return httpx.BadRequest("存在非最低价中标行，请填写定标理由")
		}

		now := time.Now()
		uid := currentUserID(txCtx)
		nextAwardStatus := head.AwardStatus
		if nextAwardStatus != docstate.Rejected {
			nextAwardStatus = docstate.Draft
		}
		if err := db.Model(head).Updates(map[string]any{
			"award_reason": reason,
			"award_status": nextAwardStatus,
			"updated_by":   uid,
			"updated_at":   now,
			"version":      gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 定标发布统一经 bill 单据中台提交审批流（pur_rfq_award）：
		// - 若租户启用了定标审批流，则进入 award_status=pending，审批通过后由 onRFQAwardApprove 正式锁定并生效；
		// - 若租户未启用定标审批流，bill.Submit 同事务直审并自动执行 onRFQAwardApprove。
		if s.bill != nil {
			if _, err := s.bill.Submit(txCtx, billapi.ActionReq{
				BillType: billtype.PurRFQAward,
				BillID:   rfqID,
				Comment:  reason,
			}); err != nil {
				return err
			}
			return nil
		}
		if err := db.Model(head).Update("award_status", docstate.Approved).Error; err != nil {
			return err
		}
		return s.onRFQAwardApprove(txCtx, rfqID)
	})
	if err != nil {
		return nil, err
	}
	return s.GetRFQ(ctx, rfqID)
}

// onRFQAwardApprove 定标审批通过后的同事务回调：正式将中标报价单置为 awarded、将询价单置为已定标（awarded）。
func (s *Service) onRFQAwardApprove(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var quotes []model.PurQuote
	if err := db.Where("rfq_id = ? AND quote_status IN ?", id, []string{QuoteStatusConfirmed, QuoteStatusAwarded}).Find(&quotes).Error; err != nil {
		return err
	}
	quoteIDs := make([]uuid.UUID, 0, len(quotes))
	for _, q := range quotes {
		quoteIDs = append(quoteIDs, q.ID)
	}
	wonQuoteIDs := make(map[uuid.UUID]struct{})
	if len(quoteIDs) > 0 {
		var wonIDs []uuid.UUID
		if err := db.Model(&model.PurQuoteItem{}).
			Where("quote_id IN ? AND is_winner = true", quoteIDs).
			Distinct("quote_id").
			Pluck("quote_id", &wonIDs).Error; err != nil {
			return err
		}
		for _, qid := range wonIDs {
			wonQuoteIDs[qid] = struct{}{}
		}
	}
	for _, q := range quotes {
		st := QuoteStatusConfirmed
		if _, won := wonQuoteIDs[q.ID]; won {
			st = QuoteStatusAwarded
		}
		if err := db.Model(&model.PurQuote{}).Where("id = ?", q.ID).Update("quote_status", st).Error; err != nil {
			return err
		}
	}
	now := time.Now()
	return db.Model(&model.PurRFQ{}).Where("id = ?", id).Updates(map[string]any{
		"rfq_status": RFQStatusAwarded,
		"awarded_at": now,
		"updated_at": now,
	}).Error
}

// PushRFQToPriceList 将定标中标结果沉淀为供应商采购价目表（或已有生效价目表的价目变更单）。
func (s *Service) PushRFQToPriceList(ctx context.Context, rfqID uuid.UUID, req PushRFQToPriceListReq) (*PushRFQResult, error) {
	db := pgdb.DB(ctx)
	head, err := visibleRFQ(ctx, db, rfqID)
	if err != nil {
		return nil, httpx.NotFound("采购询价单不存在")
	}
	if head.RFQStatus != RFQStatusAwarded {
		return nil, httpx.BadRequest("仅已定标的询价单允许沉淀采购价目表")
	}
	var quotes []model.PurQuote
	if err := db.Where("rfq_id = ? AND quote_status = ?", rfqID, QuoteStatusAwarded).Find(&quotes).Error; err != nil {
		return nil, err
	}
	if len(quotes) == 0 {
		return nil, httpx.BadRequest("未找到中标的供应商报价单")
	}
	quoteIDs := make([]uuid.UUID, 0, len(quotes))
	quoteMap := make(map[uuid.UUID]model.PurQuote, len(quotes))
	for _, q := range quotes {
		quoteIDs = append(quoteIDs, q.ID)
		quoteMap[q.ID] = q
	}
	var winItems []model.PurQuoteItem
	if err := db.Where("quote_id IN ? AND is_winner = true", quoteIDs).Order("line_no ASC").Find(&winItems).Error; err != nil {
		return nil, err
	}
	if len(winItems) == 0 {
		return nil, httpx.BadRequest("未找到中标报价明细行")
	}

	// 同一中标供应商对同一物料在报价单中报了多档阶梯价时，将全部阶梯档位一并沉淀到价目表/变更单
	wonItemKeys := make(map[string]struct{}, len(winItems))
	for _, wi := range winItems {
		wonItemKeys[fmt.Sprintf("%s|%s|%s", wi.QuoteID.String(), wi.ItemID.String(), wi.UnitID.String())] = struct{}{}
	}
	var allWonQuoteItems []model.PurQuoteItem
	if err := db.Where("quote_id IN ?", quoteIDs).Order("item_id ASC, min_qty ASC, line_no ASC").Find(&allWonQuoteItems).Error; err != nil {
		return nil, err
	}

	bySup := make(map[uuid.UUID][]model.PurQuoteItem)
	supQuote := make(map[uuid.UUID]model.PurQuote)
	seenTier := make(map[string]struct{})
	for _, qi := range allWonQuoteItems {
		wk := fmt.Sprintf("%s|%s|%s", qi.QuoteID.String(), qi.ItemID.String(), qi.UnitID.String())
		if _, won := wonItemKeys[wk]; !won {
			continue
		}
		q := quoteMap[qi.QuoteID]
		tk := fmt.Sprintf("%s|%s|%s|%s", q.SupplierID.String(), qi.ItemID.String(), qi.UnitID.String(), qi.MinQty.String())
		if _, dup := seenTier[tk]; dup {
			continue
		}
		seenTier[tk] = struct{}{}
		bySup[q.SupplierID] = append(bySup[q.SupplierID], qi)
		supQuote[q.SupplierID] = q
	}
	supMap := s.prefetchSuppliers(ctx, func() []uuid.UUID {
		out := make([]uuid.UUID, 0, len(bySup))
		for sid := range bySup {
			out = append(out, sid)
		}
		return out
	}())

	effFrom := time.Now().Truncate(24 * time.Hour)
	if req.EffectiveFrom != nil && !req.EffectiveFrom.IsZero() {
		effFrom = req.EffectiveFrom.Truncate(24 * time.Hour)
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "new"
	}

	result := &PushRFQResult{TargetType: billtype.PurPriceList}
	for sid, items := range bySup {
		q := supQuote[sid]
		supName := ""
		if p, ok := supMap[sid]; ok {
			supName = p.Name
		}

		// 若模式为 change 且该供应商已有有效已审核价目表，则生成价目变更单草稿
		if mode == "change" {
			var existPL model.PurPriceList
			err := db.Where("scope = ? AND supplier_id = ? AND currency_code = ? AND doc_status = ? AND closed = false",
				PriceScopeSupplier, sid, q.CurrencyCode, docstate.Approved).
				Order("is_default DESC, effective_from DESC").First(&existPL).Error
			if err == nil {
				var existItems []model.PurPriceListItem
				_ = db.Where("price_list_id = ? AND closed = false", existPL.ID).Find(&existItems).Error
				existByTier := make(map[string]model.PurPriceListItem, len(existItems))
				for _, ei := range existItems {
					existByTier[fmt.Sprintf("%s|%s|%s", ei.ItemID.String(), ei.UnitID.String(), ei.MinQty.String())] = ei
				}
				chgItems := make([]PriceChangeItemReq, 0, len(items))
				for _, wi := range items {
					tk := fmt.Sprintf("%s|%s|%s", wi.ItemID.String(), wi.UnitID.String(), wi.MinQty.String())
					if orig, ok := existByTier[tk]; ok {
						origID := orig.ID
						chgItems = append(chgItems, PriceChangeItemReq{
							ChangeType:      "modify",
							PriceListItemID: &origID,
							ItemID:          wi.ItemID,
							UnitID:          wi.UnitID,
							MinQty:          wi.MinQty,
							NewPrice:        wi.Price,
							NewPriceWithTax: wi.PriceWithTax,
							NewTaxRate:      wi.TaxRate,
							NewLeadTimeDays: wi.LeadTimeDays,
							Remark:          "询价定标沉淀 (" + head.BillNo + ")",
						})
					} else {
						chgItems = append(chgItems, PriceChangeItemReq{
							ChangeType:      "add",
							ItemID:          wi.ItemID,
							UnitID:          wi.UnitID,
							MinQty:          wi.MinQty,
							NewPrice:        wi.Price,
							NewPriceWithTax: wi.PriceWithTax,
							NewTaxRate:      wi.TaxRate,
							NewLeadTimeDays: wi.LeadTimeDays,
							Remark:          "询价定标新增 (" + head.BillNo + ")",
						})
					}
				}
				chg, cErr := s.CreatePriceChange(ctx, SavePriceChangeReq{
					PriceListID:  existPL.ID,
					ChangeReason: fmt.Sprintf("询价单 %s 定标调价", head.BillNo),
					Remark:       strings.TrimSpace(req.Remark),
					Items:        chgItems,
				})
				if cErr != nil {
					return nil, cErr
				}
				if s.bill != nil {
					if err := s.bill.Link(ctx, billtype.PurPriceChange, chg.ID, docstate.Draft, []billapi.LinkInput{
						{
							SrcType:   billtype.PurQuote,
							SrcID:     q.ID,
							SrcLineID: q.ID,
							TgtLineID: chg.ID,
							Qty:       decimal.Zero,
							RuleCode:  "pur_quote_to_price_change",
							TraceOnly: true,
						},
					}); err != nil {
						return nil, err
					}
				}
				result.TargetType = billtype.PurPriceChange
				result.CreatedIDs = append(result.CreatedIDs, chg.ID)
				result.CreatedBillNos = append(result.CreatedBillNos, chg.BillNo)
				continue
			}
		}

		plItems := make([]PriceListItemReq, 0, len(items))
		for _, wi := range items {
			plItems = append(plItems, PriceListItemReq{
				ItemID:       wi.ItemID,
				UnitID:       wi.UnitID,
				MinQty:       wi.MinQty,
				Price:        wi.Price,
				TaxRate:      wi.TaxRate,
				PriceWithTax: wi.PriceWithTax,
				LeadTimeDays: wi.LeadTimeDays,
				Remark:       wi.Remark,
			})
		}
		supIDCopy := sid
		taxIncl := q.TaxIncluded
		plName := strings.TrimSpace(head.Title)
		if plName == "" {
			plName = fmt.Sprintf("%s_%s_中标价目表", supName, head.BillNo)
		} else if supName != "" {
			plName = fmt.Sprintf("%s-%s", supName, plName)
		}
		pl, pErr := s.CreatePriceList(ctx, SavePriceListReq{
			Name:          plName,
			Scope:         PriceScopeSupplier,
			SupplierID:    &supIDCopy,
			PriceType:     PriceTypePurchase,
			CurrencyCode:  q.CurrencyCode,
			TaxIncluded:   &taxIncl,
			EffectiveFrom: effFrom,
			EffectiveTo:   req.EffectiveTo,
			Remark:        fmt.Sprintf("由询价单 %s 定标沉淀 %s", head.BillNo, strings.TrimSpace(req.Remark)),
			Items:         plItems,
		})
		if pErr != nil {
			return nil, pErr
		}
		if s.bill != nil {
			if err := s.bill.Link(ctx, billtype.PurPriceList, pl.ID, docstate.Draft, []billapi.LinkInput{
				{
					SrcType:   billtype.PurQuote,
					SrcID:     q.ID,
					SrcLineID: q.ID,
					TgtLineID: pl.ID,
					Qty:       decimal.Zero,
					RuleCode:  "pur_quote_to_price_list",
					TraceOnly: true,
				},
			}); err != nil {
				return nil, err
			}
		}
		result.CreatedIDs = append(result.CreatedIDs, pl.ID)
		result.CreatedBillNos = append(result.CreatedBillNos, pl.BillNo)
	}
	return result, nil
}

type sourcePRState struct {
	ID        uuid.UUID `gorm:"column:id"`
	BillNo    string    `gorm:"column:bill_no"`
	DocStatus string    `gorm:"column:doc_status"`
	Closed    bool      `gorm:"column:closed"`
}

// validateSourcePRsForOrderPush 校验询价单关联的源采购申请均处于未关闭且未作废状态。
func validateSourcePRsForOrderPush(expectedIDs []uuid.UUID, prs []sourcePRState) error {
	if len(expectedIDs) == 0 {
		return nil
	}
	byID := make(map[uuid.UUID]sourcePRState, len(prs))
	for _, pr := range prs {
		byID[pr.ID] = pr
	}
	var closedNos, voidedNos []string
	missing := false
	for _, id := range expectedIDs {
		pr, ok := byID[id]
		if !ok {
			missing = true
			continue
		}
		no := strings.TrimSpace(pr.BillNo)
		if no == "" {
			no = pr.ID.String()
		}
		if pr.Closed {
			closedNos = append(closedNos, no)
		} else if pr.DocStatus == docstate.Voided {
			voidedNos = append(voidedNos, no)
		}
	}
	if len(closedNos) > 0 {
		sort.Strings(closedNos)
		return httpx.BadRequest(fmt.Sprintf("源采购申请单（%s）已关闭，无法下推采购订单", strings.Join(closedNos, "、")))
	}
	if len(voidedNos) > 0 {
		sort.Strings(voidedNos)
		return httpx.BadRequest(fmt.Sprintf("源采购申请单（%s）已作废，无法下推采购订单", strings.Join(voidedNos, "、")))
	}
	if missing {
		return httpx.BadRequest("源采购申请单不存在或已删除，无法下推采购订单")
	}
	return nil
}

// PushRFQToOrder 按中标供应商自动拆单生成采购订单草稿。
func (s *Service) PushRFQToOrder(ctx context.Context, rfqID uuid.UUID, remark string) (*PushRFQResult, error) {
	db := pgdb.DB(ctx)
	head, err := visibleRFQ(ctx, db, rfqID)
	if err != nil {
		return nil, httpx.NotFound("采购询价单不存在")
	}
	if head.RFQStatus != RFQStatusAwarded {
		return nil, httpx.BadRequest("仅已定标的询价单允许下推采购订单")
	}
	if head.Closed {
		return nil, httpx.BadRequest("已关闭的询价单不可下推采购订单")
	}
	var quotes []model.PurQuote
	if err := db.Where("rfq_id = ? AND quote_status = ?", rfqID, QuoteStatusAwarded).Find(&quotes).Error; err != nil {
		return nil, err
	}
	quoteIDs := make([]uuid.UUID, 0, len(quotes))
	quoteMap := make(map[uuid.UUID]model.PurQuote, len(quotes))
	for _, q := range quotes {
		quoteIDs = append(quoteIDs, q.ID)
		quoteMap[q.ID] = q
	}
	if len(quoteIDs) == 0 {
		return nil, httpx.BadRequest("未找到中标的供应商报价单")
	}
	if existNos := s.loadRFQPushedOrderNos(ctx, []uuid.UUID{rfqID})[rfqID]; len(existNos) > 0 {
		return nil, httpx.BadRequest(fmt.Sprintf("该询价单已下推采购订单（%s），请勿重复下推", strings.Join(existNos, "、")))
	}
	var winItems []model.PurQuoteItem
	if err := db.Where("quote_id IN ? AND is_winner = true", quoteIDs).Order("line_no ASC").Find(&winItems).Error; err != nil {
		return nil, err
	}
	if len(winItems) == 0 {
		return nil, httpx.BadRequest("未找到中标报价明细行")
	}

	// 兜底校验：若询价单或其选中标明细来源于采购申请，且源采购申请已关闭/作废/删除，禁止下推采购订单
	sourcePRSet := make(map[uuid.UUID]struct{})
	if head.SourcePRID != nil && *head.SourcePRID != uuid.Nil {
		sourcePRSet[*head.SourcePRID] = struct{}{}
	}
	rfqItemIDs := make([]uuid.UUID, 0, len(winItems))
	for _, wi := range winItems {
		if wi.RFQItemID != nil && *wi.RFQItemID != uuid.Nil {
			rfqItemIDs = append(rfqItemIDs, *wi.RFQItemID)
		}
	}
	if len(rfqItemIDs) > 0 {
		var srcLines []struct {
			SrcID *uuid.UUID `gorm:"column:src_id"`
		}
		if err := db.Model(&model.PurRFQItem{}).
			Select("src_id").
			Where("id IN ? AND src_type = ? AND src_id IS NOT NULL", rfqItemIDs, billtype.PurRequisition).
			Scan(&srcLines).Error; err != nil {
			return nil, err
		}
		for _, sl := range srcLines {
			if sl.SrcID != nil && *sl.SrcID != uuid.Nil {
				sourcePRSet[*sl.SrcID] = struct{}{}
			}
		}
	}
	if len(sourcePRSet) > 0 {
		sourcePRIDs := make([]uuid.UUID, 0, len(sourcePRSet))
		for id := range sourcePRSet {
			sourcePRIDs = append(sourcePRIDs, id)
		}
		var prs []sourcePRState
		if err := db.Model(&model.PurRequisition{}).
			Select("id, bill_no, doc_status, closed").
			Where("id IN ?", sourcePRIDs).
			Find(&prs).Error; err != nil {
			return nil, err
		}
		if err := validateSourcePRsForOrderPush(sourcePRIDs, prs); err != nil {
			return nil, err
		}
	}

	bySup := make(map[uuid.UUID][]model.PurQuoteItem)
	supQuote := make(map[uuid.UUID]model.PurQuote)
	for _, wi := range winItems {
		q := quoteMap[wi.QuoteID]
		bySup[q.SupplierID] = append(bySup[q.SupplierID], wi)
		supQuote[q.SupplierID] = q
	}

	result := &PushRFQResult{TargetType: billtype.PurOrder}
	today := time.Now().Truncate(24 * time.Hour)
	for sid, items := range bySup {
		q := supQuote[sid]
		poItems := make([]OrderItemReq, 0, len(items))
		for _, wi := range items {
			qty := wi.WinQty
			if !qty.IsPositive() {
				qty = wi.Qty
			}
			srcID := q.ID
			srcLineID := wi.ID
			poItems = append(poItems, OrderItemReq{
				ItemID:       wi.ItemID,
				UnitID:       wi.UnitID,
				Qty:          qty,
				Price:        wi.Price,
				TaxRate:      wi.TaxRate,
				PriceWithTax: wi.PriceWithTax,
				PriceSource:  "quote",
				SrcType:      billtype.PurQuote,
				SrcID:        &srcID,
				SrcLineID:    &srcLineID,
				Remark:       wi.Remark,
			})
		}
		taxIncl := q.TaxIncluded
		po, err := s.CreateOrder(ctx, SaveOrderReq{
			BillDate:      today,
			SupplierID:    sid,
			BuyerID:       head.BuyerID,
			DeptID:        head.DeptID,
			CurrencyCode:  q.CurrencyCode,
			ExchangeRate:  q.ExchangeRate,
			TaxIncluded:   &taxIncl,
			SourcePrID:    head.SourcePRID,
			SourceChannel: docstate.ChannelPush,
			Remark:        fmt.Sprintf("由询价单 %s / 报价单 %s 定标下推 %s", head.BillNo, q.BillNo, strings.TrimSpace(remark)),
			Items:         poItems,
		})
		if err != nil {
			return nil, err
		}
		result.CreatedIDs = append(result.CreatedIDs, po.ID)
		result.CreatedBillNos = append(result.CreatedBillNos, po.BillNo)
	}
	return result, nil
}
