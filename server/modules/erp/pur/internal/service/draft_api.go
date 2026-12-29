package service

import (
	purtypes "base-admin/modules/erp/pur/internal/types"
	"context"
	"strings"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

// CreateRequisitionDraft 跨模块生成采购申请单草稿（供 mfg 缺料补采 / MCP 调用）。
func (s *Service) CreateRequisitionDraft(ctx context.Context, req purapi.CreateRequisitionDraftReq) (*purapi.DraftBillResult, error) {
	if len(req.Lines) == 0 {
		return nil, httpx.BadRequest("采购申请明细不能为空")
	}
	billDate := req.BillDate
	if billDate.IsZero() {
		billDate = time.Now()
	}
	srcChan := strings.TrimSpace(req.SourceChannel)
	if srcChan == "" {
		srcChan = docstate.ChannelSystem
	}
	remark := strings.TrimSpace(req.Remark)
	if trk := strings.TrimSpace(req.PlanTrackNo); trk != "" && !strings.Contains(remark, trk) {
		if remark == "" {
			remark = "MTO跟踪号:" + trk
		} else {
			remark = remark + " | MTO跟踪号:" + trk
		}
	}

	items := make([]purtypes.RequisitionItemReq, 0, len(req.Lines))
	for _, ln := range req.Lines {
		items = append(items, purtypes.RequisitionItemReq{
			ItemID:              ln.ItemID,
			UnitID:              ln.UnitID,
			Qty:                 ln.Qty,
			SuggestedSupplierID: ln.SuggestedSupplierID,
			EstPrice:            ln.EstPrice,
			TaxRate:             ln.TaxRate,
			EstPriceWithTax:     ln.EstPriceWithTax,
			RequiredDate:        ln.RequiredDate,
			Remark:              ln.Remark,
		})
	}
	var detail *purtypes.RequisitionDetailResp
	var docStatus string
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var err error
		detail, err = s.CreateRequisition(txCtx, purtypes.SaveRequisitionReq{
			BillDate:      billDate,
			DeptID:        req.DeptID,
			ApplicantID:   req.ApplicantID,
			RequiredDate:  req.RequiredDate,
			TaxIncluded:   true,
			SourceChannel: srcChan,
			Remark:        remark,
			Items:         items,
		})
		if err != nil {
			return err
		}

		// 建立上游行级 bill_link 关联（若调用方传入 SrcType/SrcID/SrcLineID）
		if s.bill != nil {
			links := make([]billapi.LinkInput, 0, len(req.Lines))
			for i, ln := range req.Lines {
				if ln.SrcType == "" || ln.SrcID == uuid.Nil || ln.SrcLineID == uuid.Nil || i >= len(detail.Items) {
					continue
				}
				ruleCode := ln.RuleCode
				if ruleCode == "" {
					ruleCode = ln.SrcType + "_to_pr"
				}
				links = append(links, billapi.LinkInput{
					SrcType:   ln.SrcType,
					SrcID:     ln.SrcID,
					SrcLineID: ln.SrcLineID,
					TgtLineID: detail.Items[i].ID,
					Qty:       ln.Qty,
					RuleCode:  ruleCode,
					TraceOnly: ln.TraceOnly,
				})
			}
			if len(links) > 0 {
				if err := s.bill.Link(txCtx, billtype.PurRequisition, detail.ID, detail.DocStatus, links); err != nil {
					return err
				}
			}
		}

		docStatus = detail.DocStatus
		if req.AutoSubmit {
			// 自动提交走审批流（命中流程则 pending，否则同事务直审）
			submitted, err := s.SubmitRequisition(txCtx, detail.ID, "系统自动提交")
			if err != nil {
				return err
			}
			if submitted != nil {
				docStatus = submitted.DocStatus
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &purapi.DraftBillResult{
		BillID:    detail.ID,
		BillNo:    detail.BillNo,
		DocStatus: docStatus,
	}, nil
}

// RequisitionBriefs 批量查询仍存在的采购申请单（软删除的不返回），供上游判断关联单据是否失效。
func (s *Service) RequisitionBriefs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]purapi.RequisitionBrief, error) {
	out := make(map[uuid.UUID]purapi.RequisitionBrief, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []model.PurRequisition
	if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = purapi.RequisitionBrief{
			ID:        r.ID,
			BillNo:    r.BillNo,
			DocStatus: r.DocStatus,
			Closed:    r.Closed,
		}
	}
	return out, nil
}
