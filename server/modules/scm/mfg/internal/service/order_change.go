package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type OrderChangeQuery struct {
	OrderID     *uuid.UUID
	OrderBillNo string
	DocStatus   string
	Page        int
	PageSize    int
}

type OrderChangeItemReq struct {
	ChangeType     string          `json:"changeType"` // modify | add
	OrderBomID     *uuid.UUID      `json:"orderBomId"`
	ChildItemID    uuid.UUID       `json:"childItemId"`
	UnitID         uuid.UUID       `json:"unitId"`
	NewRequiredQty decimal.Decimal `json:"newRequiredQty"`
	NewIssueWhID   *uuid.UUID      `json:"newIssueWhId"`
	Remark         string          `json:"remark"`
}

type SaveOrderChangeReq struct {
	OrderID          uuid.UUID            `json:"orderId"`
	BillDate         *time.Time           `json:"billDate"`
	ChangeReason     string               `json:"changeReason"`
	NewPlanQty       decimal.Decimal      `json:"newPlanQty"`
	NewPlanStartDate *time.Time           `json:"newPlanStartDate"`
	NewPlanEndDate   *time.Time           `json:"newPlanEndDate"`
	Remark           string               `json:"remark"`
	Items            []OrderChangeItemReq `json:"items"`
}

type OrderChangeView struct {
	ID               uuid.UUID       `json:"id"`
	BillNo           string          `json:"billNo"`
	BillDate         string          `json:"billDate"`
	OrderID          uuid.UUID       `json:"orderId"`
	OrderBillNo      string          `json:"orderBillNo"`
	ItemID           uuid.UUID       `json:"itemId"`
	ItemCode         string          `json:"itemCode,omitempty"`
	ItemName         string          `json:"itemName,omitempty"`
	ChangeSeq        int             `json:"changeSeq"`
	ChangeReason     string          `json:"changeReason"`
	DocStatus        string          `json:"docStatus"`
	OldPlanQty       decimal.Decimal `json:"oldPlanQty"`
	NewPlanQty       decimal.Decimal `json:"newPlanQty"`
	CompletedQty     decimal.Decimal `json:"completedQty"`
	OldPlanStartDate string          `json:"oldPlanStartDate,omitempty"`
	NewPlanStartDate string          `json:"newPlanStartDate,omitempty"`
	OldPlanEndDate   string          `json:"oldPlanEndDate,omitempty"`
	NewPlanEndDate   string          `json:"newPlanEndDate,omitempty"`
	Remark           string          `json:"remark"`
	ApprovedAt       *time.Time      `json:"approvedAt,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
}

type OrderChangeItemView struct {
	ID             uuid.UUID       `json:"id"`
	LineNo         int             `json:"lineNo"`
	ChangeType     string          `json:"changeType"`
	OrderBomID     *uuid.UUID      `json:"orderBomId,omitempty"`
	ChildItemID    uuid.UUID       `json:"childItemId"`
	ChildItemCode  string          `json:"childItemCode,omitempty"`
	ChildItemName  string          `json:"childItemName,omitempty"`
	Spec           string          `json:"spec,omitempty"`
	UnitID         uuid.UUID       `json:"unitId"`
	UnitName       string          `json:"unitName,omitempty"`
	OldRequiredQty decimal.Decimal `json:"oldRequiredQty"`
	NewRequiredQty decimal.Decimal `json:"newRequiredQty"`
	IssuedQty      decimal.Decimal `json:"issuedQty"`
	OldIssueWhID   *uuid.UUID      `json:"oldIssueWhId,omitempty"`
	NewIssueWhID   *uuid.UUID      `json:"newIssueWhId,omitempty"`
	Remark         string          `json:"remark"`
}

type OrderChangeDetailResp struct {
	OrderChangeView
	auditmeta.Names
	UpdatedAt time.Time             `json:"updatedAt"`
	Items     []OrderChangeItemView `json:"items"`
}

func formatOptDate(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

func (s *Service) ListOrderChanges(ctx context.Context, q OrderChangeQuery) ([]OrderChangeView, int64, error) {
	page, size := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.MfgOrderChange{})
	if q.OrderID != nil && *q.OrderID != uuid.Nil {
		db = db.Where("order_id = ?", *q.OrderID)
	}
	if kw := strings.TrimSpace(q.OrderBillNo); kw != "" {
		db = db.Where("order_bill_no ILIKE ? OR bill_no ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if st := strings.TrimSpace(q.DocStatus); st != "" {
		db = db.Where("doc_status = ?", st)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.MfgOrderChange
	if err := db.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]OrderChangeView, 0, len(rows))
	for _, r := range rows {
		info := itemMap[r.ItemID]
		out = append(out, OrderChangeView{
			ID:               r.ID,
			BillNo:           r.BillNo,
			BillDate:         r.BillDate.Format("2006-01-02"),
			OrderID:          r.OrderID,
			OrderBillNo:      r.OrderBillNo,
			ItemID:           r.ItemID,
			ItemCode:         info.ItemCode,
			ItemName:         info.ItemName,
			ChangeSeq:        r.ChangeSeq,
			ChangeReason:     r.ChangeReason,
			DocStatus:        r.DocStatus,
			OldPlanQty:       r.OldPlanQty,
			NewPlanQty:       r.NewPlanQty,
			CompletedQty:     r.CompletedQty,
			OldPlanStartDate: formatOptDate(r.OldPlanStartDate),
			NewPlanStartDate: formatOptDate(r.NewPlanStartDate),
			OldPlanEndDate:   formatOptDate(r.OldPlanEndDate),
			NewPlanEndDate:   formatOptDate(r.NewPlanEndDate),
			Remark:           r.Remark,
			ApprovedAt:       r.ApprovedAt,
			CreatedAt:        r.CreatedAt,
		})
	}
	return out, total, nil
}

func (s *Service) GetOrderChange(ctx context.Context, id uuid.UUID) (*OrderChangeDetailResp, error) {
	var head model.MfgOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, httpx.NotFound("生产订单变更单不存在")
	}
	var items []model.MfgOrderChangeItem
	if err := pgdb.DB(ctx).Where("change_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uuid.UUID, 0, len(items)+1)
	itemIDs = append(itemIDs, head.ItemID)
	for _, it := range items {
		itemIDs = append(itemIDs, it.ChildItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	headInfo := itemMap[head.ItemID]
	itemViews := make([]OrderChangeItemView, 0, len(items))
	for _, it := range items {
		info := itemMap[it.ChildItemID]
		itemViews = append(itemViews, OrderChangeItemView{
			ID:             it.ID,
			LineNo:         it.LineNo,
			ChangeType:     it.ChangeType,
			OrderBomID:     it.OrderBomID,
			ChildItemID:    it.ChildItemID,
			ChildItemCode:  info.ItemCode,
			ChildItemName:  info.ItemName,
			Spec:           info.Spec,
			UnitID:         it.UnitID,
			UnitName:       info.BaseUnitName,
			OldRequiredQty: it.OldRequiredQty,
			NewRequiredQty: it.NewRequiredQty,
			IssuedQty:      it.IssuedQty,
			OldIssueWhID:   it.OldIssueWhID,
			NewIssueWhID:   it.NewIssueWhID,
			Remark:         it.Remark,
		})
	}
	return &OrderChangeDetailResp{
		OrderChangeView: OrderChangeView{
			ID:               head.ID,
			BillNo:           head.BillNo,
			BillDate:         head.BillDate.Format("2006-01-02"),
			OrderID:          head.OrderID,
			OrderBillNo:      head.OrderBillNo,
			ItemID:           head.ItemID,
			ItemCode:         headInfo.ItemCode,
			ItemName:         headInfo.ItemName,
			ChangeSeq:        head.ChangeSeq,
			ChangeReason:     head.ChangeReason,
			DocStatus:        head.DocStatus,
			OldPlanQty:       head.OldPlanQty,
			NewPlanQty:       head.NewPlanQty,
			CompletedQty:     head.CompletedQty,
			OldPlanStartDate: formatOptDate(head.OldPlanStartDate),
			NewPlanStartDate: formatOptDate(head.NewPlanStartDate),
			OldPlanEndDate:   formatOptDate(head.OldPlanEndDate),
			NewPlanEndDate:   formatOptDate(head.NewPlanEndDate),
			Remark:           head.Remark,
			ApprovedAt:       head.ApprovedAt,
			CreatedAt:        head.CreatedAt,
		},
		Names:     auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		UpdatedAt: head.UpdatedAt,
		Items:     itemViews,
	}, nil
}

func (s *Service) CreateOrderChange(ctx context.Context, req SaveOrderChangeReq) (*OrderChangeDetailResp, error) {
	if req.OrderID == uuid.Nil {
		return nil, httpx.BadRequest("原生产订单 ID 不能为空")
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var mo model.MfgOrder
		if err := db.Where("id = ?", req.OrderID).First(&mo).Error; err != nil {
			return httpx.NotFound("原生产订单不存在")
		}
		if mo.DocStatus != docstate.Approved || mo.Closed || mo.MfgStatus == docstate.MfgClosed || mo.MfgStatus == docstate.MfgFinished {
			return httpx.BadRequest("仅已审核且未结案/未完工的生产订单允许发起变更")
		}
		newPlanQty := req.NewPlanQty
		if newPlanQty.IsZero() {
			newPlanQty = mo.PlanQty
		}
		if !newPlanQty.IsPositive() {
			return httpx.BadRequest("变更后计划产量必须大于 0")
		}
		if newPlanQty.LessThan(mo.CompletedQty) {
			return httpx.BadRequest(fmt.Sprintf("变更后计划产量 (%s) 不能小于已完工数量 (%s)", newPlanQty.String(), mo.CompletedQty.String()))
		}

		var origBoms []model.MfgOrderBom
		if err := db.Where("order_id = ?", mo.ID).Order("line_no ASC").Find(&origBoms).Error; err != nil {
			return err
		}
		origMap := make(map[uuid.UUID]model.MfgOrderBom, len(origBoms))
		for _, b := range origBoms {
			origMap[b.ID] = b
		}

		var prevCount int64
		_ = db.Model(&model.MfgOrderChange{}).Where("order_id = ?", mo.ID).Count(&prevCount).Error

		billNo, err := s.nextCode(txCtx, billtype.MfgOrderChange, "MOC")
		if err != nil {
			return err
		}
		billDate := time.Now().Truncate(24 * time.Hour)
		if req.BillDate != nil && !req.BillDate.IsZero() {
			billDate = req.BillDate.Truncate(24 * time.Hour)
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		newStart := req.NewPlanStartDate
		if newStart == nil {
			newStart = mo.PlanStartDate
		}
		newEnd := req.NewPlanEndDate
		if newEnd == nil {
			newEnd = mo.PlanEndDate
		}
		chg := model.MfgOrderChange{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:           billNo,
			BillDate:         billDate,
			OrderID:          mo.ID,
			OrderBillNo:      mo.BillNo,
			ItemID:           mo.ItemID,
			ChangeSeq:        int(prevCount) + 1,
			ChangeReason:     strings.TrimSpace(req.ChangeReason),
			DocStatus:        docstate.Draft,
			OldPlanQty:       mo.PlanQty,
			NewPlanQty:       newPlanQty,
			CompletedQty:     mo.CompletedQty,
			OldPlanStartDate: mo.PlanStartDate,
			NewPlanStartDate: newStart,
			OldPlanEndDate:   mo.PlanEndDate,
			NewPlanEndDate:   newEnd,
			Remark:           strings.TrimSpace(req.Remark),
			Version:          1,
		}

		chgItems := make([]model.MfgOrderChangeItem, 0, len(req.Items))
		for i, ln := range req.Items {
			ct := strings.TrimSpace(ln.ChangeType)
			if ct == "" {
				if ln.OrderBomID != nil && *ln.OrderBomID != uuid.Nil {
					ct = "modify"
				} else {
					ct = "add"
				}
			}
			if ln.NewRequiredQty.IsNegative() {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行变更后需求量不能为负", i+1))
			}
			ci := model.MfgOrderChangeItem{
				ID:             pgdb.NewID(),
				ChangeID:       chg.ID,
				LineNo:         i + 1,
				ChangeType:     ct,
				NewRequiredQty: ln.NewRequiredQty,
				NewIssueWhID:   ln.NewIssueWhID,
				Remark:         strings.TrimSpace(ln.Remark),
			}
			if ct == "modify" {
				if ln.OrderBomID == nil || *ln.OrderBomID == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行修改行必须指定原工单用料行 ID", i+1))
				}
				orig, ok := origMap[*ln.OrderBomID]
				if !ok {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行原工单用料行不存在", i+1))
				}
				if ln.NewRequiredQty.LessThan(orig.IssuedQty) {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行变更后需求量 (%s) 不能小于已领料量 (%s)", i+1, ln.NewRequiredQty.String(), orig.IssuedQty.String()))
				}
				ci.OrderBomID = ln.OrderBomID
				ci.ChildItemID = orig.ChildItemID
				ci.UnitID = orig.UnitID
				ci.OldRequiredQty = orig.RequiredQty
				ci.IssuedQty = orig.IssuedQty
				ci.OldIssueWhID = orig.IssueWhID
				if ci.NewIssueWhID == nil {
					ci.NewIssueWhID = orig.IssueWhID
				}
			} else {
				if ln.ChildItemID == uuid.Nil || ln.UnitID == uuid.Nil {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行新增用料必须指定物料与单位", i+1))
				}
				if !ln.NewRequiredQty.IsPositive() {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行新增用料需求量必须大于 0", i+1))
				}
				ci.ChildItemID = ln.ChildItemID
				ci.UnitID = ln.UnitID
			}
			chgItems = append(chgItems, ci)
		}

		if err := db.Create(&chg).Error; err != nil {
			return err
		}
		if len(chgItems) > 0 {
			if err := db.Create(&chgItems).Error; err != nil {
				return err
			}
		}
		createdID = chg.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrderChange(ctx, createdID)
}

func (s *Service) DeleteOrderChange(ctx context.Context, id uuid.UUID) error {
	var chg model.MfgOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&chg).Error; err != nil {
		return httpx.NotFound("生产订单变更单不存在")
	}
	if !docstate.CanEdit(chg.DocStatus) {
		return httpx.BadRequest("仅草稿或驳回状态的变更单允许删除")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.MfgOrderChange, id); err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Where("change_id = ?", id).Delete(&model.MfgOrderChangeItem{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Delete(&chg).Error
	})
}

// AuditOrderChange 审核生产订单变更单：原子应用计划产量/日期/BOM 变更，若工单已下达/已开工则重新对齐 inv.Reserve 预扣并刷新用料行缺口。
func (s *Service) AuditOrderChange(ctx context.Context, id uuid.UUID) (*OrderChangeDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var chg model.MfgOrderChange
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&chg).Error; err != nil {
			return httpx.NotFound("生产订单变更单不存在")
		}
		if !docstate.CanSubmit(chg.DocStatus) {
			return httpx.BadRequest("该变更单当前状态不允许审核")
		}
		var chgItems []model.MfgOrderChangeItem
		if err := db.Where("change_id = ?", id).Order("line_no ASC").Find(&chgItems).Error; err != nil {
			return err
		}

		var mo model.MfgOrder
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", chg.OrderID).First(&mo).Error; err != nil {
			return httpx.NotFound("原生产订单不存在")
		}
		if mo.DocStatus != docstate.Approved || mo.Closed || mo.MfgStatus == docstate.MfgClosed || mo.MfgStatus == docstate.MfgFinished {
			return httpx.BadRequest("原生产订单已结案或未审核，无法应用变更")
		}
		if chg.NewPlanQty.LessThan(mo.CompletedQty) {
			return httpx.BadRequest(fmt.Sprintf("变更后计划产量 (%s) 小于最新已完工数量 (%s)", chg.NewPlanQty.String(), mo.CompletedQty.String()))
		}

		var boms []model.MfgOrderBom
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", mo.ID).Order("line_no ASC").Find(&boms).Error; err != nil {
			return err
		}
		bomMap := make(map[uuid.UUID]*model.MfgOrderBom, len(boms))
		maxLineNo := 0
		for i := range boms {
			bomMap[boms[i].ID] = &boms[i]
			if boms[i].LineNo > maxLineNo {
				maxLineNo = boms[i].LineNo
			}
		}

		now := time.Now()
		for _, ci := range chgItems {
			if ci.ChangeType == "modify" && ci.OrderBomID != nil {
				orig, ok := bomMap[*ci.OrderBomID]
				if !ok {
					return httpx.BadRequest("原工单用料行不存在")
				}
				if ci.NewRequiredQty.LessThan(orig.IssuedQty) {
					return httpx.BadRequest(fmt.Sprintf("变更行 %d 新需求量 (%s) 小于最新已领料量 (%s)", ci.LineNo, ci.NewRequiredQty.String(), orig.IssuedQty.String()))
				}
				orig.RequiredQty = ci.NewRequiredQty
				if chg.NewPlanQty.IsPositive() {
					orig.QtyPer = ci.NewRequiredQty.Div(chg.NewPlanQty).Round(6)
				}
				orig.IssueWhID = ci.NewIssueWhID
				orig.UpdatedAt = now
				if err := db.Save(orig).Error; err != nil {
					return err
				}
			} else {
				maxLineNo++
				qtyPer := decimal.Zero
				if chg.NewPlanQty.IsPositive() {
					qtyPer = ci.NewRequiredQty.Div(chg.NewPlanQty).Round(6)
				}
				newBom := model.MfgOrderBom{
					ID:          pgdb.NewID(),
					OrderID:     mo.ID,
					LineNo:      maxLineNo,
					ChildItemID: ci.ChildItemID,
					UnitID:      ci.UnitID,
					QtyPer:      qtyPer,
					RequiredQty: ci.NewRequiredQty,
					IssueWhID:   ci.NewIssueWhID,
					Remark:      ci.Remark,
					CreatedAt:   now,
					UpdatedAt:   now,
				}
				if err := db.Create(&newBom).Error; err != nil {
					return err
				}
				if err := db.Model(&model.MfgOrderChangeItem{}).Where("id = ?", ci.ID).Update("order_bom_id", newBom.ID).Error; err != nil {
					return err
				}
				boms = append(boms, newBom)
			}
		}

		mo.PlanQty = chg.NewPlanQty
		mo.PlanStartDate = chg.NewPlanStartDate
		mo.PlanEndDate = chg.NewPlanEndDate

		// 预扣联动：若工单已下达/已开工，释放旧预扣并按最新 BOM 需求量重新对齐 inv.Reserve
		if (mo.MfgStatus == docstate.MfgReleased || mo.MfgStatus == docstate.MfgStarted) && s.inv != nil {
			if err := s.inv.ReleaseReserve(txCtx, billtype.MfgOrder, mo.ID, nil); err != nil {
				return err
			}
			for i := range boms {
				boms[i].ReservedQty = decimal.Zero
			}
			reserveMode := "partial"
			if s.bill != nil {
				if v, err := s.bill.GetParam(txCtx, "mfg.reserve.mode"); err == nil && (v == "strict" || v == "partial") {
					reserveMode = v
				}
			}
			activeWhIDs := s.resolveActiveWhIDs(txCtx, mo.TargetWhID)
			resLines, _, err := s.reserveBomLines(txCtx, mo, boms, activeWhIDs, reserveMode != "strict")
			if err != nil {
				return err
			}
			for i := range boms {
				if addQty, ok := resLines[boms[i].ID]; ok && addQty.IsPositive() {
					boms[i].ReservedQty = addQty
				}
			}
		}

		// 刷新每行缺料量（仅用于库存预扣/缺料补料，不再汇总订单级齐套率/缺料项数）
		for i := range boms {
			b := &boms[i]
			netIssued := b.IssuedQty.Sub(b.ReturnedQty)
			if netIssued.IsNegative() {
				netIssued = decimal.Zero
			}
			shQty := b.RequiredQty.Sub(netIssued).Sub(b.ReservedQty)
			if shQty.IsNegative() {
				shQty = decimal.Zero
			}
			b.ShortageQty = shQty
			if err := db.Model(&model.MfgOrderBom{}).Where("id = ?", b.ID).Updates(map[string]any{
				"reserved_qty": b.ReservedQty,
				"shortage_qty": b.ShortageQty,
				"updated_at":   now,
			}).Error; err != nil {
				return err
			}
		}

		execStatus := docstate.ExecNone
		mfgStatus := mo.MfgStatus
		if mo.CompletedQty.GreaterThanOrEqual(mo.PlanQty) && mo.PlanQty.IsPositive() {
			execStatus = docstate.ExecDone
			mfgStatus = docstate.MfgFinished
		} else if mo.CompletedQty.IsPositive() {
			execStatus = docstate.ExecPartial
		}

		uid := currentUserID(txCtx)
		if err := db.Model(&model.MfgOrder{}).Where("id = ?", mo.ID).Updates(map[string]any{
			"plan_qty":        mo.PlanQty,
			"plan_start_date": mo.PlanStartDate,
			"plan_end_date":   mo.PlanEndDate,
			"exec_status":     execStatus,
			"mfg_status":      mfgStatus,
			"updated_by":      uid,
			"updated_at":      now,
			"version":         gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		if err := db.Model(&model.MfgOrderChange{}).Where("id = ?", chg.ID).Updates(map[string]any{
			"doc_status":  docstate.Approved,
			"approved_by": uid,
			"approved_at": now,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}

		// 写入追溯关联（mfg_order -> mfg_order_change）
		if s.bill != nil {
			if err := s.bill.Link(txCtx, billtype.MfgOrderChange, chg.ID, docstate.Approved, []billapi.LinkInput{
				{
					SrcType:   billtype.MfgOrder,
					SrcID:     mo.ID,
					SrcLineID: mo.ID,
					TgtLineID: chg.ID,
					Qty:       chg.NewPlanQty,
					RuleCode:  "mfg_mo_to_change",
					TraceOnly: true,
				},
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrderChange(ctx, id)
}
