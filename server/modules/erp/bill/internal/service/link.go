package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/bill/internal/types"
	"base-admin/modules/erp/bill/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// RegisterSource 注册上游单据反写与摘要提供者。
func (s *Service) RegisterSource(bt string, provider api.SourceProvider) {
	if strings.TrimSpace(bt) == "" || provider == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sources[bt] = provider
}

func (s *Service) getSource(bt string) (api.SourceProvider, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.sources[bt]
	return p, ok
}

// RegisterDetailProvider 注册单据追溯速览提供者（按需懒加载概览与前 N 行明细）。
func (s *Service) RegisterDetailProvider(bt string, provider api.DetailProvider) {
	bt = strings.TrimSpace(bt)
	if bt == "" || provider == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detailProviders[bt] = provider
}

func (s *Service) getDetailProvider(bt string) (api.DetailProvider, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.detailProviders[bt]
	return p, ok
}

// RegisterUnlinkHook 注册下游单据作废/删除解绑回调（在 UnlinkTarget 同事务内触发）。
func (s *Service) RegisterUnlinkHook(tgtType string, hook api.UnlinkHook) {
	bt := strings.TrimSpace(tgtType)
	if bt == "" || hook == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unlinkHooks[bt] = append(s.unlinkHooks[bt], hook)
}

func (s *Service) getUnlinkHooks(tgtType string) []api.UnlinkHook {
	s.mu.RLock()
	defer s.mu.RUnlock()
	hooks := s.unlinkHooks[tgtType]
	if len(hooks) == 0 {
		return nil
	}
	out := make([]api.UnlinkHook, len(hooks))
	copy(out, hooks)
	return out
}

// sourceLabel 返回上游单据的可读标识（优先单号，取不到退回单据类型名），用于超额报错定位。
func (s *Service) sourceLabel(ctx context.Context, srcType string, srcID uuid.UUID) string {
	if prov, ok := s.getSource(srcType); ok && srcID != uuid.Nil {
		if sum, err := prov.Summary(ctx, srcID); err == nil && sum != nil && sum.BillNo != "" {
			return sum.BillNo
		}
	}
	if meta, ok := billtype.Lookup(srcType); ok && meta.Name != "" {
		return meta.Name
	}
	return srcType
}

// CheckOverTolerance 纯函数：校验新已关联量是否超过上游行数量 × (1 + 容差%/100)。
func CheckOverTolerance(lineQty, newLinkedQty, tolerancePct decimal.Decimal) (allowedMax decimal.Decimal, exceeded bool) {
	factor := decimal.NewFromInt(1).Add(tolerancePct.Div(decimal.NewFromInt(100)))
	allowedMax = lineQty.Mul(factor)
	return allowedMax, newLinkedQty.GreaterThan(allowedMax)
}

type linkSrcKey struct {
	srcType string
	lineID  uuid.UUID
}

type ruleLookupKey struct {
	ruleCode string
	srcType  string
	tgtType  string
}

type linkSrcDocKey struct {
	srcType string
	srcID   uuid.UUID
}

func coreConvertRuleCodes() []string {
	codes := make([]string, 0, len(coreConvertRuleCaps))
	for code := range coreConvertRuleCaps {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func normalizeCoreConvertRule(r *model.BillConvertRule) *model.BillConvertRule {
	if r == nil {
		return nil
	}
	cap, ok := coreConvertRuleCaps[r.RuleCode]
	if !ok {
		return nil
	}
	out := *r
	out.RequireSrcApproved = true
	if !cap.canDisable {
		out.Enabled = true
	}
	if !cap.allowMerge {
		out.MergePolicy = "none"
	}
	if !cap.allowSplit {
		out.SplitPolicy = "none"
	}
	if !cap.allowTolerance {
		out.OverTolerance = decimal.Zero
	}
	return &out
}

func allowsPushTolerance(ruleCode, srcType, tgtType string) bool {
	if code := strings.TrimSpace(ruleCode); code != "" {
		return coreConvertRuleCaps[code].allowTolerance
	}
	for _, r := range BuiltinConvertRules() {
		if r.SrcType == srcType && r.TgtType == tgtType {
			return coreConvertRuleCaps[r.RuleCode].allowTolerance
		}
	}
	return false
}

func (s *Service) resolveConvertRuleModel(ctx context.Context, ruleCode, srcType, tgtType string) (*model.BillConvertRule, error) {
	db := pgdb.DB(ctx)
	if db == nil {
		return nil, nil
	}
	var r model.BillConvertRule
	if code := strings.TrimSpace(ruleCode); code != "" {
		if _, isCore := coreConvertRuleCaps[code]; !isCore {
			return nil, nil
		}
		err := db.Where("rule_code = ?", code).First(&r).Error
		if err == nil {
			return normalizeCoreConvertRule(&r), nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	if srcType != "" && tgtType != "" {
		err := db.Where("src_type = ? AND tgt_type = ? AND rule_code IN ?", srcType, tgtType, coreConvertRuleCodes()).
			Order("rule_code ASC").First(&r).Error
		if err == nil {
			return normalizeCoreConvertRule(&r), nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return nil, nil
}

// ResolveConvertRule 按 ruleCode 优先、其次 (srcType, tgtType) 解析单据转换规则（未配置返回 nil, nil）。
func (s *Service) ResolveConvertRule(ctx context.Context, ruleCode, srcType, tgtType string) (*api.ConvertRuleInfo, error) {
	r, err := s.resolveConvertRuleModel(ctx, ruleCode, srcType, tgtType)
	if err != nil || r == nil {
		return nil, err
	}
	return &api.ConvertRuleInfo{
		RuleCode:           r.RuleCode,
		Name:               r.Name,
		SrcType:            r.SrcType,
		TgtType:            r.TgtType,
		Enabled:            r.Enabled,
		MergePolicy:        r.MergePolicy,
		SplitPolicy:        r.SplitPolicy,
		OverTolerance:      r.OverTolerance,
		RequireSrcApproved: r.RequireSrcApproved,
	}, nil
}

// ResolvePushTolerance 解析下推超额容差百分比（仅对开放容差的规则生效，其余固定返回 0）。
func (s *Service) ResolvePushTolerance(ctx context.Context, ruleCode, srcType, tgtType string) decimal.Decimal {
	if !allowsPushTolerance(ruleCode, srcType, tgtType) {
		return decimal.Zero
	}
	if r, err := s.resolveConvertRuleModel(ctx, ruleCode, srcType, tgtType); err == nil && r != nil {
		return r.OverTolerance
	}
	return s.GetDecimal(ctx, "bill.push.over_tolerance", decimal.Zero)
}

func validateConvertRuleSource(rule *model.BillConvertRule, srcDocStatus, srcLabel string) error {
	if rule != nil && !rule.Enabled {
		return httpx.BadRequest(fmt.Sprintf("单据转换规则「%s(%s)」已停用，禁止关联或下推", rule.Name, rule.RuleCode))
	}
	requireApproved := true
	if rule != nil {
		requireApproved = rule.RequireSrcApproved
	}
	if requireApproved && srcDocStatus != "" && srcDocStatus != docstate.Approved {
		if rule != nil {
			return httpx.BadRequest(fmt.Sprintf("上游单据 %s 未审核，根据转换规则「%s」禁止关联或下推", srcLabel, rule.Name))
		}
		return httpx.BadRequest(fmt.Sprintf("上游单据 %s 未审核，禁止关联或下推", srcLabel))
	}
	return nil
}

func (s *Service) validateConvertRulesForLinks(
	ctx context.Context,
	tgtType string,
	links []api.LinkInput,
	ruleCache map[ruleLookupKey]*model.BillConvertRule,
) error {
	if len(links) == 0 {
		return nil
	}
	summaryCache := make(map[linkSrcDocKey]*api.DocSummary)
	for _, nl := range links {
		rk := ruleLookupKey{
			ruleCode: strings.TrimSpace(nl.RuleCode),
			srcType:  nl.SrcType,
			tgtType:  tgtType,
		}
		rule, cached := ruleCache[rk]
		if !cached {
			var err error
			rule, err = s.resolveConvertRuleModel(ctx, rk.ruleCode, rk.srcType, rk.tgtType)
			if err != nil {
				return err
			}
			ruleCache[rk] = rule
		}
		if rule != nil {
			if err := validateConvertRuleSource(rule, "", ""); err != nil {
				return err
			}
		}
		requireApproved := rule == nil || rule.RequireSrcApproved
		if !requireApproved || nl.SrcID == uuid.Nil {
			continue
		}
		prov, hasProv := s.getSource(nl.SrcType)
		if !hasProv {
			continue
		}
		dk := linkSrcDocKey{srcType: nl.SrcType, srcID: nl.SrcID}
		sum, sumCached := summaryCache[dk]
		if !sumCached {
			var err error
			sum, err = prov.Summary(ctx, nl.SrcID)
			if err != nil {
				return err
			}
			summaryCache[dk] = sum
		}
		if sum == nil {
			if rule != nil {
				return httpx.BadRequest(fmt.Sprintf("上游单据不存在，根据转换规则「%s」禁止关联或下推", rule.Name))
			}
			return httpx.BadRequest("上游单据不存在，禁止关联或下推")
		}
		label := sum.BillNo
		if label == "" {
			label = s.sourceLabel(ctx, nl.SrcType, nl.SrcID)
		}
		if err := validateConvertRuleSource(rule, sum.DocStatus, label); err != nil {
			return err
		}
	}
	return nil
}

func validateLinkSourceMatch(nl api.LinkInput, info api.SourceLineInfo, srcLabel string) error {
	if nl.SrcID != uuid.Nil && info.SrcID != uuid.Nil && nl.SrcID != info.SrcID {
		return httpx.BadRequest(fmt.Sprintf("上游单据行(行号 %d)与指定的源单据不匹配", info.LineNo))
	}
	if nl.ItemID != uuid.Nil && info.ItemID != uuid.Nil && nl.ItemID != info.ItemID {
		return httpx.BadRequest(fmt.Sprintf("上游单据 %s 第 %d 行物料不一致，关联源单行禁止更换物料", srcLabel, info.LineNo))
	}
	if nl.UnitID != uuid.Nil && info.UnitID != uuid.Nil && nl.UnitID != info.UnitID {
		return httpx.BadRequest(fmt.Sprintf("上游单据 %s 第 %d 行计量单位不一致，关联源单行禁止更换计量单位", srcLabel, info.LineNo))
	}
	return nil
}

func validateLinkQty(nl api.LinkInput) error {
	if nl.TraceOnly {
		if nl.Qty.IsNegative() {
			return httpx.BadRequest("单据关联数量不能小于 0")
		}
		return nil
	}
	if nl.Qty.LessThanOrEqual(decimal.Zero) {
		return httpx.BadRequest("单据关联数量必须大于 0")
	}
	return nil
}

// Link 在下游单据保存事务内写入/更新行级关系并反写上游 linked_qty 与 executed_qty（严格按 docs/11 §4.3）。
func (s *Service) Link(txCtx context.Context, tgtType string, tgtID uuid.UUID, tgtStatus string, links []api.LinkInput) error {
	if tgtType == "" || tgtID == uuid.Nil {
		return httpx.BadRequest("目标单据类型与 ID 不能为空")
	}
	if tgtStatus == "" {
		tgtStatus = docstate.Draft
	}

	db := pgdb.DB(txCtx)

	// 1. 查出本目标单旧关系（以便一并重算被移除的上游行）
	var oldLinks []model.BillLink
	if err := db.Where("tgt_type = ? AND tgt_id = ?", tgtType, tgtID).Find(&oldLinks).Error; err != nil {
		return err
	}
	if len(oldLinks) == 0 && len(links) == 0 {
		return nil
	}

	// 汇总所有受影响且需计量的上游行（旧 + 新），按 (src_type, src_line_id) 升序排序防死锁；
	// 仅 TraceOnly（count_qty=false）的关系跳过加锁、超额校验与反写。
	affectedMap := make(map[linkSrcKey]struct{}, len(oldLinks)+len(links))
	// countByLine 仅统计“计入型”关系（TraceOnly=false），超额校验只针对这些数量
	countByLine := make(map[linkSrcKey]decimal.Decimal, len(links))
	ruleByLine := make(map[linkSrcKey]string, len(links))

	for _, ol := range oldLinks {
		if ol.CountQty {
			affectedMap[linkSrcKey{ol.SrcType, ol.SrcLineID}] = struct{}{}
		}
	}
	for _, nl := range links {
		if err := validateLinkQty(nl); err != nil {
			return err
		}
		if !nl.TraceOnly {
			k := linkSrcKey{nl.SrcType, nl.SrcLineID}
			affectedMap[k] = struct{}{}
			countByLine[k] = countByLine[k].Add(nl.Qty)
			if nl.RuleCode != "" {
				ruleByLine[k] = nl.RuleCode
			}
		}
	}

	ruleCache := make(map[ruleLookupKey]*model.BillConvertRule)
	if err := s.validateConvertRulesForLinks(txCtx, tgtType, links, ruleCache); err != nil {
		return err
	}

	var srcTypes []string
	var groupedLineIDs map[string][]uuid.UUID
	var lockedInfo map[linkSrcKey]api.SourceLineInfo

	if len(affectedMap) > 0 {
		keys := make([]linkSrcKey, 0, len(affectedMap))
		for k := range affectedMap {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].srcType != keys[j].srcType {
				return keys[i].srcType < keys[j].srcType
			}
			return keys[i].lineID.String() < keys[j].lineID.String()
		})

		// 按 src_type 分组加锁并获取上游行信息
		groupedLineIDs = make(map[string][]uuid.UUID)
		srcTypes = make([]string, 0)
		for _, k := range keys {
			if _, exists := groupedLineIDs[k.srcType]; !exists {
				srcTypes = append(srcTypes, k.srcType)
			}
			groupedLineIDs[k.srcType] = append(groupedLineIDs[k.srcType], k.lineID)
		}
		sort.Strings(srcTypes)

		lockedInfo = make(map[linkSrcKey]api.SourceLineInfo)
		for _, st := range srcTypes {
			if prov, ok := s.getSource(st); ok {
				infos, err := prov.LockLines(txCtx, groupedLineIDs[st])
				if err != nil {
					return err
				}
				for lid, info := range infos {
					lockedInfo[linkSrcKey{st, lid}] = info
				}
			}
		}

		// 读取全局默认容差与涉及的转换规则容差
		globalTol := s.GetDecimal(txCtx, "bill.push.over_tolerance", decimal.Zero)
		getTolerance := func(ruleCode, srcType string, lineOverride *decimal.Decimal) decimal.Decimal {
			if lineOverride != nil {
				return *lineOverride
			}
			if !allowsPushTolerance(ruleCode, srcType, tgtType) {
				return decimal.Zero
			}
			rk := ruleLookupKey{
				ruleCode: strings.TrimSpace(ruleCode),
				srcType:  srcType,
				tgtType:  tgtType,
			}
			if r, ok := ruleCache[rk]; ok && r != nil {
				return r.OverTolerance
			}
			if r, err := s.resolveConvertRuleModel(txCtx, rk.ruleCode, rk.srcType, rk.tgtType); err == nil {
				ruleCache[rk] = r
				if r != nil {
					return r.OverTolerance
				}
			}
			return globalTol
		}

		// 2. 校验新增关联行的关闭状态、源单/物料/单位一致性与超额容差（仅“计入型”关系参与数量校验）
		for _, nl := range links {
			if nl.TraceOnly {
				continue
			}
			info, hasInfo := lockedInfo[linkSrcKey{nl.SrcType, nl.SrcLineID}]
			if !hasInfo {
				continue
			}
			if err := validateLinkSourceMatch(nl, info, s.sourceLabel(txCtx, nl.SrcType, info.SrcID)); err != nil {
				return err
			}
		}

		for _, k := range keys {
			addQty, hasNew := countByLine[k]
			if !hasNew {
				continue
			}
			info, hasInfo := lockedInfo[k]
			if !hasInfo {
				continue
			}
			if info.Closed {
				return httpx.BadRequest(fmt.Sprintf("上游单据行(行号 %d)已关闭，禁止继续下推", info.LineNo))
			}
			// 查询排除本目标单且未作废的已有 linked_qty（仅统计计入型关系）
			var otherSum decimal.Decimal
			err := db.Model(&model.BillLink{}).
				Select("COALESCE(SUM(qty), 0)").
				Where("src_type = ? AND src_line_id = ? AND count_qty AND tgt_status <> ? AND NOT (tgt_type = ? AND tgt_id = ?)",
					k.srcType, k.lineID, docstate.Voided, tgtType, tgtID).
				Scan(&otherSum).Error
			if err != nil {
				return err
			}
			newLinked := otherSum.Add(addQty)
			tol := getTolerance(ruleByLine[k], k.srcType, info.OverTolerance)
			if maxAllowed, exceeded := CheckOverTolerance(info.Qty, newLinked, tol); exceeded {
				avail := maxAllowed.Sub(otherSum)
				if avail.IsNegative() {
					avail = decimal.Zero
				}
				return httpx.BadRequest(fmt.Sprintf("上游单据 %s 第 %d 行超出下推上限：最大可关联 %s，当前剩余可用 %s，本次提交 %s",
					s.sourceLabel(txCtx, k.srcType, info.SrcID), info.LineNo, maxAllowed.String(), avail.String(), addQty.String()))
			}
		}
	}

	// 3. 删除本目标单旧关系，写入新关系
	if err := db.Where("tgt_type = ? AND tgt_id = ?", tgtType, tgtID).Delete(&model.BillLink{}).Error; err != nil {
		return err
	}
	var opID *uuid.UUID
	if id, ok := auth.FromCtx(txCtx); ok {
		u := id.UserID
		opID = &u
	}
	for _, nl := range links {
		row := model.BillLink{
			ID:        pgdb.NewID(),
			SrcType:   nl.SrcType,
			SrcID:     nl.SrcID,
			SrcLineID: nl.SrcLineID,
			TgtType:   tgtType,
			TgtID:     tgtID,
			TgtLineID: nl.TgtLineID,
			Qty:       nl.Qty,
			RuleCode:  nl.RuleCode,
			TgtStatus: tgtStatus,
			CountQty:  !nl.TraceOnly,
			CreatedBy: opID,
		}
		if err := db.Create(&row).Error; err != nil {
			return err
		}
	}

	// 4. 重算并回调所有受影响上游行的 linked_qty 与 executed_qty
	if len(affectedMap) == 0 {
		return nil
	}
	return s.recalcAndWriteback(txCtx, srcTypes, groupedLineIDs, lockedInfo)
}

// UnlinkTarget 下游单据作废或删除时，移除本目标单关系、回退上游 linked_qty / executed_qty，并同步触发解绑回调。
func (s *Service) UnlinkTarget(txCtx context.Context, tgtType string, tgtID uuid.UUID) error {
	hooks := s.getUnlinkHooks(tgtType)
	var removed []api.LinkInput
	if len(hooks) > 0 && tgtType != "" && tgtID != uuid.Nil {
		var oldLinks []model.BillLink
		if err := pgdb.DB(txCtx).Where("tgt_type = ? AND tgt_id = ?", tgtType, tgtID).Find(&oldLinks).Error; err != nil {
			return err
		}
		removed = make([]api.LinkInput, 0, len(oldLinks))
		for _, ol := range oldLinks {
			removed = append(removed, api.LinkInput{
				SrcType:   ol.SrcType,
				SrcID:     ol.SrcID,
				SrcLineID: ol.SrcLineID,
				TgtLineID: ol.TgtLineID,
				Qty:       ol.Qty,
				RuleCode:  ol.RuleCode,
				TraceOnly: !ol.CountQty,
			})
		}
	}
	if err := s.Link(txCtx, tgtType, tgtID, docstate.Voided, nil); err != nil {
		return err
	}
	for _, hook := range hooks {
		if err := hook(txCtx, tgtID, removed); err != nil {
			return err
		}
	}
	return nil
}

// Execute 下游单据审核或反审核时，更新 tgt_status 并按加锁顺序重算反写上游 executed_qty。
func (s *Service) Execute(txCtx context.Context, tgtType string, tgtID uuid.UUID, tgtStatus string) error {
	db := pgdb.DB(txCtx)
	var links []model.BillLink
	if err := db.Where("tgt_type = ? AND tgt_id = ?", tgtType, tgtID).Find(&links).Error; err != nil {
		return err
	}
	if len(links) == 0 {
		return nil
	}

	if err := db.Model(&model.BillLink{}).
		Where("tgt_type = ? AND tgt_id = ?", tgtType, tgtID).
		Update("tgt_status", tgtStatus).Error; err != nil {
		return err
	}

	grouped := make(map[string]map[uuid.UUID]struct{})
	for _, l := range links {
		if !l.CountQty {
			continue
		}
		if _, ok := grouped[l.SrcType]; !ok {
			grouped[l.SrcType] = make(map[uuid.UUID]struct{})
		}
		grouped[l.SrcType][l.SrcLineID] = struct{}{}
	}
	if len(grouped) == 0 {
		return nil
	}

	srcTypes := make([]string, 0, len(grouped))
	groupedIDs := make(map[string][]uuid.UUID, len(grouped))
	for st, set := range grouped {
		srcTypes = append(srcTypes, st)
		ids := make([]uuid.UUID, 0, len(set))
		for id := range set {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
		groupedIDs[st] = ids
	}
	sort.Strings(srcTypes)

	lockedInfo := make(map[linkSrcKey]api.SourceLineInfo)
	for _, st := range srcTypes {
		if prov, ok := s.getSource(st); ok {
			infos, err := prov.LockLines(txCtx, groupedIDs[st])
			if err != nil {
				return err
			}
			for lid, info := range infos {
				lockedInfo[linkSrcKey{st, lid}] = info
			}
		}
	}

	return s.recalcAndWriteback(txCtx, srcTypes, groupedIDs, lockedInfo)
}

func (s *Service) recalcAndWriteback(
	txCtx context.Context,
	srcTypes []string,
	groupedLineIDs map[string][]uuid.UUID,
	lockedInfo map[linkSrcKey]api.SourceLineInfo,
) error {
	db := pgdb.DB(txCtx)
	for _, st := range srcTypes {
		prov, ok := s.getSource(st)
		if !ok {
			continue
		}
		lineIDs := groupedLineIDs[st]
		if len(lineIDs) == 0 {
			continue
		}

		type aggRow struct {
			SrcID       uuid.UUID
			SrcLineID   uuid.UUID
			LinkedQty   decimal.Decimal
			ExecutedQty decimal.Decimal
		}
		var aggs []aggRow
		err := db.Model(&model.BillLink{}).
			Select(`src_id, src_line_id,
				COALESCE(SUM(CASE WHEN tgt_status <> ? THEN qty ELSE 0 END), 0) AS linked_qty,
				COALESCE(SUM(CASE WHEN tgt_status = ? THEN qty ELSE 0 END), 0) AS executed_qty`,
				docstate.Voided, docstate.Approved).
			Where("src_type = ? AND src_line_id IN ? AND count_qty", st, lineIDs).
			Group("src_id, src_line_id").
			Scan(&aggs).Error
		if err != nil {
			return err
		}
		aggMap := make(map[uuid.UUID]aggRow, len(aggs))
		for _, a := range aggs {
			aggMap[a.SrcLineID] = a
		}

		items := make([]api.WritebackItem, 0, len(lineIDs))
		for _, lid := range lineIDs {
			a, found := aggMap[lid]
			srcID := a.SrcID
			if srcID == uuid.Nil {
				if info, ok := lockedInfo[linkSrcKey{st, lid}]; ok {
					srcID = info.SrcID
				}
			}
			item := api.WritebackItem{
				SrcID:       srcID,
				SrcLineID:   lid,
				LinkedQty:   a.LinkedQty,
				ExecutedQty: a.ExecutedQty,
			}
			if !found {
				item.LinkedQty = decimal.Zero
				item.ExecutedQty = decimal.Zero
			}
			items = append(items, item)
		}
		if err := prov.Writeback(txCtx, items); err != nil {
			return err
		}
	}
	return nil
}

// HasActiveDownstream 检查上游单据是否存在仍活跃的下游关联。
// 仅凭 bill_link.tgt_status 不足：下游草稿被软删除后 tgt_status 不会同步置为 voided，
// 必须按目标单据实时状态过滤，避免已删除/已作废的下游单据继续阻止上游反审核/作废。
func (s *Service) HasActiveDownstream(ctx context.Context, srcType string, srcID uuid.UUID) (bool, error) {
	links, _, err := s.listActiveDownstreamLinks(ctx, srcType, []uuid.UUID{srcID})
	if err != nil {
		return false, err
	}
	for _, lk := range links {
		if lk.CountQty {
			return true, nil
		}
	}
	return false, nil
}

// loadActiveSummary 解析单据摘要；若注册了 SourceProvider 且目标已被软删除或已作废，返回 active=false。
func (s *Service) loadActiveSummary(ctx context.Context, bt string, id uuid.UUID, cache map[string]*api.DocSummary) (*api.DocSummary, bool) {
	key := traceNodeKey(bt, id)
	if cached, ok := cache[key]; ok {
		if cached == nil {
			return nil, false
		}
		return cached, cached.DocStatus != docstate.Voided
	}
	prov, ok := s.getSource(bt)
	if !ok {
		return nil, true
	}
	sum, err := prov.Summary(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && sum == nil) {
		cache[key] = nil
		return nil, false
	}
	if err != nil {
		return nil, true
	}
	cache[key] = sum
	return sum, sum.DocStatus != docstate.Voided
}

// listActiveDownstreamLinks 查询并过滤仍活跃的下游 bill_link 记录（排除已删除或已作废的目标单据）。
func (s *Service) listActiveDownstreamLinks(ctx context.Context, srcType string, srcIDs []uuid.UUID, tgtTypes ...string) ([]model.BillLink, map[string]*api.DocSummary, error) {
	srcType = strings.TrimSpace(srcType)
	if srcType == "" || len(srcIDs) == 0 {
		return nil, nil, nil
	}

	uniqueSrc := make([]uuid.UUID, 0, len(srcIDs))
	seenSrc := make(map[uuid.UUID]struct{}, len(srcIDs))
	for _, id := range srcIDs {
		if id == uuid.Nil {
			continue
		}
		if _, dup := seenSrc[id]; dup {
			continue
		}
		seenSrc[id] = struct{}{}
		uniqueSrc = append(uniqueSrc, id)
	}
	if len(uniqueSrc) == 0 {
		return nil, nil, nil
	}

	q := pgdb.DB(ctx).Model(&model.BillLink{}).
		Where("src_type = ? AND src_id IN ? AND tgt_status <> ?", srcType, uniqueSrc, docstate.Voided)

	cleanTypes := make([]string, 0, len(tgtTypes))
	for _, bt := range tgtTypes {
		if v := strings.TrimSpace(bt); v != "" {
			cleanTypes = append(cleanTypes, v)
		}
	}
	if len(cleanTypes) > 0 {
		q = q.Where("tgt_type IN ?", cleanTypes)
	}

	var links []model.BillLink
	if err := q.Order("created_at ASC, id ASC").Find(&links).Error; err != nil {
		return nil, nil, err
	}
	if len(links) == 0 {
		return nil, nil, nil
	}

	summaryCache := make(map[string]*api.DocSummary)
	activeLinks := make([]model.BillLink, 0, len(links))
	for _, l := range links {
		if _, active := s.loadActiveSummary(ctx, l.TgtType, l.TgtID, summaryCache); !active {
			continue
		}
		activeLinks = append(activeLinks, l)
	}
	return activeLinks, summaryCache, nil
}

// ListDownstreamLineLinks 批量查询上游单据的活跃下游行级关联（过滤已删除或已作废目标）。
func (s *Service) ListDownstreamLineLinks(ctx context.Context, srcType string, srcIDs []uuid.UUID, tgtTypes ...string) (map[uuid.UUID][]api.DownstreamLineLink, error) {
	out := make(map[uuid.UUID][]api.DownstreamLineLink)
	links, summaryCache, err := s.listActiveDownstreamLinks(ctx, srcType, srcIDs, tgtTypes...)
	if err != nil || len(links) == 0 {
		return out, err
	}

	for _, l := range links {
		item := api.DownstreamLineLink{
			SrcID:     l.SrcID,
			SrcLineID: l.SrcLineID,
			TgtType:   l.TgtType,
			TgtID:     l.TgtID,
			TgtStatus: l.TgtStatus,
			Qty:       l.Qty,
			RuleCode:  l.RuleCode,
		}
		if sum := summaryCache[traceNodeKey(l.TgtType, l.TgtID)]; sum != nil {
			item.TgtBillNo = sum.BillNo
			item.TgtStatus = sum.DocStatus
		}
		out[l.SrcID] = append(out[l.SrcID], item)
	}
	return out, nil
}

// ListTargetLinks 查询单张目标单据当前在 bill_link 中的全部上游行级关联。
func (s *Service) ListTargetLinks(ctx context.Context, tgtType string, tgtID uuid.UUID) ([]api.TargetLineLink, error) {
	if tgtType == "" || tgtID == uuid.Nil {
		return nil, nil
	}
	var rows []model.BillLink
	if err := pgdb.DB(ctx).
		Where("tgt_type = ? AND tgt_id = ?", tgtType, tgtID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]api.TargetLineLink, 0, len(rows))
	for _, r := range rows {
		out = append(out, api.TargetLineLink{
			SrcType:   r.SrcType,
			SrcID:     r.SrcID,
			SrcLineID: r.SrcLineID,
			TgtLineID: r.TgtLineID,
			Qty:       r.Qty,
			RuleCode:  r.RuleCode,
			TraceOnly: !r.CountQty,
		})
	}
	return out, nil
}

const (
	defaultTraceMaxHops = 10
	maxTraceMaxHops     = 12
	maxTraceNodes       = 200
)

// Trace 沿 bill_link 双向 BFS 追溯全链路上下游（默认 10 跳，上限 12 跳，最多 200 个节点，防环，并过滤已删除/作废的关联节点）。
func (s *Service) Trace(ctx context.Context, bt string, billID uuid.UUID, maxHops int) (*api.TraceGraph, error) {
	if maxHops <= 0 {
		maxHops = defaultTraceMaxHops
	} else if maxHops > maxTraceMaxHops {
		maxHops = maxTraceMaxHops
	}
	db := pgdb.DB(ctx)
	centerKey := traceNodeKey(bt, billID)

	type queueItem struct {
		billType string
		billID   uuid.UUID
		depth    int
	}
	visited := map[string]queueItem{
		centerKey: {billType: bt, billID: billID, depth: 0},
	}
	queue := []queueItem{{billType: bt, billID: billID, depth: 0}}

	type edgeKey struct {
		from     string
		to       string
		ruleCode string
		countQty bool
	}
	type edgeAgg struct {
		qty       decimal.Decimal
		lineCount int
		tgtStatus string
	}
	edgeMap := make(map[edgeKey]*edgeAgg)
	seenLinks := make(map[uuid.UUID]struct{})
	summaryCache := make(map[string]*api.DocSummary)
	// 先预热中心节点摘要（中心节点即使处于 voided 也保留作为起点）
	s.loadActiveSummary(ctx, bt, billID, summaryCache)

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= maxHops {
			continue
		}

		// 查询以当前单据为上游或下游的所有未作废关系
		var links []model.BillLink
		err := db.Where("(src_type = ? AND src_id = ?) OR (tgt_type = ? AND tgt_id = ?)",
			cur.billType, cur.billID, cur.billType, cur.billID).
			Where("tgt_status <> ?", docstate.Voided).
			Find(&links).Error
		if err != nil {
			return nil, err
		}

		for _, l := range links {
			if _, dup := seenLinks[l.ID]; dup {
				continue
			}
			seenLinks[l.ID] = struct{}{}

			fk := traceNodeKey(l.SrcType, l.SrcID)
			tk := traceNodeKey(l.TgtType, l.TgtID)
			if fk != centerKey {
				if _, active := s.loadActiveSummary(ctx, l.SrcType, l.SrcID, summaryCache); !active {
					continue
				}
			}
			if tk != centerKey {
				if _, active := s.loadActiveSummary(ctx, l.TgtType, l.TgtID, summaryCache); !active {
					continue
				}
			}

			if _, ok := visited[fk]; !ok && len(visited) >= maxTraceNodes {
				continue
			}
			if _, ok := visited[tk]; !ok && len(visited) >= maxTraceNodes {
				continue
			}
			ek := edgeKey{from: fk, to: tk, ruleCode: l.RuleCode, countQty: l.CountQty}
			agg, exists := edgeMap[ek]
			if !exists {
				agg = &edgeAgg{tgtStatus: l.TgtStatus}
				edgeMap[ek] = agg
			}
			agg.qty = agg.qty.Add(l.Qty)
			agg.lineCount++
			if l.TgtStatus != "" {
				agg.tgtStatus = l.TgtStatus
			}

			if _, ok := visited[fk]; !ok {
				ni := queueItem{billType: l.SrcType, billID: l.SrcID, depth: cur.depth + 1}
				visited[fk] = ni
				queue = append(queue, ni)
			}
			if _, ok := visited[tk]; !ok {
				ni := queueItem{billType: l.TgtType, billID: l.TgtID, depth: cur.depth + 1}
				visited[tk] = ni
				queue = append(queue, ni)
			}
		}
	}

	nodes := make([]api.TraceNode, 0, len(visited))
	for key, item := range visited {
		node := api.TraceNode{
			Key:      key,
			BillType: item.billType,
			BillID:   item.billID.String(),
			IsCenter: key == centerKey,
		}
		if meta, ok := billtype.Lookup(item.billType); ok {
			node.BillTypeName = meta.Name
		} else {
			node.BillTypeName = item.billType
		}
		if sum := summaryCache[key]; sum != nil {
			node.BillNo = sum.BillNo
			node.DocStatus = sum.DocStatus
			node.ExecStatus = sum.ExecStatus
			node.Closed = sum.Closed
			node.Status = sum.Status
			node.StatusLabel = sum.StatusLabel
			node.StatusTag = sum.StatusTag
			node.BillDate = sum.BillDate
			node.AmountWithTax = sum.AmountWithTax
			node.TotalQty = sum.TotalQty
			node.CompletedQty = sum.CompletedQty
			node.Remark = sum.Remark
			node.Extra = sum.Extra
		}
		// 统一状态缺失时按基础事实兜底投影（provider 未显式给出时仍保证单一状态可用）。
		if node.StatusLabel == "" && (node.DocStatus != "" || node.Closed || node.ExecStatus != "") {
			facts := docstate.Facts{
				DocStatus:  node.DocStatus,
				ExecStatus: node.ExecStatus,
				Closed:     node.Closed,
			}
			if item.billType == billtype.SalShipment || item.billType == billtype.PurShipment {
				facts.ShipStatus = node.DocStatus
			}
			if mfgStatus, ok := node.Extra["mfgStatus"]; ok {
				facts.MfgStatus = mfgStatus
			}
			proj := docstate.Project(item.billType, facts)
			node.Status = string(proj.Status)
			node.StatusLabel = proj.Label
			node.StatusTag = proj.Tag
		}
		nodes = append(nodes, node)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Key < nodes[j].Key })

	edges := make([]api.TraceEdge, 0, len(edgeMap))
	for ek, agg := range edgeMap {
		edges = append(edges, api.TraceEdge{
			From:      ek.from,
			To:        ek.to,
			Qty:       agg.qty.String(),
			RuleCode:  ek.ruleCode,
			CountQty:  ek.countQty,
			LineCount: agg.lineCount,
			TgtStatus: agg.tgtStatus,
		})
	}
	edges = pruneRedundantTraceEdges(edges)
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		return edges[i].CountQty && !edges[j].CountQty
	})

	return &api.TraceGraph{Nodes: nodes, Edges: edges}, nil
}

// pruneRedundantTraceEdges 过滤追溯图中的跨阶段反写捷径边：
// 当「采购申请 → 询价单 → 报价单 → 采购订单」已存在完整多跳链路时，隐藏用于数量反写的直连 pur_req_to_po 捷径边，
// 避免图中同时出现「申请→询价→报价→订单」与「申请→订单」两条并行连线；直接下推（无中间询报价）时保留原边。
func pruneRedundantTraceEdges(edges []api.TraceEdge) []api.TraceEdge {
	if len(edges) == 0 {
		return edges
	}
	adj := make(map[string][]string, len(edges))
	for _, e := range edges {
		if e.RuleCode == "pur_req_to_po" {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
	}
	hasIndirectPath := func(start, target string) bool {
		visited := map[string]struct{}{start: {}}
		queue := []string{start}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nxt := range adj[cur] {
				if nxt == target {
					return true
				}
				if _, seen := visited[nxt]; !seen {
					visited[nxt] = struct{}{}
					queue = append(queue, nxt)
				}
			}
		}
		return false
	}
	out := make([]api.TraceEdge, 0, len(edges))
	for _, e := range edges {
		if e.RuleCode == "pur_req_to_po" && hasIndirectPath(e.From, e.To) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// TraceDetail 按需查询单张单据的追溯速览概览与精简明细行（已执行字段权限脱敏）。
func (s *Service) TraceDetail(ctx context.Context, bt string, billID uuid.UUID, maxLines int) (*api.TraceDetail, error) {
	bt = strings.TrimSpace(bt)
	if bt == "" || billID == uuid.Nil {
		return nil, httpx.BadRequest("billType 与 billId 不能为空")
	}
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("不支持的单据类型: " + bt)
	}
	if maxLines <= 0 || maxLines > 10 {
		maxLines = 5
	}

	var detail *api.TraceDetail
	if dp, ok := s.getDetailProvider(bt); ok {
		var err error
		detail, err = dp.TraceDetail(ctx, billID, maxLines)
		if err != nil {
			return nil, err
		}
		if detail == nil {
			return nil, httpx.NotFound("单据不存在或已删除")
		}
	} else if sp, ok := s.getSource(bt); ok {
		sum, err := sp.Summary(ctx, billID)
		if err != nil {
			return nil, err
		}
		if sum == nil {
			return nil, httpx.NotFound("单据不存在或已删除")
		}
		detail = summaryToTraceDetail(bt, sum)
	} else {
		return nil, httpx.NotFound("未注册该单据类型的追溯提供者")
	}

	if detail.BillType == "" {
		detail.BillType = bt
	}
	if detail.BillTypeName == "" {
		if meta, ok := billtype.Lookup(bt); ok {
			detail.BillTypeName = meta.Name
		} else {
			detail.BillTypeName = bt
		}
	}
	if detail.BillID == "" {
		detail.BillID = billID.String()
	}

	if detail.AmountPerm == "" {
		detail.AmountPerm = defaultTraceAmountPerm(bt)
	}
	if detail.AmountPerm != "" && !mask.HasFieldPerm(ctx, detail.AmountPerm, mask.S2) {
		detail.AmountMasked = true
		detail.AmountWithTax = nil
		for i := range detail.Lines {
			detail.Lines[i].Amount = nil
		}
	}
	return detail, nil
}

func defaultTraceAmountPerm(bt string) string {
	switch {
	case bt == billtype.PurRequisition:
		return mask.PermPurEstPrice
	case strings.HasPrefix(bt, "pur_") && bt != billtype.PurShipment:
		return mask.PermPurPrice
	case strings.HasPrefix(bt, "sal_") && bt != billtype.SalShipment:
		return mask.PermSalPrice
	case strings.HasPrefix(bt, "mfg_"):
		return mask.PermInvCost
	default:
		return ""
	}
}

func summaryToTraceDetail(bt string, sum *api.DocSummary) *api.TraceDetail {
	d := &api.TraceDetail{
		BillType:     bt,
		BillID:       sum.BillID,
		BillNo:       sum.BillNo,
		StatusLabel:  sum.StatusLabel,
		StatusTag:    sum.StatusTag,
		BillDate:     sum.BillDate,
		TotalQty:     sum.TotalQty,
		Remark:       sum.Remark,
		AmountPerm:   defaultTraceAmountPerm(bt),
	}
	if sum.AmountWithTax != "" {
		v := sum.AmountWithTax
		d.AmountWithTax = &v
	}
	if len(sum.Extra) > 0 {
		keys := make([]string, 0, len(sum.Extra))
		for k := range sum.Extra {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if v := strings.TrimSpace(sum.Extra[k]); v != "" {
				label := k
				if k == "mfgStatus" {
					label = "生产状态"
				}
				d.Fields = append(d.Fields, api.TraceDetailField{Label: label, Value: v})
			}
		}
	}
	return d
}

func traceNodeKey(bt string, id uuid.UUID) string {
	return bt + ":" + id.String()
}

// --- 转换规则 CRUD ---

type convertRuleCap struct {
	canDisable     bool
	allowMerge     bool
	allowSplit     bool
	allowTolerance bool
}

var coreConvertRuleCaps = map[string]convertRuleCap{
	"pur_req_to_po":          {canDisable: true, allowMerge: false, allowSplit: false, allowTolerance: false},
	"pur_po_to_receive":      {canDisable: true, allowMerge: false, allowSplit: false, allowTolerance: true},
	"pur_receive_to_receipt": {canDisable: true, allowMerge: false, allowSplit: false, allowTolerance: true},
	"pur_po_to_receipt":      {canDisable: true, allowMerge: false, allowSplit: false, allowTolerance: true},
}

func validateConvertRuleUpsert(req *types.UpsertConvertRuleReq) error {
	code := strings.TrimSpace(req.RuleCode)
	if code == "" {
		return httpx.BadRequest("ruleCode 不能为空")
	}
	if req.SrcType == "" || req.TgtType == "" {
		return httpx.BadRequest("srcType 与 tgtType 不能为空")
	}
	if req.OverTolerance.IsNegative() || req.OverTolerance.GreaterThan(decimal.NewFromInt(100)) {
		return httpx.BadRequest("超额容差必须在 0~100 之间")
	}
	if req.RequireSrcApproved != nil && !*req.RequireSrcApproved {
		return httpx.BadRequest("源单必须已审核为系统固定底线，不允许关闭")
	}
	if req.MergePolicy == "" {
		req.MergePolicy = "none"
	}
	if req.SplitPolicy == "" {
		req.SplitPolicy = "none"
	}
	if req.MergePolicy != "none" {
		return httpx.BadRequest("轻量级模式不启用后台自动合单策略，请在前台手动作业")
	}
	if req.SplitPolicy != "none" {
		return httpx.BadRequest("轻量级模式不启用后台自动分单策略，请在前台手动作业")
	}
	cap, ok := coreConvertRuleCaps[code]
	if !ok {
		return httpx.BadRequest("仅支持维护系统预置的 4 条采购流程管控规则")
	}
	if !cap.canDisable && !req.Enabled {
		return httpx.BadRequest("必需主链路转换规则不允许停用")
	}
	if !cap.allowTolerance && req.OverTolerance.IsPositive() {
		return httpx.BadRequest("该转换规则不支持超额容差")
	}
	return nil
}

func (s *Service) ListConvertRules(ctx context.Context, srcType, tgtType string) ([]model.BillConvertRule, error) {
	q := pgdb.DB(ctx).Model(&model.BillConvertRule{}).Where("rule_code IN ?", coreConvertRuleCodes()).Order("rule_code ASC")
	if v := strings.TrimSpace(srcType); v != "" {
		q = q.Where("src_type = ?", v)
	}
	if v := strings.TrimSpace(tgtType); v != "" {
		q = q.Where("tgt_type = ?", v)
	}
	var rows []model.BillConvertRule
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) UpsertConvertRule(ctx context.Context, req types.UpsertConvertRuleReq) (*model.BillConvertRule, error) {
	if err := validateConvertRuleUpsert(&req); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(req.RuleCode)
	fieldMapping := model.JSONMap(req.FieldMapping)
	if fieldMapping == nil {
		fieldMapping = model.JSONMap{}
	}

	db := pgdb.DB(ctx)
	var existing model.BillConvertRule
	err := db.Where("rule_code = ?", code).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		item := model.BillConvertRule{
			RuleCode:           code,
			Name:               strings.TrimSpace(req.Name),
			SrcType:            req.SrcType,
			TgtType:            req.TgtType,
			Enabled:            req.Enabled,
			MergePolicy:        req.MergePolicy,
			SplitPolicy:        req.SplitPolicy,
			OverTolerance:      req.OverTolerance,
			RequireSrcApproved: true,
			FieldMapping:       fieldMapping,
			Remark:             strings.TrimSpace(req.Remark),
			Version:            1,
		}
		if err := db.Create(&item).Error; err != nil {
			return nil, err
		}
		return &item, nil
	}
	if err != nil {
		return nil, err
	}
	if req.Version > 0 && req.Version != existing.Version {
		return nil, httpx.Conflict("转换规则版本冲突，请刷新后重试")
	}

	res := db.Model(&model.BillConvertRule{}).
		Where("id = ? AND version = ?", existing.ID, existing.Version).
		Updates(map[string]any{
			"name":                 strings.TrimSpace(req.Name),
			"src_type":             req.SrcType,
			"tgt_type":             req.TgtType,
			"enabled":              req.Enabled,
			"merge_policy":         req.MergePolicy,
			"split_policy":         req.SplitPolicy,
			"over_tolerance":       req.OverTolerance,
			"require_src_approved": true,
			"field_mapping":        fieldMapping,
			"remark":               strings.TrimSpace(req.Remark),
			"version":              existing.Version + 1,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, httpx.Conflict("转换规则版本冲突，请刷新后重试")
	}
	if err := db.Where("id = ?", existing.ID).First(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}
