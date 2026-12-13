package service

import (
	"context"
	"sort"
	"strings"
	"time"

	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SupplyDemandView 逐笔流程中出入库单据明细视图。
type SupplyDemandView struct {
	invapi.SupplyDemandItem
	WhName   string `json:"whName,omitempty"`
	ItemCode string `json:"itemCode,omitempty"`
	ItemName string `json:"itemName,omitempty"`
}

// ProjectionDay 物料库存时间轴单日推演节点。
type ProjectionDay struct {
	Date           string                    `json:"date"`
	OpeningQty     decimal.Decimal           `json:"openingQty"`
	ExpectedInQty  decimal.Decimal           `json:"expectedInQty"`
	ExpectedOutQty decimal.Decimal           `json:"expectedOutQty"`
	EndingQty      decimal.Decimal           `json:"endingQty"`
	BelowZero      bool                      `json:"belowZero"`
	BelowSafety    bool                      `json:"belowSafety"`
	Details        []invapi.SupplyDemandItem `json:"details,omitempty"`
}

// ProjectionResp 物料库存时间轴推演响应。
type ProjectionResp struct {
	ItemID               uuid.UUID       `json:"itemId"`
	ItemCode             string          `json:"itemCode,omitempty"`
	ItemName             string          `json:"itemName,omitempty"`
	WarehouseID          *uuid.UUID      `json:"warehouseId,omitempty"`
	WhName               string          `json:"whName,omitempty"`
	Days                 int             `json:"days"`
	IncludeDraft         bool            `json:"includeDraft"`
	OpeningOnHandQty     decimal.Decimal `json:"openingOnHandQty"`
	OpeningReservedQty   decimal.Decimal `json:"openingReservedQty"`
	OpeningAvailableQty  decimal.Decimal `json:"openingAvailableQty"`
	SafetyStock          decimal.Decimal `json:"safetyStock"`
	FirstBelowZeroDate   string          `json:"firstBelowZeroDate,omitempty"`
	FirstBelowSafetyDate string          `json:"firstBelowSafetyDate,omitempty"`
	Timeline             []ProjectionDay `json:"timeline"`
}

// BuildProjectionTimeline 纯函数：按日汇总期初可用量 + 每日预计入/出明细 + 每日结余曲线与预警标志。
func BuildProjectionTimeline(
	startDate time.Time,
	days int,
	openingAvailable, safetyStock decimal.Decimal,
	sdItems []invapi.SupplyDemandItem,
) ProjectionResp {
	if days <= 0 {
		days = 30
	}
	if days > 180 {
		days = 180
	}
	base := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, startDate.Location())
	endExclusive := base.AddDate(0, 0, days)

	// 按日期分桶（早于起始日的在途/逾期单据归入第 0 天，避免漏算）
	buckets := make(map[string][]invapi.SupplyDemandItem, days)
	for _, sd := range sdItems {
		d := time.Date(sd.ExpectedDate.Year(), sd.ExpectedDate.Month(), sd.ExpectedDate.Day(), 0, 0, 0, 0, base.Location())
		if !d.Before(endExclusive) {
			continue
		}
		if d.Before(base) {
			d = base
		}
		key := d.Format("2006-01-02")
		buckets[key] = append(buckets[key], sd)
	}

	timeline := make([]ProjectionDay, 0, days)
	running := openingAvailable
	var firstZero, firstSafety string

	for i := 0; i < days; i++ {
		curDate := base.AddDate(0, 0, i)
		key := curDate.Format("2006-01-02")
		dayItems := buckets[key]
		sort.Slice(dayItems, func(a, b int) bool {
			return dayItems[a].BillNo < dayItems[b].BillNo
		})

		inQty := decimal.Zero
		outQty := decimal.Zero
		outUnres := decimal.Zero
		for _, sd := range dayItems {
			if sd.Direction == invapi.DirectionIn {
				inQty = inQty.Add(sd.Qty)
			} else if sd.Direction == invapi.DirectionOut {
				outQty = outQty.Add(sd.Qty)
				unres := sd.UnreservedQty
				if unres.IsZero() && sd.Qty.IsPositive() {
					unres = sd.Qty
				}
				outUnres = outUnres.Add(unres)
			}
		}

		openDay := running
		ending := openDay.Add(inQty).Sub(outUnres)
		running = ending

		belowZero := ending.IsNegative()
		belowSafety := safetyStock.IsPositive() && ending.LessThan(safetyStock)
		if belowZero && firstZero == "" {
			firstZero = key
		}
		if belowSafety && firstSafety == "" {
			firstSafety = key
		}

		timeline = append(timeline, ProjectionDay{
			Date:           key,
			OpeningQty:     openDay,
			ExpectedInQty:  inQty,
			ExpectedOutQty: outQty,
			EndingQty:      ending,
			BelowZero:      belowZero,
			BelowSafety:    belowSafety,
			Details:        dayItems,
		})
	}

	return ProjectionResp{
		Days:                 days,
		OpeningAvailableQty:  openingAvailable,
		SafetyStock:          safetyStock,
		FirstBelowZeroDate:   firstZero,
		FirstBelowSafetyDate: firstSafety,
		Timeline:             timeline,
	}
}

// QuerySupplyDemandView 查询逐笔流程中出入库单据明细（支持方向/仓库/物料/草稿过滤）。
func (s *Service) QuerySupplyDemandView(ctx context.Context, whID, itemID *uuid.UUID, direction string, includeDraft bool) ([]SupplyDemandView, error) {
	filter := invapi.SupplyDemandFilter{
		IncludeDraft: includeDraft,
	}
	if whID != nil {
		if err := s.checkWarehousePerm(ctx, *whID); err != nil {
			return nil, err
		}
		filter.WarehouseIDs = []uuid.UUID{*whID}
	} else if s.mdm != nil {
		scope, err := s.mdm.UserWarehouses(ctx)
		if err != nil {
			return nil, err
		}
		if !scope.All {
			if len(scope.WarehouseIDs) == 0 {
				return []SupplyDemandView{}, nil
			}
			filter.WarehouseIDs = scope.WarehouseIDs
		}
	}
	if itemID != nil {
		filter.ItemIDs = []uuid.UUID{*itemID}
	}

	items, err := s.ListSupplyDemand(ctx, filter)
	if err != nil {
		return nil, err
	}

	whIDs := make([]uuid.UUID, 0)
	itemIDs := make([]uuid.UUID, 0)
	whSeen := make(map[uuid.UUID]struct{})
	itemSeen := make(map[uuid.UUID]struct{})
	dir := strings.TrimSpace(direction)

	filtered := make([]invapi.SupplyDemandItem, 0, len(items))
	for _, it := range items {
		if dir != "" && it.Direction != dir {
			continue
		}
		filtered = append(filtered, it)
		if _, ok := whSeen[it.WarehouseID]; !ok {
			whSeen[it.WarehouseID] = struct{}{}
			whIDs = append(whIDs, it.WarehouseID)
		}
		if _, ok := itemSeen[it.ItemID]; !ok {
			itemSeen[it.ItemID] = struct{}{}
			itemIDs = append(itemIDs, it.ItemID)
		}
	}

	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo)
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if s.mdm != nil && len(filtered) > 0 {
		if m, err := s.mdm.GetWarehouses(ctx, whIDs); err == nil {
			whMap = m
		}
		if m, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
	}

	out := make([]SupplyDemandView, 0, len(filtered))
	for _, it := range filtered {
		out = append(out, SupplyDemandView{
			SupplyDemandItem: it,
			WhName:           whMap[it.WarehouseID].WhName,
			ItemCode:         itemMap[it.ItemID].ItemCode,
			ItemName:         itemMap[it.ItemID].ItemName,
		})
	}
	return out, nil
}

// GetProjection 生成指定物料（及可选仓库）的未来 N 天库存供需推演时间轴。
func (s *Service) GetProjection(ctx context.Context, itemID uuid.UUID, whID *uuid.UUID, days int, includeDraft bool) (*ProjectionResp, error) {
	if itemID == uuid.Nil {
		return nil, httpx.BadRequest("itemId 不能为空")
	}
	if days <= 0 {
		days = 30
	}
	if days > 180 {
		days = 180
	}

	var whIDs []uuid.UUID
	if whID != nil {
		if err := s.checkWarehousePerm(ctx, *whID); err != nil {
			return nil, err
		}
		whIDs = []uuid.UUID{*whID}
	} else if s.mdm != nil {
		scope, err := s.mdm.UserWarehouses(ctx)
		if err != nil {
			return nil, err
		}
		if !scope.All {
			whIDs = scope.WarehouseIDs
		}
	}

	availList, err := s.QueryAvailable(ctx, invapi.AvailableFilter{
		WarehouseIDs:        whIDs,
		ItemIDs:             []uuid.UUID{itemID},
		IncludeSupplyDemand: false,
	})
	if err != nil {
		return nil, err
	}

	onHand := decimal.Zero
	reserved := decimal.Zero
	available := decimal.Zero
	for _, a := range availList {
		onHand = onHand.Add(a.OnHandQty)
		reserved = reserved.Add(a.ReservedQty)
		available = available.Add(a.AvailableQty)
	}

	now := time.Now()
	toDate := now.AddDate(0, 0, days)
	sdItems, err := s.ListSupplyDemand(ctx, invapi.SupplyDemandFilter{
		WarehouseIDs: whIDs,
		ItemIDs:      []uuid.UUID{itemID},
		ToDate:       &toDate,
		IncludeDraft: includeDraft,
	})
	if err != nil {
		return nil, err
	}

	var itemInfo mdmapi.ItemInfo
	var whName string
	if s.mdm != nil {
		if m, err := s.mdm.GetItems(ctx, []uuid.UUID{itemID}); err == nil {
			itemInfo = m[itemID]
		}
		if whID != nil {
			if wh, err := s.mdm.GetWarehouse(ctx, *whID); err == nil && wh != nil {
				whName = wh.WhName
			}
		}
	}

	resp := BuildProjectionTimeline(now, days, available, itemInfo.SafetyStock, sdItems)
	resp.ItemID = itemID
	resp.ItemCode = itemInfo.ItemCode
	resp.ItemName = itemInfo.ItemName
	resp.WarehouseID = whID
	resp.WhName = whName
	resp.IncludeDraft = includeDraft
	resp.OpeningOnHandQty = onHand
	resp.OpeningReservedQty = reserved
	return &resp, nil
}
