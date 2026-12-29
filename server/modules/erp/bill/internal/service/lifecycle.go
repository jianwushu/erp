package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/bill/internal/types"
	"base-admin/modules/erp/bill/model"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

// RegisterBillType 注册业务单据生命周期规格，并在 workflow 已就绪时自动挂载同步回调。
func (s *Service) RegisterBillType(spec api.BillTypeSpec) {
	if strings.TrimSpace(spec.BillType) == "" {
		return
	}
	s.mu.Lock()
	s.specs[spec.BillType] = spec
	s.mu.Unlock()

	if s.ext != nil {
		gw := s.ext.ApprovalGateway.Get()
		wfapi.RegisterBizHandler(gw, spec.BillType, s.newWorkflowHandler())
		s.registerBizObject(gw, spec)
	}
}

func (s *Service) registerBizObject(gw any, spec api.BillTypeSpec) {
	meta, _ := billtype.Lookup(spec.BillType)
	name := strings.TrimSpace(spec.Name)
	if name == "" {
		name = meta.Name
	}
	schema := make([]wfapi.FormField, 0, len(spec.WfFormSchema))
	for _, f := range spec.WfFormSchema {
		opts := make([]wfapi.FormFieldOption, 0, len(f.Options))
		for _, o := range f.Options {
			opts = append(opts, wfapi.FormFieldOption{Label: o.Label, Value: o.Value})
		}
		cols := make([]wfapi.SubTableColumn, 0, len(f.Columns))
		for _, c := range f.Columns {
			copts := make([]wfapi.FormFieldOption, 0, len(c.Options))
			for _, o := range c.Options {
				copts = append(copts, wfapi.FormFieldOption{Label: o.Label, Value: o.Value})
			}
			cols = append(cols, wfapi.SubTableColumn{
				Key:       c.Key,
				Label:     c.Label,
				Type:      c.Type,
				Required:  c.Required,
				Readonly:  c.Readonly,
				Precision: c.Precision,
				Unit:      c.Unit,
				DictCode:  c.DictCode,
				Options:   copts,
				Formula:   c.Formula,
				Width:     c.Width,
			})
		}
		schema = append(schema, wfapi.FormField{
			Key:         f.Key,
			Label:       f.Label,
			Type:        f.Type,
			Required:    f.Required,
			Placeholder: f.Placeholder,
			Options:     opts,
			DictCode:    f.DictCode,
			Unit:        f.Unit,
			Precision:   f.Precision,
			Group:       f.Group,
			Span:        f.Span,
			Format:      f.Format,
			Readonly:    f.Readonly,
			Hidden:      f.Hidden,
			Sort:        f.Sort,
			Columns:     cols,
			MinRows:     f.MinRows,
			MaxRows:     f.MaxRows,
			SumFrom:     f.SumFrom,
		})
	}
	// 默认至少包含单据编号展示字段，避免业务模块未声明时退化为空 schema。
	if len(schema) == 0 {
		schema = []wfapi.FormField{
			{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true, Span: 1},
		}
	}
	// 自动追加只读「单据附件」字段（统一承接 bill_voucher 凭证附件，不与业务自定义附件字段冲突）。
	hasAttachField := false
	for _, f := range schema {
		if f.Key == "attachments" || f.Type == "attachment" {
			hasAttachField = true
			break
		}
	}
	if !hasAttachField {
		schema = append(schema, wfapi.FormField{
			Key:      "attachments",
			Label:    "单据附件",
			Type:     "attachment",
			Group:    "附件材料",
			Readonly: true,
		})
	}
	wfapi.RegisterBizObject(gw, wfapi.BizObjectOption{
		Code:       spec.BillType,
		Name:       name,
		Module:     meta.Module,
		FormSchema: schema,
	})
	if spec.BuildWfVars != nil {
		bt := spec.BillType
		buildVars := spec.BuildWfVars
		wfapi.RegisterBizDataLoader(gw, bt, func(ctx context.Context, bizID uuid.UUID) (any, error) {
			vars, err := buildVars(ctx, bizID)
			if err != nil {
				return nil, err
			}
			if vars == nil {
				vars = map[string]any{}
			}
			if _, exists := vars["attachments"]; !exists {
				if refs := s.loadBillAttachmentRefs(ctx, bt, bizID); len(refs) > 0 {
					vars["attachments"] = refs
				}
			}
			return vars, nil
		})
	}
}

// loadBillAttachmentRefs 查询单据关联的有效凭证附件，转为工作流标准 AttachmentRef 列表（只读引用，不复制物理文件）。
func (s *Service) loadBillAttachmentRefs(ctx context.Context, billType string, billID uuid.UUID) []wfapi.AttachmentRef {
	if strings.TrimSpace(billType) == "" || billID == uuid.Nil {
		return nil
	}
	var rows []model.BillVoucher
	err := pgdb.DB(ctx).
		Table("bill_voucher v").
		Joins("JOIN bill_voucher_ref r ON r.voucher_id = v.id").
		Where("r.bill_type = ? AND r.bill_id = ? AND v.deleted_at IS NULL AND v.file_id IS NOT NULL", billType, billID).
		Order("v.created_at ASC").
		Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil
	}
	refs := make([]wfapi.AttachmentRef, 0, len(rows))
	seen := make(map[uuid.UUID]bool, len(rows))
	for _, v := range rows {
		if v.FileID == nil || *v.FileID == uuid.Nil || seen[*v.FileID] {
			continue
		}
		seen[*v.FileID] = true
		name := strings.TrimSpace(v.FileName)
		if name == "" {
			name = attachmentCategoryLabel(v.Category)
		}
		refs = append(refs, wfapi.AttachmentRef{
			FileID: *v.FileID,
			Name:   name,
			Size:   v.SizeBytes,
			Mime:   v.MimeType,
		})
	}
	return refs
}

func (s *Service) getSpec(bt string) (api.BillTypeSpec, error) {
	s.mu.RLock()
	spec, ok := s.specs[bt]
	s.mu.RUnlock()
	if !ok {
		return api.BillTypeSpec{}, httpx.BadRequest("单据类型未注册: " + bt)
	}
	if spec.LoadState == nil || spec.UpdateState == nil {
		return api.BillTypeSpec{}, httpx.Internal("单据类型缺少 LoadState 或 UpdateState 实现: "+bt, nil)
	}
	return spec, nil
}

func (s *Service) bindWorkflowHandlers() {
	if s.ext == nil {
		return
	}
	gw := s.ext.ApprovalGateway.Get()
	h := s.newWorkflowHandler()
	s.mu.RLock()
	for bt, spec := range s.specs {
		wfapi.RegisterBizHandler(gw, bt, h)
		s.registerBizObject(gw, spec)
	}
	s.mu.RUnlock()
}

func (s *Service) newWorkflowHandler() wfapi.BizHandler {
	return wfapi.BizHandlerFunc{
		Approved: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			if ev.BizID == nil || *ev.BizID == uuid.Nil {
				return nil
			}
			return s.handleWorkflowApproved(txCtx, ev.BizType, *ev.BizID, ev.InstanceID, ev.Comment)
		},
		Rejected: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			if ev.BizID == nil || *ev.BizID == uuid.Nil {
				return nil
			}
			return s.handleWorkflowTerminal(txCtx, ev.BizType, *ev.BizID, docstate.Rejected, docstate.ActionReject, ev.Comment)
		},
		Withdrawn: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			if ev.BizID == nil || *ev.BizID == uuid.Nil {
				return nil
			}
			// 撤回审批回到草稿状态（而非已驳回），避免与审批人驳回混淆
			return s.handleWorkflowTerminal(txCtx, ev.BizType, *ev.BizID, docstate.Draft, docstate.ActionWithdraw, ev.Comment)
		},
		Terminated: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
			if ev.BizID == nil || *ev.BizID == uuid.Nil {
				return nil
			}
			comment := strings.TrimSpace(ev.Comment)
			if comment == "" {
				comment = "审批流程已由管理员强制终止"
			}
			return s.handleWorkflowTerminal(txCtx, ev.BizType, *ev.BizID, docstate.Rejected, docstate.ActionReject, comment)
		},
	}
}

func (s *Service) runInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.tx != nil {
		return s.tx.InTx(ctx, fn)
	}
	return fn(ctx)
}

// Submit 提交单据审批（无审批流时直审，同事务完成审核效果）。
func (s *Service) Submit(ctx context.Context, req api.ActionReq) (*api.ActionResult, error) {
	spec, err := s.getSpec(req.BillType)
	if err != nil {
		return nil, err
	}
	if req.IsMCPCaller {
		return nil, httpx.Forbidden("MCP/AI 身份禁止直接提交审批，请由人工在后台确认提交")
	}

	var result *api.ActionResult
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		st, err := spec.LoadState(txCtx, req.BillID, true)
		if err != nil {
			return err
		}
		if !docstate.CanSubmit(st.DocStatus) {
			return httpx.BadRequest(fmt.Sprintf("当前状态 %s 不允许提交", st.DocStatus))
		}
		if st.SourceChannel == docstate.ChannelMCP && !st.AIConfirmed {
			return httpx.BadRequest("AI/MCP 生成的草稿需人工确认后才可提交")
		}
		if spec.BeforeSubmit != nil {
			if err := spec.BeforeSubmit(txCtx, req.BillID); err != nil {
				return err
			}
		}

		var formData map[string]any
		if spec.BuildWfVars != nil {
			formData, err = spec.BuildWfVars(txCtx, req.BillID)
			if err != nil {
				return err
			}
		}
		if formData == nil {
			formData = map[string]any{}
		}
		formData["billNo"] = st.BillNo
		formData["billType"] = req.BillType
		if _, exists := formData["attachments"]; !exists {
			if refs := s.loadBillAttachmentRefs(txCtx, req.BillType, req.BillID); len(refs) > 0 {
				formData["attachments"] = refs
			}
		}

		fromStatus := st.DocStatus
		// 先落 pending 与提交日志，再发起审批：
		// 审批流可能在网关内同步走完（去重制单人 / 空审批人自动通过），
		// 此时同步回调必须看到 pending 才能正确执行 OnApprove。
		pending := docstate.Pending
		if err := spec.UpdateState(txCtx, req.BillID, api.StatePatch{DocStatus: &pending}); err != nil {
			return err
		}
		if err := s.LogAction(txCtx, api.DocLogInput{
			BillType:      req.BillType,
			BillID:        req.BillID,
			BillNo:        st.BillNo,
			Action:        docstate.ActionSubmit,
			FromStatus:    fromStatus,
			ToStatus:      docstate.Pending,
			SourceChannel: pickChannel(req.SourceChannel, st.SourceChannel),
			Comment:       req.Comment,
		}); err != nil {
			return err
		}

		var gw ext.ApprovalGateway = ext.DirectApprovalGateway{}
		if s.ext != nil {
			gw = s.ext.ApprovalGateway.Get()
		}
		wfRes, err := gw.Submit(txCtx, ext.ApprovalRequest{
			BizType:  req.BillType,
			BizID:    req.BillID,
			Title:    fmt.Sprintf("%s %s", spec.Name, st.BillNo),
			Summary:  req.Comment,
			FormData: formData,
		})
		if err != nil {
			return err
		}

		var instID *uuid.UUID
		if wfRes.InstanceID != uuid.Nil {
			id := wfRes.InstanceID
			instID = &id
			if err := spec.UpdateState(txCtx, req.BillID, api.StatePatch{WfInstanceID: instID}); err != nil {
				return err
			}
		}

		// 重新加载：流程同步通过时单据已由回调置为 approved，避免重复执行审核效果
		cur, err := spec.LoadState(txCtx, req.BillID, false)
		if err != nil {
			return err
		}
		if cur.DocStatus == docstate.Approved {
			result = &api.ActionResult{
				BillType:     req.BillType,
				BillID:       req.BillID,
				BillNo:       st.BillNo,
				FromStatus:   fromStatus,
				ToStatus:     docstate.Approved,
				WfInstanceID: instID,
			}
			return nil
		}

		// 无审批流（直审网关）或流程直通但未触发回调：同事务完成审核效果
		if wfRes.Status == docstate.Approved {
			if err := s.applyApproveInTx(txCtx, spec, cur, instID, docstate.ActionAudit, req.Comment, formData); err != nil {
				return err
			}
			result = &api.ActionResult{
				BillType:     req.BillType,
				BillID:       req.BillID,
				BillNo:       st.BillNo,
				FromStatus:   fromStatus,
				ToStatus:     docstate.Approved,
				WfInstanceID: instID,
			}
			return nil
		}

		result = &api.ActionResult{
			BillType:     req.BillType,
			BillID:       req.BillID,
			BillNo:       st.BillNo,
			FromStatus:   fromStatus,
			ToStatus:     docstate.Pending,
			WfInstanceID: instID,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishStatusChanged(ctx, result)
	return result, nil
}

// Audit 直接审核单据（跳过审批流，由调用方路由或权限控制 <mod>:<doc>:audit）。
func (s *Service) Audit(ctx context.Context, req api.ActionReq) (*api.ActionResult, error) {
	spec, err := s.getSpec(req.BillType)
	if err != nil {
		return nil, err
	}
	var result *api.ActionResult
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		st, err := spec.LoadState(txCtx, req.BillID, true)
		if err != nil {
			return err
		}
		if !docstate.CanSubmit(st.DocStatus) {
			return httpx.BadRequest(fmt.Sprintf("当前状态 %s 不允许直接审核", st.DocStatus))
		}
		if spec.BeforeSubmit != nil {
			if err := spec.BeforeSubmit(txCtx, req.BillID); err != nil {
				return err
			}
		}
		var vars map[string]any
		if spec.BuildWfVars != nil {
			vars, _ = spec.BuildWfVars(txCtx, req.BillID)
		}
		if vars == nil {
			vars = map[string]any{}
		}
		vars["billNo"] = st.BillNo
		fromStatus := st.DocStatus
		if err := s.applyApproveInTx(txCtx, spec, st, nil, docstate.ActionAudit, req.Comment, vars); err != nil {
			return err
		}
		result = &api.ActionResult{
			BillType:   req.BillType,
			BillID:     req.BillID,
			BillNo:     st.BillNo,
			FromStatus: fromStatus,
			ToStatus:   docstate.Approved,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishStatusChanged(ctx, result)
	return result, nil
}

// handleWorkflowApproved 由 workflow V2 终态通过同步回调触发（已在 workflow 的同一事务内）。
func (s *Service) handleWorkflowApproved(txCtx context.Context, bt string, billID uuid.UUID, wfInstanceID uuid.UUID, comment string) error {
	spec, err := s.getSpec(bt)
	if err != nil {
		return err
	}
	st, err := spec.LoadState(txCtx, billID, true)
	if err != nil {
		return err
	}
	// 幂等校验（对齐 docs/11 §9）
	if st.DocStatus == docstate.Approved {
		return nil
	}
	if st.DocStatus != docstate.Pending {
		return httpx.BadRequest(fmt.Sprintf("审批回调状态异常：单据当前为 %s", st.DocStatus))
	}
	if spec.BeforeSubmit != nil {
		if err := spec.BeforeSubmit(txCtx, billID); err != nil {
			return err
		}
	}
	var vars map[string]any
	if spec.BuildWfVars != nil {
		vars, _ = spec.BuildWfVars(txCtx, billID)
	}
	if vars == nil {
		vars = map[string]any{}
	}
	vars["billNo"] = st.BillNo
	inst := wfInstanceID
	return s.applyApproveInTx(txCtx, spec, st, &inst, docstate.ActionApprove, comment, vars)
}

func (s *Service) handleWorkflowTerminal(txCtx context.Context, bt string, billID uuid.UUID, targetStatus, action, comment string) error {
	spec, err := s.getSpec(bt)
	if err != nil {
		return err
	}
	st, err := spec.LoadState(txCtx, billID, true)
	if err != nil {
		return err
	}
	if st.DocStatus == targetStatus {
		return nil
	}
	fromStatus := st.DocStatus
	if err := spec.UpdateState(txCtx, billID, api.StatePatch{DocStatus: &targetStatus}); err != nil {
		return err
	}
	return s.LogAction(txCtx, api.DocLogInput{
		BillType:      bt,
		BillID:        billID,
		BillNo:        st.BillNo,
		Action:        action,
		FromStatus:    fromStatus,
		ToStatus:      targetStatus,
		SourceChannel: st.SourceChannel,
		Comment:       comment,
	})
}

func (s *Service) applyApproveInTx(
	txCtx context.Context,
	spec api.BillTypeSpec,
	st *api.BillState,
	wfInstanceID *uuid.UUID,
	action string,
	comment string,
	vars map[string]any,
) error {
	approved := docstate.Approved
	now := time.Now()
	var approvedBy *uuid.UUID
	if id, ok := auth.FromCtx(txCtx); ok {
		u := id.UserID
		approvedBy = &u
	}
	if err := spec.UpdateState(txCtx, st.ID, api.StatePatch{
		DocStatus:    &approved,
		WfInstanceID: wfInstanceID,
		ApprovedAt:   &now,
		ApprovedBy:   approvedBy,
	}); err != nil {
		return err
	}
	// 1. 反写上游单据 executed_qty
	if err := s.Execute(txCtx, spec.BillType, st.ID, docstate.Approved); err != nil {
		return err
	}
	// 2. 执行业务模块同事务审核效果（过账/预留等）
	if spec.OnApprove != nil {
		if err := spec.OnApprove(txCtx, st.ID); err != nil {
			return err
		}
	}
	// 3. 写单据动作日志
	return s.LogAction(txCtx, api.DocLogInput{
		BillType:      spec.BillType,
		BillID:        st.ID,
		BillNo:        st.BillNo,
		Action:        action,
		FromStatus:    st.DocStatus,
		ToStatus:      docstate.Approved,
		SourceChannel: st.SourceChannel,
		Comment:       comment,
	})
}

// Unaudit 反审核单据（守卫：已审核 + 无未作废下游 + 期间开放 + 业务守卫；同事务执行冲销/反写回退/状态回退 draft）。
func (s *Service) Unaudit(ctx context.Context, req api.ActionReq) (*api.ActionResult, error) {
	spec, err := s.getSpec(req.BillType)
	if err != nil {
		return nil, err
	}
	var result *api.ActionResult
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		st, err := spec.LoadState(txCtx, req.BillID, true)
		if err != nil {
			return err
		}
		if st.Closed {
			return httpx.BadRequest("单据已关闭，请先反关闭后再反审核")
		}
		if !docstate.CanUnaudit(st.DocStatus) {
			return httpx.BadRequest(fmt.Sprintf("当前状态 %s 不允许反审核", st.DocStatus))
		}
		hasDown, err := s.HasActiveDownstream(txCtx, req.BillType, req.BillID)
		if err != nil {
			return err
		}
		if hasDown {
			return httpx.BadRequest("存在未作废的下游单据，请先反审核或作废下游单据后再反审核")
		}
		if spec.BeforeUnaudit != nil {
			if err := spec.BeforeUnaudit(txCtx, req.BillID); err != nil {
				return err
			}
		}

		draft := docstate.Draft
		if err := spec.UpdateState(txCtx, req.BillID, api.StatePatch{DocStatus: &draft}); err != nil {
			return err
		}
		// 回退上游 executed_qty
		if err := s.Execute(txCtx, req.BillType, req.BillID, docstate.Draft); err != nil {
			return err
		}
		if spec.OnUnaudit != nil {
			if err := spec.OnUnaudit(txCtx, req.BillID); err != nil {
				return err
			}
		}
		if err := s.LogAction(txCtx, api.DocLogInput{
			BillType:      req.BillType,
			BillID:        req.BillID,
			BillNo:        st.BillNo,
			Action:        docstate.ActionUnaudit,
			FromStatus:    st.DocStatus,
			ToStatus:      docstate.Draft,
			SourceChannel: pickChannel(req.SourceChannel, st.SourceChannel),
			Comment:       req.Comment,
		}); err != nil {
			return err
		}
		result = &api.ActionResult{
			BillType:   req.BillType,
			BillID:     req.BillID,
			BillNo:     st.BillNo,
			FromStatus: st.DocStatus,
			ToStatus:   docstate.Draft,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishStatusChanged(ctx, result)
	return result, nil
}

// Void 作废单据（仅 draft/rejected 且无下游，同事务回退上游 linked_qty）。
func (s *Service) Void(ctx context.Context, req api.ActionReq) (*api.ActionResult, error) {
	spec, err := s.getSpec(req.BillType)
	if err != nil {
		return nil, err
	}
	var result *api.ActionResult
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		st, err := spec.LoadState(txCtx, req.BillID, true)
		if err != nil {
			return err
		}
		if !docstate.CanVoid(st.DocStatus) {
			return httpx.BadRequest(fmt.Sprintf("当前状态 %s 不允许作废", st.DocStatus))
		}
		hasDown, err := s.HasActiveDownstream(txCtx, req.BillType, req.BillID)
		if err != nil {
			return err
		}
		if hasDown {
			return httpx.BadRequest("存在下游单据关系，禁止作废")
		}
		voided := docstate.Voided
		if err := spec.UpdateState(txCtx, req.BillID, api.StatePatch{DocStatus: &voided}); err != nil {
			return err
		}
		if err := s.UnlinkTarget(txCtx, req.BillType, req.BillID); err != nil {
			return err
		}
		if spec.OnVoid != nil {
			if err := spec.OnVoid(txCtx, req.BillID); err != nil {
				return err
			}
		}
		if err := s.LogAction(txCtx, api.DocLogInput{
			BillType:      req.BillType,
			BillID:        req.BillID,
			BillNo:        st.BillNo,
			Action:        docstate.ActionVoid,
			FromStatus:    st.DocStatus,
			ToStatus:      docstate.Voided,
			SourceChannel: pickChannel(req.SourceChannel, st.SourceChannel),
			Comment:       req.Comment,
		}); err != nil {
			return err
		}
		result = &api.ActionResult{
			BillType:   req.BillType,
			BillID:     req.BillID,
			BillNo:     st.BillNo,
			FromStatus: st.DocStatus,
			ToStatus:   docstate.Voided,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishStatusChanged(ctx, result)
	return result, nil
}

// Close 手工关闭已审核单据。
func (s *Service) Close(ctx context.Context, req api.ActionReq) (*api.ActionResult, error) {
	spec, err := s.getSpec(req.BillType)
	if err != nil {
		return nil, err
	}
	var result *api.ActionResult
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		st, err := spec.LoadState(txCtx, req.BillID, true)
		if err != nil {
			return err
		}
		if st.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核单据允许关闭")
		}
		if st.Closed {
			return httpx.BadRequest("单据已处于关闭状态")
		}
		if spec.BeforeClose != nil {
			if err := spec.BeforeClose(txCtx, req.BillID); err != nil {
				return err
			}
		}
		closed := true
		now := time.Now()
		reason := req.Comment
		var closedBy *uuid.UUID
		if id, ok := auth.FromCtx(txCtx); ok {
			u := id.UserID
			closedBy = &u
		}
		if err := spec.UpdateState(txCtx, req.BillID, api.StatePatch{
			Closed:      &closed,
			ClosedAt:    &now,
			ClosedBy:    closedBy,
			CloseReason: &reason,
		}); err != nil {
			return err
		}
		if spec.OnClose != nil {
			if err := spec.OnClose(txCtx, req.BillID); err != nil {
				return err
			}
		}
		if err := s.LogAction(txCtx, api.DocLogInput{
			BillType:      req.BillType,
			BillID:        req.BillID,
			BillNo:        st.BillNo,
			Action:        docstate.ActionClose,
			FromStatus:    st.DocStatus,
			ToStatus:      st.DocStatus,
			SourceChannel: pickChannel(req.SourceChannel, st.SourceChannel),
			Comment:       req.Comment,
		}); err != nil {
			return err
		}
		result = &api.ActionResult{
			BillType:   req.BillType,
			BillID:     req.BillID,
			BillNo:     st.BillNo,
			FromStatus: st.DocStatus,
			ToStatus:   st.DocStatus,
		}
		return nil
	})
	if err == nil {
		s.publishStatusChanged(ctx, result)
	}
	return result, err
}

// Reopen 反关闭单据。
func (s *Service) Reopen(ctx context.Context, req api.ActionReq) (*api.ActionResult, error) {
	spec, err := s.getSpec(req.BillType)
	if err != nil {
		return nil, err
	}
	var result *api.ActionResult
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		st, err := spec.LoadState(txCtx, req.BillID, true)
		if err != nil {
			return err
		}
		if !st.Closed {
			return httpx.BadRequest("单据未处于关闭状态")
		}
		closed := false
		empty := ""
		if err := spec.UpdateState(txCtx, req.BillID, api.StatePatch{
			Closed:      &closed,
			CloseReason: &empty,
		}); err != nil {
			return err
		}
		if spec.OnReopen != nil {
			if err := spec.OnReopen(txCtx, req.BillID); err != nil {
				return err
			}
		}
		if err := s.LogAction(txCtx, api.DocLogInput{
			BillType:      req.BillType,
			BillID:        req.BillID,
			BillNo:        st.BillNo,
			Action:        docstate.ActionReopen,
			FromStatus:    st.DocStatus,
			ToStatus:      st.DocStatus,
			SourceChannel: pickChannel(req.SourceChannel, st.SourceChannel),
			Comment:       req.Comment,
		}); err != nil {
			return err
		}
		result = &api.ActionResult{
			BillType:   req.BillType,
			BillID:     req.BillID,
			BillNo:     st.BillNo,
			FromStatus: st.DocStatus,
			ToStatus:   st.DocStatus,
		}
		return nil
	})
	if err == nil {
		s.publishStatusChanged(ctx, result)
	}
	return result, err
}

// LogAction 写入单据动作日志 bill_doc_log。
func (s *Service) LogAction(ctx context.Context, in api.DocLogInput) error {
	ch := in.SourceChannel
	if ch == "" {
		ch = docstate.ChannelManual
	}
	row := model.BillDocLog{
		ID:            pgdb.NewID(),
		BillType:      in.BillType,
		BillID:        in.BillID,
		BillNo:        in.BillNo,
		Action:        in.Action,
		FromStatus:    in.FromStatus,
		ToStatus:      in.ToStatus,
		SourceChannel: ch,
		Comment:       in.Comment,
		CreatedAt:     time.Now(),
	}
	if id, ok := auth.FromCtx(ctx); ok {
		u := id.UserID
		row.OperatorID = &u
		row.OperatorName = id.Username
	}
	return pgdb.DB(ctx).Create(&row).Error
}

// ListDocLogs 查询指定单据或全部单据的动作日志。
func (s *Service) ListDocLogs(ctx context.Context, bt string, billID *uuid.UUID, page, pageSize int) ([]types.DocLogListItem, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.BillDocLog{})
	if v := strings.TrimSpace(bt); v != "" {
		q = q.Where("bill_type = ?", v)
	}
	if billID != nil && *billID != uuid.Nil {
		q = q.Where("bill_id = ?", *billID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.BillDocLog
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return toDocLogListItems(rows), total, nil
}

func toDocLogListItems(rows []model.BillDocLog) []types.DocLogListItem {
	out := make([]types.DocLogListItem, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		out = append(out, types.DocLogListItem{
			ID:            r.ID,
			BillType:      r.BillType,
			BillID:        r.BillID,
			BillNo:        r.BillNo,
			Action:        r.Action,
			FromStatus:    r.FromStatus,
			ToStatus:      r.ToStatus,
			SourceChannel: r.SourceChannel,
			OperatorID:    r.OperatorID,
			OperatorName:  r.OperatorName,
			Comment:       r.Comment,
			CreatedAt:     r.CreatedAt,
		})
	}
	return out
}

func (s *Service) publishStatusChanged(ctx context.Context, res *api.ActionResult) {
	if s.events == nil || res == nil {
		return
	}
	s.events.Publish(ctx, api.TopicDocStatusChanged, res)
}

func pickChannel(reqCh, docCh string) string {
	if strings.TrimSpace(reqCh) != "" {
		return reqCh
	}
	if strings.TrimSpace(docCh) != "" {
		return docCh
	}
	return docstate.ChannelManual
}
