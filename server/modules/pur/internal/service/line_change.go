package service

import (
	"context"
	"sort"
	"time"

	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 上游单据行因采购订单变更单产生的变更状态（none 表示未发生变更）。
const (
	LineChangeNone   = "none"
	LineChangeAdd    = "add"
	LineChangeModify = "modify"
	LineChangeCancel = "cancel"
)

// LineChangeSummary 上游单据行的最新变更摘要（列表与详情行展示用）。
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
	OldPrice        *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPrice        *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OldPriceWithTax *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPriceWithTax *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OldTaxRate      decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate      decimal.Decimal  `json:"newTaxRate"`
	OldExpectedDate string           `json:"oldExpectedDate,omitempty"`
	NewExpectedDate string           `json:"newExpectedDate,omitempty"`
	OldClosed       bool             `json:"oldClosed"`
	NewClosed       bool             `json:"newClosed"`
	MinQty          *decimal.Decimal `json:"minQty,omitempty"`
	OldLeadTimeDays *int             `json:"oldLeadTimeDays,omitempty"`
	NewLeadTimeDays *int             `json:"newLeadTimeDays,omitempty"`
	Remark          string           `json:"remark"`
}

// lineChangeRecord 变更明细的内部聚合记录。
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
	MinQty          *decimal.Decimal
	OldLeadTimeDays *int
	NewLeadTimeDays *int
	Remark          string
}

func newLineChangeRecord(lineID uuid.UUID, it model.PurOrderChangeItem, head model.PurOrderChange) lineChangeRecord {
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
		MinQty:          r.MinQty,
		OldLeadTimeDays: r.OldLeadTimeDays,
		NewLeadTimeDays: r.NewLeadTimeDays,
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

// sortLineChanges 按变更次序倒序（同次序按明细行号倒序，最后生效的在前）。
func sortLineChanges(recs []lineChangeRecord) {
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

// dedupeLineChanges 按变更单去重（同一变更单对同一上游行的多条订单行明细只保留一条）。
func dedupeLineChanges(recs []lineChangeRecord) []lineChangeRecord {
	if len(recs) <= 1 {
		return recs
	}
	seen := make(map[uuid.UUID]struct{}, len(recs))
	out := make([]lineChangeRecord, 0, len(recs))
	for _, r := range recs {
		if _, ok := seen[r.ChangeID]; ok {
			continue
		}
		seen[r.ChangeID] = struct{}{}
		out = append(out, r)
	}
	return out
}

// summarizeLineChanges 取变更历史中的最新一条作为行状态摘要。
func summarizeLineChanges(recs []lineChangeRecord) LineChangeSummary {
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

// loadOrderLineChanges 批量加载采购订单行的已审核变更历史（仅同模块表，租户自动隔离）。
func loadOrderLineChanges(ctx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID][]lineChangeRecord, error) {
	out := make(map[uuid.UUID][]lineChangeRecord)
	if len(lineIDs) == 0 {
		return out, nil
	}
	var items []model.PurOrderChangeItem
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
	var heads []model.PurOrderChange
	if err := pgdb.DB(ctx).
		Where("id IN ? AND doc_status = ?", changeIDs, docstate.Approved).
		Find(&heads).Error; err != nil {
		return nil, err
	}
	headMap := make(map[uuid.UUID]model.PurOrderChange, len(heads))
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
		out[*it.OrderItemID] = append(out[*it.OrderItemID], newLineChangeRecord(*it.OrderItemID, it, head))
	}
	for k := range out {
		sortLineChanges(out[k])
	}
	return out, nil
}

// loadRequisitionLineChanges 批量加载采购申请行的已审核变更历史：
// 申请行 → 由该申请行下推的采购订单行 → 采购订单变更单明细。
func loadRequisitionLineChanges(ctx context.Context, prLineIDs []uuid.UUID) (map[uuid.UUID][]lineChangeRecord, error) {
	out := make(map[uuid.UUID][]lineChangeRecord)
	if len(prLineIDs) == 0 {
		return out, nil
	}
	var poItems []model.PurOrderItem
	if err := pgdb.DB(ctx).
		Where("src_type = ? AND src_line_id IN ?", billtype.PurRequisition, prLineIDs).
		Find(&poItems).Error; err != nil {
		return nil, err
	}
	if len(poItems) == 0 {
		return out, nil
	}
	lineToPR := make(map[uuid.UUID]uuid.UUID, len(poItems))
	orderItemIDs := make([]uuid.UUID, 0, len(poItems))
	for _, it := range poItems {
		if it.SrcLineID == nil || *it.SrcLineID == uuid.Nil {
			continue
		}
		lineToPR[it.ID] = *it.SrcLineID
		orderItemIDs = append(orderItemIDs, it.ID)
	}
	orderChanges, err := loadOrderLineChanges(ctx, orderItemIDs)
	if err != nil {
		return nil, err
	}
	for orderItemID, recs := range orderChanges {
		prLineID, ok := lineToPR[orderItemID]
		if !ok {
			continue
		}
		for _, r := range recs {
			r.LineID = prLineID
			out[prLineID] = append(out[prLineID], r)
		}
	}
	for k, recs := range out {
		sortLineChanges(recs)
		out[k] = dedupeLineChanges(recs)
	}
	return out, nil
}

// changeFlag 列表页单据级变更标记。
type changeFlag struct {
	Status   string
	BillNo   string
	Seq      int
	ChangeAt *time.Time
}

// loadOrderChangeFlags 批量加载采购订单的变更标记（取该订单最新一条已审核变更）。
func loadOrderChangeFlags(ctx context.Context, orderIDs []uuid.UUID) (map[uuid.UUID]changeFlag, error) {
	out := make(map[uuid.UUID]changeFlag, len(orderIDs))
	if len(orderIDs) == 0 {
		return out, nil
	}
	var items []model.PurOrderItem
	if err := pgdb.DB(ctx).Select("id, order_id").Where("order_id IN ?", orderIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return out, nil
	}
	lineToOrder := make(map[uuid.UUID]uuid.UUID, len(items))
	lineIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		lineToOrder[it.ID] = it.OrderID
		lineIDs = append(lineIDs, it.ID)
	}
	changes, err := loadOrderLineChanges(ctx, lineIDs)
	if err != nil {
		return nil, err
	}
	latest := make(map[uuid.UUID]lineChangeRecord, len(orderIDs))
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
	for orderID, rec := range latest {
		out[orderID] = changeFlag{
			Status:   rec.ChangeType,
			BillNo:   rec.ChangeBillNo,
			Seq:      rec.ChangeSeq,
			ChangeAt: rec.ApprovedAt,
		}
	}
	return out, nil
}

// loadRequisitionChangeFlags 批量加载采购申请单的变更标记（经下推订单行的变更反推）。
func loadRequisitionChangeFlags(ctx context.Context, prIDs []uuid.UUID) (map[uuid.UUID]changeFlag, error) {
	out := make(map[uuid.UUID]changeFlag, len(prIDs))
	if len(prIDs) == 0 {
		return out, nil
	}
	var items []model.PurRequisitionItem
	if err := pgdb.DB(ctx).Select("id, requisition_id").Where("requisition_id IN ?", prIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return out, nil
	}
	lineToPR := make(map[uuid.UUID]uuid.UUID, len(items))
	lineIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		lineToPR[it.ID] = it.RequisitionID
		lineIDs = append(lineIDs, it.ID)
	}
	changes, err := loadRequisitionLineChanges(ctx, lineIDs)
	if err != nil {
		return nil, err
	}
	latest := make(map[uuid.UUID]lineChangeRecord, len(prIDs))
	for lineID, recs := range changes {
		prID, ok := lineToPR[lineID]
		if !ok || len(recs) == 0 {
			continue
		}
		rec := recs[0]
		cur, exists := latest[prID]
		if !exists || rec.ChangeSeq > cur.ChangeSeq || (rec.ChangeSeq == cur.ChangeSeq && rec.LineNo > cur.LineNo) {
			latest[prID] = rec
		}
	}
	for prID, rec := range latest {
		out[prID] = changeFlag{
			Status:   rec.ChangeType,
			BillNo:   rec.ChangeBillNo,
			Seq:      rec.ChangeSeq,
			ChangeAt: rec.ApprovedAt,
		}
	}
	return out, nil
}

// ListLineChanges 下钻查询某上游单据行的全部已审核变更明细。
// srcType 支持 pur_order（采购订单行）、pur_requisition（采购申请行）与 pur_price_list（采购价目表明细行）。
func (s *Service) ListLineChanges(ctx context.Context, srcType string, srcLineID uuid.UUID) ([]LineChangeItemView, error) {
	if srcLineID == uuid.Nil {
		return nil, httpx.BadRequest("srcLineId 不能为空")
	}
	var (
		changes map[uuid.UUID][]lineChangeRecord
		err     error
	)
	switch srcType {
	case billtype.PurOrder:
		changes, err = loadOrderLineChanges(ctx, []uuid.UUID{srcLineID})
	case billtype.PurRequisition:
		changes, err = loadRequisitionLineChanges(ctx, []uuid.UUID{srcLineID})
	case billtype.PurPriceList:
		changes, err = loadPriceListLineChanges(ctx, []uuid.UUID{srcLineID})
	default:
		return nil, httpx.BadRequest("仅支持 pur_order / pur_requisition / pur_price_list")
	}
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

// loadPriceListLineChanges 批量加载采购价目表明细行的已审核调价历史。
func loadPriceListLineChanges(ctx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID][]lineChangeRecord, error) {
	out := make(map[uuid.UUID][]lineChangeRecord)
	if len(lineIDs) == 0 {
		return out, nil
	}
	var items []model.PurPriceChangeItem
	if err := pgdb.DB(ctx).Where("price_list_item_id IN ?", lineIDs).Find(&items).Error; err != nil {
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
	var heads []model.PurPriceChange
	if err := pgdb.DB(ctx).
		Where("id IN ? AND doc_status = ?", changeIDs, docstate.Approved).
		Find(&heads).Error; err != nil {
		return nil, err
	}
	headMap := make(map[uuid.UUID]model.PurPriceChange, len(heads))
	for _, h := range heads {
		headMap[h.ID] = h
	}
	for _, it := range items {
		if it.PriceListItemID == nil || *it.PriceListItemID == uuid.Nil {
			continue
		}
		head, ok := headMap[it.ChangeID]
		if !ok {
			continue
		}
		oldLead, newLead := it.OldLeadTimeDays, it.NewLeadTimeDays
		minQty := it.MinQty
		out[*it.PriceListItemID] = append(out[*it.PriceListItemID], lineChangeRecord{
			LineID:          *it.PriceListItemID,
			ChangeID:        head.ID,
			ChangeBillNo:    head.BillNo,
			ChangeSeq:       head.ChangeSeq,
			LineNo:          it.LineNo,
			ChangeType:      it.ChangeType,
			ChangeReason:    head.ChangeReason,
			ApprovedAt:      head.ApprovedAt,
			CreatedAt:       head.CreatedAt,
			OldPrice:        it.OldPrice,
			NewPrice:        it.NewPrice,
			OldPriceWithTax: it.OldPriceWithTax,
			NewPriceWithTax: it.NewPriceWithTax,
			OldTaxRate:      it.OldTaxRate,
			NewTaxRate:      it.NewTaxRate,
			OldClosed:       it.OldClosed,
			NewClosed:       it.NewClosed,
			MinQty:          &minQty,
			OldLeadTimeDays: &oldLead,
			NewLeadTimeDays: &newLead,
			Remark:          it.Remark,
		})
	}
	for k := range out {
		sortLineChanges(out[k])
	}
	return out, nil
}

// loadPriceListChangeFlags 批量加载采购价目表的变更标记（取该价目表最新一条已审核价目变更单）。
func loadPriceListChangeFlags(ctx context.Context, priceListIDs []uuid.UUID) (map[uuid.UUID]changeFlag, error) {
	out := make(map[uuid.UUID]changeFlag, len(priceListIDs))
	if len(priceListIDs) == 0 {
		return out, nil
	}
	var heads []model.PurPriceChange
	if err := pgdb.DB(ctx).
		Where("price_list_id IN ? AND doc_status = ?", priceListIDs, docstate.Approved).
		Order("change_seq DESC, approved_at DESC").
		Find(&heads).Error; err != nil {
		return nil, err
	}
	if len(heads) == 0 {
		return out, nil
	}
	headIDs := make([]uuid.UUID, 0, len(heads))
	latestHead := make(map[uuid.UUID]model.PurPriceChange, len(priceListIDs))
	for _, h := range heads {
		if _, exists := latestHead[h.PriceListID]; !exists {
			latestHead[h.PriceListID] = h
			headIDs = append(headIDs, h.ID)
		}
	}
	lastItemType := make(map[uuid.UUID]string, len(headIDs))
	if len(headIDs) > 0 {
		var items []model.PurPriceChangeItem
		if err := pgdb.DB(ctx).Where("change_id IN ?", headIDs).Order("line_no DESC").Find(&items).Error; err == nil {
			for _, it := range items {
				if _, ok := lastItemType[it.ChangeID]; !ok {
					lastItemType[it.ChangeID] = it.ChangeType
				}
			}
		}
	}
	for plID, h := range latestHead {
		st := lastItemType[h.ID]
		if st == "" {
			st = LineChangeModify
		}
		out[plID] = changeFlag{
			Status:   st,
			BillNo:   h.BillNo,
			Seq:      h.ChangeSeq,
			ChangeAt: h.ApprovedAt,
		}
	}
	return out, nil
}
