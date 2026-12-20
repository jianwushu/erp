package service

import (
	"context"

	mdmapi "base-admin/modules/mdm/api"
	"github.com/google/uuid"
)

// InvOptionsResp 库存业务页面下拉精简聚合选项（避免前端直接调用受权限码保护的 mdm 列表接口）。
type InvOptionsResp struct {
	Items      []mdmapi.ItemOption     `json:"items"`
	Warehouses []mdmapi.WarehouseInfo  `json:"warehouses"`
	Categories []mdmapi.CategoryOption `json:"categories"`
	Locations  []mdmapi.LocationOption `json:"locations"`
}

// GetInvOptions 聚合库存业务页面所需的启用物料/仓库/分类/库位精简只读选项。
func (s *Service) GetInvOptions(ctx context.Context, warehouseID *uuid.UUID, itemKeyword string) (*InvOptionsResp, error) {
	out := &InvOptionsResp{
		Items:      []mdmapi.ItemOption{},
		Warehouses: []mdmapi.WarehouseInfo{},
		Categories: []mdmapi.CategoryOption{},
		Locations:  []mdmapi.LocationOption{},
	}
	if s.mdm == nil {
		return out, nil
	}
	items, err := s.mdm.ListActiveItems(ctx, itemKeyword, 500)
	if err != nil {
		return nil, err
	}
	out.Items = items

	cats, err := s.mdm.ListActiveCategories(ctx)
	if err != nil {
		return nil, err
	}
	out.Categories = cats

	whs, err := s.mdm.ListActiveWarehouses(ctx)
	if err != nil {
		return nil, err
	}
	scope, err := s.mdm.UserWarehouses(ctx)
	if err != nil {
		return nil, err
	}
	if scope.All {
		out.Warehouses = whs
	} else {
		allow := make(map[uuid.UUID]struct{}, len(scope.WarehouseIDs))
		for _, id := range scope.WarehouseIDs {
			allow[id] = struct{}{}
		}
		for _, wh := range whs {
			if _, ok := allow[wh.ID]; ok {
				out.Warehouses = append(out.Warehouses, wh)
			}
		}
	}

	locs, err := s.mdm.ListActiveLocations(ctx, warehouseID)
	if err != nil {
		return nil, err
	}
	out.Locations = locs
	return out, nil
}
