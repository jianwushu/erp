package service

import (
	"context"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/internal/whhelper"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type whLocPair = whhelper.WhLocPair

func resolveLineWarehouse(lineWh *uuid.UUID, itemDefaultWh *uuid.UUID, headWh uuid.UUID) uuid.UUID {
	return whhelper.ResolveLineWarehouse(lineWh, itemDefaultWh, headWh)
}

func resolveOrderLineWarehouse(lineWh *uuid.UUID, itemDefaultWh *uuid.UUID, headWh *uuid.UUID) *uuid.UUID {
	return whhelper.ResolveOrderLineWarehouse(lineWh, itemDefaultWh, headWh)
}

func (s *Service) checkWarehousesPerm(ctx context.Context, whIDs ...uuid.UUID) error {
	return whhelper.CheckAllAllowed(ctx, s.mdm, s.assertWarehouseAllowed, whIDs...)
}

func (s *Service) checkAnyWarehousePerm(ctx context.Context, whIDs ...uuid.UUID) error {
	return whhelper.CheckAnyAllowed(ctx, s.mdm, httpx.Forbidden("当前角色无该仓库操作权限"), whIDs...)
}

func (s *Service) applyMultiWarehouseScope(ctx context.Context, db *gorm.DB, headTable, itemTable, fkCol string) (*gorm.DB, error) {
	return whhelper.ApplyMultiWarehouseScope(ctx, s.mdm, db, headTable, itemTable, fkCol)
}

func applyMultiWarehouseFilter(db *gorm.DB, headTable, itemTable, fkCol string, whID uuid.UUID) *gorm.DB {
	return whhelper.ApplyMultiWarehouseFilter(db, headTable, itemTable, fkCol, whID)
}

func (s *Service) validateLineLocations(ctx context.Context, pairs []whLocPair) error {
	return whhelper.ValidateLineLocations(ctx, s.mdm, pairs)
}

func loadDocWarehouseIDs(ctx context.Context, itemModel any, fkCol string, docIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	return whhelper.LoadDocWarehouseIDs(ctx, itemModel, fkCol, docIDs)
}

func collectWarehouseNames(whIDs []uuid.UUID, whMap map[uuid.UUID]mdmapi.WarehouseInfo) []string {
	return whhelper.CollectWarehouseNames(whIDs, whMap)
}

func uuidPtrValue(p *uuid.UUID) uuid.UUID {
	return whhelper.UUIDPtrValue(p)
}
