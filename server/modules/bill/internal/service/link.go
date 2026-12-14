package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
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
		if nl.Qty.LessThanOrEqual(decimal.Zero) {
			return httpx.BadRequest("单据关联数量必须大于 0")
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
		ruleTolCache := make(map[string]decimal.Decimal)
		getTolerance := func(ruleCode string, lineOverride *decimal.Decimal) decimal.Decimal {
			if lineOverride != nil {
				return *lineOverride
			}
			if ruleCode != "" {
				if t, ok := ruleTolCache[ruleCode]; ok {
					return t
				}
				var r model.BillConvertRule
				if err := db.Where("rule_code = ?", ruleCode).First(&r).Error; err == nil {
					ruleTolCache[ruleCode] = r.OverTolerance
					return r.OverTolerance
				}
			}
			return globalTol
		}

		// 2. 校验新增关联行的关闭状态与超额容差（仅“计入型”关系参与数量校验）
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
			tol := getTolerance(ruleByLine[k], info.OverTolerance)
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

// UnlinkTarget 下游单据作废或删除时，移除本目标单关系并回退上游 linked_qty / executed_qty。
func (s *Service) UnlinkTarget(txCtx context.Context, tgtType string, tgtID uuid.UUID) error {
	return s.Link(txCtx, tgtType, tgtID, docstate.Voided, nil)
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

// HasActiveDownstream 检查上游单据是否存在未作废的下游关联。
func (s *Service) HasActiveDownstream(ctx context.Context, srcType string, srcID uuid.UUID) (bool, error) {
	var cnt int64
	err := pgdb.DB(ctx).Model(&model.BillLink{}).
		Where("src_type = ? AND src_id = ? AND tgt_status <> ?", srcType, srcID, docstate.Voided).
		Count(&cnt).Error
	return cnt > 0, err
}

// Trace 沿 bill_link 双向 BFS 追溯全链路上下游（最多 maxHops 跳，默认 6 跳，防环）。
func (s *Service) Trace(ctx context.Context, bt string, billID uuid.UUID, maxHops int) (*api.TraceGraph, error) {
	if maxHops <= 0 || maxHops > 6 {
		maxHops = 6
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
		if prov, ok := s.getSource(item.billType); ok {
			if sum, err := prov.Summary(ctx, item.billID); err == nil && sum != nil {
				node.BillNo = sum.BillNo
				node.DocStatus = sum.DocStatus
				node.BillDate = sum.BillDate
				node.AmountWithTax = sum.AmountWithTax
			}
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

func traceNodeKey(bt string, id uuid.UUID) string {
	return bt + ":" + id.String()
}

// --- 转换规则 CRUD ---

type UpsertConvertRuleReq struct {
	RuleCode           string          `json:"ruleCode"`
	Name               string          `json:"name"`
	SrcType            string          `json:"srcType"`
	TgtType            string          `json:"tgtType"`
	Enabled            bool            `json:"enabled"`
	MergePolicy        string          `json:"mergePolicy"`
	SplitPolicy        string          `json:"splitPolicy"`
	OverTolerance      decimal.Decimal `json:"overTolerance"`
	RequireSrcApproved bool            `json:"requireSrcApproved"`
	FieldMapping       model.JSONMap   `json:"fieldMapping"`
	Remark             string          `json:"remark"`
	Version            int             `json:"version"`
}

func (s *Service) ListConvertRules(ctx context.Context, srcType, tgtType string) ([]model.BillConvertRule, error) {
	q := pgdb.DB(ctx).Model(&model.BillConvertRule{}).Order("rule_code ASC")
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

func (s *Service) UpsertConvertRule(ctx context.Context, req UpsertConvertRuleReq) (*model.BillConvertRule, error) {
	code := strings.TrimSpace(req.RuleCode)
	if code == "" {
		return nil, httpx.BadRequest("ruleCode 不能为空")
	}
	if req.SrcType == "" || req.TgtType == "" {
		return nil, httpx.BadRequest("srcType 与 tgtType 不能为空")
	}
	if req.OverTolerance.IsNegative() || req.OverTolerance.GreaterThan(decimal.NewFromInt(100)) {
		return nil, httpx.BadRequest("超额容差必须在 0~100 之间")
	}
	if req.MergePolicy == "" {
		req.MergePolicy = "none"
	}
	if req.SplitPolicy == "" {
		req.SplitPolicy = "none"
	}
	if req.FieldMapping == nil {
		req.FieldMapping = model.JSONMap{}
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
			RequireSrcApproved: req.RequireSrcApproved,
			FieldMapping:       req.FieldMapping,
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
			"require_src_approved": req.RequireSrcApproved,
			"field_mapping":        req.FieldMapping,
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
