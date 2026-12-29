package whhelper

import (
	"context"
	"fmt"

	mdmapi "base-admin/modules/erp/mdm/api"
	invapi "base-admin/modules/erp/inv/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WhLocPair 表示单据明细行的 (行号, 仓库ID, 库位ID) 组合，用于批量归属校验。
type WhLocPair struct {
	LineNo int
	WhID   uuid.UUID
	LocID  uuid.UUID
}

// ResolveLineWarehouse 解析明细行仓库：行手工指定 > 物料默认仓 > 表头默认仓。
func ResolveLineWarehouse(lineWh *uuid.UUID, itemDefaultWh *uuid.UUID, headWh uuid.UUID) uuid.UUID {
	if lineWh != nil && *lineWh != uuid.Nil {
		return *lineWh
	}
	if itemDefaultWh != nil && *itemDefaultWh != uuid.Nil {
		return *itemDefaultWh
	}
	return headWh
}

// ResolveOrderLineWarehouse 解析订单明细行仓库（允许为空）。
func ResolveOrderLineWarehouse(lineWh *uuid.UUID, itemDefaultWh *uuid.UUID, headWh *uuid.UUID) *uuid.UUID {
	if lineWh != nil && *lineWh != uuid.Nil {
		id := *lineWh
		return &id
	}
	if itemDefaultWh != nil && *itemDefaultWh != uuid.Nil {
		id := *itemDefaultWh
		return &id
	}
	if headWh != nil && *headWh != uuid.Nil {
		id := *headWh
		return &id
	}
	return nil
}

// CheckAllAllowed 校验当前用户对给定仓库集合全部具有操作权限（写/删/审/反审）。
func CheckAllAllowed(ctx context.Context, mdm mdmapi.Service, checkOne func(context.Context, uuid.UUID) error, whIDs ...uuid.UUID) error {
	if mdm == nil {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(whIDs))
	for _, id := range whIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if err := checkOne(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// CheckAnyAllowed 校验当前用户至少对单据涉及的某个仓库具有权限（只读查看场景）。
func CheckAnyAllowed(ctx context.Context, mdm mdmapi.Service, deniedErr error, whIDs ...uuid.UUID) error {
	if mdm == nil {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(whIDs))
	validCount := 0
	for _, id := range whIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		validCount++
		ok, err := mdm.AllowsWarehouse(ctx, id)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	if validCount == 0 {
		return nil
	}
	return deniedErr
}

// ApplyMultiWarehouseScope 在列表查询中按 L4 仓库数据权限过滤：
// 只要表头仓库或任意一条明细行仓库在用户允许范围内即视为可见。
func ApplyMultiWarehouseScope(ctx context.Context, mdm mdmapi.Service, db *gorm.DB, headTable, itemTable, fkCol string) (*gorm.DB, error) {
	if mdm == nil {
		return db, nil
	}
	scope, err := mdm.UserWarehouses(ctx)
	if err != nil {
		return nil, err
	}
	if scope.All {
		return db, nil
	}
	if len(scope.WarehouseIDs) == 0 {
		return db.Where("1 = 0"), nil
	}
	cond := fmt.Sprintf("(%s.warehouse_id IN ? OR EXISTS (SELECT 1 FROM %s i WHERE i.%s = %s.id AND i.warehouse_id IN ?))", headTable, itemTable, fkCol, headTable)
	return db.Where(cond, scope.WarehouseIDs, scope.WarehouseIDs), nil
}

// ApplyMultiWarehouseFilter 列表按指定仓库筛选（命中表头仓库或任意明细行仓库）。
func ApplyMultiWarehouseFilter(db *gorm.DB, headTable, itemTable, fkCol string, whID uuid.UUID) *gorm.DB {
	cond := fmt.Sprintf("(%s.warehouse_id = ? OR EXISTS (SELECT 1 FROM %s i WHERE i.%s = %s.id AND i.warehouse_id = ?))", headTable, itemTable, fkCol, headTable)
	return db.Where(cond, whID, whID)
}

// ValidateLineLocations 批量校验所有非零库位均存在且归属对应明细行仓库。
func ValidateLineLocations(ctx context.Context, mdm mdmapi.Service, pairs []WhLocPair) error {
	if mdm == nil || len(pairs) == 0 {
		return nil
	}
	locIDs := make([]uuid.UUID, 0, len(pairs))
	seen := make(map[uuid.UUID]struct{}, len(pairs))
	for _, p := range pairs {
		if p.LocID == uuid.Nil || p.LocID == invapi.ZeroUUID {
			continue
		}
		if _, ok := seen[p.LocID]; ok {
			continue
		}
		seen[p.LocID] = struct{}{}
		locIDs = append(locIDs, p.LocID)
	}
	if len(locIDs) == 0 {
		return nil
	}
	locMap, err := mdm.GetLocations(ctx, locIDs)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if p.LocID == uuid.Nil || p.LocID == invapi.ZeroUUID {
			continue
		}
		loc, ok := locMap[p.LocID]
		if !ok {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行所选库位不存在", p.LineNo))
		}
		if loc.WarehouseID != p.WhID {
			return httpx.BadRequest(fmt.Sprintf("第 %d 行所选库位不属于该行仓库", p.LineNo))
		}
	}
	return nil
}

type docWhRow struct {
	DocID       uuid.UUID  `gorm:"column:doc_id"`
	WarehouseID *uuid.UUID `gorm:"column:warehouse_id"`
}

// LoadDocWarehouseIDs 批量获取每张单据明细涉及的去重仓库 ID（按行号顺序）。
func LoadDocWarehouseIDs(ctx context.Context, itemModel any, fkCol string, docIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID, len(docIDs))
	if len(docIDs) == 0 {
		return out, nil
	}
	var rows []docWhRow
	if err := pgdb.DB(ctx).Model(itemModel).
		Select(fkCol+" AS doc_id, warehouse_id").
		Where(fkCol+" IN ? AND warehouse_id IS NOT NULL", docIDs).
		Order("line_no ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	seenByDoc := make(map[uuid.UUID]map[uuid.UUID]struct{}, len(docIDs))
	for _, r := range rows {
		if r.WarehouseID == nil || *r.WarehouseID == uuid.Nil {
			continue
		}
		seen := seenByDoc[r.DocID]
		if seen == nil {
			seen = make(map[uuid.UUID]struct{})
			seenByDoc[r.DocID] = seen
		}
		if _, ok := seen[*r.WarehouseID]; ok {
			continue
		}
		seen[*r.WarehouseID] = struct{}{}
		out[r.DocID] = append(out[r.DocID], *r.WarehouseID)
	}
	return out, nil
}

// CollectWarehouseNames 将仓库 ID 列表转换为去重后的仓库名称列表。
func CollectWarehouseNames(whIDs []uuid.UUID, whMap map[uuid.UUID]mdmapi.WarehouseInfo) []string {
	if len(whIDs) == 0 {
		return nil
	}
	names := make([]string, 0, len(whIDs))
	seen := make(map[string]struct{}, len(whIDs))
	for _, id := range whIDs {
		if wh, ok := whMap[id]; ok && wh.WhName != "" {
			if _, dup := seen[wh.WhName]; dup {
				continue
			}
			seen[wh.WhName] = struct{}{}
			names = append(names, wh.WhName)
		}
	}
	return names
}

// UUIDPtrValue 安全解引用 UUID 指针。
func UUIDPtrValue(p *uuid.UUID) uuid.UUID {
	if p == nil {
		return uuid.Nil
	}
	return *p
}
