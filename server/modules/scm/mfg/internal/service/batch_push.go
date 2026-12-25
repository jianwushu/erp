package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BatchPushPickSourceAlloc 领料行来源 BOM 分摊量。
type BatchPushPickSourceAlloc struct {
	SrcID     uuid.UUID       `json:"srcId" binding:"required"`
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty" binding:"required"`
}

// BatchPushPickLineReq 单条领料明细行。
type BatchPushPickLineReq struct {
	WarehouseID *uuid.UUID                 `json:"warehouseId"`
	Remark      string                     `json:"remark"`
	Sources     []BatchPushPickSourceAlloc `json:"sources" binding:"required,min=1"`
}

// BatchPushPickTargetReq 单张生产领料草稿。
type BatchPushPickTargetReq struct {
	WarehouseID *uuid.UUID             `json:"warehouseId"`
	BillDate    *time.Time             `json:"billDate"`
	Remark      string                 `json:"remark"`
	Items       []BatchPushPickLineReq `json:"items" binding:"required,min=1"`
}

// BatchPushPickReq 生产工单手动拆单下推领料请求（单事务生成 1~N 张领料草稿）。
type BatchPushPickReq struct {
	Targets []BatchPushPickTargetReq `json:"targets" binding:"required,min=1"`
}

// BatchPushPickBillSummary 生成的领料草稿摘要。
type BatchPushPickBillSummary struct {
	ID        uuid.UUID       `json:"id"`
	BillNo    string          `json:"billNo"`
	DocStatus string          `json:"docStatus"`
	LineCount int             `json:"lineCount"`
	TotalQty  decimal.Decimal `json:"totalQty"`
}

// BatchPushPickResp 批量拆单领料响应。
type BatchPushPickResp struct {
	Bills []BatchPushPickBillSummary `json:"bills"`
}

// BatchPushOrderToPicks 前台手动拆单：由单张已下达生产订单生成 1~N 张生产领料草稿（单事务原子性）。
func (s *Service) BatchPushOrderToPicks(ctx context.Context, orderID uuid.UUID, req BatchPushPickReq) (*BatchPushPickResp, error) {
	if len(req.Targets) == 0 {
		return nil, httpx.BadRequest("目标领料单列表不能为空")
	}

	resp := &BatchPushPickResp{Bills: make([]BatchPushPickBillSummary, 0, len(req.Targets))}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.MfgOrder
		if err := db.Where("id = ?", orderID).First(&head).Error; err != nil {
			return httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		if head.DocStatus != docstate.Approved || head.Closed {
			return httpx.BadRequest("仅已审核且未结案的生产订单允许下推领料")
		}
		if head.MfgStatus == docstate.MfgPlanned {
			return httpx.BadRequest("生产订单尚未下达，请先下达再下推领料")
		}
		if head.MfgStatus == docstate.MfgFinished || head.MfgStatus == docstate.MfgClosed {
			return httpx.BadRequest("已完工或已关闭的生产订单不允许继续下推领料")
		}

		var boms []model.MfgOrderBom
		if err := db.Where("order_id = ?", head.ID).Order("line_no ASC").Find(&boms).Error; err != nil {
			return err
		}
		bomMap := make(map[uuid.UUID]model.MfgOrderBom, len(boms))
		for _, b := range boms {
			bomMap[b.ID] = b
		}

		activeWhIDs := s.resolveActiveWhIDs(txCtx, head.TargetWhID)
		var defaultWh uuid.UUID
		if len(activeWhIDs) > 0 {
			defaultWh = activeWhIDs[0]
		}

		for idx, tgt := range req.Targets {
			items := make([]PickItemReq, 0, len(tgt.Items))
			totalQty := decimal.Zero
			for _, ln := range tgt.Items {
				if len(ln.Sources) == 0 {
					return httpx.BadRequest("领料明细行缺少来源 BOM 分配记录")
				}
				for _, sa := range ln.Sources {
					if sa.SrcID != head.ID {
						return httpx.BadRequest("生产领料仅支持从同一生产订单下推，禁止跨工单合并")
					}
					b, ok := bomMap[sa.SrcLineID]
					if !ok {
						return httpx.BadRequest("生产订单 BOM 明细行不存在")
					}
					if !sa.Qty.IsPositive() {
						return httpx.BadRequest("领料数量必须大于 0")
					}
					whID := defaultWh
					if ln.WarehouseID != nil && *ln.WarehouseID != uuid.Nil {
						whID = *ln.WarehouseID
					} else if tgt.WarehouseID != nil && *tgt.WarehouseID != uuid.Nil {
						whID = *tgt.WarehouseID
					} else if b.IssueWhID != nil && *b.IssueWhID != uuid.Nil {
						whID = *b.IssueWhID
					}
					if whID == uuid.Nil {
						return httpx.BadRequest(fmt.Sprintf("目标领料单 #%d 请指定发料仓库", idx+1))
					}
					bomID := b.ID
					items = append(items, PickItemReq{
						OrderBomID:  &bomID,
						ItemID:      b.ChildItemID,
						UnitID:      b.UnitID,
						Qty:         sa.Qty,
						WarehouseID: whID,
						Remark:      strings.TrimSpace(ln.Remark),
					})
					totalQty = totalQty.Add(sa.Qty)
				}
			}
			if len(items) == 0 {
				return httpx.BadRequest(fmt.Sprintf("目标领料单 #%d 无有效领料明细", idx+1))
			}
			billDate := time.Now()
			if tgt.BillDate != nil && !tgt.BillDate.IsZero() {
				billDate = *tgt.BillDate
			}
			remark := strings.TrimSpace(tgt.Remark)
			if remark == "" {
				remark = "工单 " + head.BillNo + " 下推领料"
			}
			pick, err := s.CreatePick(txCtx, SavePickReq{
				BillDate:      billDate,
				OrderID:       head.ID,
				PickType:      model.PickTypeKit,
				SourceChannel: docstate.ChannelPush,
				Remark:        remark,
				Items:         items,
			})
			if err != nil {
				return err
			}
			resp.Bills = append(resp.Bills, BatchPushPickBillSummary{
				ID:        pick.ID,
				BillNo:    pick.BillNo,
				DocStatus: pick.DocStatus,
				LineCount: len(items),
				TotalQty:  totalQty,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}
