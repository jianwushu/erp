package service

import (
	"context"
	"time"

	invapi "base-admin/modules/inv/api"
	"base-admin/modules/inv/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

// ============================================================================
// 内置供需推演数据源：inv.docs（库内待审出入库单 + 两步调拨在途单）
// ============================================================================

type invDocsSupplyDemandProvider struct {
	svc *Service
}

// NewDocsSupplyDemandProvider 创建内置库内单据供需数据源 Provider。
func NewDocsSupplyDemandProvider(svc *Service) invapi.SupplyDemandProvider {
	return &invDocsSupplyDemandProvider{svc: svc}
}

func (p *invDocsSupplyDemandProvider) Name() string { return "inv.docs" }

func (p *invDocsSupplyDemandProvider) ListSupplyDemand(ctx context.Context, filter invapi.SupplyDemandFilter) ([]invapi.SupplyDemandItem, error) {
	db := pgdb.DB(ctx)
	statuses := []string{docstate.Pending}
	if filter.IncludeDraft {
		statuses = append(statuses, docstate.Draft)
	}

	whSet := uuidSet(filter.WarehouseIDs)
	itemSet := uuidSet(filter.ItemIDs)
	matchDate := func(d time.Time) bool {
		if filter.FromDate != nil && d.Before(*filter.FromDate) {
			return false
		}
		if filter.ToDate != nil && d.After(*filter.ToDate) {
			return false
		}
		return true
	}
	matchWh := func(id uuid.UUID) bool {
		return len(whSet) == 0 || hasUUID(whSet, id)
	}
	matchItem := func(id uuid.UUID) bool {
		return len(itemSet) == 0 || hasUUID(itemSet, id)
	}
	stageOf := func(docStatus string) string {
		if docStatus == docstate.Draft {
			return invapi.SupplyDemandStageDraft
		}
		return invapi.SupplyDemandStagePendingAudit
	}

	var out []invapi.SupplyDemandItem

	// 1. 期初库存单（in）
	var inits []model.InvInit
	qInit := db.Where("doc_status IN ?", statuses)
	if len(filter.WarehouseIDs) > 0 {
		qInit = qInit.Where("warehouse_id IN ?", filter.WarehouseIDs)
	}
	if err := qInit.Find(&inits).Error; err == nil && len(inits) > 0 {
		docMap := make(map[uuid.UUID]model.InvInit, len(inits))
		ids := make([]uuid.UUID, 0, len(inits))
		for _, d := range inits {
			if matchDate(d.BillDate) {
				docMap[d.ID] = d
				ids = append(ids, d.ID)
			}
		}
		if len(ids) > 0 {
			var lines []model.InvInitItem
			if err := db.Where("init_id IN ?", ids).Find(&lines).Error; err == nil {
				for _, ln := range lines {
					if !matchItem(ln.ItemID) {
						continue
					}
					d := docMap[ln.InitID]
					out = append(out, invapi.SupplyDemandItem{
						Direction:    invapi.DirectionIn,
						Stage:        stageOf(d.DocStatus),
						BillType:     billtype.InvInit,
						BillID:       d.ID,
						BillNo:       d.BillNo,
						BillLineID:   ln.ID,
						WarehouseID:  d.WarehouseID,
						ItemID:       ln.ItemID,
						ExpectedDate: d.BillDate,
						Qty:          ln.Qty,
						OwnerID:      d.CreatedBy,
					})
				}
			}
		}
	}

	// 2. 其他入库单（in）
	var otherIns []model.InvOtherIn
	qIn := db.Where("doc_status IN ?", statuses)
	if len(filter.WarehouseIDs) > 0 {
		qIn = qIn.Where("warehouse_id IN ?", filter.WarehouseIDs)
	}
	if err := qIn.Find(&otherIns).Error; err == nil && len(otherIns) > 0 {
		docMap := make(map[uuid.UUID]model.InvOtherIn, len(otherIns))
		ids := make([]uuid.UUID, 0, len(otherIns))
		for _, d := range otherIns {
			if matchDate(d.BillDate) {
				docMap[d.ID] = d
				ids = append(ids, d.ID)
			}
		}
		if len(ids) > 0 {
			var lines []model.InvOtherInItem
			if err := db.Where("other_in_id IN ?", ids).Find(&lines).Error; err == nil {
				for _, ln := range lines {
					if !matchItem(ln.ItemID) {
						continue
					}
					d := docMap[ln.OtherInID]
					out = append(out, invapi.SupplyDemandItem{
						Direction:    invapi.DirectionIn,
						Stage:        stageOf(d.DocStatus),
						BillType:     billtype.InvOtherIn,
						BillID:       d.ID,
						BillNo:       d.BillNo,
						BillLineID:   ln.ID,
						WarehouseID:  d.WarehouseID,
						ItemID:       ln.ItemID,
						ExpectedDate: d.BillDate,
						Qty:          ln.Qty,
						OwnerID:      d.HandlerID,
					})
				}
			}
		}
	}

	// 3. 其他出库单（out）
	var otherOuts []model.InvOtherOut
	qOut := db.Where("doc_status IN ?", statuses)
	if len(filter.WarehouseIDs) > 0 {
		qOut = qOut.Where("warehouse_id IN ?", filter.WarehouseIDs)
	}
	if err := qOut.Find(&otherOuts).Error; err == nil && len(otherOuts) > 0 {
		docMap := make(map[uuid.UUID]model.InvOtherOut, len(otherOuts))
		ids := make([]uuid.UUID, 0, len(otherOuts))
		for _, d := range otherOuts {
			if matchDate(d.BillDate) {
				docMap[d.ID] = d
				ids = append(ids, d.ID)
			}
		}
		if len(ids) > 0 {
			var lines []model.InvOtherOutItem
			if err := db.Where("other_out_id IN ?", ids).Find(&lines).Error; err == nil {
				for _, ln := range lines {
					if !matchItem(ln.ItemID) {
						continue
					}
					d := docMap[ln.OtherOutID]
					out = append(out, invapi.SupplyDemandItem{
						Direction:     invapi.DirectionOut,
						Stage:         stageOf(d.DocStatus),
						BillType:      billtype.InvOtherOut,
						BillID:        d.ID,
						BillNo:        d.BillNo,
						BillLineID:    ln.ID,
						WarehouseID:   d.WarehouseID,
						ItemID:        ln.ItemID,
						ExpectedDate:  d.BillDate,
						Qty:           ln.Qty,
						UnreservedQty: ln.Qty,
						OwnerID:       d.HandlerID,
					})
				}
			}
		}
	}

	// 4. 调拨单（待审/草稿：源仓出 + 目标仓入；已审两步在途：目标仓 open_order 入）
	var transfers []model.InvTransfer
	if err := db.Where("doc_status IN ? OR (doc_status = ? AND transfer_mode = ? AND in_status = ?)",
		statuses, docstate.Approved, model.TransferModeTwoStep, model.TransferInStatusInTransit,
	).Find(&transfers).Error; err == nil && len(transfers) > 0 {
		docMap := make(map[uuid.UUID]model.InvTransfer, len(transfers))
		ids := make([]uuid.UUID, 0, len(transfers))
		for _, d := range transfers {
			if matchDate(d.BillDate) && (matchWh(d.FromWhID) || matchWh(d.ToWhID)) {
				docMap[d.ID] = d
				ids = append(ids, d.ID)
			}
		}
		if len(ids) > 0 {
			var lines []model.InvTransferItem
			if err := db.Where("transfer_id IN ?", ids).Find(&lines).Error; err == nil {
				for _, ln := range lines {
					if !matchItem(ln.ItemID) {
						continue
					}
					d := docMap[ln.TransferID]
					if d.DocStatus == docstate.Approved && d.InStatus == model.TransferInStatusInTransit {
						if matchWh(d.ToWhID) {
							out = append(out, invapi.SupplyDemandItem{
								Direction:    invapi.DirectionIn,
								Stage:        invapi.SupplyDemandStageOpenOrder,
								BillType:     billtype.InvTransfer,
								BillID:       d.ID,
								BillNo:       d.BillNo,
								BillLineID:   ln.ID,
								WarehouseID:  d.ToWhID,
								ItemID:       ln.ItemID,
								ExpectedDate: d.BillDate,
								Qty:          ln.Qty,
								OwnerID:      d.CreatedBy,
							})
						}
					} else {
						st := stageOf(d.DocStatus)
						if matchWh(d.FromWhID) {
							out = append(out, invapi.SupplyDemandItem{
								Direction:     invapi.DirectionOut,
								Stage:         st,
								BillType:      billtype.InvTransfer,
								BillID:        d.ID,
								BillNo:        d.BillNo,
								BillLineID:    ln.ID,
								WarehouseID:   d.FromWhID,
								ItemID:        ln.ItemID,
								ExpectedDate:  d.BillDate,
								Qty:           ln.Qty,
								UnreservedQty: ln.Qty,
								OwnerID:       d.CreatedBy,
							})
						}
						if matchWh(d.ToWhID) {
							out = append(out, invapi.SupplyDemandItem{
								Direction:    invapi.DirectionIn,
								Stage:        st,
								BillType:     billtype.InvTransfer,
								BillID:       d.ID,
								BillNo:       d.BillNo,
								BillLineID:   ln.ID,
								WarehouseID:  d.ToWhID,
								ItemID:       ln.ItemID,
								ExpectedDate: d.BillDate,
								Qty:          ln.Qty,
								OwnerID:      d.CreatedBy,
							})
						}
					}
				}
			}
		}
	}

	return out, nil
}
