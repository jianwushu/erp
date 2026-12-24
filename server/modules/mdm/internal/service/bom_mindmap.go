package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// BOM 脑图（多 BOM + 多层子件 + 子件子 BOM 切换 + 替代料展开）DTO
// ============================================================================

type BomMindMapOpts struct {
	BomID              *uuid.UUID
	MaxDepth           int
	IncludeVoided      bool
	IncludeSubstitutes bool
	// ChildBomOverrides 允许前端按 childItemId 或 bomItemId 覆盖子件展开时使用的子 BOM
	ChildBomOverrides map[uuid.UUID]uuid.UUID
}

type BomMindMapSubRef struct {
	ID          uuid.UUID `json:"id"`
	BomCode     string    `json:"bomCode"`
	BomName     string    `json:"bomName"`
	BomType     string    `json:"bomType"`
	Version     string    `json:"version"`
	IsDefault   bool      `json:"isDefault"`
	DocStatus   string    `json:"docStatus"`
	UsedByCount int       `json:"usedByCount"`
}

type BomMindMapSubstituteNode struct {
	ID             uuid.UUID        `json:"id"`
	SubItemID      uuid.UUID        `json:"subItemId"`
	SubItemCode    string           `json:"subItemCode"`
	SubItemName    string           `json:"subItemName"`
	SubSpec        string           `json:"subSpec"`
	SubUnitName    string           `json:"subUnitName"`
	SubCoverFileID *uuid.UUID       `json:"subCoverFileId,omitempty"`
	ConversionRate decimal.Decimal  `json:"conversionRate"`
	Priority       int              `json:"priority"`
	SubType        string           `json:"subType"`
	GroupNo        string           `json:"groupNo"`
	Status         string           `json:"status"`
	RefCost        *decimal.Decimal `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark         string           `json:"remark"`
}

type BomMindMapItemNode struct {
	ID                        uuid.UUID                  `json:"id"`
	BomID                     uuid.UUID                  `json:"bomId"`
	OwnerBomCode              string                     `json:"ownerBomCode,omitempty"`
	OwnerBomName              string                     `json:"ownerBomName,omitempty"`
	OwnerBomVersion           string                     `json:"ownerBomVersion,omitempty"`
	OwnerBomDocStatus         string                     `json:"ownerBomDocStatus,omitempty"`
	OwnerParentItemID         *uuid.UUID                 `json:"ownerParentItemId,omitempty"`
	LineNo                    int                        `json:"lineNo"`
	Level                 int                        `json:"level"`
	ChildItemID           uuid.UUID                  `json:"childItemId"`
	ItemCode              string                     `json:"itemCode"`
	ItemName              string                     `json:"itemName"`
	Spec                  string                     `json:"spec"`
	ItemType              string                     `json:"itemType"`
	SupplyType            string                     `json:"supplyType"`
	CoverFileID           *uuid.UUID                 `json:"coverFileId,omitempty"`
	UnitID                uuid.UUID                  `json:"unitId"`
	UnitName              string                     `json:"unitName"`
	Qty                   decimal.Decimal            `json:"qty"`
	ScrapRate             decimal.Decimal            `json:"scrapRate"`
	PositionNo            string                     `json:"positionNo"`
	IsKey                 bool                       `json:"isKey"`
	ItemRole              string                     `json:"itemRole"`
	OptionGroup           string                     `json:"optionGroup"`
	IssueWhID             *uuid.UUID                 `json:"issueWhId,omitempty"`
	IssueWhName           string                     `json:"issueWhName,omitempty"`
	ChildBomID                *uuid.UUID                 `json:"childBomId,omitempty"`
	ActiveChildBomID          *uuid.UUID                 `json:"activeChildBomId,omitempty"`
	ActiveChildBomCode        string                     `json:"activeChildBomCode,omitempty"`
	ActiveChildBomName        string                     `json:"activeChildBomName,omitempty"`
	ActiveChildBomVersion     string                     `json:"activeChildBomVersion,omitempty"`
	ActiveChildBomDocStatus   string                     `json:"activeChildBomDocStatus,omitempty"`
	ActiveChildBomUsedByCount int                        `json:"activeChildBomUsedByCount,omitempty"`
	AvailableChildBoms        []BomMindMapSubRef         `json:"availableChildBoms,omitempty"`
	RefCost               *decimal.Decimal           `json:"refCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark                string                     `json:"remark"`
	CycleDetected         bool                       `json:"cycleDetected,omitempty"`
	Substitutes           []BomMindMapSubstituteNode `json:"substitutes,omitempty"`
	Children              []BomMindMapItemNode       `json:"children,omitempty"`
}

type BomMindMapBomBranch struct {
	ID              uuid.UUID            `json:"id"`
	BomCode         string               `json:"bomCode"`
	BomName         string               `json:"bomName"`
	BomType         string               `json:"bomType"`
	Version         string               `json:"version"`
	IsDefault       bool                 `json:"isDefault"`
	DocStatus       string               `json:"docStatus"`
	BaseQty         decimal.Decimal      `json:"baseQty"`
	CoverFileID     *uuid.UUID           `json:"coverFileId,omitempty"`
	SourceBomID     *uuid.UUID           `json:"sourceBomId,omitempty"`
	SourceBomCode   string               `json:"sourceBomCode,omitempty"`
	CustomAttrs     model.JSONMap        `json:"customAttrs"`
	ItemCount       int                  `json:"itemCount"`
	SubstituteCount int                  `json:"substituteCount"`
	ImageCount      int                  `json:"imageCount"`
	EstCostExclTax  *decimal.Decimal     `json:"estCostExclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstCostInclTax  *decimal.Decimal     `json:"estCostInclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark          string               `json:"remark"`
	Children        []BomMindMapItemNode `json:"children"`
}

type BomMindMapResp struct {
	ItemID       uuid.UUID             `json:"itemId"`
	ItemCode     string                `json:"itemCode"`
	ItemName     string                `json:"itemName"`
	Spec         string                `json:"spec"`
	Model        string                `json:"model"`
	ItemType     string                `json:"itemType"`
	SupplyType   string                `json:"supplyType"`
	BaseUnitName string                `json:"baseUnitName"`
	CoverFileID  *uuid.UUID            `json:"coverFileId,omitempty"`
	BomCount     int                   `json:"bomCount"`
	DefaultBomID *uuid.UUID            `json:"defaultBomId,omitempty"`
	Boms         []BomMindMapBomBranch `json:"boms"`
}

type CloneBomReq struct {
	BomCode     string        `json:"bomCode"`
	BomName     string        `json:"bomName"`
	BomType     string        `json:"bomType"`
	Version     string        `json:"version"`
	IsDefault   bool          `json:"isDefault"`
	CustomAttrs model.JSONMap `json:"customAttrs"`
	Remark      string        `json:"remark"`
}

// ItemBomSummary 物料列表聚合 BOM 摘要。
type ItemBomSummary struct {
	BomCount          int
	DefaultBomID      *uuid.UUID
	DefaultBomCode    string
	DefaultBomVersion string
}

// ============================================================================
// 脑图构建纯函数引擎（便于单测与复用）
// ============================================================================

func bomStatusRank(status string) int {
	switch status {
	case docstate.Approved:
		return 0
	case docstate.Pending:
		return 1
	case docstate.Draft:
		return 2
	case docstate.Rejected:
		return 3
	default:
		return 4
	}
}

func sortBomsForDisplay(list []model.Bom) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.IsDefault != b.IsDefault {
			return a.IsDefault
		}
		ra, rb := bomStatusRank(a.DocStatus), bomStatusRank(b.DocStatus)
		if ra != rb {
			return ra < rb
		}
		if a.Version != b.Version {
			return a.Version > b.Version
		}
		return a.BomCode < b.BomCode
	})
}

func buildBomMindMapCore(
	rootItem model.Item,
	opts BomMindMapOpts,
	allBoms []model.Bom,
	bomItems map[uuid.UUID][]model.BomItem,
	subsByBomItem map[uuid.UUID][]model.BomSubstitute,
	items map[uuid.UUID]model.Item,
	units map[uuid.UUID]model.Unit,
	whNames map[uuid.UUID]string,
	uomRates map[itemUnitKey]decimal.Decimal,
	taxRates map[uuid.UUID]decimal.Decimal,
	defaultTaxRate decimal.Decimal,
) *BomMindMapResp {
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 6
	}
	if maxDepth > 20 {
		maxDepth = 20
	}

	bomByID := make(map[uuid.UUID]model.Bom, len(allBoms))
	bomsByParent := make(map[uuid.UUID][]model.Bom)
	for _, b := range allBoms {
		if !opts.IncludeVoided && b.DocStatus == docstate.Voided {
			continue
		}
		bomByID[b.ID] = b
		bomsByParent[b.ParentItemID] = append(bomsByParent[b.ParentItemID], b)
	}
	for pid := range bomsByParent {
		sortBomsForDisplay(bomsByParent[pid])
	}

	// 挑选各父物料的默认子 BOM（优先 is_default+approved，其次首个 approved，再次首个非作废）
	pickDefaultSubBom := func(parentID uuid.UUID) *model.Bom {
		cands := bomsByParent[parentID]
		if len(cands) == 0 {
			return nil
		}
		for i := range cands {
			if cands[i].IsDefault && cands[i].DocStatus == docstate.Approved {
				return &cands[i]
			}
		}
		for i := range cands {
			if cands[i].DocStatus == docstate.Approved {
				return &cands[i]
			}
		}
		return &cands[0]
	}

	// 统计各子 BOM 被多少个不同的父 BOM 引用（显式指定 child_bom_id，或未指定时默认命中其默认子 BOM）
	usedByParentBoms := make(map[uuid.UUID]map[uuid.UUID]struct{})
	for parentBomID, lines := range bomItems {
		if _, exists := bomByID[parentBomID]; !exists {
			continue
		}
		for _, li := range lines {
			var targetSubID uuid.UUID
			if li.ChildBomID != nil && *li.ChildBomID != uuid.Nil {
				if _, ok := bomByID[*li.ChildBomID]; ok {
					targetSubID = *li.ChildBomID
				}
			}
			if targetSubID == uuid.Nil {
				if def := pickDefaultSubBom(li.ChildItemID); def != nil {
					targetSubID = def.ID
				}
			}
			if targetSubID != uuid.Nil {
				if usedByParentBoms[targetSubID] == nil {
					usedByParentBoms[targetSubID] = make(map[uuid.UUID]struct{})
				}
				usedByParentBoms[targetSubID][parentBomID] = struct{}{}
			}
		}
	}

	buildSubRefs := func(parentID uuid.UUID) []BomMindMapSubRef {
		cands := bomsByParent[parentID]
		if len(cands) == 0 {
			return nil
		}
		out := make([]BomMindMapSubRef, len(cands))
		for i, c := range cands {
			out[i] = BomMindMapSubRef{
				ID:          c.ID,
				BomCode:     c.BomCode,
				BomName:     c.BomName,
				BomType:     c.BomType,
				Version:     c.Version,
				IsDefault:   c.IsDefault,
				DocStatus:   c.DocStatus,
				UsedByCount: len(usedByParentBoms[c.ID]),
			}
		}
		return out
	}

	var buildChildren func(curBomID uuid.UUID, level int, path map[uuid.UUID]bool) []BomMindMapItemNode
	buildChildren = func(curBomID uuid.UUID, level int, path map[uuid.UUID]bool) []BomMindMapItemNode {
		lines := bomItems[curBomID]
		if len(lines) == 0 {
			return []BomMindMapItemNode{}
		}
		nodes := make([]BomMindMapItemNode, 0, len(lines))
		for _, bi := range lines {
			ch := items[bi.ChildItemID]
			unitID := bi.UnitID
			if unitID == uuid.Nil {
				unitID = ch.BaseUnitID
			}
			unitName := ""
			if u, ok := units[unitID]; ok {
				unitName = u.UnitName
			}

			role := normalizeBomItemRole(bi.ItemRole)
			ownerBom := bomByID[bi.BomID]
			var ownerParentID *uuid.UUID
			if ownerBom.ParentItemID != uuid.Nil {
				pid := ownerBom.ParentItemID
				ownerParentID = &pid
			}
			node := BomMindMapItemNode{
				ID:                 bi.ID,
				BomID:              bi.BomID,
				OwnerBomCode:       ownerBom.BomCode,
				OwnerBomName:       ownerBom.BomName,
				OwnerBomVersion:    ownerBom.Version,
				OwnerBomDocStatus:  ownerBom.DocStatus,
				OwnerParentItemID:  ownerParentID,
				LineNo:             bi.LineNo,
				Level:              level,
				ChildItemID:        bi.ChildItemID,
				ItemCode:           ch.ItemCode,
				ItemName:           ch.ItemName,
				Spec:               ch.Spec,
				ItemType:           ch.ItemType,
				SupplyType:         ch.SupplyType,
				CoverFileID:        ch.CoverFileID,
				UnitID:             unitID,
				UnitName:           unitName,
				Qty:                bi.Qty,
				ScrapRate:          bi.ScrapRate,
				PositionNo:         bi.PositionNo,
				IsKey:              bi.IsKey,
				ItemRole:           role,
				OptionGroup:        bi.OptionGroup,
				IssueWhID:          bi.IssueWhID,
				ChildBomID:         bi.ChildBomID,
				AvailableChildBoms: buildSubRefs(bi.ChildItemID),
				RefCost:            decPtr(itemRefUnitCost(ch)),
				Remark:             bi.Remark,
			}
			if bi.IssueWhID != nil {
				node.IssueWhName = whNames[*bi.IssueWhID]
			}

			// 同 BOM 替代料节点
			if opts.IncludeSubstitutes {
				if rawSubs := subsByBomItem[bi.ID]; len(rawSubs) > 0 {
					node.Substitutes = make([]BomMindMapSubstituteNode, 0, len(rawSubs))
					for _, s := range rawSubs {
						si := items[s.SubItemID]
						node.Substitutes = append(node.Substitutes, BomMindMapSubstituteNode{
							ID:             s.ID,
							SubItemID:      s.SubItemID,
							SubItemCode:    si.ItemCode,
							SubItemName:    si.ItemName,
							SubSpec:        si.Spec,
							SubUnitName:    units[si.BaseUnitID].UnitName,
							SubCoverFileID: si.CoverFileID,
							ConversionRate: s.ConversionRate,
							Priority:       s.Priority,
							SubType:        normalizeBomSubType(s.SubType),
							GroupNo:        s.GroupNo,
							Status:         normalizeBomSubStatus(s.Status),
							RefCost:        decPtr(itemRefUnitCost(si)),
							Remark:         s.Remark,
						})
					}
				}
			}

			// 决定展开的子 BOM：override(bomItemID) > override(childItemID) > bi.ChildBomID > default sub BOM
			var activeSubBom *model.Bom
			if opts.ChildBomOverrides != nil {
				if ovID, ok := opts.ChildBomOverrides[bi.ID]; ok {
					if b, exists := bomByID[ovID]; exists && b.ParentItemID == bi.ChildItemID {
						cp := b
						activeSubBom = &cp
					}
				} else if ovID, ok := opts.ChildBomOverrides[bi.ChildItemID]; ok {
					if b, exists := bomByID[ovID]; exists && b.ParentItemID == bi.ChildItemID {
						cp := b
						activeSubBom = &cp
					}
				}
			}
			if activeSubBom == nil && bi.ChildBomID != nil && *bi.ChildBomID != uuid.Nil {
				if b, exists := bomByID[*bi.ChildBomID]; exists {
					cp := b
					activeSubBom = &cp
				}
			}
			if activeSubBom == nil {
				activeSubBom = pickDefaultSubBom(bi.ChildItemID)
			}

			if activeSubBom != nil {
				aid := activeSubBom.ID
				node.ActiveChildBomID = &aid
				node.ActiveChildBomCode = activeSubBom.BomCode
				node.ActiveChildBomName = activeSubBom.BomName
				node.ActiveChildBomVersion = activeSubBom.Version
				node.ActiveChildBomDocStatus = activeSubBom.DocStatus
				node.ActiveChildBomUsedByCount = len(usedByParentBoms[activeSubBom.ID])

				if path[bi.ChildItemID] {
					node.CycleDetected = true
				} else if level < maxDepth {
					path[bi.ChildItemID] = true
					node.Children = buildChildren(activeSubBom.ID, level+1, path)
					delete(path, bi.ChildItemID)
				}
			}

			nodes = append(nodes, node)
		}
		return nodes
	}

	rootBoms := bomsByParent[rootItem.ID]
	var defaultBomID *uuid.UUID
	for _, b := range rootBoms {
		if b.IsDefault && b.DocStatus == docstate.Approved {
			id := b.ID
			defaultBomID = &id
			break
		}
	}

	targetBoms := rootBoms
	if opts.BomID != nil && *opts.BomID != uuid.Nil {
		filtered := make([]model.Bom, 0, 1)
		for _, b := range rootBoms {
			if b.ID == *opts.BomID {
				filtered = append(filtered, b)
				break
			}
		}
		targetBoms = filtered
	}

	branches := make([]BomMindMapBomBranch, 0, len(targetBoms))
	for _, b := range targetBoms {
		lines := bomItems[b.ID]
		subCount := 0
		for _, li := range lines {
			subCount += len(subsByBomItem[li.ID])
		}
		exclTax, inclTax := calcBomEstCost(b, lines, items, units, uomRates, taxRates, defaultTaxRate)
		customAttrs := b.CustomAttrs
		if customAttrs == nil {
			customAttrs = model.JSONMap{}
		}
		srcCode := ""
		if b.SourceBomID != nil {
			if sb, ok := bomByID[*b.SourceBomID]; ok {
				srcCode = sb.BomCode
			}
		}
		coverFileID := b.CoverFileID
		if coverFileID == nil {
			coverFileID = rootItem.CoverFileID
		}
		path := map[uuid.UUID]bool{rootItem.ID: true}
		branches = append(branches, BomMindMapBomBranch{
			ID:              b.ID,
			BomCode:         b.BomCode,
			BomName:         b.BomName,
			BomType:         b.BomType,
			Version:         b.Version,
			IsDefault:       b.IsDefault,
			DocStatus:       b.DocStatus,
			BaseQty:         b.BaseQty,
			CoverFileID:     coverFileID,
			SourceBomID:     b.SourceBomID,
			SourceBomCode:   srcCode,
			CustomAttrs:     customAttrs,
			ItemCount:       len(lines),
			SubstituteCount: subCount,
			EstCostExclTax:  decPtr(exclTax),
			EstCostInclTax:  decPtr(inclTax),
			Remark:          b.Remark,
			Children:        buildChildren(b.ID, 1, path),
		})
	}

	return &BomMindMapResp{
		ItemID:       rootItem.ID,
		ItemCode:     rootItem.ItemCode,
		ItemName:     rootItem.ItemName,
		Spec:         rootItem.Spec,
		Model:        rootItem.Model,
		ItemType:     rootItem.ItemType,
		SupplyType:   rootItem.SupplyType,
		BaseUnitName: units[rootItem.BaseUnitID].UnitName,
		CoverFileID:  rootItem.CoverFileID,
		BomCount:     len(rootBoms),
		DefaultBomID: defaultBomID,
		Boms:         branches,
	}
}

// ============================================================================
// Service 方法：脑图查询 / BOM 克隆 / 物料 BOM 摘要聚合
// ============================================================================

func (s *Service) GetItemBomMindMap(ctx context.Context, itemID uuid.UUID, opts BomMindMapOpts) (*BomMindMapResp, error) {
	var rootItem model.Item
	if err := pgdb.DB(ctx).Where("id = ?", itemID).First(&rootItem).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.itemNotFound")
		}
		return nil, err
	}

	q := pgdb.DB(ctx).Model(&model.Bom{})
	if !opts.IncludeVoided {
		q = q.Where("doc_status <> ?", docstate.Voided)
	}
	var allBoms []model.Bom
	if err := q.Find(&allBoms).Error; err != nil {
		return nil, err
	}

	bomIDs := make([]uuid.UUID, 0, len(allBoms))
	itemIDs := []uuid.UUID{rootItem.ID}
	for _, b := range allBoms {
		bomIDs = append(bomIDs, b.ID)
		itemIDs = append(itemIDs, b.ParentItemID)
	}

	linesByBom := make(map[uuid.UUID][]model.BomItem, len(allBoms))
	subsByItem := make(map[uuid.UUID][]model.BomSubstitute)
	unitIDs := []uuid.UUID{rootItem.BaseUnitID}
	whIDs := make([]uuid.UUID, 0)

	if len(bomIDs) > 0 {
		var allLines []model.BomItem
		if err := pgdb.DB(ctx).Where("bom_id IN ?", bomIDs).Order("sort ASC, line_no ASC, created_at ASC").Find(&allLines).Error; err != nil {
			return nil, err
		}
		for _, li := range allLines {
			linesByBom[li.BomID] = append(linesByBom[li.BomID], li)
			itemIDs = append(itemIDs, li.ChildItemID)
			unitIDs = append(unitIDs, li.UnitID)
			if li.IssueWhID != nil {
				whIDs = append(whIDs, *li.IssueWhID)
			}
		}

		if opts.IncludeSubstitutes {
			var allSubs []model.BomSubstitute
			if err := pgdb.DB(ctx).Where("bom_id IN ?", bomIDs).Order("priority ASC, created_at ASC").Find(&allSubs).Error; err != nil {
				return nil, err
			}
			for _, sub := range allSubs {
				subsByItem[sub.BomItemID] = append(subsByItem[sub.BomItemID], sub)
				itemIDs = append(itemIDs, sub.SubItemID)
			}
		}
	}

	itemMap := s.LoadItemsMap(ctx, itemIDs)
	itemMap[rootItem.ID] = rootItem

	// 对 cover_file_id 为空的物料，兜底取 mdm_item_image 的首张图片
	var missingCoverIDs []uuid.UUID
	for id, it := range itemMap {
		if it.CoverFileID == nil || *it.CoverFileID == uuid.Nil {
			missingCoverIDs = append(missingCoverIDs, id)
		}
	}
	if len(missingCoverIDs) > 0 {
		var imgs []model.ItemImage
		if err := pgdb.DB(ctx).
			Select("item_id", "file_id").
			Where("item_id IN ?", missingCoverIDs).
			Order("is_cover DESC, sort ASC, created_at ASC").
			Find(&imgs).Error; err == nil {
			for _, img := range imgs {
				it, ok := itemMap[img.ItemID]
				if ok && (it.CoverFileID == nil || *it.CoverFileID == uuid.Nil) {
					fid := img.FileID
					it.CoverFileID = &fid
					itemMap[img.ItemID] = it
				}
			}
			if updatedRoot, ok := itemMap[rootItem.ID]; ok {
				rootItem.CoverFileID = updatedRoot.CoverFileID
			}
		}
	}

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

	resp := buildBomMindMapCore(
		rootItem,
		opts,
		allBoms,
		linesByBom,
		subsByItem,
		itemMap,
		unitMap,
		whNames,
		uomRates,
		taxRates,
		defTax,
	)
	if len(resp.Boms) > 0 {
		branchIDs := make([]uuid.UUID, len(resp.Boms))
		for i, b := range resp.Boms {
			branchIDs[i] = b.ID
		}
		type imgCntRow struct {
			BomID uuid.UUID
			Cnt   int
		}
		var imgCnts []imgCntRow
		if err := pgdb.DB(ctx).Model(&model.BomImage{}).
			Select("bom_id, COUNT(*) AS cnt").
			Where("bom_id IN ?", branchIDs).
			Group("bom_id").
			Scan(&imgCnts).Error; err == nil {
			cntMap := make(map[uuid.UUID]int, len(imgCnts))
			for _, r := range imgCnts {
				cntMap[r.BomID] = r.Cnt
			}
			for i := range resp.Boms {
				resp.Boms[i].ImageCount = cntMap[resp.Boms[i].ID]
			}
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// CloneBom 从源 BOM 克隆/派生新版本或定制版 BOM（深拷贝子件、替代料、图纸，状态置为草稿）。
func (s *Service) CloneBom(ctx context.Context, sourceID uuid.UUID, req CloneBomReq) (*BomResp, error) {
	var src model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", sourceID).First(&src).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.bomNotFound")
		}
		return nil, err
	}

	var srcItems []model.BomItem
	if err := pgdb.DB(ctx).Where("bom_id = ?", sourceID).Order("sort ASC, line_no ASC, created_at ASC").Find(&srcItems).Error; err != nil {
		return nil, err
	}
	var srcSubs []model.BomSubstitute
	if err := pgdb.DB(ctx).Where("bom_id = ?", sourceID).Order("priority ASC, created_at ASC").Find(&srcSubs).Error; err != nil {
		return nil, err
	}
	var srcImages []model.BomImage
	if err := pgdb.DB(ctx).Where("bom_id = ?", sourceID).Order("is_cover DESC, sort ASC, created_at ASC").Find(&srcImages).Error; err != nil {
		return nil, err
	}

	newCode := strings.TrimSpace(req.BomCode)
	if newCode == "" {
		newCode = fmt.Sprintf("%s-C%s", src.BomCode, time.Now().Format("060102150405"))
	}
	newName := strings.TrimSpace(req.BomName)
	if newName == "" {
		newName = src.BomName + " (派生)"
	}
	newType := NormalizeBomType(req.BomType)
	if strings.TrimSpace(req.BomType) == "" {
		newType = src.BomType
	}
	newVersion := strings.TrimSpace(req.Version)
	if newVersion == "" {
		newVersion = src.Version + "-C"
	}
	customAttrs := req.CustomAttrs
	if customAttrs == nil {
		customAttrs = model.JSONMap{}
		for k, v := range src.CustomAttrs {
			customAttrs[k] = v
		}
	}
	remark := strings.TrimSpace(req.Remark)
	if remark == "" {
		remark = src.Remark
	}

	subsByItem := make(map[uuid.UUID][]model.BomSubstitute)
	for _, sub := range srcSubs {
		subsByItem[sub.BomItemID] = append(subsByItem[sub.BomItemID], sub)
	}

	itemReqs := make([]SaveBomItemReq, len(srcItems))
	for i, bi := range srcItems {
		subList := subsByItem[bi.ID]
		subReqs := make([]SaveBomSubstituteReq, len(subList))
		for j, sub := range subList {
			subReqs[j] = SaveBomSubstituteReq{
				SubItemID:      sub.SubItemID,
				ConversionRate: sub.ConversionRate,
				Priority:       sub.Priority,
				SubType:        sub.SubType,
				GroupNo:        sub.GroupNo,
				Status:         sub.Status,
				Remark:         sub.Remark,
			}
		}
		itemReqs[i] = SaveBomItemReq{
			LineNo:      bi.LineNo,
			ChildItemID: bi.ChildItemID,
			UnitID:      bi.UnitID,
			Qty:         bi.Qty,
			ScrapRate:   bi.ScrapRate,
			PositionNo:  bi.PositionNo,
			IsKey:       bi.IsKey,
			ItemRole:    bi.ItemRole,
			OptionGroup: bi.OptionGroup,
			Sort:        bi.Sort,
			IssueWhID:   bi.IssueWhID,
			ChildBomID:  bi.ChildBomID,
			Remark:      bi.Remark,
			Substitutes: subReqs,
		}
	}

	imgReqs := make([]SaveBomImageReq, len(srcImages))
	for i, img := range srcImages {
		imgReqs[i] = SaveBomImageReq{
			FileID:  img.FileID,
			Tag:     img.Tag,
			Caption: img.Caption,
			Version: newVersion,
			IsCover: img.IsCover,
			Sort:    img.Sort,
		}
	}

	srcID := src.ID
	return s.CreateBom(ctx, SaveBomReq{
		BomCode:       newCode,
		ParentItemID:  src.ParentItemID,
		BomName:       newName,
		BomType:       newType,
		Version:       newVersion,
		IsDefault:     req.IsDefault,
		BaseQty:       src.BaseQty,
		EffectiveFrom: src.EffectiveFrom,
		EffectiveTo:   src.EffectiveTo,
		CoverFileID:   src.CoverFileID,
		SourceBomID:   &srcID,
		CustomAttrs:   customAttrs,
		Remark:        remark,
		Items:         itemReqs,
		Images:        imgReqs,
	})
}

// loadItemBomSummaries 批量统计物料关联的有效 BOM 数量与默认 BOM 摘要（避免 N+1）。
func (s *Service) loadItemBomSummaries(ctx context.Context, itemIDs []uuid.UUID) map[uuid.UUID]ItemBomSummary {
	out := make(map[uuid.UUID]ItemBomSummary)
	ids := UniqueUUIDs(itemIDs)
	if len(ids) == 0 {
		return out
	}
	var boms []model.Bom
	if err := pgdb.DB(ctx).
		Select("id", "parent_item_id", "bom_code", "version", "is_default", "doc_status").
		Where("parent_item_id IN ? AND doc_status <> ?", ids, docstate.Voided).
		Find(&boms).Error; err != nil {
		return out
	}
	for _, b := range boms {
		cur := out[b.ParentItemID]
		cur.BomCount++
		if b.IsDefault && b.DocStatus == docstate.Approved {
			id := b.ID
			cur.DefaultBomID = &id
			cur.DefaultBomCode = b.BomCode
			cur.DefaultBomVersion = b.Version
		}
		out[b.ParentItemID] = cur
	}
	return out
}

// ============================================================================
// 跨级拖拽移动子件（原子事务 + 循环引用校验 + 可选自动新建草稿子 BOM）
// ============================================================================

type MoveBomItemReq struct {
	SourceBomID             uuid.UUID  `json:"sourceBomId" binding:"required"`
	BomItemID               uuid.UUID  `json:"bomItemId" binding:"required"`
	TargetBomID             *uuid.UUID `json:"targetBomId"`
	CreateChildBomForItemID *uuid.UUID `json:"createChildBomForItemId"`
	TargetParentBomItemID   *uuid.UUID `json:"targetParentBomItemId"`
}

type MoveBomItemResp struct {
	TargetBomID      uuid.UUID `json:"targetBomId"`
	CreatedChildBom  bool      `json:"createdChildBom"`
	CreatedChildCode string    `json:"createdChildCode,omitempty"`
}

func isBomEditableStatus(status string) bool {
	return status == docstate.Draft || status == docstate.Rejected
}

func (s *Service) MoveBomItem(ctx context.Context, req MoveBomItemReq) (*MoveBomItemResp, error) {
	if req.SourceBomID == uuid.Nil || req.BomItemID == uuid.Nil {
		return nil, httpx.BadRequest("源 BOM 与子件行 ID 不能为空")
	}
	if (req.TargetBomID == nil || *req.TargetBomID == uuid.Nil) &&
		(req.CreateChildBomForItemID == nil || *req.CreateChildBomForItemID == uuid.Nil) {
		return nil, httpx.BadRequest("必须指定目标 BOM 或自动创建子 BOM 的目标物料")
	}

	var res MoveBomItemResp
	err := s.InTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)

		var srcBom model.Bom
		if err := db.Where("id = ?", req.SourceBomID).First(&srcBom).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.bomNotFound")
			}
			return err
		}
		if !isBomEditableStatus(srcBom.DocStatus) {
			return httpx.BadRequest("源 BOM 非草稿/驳回态，无法移出子件")
		}

		var itemRow model.BomItem
		if err := db.Where("id = ? AND bom_id = ?", req.BomItemID, req.SourceBomID).First(&itemRow).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.BadRequest("未找到待移动的 BOM 子件行")
			}
			return err
		}

		var targetBom model.Bom
		if req.CreateChildBomForItemID != nil && *req.CreateChildBomForItemID != uuid.Nil {
			targetParentItemID := *req.CreateChildBomForItemID
			if targetParentItemID == itemRow.ChildItemID {
				return httpx.BadRequestKey("mdm.err.bomCycleDetected")
			}
			var parentItem model.Item
			if err := db.Where("id = ?", targetParentItemID).First(&parentItem).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return httpx.BadRequestKey("mdm.err.itemNotFound")
				}
				return err
			}
			if err := s.checkBomCycle(txCtx, uuid.Nil, targetParentItemID, []uuid.UUID{itemRow.ChildItemID}); err != nil {
				return err
			}
			newCode := fmt.Sprintf("BOM-%s-%s", parentItem.ItemCode, time.Now().Format("150405"))
			targetBom = model.Bom{
				BomCode:      newCode,
				ParentItemID: targetParentItemID,
				BomName:      parentItem.ItemName + " 子BOM",
				BomType:      model.BomTypeStandard,
				Version:      "V1.0",
				IsDefault:    false,
				BaseQty:      decimal.NewFromInt(1),
				DocStatus:    docstate.Draft,
				CustomAttrs:  model.JSONMap{},
			}
			if err := db.Create(&targetBom).Error; err != nil {
				return err
			}
			res.CreatedChildBom = true
			res.CreatedChildCode = targetBom.BomCode

			if req.TargetParentBomItemID != nil && *req.TargetParentBomItemID != uuid.Nil {
				var parentRow model.BomItem
				if err := db.Where("id = ?", *req.TargetParentBomItemID).First(&parentRow).Error; err == nil {
					var parentRowOwner model.Bom
					if err := db.Where("id = ?", parentRow.BomID).First(&parentRowOwner).Error; err == nil &&
						isBomEditableStatus(parentRowOwner.DocStatus) {
						if err := db.Model(&model.BomItem{}).
							Where("id = ?", parentRow.ID).
							Update("child_bom_id", targetBom.ID).Error; err != nil {
							return err
						}
					}
				}
			}
		} else {
			if *req.TargetBomID == req.SourceBomID {
				return httpx.BadRequest("目标 BOM 与源 BOM 相同")
			}
			if err := db.Where("id = ?", *req.TargetBomID).First(&targetBom).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return httpx.NotFoundKey("mdm.err.bomNotFound")
				}
				return err
			}
			if !isBomEditableStatus(targetBom.DocStatus) {
				return httpx.BadRequest("目标 BOM 非草稿/驳回态，无法移入子件")
			}
			if targetBom.ParentItemID == itemRow.ChildItemID {
				return httpx.BadRequestKey("mdm.err.bomCycleDetected")
			}
			// 校验目标 BOM 现有子件 + 新移入子件不会产生循环引用
			var existingLines []model.BomItem
			if err := db.Where("bom_id = ?", targetBom.ID).Find(&existingLines).Error; err != nil {
				return err
			}
			childIDs := make([]uuid.UUID, 0, len(existingLines)+1)
			for _, l := range existingLines {
				childIDs = append(childIDs, l.ChildItemID)
			}
			childIDs = append(childIDs, itemRow.ChildItemID)
			if err := s.checkBomCycle(txCtx, targetBom.ID, targetBom.ParentItemID, childIDs); err != nil {
				return err
			}
		}

		// 计算目标 BOM 新末尾排序号
		var targetCount int64
		if err := db.Model(&model.BomItem{}).Where("bom_id = ?", targetBom.ID).Count(&targetCount).Error; err != nil {
			return err
		}

		// 迁移 BomItem 与其关联 BomSubstitute
		if err := db.Model(&model.BomItem{}).
			Where("id = ?", itemRow.ID).
			Updates(map[string]any{
				"bom_id":  targetBom.ID,
				"line_no": int(targetCount) + 1,
				"sort":    int(targetCount),
			}).Error; err != nil {
			return err
		}
		if err := db.Model(&model.BomSubstitute{}).
			Where("bom_item_id = ?", itemRow.ID).
			Update("bom_id", targetBom.ID).Error; err != nil {
			return err
		}

		// 重排源 BOM 剩余行号
		var remainLines []model.BomItem
		if err := db.Where("bom_id = ?", req.SourceBomID).Order("sort ASC, line_no ASC, created_at ASC").Find(&remainLines).Error; err != nil {
			return err
		}
		for idx, rl := range remainLines {
			if err := db.Model(&model.BomItem{}).
				Where("id = ?", rl.ID).
				Updates(map[string]any{"line_no": idx + 1, "sort": idx}).Error; err != nil {
				return err
			}
		}

		res.TargetBomID = targetBom.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}
