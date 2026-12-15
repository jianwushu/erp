package service

import (
	"context"
	"sort"
	"time"

	"base-admin/modules/scm/sal/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 销售订单行因销售订单变更单产生的变更状态（none 表示未发生变更）。
const (
	LineChangeNone   = "none"
	LineChangeAdd    = "add"
	LineChangeModify = "modify"
	LineChangeCancel = "cancel"
)

// LineChangeSummary 销售订单行的最新变更摘要（列表与详情行展示用）。
type LineChangeSummary struct {
	Status   string
	BillNo   string
	Seq      int
	Count    int
	ChangeAt *time.Time
}

// LineChangeItemView 单条变更明细（下钻抽屉用）。
type LineChangeItemView struct {
	ChangeID        uuid.UUID        `json:"changeId"`
	ChangeBillNo    string           `json:"changeBillNo"`
	ChangeSeq       int              `json:"changeSeq"`
	ChangeType      string           `json:"changeType"`
	ChangeReason    string           `json:"changeReason"`
	ApprovedAt      *time.Time       `json:"approvedAt,omitempty"`
	OldQty          decimal.Decimal  `json:"oldQty"`
	NewQty          decimal.Decimal  `json:"newQty"`
	ExecutedQty     decimal.Decimal  `json:"executedQty"`
	OldPrice        *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPrice        *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldPriceWithTax *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPriceWithTax *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldTaxRate      decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate      decimal.Decimal  `json:"newTaxRate"`
	OldExpectedDate string           `json:"oldExpectedDate,omitempty"`
	NewExpectedDate string           `json:"newExpectedDate,omitempty"`
	OldClosed       bool             `json:"oldClosed"`
	NewClosed       bool             `json:"newClosed"`
	Remark          string           `json:"remark"`
}

type lineChangeRecord struct {
	LineID          uuid.UUID
	ChangeID        uuid.UUID
	ChangeBillNo    string
	ChangeSeq       int
	LineNo          int
	ChangeType      string
	ChangeReason    string
	ApprovedAt      *time.Time
	CreatedAt       time.Time
	OldQty          decimal.Decimal
	NewQty          decimal.Decimal
	ExecutedQty     decimal.Decimal
	OldPrice        decimal.Decimal
	NewPrice        decimal.Decimal
	OldPriceWithTax decimal.Decimal
	NewPriceWithTax decimal.Decimal
	OldTaxRate      decimal.Decimal
	NewTaxRate      decimal.Decimal
	OldExpectedDate *time.Time
	NewExpectedDate *time.Time
	OldClosed       bool
	NewClosed       bool
	Remark          string
}

func newSalLineChangeRecord(lineID uuid.UUID, it model.SalOrderChangeItem, head model.SalOrderChange) lineChangeRecord {
	return lineChangeRecord{
		LineID:          lineID,
		ChangeID:        head.ID,
		ChangeBillNo:    head.BillNo,
		ChangeSeq:       head.ChangeSeq,
		LineNo:          it.LineNo,
		ChangeType:      it.ChangeType,
		ChangeReason:    head.ChangeReason,
		ApprovedAt:      head.ApprovedAt,
		CreatedAt:       head.CreatedAt,
		OldQty:          it.OldQty,
		NewQty:          it.NewQty,
		ExecutedQty:     it.ExecutedQty,
		OldPrice:        it.OldPrice,
		NewPrice:        it.NewPrice,
		OldPriceWithTax: it.OldPriceWithTax,
		NewPriceWithTax: it.NewPriceWithTax,
		OldTaxRate:      it.OldTaxRate,
		NewTaxRate:      it.NewTaxRate,
		OldExpectedDate: it.OldExpectedDate,
		NewExpectedDate: it.NewExpectedDate,
		OldClosed:       it.OldClosed,
		NewClosed:       it.NewClosed,
		Remark:          it.Remark,
	}
}

func (r lineChangeRecord) toView() LineChangeItemView {
	v := LineChangeItemView{
		ChangeID:        r.ChangeID,
		ChangeBillNo:    r.ChangeBillNo,
		ChangeSeq:       r.ChangeSeq,
		ChangeType:      r.ChangeType,
		ChangeReason:    r.ChangeReason,
		ApprovedAt:      r.ApprovedAt,
		OldQty:          r.OldQty,
		NewQty:          r.NewQty,
		ExecutedQty:     r.ExecutedQty,
		OldPrice:        decPtr(r.OldPrice),
		NewPrice:        decPtr(r.NewPrice),
		OldPriceWithTax: decPtr(r.OldPriceWithTax),
		NewPriceWithTax: decPtr(r.NewPriceWithTax),
		OldTaxRate:      r.OldTaxRate,
		NewTaxRate:      r.NewTaxRate,
		OldClosed:       r.OldClosed,
		NewClosed:       r.NewClosed,
		Remark:          r.Remark,
	}
	if r.OldExpectedDate != nil {
		v.OldExpectedDate = r.OldExpectedDate.Format("2006-01-02")
	}
	if r.NewExpectedDate != nil {
		v.NewExpectedDate = r.NewExpectedDate.Format("2006-01-02")
	}
	return v
}

func sortSalLineChanges(recs []lineChangeRecord) {
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].ChangeSeq != recs[j].ChangeSeq {
			return recs[i].ChangeSeq > recs[j].ChangeSeq
		}
		if recs[i].LineNo != recs[j].LineNo {
			return recs[i].LineNo > recs[j].LineNo
		}
		return recs[i].CreatedAt.After(recs[j].CreatedAt)
	})
}

func summarizeSalLineChanges(recs []lineChangeRecord) LineChangeSummary {
	if len(recs) == 0 {
		return LineChangeSummary{Status: LineChangeNone}
	}
	latest := recs[0]
	return LineChangeSummary{
		Status:   latest.ChangeType,
		BillNo:   latest.ChangeBillNo,
		Seq:      latest.ChangeSeq,
		Count:    len(recs),
		ChangeAt: latest.ApprovedAt,
	}
}

// loadSalOrderLineChanges 批量加载销售订单行的已审核变更历史（仅同模块表，租户自动隔离）。
func loadSalOrderLineChanges(ctx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID][]lineChangeRecord, error) {
	out := make(map[uuid.UUID][]lineChangeRecord)
	if len(lineIDs) == 0 {
		return out, nil
	}
	var items []model.SalOrderChangeItem
	if err := pgdb.DB(ctx).Where("order_item_id IN ?", lineIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return out, nil
	}
	changeIDs := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if _, ok := seen[it.ChangeID]; ok {
			continue
		}
		seen[it.ChangeID] = struct{}{}
		changeIDs = append(changeIDs, it.ChangeID)
	}
	var heads []model.SalOrderChange
	if err := pgdb.DB(ctx).Where("id IN ? AND doc_status = ?", changeIDs, docstate.Approved).Find(&heads).Error; err != nil {
		return nil, err
	}
	headMap := make(map[uuid.UUID]model.SalOrderChange, len(heads))
	for _, h := range heads {
		headMap[h.ID] = h
	}
	for _, it := range items {
		if it.OrderItemID == nil || *it.OrderItemID == uuid.Nil {
			continue
		}
		head, ok := headMap[it.ChangeID]
		if !ok {
			continue
		}
		out[*it.OrderItemID] = append(out[*it.OrderItemID], newSalLineChangeRecord(*it.OrderItemID, it, head))
	}
	for k := range out {
		sortSalLineChanges(out[k])
	}
	return out, nil
}

type salChangeFlag struct {
	Status   string
	BillNo   string
	Seq      int
	ChangeAt *time.Time
}

func loadSalOrderChangeFlags(ctx context.Context, orderIDs []uuid.UUID) (map[uuid.UUID]salChangeFlag, error) {
	if len(orderIDs) == 0 {
		return map[uuid.UUID]salChangeFlag{}, nil
	}
	var items []model.SalOrderItem
	if err := pgdb.DB(ctx).Select("id, order_id").Where("order_id IN ?", orderIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return map[uuid.UUID]salChangeFlag{}, nil
	}
	lineToOrder := make(map[uuid.UUID]uuid.UUID, len(items))
	lineIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		lineToOrder[it.ID] = it.OrderID
		lineIDs = append(lineIDs, it.ID)
	}
	changes, err := loadSalOrderLineChanges(ctx, lineIDs)
	if err != nil {
		return nil, err
	}
	latest := make(map[uuid.UUID]lineChangeRecord)
	for lineID, recs := range changes {
		orderID, ok := lineToOrder[lineID]
		if !ok || len(recs) == 0 {
			continue
		}
		rec := recs[0]
		cur, exists := latest[orderID]
		if !exists || rec.ChangeSeq > cur.ChangeSeq || (rec.ChangeSeq == cur.ChangeSeq && rec.LineNo > cur.LineNo) {
			latest[orderID] = rec
		}
	}
	out := make(map[uuid.UUID]salChangeFlag, len(latest))
	for orderID, rec := range latest {
		out[orderID] = salChangeFlag{Status: rec.ChangeType, BillNo: rec.ChangeBillNo, Seq: rec.ChangeSeq, ChangeAt: rec.ApprovedAt}
	}
	return out, nil
}

// ListLineChanges 下钻查询销售订单行的全部已审核变更明细。
func (s *Service) ListLineChanges(ctx context.Context, srcType string, srcLineID uuid.UUID) ([]LineChangeItemView, error) {
	if srcLineID == uuid.Nil {
		return nil, httpx.BadRequest("srcLineId 不能为空")
	}
	if srcType != billtype.SalOrder {
		return nil, httpx.BadRequest("仅支持 sal_order")
	}
	changes, err := loadSalOrderLineChanges(ctx, []uuid.UUID{srcLineID})
	if err != nil {
		return nil, err
	}
	recs := changes[srcLineID]
	out := make([]LineChangeItemView, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.toView())
	}
	mask.Apply(ctx, &out)
	return out, nil
}
