package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/model"
	fileapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	// ParamPostDoneGraceDays 完结单据允许普通用户补传待归档文件的宽限天数（0 表示完结即锁定）。
	ParamPostDoneGraceDays = "bill.voucher.post_done_grace_days"
)

// VoucherRefDTO 凭证关联的单据摘要。
type VoucherRefDTO struct {
	ID           uuid.UUID `json:"id"`
	BillType     string    `json:"billType"`
	BillTypeName string    `json:"billTypeName"`
	BillID       uuid.UUID `json:"billId"`
	BillNo       string    `json:"billNo"`
	BillStatus   string    `json:"billStatus,omitempty"`
	BillLocked   bool      `json:"billLocked"`
	CreatedAt    time.Time `json:"createdAt"`
}

// VoucherDTO 对外返回的票据与合同台账视图。
type VoucherDTO struct {
	ID             uuid.UUID        `json:"id"`
	Category       string           `json:"category"`
	DocNo          string           `json:"docNo"`
	CodeMode       string           `json:"codeMode"`
	Status         string           `json:"status"`
	DocDate        *time.Time       `json:"docDate,omitempty"`
	Amount         *decimal.Decimal `json:"amount,omitempty"`
	FileID         *uuid.UUID       `json:"fileId,omitempty"`
	FileName       string           `json:"fileName"`
	MimeType       string           `json:"mimeType"`
	SizeBytes      int64            `json:"sizeBytes"`
	HasThumb       bool             `json:"hasThumb"`
	Remark         string           `json:"remark"`
	UploadedBy     *uuid.UUID       `json:"uploadedBy,omitempty"`
	UploadedByName string           `json:"uploadedByName"`
	CreatedAt      time.Time        `json:"createdAt"`
	UpdatedAt      time.Time        `json:"updatedAt"`
	Refs           []VoucherRefDTO  `json:"refs"`
	Locked         bool             `json:"locked"`
	LockedReason   string           `json:"lockedReason,omitempty"`
	CanEdit        bool             `json:"canEdit"`
	CanUploadFile  bool             `json:"canUploadFile"`
	CanVoid        bool             `json:"canVoid"`
	CanDelete      bool             `json:"canDelete"`
}

// VoucherByBillResp 单据维度的票据与合同列表响应。
type VoucherByBillResp struct {
	List                 []VoucherDTO     `json:"list"`
	Total                int              `json:"total"`
	ContractCount        int              `json:"contractCount"`
	PendingContractCount int              `json:"pendingContractCount"`
	InvoiceCount         int              `json:"invoiceCount"`
	InvoiceAmountTotal   *decimal.Decimal `json:"invoiceAmountTotal,omitempty"`
	BillLocked           bool             `json:"billLocked"`
	BillLockedReason     string           `json:"billLockedReason,omitempty"`
	CanOverride          bool             `json:"canOverride"`
}

// ListVouchersQuery 全局票据与合同台账查询参数。
type ListVouchersQuery struct {
	Category string
	Status   string
	BillType string
	Keyword  string
	DateFrom string
	DateTo   string
	Page     int
	PageSize int
}

// ListVouchersResp 全局票据与合同台账分页响应。
type ListVouchersResp struct {
	List                 []VoucherDTO `json:"list"`
	Total                int64        `json:"total"`
	PendingTotalCount    int64        `json:"pendingTotalCount"`
	PendingContractCount int64        `json:"pendingContractCount"`
	CanOverride          bool         `json:"canOverride"`
}

// QuickContractReq 一键生成合同编号并绑定单据请求。
type QuickContractReq struct {
	BillType string    `json:"billType"`
	BillID   uuid.UUID `json:"billId"`
	BillNo   string    `json:"billNo"`
	Remark   string    `json:"remark"`
}

// CreateVoucherInput 登记或上传票据/合同入参（文件可选）。
type CreateVoucherInput struct {
	BillType string
	BillID   *uuid.UUID
	BillNo   string
	Category string
	CodeMode string // auto | manual | none
	DocNo    string
	DocDate  *time.Time
	Amount   *decimal.Decimal
	Remark   string
	OrigName string
	MimeType string
	Data     []byte // 为空表示先占号/登记，不传文件
}

// UploadVoucherFileInput 补传或替换票据文件入参。
type UploadVoucherFileInput struct {
	OrigName string
	MimeType string
	Data     []byte
}

// UpdateVoucherReq 编辑票据元数据请求。
type UpdateVoucherReq struct {
	Category string           `json:"category"`
	DocNo    string           `json:"docNo"`
	DocDate  *time.Time       `json:"docDate,omitempty"`
	Amount   *decimal.Decimal `json:"amount,omitempty"`
	Remark   string           `json:"remark"`
}

// AddVoucherRefReq 关联单据请求。
type AddVoucherRefReq struct {
	BillType string    `json:"billType"`
	BillID   uuid.UUID `json:"billId"`
	BillNo   string    `json:"billNo"`
}

type billLockState struct {
	Status     string
	BillNo     string
	IsTerminal bool
	IsVoided   bool
	IsDraft    bool
	Reason     string
}

func isTerminalStatus(status, docStatus string, closed bool) bool {
	if closed {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case string(docstate.StatusDone), string(docstate.StatusClosed), string(docstate.StatusVoided):
		return true
	}
	return strings.ToLower(strings.TrimSpace(docStatus)) == docstate.Voided
}

func hasVoucherOverridePerm(ctx context.Context) bool {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return false
	}
	return sc.IsAdmin || sc.HasPerm("bill:voucher:override")
}

// hasVoucherEditPerm 判断是否具备外部台账编辑权（高于单据内 bill:attachment:upload）。
func hasVoucherEditPerm(ctx context.Context) bool {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return false
	}
	return sc.IsAdmin || sc.HasPerm("bill:voucher:edit")
}

func hasVoucherUploadPerm(ctx context.Context) bool {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return false
	}
	return sc.IsAdmin || sc.HasPerm("bill:attachment:upload")
}

// hasVoucherAnyWritePerm 具备外部台账编辑权或单据内凭证上传权（用于单据内操作与兼容调用）。
func hasVoucherAnyWritePerm(ctx context.Context) bool {
	return hasVoucherEditPerm(ctx) || hasVoucherUploadPerm(ctx)
}

func hasVoucherDeletePerm(ctx context.Context) bool {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return false
	}
	return sc.IsAdmin || sc.HasPerm("bill:voucher:delete") || sc.HasPerm("bill:attachment:delete")
}

// hasVoucherLedgerDeletePerm 具备外部台账级删除权。
func hasVoucherLedgerDeletePerm(ctx context.Context) bool {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return false
	}
	return sc.IsAdmin || sc.HasPerm("bill:voucher:delete")
}

// hasVoucherManagePerm 具备外部台账级管理权限（编辑、删除或特权维护任一即可）。
func hasVoucherManagePerm(ctx context.Context) bool {
	return hasVoucherOverridePerm(ctx) || hasVoucherEditPerm(ctx) || hasVoucherLedgerDeletePerm(ctx)
}

// allowedBillTypePrefixes 根据当前用户已授予的模块权限码推导可访问的单据类型前缀。
func allowedBillTypePrefixes(sc *authz.Scope) []string {
	if sc == nil || sc.IsAdmin {
		return nil
	}
	domains := []struct {
		permPrefix string
		btPrefix   string
	}{
		{"pur:", "pur_"},
		{"sal:", "sal_"},
		{"inv:", "inv_"},
		{"mfg:", "mfg_"},
		{"mdm:", "mdm_"},
	}
	out := make([]string, 0, len(domains))
	for _, d := range domains {
		for code := range sc.Permissions {
			if strings.HasPrefix(code, d.permPrefix) {
				out = append(out, d.btPrefix)
				break
			}
		}
	}
	return out
}

// applyVoucherVisibility 为票据与合同查询注入两层隔离：
// 1. 行级数据权限（authz.DataScope：按 dept_id / uploaded_by 过滤本人、本部门或全部）；
// 2. 业务域隔离（非管理员、非台账管理角色只能看到未绑定单据的本人/本部门记录，或绑定了自己有权限的业务域单据的记录）。
func applyVoucherVisibility(ctx context.Context, db *gorm.DB) *gorm.DB {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil || sc.IsAdmin || sc.HasPerm("bill:voucher:override") {
		return db
	}
	db = authz.DataScope(ctx, db, authz.ScopeCols{Dept: "dept_id", User: "uploaded_by"})
	if hasVoucherManagePerm(ctx) {
		return db
	}
	prefixes := allowedBillTypePrefixes(sc)
	if len(prefixes) == 0 {
		return db.Where("NOT EXISTS (SELECT 1 FROM bill_voucher_ref vr WHERE vr.voucher_id = bill_voucher.id)")
	}
	conds := make([]string, 0, len(prefixes))
	args := make([]any, 0, len(prefixes))
	for _, p := range prefixes {
		conds = append(conds, "vr.bill_type LIKE ?")
		args = append(args, p+"%")
	}
	clause := "(NOT EXISTS (SELECT 1 FROM bill_voucher_ref vr WHERE vr.voucher_id = bill_voucher.id) OR EXISTS (SELECT 1 FROM bill_voucher_ref vr WHERE vr.voucher_id = bill_voucher.id AND (" + strings.Join(conds, " OR ") + ")))"
	return db.Where(clause, args...)
}

func (s *Service) loadVisibleVoucher(ctx context.Context, id uuid.UUID) (*model.BillVoucher, error) {
	var rec model.BillVoucher
	err := applyVoucherVisibility(ctx, pgdb.DB(ctx).Model(&model.BillVoucher{})).
		Where("id = ?", id).
		First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("票据/合同记录不存在或无权访问")
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Service) inspectBillLockState(ctx context.Context, bt string, billID uuid.UUID) billLockState {
	if bt == "" || billID == uuid.Nil {
		return billLockState{}
	}
	s.mu.RLock()
	src, hasSrc := s.sources[bt]
	spec, hasSpec := s.specs[bt]
	s.mu.RUnlock()

	if hasSrc && src != nil {
		if sum, err := src.Summary(ctx, billID); err == nil && sum != nil {
			term := isTerminalStatus(sum.Status, sum.DocStatus, sum.Closed)
			isVoid := strings.EqualFold(sum.Status, string(docstate.StatusVoided)) || strings.EqualFold(sum.DocStatus, docstate.Voided)
			isDraft := strings.EqualFold(sum.DocStatus, docstate.Draft) || strings.EqualFold(sum.DocStatus, docstate.Rejected)
			reason := ""
			if term {
				switch {
				case isVoid:
					reason = "关联单据已作废，凭证已锁定"
				case sum.Closed || strings.EqualFold(sum.Status, string(docstate.StatusClosed)):
					reason = "关联单据已关闭，凭证已锁定"
				default:
					reason = "关联单据已完结，凭证已锁定"
				}
			}
			return billLockState{
				Status:     sum.Status,
				BillNo:     sum.BillNo,
				IsTerminal: term,
				IsVoided:   isVoid,
				IsDraft:    isDraft,
				Reason:     reason,
			}
		}
	}

	if hasSpec && spec.LoadState != nil {
		if st, err := spec.LoadState(ctx, billID, false); err == nil {
			term := strings.EqualFold(st.DocStatus, docstate.Voided)
			isDraft := strings.EqualFold(st.DocStatus, docstate.Draft) || strings.EqualFold(st.DocStatus, docstate.Rejected)
			reason := ""
			if term {
				reason = "关联单据已作废，凭证已锁定"
			}
			return billLockState{
				Status:     st.DocStatus,
				BillNo:     st.BillNo,
				IsTerminal: term,
				IsVoided:   term,
				IsDraft:    isDraft,
				Reason:     reason,
			}
		}
	}
	return billLockState{}
}

// nextUniqueContractCode 并发安全生成唯一合同编号，自动跳过已被手工录入占用的编号。
func (s *Service) nextUniqueContractCode(ctx context.Context) (string, error) {
	const maxAttempts = 20
	db := pgdb.DB(ctx)
	for i := 0; i < maxAttempts; i++ {
		code, err := s.NextCode(ctx, RuleCodeContract, nil)
		if err != nil {
			return "", err
		}
		var cnt int64
		if err := db.Model(&model.BillVoucher{}).
			Where("category = ? AND status <> ? AND doc_no = ?", model.AttachmentCategoryContract, model.VoucherStatusVoided, code).
			Count(&cnt).Error; err != nil {
			return "", err
		}
		if cnt == 0 {
			return code, nil
		}
	}
	return "", httpx.Conflict("自动生成合同编号冲突次数过多，请检查编码规则或手动输入")
}

func (s *Service) ensureContractNoUnique(ctx context.Context, docNo string, excludeID uuid.UUID) error {
	docNo = strings.TrimSpace(docNo)
	if docNo == "" {
		return nil
	}
	q := pgdb.DB(ctx).Model(&model.BillVoucher{}).
		Where("category = ? AND status <> ? AND doc_no = ?", model.AttachmentCategoryContract, model.VoucherStatusVoided, docNo)
	if excludeID != uuid.Nil {
		q = q.Where("id <> ?", excludeID)
	}
	var cnt int64
	if err := q.Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.Conflict("合同编号已存在: " + docNo)
	}
	return nil
}

// evaluateVoucherLock 判定凭证当前是否处于终态锁定，以及普通用户是否可做一次性补传文件。
func (s *Service) evaluateVoucherLock(ctx context.Context, v *model.BillVoucher, refs []model.BillVoucherRef) (locked bool, lockedReason string, allowGraceUpload bool) {
	if v.Status == model.VoucherStatusVoided {
		return true, "该凭证已作废", false
	}
	hasTerminal := false
	hasVoided := false
	firstReason := ""
	for _, r := range refs {
		st := s.inspectBillLockState(ctx, r.BillType, r.BillID)
		if st.IsTerminal {
			hasTerminal = true
			if firstReason == "" {
				firstReason = st.Reason
			}
			if st.IsVoided {
				hasVoided = true
			}
		}
	}
	if !hasTerminal {
		return false, "", false
	}
	// 完结宽限期：仅对 pending_file 且无作废关联单据时放行一次性补传归档
	graceDays := s.GetInt(ctx, ParamPostDoneGraceDays, 0)
	if graceDays > 0 && !hasVoided && v.Status == model.VoucherStatusPendingFile {
		if time.Since(v.CreatedAt) <= time.Duration(graceDays)*24*time.Hour {
			return true, firstReason, true
		}
	}
	return true, firstReason, false
}

func (s *Service) checkBillRefMutable(ctx context.Context, bt string, billID uuid.UUID) (billLockState, bool, error) {
	st := s.inspectBillLockState(ctx, bt, billID)
	if !st.IsTerminal {
		return st, false, nil
	}
	if hasVoucherOverridePerm(ctx) {
		return st, true, nil
	}
	return st, false, httpx.Forbidden(st.Reason + "，仅管理员或具备特权维护权限的角色可操作")
}

// QuickGenerateContract 一键按规则生成合同编号并绑定到指定单据（状态 pending_file）。
func (s *Service) QuickGenerateContract(ctx context.Context, req QuickContractReq) (*VoucherDTO, error) {
	bt := strings.TrimSpace(req.BillType)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("无效的单据类型: " + bt)
	}
	if req.BillID == uuid.Nil {
		return nil, httpx.BadRequest("单据 ID 不能为空")
	}
	return s.CreateVoucher(ctx, CreateVoucherInput{
		BillType: bt,
		BillID:   &req.BillID,
		BillNo:   req.BillNo,
		Category: model.AttachmentCategoryContract,
		CodeMode: model.VoucherCodeModeAuto,
		Remark:   req.Remark,
	})
}

// CreateVoucher 登记或上传票据/合同（文件可选；支持自动生成合同号或手动输入）。
func (s *Service) CreateVoucher(ctx context.Context, in CreateVoucherInput) (*VoucherDTO, error) {
	if in.BillID == nil || *in.BillID == uuid.Nil {
		// 外部台账独立登记（未绑定业务单据）需具备台账编辑权限
		if !hasVoucherEditPerm(ctx) {
			return nil, httpx.Forbidden("缺少票据与合同台账编辑权限（bill:voucher:edit）")
		}
	} else {
		if !hasVoucherAnyWritePerm(ctx) {
			return nil, httpx.Forbidden("缺少单据凭证上传或台账编辑权限")
		}
	}

	cat := normalizeAttachmentCategory(in.Category)
	if !model.IsValidAttachmentCategory(cat) {
		return nil, httpx.BadRequest("不支持的凭证分类: " + cat)
	}

	var bt string
	var billID uuid.UUID
	var billNo string
	overrideUsed := false
	if in.BillID != nil && *in.BillID != uuid.Nil {
		bt = strings.TrimSpace(in.BillType)
		if !billtype.IsValid(bt) {
			return nil, httpx.BadRequest("无效的单据类型: " + bt)
		}
		billID = *in.BillID
		st, ov, err := s.checkBillRefMutable(ctx, bt, billID)
		if err != nil {
			return nil, err
		}
		overrideUsed = ov
		billNo = strings.TrimSpace(in.BillNo)
		if billNo == "" {
			billNo = st.BillNo
		}
	}

	codeMode := strings.ToLower(strings.TrimSpace(in.CodeMode))
	docNo := strings.TrimSpace(in.DocNo)

	if cat == model.AttachmentCategoryContract && codeMode == model.VoucherCodeModeAuto {
		generated, err := s.nextUniqueContractCode(ctx)
		if err != nil {
			return nil, err
		}
		docNo = generated
	} else {
		if docNo == "" {
			codeMode = model.VoucherCodeModeNone
		} else {
			codeMode = model.VoucherCodeModeManual
		}
	}

	if cat == model.AttachmentCategoryContract && docNo != "" {
		if err := s.ensureContractNoUnique(ctx, docNo, uuid.Nil); err != nil {
			return nil, err
		}
	}

	hasFile := len(in.Data) > 0
	if !hasFile && docNo == "" {
		return nil, httpx.BadRequest("请上传凭证文件，或填写/自动生成编号后再登记")
	}

	var fileMeta *fileapi.FileMeta
	if hasFile {
		if s.fileSvc == nil {
			return nil, httpx.Internal("附件存储服务未装配", nil)
		}
		bizType := bt
		if bizType == "" {
			bizType = "bill_voucher"
		}
		var bizID *uuid.UUID
		if billID != uuid.Nil {
			idCopy := billID
			bizID = &idCopy
		}
		meta, err := s.fileSvc.SaveBytes(ctx, in.Data, fileapi.SaveOpts{
			BizType:  bizType,
			BizID:    bizID,
			Tag:      cat,
			OrigName: in.OrigName,
			MimeType: in.MimeType,
			IsTemp:   false,
		})
		if err != nil {
			return nil, err
		}
		fileMeta = meta
	}

	var amt *decimal.Decimal
	if in.Amount != nil {
		v := money.RoundAmount(*in.Amount)
		amt = &v
	}

	status := model.VoucherStatusPendingFile
	rec := model.BillVoucher{
		Category: cat,
		DocNo:    docNo,
		CodeMode: codeMode,
		Status:   status,
		DocDate:  in.DocDate,
		Amount:   amt,
		Remark:   strings.TrimSpace(in.Remark),
	}
	if fileMeta != nil {
		fid := fileMeta.ID
		rec.Status = model.VoucherStatusArchived
		rec.FileID = &fid
		rec.FileName = fileMeta.OrigName
		rec.MimeType = fileMeta.MimeType
		rec.SizeBytes = fileMeta.SizeBytes
		rec.HasThumb = fileMeta.HasThumb
	}
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		u := id.UserID
		rec.UploadedBy = &u
		rec.UploadedByName = id.Username
	}
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil && sc.DeptID != nil && *sc.DeptID != uuid.Nil {
		d := *sc.DeptID
		rec.DeptID = &d
	}

	var refs []model.BillVoucherRef
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(&rec).Error; err != nil {
			return err
		}
		if billID != uuid.Nil {
			ref := model.BillVoucherRef{
				VoucherID: rec.ID,
				BillType:  bt,
				BillID:    billID,
				BillNo:    billNo,
				CreatedBy: rec.UploadedBy,
			}
			if err := pgdb.DB(txCtx).Create(&ref).Error; err != nil {
				return err
			}
			refs = append(refs, ref)

			prefix := ""
			if overrideUsed {
				prefix = "[特权维护]"
			}
			comment := fmt.Sprintf("%s登记[%s]", prefix, attachmentCategoryLabel(cat))
			if rec.FileName != "" {
				comment = fmt.Sprintf("%s上传[%s] %s", prefix, attachmentCategoryLabel(cat), rec.FileName)
			}
			if rec.DocNo != "" {
				comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
			}
			return s.LogAction(txCtx, api.DocLogInput{
				BillType: bt,
				BillID:   billID,
				BillNo:   billNo,
				Action:   ActionAttachAdd,
				Comment:  comment,
			})
		}
		return nil
	}); err != nil {
		if fileMeta != nil && s.fileSvc != nil {
			_ = s.fileSvc.Delete(ctx, fileMeta.ID)
		}
		return nil, err
	}

	dto := s.buildVoucherDTO(ctx, &rec, refs, bt, true, in.BillID == nil || *in.BillID == uuid.Nil)
	return &dto, nil
}

// UploadVoucherFile 为已有票据/合同记录补传或替换扫描件（pending_file 自动转为 archived）。
func (s *Service) UploadVoucherFile(ctx context.Context, voucherID uuid.UUID, in UploadVoucherFileInput) (*VoucherDTO, error) {
	if !hasVoucherAnyWritePerm(ctx) {
		return nil, httpx.Forbidden("缺少单据凭证上传或台账编辑权限")
	}
	if s.fileSvc == nil {
		return nil, httpx.Internal("附件存储服务未装配", nil)
	}
	if len(in.Data) == 0 {
		return nil, httpx.BadRequest("请选择要上传的凭证文件")
	}

	recPtr, err := s.loadVisibleVoucher(ctx, voucherID)
	if err != nil {
		return nil, err
	}
	rec := *recPtr
	if rec.Status == model.VoucherStatusVoided {
		return nil, httpx.BadRequest("已作废的记录不可上传文件")
	}

	var refs []model.BillVoucherRef
	if err := pgdb.DB(ctx).Where("voucher_id = ?", rec.ID).Find(&refs).Error; err != nil {
		return nil, err
	}

	locked, lockedReason, allowGrace := s.evaluateVoucherLock(ctx, &rec, refs)
	overrideUsed := false
	if locked && !allowGrace {
		if !hasVoucherOverridePerm(ctx) {
			return nil, httpx.Forbidden(lockedReason + "，仅管理员或具备特权维护权限的角色可上传/替换文件")
		}
		overrideUsed = true
	}

	bizType := "bill_voucher"
	var bizID *uuid.UUID
	if len(refs) > 0 {
		bizType = refs[0].BillType
		idCopy := refs[0].BillID
		bizID = &idCopy
	}
	meta, err := s.fileSvc.SaveBytes(ctx, in.Data, fileapi.SaveOpts{
		BizType:  bizType,
		BizID:    bizID,
		Tag:      rec.Category,
		OrigName: in.OrigName,
		MimeType: in.MimeType,
		IsTemp:   false,
	})
	if err != nil {
		return nil, err
	}

	oldFileID := rec.FileID
	newFileID := meta.ID
	updates := map[string]any{
		"status":     model.VoucherStatusArchived,
		"file_id":    &newFileID,
		"file_name":  meta.OrigName,
		"mime_type":  meta.MimeType,
		"size_bytes": meta.SizeBytes,
		"has_thumb":  meta.HasThumb,
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&rec).Updates(updates).Error; err != nil {
			return err
		}
		prefix := ""
		if overrideUsed {
			prefix = "[特权维护]"
		}
		verb := "补传归档"
		if oldFileID != nil && *oldFileID != uuid.Nil {
			verb = "替换文件"
		}
		comment := fmt.Sprintf("%s%s[%s] %s", prefix, verb, attachmentCategoryLabel(rec.Category), meta.OrigName)
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		for _, r := range refs {
			if err := s.LogAction(txCtx, api.DocLogInput{
				BillType: r.BillType,
				BillID:   r.BillID,
				BillNo:   r.BillNo,
				Action:   ActionAttachEdit,
				Comment:  comment,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		_ = s.fileSvc.Delete(ctx, newFileID)
		return nil, err
	}

	if oldFileID != nil && *oldFileID != uuid.Nil && *oldFileID != newFileID {
		var remain int64
		_ = pgdb.DB(ctx).Model(&model.BillVoucher{}).Where("file_id = ?", *oldFileID).Count(&remain).Error
		if remain == 0 {
			_ = s.fileSvc.Delete(ctx, *oldFileID)
		}
	}

	rec.Status = model.VoucherStatusArchived
	rec.FileID = &newFileID
	rec.FileName = meta.OrigName
	rec.MimeType = meta.MimeType
	rec.SizeBytes = meta.SizeBytes
	rec.HasThumb = meta.HasThumb

	dto := s.buildVoucherDTO(ctx, &rec, refs, "", true, false)
	return &dto, nil
}

// UpdateVoucher 更新票据/合同元数据（分类、编号、日期、金额、备注）。
func (s *Service) UpdateVoucher(ctx context.Context, id uuid.UUID, req UpdateVoucherReq) (*VoucherDTO, error) {
	if !hasVoucherAnyWritePerm(ctx) {
		return nil, httpx.Forbidden("缺少单据凭证编辑或台账编辑权限")
	}
	recPtr, err := s.loadVisibleVoucher(ctx, id)
	if err != nil {
		return nil, err
	}
	rec := *recPtr
	if rec.Status == model.VoucherStatusVoided {
		return nil, httpx.BadRequest("已作废的记录不可编辑")
	}

	var refs []model.BillVoucherRef
	if err := pgdb.DB(ctx).Where("voucher_id = ?", rec.ID).Find(&refs).Error; err != nil {
		return nil, err
	}
	locked, lockedReason, _ := s.evaluateVoucherLock(ctx, &rec, refs)
	overrideUsed := false
	if locked {
		if !hasVoucherOverridePerm(ctx) {
			return nil, httpx.Forbidden(lockedReason + "，仅管理员或具备特权维护权限的角色可编辑")
		}
		overrideUsed = true
	}

	cat := normalizeAttachmentCategory(req.Category)
	if !model.IsValidAttachmentCategory(cat) {
		return nil, httpx.BadRequest("不支持的凭证分类: " + cat)
	}
	docNo := strings.TrimSpace(req.DocNo)
	if cat == model.AttachmentCategoryContract && docNo != "" {
		if err := s.ensureContractNoUnique(ctx, docNo, rec.ID); err != nil {
			return nil, err
		}
	}

	var amt *decimal.Decimal
	if req.Amount != nil {
		v := money.RoundAmount(*req.Amount)
		amt = &v
	}

	updates := map[string]any{
		"category": cat,
		"doc_no":   docNo,
		"doc_date": req.DocDate,
		"amount":   amt,
		"remark":   strings.TrimSpace(req.Remark),
	}
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&rec).Updates(updates).Error; err != nil {
			return err
		}
		prefix := ""
		if overrideUsed {
			prefix = "[特权维护]"
		}
		comment := fmt.Sprintf("%s编辑[%s]", prefix, attachmentCategoryLabel(cat))
		if docNo != "" {
			comment += fmt.Sprintf("（编号：%s）", docNo)
		}
		for _, r := range refs {
			if err := s.LogAction(txCtx, api.DocLogInput{
				BillType: r.BillType,
				BillID:   r.BillID,
				BillNo:   r.BillNo,
				Action:   ActionAttachEdit,
				Comment:  comment,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	rec.Category = cat
	rec.DocNo = docNo
	rec.DocDate = req.DocDate
	rec.Amount = amt
	rec.Remark = strings.TrimSpace(req.Remark)

	dto := s.buildVoucherDTO(ctx, &rec, refs, "", true, false)
	return &dto, nil
}

// AddVoucherRef 将已有票据/合同关联到新单据（支持框架合同一证多单）。
func (s *Service) AddVoucherRef(ctx context.Context, voucherID uuid.UUID, req AddVoucherRefReq) (*VoucherDTO, error) {
	if !hasVoucherEditPerm(ctx) {
		return nil, httpx.Forbidden("缺少票据与合同台账编辑权限（bill:voucher:edit）")
	}
	bt := strings.TrimSpace(req.BillType)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("无效的单据类型: " + bt)
	}
	if req.BillID == uuid.Nil {
		return nil, httpx.BadRequest("单据 ID 不能为空")
	}

	recPtr, err := s.loadVisibleVoucher(ctx, voucherID)
	if err != nil {
		return nil, err
	}
	rec := *recPtr
	if rec.Status == model.VoucherStatusVoided {
		return nil, httpx.BadRequest("已作废的记录不可关联单据")
	}

	st, overrideUsed, err := s.checkBillRefMutable(ctx, bt, req.BillID)
	if err != nil {
		return nil, err
	}
	billNo := strings.TrimSpace(req.BillNo)
	if billNo == "" {
		billNo = st.BillNo
	}

	var exists int64
	if err := pgdb.DB(ctx).Model(&model.BillVoucherRef{}).
		Where("voucher_id = ? AND bill_type = ? AND bill_id = ?", rec.ID, bt, req.BillID).
		Count(&exists).Error; err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, httpx.Conflict("该单据已关联此票据/合同")
	}

	var uid *uuid.UUID
	if me, ok := auth.FromCtx(ctx); ok && me.UserID != uuid.Nil {
		u := me.UserID
		uid = &u
	}
	ref := model.BillVoucherRef{
		VoucherID: rec.ID,
		BillType:  bt,
		BillID:    req.BillID,
		BillNo:    billNo,
		CreatedBy: uid,
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(&ref).Error; err != nil {
			return err
		}
		prefix := ""
		if overrideUsed {
			prefix = "[特权维护]"
		}
		comment := fmt.Sprintf("%s关联[%s]", prefix, attachmentCategoryLabel(rec.Category))
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		return s.LogAction(txCtx, api.DocLogInput{
			BillType: bt,
			BillID:   req.BillID,
			BillNo:   billNo,
			Action:   ActionAttachAdd,
			Comment:  comment,
		})
	}); err != nil {
		return nil, err
	}

	var refs []model.BillVoucherRef
	_ = pgdb.DB(ctx).Where("voucher_id = ?", rec.ID).Order("created_at ASC").Find(&refs).Error
	dto := s.buildVoucherDTO(ctx, &rec, refs, "", true, true)
	return &dto, nil
}

// RemoveVoucherRef 解除票据与某张单据的关联关系。
func (s *Service) RemoveVoucherRef(ctx context.Context, voucherID, refID uuid.UUID) error {
	if !hasVoucherEditPerm(ctx) {
		return httpx.Forbidden("缺少票据与合同台账编辑权限（bill:voucher:edit）")
	}
	recPtr, err := s.loadVisibleVoucher(ctx, voucherID)
	if err != nil {
		return err
	}
	rec := *recPtr
	var ref model.BillVoucherRef
	if err := pgdb.DB(ctx).First(&ref, "id = ? AND voucher_id = ?", refID, voucherID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("关联记录不存在")
		}
		return err
	}
	_, overrideUsed, err := s.checkBillRefMutable(ctx, ref.BillType, ref.BillID)
	if err != nil {
		return err
	}

	return s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Delete(&ref).Error; err != nil {
			return err
		}
		prefix := ""
		if overrideUsed {
			prefix = "[特权维护]"
		}
		comment := fmt.Sprintf("%s解除关联[%s]", prefix, attachmentCategoryLabel(rec.Category))
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		return s.LogAction(txCtx, api.DocLogInput{
			BillType: ref.BillType,
			BillID:   ref.BillID,
			BillNo:   ref.BillNo,
			Action:   ActionAttachRemove,
			Comment:  comment,
		})
	})
}

// VoidVoucher 作废票据/合同（保留留痕，不回收序号）。
func (s *Service) VoidVoucher(ctx context.Context, id uuid.UUID, remark string) (*VoucherDTO, error) {
	if !hasVoucherAnyWritePerm(ctx) && !hasVoucherDeletePerm(ctx) {
		return nil, httpx.Forbidden("缺少票据/合同作废权限")
	}
	recPtr, err := s.loadVisibleVoucher(ctx, id)
	if err != nil {
		return nil, err
	}
	rec := *recPtr
	if rec.Status == model.VoucherStatusVoided {
		return nil, httpx.BadRequest("该记录已处于作废状态")
	}

	var refs []model.BillVoucherRef
	if err := pgdb.DB(ctx).Where("voucher_id = ?", rec.ID).Find(&refs).Error; err != nil {
		return nil, err
	}
	locked, lockedReason, _ := s.evaluateVoucherLock(ctx, &rec, refs)
	overrideUsed := false
	if locked {
		if !hasVoucherOverridePerm(ctx) {
			return nil, httpx.Forbidden(lockedReason + "，仅管理员或具备特权维护权限的角色可作废")
		}
		overrideUsed = true
	}

	newRemark := rec.Remark
	if r := strings.TrimSpace(remark); r != "" {
		if newRemark != "" {
			newRemark = newRemark + "；作废原因：" + r
		} else {
			newRemark = "作废原因：" + r
		}
		if len(newRemark) > 500 {
			newRemark = newRemark[:500]
		}
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&rec).Updates(map[string]any{
			"status": model.VoucherStatusVoided,
			"remark": newRemark,
		}).Error; err != nil {
			return err
		}
		prefix := ""
		if overrideUsed {
			prefix = "[特权维护]"
		}
		comment := fmt.Sprintf("%s作废[%s]", prefix, attachmentCategoryLabel(rec.Category))
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		for _, r := range refs {
			if err := s.LogAction(txCtx, api.DocLogInput{
				BillType: r.BillType,
				BillID:   r.BillID,
				BillNo:   r.BillNo,
				Action:   ActionAttachRemove,
				Comment:  comment,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	rec.Status = model.VoucherStatusVoided
	rec.Remark = newRemark
	dto := s.buildVoucherDTO(ctx, &rec, refs, "", true, false)
	return &dto, nil
}

// DeleteVoucher 删除票据/合同（软删除本体并清理关联与无引用文件）。
func (s *Service) DeleteVoucher(ctx context.Context, id uuid.UUID) error {
	recPtr, err := s.loadVisibleVoucher(ctx, id)
	if err != nil {
		return err
	}
	rec := *recPtr
	var refs []model.BillVoucherRef
	if err := pgdb.DB(ctx).Where("voucher_id = ?", rec.ID).Find(&refs).Error; err != nil {
		return err
	}

	locked, lockedReason, _ := s.evaluateVoucherLock(ctx, &rec, refs)
	if locked && !hasVoucherOverridePerm(ctx) {
		return httpx.Forbidden(lockedReason + "，仅管理员或具备特权维护权限的角色可删除")
	}
	if !s.canDeleteVoucher(ctx, &rec, refs, locked) {
		return httpx.Forbidden("仅上传人本人（未锁定草稿/待补传状态）或具备强制删除权限的角色可删除")
	}

	var remainRefs int64
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("voucher_id = ?", rec.ID).Delete(&model.BillVoucherRef{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Delete(&rec).Error; err != nil {
			return err
		}
		if rec.FileID != nil && *rec.FileID != uuid.Nil {
			if err := pgdb.DB(txCtx).Model(&model.BillVoucher{}).
				Where("file_id = ?", *rec.FileID).
				Count(&remainRefs).Error; err != nil {
				return err
			}
		}
		comment := fmt.Sprintf("删除[%s] %s", attachmentCategoryLabel(rec.Category), rec.FileName)
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		for _, r := range refs {
			if err := s.LogAction(txCtx, api.DocLogInput{
				BillType: r.BillType,
				BillID:   r.BillID,
				BillNo:   r.BillNo,
				Action:   ActionAttachRemove,
				Comment:  comment,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}

	if rec.FileID != nil && *rec.FileID != uuid.Nil && remainRefs == 0 && s.fileSvc != nil {
		_ = s.fileSvc.Delete(ctx, *rec.FileID)
	}
	return nil
}

// BatchDeleteVouchers 批量删除票据/合同（任一记录无权或已锁定则整体拒绝，保证原子性）。
func (s *Service) BatchDeleteVouchers(ctx context.Context, ids []uuid.UUID) (int, error) {
	if len(ids) == 0 {
		return 0, httpx.BadRequest("请选择要删除的凭证记录")
	}
	// 去重
	seen := make(map[uuid.UUID]struct{}, len(ids))
	uniqueIDs := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			uniqueIDs = append(uniqueIDs, id)
		}
	}
	if len(uniqueIDs) == 0 {
		return 0, httpx.BadRequest("请选择要删除的凭证记录")
	}

	var recs []model.BillVoucher
	if err := applyVoucherVisibility(ctx, pgdb.DB(ctx).Model(&model.BillVoucher{})).
		Where("id IN ?", uniqueIDs).
		Find(&recs).Error; err != nil {
		return 0, err
	}
	if len(recs) != len(uniqueIDs) {
		return 0, httpx.Forbidden("部分所选凭证不存在或无权删除，已取消本次批量删除")
	}

	refsByVoucher, err := s.loadRefsByVoucherIDs(ctx, recs)
	if err != nil {
		return 0, err
	}

	for i := range recs {
		rec := &recs[i]
		refs := refsByVoucher[rec.ID]
		locked, lockedReason, _ := s.evaluateVoucherLock(ctx, rec, refs)
		if locked && !hasVoucherOverridePerm(ctx) {
			label := rec.DocNo
			if label == "" {
				label = rec.FileName
			}
			return 0, httpx.Forbidden(fmt.Sprintf("凭证「%s」%s，仅管理员或具备特权维护权限的角色可删除", label, lockedReason))
		}
		if !s.canDeleteVoucher(ctx, rec, refs, locked) {
			label := rec.DocNo
			if label == "" {
				label = rec.FileName
			}
			return 0, httpx.Forbidden(fmt.Sprintf("无权删除凭证「%s」（仅上传人本人未锁定待补传/草稿或具备删除权限的角色可删除）", label))
		}
	}

	candidateFiles := make(map[uuid.UUID]struct{})
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("voucher_id IN ?", uniqueIDs).Delete(&model.BillVoucherRef{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("id IN ?", uniqueIDs).Delete(&model.BillVoucher{}).Error; err != nil {
			return err
		}
		for i := range recs {
			rec := &recs[i]
			if rec.FileID != nil && *rec.FileID != uuid.Nil {
				candidateFiles[*rec.FileID] = struct{}{}
			}
			comment := fmt.Sprintf("批量删除[%s] %s", attachmentCategoryLabel(rec.Category), rec.FileName)
			if rec.DocNo != "" {
				comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
			}
			for _, r := range refsByVoucher[rec.ID] {
				if err := s.LogAction(txCtx, api.DocLogInput{
					BillType: r.BillType,
					BillID:   r.BillID,
					BillNo:   r.BillNo,
					Action:   ActionAttachRemove,
					Comment:  comment,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}

	if s.fileSvc != nil {
		for fid := range candidateFiles {
			var remain int64
			if err := pgdb.DB(ctx).Model(&model.BillVoucher{}).Where("file_id = ?", fid).Count(&remain).Error; err == nil && remain == 0 {
				_ = s.fileSvc.Delete(ctx, fid)
			}
		}
	}
	return len(recs), nil
}

// ListVouchersByBill 查询指定单据关联的全部票据与合同。
func (s *Service) ListVouchersByBill(ctx context.Context, bt string, billID uuid.UUID, category string) (*VoucherByBillResp, error) {
	bt = strings.TrimSpace(bt)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("无效的单据类型: " + bt)
	}
	if billID == uuid.Nil {
		return nil, httpx.BadRequest("单据 ID 不能为空")
	}

	var refIDs []uuid.UUID
	if err := pgdb.DB(ctx).Model(&model.BillVoucherRef{}).
		Where("bill_type = ? AND bill_id = ?", bt, billID).
		Pluck("voucher_id", &refIDs).Error; err != nil {
		return nil, err
	}

	billSt := s.inspectBillLockState(ctx, bt, billID)
	resp := &VoucherByBillResp{
		List:             make([]VoucherDTO, 0),
		BillLocked:       billSt.IsTerminal,
		BillLockedReason: billSt.Reason,
		CanOverride:      hasVoucherOverridePerm(ctx),
	}
	if len(refIDs) == 0 {
		return resp, nil
	}

	q := pgdb.DB(ctx).Model(&model.BillVoucher{}).Where("id IN ?", refIDs)
	if cat := strings.TrimSpace(category); cat != "" {
		q = q.Where("category = ?", cat)
	}
	var rows []model.BillVoucher
	if err := q.Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}

	refsByVoucher, err := s.loadRefsByVoucherIDs(ctx, rows)
	if err != nil {
		return nil, err
	}

	// 计算当前用户在行级 DataScope + 业务域规则下具备写操作视野的凭证集合，确保前端按钮状态与后端 loadVisibleVoucher 严格一致。
	writableSet := make(map[uuid.UUID]bool, len(rows))
	var writableIDs []uuid.UUID
	if err := applyVoucherVisibility(ctx, pgdb.DB(ctx).Model(&model.BillVoucher{})).
		Where("id IN ?", refIDs).
		Pluck("id", &writableIDs).Error; err == nil {
		for _, id := range writableIDs {
			writableSet[id] = true
		}
	}

	canSeeAmt := canViewAttachmentAmount(ctx, bt)
	invoiceSum := decimal.Zero
	hasInvoiceAmt := false

	for i := range rows {
		r := &rows[i]
		dto := s.buildVoucherDTO(ctx, r, refsByVoucher[r.ID], bt, writableSet[r.ID], false)
		resp.List = append(resp.List, dto)
		if r.Status == model.VoucherStatusVoided {
			continue
		}
		if r.Category == model.AttachmentCategoryContract {
			resp.ContractCount++
			if r.Status == model.VoucherStatusPendingFile {
				resp.PendingContractCount++
			}
		}
		if r.Category == model.AttachmentCategoryInvoice {
			resp.InvoiceCount++
			if canSeeAmt && r.Amount != nil {
				invoiceSum = invoiceSum.Add(*r.Amount)
				hasInvoiceAmt = true
			}
		}
	}
	resp.Total = len(resp.List)
	if canSeeAmt && hasInvoiceAmt {
		v := money.RoundAmount(invoiceSum)
		resp.InvoiceAmountTotal = &v
	}
	return resp, nil
}

// CountVouchersByBills 批量统计多张单据的有效凭证数量（不含已作废）。
func (s *Service) CountVouchersByBills(ctx context.Context, bt string, billIDs []uuid.UUID) (map[string]int64, error) {
	bt = strings.TrimSpace(bt)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("无效的单据类型: " + bt)
	}
	out := make(map[string]int64, len(billIDs))
	if len(billIDs) == 0 {
		return out, nil
	}
	type countRow struct {
		BillID uuid.UUID `gorm:"column:bill_id"`
		Cnt    int64     `gorm:"column:cnt"`
	}
	var rows []countRow
	if err := pgdb.DB(ctx).Table("bill_voucher_ref r").
		Select("r.bill_id, COUNT(DISTINCT r.voucher_id) AS cnt").
		Joins("JOIN bill_voucher v ON v.id = r.voucher_id AND v.deleted_at IS NULL AND v.status <> ?", model.VoucherStatusVoided).
		Where("r.bill_type = ? AND r.bill_id IN ?", bt, billIDs).
		Group("r.bill_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.BillID.String()] = r.Cnt
	}
	return out, nil
}

// ListVouchers 全局票据与合同台账分页查询。
func (s *Service) ListVouchers(ctx context.Context, q ListVouchersQuery) (*ListVouchersResp, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	db := applyVoucherVisibility(ctx, pgdb.DB(ctx).Model(&model.BillVoucher{}))
	if cat := strings.TrimSpace(q.Category); cat != "" {
		db = db.Where("category = ?", cat)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		db = db.Where("status = ?", st)
	}
	if bt := strings.TrimSpace(q.BillType); bt != "" {
		db = db.Where("EXISTS (SELECT 1 FROM bill_voucher_ref r WHERE r.voucher_id = bill_voucher.id AND r.bill_type = ?)", bt)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where(
			"(doc_no ILIKE ? OR file_name ILIKE ? OR remark ILIKE ? OR EXISTS (SELECT 1 FROM bill_voucher_ref r WHERE r.voucher_id = bill_voucher.id AND r.bill_no ILIKE ?))",
			like, like, like, like,
		)
	}
	if df := strings.TrimSpace(q.DateFrom); df != "" {
		if t, err := time.Parse("2006-01-02", df); err == nil {
			db = db.Where("COALESCE(doc_date, created_at::date) >= ?", t)
		}
	}
	if dt := strings.TrimSpace(q.DateTo); dt != "" {
		if t, err := time.Parse("2006-01-02", dt); err == nil {
			db = db.Where("COALESCE(doc_date, created_at::date) <= ?", t)
		}
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}

	var rows []model.BillVoucher
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, err
	}

	refsByVoucher, err := s.loadRefsByVoucherIDs(ctx, rows)
	if err != nil {
		return nil, err
	}

	var pendingTotal, pendingContract int64
	_ = applyVoucherVisibility(ctx, pgdb.DB(ctx).Model(&model.BillVoucher{})).
		Where("status = ?", model.VoucherStatusPendingFile).
		Count(&pendingTotal).Error
	_ = applyVoucherVisibility(ctx, pgdb.DB(ctx).Model(&model.BillVoucher{})).
		Where("category = ? AND status = ?", model.AttachmentCategoryContract, model.VoucherStatusPendingFile).
		Count(&pendingContract).Error

	list := make([]VoucherDTO, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		list = append(list, s.buildVoucherDTO(ctx, r, refsByVoucher[r.ID], "", true, true))
	}

	return &ListVouchersResp{
		List:                 list,
		Total:                total,
		PendingTotalCount:    pendingTotal,
		PendingContractCount: pendingContract,
		CanOverride:          hasVoucherOverridePerm(ctx),
	}, nil
}

func (s *Service) loadRefsByVoucherIDs(ctx context.Context, rows []model.BillVoucher) (map[uuid.UUID][]model.BillVoucherRef, error) {
	out := make(map[uuid.UUID][]model.BillVoucherRef, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	var refs []model.BillVoucherRef
	if err := pgdb.DB(ctx).Where("voucher_id IN ?", ids).Order("created_at ASC").Find(&refs).Error; err != nil {
		return nil, err
	}
	for _, r := range refs {
		out[r.VoucherID] = append(out[r.VoucherID], r)
	}
	return out, nil
}

func (s *Service) canDeleteVoucher(ctx context.Context, v *model.BillVoucher, refs []model.BillVoucherRef, locked bool) bool {
	override := hasVoucherOverridePerm(ctx)
	if locked && !override {
		return false
	}
	if hasVoucherDeletePerm(ctx) {
		return true
	}
	// 非强制删除权：仅允许待补传状态、未关联单据或所有关联单据均处草稿态且为上传人本人
	if hasVoucherAnyWritePerm(ctx) {
		if me, ok := auth.FromCtx(ctx); ok && v.UploadedBy != nil && *v.UploadedBy == me.UserID {
			if v.Status == model.VoucherStatusPendingFile || len(refs) == 0 {
				return true
			}
			allDraft := true
			for _, r := range refs {
				if !s.inspectBillLockState(ctx, r.BillType, r.BillID).IsDraft {
					allDraft = false
					break
				}
			}
			if allDraft {
				return true
			}
		}
	}
	return false
}

func canViewVoucherAmount(ctx context.Context, contextBillType string, refs []model.BillVoucherRef) bool {
	if contextBillType != "" {
		return canViewAttachmentAmount(ctx, contextBillType)
	}
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil || sc.IsAdmin {
		return true
	}
	for _, r := range refs {
		if strings.HasPrefix(r.BillType, "pur_") && !sc.HasPerm(mask.PermPurPrice) {
			return false
		}
		if strings.HasPrefix(r.BillType, "sal_") && !sc.HasPerm(mask.PermSalPrice) {
			return false
		}
	}
	return true
}

func (s *Service) buildVoucherDTO(ctx context.Context, v *model.BillVoucher, refs []model.BillVoucherRef, contextBillType string, writableInScope bool, isLedgerView bool) VoucherDTO {
	locked, lockedReason, allowGrace := s.evaluateVoucherLock(ctx, v, refs)
	override := hasVoucherOverridePerm(ctx)

	// 外部凭证管理台账（isLedgerView=true）以台账级权限 bill:voucher:edit / bill:voucher:delete 为准，权限高于单据详情页；
	// 单据详情页（isLedgerView=false）允许 bill:voucher:edit 或 bill:attachment:upload，且严格受 writableInScope 约束。
	var canWritePerm bool
	if isLedgerView {
		canWritePerm = hasVoucherEditPerm(ctx)
	} else {
		canWritePerm = hasVoucherAnyWritePerm(ctx)
	}

	isVoided := v.Status == model.VoucherStatusVoided
	canEdit := writableInScope && !isVoided && canWritePerm && (!locked || override)
	canUploadFile := writableInScope && !isVoided && canWritePerm && (!locked || allowGrace || override)
	canVoid := writableInScope && !isVoided && (canWritePerm || hasVoucherDeletePerm(ctx)) && (!locked || override)
	canDelete := writableInScope && s.canDeleteVoucher(ctx, v, refs, locked)

	var amt *decimal.Decimal
	if canViewVoucherAmount(ctx, contextBillType, refs) && v.Amount != nil {
		val := *v.Amount
		amt = &val
	}

	refDTOs := make([]VoucherRefDTO, 0, len(refs))
	for _, r := range refs {
		st := s.inspectBillLockState(ctx, r.BillType, r.BillID)
		btName := r.BillType
		if m, ok := billtype.Lookup(r.BillType); ok {
			btName = m.Name
		}
		billNo := r.BillNo
		if billNo == "" {
			billNo = st.BillNo
		}
		refDTOs = append(refDTOs, VoucherRefDTO{
			ID:           r.ID,
			BillType:     r.BillType,
			BillTypeName: btName,
			BillID:       r.BillID,
			BillNo:       billNo,
			BillStatus:   st.Status,
			BillLocked:   st.IsTerminal,
			CreatedAt:    r.CreatedAt,
		})
	}

	return VoucherDTO{
		ID:             v.ID,
		Category:       v.Category,
		DocNo:          v.DocNo,
		CodeMode:       v.CodeMode,
		Status:         v.Status,
		DocDate:        v.DocDate,
		Amount:         amt,
		FileID:         v.FileID,
		FileName:       v.FileName,
		MimeType:       v.MimeType,
		SizeBytes:      v.SizeBytes,
		HasThumb:       v.HasThumb,
		Remark:         v.Remark,
		UploadedBy:     v.UploadedBy,
		UploadedByName: v.UploadedByName,
		CreatedAt:      v.CreatedAt,
		UpdatedAt:      v.UpdatedAt,
		Refs:           refDTOs,
		Locked:         locked,
		LockedReason:   lockedReason,
		CanEdit:        canEdit,
		CanUploadFile:  canUploadFile,
		CanVoid:        canVoid,
		CanDelete:      canDelete,
	}
}
