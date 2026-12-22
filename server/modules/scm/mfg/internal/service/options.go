package service

import (
	"context"
	"strings"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ListBomOptionsByParent 返回产成品已审核生效的 BOM 精简只读选项（供生产订单选 BOM，无需 mdm:bom:list）。
func (s *Service) ListBomOptionsByParent(ctx context.Context, parentItemID uuid.UUID) ([]mdmapi.BomSummary, error) {
	if s.mdm == nil {
		return []mdmapi.BomSummary{}, nil
	}
	return s.mdm.ListActiveBomsByParent(ctx, parentItemID)
}

// MfgOrderOption 生产工单精简只读选项（供领料/退料/完工入库/变更单选源工单，无需 mfg:order:list）。
type MfgOrderOption struct {
	ID           uuid.UUID       `json:"id"`
	BillNo       string          `json:"billNo"`
	ItemID       uuid.UUID       `json:"itemId"`
	ItemCode     string          `json:"itemCode"`
	ItemName     string          `json:"itemName"`
	UnitID       uuid.UUID       `json:"unitId"`
	PlanQty      decimal.Decimal `json:"planQty"`
	CompletedQty decimal.Decimal `json:"completedQty"`
	DocStatus    string          `json:"docStatus"`
	MfgStatus    string          `json:"mfgStatus"`
	TargetWhID   *uuid.UUID      `json:"targetWhId,omitempty"`
	PlanTrackNo  string          `json:"planTrackNo,omitempty"`
}

// ListOrderOptions 返回精简生产工单下拉选项。
func (s *Service) ListOrderOptions(ctx context.Context, keyword, mfgStatus string) ([]MfgOrderOption, error) {
	db := pgdb.DB(ctx).Model(&model.MfgOrder{}).Where("doc_status = ?", "approved")
	if st := strings.TrimSpace(mfgStatus); st != "" {
		db = db.Where("mfg_status = ?", st)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		db = db.Where("bill_no ILIKE ? OR plan_track_no ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	var orders []model.MfgOrder
	if err := db.Order("created_at DESC").Limit(200).Find(&orders).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uuid.UUID, 0, len(orders))
	for _, o := range orders {
		itemIDs = append(itemIDs, o.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]MfgOrderOption, 0, len(orders))
	for _, o := range orders {
		it := itemMap[o.ItemID]
		out = append(out, MfgOrderOption{
			ID:           o.ID,
			BillNo:       o.BillNo,
			ItemID:       o.ItemID,
			ItemCode:     it.ItemCode,
			ItemName:     it.ItemName,
			UnitID:       o.UnitID,
			PlanQty:      o.PlanQty,
			CompletedQty: o.CompletedQty,
			DocStatus:    o.DocStatus,
			MfgStatus:    o.MfgStatus,
			TargetWhID:   o.TargetWhID,
			PlanTrackNo:  o.PlanTrackNo,
		})
	}
	return out, nil
}
