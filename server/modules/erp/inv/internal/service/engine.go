package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	msgapi "base-admin/modules/platform/api"
	invapi "base-admin/modules/erp/inv/api"
	"base-admin/modules/erp/inv/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/event"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CostKey 成本核算维度键（scope_id, item_id）。
type CostKey struct {
	ScopeID uuid.UUID
	ItemID  uuid.UUID
}

// Compare 按字典序比较两个成本维度键。
func (k CostKey) Compare(other CostKey) int {
	if c := strings.Compare(k.ScopeID.String(), other.ScopeID.String()); c != 0 {
		return c
	}
	return strings.Compare(k.ItemID.String(), other.ItemID.String())
}

// CostStepResult 单次入库/出库/冲销的成本计算结果。
type CostStepResult struct {
	UnitCost     decimal.Decimal
	Amount       decimal.Decimal
	NewQty       decimal.Decimal
	NewAmount    decimal.Decimal
	LastUnitCost decimal.Decimal
}

// --- 纯函数核心算法（可独立单测） ---

// SortDimKeys 对库存维度键去重并按字典序升序排序，确保并发加锁顺序全局一致以防死锁。
func SortDimKeys(keys []invapi.DimKey) []invapi.DimKey {
	if len(keys) == 0 {
		return nil
	}
	seen := make(map[invapi.DimKey]struct{}, len(keys))
	out := make([]invapi.DimKey, 0, len(keys))
	for _, k := range keys {
		nk := k.Normalize()
		if _, ok := seen[nk]; ok {
			continue
		}
		seen[nk] = struct{}{}
		out = append(out, nk)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Compare(out[j]) < 0
	})
	return out
}

// SortCostKeys 对成本维度键去重并按字典序升序排序。
func SortCostKeys(keys []CostKey) []CostKey {
	if len(keys) == 0 {
		return nil
	}
	seen := make(map[CostKey]struct{}, len(keys))
	out := make([]CostKey, 0, len(keys))
	for _, k := range keys {
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Compare(out[j]) < 0
	})
	return out
}

// ResolveCostScopeID 根据 inv.cost.scope 参数确定 inv_cost.scope_id。
func ResolveCostScopeID(costScope string, whID uuid.UUID) uuid.UUID {
	if strings.EqualFold(strings.TrimSpace(costScope), invapi.CostScopeWarehouse) {
		return whID
	}
	return invapi.ZeroUUID
}

// EffectiveAllowNegative 综合全局参数与仓库配置（仓库不得比全局更宽松）。
func EffectiveAllowNegative(globalAllow, whAllow bool) bool {
	return globalAllow && whAllow
}

// CheckNegativeGuard 负库存守卫：若扣减后数量为负且未开启负库存，则返回冲突错误。
func CheckNegativeGuard(globalAllow, whAllow bool, afterQty decimal.Decimal) error {
	if afterQty.IsNegative() && !EffectiveAllowNegative(globalAllow, whAllow) {
		return httpx.Conflict("库存不足，当前仓库禁止负库存")
	}
	return nil
}

// CheckAvailableGuard 可用量守卫：禁止非负库存模式下侵占其他单据已预留的库存。
func CheckAvailableGuard(globalAllow, whAllow bool, afterQty, reservedQty decimal.Decimal) error {
	if afterQty.LessThan(reservedQty) && !EffectiveAllowNegative(globalAllow, whAllow) {
		return httpx.Conflict("可用库存不足（部分库存已被其他单据预留）")
	}
	return nil
}

// CalcCostIn 金额制移动加权平均：入库成本计算。
// 结余数量归零时，金额强制归零，消除尾差。
func CalcCostIn(curQty, curAmt, curLastUnitCost, inQty, inAmt decimal.Decimal) CostStepResult {
	amt := money.RoundAmount(inAmt)
	var unitCost decimal.Decimal
	if inQty.IsPositive() {
		unitCost = money.RoundPrice(amt.Div(inQty))
	}
	newQty := curQty.Add(inQty)
	newAmt := money.RoundAmount(curAmt.Add(amt))
	lastCost := curLastUnitCost
	if newQty.IsZero() {
		newAmt = decimal.Zero
		if unitCost.IsPositive() {
			lastCost = unitCost
		}
	} else if newQty.IsPositive() {
		lastCost = money.RoundPrice(newAmt.Div(newQty))
	} else if unitCost.IsPositive() {
		lastCost = unitCost
	}
	return CostStepResult{
		UnitCost:     unitCost,
		Amount:       amt,
		NewQty:       newQty,
		NewAmount:    newAmt,
		LastUnitCost: lastCost,
	}
}

// CalcCostOut 金额制移动加权平均：出库成本计算。
// 当出库数量恰好等于当前结余（出清）时，出库金额直接等于当前结余金额，保证结余金额严格归零无尾差。
func CalcCostOut(curQty, curAmt, curLastUnitCost, refCost, outQty decimal.Decimal) CostStepResult {
	// 出清场景：尾差归零
	if curQty.IsPositive() && outQty.Equal(curQty) {
		outAmt := money.RoundAmount(curAmt)
		unitCost := money.RoundPrice(outAmt.Div(outQty))
		return CostStepResult{
			UnitCost:     unitCost,
			Amount:       outAmt,
			NewQty:       decimal.Zero,
			NewAmount:    decimal.Zero,
			LastUnitCost: unitCost,
		}
	}

	// 正常部分出库场景
	if curQty.IsPositive() && outQty.LessThan(curQty) {
		outAmt := money.RoundAmount(outQty.Mul(curAmt).Div(curQty))
		newQty := curQty.Sub(outQty)
		newAmt := money.RoundAmount(curAmt.Sub(outAmt))
		unitCost := money.RoundPrice(outAmt.Div(outQty))
		lastCost := money.RoundPrice(newAmt.Div(newQty))
		return CostStepResult{
			UnitCost:     unitCost,
			Amount:       outAmt,
			NewQty:       newQty,
			NewAmount:    newAmt,
			LastUnitCost: lastCost,
		}
	}

	// 负库存出库（允许时）：取最近均价，无则取参考成本
	var unitCost decimal.Decimal
	if curQty.IsPositive() {
		unitCost = money.RoundPrice(curAmt.Div(curQty))
	} else if curLastUnitCost.IsPositive() {
		unitCost = curLastUnitCost
	} else {
		unitCost = money.RoundPrice(refCost)
	}
	outAmt := money.RoundAmount(outQty.Mul(unitCost))
	newQty := curQty.Sub(outQty)
	newAmt := money.RoundAmount(curAmt.Sub(outAmt))
	if newQty.IsZero() {
		newAmt = decimal.Zero
	}
	return CostStepResult{
		UnitCost:     unitCost,
		Amount:       outAmt,
		NewQty:       newQty,
		NewAmount:    newAmt,
		LastUnitCost: unitCost,
	}
}

// CalcCostReverse 冲销成本计算：按原流水金额原值反向，不重新取均价。
func CalcCostReverse(curQty, curAmt, curLastUnitCost decimal.Decimal, origDir string, origQty, origAmt, origUnitCost decimal.Decimal) CostStepResult {
	amt := money.RoundAmount(origAmt)
	var newQty, newAmt decimal.Decimal
	if origDir == invapi.DirectionIn {
		// 原入库被冲销 -> 等价于减少库存与金额
		newQty = curQty.Sub(origQty)
		newAmt = money.RoundAmount(curAmt.Sub(amt))
	} else {
		// 原出库被冲销 -> 等价于增加库存与金额
		newQty = curQty.Add(origQty)
		newAmt = money.RoundAmount(curAmt.Add(amt))
	}
	lastCost := curLastUnitCost
	if newQty.IsZero() {
		newAmt = decimal.Zero
		if origUnitCost.IsPositive() {
			lastCost = origUnitCost
		}
	} else if newQty.IsPositive() {
		lastCost = money.RoundPrice(newAmt.Div(newQty))
	}
	return CostStepResult{
		UnitCost:     origUnitCost,
		Amount:       amt,
		NewQty:       newQty,
		NewAmount:    newAmt,
		LastUnitCost: lastCost,
	}
}

// CalcReservePlan 计算单行预留分配量与缺口量。
func CalcReservePlan(available, required decimal.Decimal, partialAllowed bool) (allocQty, shortageQty decimal.Decimal) {
	if required.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, decimal.Zero
	}
	effAvail := available
	if effAvail.IsNegative() {
		effAvail = decimal.Zero
	}
	if effAvail.GreaterThanOrEqual(required) {
		return required, decimal.Zero
	}
	shortage := required.Sub(effAvail)
	if partialAllowed {
		return effAvail, shortage
	}
	return decimal.Zero, shortage
}

// DimReserveAlloc 表示预留分配到具体库存维度（库位/批次）的数量。
type DimReserveAlloc struct {
	DimKey invapi.DimKey
	Qty    decimal.Decimal
}

// AllocateReserveAcrossDims 按候选库存维度顺序贪心分配预留量，返回各维度分配明细、总可用量及缺口量。
func AllocateReserveAcrossDims(
	availMap map[invapi.DimKey]decimal.Decimal,
	candidates []invapi.DimKey,
	required decimal.Decimal,
	partialAllowed bool,
) (allocs []DimReserveAlloc, totalAvail, shortageQty decimal.Decimal) {
	for _, dk := range candidates {
		if av := availMap[dk]; av.IsPositive() {
			totalAvail = totalAvail.Add(av)
		}
	}
	targetAlloc, shortage := CalcReservePlan(totalAvail, required, partialAllowed)
	if !targetAlloc.IsPositive() {
		return nil, totalAvail, shortage
	}
	remaining := targetAlloc
	for _, dk := range candidates {
		if !remaining.IsPositive() {
			break
		}
		av := availMap[dk]
		if !av.IsPositive() {
			continue
		}
		take := remaining
		if av.LessThan(take) {
			take = av
		}
		availMap[dk] = av.Sub(take)
		remaining = remaining.Sub(take)
		allocs = append(allocs, DimReserveAlloc{DimKey: dk, Qty: take})
	}
	return allocs, totalAvail, shortage
}

// ComputeReserveStatus 根据预留总量、已核销量、已释放量重算预留状态。
func ComputeReserveStatus(qty, consumed, released decimal.Decimal) string {
	remaining := qty.Sub(consumed).Sub(released)
	if remaining.LessThanOrEqual(decimal.Zero) {
		if consumed.GreaterThanOrEqual(qty) {
			return invapi.ReserveStatusConsumed
		}
		if consumed.IsZero() {
			return invapi.ReserveStatusReleased
		}
		return invapi.ReserveStatusReleased
	}
	if consumed.IsPositive() {
		return invapi.ReserveStatusPartial
	}
	return invapi.ReserveStatusActive
}

// MatchesFreeze 判断冻结记录是否命中目标维度（ItemID/LocationID 为 ZeroUUID 表示通配）。
func MatchesFreeze(f model.InvFreeze, whID, itemID, locID uuid.UUID) bool {
	if f.WarehouseID != whID {
		return false
	}
	if f.ItemID != invapi.ZeroUUID && f.ItemID != itemID {
		return false
	}
	if f.LocationID != invapi.ZeroUUID && f.LocationID != locID {
		return false
	}
	return true
}

// BuildIdempotencyKey 生成过账行幂等键。
func BuildIdempotencyKey(billType string, billID uuid.UUID, postSeq int, billLineID uuid.UUID, direction string) string {
	return fmt.Sprintf("%s:%s:%d:%s:%s", billType, billID.String(), postSeq, billLineID.String(), direction)
}

// --- Service 库存核心引擎实现 ---

// Service inv 库存核心服务，实现 invapi.Service。
type Service struct {
	mdm             mdmapi.Service
	bill            billapi.Service
	msg             msgapi.Sender
	tx              *pgdb.TxManager
	ext             *ext.Registry
	events          *event.Bus
	logger          *zap.Logger
	alertWorkerOnce sync.Once
	alertQueue      chan alertRealtimeTask
	alertRuleCache  sync.Map
}

var _ invapi.Service = (*Service)(nil)

// New 创建 inv 核心服务实例；可选传入消息中心 Sender（未注入时退化为 NoopSender）。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, msgSender ...msgapi.Sender) *Service {
	var sender msgapi.Sender
	if len(msgSender) > 0 {
		sender = msgSender[0]
	}
	return &Service{
		mdm:  mdmSvc,
		bill: billSvc,
		msg:  msgapi.OrNoop(sender),
	}
}

// SetMessageSender 注入或替换消息中心 Sender（不替换 Service 实例指针，保证上游模块持有的 inv/api.Service 引用一致）。
func (s *Service) SetMessageSender(sender msgapi.Sender) {
	s.msg = msgapi.OrNoop(sender)
}

// BindKernel 绑定应用内核基础设施。
func (s *Service) BindKernel(k *boot.Kernel) {
	s.tx = k.Tx
	s.ext = k.Ext
	s.events = k.Events
	s.logger = k.Logger
	s.startAlertWorker()
	if s.mdm != nil {
		s.mdm.RegisterRefChecker("inv", s.CheckMDMRef)
	}
}

// MDM 返回主数据服务引用，供内部子包使用。
func (s *Service) MDM() mdmapi.Service {
	return s.mdm
}

// Post 统一出入库过账（必须在调用方事务 txCtx 内执行）。
func (s *Service) Post(txCtx context.Context, cmd invapi.PostCmd) ([]invapi.LedgerResult, error) {
	if strings.TrimSpace(cmd.BillType) == "" || cmd.BillID == uuid.Nil {
		return nil, httpx.BadRequest("过账单据类型与单据 ID 不能为空")
	}
	if len(cmd.Lines) == 0 {
		return nil, httpx.BadRequest("过账明细不能为空")
	}
	if cmd.PostSeq <= 0 {
		cmd.PostSeq = 1
	}
	if cmd.BillDate.IsZero() {
		cmd.BillDate = time.Now()
	}

	// 校验明细基本字段并收集唯一仓库/物料 ID
	whIDSet := make(map[uuid.UUID]struct{}, len(cmd.Lines))
	itemIDSet := make(map[uuid.UUID]struct{}, len(cmd.Lines))
	whIDs := make([]uuid.UUID, 0, len(cmd.Lines))
	itemIDs := make([]uuid.UUID, 0, len(cmd.Lines))

	for i := range cmd.Lines {
		ln := &cmd.Lines[i]
		if ln.Direction != invapi.DirectionIn && ln.Direction != invapi.DirectionOut {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行方向无效: %s", i+1, ln.Direction))
		}
		if ln.WarehouseID == uuid.Nil || ln.ItemID == uuid.Nil {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行仓库或物料不能为空", i+1))
		}
		if ln.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行数量必须大于 0", i+1))
		}
		if ln.BillLineID == uuid.Nil {
			ln.BillLineID = pgdb.NewID()
		}
		if strings.TrimSpace(ln.StockStatus) == "" {
			ln.StockStatus = invapi.StockStatusNormal
		}
		if _, ok := whIDSet[ln.WarehouseID]; !ok {
			whIDSet[ln.WarehouseID] = struct{}{}
			whIDs = append(whIDs, ln.WarehouseID)
		}
		if _, ok := itemIDSet[ln.ItemID]; !ok {
			itemIDSet[ln.ItemID] = struct{}{}
			itemIDs = append(itemIDs, ln.ItemID)
		}
	}

	// 2. 仓库权限校验
	if s.mdm != nil {
		for _, whID := range whIDs {
			allowed, err := s.mdm.AllowsWarehouse(txCtx, whID)
			if err != nil {
				return nil, err
			}
			if !allowed {
				return nil, httpx.Forbidden("当前用户无权操作指定仓库")
			}
		}
	}

	db := pgdb.DB(txCtx)

	// 3. 幂等检查：按 (bill_type, bill_id, post_seq, bill_line_id, direction) 检查
	var existing []model.InvLedger
	if err := db.Where(
		"bill_type = ? AND bill_id = ? AND post_seq = ? AND reversal_of IS NULL",
		cmd.BillType, cmd.BillID, cmd.PostSeq,
	).Order("posted_at ASC, id ASC").Find(&existing).Error; err != nil {
		return nil, httpx.Internal("查询历史过账流水失败", err)
	}
	if len(existing) > 0 {
		existMap := make(map[string]model.InvLedger, len(existing))
		for _, l := range existing {
			k := BuildIdempotencyKey(l.BillType, l.BillID, l.PostSeq, l.BillLineID, l.Direction)
			existMap[k] = l
		}
		allMatched := len(existing) == len(cmd.Lines)
		if allMatched {
			for _, ln := range cmd.Lines {
				k := BuildIdempotencyKey(cmd.BillType, cmd.BillID, cmd.PostSeq, ln.BillLineID, ln.Direction)
				if _, ok := existMap[k]; !ok {
					allMatched = false
					break
				}
			}
		}
		if allMatched {
			return ledgersToResults(existing), nil
		}
		return nil, httpx.Conflict("该单据过账批次已存在部分流水，禁止重复过账")
	}

	// 加载仓库与物料主档
	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo, len(whIDs))
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo, len(itemIDs))
	if s.mdm != nil {
		var err error
		whMap, err = s.mdm.GetWarehouses(txCtx, whIDs)
		if err != nil {
			return nil, err
		}
		itemMap, err = s.mdm.GetItems(txCtx, itemIDs)
		if err != nil {
			return nil, err
		}
	}

	// 4. 批次解析与效期校验 + 库位开关/归属校验与出库库位解析 + 盘点冻结校验
	locIDSet := make(map[uuid.UUID]struct{}, len(cmd.Lines))
	locIDs := make([]uuid.UUID, 0, len(cmd.Lines))
	for i := range cmd.Lines {
		ln := &cmd.Lines[i]
		if strings.TrimSpace(ln.StockStatus) == "" {
			ln.StockStatus = invapi.StockStatusNormal
		}
		item := itemMap[ln.ItemID]
		if err := s.resolveBatchForLine(txCtx, db, ln, item, cmd.BillDate); err != nil {
			return nil, err
		}
		if wh, ok := whMap[ln.WarehouseID]; ok {
			if !wh.EnableLocation {
				// 未启用库位管理的仓库统一落默认维度，避免库存分裂
				ln.LocationID = invapi.ZeroUUID
			} else if ln.Direction == invapi.DirectionOut && ln.LocationID == invapi.ZeroUUID {
				if err := s.resolveOutLocationForLine(db, ln); err != nil {
					return nil, err
				}
			}
		} else {
			if err := s.resolveOutLocationForLine(db, ln); err != nil {
				return nil, err
			}
		}
		if ln.LocationID != invapi.ZeroUUID {
			if _, ok := locIDSet[ln.LocationID]; !ok {
				locIDSet[ln.LocationID] = struct{}{}
				locIDs = append(locIDs, ln.LocationID)
			}
		}
	}

	locMap := make(map[uuid.UUID]mdmapi.LocationInfo, len(locIDs))
	if s.mdm != nil && len(locIDs) > 0 {
		var err error
		locMap, err = s.mdm.GetLocations(txCtx, locIDs)
		if err != nil {
			return nil, err
		}
	}

	for i := range cmd.Lines {
		ln := &cmd.Lines[i]
		if wh, ok := whMap[ln.WarehouseID]; ok && wh.EnableLocation {
			if ln.LocationID == invapi.ZeroUUID {
				if ln.Direction == invapi.DirectionIn {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行仓库「%s」已启用库位管理，入库必须指定库位", i+1, wh.WhName))
				}
				// 出库若解析后仍为 ZeroUUID，仅当历史 ZeroUUID 维度下确有库存时才放行，否则提示指定库位
				var zeroStock model.InvStock
				err := db.Where(
					"warehouse_id = ? AND location_id = ? AND item_id = ? AND batch_id = ? AND stock_status = ? AND on_hand_qty > 0",
					ln.WarehouseID, invapi.ZeroUUID, ln.ItemID, ln.BatchID, ln.StockStatus,
				).First(&zeroStock).Error
				if err != nil {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行仓库「%s」已启用库位管理，出库必须指定库位", i+1, wh.WhName))
				}
			} else if s.mdm != nil {
				loc, exists := locMap[ln.LocationID]
				if !exists {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行指定的库位不存在", i+1))
				}
				if loc.WarehouseID != ln.WarehouseID {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行库位「%s」不属于仓库「%s」", i+1, loc.LocCode, wh.WhName))
				}
				if ln.Direction == invapi.DirectionIn && loc.Status != "active" {
					return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行库位「%s」已停用，禁止入库", i+1, loc.LocCode))
				}
			}
		}
		if err := s.CheckFrozen(txCtx, ln.WarehouseID, ln.ItemID, ln.LocationID); err != nil {
			return nil, err
		}
	}

	// 读取业务参数
	globalAllowNeg := false
	costScope := invapi.CostScopeTenant
	if s.bill != nil {
		globalAllowNeg = s.bill.GetBool(txCtx, "inv.allow_negative", false)
		if v, err := s.bill.GetParam(txCtx, "inv.cost.scope"); err == nil && strings.TrimSpace(v) != "" {
			costScope = strings.TrimSpace(v)
		}
	}

	// 5. 字典序加锁防死锁：先锁 inv_stock，再锁 inv_cost
	dimKeys := make([]invapi.DimKey, 0, len(cmd.Lines))
	costKeys := make([]CostKey, 0, len(cmd.Lines))
	for _, ln := range cmd.Lines {
		dimKeys = append(dimKeys, invapi.DimKey{
			WarehouseID: ln.WarehouseID,
			LocationID:  ln.LocationID,
			ItemID:      ln.ItemID,
			BatchID:     ln.BatchID,
			StockStatus: ln.StockStatus,
		}.Normalize())
		costKeys = append(costKeys, CostKey{
			ScopeID: ResolveCostScopeID(costScope, ln.WarehouseID),
			ItemID:  ln.ItemID,
		})
	}

	stockMap, err := s.lockStocks(db, SortDimKeys(dimKeys))
	if err != nil {
		return nil, err
	}
	costMap, err := s.lockCosts(db, SortCostKeys(costKeys))
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var operatorID *uuid.UUID
	if id, ok := auth.FromCtx(txCtx); ok {
		uid := id.UserID
		operatorID = &uid
	}

	results := make([]invapi.LedgerResult, 0, len(cmd.Lines))
	ledgersToCreate := make([]model.InvLedger, 0, len(cmd.Lines))

	// 6~10. 逐行执行负库存守卫、预留核销、成本计算、序列号流转与流水生成
	for i := range cmd.Lines {
		ln := &cmd.Lines[i]
		dk := invapi.DimKey{
			WarehouseID: ln.WarehouseID,
			LocationID:  ln.LocationID,
			ItemID:      ln.ItemID,
			BatchID:     ln.BatchID,
			StockStatus: ln.StockStatus,
		}.Normalize()
		ck := CostKey{
			ScopeID: ResolveCostScopeID(costScope, ln.WarehouseID),
			ItemID:  ln.ItemID,
		}

		stock := stockMap[dk]
		cost := costMap[ck]
		wh := whMap[ln.WarehouseID]
		item := itemMap[ln.ItemID]

		beforeQty := stock.OnHandQty
		var afterQty decimal.Decimal
		var reserveAllocs model.ReserveAllocationList

		if ln.Direction == invapi.DirectionIn {
			afterQty = beforeQty.Add(ln.Qty)
			stock.OnHandQty = afterQty
		} else {
			// 出库优先核销指定单据的预留
			if ln.ReserveBillType != "" && ln.ReserveBillID != uuid.Nil {
				allocs, consumed, err := s.consumeReserves(db, ln, dk)
				if err != nil {
					return nil, err
				}
				if consumed.IsPositive() {
					reserveAllocs = allocs
					stock.ReservedQty = stock.ReservedQty.Sub(consumed)
					if stock.ReservedQty.IsNegative() {
						stock.ReservedQty = decimal.Zero
					}
				}
			}

			afterQty = beforeQty.Sub(ln.Qty)
			if err := CheckNegativeGuard(globalAllowNeg, wh.AllowNegative, afterQty); err != nil {
				return nil, err
			}
			if dk.StockStatus == invapi.StockStatusNormal {
				if err := CheckAvailableGuard(globalAllowNeg, wh.AllowNegative, afterQty, stock.ReservedQty); err != nil {
					return nil, err
				}
			}
			stock.OnHandQty = afterQty
		}

		// 金额制移动加权成本计算（未税主成本 + 含税/税额同步核算）
		var step, stepWithTax CostStepResult
		curAmtWithTax := cost.AmountWithTax
		curLastUCWithTax := cost.LastUnitCostWithTax
		if curAmtWithTax.IsZero() && cost.Amount.IsPositive() {
			curAmtWithTax = cost.Amount
			curLastUCWithTax = cost.LastUnitCost
		}
		var ledgerTaxRate decimal.Decimal
		if ln.Direction == invapi.DirectionIn {
			inAmt := ln.Amount
			if inAmt.IsZero() && ln.UnitCost.IsPositive() {
				inAmt = money.RoundAmount(ln.UnitCost.Mul(ln.Qty))
			}
			step = CalcCostIn(cost.Qty, cost.Amount, cost.LastUnitCost, ln.Qty, inAmt)

			inAmtWithTax := inAmt
			if ln.AmountWithTax.IsPositive() {
				inAmtWithTax = money.RoundAmount(ln.AmountWithTax)
			} else if ln.TaxAmount.IsPositive() {
				inAmtWithTax = money.RoundAmount(inAmt.Add(ln.TaxAmount))
			} else if ln.UnitCostWithTax.IsPositive() {
				inAmtWithTax = money.RoundAmount(ln.UnitCostWithTax.Mul(ln.Qty))
			} else if ln.TaxRate.IsPositive() {
				inTax := money.RoundAmount(inAmt.Mul(ln.TaxRate).Div(money.Hundred))
				inAmtWithTax = inAmt.Add(inTax)
			}
			stepWithTax = CalcCostIn(cost.Qty, curAmtWithTax, curLastUCWithTax, ln.Qty, inAmtWithTax)
			ledgerTaxRate = ln.TaxRate
		} else {
			refCost := item.StdCost
			if refCost.IsZero() {
				refCost = item.RefPurPrice
			}
			step = CalcCostOut(cost.Qty, cost.Amount, cost.LastUnitCost, refCost, ln.Qty)
			stepWithTax = CalcCostOut(cost.Qty, curAmtWithTax, curLastUCWithTax, refCost, ln.Qty)
		}
		ledgerTaxAmt := stepWithTax.Amount.Sub(step.Amount)
		if ledgerTaxRate.IsZero() && step.Amount.IsPositive() && ledgerTaxAmt.IsPositive() {
			ledgerTaxRate = money.RoundAmount(ledgerTaxAmt.Mul(money.Hundred).Div(step.Amount))
		}
		cost.Qty = step.NewQty
		cost.Amount = step.NewAmount
		cost.LastUnitCost = step.LastUnitCost
		cost.AmountWithTax = stepWithTax.NewAmount
		cost.TaxAmount = cost.AmountWithTax.Sub(cost.Amount)
		cost.LastUnitCostWithTax = stepWithTax.LastUnitCost

		// 序列号状态流转与追踪记录
		if item.TrackMode == mdmapi.TrackModeSerial || len(ln.SerialNos) > 0 || ln.SerialPoolID != uuid.Nil {
			if err := s.handleSerialsOnPost(db, cmd, ln, item, now, operatorID); err != nil {
				return nil, err
			}
		}

		ledgerID := pgdb.NewID()
		ledgerNo := generateLedgerNo(now, ledgerID)
		ledger := model.InvLedger{
			ID:          ledgerID,
			LedgerNo:    ledgerNo,
			WarehouseID: dk.WarehouseID,
			LocationID:  dk.LocationID,
			ItemID:      dk.ItemID,
			BatchID:     dk.BatchID,
			StockStatus: dk.StockStatus,
			BillType:    cmd.BillType,
			BillID:      cmd.BillID,
			BillNo:      cmd.BillNo,
			BillLineID:  ln.BillLineID,
			PostSeq:     cmd.PostSeq,
			Direction:   ln.Direction,
			Qty:         ln.Qty,
			BeforeQty:   beforeQty,
			AfterQty:    afterQty,
			UnitCost:        step.UnitCost,
			Amount:          step.Amount,
			TaxRate:         ledgerTaxRate,
			UnitCostWithTax: stepWithTax.UnitCost,
			TaxAmount:       ledgerTaxAmt,
			AmountWithTax:   stepWithTax.Amount,
			CostMethod:      invapi.CostMethodMWA,
			CostScopeID: ck.ScopeID,
			ReserveMeta: reserveAllocs,
			Remark:      ln.Remark,
			PostedAt:    now,
			PostedBy:    operatorID,
		}
		ledgersToCreate = append(ledgersToCreate, ledger)
		results = append(results, ledgerToResult(ledger))
	}

	// 持久化库存、成本与不可变流水
	if err := s.saveLockedStocks(db, stockMap, now); err != nil {
		return nil, err
	}
	if err := s.saveLockedCosts(db, costMap, now); err != nil {
		return nil, err
	}
	if err := db.Create(&ledgersToCreate).Error; err != nil {
		return nil, httpx.Internal("写入库存流水失败", err)
	}
	s.publishStockChanged(txCtx, cmd.BillType, cmd.BillNo, ledgersToCreate)

	return results, nil
}

// Reverse 反审核冲销：按原流水原值生成反向流水（reversal_of）、恢复被核销的预留、更新成本表。
func (s *Service) Reverse(txCtx context.Context, billType string, billID uuid.UUID, postSeq int) ([]invapi.LedgerResult, error) {
	if strings.TrimSpace(billType) == "" || billID == uuid.Nil {
		return nil, httpx.BadRequest("冲销单据类型与单据 ID 不能为空")
	}
	if postSeq <= 0 {
		postSeq = 1
	}

	db := pgdb.DB(txCtx)

	// 1. 加载原流水
	var originals []model.InvLedger
	if err := db.Where(
		"bill_type = ? AND bill_id = ? AND post_seq = ? AND reversal_of IS NULL",
		billType, billID, postSeq,
	).Order("posted_at ASC, id ASC").Find(&originals).Error; err != nil {
		return nil, httpx.Internal("查询原库存流水失败", err)
	}
	if len(originals) == 0 {
		return nil, httpx.NotFound("未找到可冲销的库存流水")
	}

	// 2. 幂等检查：是否已全部冲销
	origIDs := make([]uuid.UUID, 0, len(originals))
	for _, o := range originals {
		origIDs = append(origIDs, o.ID)
	}
	var existingRev []model.InvLedger
	if err := db.Where("reversal_of IN ?", origIDs).Order("posted_at ASC, id ASC").Find(&existingRev).Error; err != nil {
		return nil, httpx.Internal("查询冲销流水失败", err)
	}
	if len(existingRev) == len(originals) {
		return ledgersToResults(existingRev), nil
	}
	if len(existingRev) > 0 {
		return nil, httpx.Conflict("该单据存在部分已冲销流水，状态异常")
	}

	now := time.Now()

	// 4. 仓库权限校验 + 冻结校验 + 收集锁键
	whIDSet := make(map[uuid.UUID]struct{})
	whIDs := make([]uuid.UUID, 0)
	dimKeys := make([]invapi.DimKey, 0, len(originals))
	costKeys := make([]CostKey, 0, len(originals))

	for _, o := range originals {
		if _, ok := whIDSet[o.WarehouseID]; !ok {
			whIDSet[o.WarehouseID] = struct{}{}
			whIDs = append(whIDs, o.WarehouseID)
		}
		if err := s.CheckFrozen(txCtx, o.WarehouseID, o.ItemID, o.LocationID); err != nil {
			return nil, err
		}
		dimKeys = append(dimKeys, invapi.DimKey{
			WarehouseID: o.WarehouseID,
			LocationID:  o.LocationID,
			ItemID:      o.ItemID,
			BatchID:     o.BatchID,
			StockStatus: o.StockStatus,
		}.Normalize())
		costKeys = append(costKeys, CostKey{
			ScopeID: o.CostScopeID,
			ItemID:  o.ItemID,
		})
	}

	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo, len(whIDs))
	if s.mdm != nil {
		for _, whID := range whIDs {
			allowed, err := s.mdm.AllowsWarehouse(txCtx, whID)
			if err != nil {
				return nil, err
			}
			if !allowed {
				return nil, httpx.Forbidden("当前用户无权操作指定仓库")
			}
		}
		var err error
		whMap, err = s.mdm.GetWarehouses(txCtx, whIDs)
		if err != nil {
			return nil, err
		}
	}

	globalAllowNeg := false
	if s.bill != nil {
		globalAllowNeg = s.bill.GetBool(txCtx, "inv.allow_negative", false)
	}

	// 5. 字典序加锁：先 inv_stock，后 inv_cost
	stockMap, err := s.lockStocks(db, SortDimKeys(dimKeys))
	if err != nil {
		return nil, err
	}
	costMap, err := s.lockCosts(db, SortCostKeys(costKeys))
	if err != nil {
		return nil, err
	}

	var operatorID *uuid.UUID
	if id, ok := auth.FromCtx(txCtx); ok {
		uid := id.UserID
		operatorID = &uid
	}

	results := make([]invapi.LedgerResult, 0, len(originals))
	reversals := make([]model.InvLedger, 0, len(originals))

	for _, orig := range originals {
		dk := invapi.DimKey{
			WarehouseID: orig.WarehouseID,
			LocationID:  orig.LocationID,
			ItemID:      orig.ItemID,
			BatchID:     orig.BatchID,
			StockStatus: orig.StockStatus,
		}.Normalize()
		ck := CostKey{ScopeID: orig.CostScopeID, ItemID: orig.ItemID}

		stock := stockMap[dk]
		cost := costMap[ck]
		wh := whMap[orig.WarehouseID]

		beforeQty := stock.OnHandQty
		var revDir string
		var afterQty decimal.Decimal

		if orig.Direction == invapi.DirectionIn {
			// 原入库冲销 -> 反向出库
			revDir = invapi.DirectionOut
			afterQty = beforeQty.Sub(orig.Qty)
			if err := CheckNegativeGuard(globalAllowNeg, wh.AllowNegative, afterQty); err != nil {
				return nil, httpx.Conflict("冲销后库存将为负，禁止反审核")
			}
			if dk.StockStatus == invapi.StockStatusNormal {
				if err := CheckAvailableGuard(globalAllowNeg, wh.AllowNegative, afterQty, stock.ReservedQty); err != nil {
					return nil, httpx.Conflict("冲销后库存低于已预留数量，禁止反审核")
				}
			}
			stock.OnHandQty = afterQty
		} else {
			// 原出库冲销 -> 反向入库，并恢复被核销的预留
			revDir = invapi.DirectionIn
			afterQty = beforeQty.Add(orig.Qty)
			stock.OnHandQty = afterQty

			if len(orig.ReserveMeta) > 0 {
				restored, err := s.restoreReserves(db, orig.ReserveMeta, now)
				if err != nil {
					return nil, err
				}
				stock.ReservedQty = stock.ReservedQty.Add(restored)
			}
		}

		// 按原流水金额原值反向更新成本（未税主成本 + 含税/税额同步冲销）
		curAmtWithTax := cost.AmountWithTax
		curLastUCWithTax := cost.LastUnitCostWithTax
		if curAmtWithTax.IsZero() && cost.Amount.IsPositive() {
			curAmtWithTax = cost.Amount
			curLastUCWithTax = cost.LastUnitCost
		}
		origAmtWithTax := orig.AmountWithTax
		origUCWithTax := orig.UnitCostWithTax
		if origAmtWithTax.IsZero() && orig.Amount.IsPositive() {
			origAmtWithTax = orig.Amount
			origUCWithTax = orig.UnitCost
		}
		step := CalcCostReverse(cost.Qty, cost.Amount, cost.LastUnitCost, orig.Direction, orig.Qty, orig.Amount, orig.UnitCost)
		stepWithTax := CalcCostReverse(cost.Qty, curAmtWithTax, curLastUCWithTax, orig.Direction, orig.Qty, origAmtWithTax, origUCWithTax)
		cost.Qty = step.NewQty
		cost.Amount = step.NewAmount
		cost.LastUnitCost = step.LastUnitCost
		cost.AmountWithTax = stepWithTax.NewAmount
		cost.TaxAmount = cost.AmountWithTax.Sub(cost.Amount)
		cost.LastUnitCostWithTax = stepWithTax.LastUnitCost

		revID := pgdb.NewID()
		origID := orig.ID
		rev := model.InvLedger{
			ID:          revID,
			LedgerNo:    generateLedgerNo(now, revID),
			WarehouseID: dk.WarehouseID,
			LocationID:  dk.LocationID,
			ItemID:      dk.ItemID,
			BatchID:     dk.BatchID,
			StockStatus: dk.StockStatus,
			BillType:    orig.BillType,
			BillID:      orig.BillID,
			BillNo:      orig.BillNo,
			BillLineID:  orig.BillLineID,
			PostSeq:     orig.PostSeq,
			Direction:   revDir,
			Qty:         orig.Qty,
			BeforeQty:   beforeQty,
			AfterQty:    afterQty,
			UnitCost:        orig.UnitCost,
			Amount:          orig.Amount,
			TaxRate:         orig.TaxRate,
			UnitCostWithTax: orig.UnitCostWithTax,
			TaxAmount:       orig.TaxAmount,
			AmountWithTax:   orig.AmountWithTax,
			CostMethod:      orig.CostMethod,
			CostScopeID: orig.CostScopeID,
			ReversalOf:  &origID,
			Remark:      "反审核冲销:" + orig.LedgerNo,
			PostedAt:    now,
			PostedBy:    operatorID,
		}
		reversals = append(reversals, rev)
		results = append(results, ledgerToResult(rev))
	}

	if err := s.reverseSerials(db, originals, now, operatorID); err != nil {
		return nil, err
	}
	if err := s.saveLockedStocks(db, stockMap, now); err != nil {
		return nil, err
	}
	if err := s.saveLockedCosts(db, costMap, now); err != nil {
		return nil, err
	}
	if err := db.Create(&reversals).Error; err != nil {
		return nil, httpx.Internal("写入冲销流水失败", err)
	}
	revBillNo := ""
	if len(reversals) > 0 {
		revBillNo = reversals[0].BillNo
	}
	s.publishStockChanged(txCtx, billType, revBillNo, reversals)

	return results, nil
}

// Reserve 库存预留（字典序加锁，支持 plan_track_no 隔离与 PartialAllowed）。
func (s *Service) Reserve(txCtx context.Context, cmd invapi.ReserveCmd) (*invapi.ReserveResult, error) {
	if strings.TrimSpace(cmd.BillType) == "" || cmd.BillID == uuid.Nil {
		return nil, httpx.BadRequest("预留单据类型与单据 ID 不能为空")
	}
	if len(cmd.Lines) == 0 {
		return &invapi.ReserveResult{Success: true}, nil
	}

	dimKeys := make([]invapi.DimKey, 0, len(cmd.Lines))
	hasWildcard := false
	wildWhIDs := make([]uuid.UUID, 0, len(cmd.Lines))
	wildItemIDs := make([]uuid.UUID, 0, len(cmd.Lines))
	wildWhSet := make(map[uuid.UUID]struct{})
	wildItemSet := make(map[uuid.UUID]struct{})

	for i := range cmd.Lines {
		ln := &cmd.Lines[i]
		if ln.WarehouseID == uuid.Nil || ln.ItemID == uuid.Nil {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行预留仓库或物料不能为空", i+1))
		}
		if ln.Qty.LessThanOrEqual(decimal.Zero) {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行预留数量必须大于 0", i+1))
		}
		if strings.TrimSpace(ln.StockStatus) == "" {
			ln.StockStatus = invapi.StockStatusNormal
		}
		if strings.TrimSpace(ln.ReserveType) == "" {
			ln.ReserveType = invapi.ReserveTypeHard
		}
		if ln.BillLineID == uuid.Nil {
			ln.BillLineID = pgdb.NewID()
		}
		if ln.LocationID == invapi.ZeroUUID || ln.BatchID == invapi.ZeroUUID {
			hasWildcard = true
			if _, ok := wildWhSet[ln.WarehouseID]; !ok {
				wildWhSet[ln.WarehouseID] = struct{}{}
				wildWhIDs = append(wildWhIDs, ln.WarehouseID)
			}
			if _, ok := wildItemSet[ln.ItemID]; !ok {
				wildItemSet[ln.ItemID] = struct{}{}
				wildItemIDs = append(wildItemIDs, ln.ItemID)
			}
		} else {
			dimKeys = append(dimKeys, invapi.DimKey{
				WarehouseID: ln.WarehouseID,
				LocationID:  ln.LocationID,
				ItemID:      ln.ItemID,
				BatchID:     ln.BatchID,
				StockStatus: ln.StockStatus,
			}.Normalize())
		}
	}

	db := pgdb.DB(txCtx)
	var candidateStocks []model.InvStock
	if hasWildcard {
		// 当未指定具体库位/批次时，按现有正可用库存行的实际库位/批次维度进行匹配预留
		if err := db.Where(
			"warehouse_id IN ? AND item_id IN ? AND on_hand_qty > reserved_qty",
			wildWhIDs, wildItemIDs,
		).Order("warehouse_id ASC, item_id ASC, location_id ASC, batch_id ASC, id ASC").Find(&candidateStocks).Error; err != nil {
			return nil, httpx.Internal("查询可预留库存维度失败", err)
		}
	}

	lineCandidates := make([][]invapi.DimKey, len(cmd.Lines))
	for i, ln := range cmd.Lines {
		if ln.LocationID != invapi.ZeroUUID && ln.BatchID != invapi.ZeroUUID {
			lineCandidates[i] = []invapi.DimKey{invapi.DimKey{
				WarehouseID: ln.WarehouseID,
				LocationID:  ln.LocationID,
				ItemID:      ln.ItemID,
				BatchID:     ln.BatchID,
				StockStatus: ln.StockStatus,
			}.Normalize()}
			continue
		}
		seen := make(map[invapi.DimKey]struct{})
		for _, st := range candidateStocks {
			if st.WarehouseID != ln.WarehouseID || st.ItemID != ln.ItemID || st.StockStatus != ln.StockStatus {
				continue
			}
			if ln.LocationID != invapi.ZeroUUID && st.LocationID != ln.LocationID {
				continue
			}
			if ln.BatchID != invapi.ZeroUUID && st.BatchID != ln.BatchID {
				continue
			}
			dk := invapi.DimKey{
				WarehouseID: st.WarehouseID,
				LocationID:  st.LocationID,
				ItemID:      st.ItemID,
				BatchID:     st.BatchID,
				StockStatus: st.StockStatus,
			}.Normalize()
			if _, ok := seen[dk]; ok {
				continue
			}
			seen[dk] = struct{}{}
			lineCandidates[i] = append(lineCandidates[i], dk)
			dimKeys = append(dimKeys, dk)
		}
	}

	stockMap := make(map[invapi.DimKey]*model.InvStock)
	if len(dimKeys) > 0 {
		var err error
		stockMap, err = s.lockStocks(db, SortDimKeys(dimKeys))
		if err != nil {
			return nil, err
		}
	}

	now := time.Now()
	var createdBy *uuid.UUID
	if id, ok := auth.FromCtx(txCtx); ok {
		uid := id.UserID
		createdBy = &uid
	}

	// 计算每一行的可分配量与缺口（考虑同一批次多行命中同一维度）
	availMap := make(map[invapi.DimKey]decimal.Decimal, len(stockMap))
	for dk, st := range stockMap {
		if dk.StockStatus == invapi.StockStatusNormal {
			availMap[dk] = st.OnHandQty.Sub(st.ReservedQty)
		} else {
			availMap[dk] = decimal.Zero
		}
	}

	var shortages []invapi.Shortage
	reservesToCreate := make([]model.InvReserve, 0, len(cmd.Lines))
	reservedIDs := make([]uuid.UUID, 0, len(cmd.Lines))

	for i, ln := range cmd.Lines {
		allocs, effAvail, shortageQty := AllocateReserveAcrossDims(availMap, lineCandidates[i], ln.Qty, cmd.PartialAllowed)
		if shortageQty.IsPositive() {
			shortages = append(shortages, invapi.Shortage{
				BillLineID:   ln.BillLineID,
				WarehouseID:  ln.WarehouseID,
				LocationID:   ln.LocationID,
				ItemID:       ln.ItemID,
				BatchID:      ln.BatchID,
				PlanTrackNo:  ln.PlanTrackNo,
				RequiredQty:  ln.Qty,
				AvailableQty: effAvail,
				ShortageQty:  shortageQty,
			})
		}
		for _, alloc := range allocs {
			stockMap[alloc.DimKey].ReservedQty = stockMap[alloc.DimKey].ReservedQty.Add(alloc.Qty)
			rid := pgdb.NewID()
			reservedIDs = append(reservedIDs, rid)
			reservesToCreate = append(reservesToCreate, model.InvReserve{
				ID:          rid,
				ReserveType: ln.ReserveType,
				BillType:    cmd.BillType,
				BillID:      cmd.BillID,
				BillNo:      cmd.BillNo,
				BillLineID:  ln.BillLineID,
				PlanTrackNo: ln.PlanTrackNo,
				WarehouseID: alloc.DimKey.WarehouseID,
				LocationID:  alloc.DimKey.LocationID,
				ItemID:      alloc.DimKey.ItemID,
				BatchID:     alloc.DimKey.BatchID,
				StockStatus: alloc.DimKey.StockStatus,
				Qty:         alloc.Qty,
				ConsumedQty: decimal.Zero,
				ReleasedQty: decimal.Zero,
				Status:      invapi.ReserveStatusActive,
				CreatedBy:   createdBy,
				CreatedAt:   now,
				UpdatedAt:   now,
			})
		}
	}

	if len(shortages) > 0 && !cmd.PartialAllowed {
		res := &invapi.ReserveResult{
			Success:   false,
			Shortages: shortages,
		}
		return res, &invapi.ShortageError{Shortages: shortages}
	}

	if len(reservesToCreate) > 0 {
		if err := db.Create(&reservesToCreate).Error; err != nil {
			return nil, httpx.Internal("写入库存预留失败", err)
		}
		if err := s.saveLockedStocks(db, stockMap, now); err != nil {
			return nil, err
		}
	}

	return &invapi.ReserveResult{
		Success:     len(shortages) == 0,
		ReservedIDs: reservedIDs,
		Shortages:   shortages,
	}, nil
}

// ReleaseReserve 释放单据（或指定行）剩余未核销的库存预留。
func (s *Service) ReleaseReserve(txCtx context.Context, billType string, billID uuid.UUID, lineIDs []uuid.UUID) error {
	if strings.TrimSpace(billType) == "" || billID == uuid.Nil {
		return httpx.BadRequest("释放预留的单据类型与单据 ID 不能为空")
	}

	db := pgdb.DB(txCtx)
	q := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("bill_type = ? AND bill_id = ? AND status IN ?", billType, billID, []string{invapi.ReserveStatusActive, invapi.ReserveStatusPartial})
	if len(lineIDs) > 0 {
		q = q.Where("bill_line_id IN ?", lineIDs)
	}
	var reserves []model.InvReserve
	if err := q.Order("id ASC").Find(&reserves).Error; err != nil {
		return httpx.Internal("查询待释放预留失败", err)
	}
	if len(reserves) == 0 {
		return nil
	}

	dimKeys := make([]invapi.DimKey, 0, len(reserves))
	for _, r := range reserves {
		dimKeys = append(dimKeys, invapi.DimKey{
			WarehouseID: r.WarehouseID,
			LocationID:  r.LocationID,
			ItemID:      r.ItemID,
			BatchID:     r.BatchID,
			StockStatus: r.StockStatus,
		}.Normalize())
	}
	stockMap, err := s.lockStocks(db, SortDimKeys(dimKeys))
	if err != nil {
		return err
	}

	now := time.Now()
	for i := range reserves {
		r := &reserves[i]
		rem := r.Qty.Sub(r.ConsumedQty).Sub(r.ReleasedQty)
		if rem.LessThanOrEqual(decimal.Zero) {
			continue
		}
		r.ReleasedQty = r.ReleasedQty.Add(rem)
		r.Status = ComputeReserveStatus(r.Qty, r.ConsumedQty, r.ReleasedQty)
		r.UpdatedAt = now
		if err := db.Model(r).Updates(map[string]any{
			"released_qty": r.ReleasedQty,
			"status":       r.Status,
			"updated_at":   now,
		}).Error; err != nil {
			return httpx.Internal("更新预留释放状态失败", err)
		}

		dk := invapi.DimKey{
			WarehouseID: r.WarehouseID,
			LocationID:  r.LocationID,
			ItemID:      r.ItemID,
			BatchID:     r.BatchID,
			StockStatus: r.StockStatus,
		}.Normalize()
		st := stockMap[dk]
		st.ReservedQty = st.ReservedQty.Sub(rem)
		if st.ReservedQty.IsNegative() {
			st.ReservedQty = decimal.Zero
		}
	}

	return s.saveLockedStocks(db, stockMap, now)
}

// QueryAvailable 批量查询仓库/物料维度的现存、预留、可用、在途与预计入/出量。
func (s *Service) QueryAvailable(ctx context.Context, filter invapi.AvailableFilter) ([]invapi.AvailableSummary, error) {
	db := pgdb.DB(ctx).Model(&model.InvStock{})
	if len(filter.WarehouseIDs) > 0 {
		db = db.Where("warehouse_id IN ?", filter.WarehouseIDs)
	}
	if len(filter.ItemIDs) > 0 {
		db = db.Where("item_id IN ?", filter.ItemIDs)
	}
	if filter.LocationID != nil {
		db = db.Where("location_id = ?", *filter.LocationID)
	}
	if filter.BatchID != nil {
		db = db.Where("batch_id = ?", *filter.BatchID)
	}

	var rows []model.InvStock
	if err := db.Find(&rows).Error; err != nil {
		return nil, httpx.Internal("查询可用库存失败", err)
	}

	type aggKey struct {
		whID   uuid.UUID
		itemID uuid.UUID
	}
	aggMap := make(map[aggKey]*invapi.AvailableSummary)
	getOrCreate := func(whID, itemID uuid.UUID) *invapi.AvailableSummary {
		k := aggKey{whID: whID, itemID: itemID}
		if cur, ok := aggMap[k]; ok {
			return cur
		}
		cur := &invapi.AvailableSummary{
			WarehouseID: whID,
			ItemID:      itemID,
		}
		aggMap[k] = cur
		return cur
	}

	for _, r := range rows {
		cur := getOrCreate(r.WarehouseID, r.ItemID)
		cur.OnHandQty = cur.OnHandQty.Add(r.OnHandQty)
		cur.ReservedQty = cur.ReservedQty.Add(r.ReservedQty)
		cur.InTransitQty = cur.InTransitQty.Add(r.InTransitQty)
		if r.StockStatus == invapi.StockStatusNormal {
			cur.AvailableQty = cur.AvailableQty.Add(r.OnHandQty.Sub(r.ReservedQty))
		}
	}

	out := make([]invapi.AvailableSummary, 0, len(aggMap))
	for _, cur := range aggMap {
		cur.ProjectedAvailableQty = cur.AvailableQty
		out = append(out, *cur)
	}
	sort.Slice(out, func(i, j int) bool {
		if c := strings.Compare(out[i].WarehouseID.String(), out[j].WarehouseID.String()); c != 0 {
			return c < 0
		}
		return strings.Compare(out[i].ItemID.String(), out[j].ItemID.String()) < 0
	})
	return out, nil
}

// CheckFrozen 校验目标维度是否处于盘点冻结状态。
func (s *Service) CheckFrozen(txCtx context.Context, whID, itemID, locID uuid.UUID) error {
	var count int64
	err := pgdb.DB(txCtx).Model(&model.InvFreeze{}).
		Where(
			"warehouse_id = ? AND (item_id = ? OR item_id = ?) AND (location_id = ? OR location_id = ?)",
			whID, invapi.ZeroUUID, itemID, invapi.ZeroUUID, locID,
		).Count(&count).Error
	if err != nil {
		return httpx.Internal("校验盘点冻结状态失败", err)
	}
	if count > 0 {
		return httpx.Conflict("当前库存维度正在盘点冻结中，禁止出入库")
	}
	return nil
}

// Freeze 写入盘点冻结记录。
func (s *Service) Freeze(txCtx context.Context, planID uuid.UUID, items []invapi.FreezeTarget) error {
	if planID == uuid.Nil {
		return httpx.BadRequest("盘点方案 ID 不能为空")
	}
	if len(items) == 0 {
		return nil
	}

	var createdBy *uuid.UUID
	if id, ok := auth.FromCtx(txCtx); ok {
		uid := id.UserID
		createdBy = &uid
	}
	now := time.Now()

	seen := make(map[invapi.FreezeTarget]struct{}, len(items))
	rows := make([]model.InvFreeze, 0, len(items))
	for _, it := range items {
		if it.WarehouseID == uuid.Nil {
			return httpx.BadRequest("冻结目标仓库不能为空")
		}
		if _, ok := seen[it]; ok {
			continue
		}
		seen[it] = struct{}{}
		rows = append(rows, model.InvFreeze{
			ID:          pgdb.NewID(),
			PlanID:      planID,
			WarehouseID: it.WarehouseID,
			LocationID:  it.LocationID,
			ItemID:      it.ItemID,
			CreatedBy:   createdBy,
			CreatedAt:   now,
		})
	}
	if err := pgdb.DB(txCtx).Create(&rows).Error; err != nil {
		return httpx.Internal("写入库存冻结记录失败", err)
	}
	return nil
}

// Unfreeze 解除指定盘点方案的全部冻结记录。
func (s *Service) Unfreeze(txCtx context.Context, planID uuid.UUID) error {
	if planID == uuid.Nil {
		return httpx.BadRequest("盘点方案 ID 不能为空")
	}
	if err := pgdb.DB(txCtx).Where("plan_id = ?", planID).Delete(&model.InvFreeze{}).Error; err != nil {
		return httpx.Internal("解除库存冻结失败", err)
	}
	return nil
}

// GetAvgCost 获取物料当前移动加权平均成本（无库存时回退最近均价或参考成本）。
func (s *Service) GetAvgCost(ctx context.Context, whID, itemID uuid.UUID) (decimal.Decimal, error) {
	costScope := invapi.CostScopeTenant
	if s.bill != nil {
		if v, err := s.bill.GetParam(ctx, "inv.cost.scope"); err == nil && strings.TrimSpace(v) != "" {
			costScope = strings.TrimSpace(v)
		}
	}
	scopeID := ResolveCostScopeID(costScope, whID)

	var cost model.InvCost
	err := pgdb.DB(ctx).Where("scope_id = ? AND item_id = ?", scopeID, itemID).First(&cost).Error
	if err == nil {
		if cost.Qty.IsPositive() {
			return money.RoundPrice(cost.Amount.Div(cost.Qty)), nil
		}
		if cost.LastUnitCost.IsPositive() {
			return cost.LastUnitCost, nil
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return decimal.Zero, httpx.Internal("查询物料均价失败", err)
	}

	// 回退物料主档标准成本 / 参考采购价
	if s.mdm != nil {
		items, err := s.mdm.GetItems(ctx, []uuid.UUID{itemID})
		if err == nil {
			if it, ok := items[itemID]; ok {
				if it.StdCost.IsPositive() {
					return it.StdCost, nil
				}
				return it.RefPurPrice, nil
			}
		}
	}
	return decimal.Zero, nil
}

// --- 内部加锁与辅助函数 ---

func (s *Service) lockStocks(db *gorm.DB, sortedKeys []invapi.DimKey) (map[invapi.DimKey]*model.InvStock, error) {
	result := make(map[invapi.DimKey]*model.InvStock, len(sortedKeys))
	now := time.Now()
	for _, dk := range sortedKeys {
		// 先确保行存在（ON CONFLICT DO NOTHING），再按字典序加行锁 FOR UPDATE
		seed := model.InvStock{
			ID:           pgdb.NewID(),
			WarehouseID:  dk.WarehouseID,
			LocationID:   dk.LocationID,
			ItemID:       dk.ItemID,
			BatchID:      dk.BatchID,
			StockStatus:  dk.StockStatus,
			OnHandQty:    decimal.Zero,
			ReservedQty:  decimal.Zero,
			InTransitQty: decimal.Zero,
			Version:      1,
			UpdatedAt:    now,
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return nil, httpx.Internal("初始化库存维度行失败", err)
		}

		var st model.InvStock
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where(
			"warehouse_id = ? AND location_id = ? AND item_id = ? AND batch_id = ? AND stock_status = ?",
			dk.WarehouseID, dk.LocationID, dk.ItemID, dk.BatchID, dk.StockStatus,
		).First(&st).Error; err != nil {
			return nil, httpx.Internal("锁定库存维度行失败", err)
		}
		result[dk] = &st
	}
	return result, nil
}

func (s *Service) lockCosts(db *gorm.DB, sortedKeys []CostKey) (map[CostKey]*model.InvCost, error) {
	result := make(map[CostKey]*model.InvCost, len(sortedKeys))
	now := time.Now()
	for _, ck := range sortedKeys {
		seed := model.InvCost{
			ID:           pgdb.NewID(),
			ScopeID:      ck.ScopeID,
			ItemID:       ck.ItemID,
			Qty:          decimal.Zero,
			Amount:       decimal.Zero,
			LastUnitCost: decimal.Zero,
			Version:      1,
			UpdatedAt:    now,
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return nil, httpx.Internal("初始化成本核算行失败", err)
		}

		var c model.InvCost
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where(
			"scope_id = ? AND item_id = ?",
			ck.ScopeID, ck.ItemID,
		).First(&c).Error; err != nil {
			return nil, httpx.Internal("锁定成本核算行失败", err)
		}
		result[ck] = &c
	}
	return result, nil
}

func (s *Service) saveLockedStocks(db *gorm.DB, stockMap map[invapi.DimKey]*model.InvStock, now time.Time) error {
	for _, st := range stockMap {
		if err := db.Model(&model.InvStock{}).Where("id = ?", st.ID).Updates(map[string]any{
			"on_hand_qty":    st.OnHandQty,
			"reserved_qty":   st.ReservedQty,
			"in_transit_qty": st.InTransitQty,
			"version":        gorm.Expr("version + 1"),
			"updated_at":     now,
		}).Error; err != nil {
			return httpx.Internal("更新实时库存失败", err)
		}
	}
	return nil
}

func (s *Service) saveLockedCosts(db *gorm.DB, costMap map[CostKey]*model.InvCost, now time.Time) error {
	for _, c := range costMap {
		if err := db.Model(&model.InvCost{}).Where("id = ?", c.ID).Updates(map[string]any{
			"qty":                     c.Qty,
			"amount":                  c.Amount,
			"tax_amount":              c.TaxAmount,
			"amount_with_tax":         c.AmountWithTax,
			"last_unit_cost":          c.LastUnitCost,
			"last_unit_cost_with_tax": c.LastUnitCostWithTax,
			"version":                 gorm.Expr("version + 1"),
			"updated_at":              now,
		}).Error; err != nil {
			return httpx.Internal("更新成本余额失败", err)
		}
	}
	return nil
}

// resolveOutLocationForLine 在出库单据未显式指定库位时，优先从本单待核销预留匹配库位，否则回退仓库内有可用现存量的库位。
func (s *Service) resolveOutLocationForLine(db *gorm.DB, ln *invapi.PostLine) error {
	if ln.Direction != invapi.DirectionOut || ln.LocationID != invapi.ZeroUUID {
		return nil
	}
	if ln.ReserveBillType != "" && ln.ReserveBillID != uuid.Nil {
		q := db.Where(
			"bill_type = ? AND bill_id = ? AND warehouse_id = ? AND item_id = ? AND status IN ?",
			ln.ReserveBillType, ln.ReserveBillID, ln.WarehouseID, ln.ItemID,
			[]string{invapi.ReserveStatusActive, invapi.ReserveStatusPartial},
		)
		if ln.ReserveLineID != uuid.Nil {
			q = q.Where("bill_line_id = ?", ln.ReserveLineID)
		}
		if ln.BatchID != invapi.ZeroUUID {
			q = q.Where("batch_id = ?", ln.BatchID)
		}
		var res model.InvReserve
		if err := q.Order("(qty - consumed_qty - released_qty) DESC, created_at ASC, id ASC").First(&res).Error; err == nil {
			ln.LocationID = res.LocationID
			if ln.BatchID == invapi.ZeroUUID && res.BatchID != invapi.ZeroUUID {
				ln.BatchID = res.BatchID
			}
			return nil
		}
	}

	var zeroStock model.InvStock
	err := db.Where(
		"warehouse_id = ? AND location_id = ? AND item_id = ? AND batch_id = ? AND stock_status = ?",
		ln.WarehouseID, invapi.ZeroUUID, ln.ItemID, ln.BatchID, ln.StockStatus,
	).First(&zeroStock).Error
	if err == nil && zeroStock.OnHandQty.GreaterThanOrEqual(ln.Qty) {
		return nil
	}

	q := db.Where(
		"warehouse_id = ? AND item_id = ? AND stock_status = ? AND on_hand_qty > 0",
		ln.WarehouseID, ln.ItemID, ln.StockStatus,
	)
	if ln.BatchID != invapi.ZeroUUID {
		q = q.Where("batch_id = ?", ln.BatchID)
	}
	var st model.InvStock
	if err := q.Order("(on_hand_qty - reserved_qty) DESC, on_hand_qty DESC, location_id ASC").First(&st).Error; err == nil {
		ln.LocationID = st.LocationID
		if ln.BatchID == invapi.ZeroUUID && st.BatchID != invapi.ZeroUUID {
			ln.BatchID = st.BatchID
		}
	}
	return nil
}

func (s *Service) resolveBatchForLine(txCtx context.Context, db *gorm.DB, ln *invapi.PostLine, item mdmapi.ItemInfo, billDate time.Time) error {
	batchNo := strings.TrimSpace(ln.BatchNo)
	if item.TrackMode == mdmapi.TrackModeBatch && ln.BatchID == invapi.ZeroUUID && batchNo == "" {
		return httpx.BadRequest("批次管理物料必须指定批次号或批次 ID")
	}

	var batch model.InvBatch
	var hasBatch bool

	if ln.BatchID != invapi.ZeroUUID {
		if err := db.Where("id = ?", ln.BatchID).First(&batch).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("指定批次不存在")
			}
			return httpx.Internal("查询批次档案失败", err)
		}
		hasBatch = true
	} else if batchNo != "" {
		err := db.Where("item_id = ? AND batch_no = ?", ln.ItemID, batchNo).First(&batch).Error
		if err == nil {
			ln.BatchID = batch.ID
			hasBatch = true
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			if ln.Direction == invapi.DirectionOut {
				return httpx.NotFound(fmt.Sprintf("出库批次 %s 不存在", batchNo))
			}
			// 入库自动建档
			var createdBy *uuid.UUID
			if id, ok := auth.FromCtx(txCtx); ok {
				uid := id.UserID
				createdBy = &uid
			}
			now := time.Now()
			expiry := ln.ExpiryDate
			if expiry == nil && ln.ProdDate != nil && item.ShelfLifeDays > 0 {
				e := ln.ProdDate.AddDate(0, 0, item.ShelfLifeDays)
				expiry = &e
			}
			if item.EnableExpiry && expiry == nil {
				return httpx.BadRequest(fmt.Sprintf("物料 %s 启用了效期管理，请填写有效期至", item.ItemCode))
			}
			batch = model.InvBatch{
				ID:         pgdb.NewID(),
				ItemID:     ln.ItemID,
				BatchNo:    batchNo,
				ProdDate:   ln.ProdDate,
				ExpiryDate: expiry,
				SupplierID: ln.SupplierID,
				Status:     invapi.BatchStatusNormal,
				CreatedBy:  createdBy,
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			if err := db.Create(&batch).Error; err != nil {
				return httpx.Internal("自动创建批次档案失败", err)
			}
			ln.BatchID = batch.ID
			hasBatch = true
		} else {
			return httpx.Internal("查询批次档案失败", err)
		}
	}

	// 效期与批次状态校验（出库合格品时禁止已过期或冻结批次）
	if hasBatch && ln.Direction == invapi.DirectionOut && ln.StockStatus == invapi.StockStatusNormal {
		if batch.Status == invapi.BatchStatusFrozen {
			return httpx.Conflict(fmt.Sprintf("批次 %s 已冻结，禁止正常出库", batch.BatchNo))
		}
		if batch.Status == invapi.BatchStatusExpired ||
			(item.EnableExpiry && batch.ExpiryDate != nil && batch.ExpiryDate.Before(billDate.Truncate(24*time.Hour))) {
			return httpx.Conflict(fmt.Sprintf("批次 %s 已过期，禁止正常出库", batch.BatchNo))
		}
	}
	return nil
}

func (s *Service) consumeReserves(db *gorm.DB, ln *invapi.PostLine, dk invapi.DimKey) (model.ReserveAllocationList, decimal.Decimal, error) {
	q := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("bill_type = ? AND bill_id = ? AND warehouse_id = ? AND item_id = ? AND status IN ?",
			ln.ReserveBillType, ln.ReserveBillID, dk.WarehouseID, dk.ItemID,
			[]string{invapi.ReserveStatusActive, invapi.ReserveStatusPartial})
	if ln.ReserveLineID != uuid.Nil {
		q = q.Where("bill_line_id = ?", ln.ReserveLineID)
	}
	if dk.LocationID != invapi.ZeroUUID {
		q = q.Where("location_id = ?", dk.LocationID)
	}
	if dk.BatchID != invapi.ZeroUUID {
		q = q.Where("batch_id = ?", dk.BatchID)
	}
	if ln.PlanTrackNo != "" {
		q = q.Where("plan_track_no = ?", ln.PlanTrackNo)
	}

	var reserves []model.InvReserve
	if err := q.Order("created_at ASC, id ASC").Find(&reserves).Error; err != nil {
		return nil, decimal.Zero, httpx.Internal("查询待核销预留失败", err)
	}
	if len(reserves) == 0 {
		return nil, decimal.Zero, nil
	}

	remainingToConsume := ln.Qty
	totalConsumed := decimal.Zero
	now := time.Now()
	allocs := make(model.ReserveAllocationList, 0, len(reserves))

	for i := range reserves {
		if remainingToConsume.LessThanOrEqual(decimal.Zero) {
			break
		}
		r := &reserves[i]
		availRes := r.Qty.Sub(r.ConsumedQty).Sub(r.ReleasedQty)
		if availRes.LessThanOrEqual(decimal.Zero) {
			continue
		}
		take := remainingToConsume
		if availRes.LessThan(take) {
			take = availRes
		}
		r.ConsumedQty = r.ConsumedQty.Add(take)
		r.Status = ComputeReserveStatus(r.Qty, r.ConsumedQty, r.ReleasedQty)
		if err := db.Model(r).Updates(map[string]any{
			"consumed_qty": r.ConsumedQty,
			"status":       r.Status,
			"updated_at":   now,
		}).Error; err != nil {
			return nil, decimal.Zero, httpx.Internal("更新预留核销量失败", err)
		}
		allocs = append(allocs, model.ReserveAllocation{ReserveID: r.ID, Qty: take})
		remainingToConsume = remainingToConsume.Sub(take)
		totalConsumed = totalConsumed.Add(take)
	}
	return allocs, totalConsumed, nil
}

func (s *Service) restoreReserves(db *gorm.DB, allocs model.ReserveAllocationList, now time.Time) (decimal.Decimal, error) {
	if len(allocs) == 0 {
		return decimal.Zero, nil
	}
	ids := make([]uuid.UUID, 0, len(allocs))
	allocMap := make(map[uuid.UUID]decimal.Decimal, len(allocs))
	for _, a := range allocs {
		ids = append(ids, a.ReserveID)
		allocMap[a.ReserveID] = allocMap[a.ReserveID].Add(a.Qty)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })

	var reserves []model.InvReserve
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).Order("id ASC").Find(&reserves).Error; err != nil {
		return decimal.Zero, httpx.Internal("锁定待恢复预留失败", err)
	}

	totalRestored := decimal.Zero
	for i := range reserves {
		r := &reserves[i]
		restoreQty := allocMap[r.ID]
		if restoreQty.GreaterThan(r.ConsumedQty) {
			restoreQty = r.ConsumedQty
		}
		if restoreQty.LessThanOrEqual(decimal.Zero) {
			continue
		}
		r.ConsumedQty = r.ConsumedQty.Sub(restoreQty)
		r.Status = ComputeReserveStatus(r.Qty, r.ConsumedQty, r.ReleasedQty)
		if err := db.Model(r).Updates(map[string]any{
			"consumed_qty": r.ConsumedQty,
			"status":       r.Status,
			"updated_at":   now,
		}).Error; err != nil {
			return decimal.Zero, httpx.Internal("恢复预留记录失败", err)
		}
		totalRestored = totalRestored.Add(restoreQty)
	}
	return totalRestored, nil
}

const (
	serialActionReverseIn  = "reverse_in"
	serialActionReverseOut = "reverse_out"
)

func (s *Service) handleSerialsOnPost(db *gorm.DB, cmd invapi.PostCmd, ln *invapi.PostLine, item mdmapi.ItemInfo, now time.Time, operatorID *uuid.UUID) error {
	rawSerials := ln.SerialNos
	if ln.SerialPoolID != uuid.Nil {
		loaded, err := loadPoolSerialNos(db, ln.SerialPoolID)
		if err != nil {
			return err
		}
		rawSerials = loaded
	}
	if item.TrackMode == mdmapi.TrackModeSerial && len(rawSerials) == 0 {
		return httpx.BadRequest("序列号管理物料必须提供序列号列表")
	}
	if len(rawSerials) == 0 {
		return nil
	}
	expected := decimal.NewFromInt(int64(len(rawSerials)))
	if !ln.Qty.Equal(expected) {
		return httpx.BadRequest(fmt.Sprintf("序列号数量(%d)必须与过账数量(%s)一致", len(rawSerials), ln.Qty.String()))
	}

	// 排序去重，防并发冲突并保证全局加锁顺序一致
	sns := make([]string, 0, len(rawSerials))
	seen := make(map[string]struct{}, len(rawSerials))
	for _, raw := range rawSerials {
		sn := strings.TrimSpace(raw)
		if sn == "" {
			return httpx.BadRequest("序列号不能为空")
		}
		if _, ok := seen[sn]; ok {
			return httpx.BadRequest(fmt.Sprintf("序列号 %s 重复", sn))
		}
		seen[sn] = struct{}{}
		sns = append(sns, sn)
	}
	sort.Strings(sns)

	billID := cmd.BillID

	// 按块批量处理（消灭 N+1 并规避 PostgreSQL 65535 参数上限）
	for start := 0; start < len(sns); start += serialChunkSize {
		end := start + serialChunkSize
		if end > len(sns) {
			end = len(sns)
		}
		chunk := sns[start:end]

		var existing []model.InvSerial
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("serial_no IN ?", chunk).
			Order("serial_no ASC").
			Find(&existing).Error; err != nil {
			return httpx.Internal("批量查询序列号失败", err)
		}
		existMap := make(map[string]model.InvSerial, len(existing))
		for _, ser := range existing {
			existMap[ser.SerialNo] = ser
		}

		chunkTraces := make([]model.InvSerialTrace, 0, len(chunk))

		if ln.Direction == invapi.DirectionIn {
			var diffItemIDs []uuid.UUID
			diffItemSerials := make([]model.InvSerial, 0)
			for _, sn := range chunk {
				ser, ok := existMap[sn]
				if !ok {
					continue
				}
				if ser.Status == invapi.SerialStatusInStock {
					return httpx.Conflict(fmt.Sprintf("序列号 %s 已在库，禁止重复入库", sn))
				}
				if ser.ItemID != ln.ItemID {
					diffItemIDs = append(diffItemIDs, ser.ID)
					diffItemSerials = append(diffItemSerials, ser)
				}
			}
			if len(diffItemIDs) > 0 {
				boundMap, bErr := s.batchCheckSerialBound(db, diffItemIDs)
				if bErr != nil {
					return bErr
				}
				for _, ser := range diffItemSerials {
					if boundMap[ser.ID] {
						return httpx.Conflict(fmt.Sprintf("序列号 %s 归属物料不一致", ser.SerialNo))
					}
				}
			}

			toCreate := make([]model.InvSerial, 0, len(chunk))
			toUpdateIDs := make([]uuid.UUID, 0, len(existing))

			for _, sn := range chunk {
				if ser, ok := existMap[sn]; ok {
					toUpdateIDs = append(toUpdateIDs, ser.ID)
					chunkTraces = append(chunkTraces, model.InvSerialTrace{
						ID:          pgdb.NewID(),
						SerialID:    ser.ID,
						SerialNo:    sn,
						ItemID:      ln.ItemID,
						WarehouseID: ln.WarehouseID,
						LocationID:  ln.LocationID,
						BillType:    cmd.BillType,
						BillID:      cmd.BillID,
						BillNo:      cmd.BillNo,
						Action:      ln.Direction,
						OccurredAt:  now,
						OperatorID:  operatorID,
					})
				} else {
					newID := pgdb.NewID()
					toCreate = append(toCreate, model.InvSerial{
						ID:           newID,
						SerialNo:     sn,
						ItemID:       ln.ItemID,
						BatchID:      ln.BatchID,
						WarehouseID:  ln.WarehouseID,
						LocationID:   ln.LocationID,
						Status:       invapi.SerialStatusInStock,
						LastBillType: cmd.BillType,
						LastBillID:   &billID,
						LastBillNo:   cmd.BillNo,
						CreatedAt:    now,
						UpdatedAt:    now,
					})
					chunkTraces = append(chunkTraces, model.InvSerialTrace{
						ID:          pgdb.NewID(),
						SerialID:    newID,
						SerialNo:    sn,
						ItemID:      ln.ItemID,
						WarehouseID: ln.WarehouseID,
						LocationID:  ln.LocationID,
						BillType:    cmd.BillType,
						BillID:      cmd.BillID,
						BillNo:      cmd.BillNo,
						Action:      ln.Direction,
						OccurredAt:  now,
						OperatorID:  operatorID,
					})
				}
			}

			if len(toUpdateIDs) > 0 {
				if err := db.Model(&model.InvSerial{}).
					Where("id IN ?", toUpdateIDs).
					Updates(map[string]any{
						"item_id":        ln.ItemID,
						"batch_id":       ln.BatchID,
						"warehouse_id":   ln.WarehouseID,
						"location_id":    ln.LocationID,
						"status":         invapi.SerialStatusInStock,
						"last_bill_type": cmd.BillType,
						"last_bill_id":   &billID,
						"last_bill_no":   cmd.BillNo,
						"updated_at":     now,
					}).Error; err != nil {
					return httpx.Internal("批量更新序列号入库状态失败", err)
				}
			}
			if len(toCreate) > 0 {
				if err := db.CreateInBatches(&toCreate, serialChunkSize).Error; err != nil {
					return httpx.Internal("批量创建序列号档案失败", err)
				}
			}
		} else {
			toUpdateIDs := make([]uuid.UUID, 0, len(chunk))
			for _, sn := range chunk {
				ser, ok := existMap[sn]
				if !ok {
					return httpx.NotFound(fmt.Sprintf("序列号 %s 不存在", sn))
				}
				if ser.Status != invapi.SerialStatusInStock {
					return httpx.Conflict(fmt.Sprintf("序列号 %s 当前不在库，禁止出库", sn))
				}
				if ser.WarehouseID != ln.WarehouseID || ser.ItemID != ln.ItemID {
					return httpx.Conflict(fmt.Sprintf("序列号 %s 所在仓库或物料不匹配", sn))
				}
				toUpdateIDs = append(toUpdateIDs, ser.ID)
				chunkTraces = append(chunkTraces, model.InvSerialTrace{
					ID:          pgdb.NewID(),
					SerialID:    ser.ID,
					SerialNo:    sn,
					ItemID:      ln.ItemID,
					WarehouseID: ln.WarehouseID,
					LocationID:  ln.LocationID,
					BillType:    cmd.BillType,
					BillID:      cmd.BillID,
					BillNo:      cmd.BillNo,
					Action:      ln.Direction,
					OccurredAt:  now,
					OperatorID:  operatorID,
				})
			}
			if len(toUpdateIDs) > 0 {
				if err := db.Model(&model.InvSerial{}).
					Where("id IN ?", toUpdateIDs).
					Updates(map[string]any{
						"status":         invapi.SerialStatusOutStock,
						"last_bill_type": cmd.BillType,
						"last_bill_id":   &billID,
						"last_bill_no":   cmd.BillNo,
						"updated_at":     now,
					}).Error; err != nil {
					return httpx.Internal("批量更新序列号出库状态失败", err)
				}
			}
		}

		if len(chunkTraces) > 0 {
			if err := db.CreateInBatches(&chunkTraces, serialChunkSize).Error; err != nil {
				return httpx.Internal("批量写入序列号追踪流水失败", err)
			}
		}
	}
	return nil
}

// batchCheckSerialBound 批量聚合检查序列号是否存在未被反审核抵消的有效流水绑定。
func (s *Service) batchCheckSerialBound(db *gorm.DB, serialIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool, len(serialIDs))
	if len(serialIDs) == 0 {
		return result, nil
	}
	type aggRow struct {
		SerialID uuid.UUID `gorm:"column:serial_id"`
		Action   string    `gorm:"column:action"`
		Cnt      int       `gorm:"column:cnt"`
	}
	type counts struct {
		total  int
		in     int
		revIn  int
		out    int
		revOut int
	}
	byID := make(map[uuid.UUID]*counts, len(serialIDs))

	for start := 0; start < len(serialIDs); start += serialChunkSize {
		end := start + serialChunkSize
		if end > len(serialIDs) {
			end = len(serialIDs)
		}
		var rows []aggRow
		if err := db.Model(&model.InvSerialTrace{}).
			Select("serial_id, action, COUNT(*) AS cnt").
			Where("serial_id IN ?", serialIDs[start:end]).
			Group("serial_id, action").
			Scan(&rows).Error; err != nil {
			return nil, httpx.Internal("批量查询序列号追踪流水失败", err)
		}
		for _, r := range rows {
			c := byID[r.SerialID]
			if c == nil {
				c = &counts{}
				byID[r.SerialID] = c
			}
			c.total += r.Cnt
			switch r.Action {
			case invapi.DirectionIn:
				c.in += r.Cnt
			case serialActionReverseIn:
				c.revIn += r.Cnt
			case invapi.DirectionOut:
				c.out += r.Cnt
			case serialActionReverseOut:
				c.revOut += r.Cnt
			}
		}
	}

	for _, id := range serialIDs {
		c := byID[id]
		if c == nil || c.total == 0 {
			result[id] = true
			continue
		}
		result[id] = c.in > c.revIn || c.out > c.revOut
	}
	return result, nil
}

// serialTracesHaveActiveBinding 判断序列号是否存在未被反审核抵消的有效流水绑定；
// 仅当全部入/出库记录均已被对应反审核冲销时返回 false，允许重新入库改绑其他物料。
func serialTracesHaveActiveBinding(traces []model.InvSerialTrace) bool {
	if len(traces) == 0 {
		return true
	}
	var inCount, revInCount, outCount, revOutCount int
	for _, tr := range traces {
		switch tr.Action {
		case invapi.DirectionIn:
			inCount++
		case serialActionReverseIn:
			revInCount++
		case invapi.DirectionOut:
			outCount++
		case serialActionReverseOut:
			revOutCount++
		}
	}
	return inCount > revInCount || outCount > revOutCount
}

type serialTraceMatchKey struct {
	action      string
	warehouseID uuid.UUID
	locationID  uuid.UUID
	itemID      uuid.UUID
	occurredUs  int64
}

type serialReversalTarget struct {
	trace    model.InvSerialTrace
	batchID  uuid.UUID
	hasBatch bool
}

func selectSerialTracesToReverse(originals []model.InvLedger, billTraces []model.InvSerialTrace) []serialReversalTarget {
	if len(originals) == 0 || len(billTraces) == 0 {
		return nil
	}

	type origMatchInfo struct {
		batchID      uuid.UUID
		multiBatches bool
	}
	origInfo := make(map[serialTraceMatchKey]*origMatchInfo, len(originals))
	for _, orig := range originals {
		k := serialTraceMatchKey{
			action:      orig.Direction,
			warehouseID: orig.WarehouseID,
			locationID:  orig.LocationID,
			itemID:      orig.ItemID,
			occurredUs:  orig.PostedAt.UnixMicro(),
		}
		if info, ok := origInfo[k]; ok {
			if info.batchID != orig.BatchID {
				info.multiBatches = true
			}
		} else {
			origInfo[k] = &origMatchInfo{batchID: orig.BatchID}
		}
	}

	type serialActionKey struct {
		serialID uuid.UUID
		action   string
	}
	netCount := make(map[serialActionKey]int)
	for _, tr := range billTraces {
		switch tr.Action {
		case invapi.DirectionIn:
			netCount[serialActionKey{tr.SerialID, invapi.DirectionIn}]++
		case serialActionReverseIn:
			netCount[serialActionKey{tr.SerialID, invapi.DirectionIn}]--
		case invapi.DirectionOut:
			netCount[serialActionKey{tr.SerialID, invapi.DirectionOut}]++
		case serialActionReverseOut:
			netCount[serialActionKey{tr.SerialID, invapi.DirectionOut}]--
		}
	}

	targets := make([]serialReversalTarget, 0)
	for i := len(billTraces) - 1; i >= 0; i-- {
		tr := billTraces[i]
		if tr.Action != invapi.DirectionIn && tr.Action != invapi.DirectionOut {
			continue
		}
		k := serialTraceMatchKey{
			action:      tr.Action,
			warehouseID: tr.WarehouseID,
			locationID:  tr.LocationID,
			itemID:      tr.ItemID,
			occurredUs:  tr.OccurredAt.UnixMicro(),
		}
		info, ok := origInfo[k]
		if !ok {
			continue
		}
		sk := serialActionKey{serialID: tr.SerialID, action: tr.Action}
		if netCount[sk] <= 0 {
			continue
		}
		netCount[sk]--
		targets = append(targets, serialReversalTarget{
			trace:    tr,
			batchID:  info.batchID,
			hasBatch: !info.multiBatches,
		})
	}
	return targets
}

func (s *Service) reverseSerials(db *gorm.DB, originals []model.InvLedger, now time.Time, operatorID *uuid.UUID) error {
	if len(originals) == 0 {
		return nil
	}
	billType := originals[0].BillType
	billID := originals[0].BillID
	billNo := originals[0].BillNo

	var billTraces []model.InvSerialTrace
	if err := db.Where("bill_type = ? AND bill_id = ?", billType, billID).
		Order("occurred_at ASC, id ASC").
		Find(&billTraces).Error; err != nil {
		return httpx.Internal("查询序列号追踪流水失败", err)
	}
	targets := selectSerialTracesToReverse(originals, billTraces)
	if len(targets) == 0 {
		return nil
	}

	sort.Slice(targets, func(i, j int) bool {
		if targets[i].trace.SerialNo != targets[j].trace.SerialNo {
			return targets[i].trace.SerialNo < targets[j].trace.SerialNo
		}
		if !targets[i].trace.OccurredAt.Equal(targets[j].trace.OccurredAt) {
			return targets[i].trace.OccurredAt.Before(targets[j].trace.OccurredAt)
		}
		return targets[i].trace.ID.String() < targets[j].trace.ID.String()
	})

	type revOutGroupKey struct {
		warehouseID uuid.UUID
		locationID  uuid.UUID
		hasBatch    bool
		batchID     uuid.UUID
	}

	for start := 0; start < len(targets); start += serialChunkSize {
		end := start + serialChunkSize
		if end > len(targets) {
			end = len(targets)
		}
		chunk := targets[start:end]

		idSet := make([]uuid.UUID, 0, len(chunk))
		seenID := make(map[uuid.UUID]struct{}, len(chunk))
		for _, tgt := range chunk {
			if _, ok := seenID[tgt.trace.SerialID]; !ok {
				seenID[tgt.trace.SerialID] = struct{}{}
				idSet = append(idSet, tgt.trace.SerialID)
			}
		}

		var serials []model.InvSerial
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id IN ?", idSet).
			Order("serial_no ASC").
			Find(&serials).Error; err != nil {
			return httpx.Internal("批量查询序列号档案失败", err)
		}
		byID := make(map[uuid.UUID]model.InvSerial, len(serials))
		byNo := make(map[string]model.InvSerial, len(serials))
		for _, ser := range serials {
			byID[ser.ID] = ser
			byNo[ser.SerialNo] = ser
		}

		// 兼容极少数按 serial_id 未命中的历史数据，按 serial_no 批量补查一次
		var missingNos []string
		for _, tgt := range chunk {
			if _, ok := byID[tgt.trace.SerialID]; !ok {
				missingNos = append(missingNos, tgt.trace.SerialNo)
			}
		}
		if len(missingNos) > 0 {
			var fallback []model.InvSerial
			if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("serial_no IN ?", missingNos).
				Order("serial_no ASC").
				Find(&fallback).Error; err != nil {
				return httpx.Internal("按编码补查序列号档案失败", err)
			}
			for _, ser := range fallback {
				byID[ser.ID] = ser
				byNo[ser.SerialNo] = ser
			}
		}

		revInIDs := make([]uuid.UUID, 0)
		revOutGroups := make(map[revOutGroupKey][]uuid.UUID)
		revTraces := make([]model.InvSerialTrace, 0, len(chunk))

		for _, tgt := range chunk {
			tr := tgt.trace
			ser, ok := byID[tr.SerialID]
			if !ok {
				ser, ok = byNo[tr.SerialNo]
			}
			if !ok {
				return httpx.NotFound(fmt.Sprintf("序列号 %s 档案不存在，无法反审核冲销", tr.SerialNo))
			}

			var revAction string
			if tr.Action == invapi.DirectionIn {
				if ser.Status != invapi.SerialStatusInStock {
					return httpx.Conflict(fmt.Sprintf("序列号 %s 当前不在库，禁止反审核冲销", ser.SerialNo))
				}
				if ser.WarehouseID != tr.WarehouseID || ser.LocationID != tr.LocationID {
					return httpx.Conflict(fmt.Sprintf("序列号 %s 已不在原入库仓库/库位，禁止反审核冲销", ser.SerialNo))
				}
				revAction = serialActionReverseIn
				revInIDs = append(revInIDs, ser.ID)
			} else {
				if ser.Status != invapi.SerialStatusOutStock {
					return httpx.Conflict(fmt.Sprintf("序列号 %s 当前已重新在库，禁止反审核冲销出库", ser.SerialNo))
				}
				revAction = serialActionReverseOut
				gk := revOutGroupKey{
					warehouseID: tr.WarehouseID,
					locationID:  tr.LocationID,
					hasBatch:    tgt.hasBatch,
					batchID:     tgt.batchID,
				}
				revOutGroups[gk] = append(revOutGroups[gk], ser.ID)
			}

			revTraces = append(revTraces, model.InvSerialTrace{
				ID:          pgdb.NewID(),
				SerialID:    ser.ID,
				SerialNo:    ser.SerialNo,
				ItemID:      tr.ItemID,
				WarehouseID: tr.WarehouseID,
				LocationID:  tr.LocationID,
				BillType:    billType,
				BillID:      billID,
				BillNo:      billNo,
				Action:      revAction,
				OccurredAt:  now,
				OperatorID:  operatorID,
			})
		}

		if len(revInIDs) > 0 {
			if err := db.Model(&model.InvSerial{}).
				Where("id IN ?", revInIDs).
				Updates(map[string]any{
					"status":         invapi.SerialStatusOutStock,
					"last_bill_type": billType,
					"last_bill_id":   &billID,
					"last_bill_no":   billNo,
					"updated_at":     now,
				}).Error; err != nil {
				return httpx.Internal("批量冲销更新入库序列号状态失败", err)
			}
		}

		for gk, ids := range revOutGroups {
			updates := map[string]any{
				"status":         invapi.SerialStatusInStock,
				"warehouse_id":   gk.warehouseID,
				"location_id":    gk.locationID,
				"last_bill_type": billType,
				"last_bill_id":   &billID,
				"last_bill_no":   billNo,
				"updated_at":     now,
			}
			if gk.hasBatch {
				updates["batch_id"] = gk.batchID
			}
			if err := db.Model(&model.InvSerial{}).
				Where("id IN ?", ids).
				Updates(updates).Error; err != nil {
				return httpx.Internal("批量冲销更新出库序列号状态失败", err)
			}
		}

		if len(revTraces) > 0 {
			if err := db.CreateInBatches(&revTraces, serialChunkSize).Error; err != nil {
				return httpx.Internal("批量写入序列号冲销追踪流水失败", err)
			}
		}
	}
	return nil
}

func generateLedgerNo(t time.Time, id uuid.UUID) string {
	// 格式：LDG + yyyyMMddHHmmss + 8位UUID尾段（保证租户内全局唯一）
	raw := strings.ReplaceAll(id.String(), "-", "")
	return "LDG" + t.Format("20060102150405") + strings.ToUpper(raw[len(raw)-8:])
}

func ledgerToResult(l model.InvLedger) invapi.LedgerResult {
	return invapi.LedgerResult{
		LedgerID:    l.ID,
		LedgerNo:    l.LedgerNo,
		BillLineID:  l.BillLineID,
		Direction:   l.Direction,
		WarehouseID: l.WarehouseID,
		LocationID:  l.LocationID,
		ItemID:      l.ItemID,
		BatchID:     l.BatchID,
		StockStatus: l.StockStatus,
		Qty:         l.Qty,
		BeforeQty:   l.BeforeQty,
		AfterQty:    l.AfterQty,
		UnitCost:        l.UnitCost,
		Amount:          l.Amount,
		TaxRate:         l.TaxRate,
		UnitCostWithTax: l.UnitCostWithTax,
		TaxAmount:       l.TaxAmount,
		AmountWithTax:   l.AmountWithTax,
		CostMethod:      l.CostMethod,
		ReversalOf:  l.ReversalOf,
		PostedAt:    l.PostedAt,
	}
}

func ledgersToResults(list []model.InvLedger) []invapi.LedgerResult {
	out := make([]invapi.LedgerResult, 0, len(list))
	for _, l := range list {
		out = append(out, ledgerToResult(l))
	}
	return out
}
