package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// BOM DTO 定义
// ============================================================================

type BomListQuery struct {
	httpx.PageQuery
	Keyword      string `form:"keyword"`
	ParentItemID string `form:"parentItemId"`
	BomType      string `form:"bomType"`
	DocStatus    string `form:"docStatus"`
	IsDefault    string `form:"isDefault"`
}

type SaveBomSubstituteReq struct {
	SubItemID      uuid.UUID       `json:"subItemId" binding:"required"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	Priority       int             `json:"priority"`
	SubType        string          `json:"subType"`
	GroupNo        string          `json:"groupNo"`
	Status         string          `json:"status"`
	Remark         string          `json:"remark"`
}

type SaveBomItemReq struct {
	LineNo      int                    `json:"lineNo"`
	ChildItemID uuid.UUID              `json:"childItemId" binding:"required"`
	UnitID      uuid.UUID              `json:"unitId"`
	Qty         decimal.Decimal        `json:"qty"`
	ScrapRate   decimal.Decimal        `json:"scrapRate"`
	PositionNo  string                 `json:"positionNo"`
	IsKey       bool                   `json:"isKey"`
	ItemRole    string                 `json:"itemRole"`
	OptionGroup string                 `json:"optionGroup"`
	Sort        int                    `json:"sort"`
	IssueWhID   *uuid.UUID             `json:"issueWhId"`
	ChildBomID  *uuid.UUID             `json:"childBomId"`
	Remark      string                 `json:"remark"`
	Substitutes []SaveBomSubstituteReq `json:"substitutes"`
}

type SaveBomImageReq struct {
	FileID  uuid.UUID `json:"fileId" binding:"required"`
	Tag     string    `json:"tag"`
	Caption string    `json:"caption"`
	Version string    `json:"version"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

type SaveBomReq struct {
	BomCode       string            `json:"bomCode" binding:"required"`
	ParentItemID  uuid.UUID         `json:"parentItemId" binding:"required"`
	BomName       string            `json:"bomName" binding:"required"`
	BomType       string            `json:"bomType"`
	Version       string            `json:"version"`
	IsDefault     bool              `json:"isDefault"`
	BaseQty       decimal.Decimal   `json:"baseQty"`
	EffectiveFrom *time.Time        `json:"effectiveFrom"`
	EffectiveTo   *time.Time        `json:"effectiveTo"`
	CoverFileID   *uuid.UUID        `json:"coverFileId"`
	SourceBomID   *uuid.UUID        `json:"sourceBomId"`
	CustomAttrs   model.JSONMap     `json:"customAttrs"`
	Remark        string            `json:"remark"`
	Items         []SaveBomItemReq  `json:"items"`
	Images        []SaveBomImageReq `json:"images"`
}

type BomSubstituteResp struct {
	ID             uuid.UUID        `json:"id"`
	BomID          uuid.UUID        `json:"bomId"`
	BomItemID      uuid.UUID        `json:"bomItemId"`
	SubItemID      uuid.UUID        `json:"subItemId"`
	SubItemCode    string           `json:"subItemCode,omitempty"`
	SubItemName    string           `json:"subItemName,omitempty"`
	SubSpec        string           `json:"subSpec,omitempty"`
	SubUnitName    string           `json:"subUnitName,omitempty"`
	ConversionRate decimal.Decimal  `json:"conversionRate"`
	Priority       int              `json:"priority"`
	SubType        string           `json:"subType"`
	GroupNo        string           `json:"groupNo"`
	Status         string           `json:"status"`
	RefCost        *decimal.Decimal `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark         string           `json:"remark"`
}

type BomItemResp struct {
	ID               uuid.UUID           `json:"id"`
	BomID            uuid.UUID           `json:"bomId"`
	LineNo           int                 `json:"lineNo"`
	ChildItemID      uuid.UUID           `json:"childItemId"`
	ChildItemCode    string              `json:"childItemCode,omitempty"`
	ChildItemName    string              `json:"childItemName,omitempty"`
	ChildSpec        string              `json:"childSpec,omitempty"`
	ChildItemType    string              `json:"childItemType,omitempty"`
	ChildSupplyType  string              `json:"childSupplyType,omitempty"`
	ChildCoverFileID *uuid.UUID          `json:"childCoverFileId,omitempty"`
	UnitID           uuid.UUID           `json:"unitId"`
	UnitCode         string              `json:"unitCode,omitempty"`
	UnitName         string              `json:"unitName,omitempty"`
	Qty              decimal.Decimal     `json:"qty"`
	ScrapRate        decimal.Decimal     `json:"scrapRate"`
	PositionNo       string              `json:"positionNo"`
	IsKey            bool                `json:"isKey"`
	ItemRole         string              `json:"itemRole"`
	OptionGroup      string              `json:"optionGroup"`
	Sort             int                 `json:"sort"`
	IssueWhID        *uuid.UUID          `json:"issueWhId,omitempty"`
	IssueWhName      string              `json:"issueWhName,omitempty"`
	ChildBomID       *uuid.UUID          `json:"childBomId,omitempty"`
	ChildBomCode     string              `json:"childBomCode,omitempty"`
	ChildBomVersion  string              `json:"childBomVersion,omitempty"`
	RefCost          *decimal.Decimal    `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark           string              `json:"remark"`
	Substitutes      []BomSubstituteResp `json:"substitutes,omitempty"`
}

type BomImageResp struct {
	ID      uuid.UUID `json:"id"`
	BomID   uuid.UUID `json:"bomId"`
	FileID  uuid.UUID `json:"fileId"`
	Tag     string    `json:"tag"`
	Caption string    `json:"caption"`
	Version string    `json:"version"`
	IsCover bool      `json:"isCover"`
	Sort    int       `json:"sort"`
}

type BomResp struct {
	ID              uuid.UUID        `json:"id"`
	BomCode         string           `json:"bomCode"`
	ParentItemID    uuid.UUID        `json:"parentItemId"`
	ParentItemCode  string           `json:"parentItemCode,omitempty"`
	ParentItemName  string           `json:"parentItemName,omitempty"`
	ParentSpec      string           `json:"parentSpec,omitempty"`
	ParentUnitName  string           `json:"parentUnitName,omitempty"`
	BomName         string           `json:"bomName"`
	BomType         string           `json:"bomType"`
	Version         string           `json:"version"`
	IsDefault       bool             `json:"isDefault"`
	BaseQty         decimal.Decimal  `json:"baseQty"`
	EffectiveFrom   *time.Time       `json:"effectiveFrom,omitempty"`
	EffectiveTo     *time.Time       `json:"effectiveTo,omitempty"`
	DocStatus       string           `json:"docStatus"`
	CoverFileID     *uuid.UUID       `json:"coverFileId,omitempty"`
	SourceBomID     *uuid.UUID       `json:"sourceBomId,omitempty"`
	SourceBomCode   string           `json:"sourceBomCode,omitempty"`
	CustomAttrs     model.JSONMap    `json:"customAttrs"`
	Remark          string           `json:"remark"`
	ItemCount       int              `json:"itemCount"`
	SubstituteCount int              `json:"substituteCount"`
	ImageCount      int              `json:"imageCount"`
	EstCostExclTax  *decimal.Decimal `json:"estCostExclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstCostInclTax  *decimal.Decimal `json:"estCostInclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
	Items           []BomItemResp    `json:"items,omitempty"`
	Images          []BomImageResp   `json:"images,omitempty"`
}

type BomWhereUsedResp struct {
	BomID             uuid.UUID       `json:"bomId"`
	BomCode           string          `json:"bomCode"`
	BomName           string          `json:"bomName"`
	BomType           string          `json:"bomType"`
	Version           string          `json:"version"`
	IsDefault         bool            `json:"isDefault"`
	DocStatus         string          `json:"docStatus"`
	BaseQty           decimal.Decimal `json:"baseQty"`
	ParentItemID      uuid.UUID       `json:"parentItemId"`
	ParentItemCode    string          `json:"parentItemCode"`
	ParentItemName    string          `json:"parentItemName"`
	ParentSpec        string          `json:"parentSpec"`
	ParentCoverFileID *uuid.UUID      `json:"parentCoverFileId,omitempty"`
	Qty               decimal.Decimal `json:"qty"`
	ScrapRate         decimal.Decimal `json:"scrapRate"`
	UnitID            uuid.UUID       `json:"unitId"`
	UnitName          string          `json:"unitName"`
	PositionNo        string          `json:"positionNo"`
	IsKey             bool            `json:"isKey"`
}

type itemUnitKey struct {
	itemID uuid.UUID
	unitID uuid.UUID
}

// ============================================================================
// 校验与纯函数算法（DFS 防环 / 展开 / 成本卷算 / 并排矩阵对比）
// ============================================================================

func NormalizeBomType(t string) string {
	switch strings.TrimSpace(t) {
	case model.BomTypeStandard, model.BomTypeEngineering, model.BomTypeCustomer, model.BomTypeTrial:
		return strings.TrimSpace(t)
	default:
		return model.BomTypeStandard
	}
}

func normalizeBomImageTag(tag string) string {
	switch strings.TrimSpace(tag) {
	case model.BomImageTagAssembly, model.BomImageTagExploded, model.BomImageTagBlueprint, model.BomImageTagLabel:
		return strings.TrimSpace(tag)
	default:
		return model.BomImageTagAssembly
	}
}

func normalizeBomItemRole(role string) string {
	switch strings.TrimSpace(role) {
	case model.BomItemRoleRequired, model.BomItemRoleOptional, model.BomItemRolePhantom:
		return strings.TrimSpace(role)
	default:
		return model.BomItemRoleRequired
	}
}

func normalizeBomSubType(t string) string {
	switch strings.TrimSpace(t) {
	case model.BomSubTypeReplace, model.BomSubTypePartial:
		return strings.TrimSpace(t)
	default:
		return model.BomSubTypeReplace
	}
}

func normalizeBomSubStatus(st string) string {
	switch strings.TrimSpace(st) {
	case model.BomSubStatusActive, model.BomSubStatusDisabled:
		return strings.TrimSpace(st)
	default:
		return model.BomSubStatusActive
	}
}

func resolveBomCoverFileID(explicit *uuid.UUID, images []SaveBomImageReq) *uuid.UUID {
	if explicit != nil && *explicit != uuid.Nil {
		return explicit
	}
	for _, img := range images {
		if img.IsCover && img.FileID != uuid.Nil {
			fid := img.FileID
			return &fid
		}
	}
	if len(images) > 0 && images[0].FileID != uuid.Nil {
		fid := images[0].FileID
		return &fid
	}
	return nil
}

func validateBomReq(req *SaveBomReq) error {
	req.BomCode = strings.TrimSpace(req.BomCode)
	req.BomName = strings.TrimSpace(req.BomName)
	if req.BomCode == "" || req.BomName == "" {
		return httpx.BadRequest("BOM 编码与名称不能为空")
	}
	if req.ParentItemID == uuid.Nil {
		return httpx.BadRequest("成品/母件物料不能为空")
	}
	req.BomType = NormalizeBomType(req.BomType)
	if strings.TrimSpace(req.Version) == "" {
		req.Version = "V1.0"
	} else {
		req.Version = strings.TrimSpace(req.Version)
	}
	if req.BaseQty.IsZero() {
		req.BaseQty = decimal.NewFromInt(1)
	}
	if !req.BaseQty.GreaterThan(decimal.Zero) {
		return httpx.BadRequest("基准产出量必须大于 0")
	}
	if req.EffectiveFrom != nil && req.EffectiveTo != nil && req.EffectiveTo.Before(*req.EffectiveFrom) {
		return httpx.BadRequest("失效日期不能早于生效日期")
	}
	for i := range req.Items {
		it := &req.Items[i]
		if it.ChildItemID == uuid.Nil {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行子件物料不能为空", i+1))
		}
		if !it.Qty.GreaterThan(decimal.Zero) {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行子件用量必须大于 0", i+1))
		}
		if it.ScrapRate.IsNegative() || it.ScrapRate.GreaterThan(decimal.NewFromInt(1000)) {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行损耗率无效", i+1))
		}
		if it.LineNo <= 0 {
			it.LineNo = i + 1
		}
		it.ItemRole = normalizeBomItemRole(it.ItemRole)
		it.OptionGroup = strings.TrimSpace(it.OptionGroup)
		seenSub := make(map[uuid.UUID]bool, len(it.Substitutes))
		for j := range it.Substitutes {
			sub := &it.Substitutes[j]
			if sub.SubItemID == uuid.Nil {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行替代料不能为空", i+1))
			}
			if sub.SubItemID == it.ChildItemID {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行替代料不能与主子件相同", i+1))
			}
			if seenSub[sub.SubItemID] {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行存在重复替代料", i+1))
			}
			seenSub[sub.SubItemID] = true
			if sub.ConversionRate.IsZero() {
				sub.ConversionRate = decimal.NewFromInt(1)
			}
			if !sub.ConversionRate.GreaterThan(decimal.Zero) {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行替代料换算比例必须大于 0", i+1))
			}
			if sub.Priority <= 0 {
				sub.Priority = j + 1
			}
			sub.SubType = normalizeBomSubType(sub.SubType)
			sub.GroupNo = strings.TrimSpace(sub.GroupNo)
			sub.Status = normalizeBomSubStatus(sub.Status)
		}
	}
	return nil
}

// detectBomCycle 纯函数 DFS 循环引用检测：
// 给定目标母件 parentItemID、本次保存的直接子件列表 directChildren，以及库中已有的母件->子件邻接表 graph，
// 检测从任一 directChild 出发沿 graph 向下遍历是否能回到 parentItemID。
// 若存在环，返回环路节点切片与 true；否则返回 nil, false。
func detectBomCycle(parentItemID uuid.UUID, directChildren []uuid.UUID, graph map[uuid.UUID][]uuid.UUID) ([]uuid.UUID, bool) {
	if parentItemID == uuid.Nil || len(directChildren) == 0 {
		return nil, false
	}

	// 先检查直接自引用
	for _, ch := range directChildren {
		if ch == parentItemID {
			return []uuid.UUID{parentItemID, ch}, true
		}
	}

	// 全局 visited 记录已确认无法到达 parentItemID 的节点，避免指数级遍历（如菱形 DAG）
	safe := make(map[uuid.UUID]bool)
	onPath := make(map[uuid.UUID]bool)
	path := []uuid.UUID{parentItemID}

	var dfs func(curr uuid.UUID) ([]uuid.UUID, bool)
	dfs = func(curr uuid.UUID) ([]uuid.UUID, bool) {
		if curr == parentItemID {
			return append(append([]uuid.UUID{}, path...), curr), true
		}
		if safe[curr] || onPath[curr] {
			return nil, false
		}
		onPath[curr] = true
		path = append(path, curr)
		for _, next := range graph[curr] {
			if cyc, found := dfs(next); found {
				return cyc, true
			}
		}
		path = path[:len(path)-1]
		delete(onPath, curr)
		safe[curr] = true
		return nil, false
	}

	for _, ch := range directChildren {
		if cyc, found := dfs(ch); found {
			return cyc, true
		}
	}
	return nil, false
}

func itemRefUnitCost(it model.Item) decimal.Decimal {
	if it.StdCost.GreaterThan(decimal.Zero) {
		return it.StdCost
	}
	if it.RefPurPrice.GreaterThan(decimal.Zero) {
		return it.RefPurPrice
	}
	return decimal.Zero
}

func calcNetQty(baseQty, scrapRate decimal.Decimal, includeScrap bool) decimal.Decimal {
	if !includeScrap || scrapRate.IsZero() {
		return money.RoundQty(baseQty, 6)
	}
	factor := money.One.Add(scrapRate.Div(money.Hundred))
	return money.RoundQty(baseQty.Mul(factor), 6)
}

func convertBomLineToBaseQty(item model.Item, unitID uuid.UUID, qty decimal.Decimal, units map[uuid.UUID]model.Unit, uomRates map[itemUnitKey]decimal.Decimal) decimal.Decimal {
	if unitID == uuid.Nil || unitID == item.BaseUnitID {
		return money.RoundQty(qty, 6)
	}
	if rate, ok := uomRates[itemUnitKey{itemID: item.ID, unitID: unitID}]; ok && rate.GreaterThan(decimal.Zero) {
		return money.RoundQty(qty.Mul(rate), 6)
	}
	return money.RoundQty(qty, 6)
}

// calcBomEstCost 使用 erpkit/pricing 计算单个 BOM（按其 BaseQty）的预计材料总成本（未税/含税）。
func calcBomEstCost(
	bom model.Bom,
	lines []model.BomItem,
	items map[uuid.UUID]model.Item,
	units map[uuid.UUID]model.Unit,
	uomRates map[itemUnitKey]decimal.Decimal,
	taxRates map[uuid.UUID]decimal.Decimal,
	defaultTaxRate decimal.Decimal,
) (decimal.Decimal, decimal.Decimal) {
	if len(lines) == 0 {
		return decimal.Zero, decimal.Zero
	}
	pricingLines := make([]pricing.LineInput, 0, len(lines))
	for _, li := range lines {
		child, ok := items[li.ChildItemID]
		if !ok {
			continue
		}
		baseQty := convertBomLineToBaseQty(child, li.UnitID, li.Qty, units, uomRates)
		netQty := calcNetQty(baseQty, li.ScrapRate, true)
		refCost := itemRefUnitCost(child)
		tr := defaultTaxRate
		if child.DefaultTaxRateID != nil {
			if r, ok := taxRates[*child.DefaultTaxRateID]; ok {
				tr = r
			}
		}
		pricingLines = append(pricingLines, pricing.LineInput{
			Qty:     netQty,
			Price:   refCost,
			TaxRate: tr,
		})
	}
	if len(pricingLines) == 0 {
		return decimal.Zero, decimal.Zero
	}
	docRes, err := pricing.CalcDoc(pricing.DocInput{
		TaxIncluded: false,
		Lines:       pricingLines,
	})
	if err != nil {
		return decimal.Zero, decimal.Zero
	}
	return docRes.Amount, docRes.AmountWithTax
}

// explodeBomCore 纯函数 BOM 展开引擎（支持单层/多层展平、损耗计算、合并同料净需求）。
func explodeBomCore(
	rootBomID uuid.UUID,
	planQty decimal.Decimal,
	opts mdmapi.BomExplodeOpts,
	boms map[uuid.UUID]model.Bom,
	defaultBomByParent map[uuid.UUID]uuid.UUID,
	bomItems map[uuid.UUID][]model.BomItem,
	items map[uuid.UUID]model.Item,
	units map[uuid.UUID]model.Unit,
	uomRates map[itemUnitKey]decimal.Decimal,
) ([]mdmapi.BomExplodeLine, error) {
	rootBom, ok := boms[rootBomID]
	if !ok {
		return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
	}
	if !planQty.GreaterThan(decimal.Zero) {
		return nil, httpx.BadRequest("计划数量必须大于 0")
	}

	const maxDepth = 20
	var rawLines []mdmapi.BomExplodeLine
	path := map[uuid.UUID]bool{rootBom.ParentItemID: true}

	var walk func(curBom model.Bom, reqQty decimal.Decimal, level int) error
	walk = func(curBom model.Bom, reqQty decimal.Decimal, level int) error {
		if level > maxDepth {
			return httpx.BadRequestKey("mdm.err.bomMaxDepthExceeded")
		}
		baseQtyDiv := curBom.BaseQty
		if !baseQtyDiv.GreaterThan(decimal.Zero) {
			baseQtyDiv = money.One
		}
		scale := reqQty.Div(baseQtyDiv)
		children := bomItems[curBom.ID]
		for _, bi := range children {
			child := items[bi.ChildItemID]
			scaledQty := money.RoundQty(bi.Qty.Mul(scale), 6)
			baseQty := convertBomLineToBaseQty(child, bi.UnitID, scaledQty, units, uomRates)
			netQty := calcNetQty(baseQty, bi.ScrapRate, opts.IncludeScrap)

			// 判断是否继续向下展开
			if opts.MultiLevel {
				var subBomID uuid.UUID
				if bi.ChildBomID != nil && *bi.ChildBomID != uuid.Nil {
					if _, exists := boms[*bi.ChildBomID]; exists {
						subBomID = *bi.ChildBomID
					}
				}
				if subBomID == uuid.Nil {
					if defID, exists := defaultBomByParent[bi.ChildItemID]; exists {
						subBomID = defID
					}
				}
				if subBomID != uuid.Nil {
					if path[bi.ChildItemID] {
						return httpx.BadRequestKey("mdm.err.bomCycleDetected")
					}
					path[bi.ChildItemID] = true
					if err := walk(boms[subBomID], netQty, level+1); err != nil {
						return err
					}
					delete(path, bi.ChildItemID)
					continue
				}
			}

			unitID := bi.UnitID
			if unitID == uuid.Nil {
				unitID = child.BaseUnitID
			}
			unitName := ""
			if u, exists := units[unitID]; exists {
				unitName = u.UnitName
			}
			refCost := itemRefUnitCost(child)
			refAmt := money.RoundAmount(netQty.Mul(refCost))

			rawLines = append(rawLines, mdmapi.BomExplodeLine{
				Level:        level,
				BomID:        curBom.ID,
				BomItemID:    bi.ID,
				ParentItemID: curBom.ParentItemID,
				ChildItemID:  bi.ChildItemID,
				ItemCode:     child.ItemCode,
				ItemName:     child.ItemName,
				Spec:         child.Spec,
				ItemType:     child.ItemType,
				SupplyType:   child.SupplyType,
				CoverFileID:  child.CoverFileID,
				UnitID:       unitID,
				UnitName:     unitName,
				Qty:          scaledQty,
				BaseQty:      baseQty,
				ScrapRate:    bi.ScrapRate,
				NetQty:       netQty,
				RefCost:      decPtr(refCost),
				RefAmount:    decPtr(refAmt),
				PositionNo:   bi.PositionNo,
				IsKey:        bi.IsKey,
				IssueWhID:    bi.IssueWhID,
				ChildBomID:   bi.ChildBomID,
			})
		}
		return nil
	}

	if err := walk(rootBom, planQty, 1); err != nil {
		return nil, err
	}

	if !opts.MergeSame {
		return rawLines, nil
	}

	// 按 child_item_id 合并净需求，保留首次出现顺序
	merged := make([]mdmapi.BomExplodeLine, 0, len(rawLines))
	idxByItem := make(map[uuid.UUID]int, len(rawLines))
	for _, ln := range rawLines {
		if idx, exists := idxByItem[ln.ChildItemID]; exists {
			m := &merged[idx]
			m.Qty = money.RoundQty(m.Qty.Add(ln.BaseQty), 6)
			m.BaseQty = money.RoundQty(m.BaseQty.Add(ln.BaseQty), 6)
			m.NetQty = money.RoundQty(m.NetQty.Add(ln.NetQty), 6)
			if m.RefCost != nil {
				m.RefAmount = decPtr(money.RoundAmount(m.NetQty.Mul(*m.RefCost)))
			}
			if ln.IsKey {
				m.IsKey = true
			}
			if ln.Level < m.Level {
				m.Level = ln.Level
			}
			continue
		}
		cp := ln
		// 合并后统一以基本单位计量
		if child, ok := items[ln.ChildItemID]; ok {
			cp.UnitID = child.BaseUnitID
			if u, exists := units[child.BaseUnitID]; exists {
				cp.UnitName = u.UnitName
			}
		}
		cp.Qty = cp.BaseQty
		idxByItem[ln.ChildItemID] = len(merged)
		merged = append(merged, cp)
	}
	return merged, nil
}

// compareBomsCore 纯函数多 BOM 差异矩阵对比引擎。
func compareBomsCore(
	bomIDs []uuid.UUID,
	boms map[uuid.UUID]model.Bom,
	bomItems map[uuid.UUID][]model.BomItem,
	items map[uuid.UUID]model.Item,
	units map[uuid.UUID]model.Unit,
	uomRates map[itemUnitKey]decimal.Decimal,
	taxRates map[uuid.UUID]decimal.Decimal,
	defaultTaxRate decimal.Decimal,
) (*mdmapi.BomCompareResult, error) {
	if len(bomIDs) < 2 {
		return nil, httpx.BadRequest("至少需要选择 2 个 BOM 进行并排对比")
	}

	headers := make([]mdmapi.BomCompareHeader, 0, len(bomIDs))
	type lineAgg struct {
		qty       decimal.Decimal
		scrapRate decimal.Decimal
		netQty    decimal.Decimal
		estCost   decimal.Decimal
	}
	perBomChild := make([]map[uuid.UUID]lineAgg, len(bomIDs))
	childOrder := make([]uuid.UUID, 0)
	childSeen := make(map[uuid.UUID]bool)

	var parentItemID uuid.UUID
	for i, id := range bomIDs {
		b, ok := boms[id]
		if !ok {
			return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		if i == 0 {
			parentItemID = b.ParentItemID
		}
		lines := bomItems[id]
		exclTax, inclTax := calcBomEstCost(b, lines, items, units, uomRates, taxRates, defaultTaxRate)
		headers = append(headers, mdmapi.BomCompareHeader{
			ID:             b.ID,
			BomCode:        b.BomCode,
			BomName:        b.BomName,
			BomType:        b.BomType,
			Version:        b.Version,
			IsDefault:      b.IsDefault,
			DocStatus:      b.DocStatus,
			BaseQty:        b.BaseQty,
			CoverFileID:    b.CoverFileID,
			ItemCount:      len(lines),
			EstCostExclTax: decPtr(exclTax),
			EstCostInclTax: decPtr(inclTax),
		})

		aggMap := make(map[uuid.UUID]lineAgg, len(lines))
		for _, li := range lines {
			if !childSeen[li.ChildItemID] {
				childSeen[li.ChildItemID] = true
				childOrder = append(childOrder, li.ChildItemID)
			}
			child := items[li.ChildItemID]
			baseQty := convertBomLineToBaseQty(child, li.UnitID, li.Qty, units, uomRates)
			netQty := calcNetQty(baseQty, li.ScrapRate, true)
			refCost := itemRefUnitCost(child)
			estCost := money.RoundAmount(netQty.Mul(refCost))

			if prev, exists := aggMap[li.ChildItemID]; exists {
				prev.qty = prev.qty.Add(baseQty)
				prev.netQty = prev.netQty.Add(netQty)
				prev.estCost = prev.estCost.Add(estCost)
				aggMap[li.ChildItemID] = prev
			} else {
				aggMap[li.ChildItemID] = lineAgg{
					qty:       baseQty,
					scrapRate: li.ScrapRate,
					netQty:    netQty,
					estCost:   estCost,
				}
			}
		}
		perBomChild[i] = aggMap
	}

	// 按物料编码稳定排序，若编码相同则按原顺序
	sort.SliceStable(childOrder, func(i, j int) bool {
		return items[childOrder[i]].ItemCode < items[childOrder[j]].ItemCode
	})

	rows := make([]mdmapi.BomCompareRow, 0, len(childOrder))
	for _, cid := range childOrder {
		child := items[cid]
		unitName := ""
		if u, ok := units[child.BaseUnitID]; ok {
			unitName = u.UnitName
		}

		baseAgg, basePresent := perBomChild[0][cid]
		cells := make([]mdmapi.BomCompareCell, len(bomIDs))
		hasDiff := false

		for i, bid := range bomIDs {
			agg, present := perBomChild[i][cid]
			cell := mdmapi.BomCompareCell{
				BomID:   bid,
				Present: present,
			}
			if present {
				cell.Qty = decPtr(agg.qty)
				cell.ScrapRate = decPtr(agg.scrapRate)
				cell.NetQty = decPtr(agg.netQty)
				cell.EstCost = decPtr(agg.estCost)
			}
			if i == 0 {
				if present {
					cell.DiffType = "same"
				} else {
					cell.DiffType = "removed"
					hasDiff = true
				}
			} else {
				switch {
				case !basePresent && present:
					cell.DiffType = "added"
					hasDiff = true
				case basePresent && !present:
					cell.DiffType = "removed"
					hasDiff = true
				case !basePresent && !present:
					cell.DiffType = "same"
				default:
					if !agg.qty.Equal(baseAgg.qty) || !agg.scrapRate.Equal(baseAgg.scrapRate) {
						cell.DiffType = "changed"
						hasDiff = true
					} else {
						cell.DiffType = "same"
					}
				}
			}
			cells[i] = cell
		}

		rows = append(rows, mdmapi.BomCompareRow{
			ChildItemID: cid,
			ItemCode:    child.ItemCode,
			ItemName:    child.ItemName,
			Spec:        child.Spec,
			UnitName:    unitName,
			CoverFileID: child.CoverFileID,
			HasDiff:     hasDiff,
			Cells:       cells,
		})
	}

	return &mdmapi.BomCompareResult{
		ParentItemID: parentItemID,
		Headers:      headers,
		Rows:         rows,
	}, nil
}

// ============================================================================
// DB 访问辅助
// ============================================================================

func (s *Service) checkBomCycle(ctx context.Context, excludeBomID uuid.UUID, parentItemID uuid.UUID, childItemIDs []uuid.UUID) error {
	if len(childItemIDs) == 0 {
		return nil
	}
	// 加载所有未删除、未作废 BOM 的 parent -> children 关系
	type edgeRow struct {
		BomID        uuid.UUID
		ParentItemID uuid.UUID
		ChildItemID  uuid.UUID
	}
	var edges []edgeRow
	q := pgdb.DB(ctx).
		Table("mdm_bom_item bi").
		Select("b.id AS bom_id, b.parent_item_id, bi.child_item_id").
		Joins("JOIN mdm_bom b ON b.id = bi.bom_id AND b.deleted_at IS NULL AND b.doc_status <> ?", docstate.Voided)
	if excludeBomID != uuid.Nil {
		q = q.Where("b.id <> ?", excludeBomID)
	}
	if err := q.Scan(&edges).Error; err != nil {
		return err
	}

	graph := make(map[uuid.UUID][]uuid.UUID)
	for _, e := range edges {
		graph[e.ParentItemID] = append(graph[e.ParentItemID], e.ChildItemID)
	}
	if _, hasCycle := detectBomCycle(parentItemID, childItemIDs, graph); hasCycle {
		return httpx.BadRequestKey("mdm.err.bomCycleDetected")
	}
	return nil
}

func (s *Service) LoadItemsMap(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]model.Item {
	out := make(map[uuid.UUID]model.Item)
	if len(ids) == 0 {
		return out
	}
	var list []model.Item
	if err := pgdb.DB(ctx).Where("id IN ?", UniqueUUIDs(ids)).Find(&list).Error; err != nil {
		return out
	}
	for _, it := range list {
		out[it.ID] = it
	}
	return out
}

func (s *Service) loadItemUomRates(ctx context.Context, itemIDs []uuid.UUID) map[itemUnitKey]decimal.Decimal {
	out := make(map[itemUnitKey]decimal.Decimal)
	if len(itemIDs) == 0 {
		return out
	}
	var list []model.ItemUom
	if err := pgdb.DB(ctx).Where("item_id IN ?", UniqueUUIDs(itemIDs)).Find(&list).Error; err != nil {
		return out
	}
	for _, u := range list {
		out[itemUnitKey{itemID: u.ItemID, unitID: u.UnitID}] = u.ConversionRate
	}
	return out
}

func (s *Service) loadTaxRateMap(ctx context.Context) (map[uuid.UUID]decimal.Decimal, decimal.Decimal) {
	out := make(map[uuid.UUID]decimal.Decimal)
	defRate := decimal.Zero
	var list []model.TaxRate
	if err := pgdb.DB(ctx).Where("status = ?", "active").Find(&list).Error; err != nil {
		return out, defRate
	}
	for _, tr := range list {
		out[tr.ID] = tr.Rate
		if tr.IsDefault {
			defRate = tr.Rate
		}
	}
	return out, defRate
}

func (s *Service) enrichBomSummaries(ctx context.Context, boms []model.Bom, withImages bool) ([]BomResp, error) {
	if len(boms) == 0 {
		return []BomResp{}, nil
	}
	bomIDs := make([]uuid.UUID, len(boms))
	itemIDs := make([]uuid.UUID, 0, len(boms)*4)
	for i, b := range boms {
		bomIDs[i] = b.ID
		itemIDs = append(itemIDs, b.ParentItemID)
	}

	var allItems []model.BomItem
	if err := pgdb.DB(ctx).Where("bom_id IN ?", bomIDs).Order("line_no ASC, created_at ASC").Find(&allItems).Error; err != nil {
		return nil, err
	}
	itemsByBom := make(map[uuid.UUID][]model.BomItem, len(boms))
	for _, bi := range allItems {
		itemsByBom[bi.BomID] = append(itemsByBom[bi.BomID], bi)
		itemIDs = append(itemIDs, bi.ChildItemID)
	}

	var allImages []model.BomImage
	if err := pgdb.DB(ctx).Where("bom_id IN ?", bomIDs).Order("is_cover DESC, sort ASC, created_at ASC").Find(&allImages).Error; err != nil {
		return nil, err
	}
	imagesByBom := make(map[uuid.UUID][]model.BomImage, len(boms))
	for _, img := range allImages {
		imagesByBom[img.BomID] = append(imagesByBom[img.BomID], img)
	}

	type subCountRow struct {
		BomID uuid.UUID
		Cnt   int
	}
	subCountByBom := make(map[uuid.UUID]int, len(boms))
	var subCounts []subCountRow
	if err := pgdb.DB(ctx).Model(&model.BomSubstitute{}).
		Select("bom_id, count(*) AS cnt").
		Where("bom_id IN ?", bomIDs).
		Group("bom_id").
		Scan(&subCounts).Error; err == nil {
		for _, sc := range subCounts {
			subCountByBom[sc.BomID] = sc.Cnt
		}
	}

	sourceBomIDs := make([]uuid.UUID, 0)
	for _, b := range boms {
		if b.SourceBomID != nil {
			sourceBomIDs = append(sourceBomIDs, *b.SourceBomID)
		}
	}
	sourceCodeMap := make(map[uuid.UUID]string)
	if len(sourceBomIDs) > 0 {
		var sboms []model.Bom
		if err := pgdb.DB(ctx).Select("id", "bom_code").Where("id IN ?", UniqueUUIDs(sourceBomIDs)).Find(&sboms).Error; err == nil {
			for _, sb := range sboms {
				sourceCodeMap[sb.ID] = sb.BomCode
			}
		}
	}

	itemMap := s.LoadItemsMap(ctx, itemIDs)
	unitIDs := make([]uuid.UUID, 0, len(itemMap)+len(allItems))
	for _, it := range itemMap {
		unitIDs = append(unitIDs, it.BaseUnitID)
	}
	for _, bi := range allItems {
		unitIDs = append(unitIDs, bi.UnitID)
	}
	unitMap := s.LoadUnitMap(ctx, UniqueUUIDs(unitIDs))
	uomRates := s.loadItemUomRates(ctx, itemIDs)
	taxRates, defTax := s.loadTaxRateMap(ctx)

	res := make([]BomResp, len(boms))
	for i, b := range boms {
		p := itemMap[b.ParentItemID]
		lines := itemsByBom[b.ID]
		imgs := imagesByBom[b.ID]
		exclTax, inclTax := calcBomEstCost(b, lines, itemMap, unitMap, uomRates, taxRates, defTax)

		coverID := b.CoverFileID
		if coverID == nil && len(imgs) > 0 {
			fid := imgs[0].FileID
			coverID = &fid
		}

		customAttrs := b.CustomAttrs
		if customAttrs == nil {
			customAttrs = model.JSONMap{}
		}
		srcCode := ""
		if b.SourceBomID != nil {
			srcCode = sourceCodeMap[*b.SourceBomID]
		}

		row := BomResp{
			ID:              b.ID,
			BomCode:         b.BomCode,
			ParentItemID:    b.ParentItemID,
			ParentItemCode:  p.ItemCode,
			ParentItemName:  p.ItemName,
			ParentSpec:      p.Spec,
			ParentUnitName:  unitMap[p.BaseUnitID].UnitName,
			BomName:         b.BomName,
			BomType:         b.BomType,
			Version:         b.Version,
			IsDefault:       b.IsDefault,
			BaseQty:         b.BaseQty,
			EffectiveFrom:   b.EffectiveFrom,
			EffectiveTo:     b.EffectiveTo,
			DocStatus:       b.DocStatus,
			CoverFileID:     coverID,
			SourceBomID:     b.SourceBomID,
			SourceBomCode:   srcCode,
			CustomAttrs:     customAttrs,
			Remark:          b.Remark,
			ItemCount:       len(lines),
			SubstituteCount: subCountByBom[b.ID],
			ImageCount:      len(imgs),
			EstCostExclTax:  decPtr(exclTax),
			EstCostInclTax:  decPtr(inclTax),
			CreatedAt:       b.CreatedAt,
			UpdatedAt:       b.UpdatedAt,
		}
		if withImages && len(imgs) > 0 {
			row.Images = make([]BomImageResp, len(imgs))
			for j, img := range imgs {
				row.Images[j] = BomImageResp{
					ID:      img.ID,
					BomID:   img.BomID,
					FileID:  img.FileID,
					Tag:     img.Tag,
					Caption: img.Caption,
					Version: img.Version,
					IsCover: img.IsCover,
					Sort:    img.Sort,
				}
			}
		}
		res[i] = row
	}
	mask.Apply(ctx, res)
	return res, nil
}

// ============================================================================
// BOM CRUD & 状态流转
// ============================================================================

func (s *Service) ListBoms(ctx context.Context, q BomListQuery) (httpx.PageResult[BomResp], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.Bom{})

	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where(
			"bom_code ILIKE ? OR bom_name ILIKE ? OR version ILIKE ? OR parent_item_id IN (SELECT id FROM mdm_item WHERE deleted_at IS NULL AND (item_code ILIKE ? OR item_name ILIKE ?))",
			like, like, like, like, like,
		)
	}
	if pidRaw := strings.TrimSpace(q.ParentItemID); pidRaw != "" {
		pid, err := uuid.Parse(pidRaw)
		if err != nil {
			return httpx.PageResult[BomResp]{}, httpx.BadRequest("parentItemId 格式无效")
		}
		db = db.Where("parent_item_id = ?", pid)
	}
	if bt := strings.TrimSpace(q.BomType); bt != "" {
		db = db.Where("bom_type = ?", bt)
	}
	if st := strings.TrimSpace(q.DocStatus); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	if isDef := strings.TrimSpace(q.IsDefault); isDef != "" {
		if strings.EqualFold(isDef, "true") || isDef == "1" {
			db = db.Where("is_default = ?", true)
		} else if strings.EqualFold(isDef, "false") || isDef == "0" {
			db = db.Where("is_default = ?", false)
		}
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[BomResp]{}, err
	}

	var boms []model.Bom
	if err := db.Order("created_at DESC, bom_code ASC").Offset(offset).Limit(limit).Find(&boms).Error; err != nil {
		return httpx.PageResult[BomResp]{}, err
	}

	list, err := s.enrichBomSummaries(ctx, boms, false)
	if err != nil {
		return httpx.PageResult[BomResp]{}, err
	}
	return httpx.PageResult[BomResp]{List: list, Total: total}, nil
}

func (s *Service) ListBomsByParent(ctx context.Context, parentItemID uuid.UUID) ([]BomResp, error) {
	var boms []model.Bom
	if err := pgdb.DB(ctx).
		Where("parent_item_id = ?", parentItemID).
		Order("is_default DESC, CASE doc_status WHEN 'approved' THEN 0 WHEN 'pending' THEN 1 WHEN 'draft' THEN 2 WHEN 'rejected' THEN 3 ELSE 4 END ASC, version DESC, created_at DESC").
		Find(&boms).Error; err != nil {
		return nil, err
	}
	return s.enrichBomSummaries(ctx, boms, true)
}

func (s *Service) GetBomDetail(ctx context.Context, id uuid.UUID) (*BomResp, error) {
	var bom model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&bom).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		return nil, err
	}

	var bomItems []model.BomItem
	if err := pgdb.DB(ctx).Where("bom_id = ?", id).Order("sort ASC, line_no ASC, created_at ASC").Find(&bomItems).Error; err != nil {
		return nil, err
	}
	var subs []model.BomSubstitute
	if err := pgdb.DB(ctx).Where("bom_id = ?", id).Order("priority ASC, created_at ASC").Find(&subs).Error; err != nil {
		return nil, err
	}
	var images []model.BomImage
	if err := pgdb.DB(ctx).Where("bom_id = ?", id).Order("is_cover DESC, sort ASC, created_at ASC").Find(&images).Error; err != nil {
		return nil, err
	}

	itemIDs := []uuid.UUID{bom.ParentItemID}
	unitIDs := make([]uuid.UUID, 0, len(bomItems)+1)
	whIDs := make([]uuid.UUID, 0)
	childBomIDs := make([]uuid.UUID, 0)
	for _, bi := range bomItems {
		itemIDs = append(itemIDs, bi.ChildItemID)
		unitIDs = append(unitIDs, bi.UnitID)
		if bi.IssueWhID != nil {
			whIDs = append(whIDs, *bi.IssueWhID)
		}
		if bi.ChildBomID != nil {
			childBomIDs = append(childBomIDs, *bi.ChildBomID)
		}
	}
	for _, sub := range subs {
		itemIDs = append(itemIDs, sub.SubItemID)
	}

	itemMap := s.LoadItemsMap(ctx, itemIDs)
	for _, it := range itemMap {
		unitIDs = append(unitIDs, it.BaseUnitID)
	}
	unitMap := s.LoadUnitMap(ctx, UniqueUUIDs(unitIDs))
	uomRates := s.loadItemUomRates(ctx, itemIDs)
	taxRates, defTax := s.loadTaxRateMap(ctx)

	whNames := make(map[uuid.UUID]string)
	if len(whIDs) > 0 {
		var whs []model.Warehouse
		if err := pgdb.DB(ctx).Select("id", "wh_name").Where("id IN ?", UniqueUUIDs(whIDs)).Find(&whs).Error; err == nil {
			for _, w := range whs {
				whNames[w.ID] = w.WhName
			}
		}
	}

	childBomMap := make(map[uuid.UUID]model.Bom)
	if len(childBomIDs) > 0 {
		var cboms []model.Bom
		if err := pgdb.DB(ctx).Select("id", "bom_code", "version").Where("id IN ?", UniqueUUIDs(childBomIDs)).Find(&cboms).Error; err == nil {
			for _, cb := range cboms {
				childBomMap[cb.ID] = cb
			}
		}
	}

	subsByItem := make(map[uuid.UUID][]BomSubstituteResp)
	for _, sub := range subs {
		si := itemMap[sub.SubItemID]
		subsByItem[sub.BomItemID] = append(subsByItem[sub.BomItemID], BomSubstituteResp{
			ID:             sub.ID,
			BomID:          sub.BomID,
			BomItemID:      sub.BomItemID,
			SubItemID:      sub.SubItemID,
			SubItemCode:    si.ItemCode,
			SubItemName:    si.ItemName,
			SubSpec:        si.Spec,
			SubUnitName:    unitMap[si.BaseUnitID].UnitName,
			ConversionRate: sub.ConversionRate,
			Priority:       sub.Priority,
			SubType:        normalizeBomSubType(sub.SubType),
			GroupNo:        sub.GroupNo,
			Status:         normalizeBomSubStatus(sub.Status),
			RefCost:        decPtr(itemRefUnitCost(si)),
			Remark:         sub.Remark,
		})
	}

	sourceBomCode := ""
	if bom.SourceBomID != nil {
		var sb model.Bom
		if err := pgdb.DB(ctx).Select("bom_code").Where("id = ?", *bom.SourceBomID).First(&sb).Error; err == nil {
			sourceBomCode = sb.BomCode
		}
	}
	customAttrs := bom.CustomAttrs
	if customAttrs == nil {
		customAttrs = model.JSONMap{}
	}

	exclTax, inclTax := calcBomEstCost(bom, bomItems, itemMap, unitMap, uomRates, taxRates, defTax)
	parent := itemMap[bom.ParentItemID]
	coverID := bom.CoverFileID
	if coverID == nil && len(images) > 0 {
		fid := images[0].FileID
		coverID = &fid
	}

	resp := &BomResp{
		ID:              bom.ID,
		BomCode:         bom.BomCode,
		ParentItemID:    bom.ParentItemID,
		ParentItemCode:  parent.ItemCode,
		ParentItemName:  parent.ItemName,
		ParentSpec:      parent.Spec,
		ParentUnitName:  unitMap[parent.BaseUnitID].UnitName,
		BomName:         bom.BomName,
		BomType:         bom.BomType,
		Version:         bom.Version,
		IsDefault:       bom.IsDefault,
		BaseQty:         bom.BaseQty,
		EffectiveFrom:   bom.EffectiveFrom,
		EffectiveTo:     bom.EffectiveTo,
		DocStatus:       bom.DocStatus,
		CoverFileID:     coverID,
		SourceBomID:     bom.SourceBomID,
		SourceBomCode:   sourceBomCode,
		CustomAttrs:     customAttrs,
		Remark:          bom.Remark,
		ItemCount:       len(bomItems),
		SubstituteCount: len(subs),
		ImageCount:      len(images),
		EstCostExclTax:  decPtr(exclTax),
		EstCostInclTax:  decPtr(inclTax),
		CreatedAt:       bom.CreatedAt,
		UpdatedAt:       bom.UpdatedAt,
		Items:           make([]BomItemResp, len(bomItems)),
		Images:          make([]BomImageResp, len(images)),
	}

	for i, bi := range bomItems {
		ch := itemMap[bi.ChildItemID]
		u := unitMap[bi.UnitID]
		ir := BomItemResp{
			ID:               bi.ID,
			BomID:            bi.BomID,
			LineNo:           bi.LineNo,
			ChildItemID:      bi.ChildItemID,
			ChildItemCode:    ch.ItemCode,
			ChildItemName:    ch.ItemName,
			ChildSpec:        ch.Spec,
			ChildItemType:    ch.ItemType,
			ChildSupplyType:  ch.SupplyType,
			ChildCoverFileID: ch.CoverFileID,
			UnitID:           bi.UnitID,
			UnitCode:         u.UnitCode,
			UnitName:         u.UnitName,
			Qty:              bi.Qty,
			ScrapRate:        bi.ScrapRate,
			PositionNo:       bi.PositionNo,
			IsKey:            bi.IsKey,
			ItemRole:         normalizeBomItemRole(bi.ItemRole),
			OptionGroup:      bi.OptionGroup,
			Sort:             bi.Sort,
			IssueWhID:        bi.IssueWhID,
			ChildBomID:       bi.ChildBomID,
			RefCost:          decPtr(itemRefUnitCost(ch)),
			Remark:           bi.Remark,
			Substitutes:      subsByItem[bi.ID],
		}
		if bi.IssueWhID != nil {
			ir.IssueWhName = whNames[*bi.IssueWhID]
		}
		if bi.ChildBomID != nil {
			if cb, ok := childBomMap[*bi.ChildBomID]; ok {
				ir.ChildBomCode = cb.BomCode
				ir.ChildBomVersion = cb.Version
			}
		}
		resp.Items[i] = ir
	}

	for i, img := range images {
		resp.Images[i] = BomImageResp{
			ID:      img.ID,
			BomID:   img.BomID,
			FileID:  img.FileID,
			Tag:     img.Tag,
			Caption: img.Caption,
			Version: img.Version,
			IsCover: img.IsCover,
			Sort:    img.Sort,
		}
	}

	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) CreateBom(ctx context.Context, req SaveBomReq) (*BomResp, error) {
	if err := validateBomReq(&req); err != nil {
		return nil, err
	}
	var parent model.Item
	if err := pgdb.DB(ctx).Where("id = ?", req.ParentItemID).First(&parent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.BadRequestKey("mdm.err.itemNotFound")
		}
		return nil, err
	}

	childIDs := make([]uuid.UUID, len(req.Items))
	for i, it := range req.Items {
		childIDs[i] = it.ChildItemID
	}
	if err := s.checkBomCycle(ctx, uuid.Nil, req.ParentItemID, childIDs); err != nil {
		return nil, err
	}

	// 自动补齐未传 unitId 的子件为该子件基本单位
	childItems := s.LoadItemsMap(ctx, childIDs)
	for i := range req.Items {
		ch, ok := childItems[req.Items[i].ChildItemID]
		if !ok {
			return nil, httpx.BadRequestKey("mdm.err.itemNotFound")
		}
		if req.Items[i].UnitID == uuid.Nil {
			req.Items[i].UnitID = ch.BaseUnitID
		}
	}

	var bomID uuid.UUID
	customAttrs := req.CustomAttrs
	if customAttrs == nil {
		customAttrs = model.JSONMap{}
	}
	err := s.InTx(ctx, func(txCtx context.Context) error {
		bom := &model.Bom{
			BomCode:       req.BomCode,
			ParentItemID:  req.ParentItemID,
			BomName:       req.BomName,
			BomType:       req.BomType,
			Version:       req.Version,
			IsDefault:     req.IsDefault,
			BaseQty:       req.BaseQty,
			EffectiveFrom: req.EffectiveFrom,
			EffectiveTo:   req.EffectiveTo,
			DocStatus:     docstate.Draft,
			CoverFileID:   resolveBomCoverFileID(req.CoverFileID, req.Images),
			SourceBomID:   req.SourceBomID,
			CustomAttrs:   customAttrs,
			Remark:        strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(bom).Error; err != nil {
			return err
		}
		bomID = bom.ID
		return s.replaceBomChildren(txCtx, bomID, req.Items, req.Images)
	})
	if err != nil {
		return nil, err
	}
	return s.GetBomDetail(ctx, bomID)
}

func (s *Service) UpdateBom(ctx context.Context, id uuid.UUID, req SaveBomReq) (*BomResp, error) {
	if err := validateBomReq(&req); err != nil {
		return nil, err
	}

	var existing model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		return nil, err
	}
	if !docstate.CanEdit(existing.DocStatus) {
		return nil, httpx.BadRequestKey("mdm.err.bomStatusNotEditable")
	}

	var parent model.Item
	if err := pgdb.DB(ctx).Where("id = ?", req.ParentItemID).First(&parent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.BadRequestKey("mdm.err.itemNotFound")
		}
		return nil, err
	}

	childIDs := make([]uuid.UUID, len(req.Items))
	for i, it := range req.Items {
		childIDs[i] = it.ChildItemID
	}
	if err := s.checkBomCycle(ctx, id, req.ParentItemID, childIDs); err != nil {
		return nil, err
	}

	childItems := s.LoadItemsMap(ctx, childIDs)
	for i := range req.Items {
		ch, ok := childItems[req.Items[i].ChildItemID]
		if !ok {
			return nil, httpx.BadRequestKey("mdm.err.itemNotFound")
		}
		if req.Items[i].UnitID == uuid.Nil {
			req.Items[i].UnitID = ch.BaseUnitID
		}
	}

	customAttrs := req.CustomAttrs
	if customAttrs == nil {
		customAttrs = existing.CustomAttrs
		if customAttrs == nil {
			customAttrs = model.JSONMap{}
		}
	}
	err := s.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.Bom{}).Where("id = ?", id).Updates(map[string]any{
			"bom_code":       req.BomCode,
			"parent_item_id": req.ParentItemID,
			"bom_name":       req.BomName,
			"bom_type":       req.BomType,
			"version":        req.Version,
			"is_default":     req.IsDefault,
			"base_qty":       req.BaseQty,
			"effective_from": req.EffectiveFrom,
			"effective_to":   req.EffectiveTo,
			"cover_file_id":  resolveBomCoverFileID(req.CoverFileID, req.Images),
			"custom_attrs":   customAttrs,
			"remark":         strings.TrimSpace(req.Remark),
		}).Error; err != nil {
			return err
		}
		return s.replaceBomChildren(txCtx, id, req.Items, req.Images)
	})
	if err != nil {
		return nil, err
	}
	return s.GetBomDetail(ctx, id)
}

func (s *Service) replaceBomChildren(txCtx context.Context, bomID uuid.UUID, items []SaveBomItemReq, images []SaveBomImageReq) error {
	if err := pgdb.DB(txCtx).Where("bom_id = ?", bomID).Delete(&model.BomSubstitute{}).Error; err != nil {
		return err
	}
	if err := pgdb.DB(txCtx).Where("bom_id = ?", bomID).Delete(&model.BomItem{}).Error; err != nil {
		return err
	}
	if len(items) > 0 {
		itemRows := make([]model.BomItem, len(items))
		var subRows []model.BomSubstitute
		for i, it := range items {
			biID := pgdb.NewID()
			lineNo := it.LineNo
			if lineNo <= 0 {
				lineNo = i + 1
			}
			itemRows[i] = model.BomItem{
				ID:          biID,
				BomID:       bomID,
				LineNo:      lineNo,
				ChildItemID: it.ChildItemID,
				UnitID:      it.UnitID,
				Qty:         it.Qty,
				ScrapRate:   it.ScrapRate,
				PositionNo:  strings.TrimSpace(it.PositionNo),
				IsKey:       it.IsKey,
				ItemRole:    normalizeBomItemRole(it.ItemRole),
				OptionGroup: strings.TrimSpace(it.OptionGroup),
				Sort:        it.Sort,
				IssueWhID:   it.IssueWhID,
				ChildBomID:  it.ChildBomID,
				Remark:      strings.TrimSpace(it.Remark),
			}
			for j, sub := range it.Substitutes {
				conv := sub.ConversionRate
				if conv.IsZero() {
					conv = decimal.NewFromInt(1)
				}
				prio := sub.Priority
				if prio <= 0 {
					prio = j + 1
				}
				subRows = append(subRows, model.BomSubstitute{
					ID:             pgdb.NewID(),
					BomID:          bomID,
					BomItemID:      biID,
					SubItemID:      sub.SubItemID,
					ConversionRate: conv,
					Priority:       prio,
					SubType:        normalizeBomSubType(sub.SubType),
					GroupNo:        strings.TrimSpace(sub.GroupNo),
					Status:         normalizeBomSubStatus(sub.Status),
					Remark:         strings.TrimSpace(sub.Remark),
				})
			}
		}
		if err := pgdb.DB(txCtx).Create(&itemRows).Error; err != nil {
			return err
		}
		if len(subRows) > 0 {
			if err := pgdb.DB(txCtx).Create(&subRows).Error; err != nil {
				return err
			}
		}
	}

	if err := pgdb.DB(txCtx).Where("bom_id = ?", bomID).Delete(&model.BomImage{}).Error; err != nil {
		return err
	}
	if len(images) > 0 {
		imgRows := make([]model.BomImage, len(images))
		for i, img := range images {
			imgRows[i] = model.BomImage{
				ID:      pgdb.NewID(),
				BomID:   bomID,
				FileID:  img.FileID,
				Tag:     normalizeBomImageTag(img.Tag),
				Caption: strings.TrimSpace(img.Caption),
				Version: strings.TrimSpace(img.Version),
				IsCover: img.IsCover,
				Sort:    img.Sort,
			}
		}
		if err := pgdb.DB(txCtx).Create(&imgRows).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) DeleteBom(ctx context.Context, id uuid.UUID) error {
	var bom model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&bom).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		return err
	}
	if !docstate.CanDelete(bom.DocStatus) {
		return httpx.BadRequestKey("mdm.err.bomStatusNotDeletable")
	}
	var refCnt int64
	if err := pgdb.DB(ctx).Model(&model.BomItem{}).
		Joins("JOIN mdm_bom ON mdm_bom.id = mdm_bom_item.bom_id AND mdm_bom.deleted_at IS NULL").
		Where("mdm_bom_item.child_bom_id = ?", id).
		Count(&refCnt).Error; err != nil {
		return err
	}
	if refCnt > 0 {
		return httpx.BadRequest("该 BOM 已被其他 BOM 引用为子件 BOM，不允许删除")
	}
	if err := pgdb.DB(ctx).Model(&model.Bom{}).Where("source_bom_id = ?", id).Count(&refCnt).Error; err != nil {
		return err
	}
	if refCnt > 0 {
		return httpx.BadRequest("该 BOM 存在衍生定制/克隆版本，不允许删除")
	}
	return s.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("bom_id = ?", id).Delete(&model.BomSubstitute{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("bom_id = ?", id).Delete(&model.BomItem{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("bom_id = ?", id).Delete(&model.BomImage{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("id = ?", id).Delete(&model.Bom{}).Error
	})
}

func (s *Service) SubmitBom(ctx context.Context, id uuid.UUID) (*BomResp, error) {
	var bom model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&bom).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		return nil, err
	}
	if !docstate.CanSubmit(bom.DocStatus) {
		return nil, httpx.BadRequestKey("mdm.err.bomInvalidTransition")
	}
	if err := pgdb.DB(ctx).Model(&model.Bom{}).Where("id = ?", id).Update("doc_status", docstate.Pending).Error; err != nil {
		return nil, err
	}
	return s.GetBomDetail(ctx, id)
}

func (s *Service) AuditBom(ctx context.Context, id uuid.UUID) (*BomResp, error) {
	err := s.InTx(ctx, func(txCtx context.Context) error {
		var bom model.Bom
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&bom).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.bomNotFound")
			}
			return err
		}
		if bom.DocStatus != docstate.Draft && bom.DocStatus != docstate.Pending {
			return httpx.BadRequestKey("mdm.err.bomInvalidTransition")
		}
		var items []model.BomItem
		if err := pgdb.DB(txCtx).Where("bom_id = ?", id).Find(&items).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return httpx.BadRequest("BOM 至少需要包含一条子件明细方可审核")
		}
		childIDs := make([]uuid.UUID, len(items))
		for i, bi := range items {
			childIDs[i] = bi.ChildItemID
		}
		if err := s.checkBomCycle(txCtx, id, bom.ParentItemID, childIDs); err != nil {
			return err
		}
		// 若该 BOM 标记为默认，先取消同一成品其他已审核默认 BOM，满足部分唯一索引
		if bom.IsDefault {
			if err := pgdb.DB(txCtx).Model(&model.Bom{}).
				Where("parent_item_id = ? AND id <> ? AND is_default = ?", bom.ParentItemID, id, true).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Model(&model.Bom{}).Where("id = ?", id).Update("doc_status", docstate.Approved).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetBomDetail(ctx, id)
}

func (s *Service) UnauditBom(ctx context.Context, id uuid.UUID) (*BomResp, error) {
	var bom model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&bom).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		return nil, err
	}
	if !docstate.CanUnaudit(bom.DocStatus) {
		return nil, httpx.BadRequestKey("mdm.err.bomInvalidTransition")
	}
	if res, err := s.checkExternalRefs(ctx, mdmapi.RefEntityBom, id); err != nil {
		return nil, err
	} else if res.Active {
		return nil, httpx.BadRequest("该 BOM " + res.Reason + "，禁止反审核")
	}
	if err := pgdb.DB(ctx).Model(&model.Bom{}).Where("id = ?", id).Update("doc_status", docstate.Draft).Error; err != nil {
		return nil, err
	}
	return s.GetBomDetail(ctx, id)
}

func (s *Service) VoidBom(ctx context.Context, id uuid.UUID) (*BomResp, error) {
	var bom model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&bom).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		return nil, err
	}
	if !docstate.CanVoid(bom.DocStatus) {
		return nil, httpx.BadRequestKey("mdm.err.bomInvalidTransition")
	}
	if err := pgdb.DB(ctx).Model(&model.Bom{}).Where("id = ?", id).Updates(map[string]any{
		"doc_status": docstate.Voided,
		"is_default": false,
	}).Error; err != nil {
		return nil, err
	}
	return s.GetBomDetail(ctx, id)
}

func (s *Service) SetDefaultBom(ctx context.Context, id uuid.UUID) (*BomResp, error) {
	err := s.InTx(ctx, func(txCtx context.Context) error {
		var bom model.Bom
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&bom).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.bomNotFound")
			}
			return err
		}
		if bom.DocStatus != docstate.Approved {
			return httpx.BadRequestKey("mdm.err.bomOnlyApprovedDefault")
		}
		if err := pgdb.DB(txCtx).Model(&model.Bom{}).
			Where("parent_item_id = ? AND id <> ? AND is_default = ?", bom.ParentItemID, id, true).
			Update("is_default", false).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Model(&model.Bom{}).Where("id = ?", id).Update("is_default", true).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetBomDetail(ctx, id)
}

// ============================================================================
// BOM 展开 / 对比 / 反查（实现 mdm/api.Service）
// ============================================================================

func (s *Service) ExplodeBom(ctx context.Context, bomID uuid.UUID, planQty decimal.Decimal, opts mdmapi.BomExplodeOpts) ([]mdmapi.BomExplodeLine, error) {
	var allBoms []model.Bom
	if err := pgdb.DB(ctx).Where("doc_status <> ?", docstate.Voided).Find(&allBoms).Error; err != nil {
		return nil, err
	}
	bomMap := make(map[uuid.UUID]model.Bom, len(allBoms))
	defaultByParent := make(map[uuid.UUID]uuid.UUID)
	bomIDs := make([]uuid.UUID, 0, len(allBoms))
	for _, b := range allBoms {
		bomMap[b.ID] = b
		bomIDs = append(bomIDs, b.ID)
		if b.IsDefault && b.DocStatus == docstate.Approved {
			defaultByParent[b.ParentItemID] = b.ID
		}
	}
	if _, ok := bomMap[bomID]; !ok {
		return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
	}

	var allLines []model.BomItem
	if err := pgdb.DB(ctx).Where("bom_id IN ?", bomIDs).Order("line_no ASC, created_at ASC").Find(&allLines).Error; err != nil {
		return nil, err
	}
	linesByBom := make(map[uuid.UUID][]model.BomItem, len(allBoms))
	itemIDs := make([]uuid.UUID, 0, len(allLines)+1)
	unitIDs := make([]uuid.UUID, 0, len(allLines)+1)
	for _, b := range allBoms {
		itemIDs = append(itemIDs, b.ParentItemID)
	}
	for _, li := range allLines {
		linesByBom[li.BomID] = append(linesByBom[li.BomID], li)
		itemIDs = append(itemIDs, li.ChildItemID)
		unitIDs = append(unitIDs, li.UnitID)
	}

	itemMap := s.LoadItemsMap(ctx, itemIDs)
	for _, it := range itemMap {
		unitIDs = append(unitIDs, it.BaseUnitID)
	}
	unitMap := s.LoadUnitMap(ctx, UniqueUUIDs(unitIDs))
	uomRates := s.loadItemUomRates(ctx, itemIDs)

	lines, err := explodeBomCore(bomID, planQty, opts, bomMap, defaultByParent, linesByBom, itemMap, unitMap, uomRates)
	if err != nil {
		return nil, err
	}
	mask.Apply(ctx, &lines)
	return lines, nil
}

func (s *Service) CompareBoms(ctx context.Context, bomIDs []uuid.UUID) (*mdmapi.BomCompareResult, error) {
	ids := UniqueUUIDs(bomIDs)
	if len(ids) < 2 {
		return nil, httpx.BadRequest("至少需要选择 2 个 BOM 进行并排对比")
	}

	var boms []model.Bom
	if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&boms).Error; err != nil {
		return nil, err
	}
	bomMap := make(map[uuid.UUID]model.Bom, len(boms))
	for _, b := range boms {
		bomMap[b.ID] = b
	}

	var allLines []model.BomItem
	if err := pgdb.DB(ctx).Where("bom_id IN ?", ids).Order("line_no ASC, created_at ASC").Find(&allLines).Error; err != nil {
		return nil, err
	}
	linesByBom := make(map[uuid.UUID][]model.BomItem, len(ids))
	itemIDs := make([]uuid.UUID, 0, len(allLines)+len(boms))
	unitIDs := make([]uuid.UUID, 0, len(allLines))
	for _, b := range boms {
		itemIDs = append(itemIDs, b.ParentItemID)
	}
	for _, li := range allLines {
		linesByBom[li.BomID] = append(linesByBom[li.BomID], li)
		itemIDs = append(itemIDs, li.ChildItemID)
		unitIDs = append(unitIDs, li.UnitID)
	}

	itemMap := s.LoadItemsMap(ctx, itemIDs)
	for _, it := range itemMap {
		unitIDs = append(unitIDs, it.BaseUnitID)
	}
	unitMap := s.LoadUnitMap(ctx, UniqueUUIDs(unitIDs))
	uomRates := s.loadItemUomRates(ctx, itemIDs)
	taxRates, defTax := s.loadTaxRateMap(ctx)

	res, err := compareBomsCore(ids, bomMap, linesByBom, itemMap, unitMap, uomRates, taxRates, defTax)
	if err != nil {
		return nil, err
	}
	mask.Apply(ctx, res)
	return res, nil
}

func (s *Service) WhereUsed(ctx context.Context, childItemID uuid.UUID) ([]BomWhereUsedResp, error) {
	var bomItems []model.BomItem
	if err := pgdb.DB(ctx).Where("child_item_id = ?", childItemID).Order("created_at DESC").Find(&bomItems).Error; err != nil {
		return nil, err
	}
	if len(bomItems) == 0 {
		return []BomWhereUsedResp{}, nil
	}

	bomIDs := make([]uuid.UUID, 0, len(bomItems))
	unitIDs := make([]uuid.UUID, 0, len(bomItems))
	for _, bi := range bomItems {
		bomIDs = append(bomIDs, bi.BomID)
		unitIDs = append(unitIDs, bi.UnitID)
	}

	var boms []model.Bom
	if err := pgdb.DB(ctx).Where("id IN ?", UniqueUUIDs(bomIDs)).Find(&boms).Error; err != nil {
		return nil, err
	}
	bomMap := make(map[uuid.UUID]model.Bom, len(boms))
	parentIDs := make([]uuid.UUID, 0, len(boms))
	for _, b := range boms {
		bomMap[b.ID] = b
		parentIDs = append(parentIDs, b.ParentItemID)
	}

	itemMap := s.LoadItemsMap(ctx, parentIDs)
	unitMap := s.LoadUnitMap(ctx, UniqueUUIDs(unitIDs))

	res := make([]BomWhereUsedResp, 0, len(bomItems))
	for _, bi := range bomItems {
		b, ok := bomMap[bi.BomID]
		if !ok {
			continue
		}
		p := itemMap[b.ParentItemID]
		res = append(res, BomWhereUsedResp{
			BomID:             b.ID,
			BomCode:           b.BomCode,
			BomName:           b.BomName,
			BomType:           b.BomType,
			Version:           b.Version,
			IsDefault:         b.IsDefault,
			DocStatus:         b.DocStatus,
			BaseQty:           b.BaseQty,
			ParentItemID:      b.ParentItemID,
			ParentItemCode:    p.ItemCode,
			ParentItemName:    p.ItemName,
			ParentSpec:        p.Spec,
			ParentCoverFileID: p.CoverFileID,
			Qty:               bi.Qty,
			ScrapRate:         bi.ScrapRate,
			UnitID:            bi.UnitID,
			UnitName:          unitMap[bi.UnitID].UnitName,
			PositionNo:        bi.PositionNo,
			IsKey:             bi.IsKey,
		})
	}
	return res, nil
}
