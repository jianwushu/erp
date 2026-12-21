package service

import (
	"context"
	"strings"

	invapi "base-admin/modules/scm/inv/api"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
)

// OrderStockPickFilter 销售订单库存选择器查询条件。
type OrderStockPickFilter struct {
	Keyword     string
	WarehouseID *uuid.UUID
	ItemID      *uuid.UUID
	OnlyNonZero bool
	Page        int
	PageSize    int
}

// ListOrderStockOptions 销售录单库存选择器：按仓库+物料汇总分页查询现存/预留/可用/在途。
// 遵循 L4 仓库权限；聚合逻辑由 inv 库存核心提供，只返回数量字段（不含成本），无 inv:stock:list 权限也可用。
func (s *Service) ListOrderStockOptions(ctx context.Context, f OrderStockPickFilter) ([]invapi.StockPickRow, int64, error) {
	if f.WarehouseID != nil && *f.WarehouseID != uuid.Nil {
		if err := s.assertWarehouseAllowed(ctx, *f.WarehouseID); err != nil {
			return nil, 0, err
		}
	}
	if s.inv == nil {
		return nil, 0, httpx.Internal("库存模块未就绪，无法查询库存", nil)
	}
	return s.inv.QueryStockPick(ctx, invapi.StockPickFilter{
		Keyword:     strings.TrimSpace(f.Keyword),
		WarehouseID: f.WarehouseID,
		ItemID:      f.ItemID,
		OnlyNonZero: f.OnlyNonZero,
		Page:        f.Page,
		PageSize:    f.PageSize,
	})
}
