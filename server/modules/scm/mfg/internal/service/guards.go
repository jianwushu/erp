package service

import (
	"context"

	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 生产执行单据（领料/退料/完工入库）反审核与流转守卫
//
// 领料/退料/入库未接入 bill 生命周期引擎，需自行补齐与 bill.Unaudit 一致的守卫：
//   1. 存在未作废下游单据（bill_link 实时状态）禁止反审核；
//   2. 关联生产订单已存在已审核完工入库单时，禁止反审核领料/退料
//      （入库单已按当时材料成本入账，追溯改写会造成已入库成本与在制品成本失真）；
//   3. 领料反审核不得使用料行净已领量（issued_qty - returned_qty）为负；
//   4. 退料审核时重新校验可退量，避免草稿创建后上游已领量变化。
// ============================================================================

// assertNoActiveDownstream 校验单据不存在仍活跃的下游关联（草稿/审批中/已审核均视为占用）。
func (s *Service) assertNoActiveDownstream(ctx context.Context, billType string, id uuid.UUID, downstreamLabel, action string) error {
	if s.bill == nil {
		return nil
	}
	has, err := s.bill.HasActiveDownstream(ctx, billType, id)
	if err != nil {
		return err
	}
	if has {
		if downstreamLabel == "" {
			downstreamLabel = "单据"
		}
		return httpx.BadRequest("该单据存在未作废的下游" + downstreamLabel + "，请先反审核或删除下游单据后再" + action)
	}
	return nil
}

// assertOrderNoApprovedReceipt 校验关联生产订单不存在已审核的完工入库单。
func (s *Service) assertOrderNoApprovedReceipt(ctx context.Context, orderID uuid.UUID, action string) error {
	var cnt int64
	if err := pgdb.DB(ctx).Model(&model.MfgReceipt{}).
		Where("order_id = ? AND doc_status = ?", orderID, docstate.Approved).
		Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("关联生产订单已存在已审核的完工入库单，请先反审核入库单后再" + action)
	}
	return nil
}

// pickBomReversible 判断领料行反审核后用料行净已领量是否仍不小于已退量。
func pickBomReversible(bom model.MfgOrderBom, baseQty decimal.Decimal) bool {
	if !baseQty.IsPositive() {
		return true
	}
	return !bom.IssuedQty.Sub(baseQty).LessThan(bom.ReturnedQty)
}

// assertPickReversible 校验领料单反审核后用料行净已领量不会为负（已审核退料不能大于剩余已领）。
func assertPickReversible(bom model.MfgOrderBom, baseQty decimal.Decimal) error {
	if pickBomReversible(bom, baseQty) {
		return nil
	}
	return httpx.BadRequest("该领料单对应工单用料行已有退料，请先反审核退料单后再反审核领料单")
}

// blockedPickByReturn 批量判定领料单是否因已退料超过剩余已领量而不可反审核。
func blockedPickByReturn(items []model.MfgPickItem, boms map[uuid.UUID]model.MfgOrderBom) map[uuid.UUID]bool {
	qtyByPickBom := make(map[uuid.UUID]map[uuid.UUID]decimal.Decimal)
	for _, it := range items {
		if it.OrderBomID == nil || *it.OrderBomID == uuid.Nil || !it.BaseQty.IsPositive() {
			continue
		}
		m := qtyByPickBom[it.PickID]
		if m == nil {
			m = make(map[uuid.UUID]decimal.Decimal)
			qtyByPickBom[it.PickID] = m
		}
		m[*it.OrderBomID] = m[*it.OrderBomID].Add(it.BaseQty)
	}
	out := make(map[uuid.UUID]bool)
	for pickID, m := range qtyByPickBom {
		for bomID, qty := range m {
			if bom, ok := boms[bomID]; ok && !pickBomReversible(bom, qty) {
				out[pickID] = true
				break
			}
		}
	}
	return out
}

// activeDownstreamSet 批量返回存在未作废下游关联的单据 ID 集合。
func (s *Service) activeDownstreamSet(ctx context.Context, billType string, ids []uuid.UUID) map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool)
	if s.bill == nil || len(ids) == 0 {
		return out
	}
	links, err := s.bill.ListDownstreamLineLinks(ctx, billType, ids)
	if err != nil {
		return out
	}
	for id, ls := range links {
		if len(ls) > 0 {
			out[id] = true
		}
	}
	return out
}

// approvedReceiptOrderSet 批量返回存在已审核完工入库单的工单 ID 集合。
func (s *Service) approvedReceiptOrderSet(ctx context.Context, orderIDs []uuid.UUID) map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool)
	if len(orderIDs) == 0 {
		return out
	}
	var ids []uuid.UUID
	if err := pgdb.DB(ctx).Model(&model.MfgReceipt{}).
		Where("order_id IN ? AND doc_status = ?", orderIDs, docstate.Approved).
		Distinct("order_id").Pluck("order_id", &ids).Error; err != nil {
		return out
	}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// loadOrdersByID 批量加载工单主表用于判定状态与结案。
func (s *Service) loadOrdersByID(ctx context.Context, orderIDs []uuid.UUID) map[uuid.UUID]model.MfgOrder {
	out := make(map[uuid.UUID]model.MfgOrder, len(orderIDs))
	if len(orderIDs) == 0 {
		return out
	}
	var orders []model.MfgOrder
	if err := pgdb.DB(ctx).Where("id IN ?", orderIDs).Find(&orders).Error; err != nil {
		return out
	}
	for _, o := range orders {
		out[o.ID] = o
	}
	return out
}

// orderUnauditBlockReason 返回工单维度阻止反审核的原因（无阻止时返回空串）。
func orderUnauditBlockReason(order model.MfgOrder, ok bool) string {
	switch {
	case !ok:
		return "关联生产订单不存在"
	case order.DocStatus != docstate.Approved:
		return "关联生产订单未审核"
	case order.Closed:
		return "关联生产订单已结案"
	}
	return ""
}

// checkReturnableQty 校验退料数量不超过该用料行已领未退数量。
func checkReturnableQty(bom model.MfgOrderBom, qty decimal.Decimal) error {
	if qty.GreaterThan(bom.IssuedQty.Sub(bom.ReturnedQty)) {
		return httpx.BadRequest("退料数量超过该用料行可退数量")
	}
	return nil
}

// calcReserveRestore 计算领料反审核时应回补的工单用料行预扣量。
// 审核时按 baseQty 扣减 reserved_qty（下限 0），反审核最多回补到“需求量 − 已领量 − 缺口量”的剩余空间，
// 避免超领/缺料场景下把未实际预扣的数量补回 BOM。
func calcReserveRestore(requiredQty, newIssuedQty, shortageQty, curReservedQty, baseQty decimal.Decimal) decimal.Decimal {
	if !baseQty.IsPositive() {
		return decimal.Zero
	}
	room := requiredQty.Sub(newIssuedQty).Sub(shortageQty).Sub(curReservedQty)
	if !room.IsPositive() {
		return decimal.Zero
	}
	if room.GreaterThan(baseQty) {
		return baseQty
	}
	return room
}
