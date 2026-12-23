package service

import (
	"context"
	"fmt"
	"strings"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 生产入库匹配领取物料校验（领用库存不足时禁止入库）
//
// 口径约定：
//   - 工单用料行净已领量 = issued_qty - returned_qty（仅统计已审核过账的领料/退料）
//   - 累计需耗量 = RoundQty(bom.required_qty * 累计合格入库量 / order.plan_qty, 6)
//     （若 plan_qty <= 0 则回退 bom.qty_per * 累计合格入库量）
//   - 无 BOM 用料行的工单不受领料限制
//   - 审核过账时加行锁（FOR UPDATE）按已审核 completed_qty + 本单合格量严格校验
//   - 新建/编辑草稿时按 completed_qty + 其他未审核草稿合格量 + 本单合格量校验
// ============================================================================

// ReceiptMaterialMatchLine 生产入库单对应的单条子件领料匹配明细。
type ReceiptMaterialMatchLine struct {
	OrderBomID       uuid.UUID       `json:"orderBomId"`
	LineNo           int             `json:"lineNo"`
	ChildItemID      uuid.UUID       `json:"childItemId"`
	ItemCode         string          `json:"itemCode,omitempty"`
	ItemName         string          `json:"itemName,omitempty"`
	Spec             string          `json:"spec,omitempty"`
	UnitID           uuid.UUID       `json:"unitId"`
	UnitName         string          `json:"unitName,omitempty"`
	QtyPer           decimal.Decimal `json:"qtyPer"`
	RequiredQty      decimal.Decimal `json:"requiredQty"`
	IssuedQty        decimal.Decimal `json:"issuedQty"`
	ReturnedQty      decimal.Decimal `json:"returnedQty"`
	NetIssuedQty     decimal.Decimal `json:"netIssuedQty"`
	ConsumedQty      decimal.Decimal `json:"consumedQty"`
	AvailablePickQty decimal.Decimal `json:"availablePickQty"`
	NeedQty          decimal.Decimal `json:"needQty"`
	ShortageQty      decimal.Decimal `json:"shortageQty"`
	Satisfied        bool            `json:"satisfied"`
}

// ReceiptMaterialMatchResp 生产入库匹配领取物料检查结果。
type ReceiptMaterialMatchResp struct {
	OrderID          uuid.UUID                  `json:"orderId"`
	OrderBillNo      string                     `json:"orderBillNo"`
	PlanQty          decimal.Decimal            `json:"planQty"`
	CompletedQty     decimal.Decimal            `json:"completedQty"`
	PendingGoodQty   decimal.Decimal            `json:"pendingGoodQty"`
	IncomingGoodQty  decimal.Decimal            `json:"incomingGoodQty"`
	HasBom           bool                       `json:"hasBom"`
	MaxReceivableQty decimal.Decimal            `json:"maxReceivableQty"`
	Satisfied        bool                       `json:"satisfied"`
	Lines            []ReceiptMaterialMatchLine `json:"lines"`
}

// calcBomCumulativeNeed 计算累计产出 cumGoodQty 件合格品对应某子件的累计需耗量。
func calcBomCumulativeNeed(planQty, bomRequiredQty, bomQtyPer, cumGoodQty decimal.Decimal) decimal.Decimal {
	if !cumGoodQty.IsPositive() || !bomRequiredQty.IsPositive() {
		return decimal.Zero
	}
	if planQty.IsPositive() {
		return money.RoundQty(bomRequiredQty.Mul(cumGoodQty).Div(planQty), 6)
	}
	if bomQtyPer.IsPositive() {
		return money.RoundQty(bomQtyPer.Mul(cumGoodQty), 6)
	}
	return decimal.Zero
}

var qtyEpsilon = decimal.New(1, -6) // 0.000001

// CalcMaxReceivableQty 按当前工单已领物料净量，计算扣除 occupiedGoodQty 后最多还可入库的合格品数量。
// 返回值 hasBom=false 表示工单无有效用料行（不受领料约束）。
func CalcMaxReceivableQty(order model.MfgOrder, boms []model.MfgOrderBom, occupiedGoodQty decimal.Decimal) (decimal.Decimal, bool) {
	if occupiedGoodQty.IsNegative() {
		occupiedGoodQty = decimal.Zero
	}
	hasBom := false
	var minCum decimal.Decimal
	for _, b := range boms {
		if !b.RequiredQty.IsPositive() {
			continue
		}
		netIssued := b.IssuedQty.Sub(b.ReturnedQty)
		if netIssued.IsNegative() {
			netIssued = decimal.Zero
		}
		var maxCum decimal.Decimal
		if order.PlanQty.IsPositive() {
			maxCum = netIssued.Mul(order.PlanQty).Div(b.RequiredQty).Truncate(6)
		} else if b.QtyPer.IsPositive() {
			maxCum = netIssued.Div(b.QtyPer).Truncate(6)
		} else {
			continue
		}
		// 防止截断边界经 RoundQty 后出现 0.000001 的向上进位导致反算略超净已领量
		if maxCum.IsPositive() && calcBomCumulativeNeed(order.PlanQty, b.RequiredQty, b.QtyPer, maxCum).GreaterThan(netIssued) {
			maxCum = maxCum.Sub(qtyEpsilon)
			if maxCum.IsNegative() {
				maxCum = decimal.Zero
			}
		}
		if !hasBom || maxCum.LessThan(minCum) {
			minCum = maxCum
		}
		hasBom = true
	}
	if !hasBom {
		rem := order.PlanQty.Sub(occupiedGoodQty)
		if rem.IsNegative() {
			rem = decimal.Zero
		}
		return rem, false
	}
	rem := minCum.Sub(occupiedGoodQty)
	if rem.IsNegative() {
		rem = decimal.Zero
	}
	return rem, true
}

// EvaluateReceiptMaterialMatch 纯函数：按工单用料明细评估本次入库合格量 incomingGoodQty 的领料匹配情况。
func EvaluateReceiptMaterialMatch(
	order model.MfgOrder,
	boms []model.MfgOrderBom,
	prevGoodQty decimal.Decimal,
	incomingGoodQty decimal.Decimal,
) ([]ReceiptMaterialMatchLine, decimal.Decimal, bool, bool) {
	if prevGoodQty.IsNegative() {
		prevGoodQty = decimal.Zero
	}
	if incomingGoodQty.IsNegative() {
		incomingGoodQty = decimal.Zero
	}
	maxReceivable, hasBom := CalcMaxReceivableQty(order, boms, prevGoodQty)
	lines := make([]ReceiptMaterialMatchLine, 0, len(boms))
	allSatisfied := true
	cumGood := prevGoodQty.Add(incomingGoodQty)

	for _, b := range boms {
		netIssued := b.IssuedQty.Sub(b.ReturnedQty)
		displayNet := netIssued
		if displayNet.IsNegative() {
			displayNet = decimal.Zero
		}
		consumed := calcBomCumulativeNeed(order.PlanQty, b.RequiredQty, b.QtyPer, prevGoodQty)
		totalNeed := calcBomCumulativeNeed(order.PlanQty, b.RequiredQty, b.QtyPer, cumGood)
		needQty := totalNeed.Sub(consumed)
		if needQty.IsNegative() {
			needQty = decimal.Zero
		}
		availPick := displayNet.Sub(consumed)
		if availPick.IsNegative() {
			availPick = decimal.Zero
		}
		shortage := decimal.Zero
		satisfied := true
		if incomingGoodQty.IsPositive() && b.RequiredQty.IsPositive() && totalNeed.GreaterThan(netIssued) {
			shortage = totalNeed.Sub(netIssued)
			if shortage.IsPositive() {
				satisfied = false
				allSatisfied = false
			}
		}
		lines = append(lines, ReceiptMaterialMatchLine{
			OrderBomID:       b.ID,
			LineNo:           b.LineNo,
			ChildItemID:      b.ChildItemID,
			UnitID:           b.UnitID,
			QtyPer:           b.QtyPer,
			RequiredQty:      b.RequiredQty,
			IssuedQty:        b.IssuedQty,
			ReturnedQty:      b.ReturnedQty,
			NetIssuedQty:     displayNet,
			ConsumedQty:      consumed,
			AvailablePickQty: availPick,
			NeedQty:          needQty,
			ShortageQty:      shortage,
			Satisfied:        satisfied,
		})
	}
	return lines, maxReceivable, hasBom, allSatisfied
}

// sumOtherUnapprovedReceiptGoodQty 汇总同一生产订单下其他未审核/未作废完工入库单的合格量。
func (s *Service) sumOtherUnapprovedReceiptGoodQty(ctx context.Context, orderID, excludeReceiptID uuid.UUID) (decimal.Decimal, error) {
	var qty decimal.Decimal
	q := pgdb.DB(ctx).Model(&model.MfgReceipt{}).
		Select("COALESCE(SUM(total_good_qty), 0)").
		Where("order_id = ? AND doc_status NOT IN ?", orderID, []string{docstate.Approved, docstate.Voided})
	if excludeReceiptID != uuid.Nil {
		q = q.Where("id <> ?", excludeReceiptID)
	}
	if err := q.Scan(&qty).Error; err != nil {
		return decimal.Zero, err
	}
	return qty, nil
}

// fillMatchLineItemMeta 补齐用料匹配行的物料编码/名称/规格/单位名称。
func (s *Service) fillMatchLineItemMeta(ctx context.Context, lines []ReceiptMaterialMatchLine) {
	if s.mdm == nil || len(lines) == 0 {
		return
	}
	itemIDs := make([]uuid.UUID, 0, len(lines))
	seen := make(map[uuid.UUID]struct{}, len(lines))
	for _, ln := range lines {
		if _, ok := seen[ln.ChildItemID]; !ok {
			seen[ln.ChildItemID] = struct{}{}
			itemIDs = append(itemIDs, ln.ChildItemID)
		}
	}
	itemMap, err := s.mdm.GetItems(ctx, itemIDs)
	if err != nil || len(itemMap) == 0 {
		return
	}
	for i := range lines {
		if it, ok := itemMap[lines[i].ChildItemID]; ok {
			lines[i].ItemCode = it.ItemCode
			lines[i].ItemName = it.ItemName
			lines[i].Spec = it.Spec
			lines[i].UnitName = it.BaseUnitName
		}
	}
}

// formatMaterialShortageErr 构造领用库存不足的清晰错误提示。
func formatMaterialShortageErr(lines []ReceiptMaterialMatchLine) error {
	var parts []string
	totalShort := 0
	for _, ln := range lines {
		if ln.Satisfied {
			continue
		}
		totalShort++
		if len(parts) < 3 {
			label := strings.TrimSpace(ln.ItemCode + " " + ln.ItemName)
			if label == "" {
				label = fmt.Sprintf("第%d行物料", ln.LineNo)
			}
			parts = append(parts, fmt.Sprintf("%s（本次需耗 %s，领用余量 %s，缺口 %s）",
				label,
				ln.NeedQty.String(),
				ln.AvailablePickQty.String(),
				ln.ShortageQty.String(),
			))
		}
	}
	msg := "领用物料库存不足，不允许入库：" + strings.Join(parts, "、")
	if totalShort > 3 {
		msg += fmt.Sprintf(" 等 %d 项物料", totalShort)
	}
	msg += "，请先完成生产领料"
	return httpx.BadRequest(msg)
}

// assertReceiptMaterialSufficient 校验生产入库合格量所需的子件是否均已足额领料。
// includeOtherDrafts=true 用于新建/编辑草稿（计入其他草稿已占用的领料量）；
// includeOtherDrafts=false 用于审核过账（锁定 BOM 行并严格按已审核完工量+本单量校验）。
func (s *Service) assertReceiptMaterialSufficient(
	ctx context.Context,
	order model.MfgOrder,
	excludeReceiptID uuid.UUID,
	incomingGoodQty decimal.Decimal,
	includeOtherDrafts bool,
) error {
	if !incomingGoodQty.IsPositive() {
		return nil
	}
	db := pgdb.DB(ctx)
	var boms []model.MfgOrderBom
	q := db.Where("order_id = ?", order.ID).Order("line_no ASC")
	if !includeOtherDrafts {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Find(&boms).Error; err != nil {
		return err
	}
	if len(boms) == 0 {
		return nil
	}
	prevGood := order.CompletedQty
	if includeOtherDrafts {
		pending, err := s.sumOtherUnapprovedReceiptGoodQty(ctx, order.ID, excludeReceiptID)
		if err != nil {
			return err
		}
		prevGood = prevGood.Add(pending)
	}
	lines, _, hasBom, satisfied := EvaluateReceiptMaterialMatch(order, boms, prevGood, incomingGoodQty)
	if !hasBom || satisfied {
		return nil
	}
	s.fillMatchLineItemMeta(ctx, lines)
	return formatMaterialShortageErr(lines)
}

// GetReceiptMaterialMatch 查询指定生产订单在本次入库合格量下的领取物料匹配情况（供前端实时展示与校验）。
func (s *Service) GetReceiptMaterialMatch(
	ctx context.Context,
	orderID uuid.UUID,
	incomingGoodQty decimal.Decimal,
	excludeReceiptID uuid.UUID,
) (*ReceiptMaterialMatchResp, error) {
	db := pgdb.DB(ctx)
	var order model.MfgOrder
	if err := db.Where("id = ?", orderID).First(&order).Error; err != nil {
		return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
	}
	var boms []model.MfgOrderBom
	if err := db.Where("order_id = ?", order.ID).Order("line_no ASC").Find(&boms).Error; err != nil {
		return nil, err
	}
	pendingGood, err := s.sumOtherUnapprovedReceiptGoodQty(ctx, order.ID, excludeReceiptID)
	if err != nil {
		return nil, err
	}
	prevGood := order.CompletedQty.Add(pendingGood)
	lines, maxReceivable, hasBom, satisfied := EvaluateReceiptMaterialMatch(order, boms, prevGood, incomingGoodQty)
	s.fillMatchLineItemMeta(ctx, lines)
	return &ReceiptMaterialMatchResp{
		OrderID:          order.ID,
		OrderBillNo:      order.BillNo,
		PlanQty:          order.PlanQty,
		CompletedQty:     order.CompletedQty,
		PendingGoodQty:   pendingGood,
		IncomingGoodQty:  incomingGoodQty,
		HasBom:           hasBom,
		MaxReceivableQty: maxReceivable,
		Satisfied:        satisfied,
		Lines:            lines,
	}, nil
}

// 确保 mdmapi 保持引用（后续扩展单据物料信息时复用）。
var _ = mdmapi.ItemInfo{}
