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
	// ActionAttachAdd 单据凭证附件上传动作日志编码。
	ActionAttachAdd = "attach_add"
	// ActionAttachEdit 单据凭证附件编辑动作日志编码。
	ActionAttachEdit = "attach_edit"
	// ActionAttachRemove 单据凭证附件删除动作日志编码。
	ActionAttachRemove = "attach_remove"
)

// AttachmentDTO 对外返回的单据凭证附件视图。
type AttachmentDTO struct {
	ID             uuid.UUID        `json:"id"`
	BillType       string           `json:"billType"`
	BillID         uuid.UUID        `json:"billId"`
	FileID         uuid.UUID        `json:"fileId"`
	Category       string           `json:"category"`
	DocNo          string           `json:"docNo"`
	DocDate        *time.Time       `json:"docDate,omitempty"`
	Amount         *decimal.Decimal `json:"amount,omitempty"`
	FileName       string           `json:"fileName"`
	MimeType       string           `json:"mimeType"`
	SizeBytes      int64            `json:"sizeBytes"`
	HasThumb       bool             `json:"hasThumb"`
	Remark         string           `json:"remark"`
	UploadedBy     *uuid.UUID       `json:"uploadedBy,omitempty"`
	UploadedByName string           `json:"uploadedByName"`
	CreatedAt      time.Time        `json:"createdAt"`
	CanDelete      bool             `json:"canDelete"`
}

// AttachmentListResp 单据凭证附件列表及按分类汇总。
type AttachmentListResp struct {
	List               []AttachmentDTO  `json:"list"`
	Total              int              `json:"total"`
	InvoiceAmountTotal *decimal.Decimal `json:"invoiceAmountTotal,omitempty"`
	ContractCount      int              `json:"contractCount"`
	InvoiceCount       int              `json:"invoiceCount"`
}

// UploadAttachmentInput 上传并登记单据凭证附件的入参。
type UploadAttachmentInput struct {
	BillType string
	BillID   uuid.UUID
	BillNo   string
	Category string
	DocNo    string
	DocDate  *time.Time
	Amount   *decimal.Decimal
	Remark   string
	OrigName string
	MimeType string
	Data     []byte
}

// UpdateAttachmentReq 更新凭证附件元数据的请求。
type UpdateAttachmentReq struct {
	Category string           `json:"category"`
	DocNo    string           `json:"docNo"`
	DocDate  *time.Time       `json:"docDate,omitempty"`
	Amount   *decimal.Decimal `json:"amount,omitempty"`
	Remark   string           `json:"remark"`
}

// LinkAttachmentFileReq 将已有文件复用关联到当前单据（如一份框架合同关联多张订单）。
type LinkAttachmentFileReq struct {
	BillType         string           `json:"billType"`
	BillID           uuid.UUID        `json:"billId"`
	BillNo           string           `json:"billNo"`
	SourceAttachID   *uuid.UUID       `json:"sourceAttachId,omitempty"`
	FileID           *uuid.UUID       `json:"fileId,omitempty"`
	Category         string           `json:"category"`
	DocNo            string           `json:"docNo"`
	DocDate          *time.Time       `json:"docDate,omitempty"`
	Amount           *decimal.Decimal `json:"amount,omitempty"`
	Remark           string           `json:"remark"`
}

// SetFileService 注入 platform/file 对外服务契约。
func (s *Service) SetFileService(svc fileapi.Service) {
	s.fileSvc = svc
}

// ListAttachments 查询指定单据的凭证附件列表，并按单据价格字段权限对凭证金额脱敏。
func (s *Service) ListAttachments(ctx context.Context, bt string, billID uuid.UUID, category string) (*AttachmentListResp, error) {
	bt = strings.TrimSpace(bt)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("无效的单据类型: " + bt)
	}
	if billID == uuid.Nil {
		return nil, httpx.BadRequest("单据 ID 不能为空")
	}

	db := pgdb.DB(ctx).Model(&model.BillAttachment{}).
		Where("bill_type = ? AND bill_id = ?", bt, billID)
	if cat := strings.TrimSpace(category); cat != "" {
		db = db.Where("category = ?", cat)
	}
	var rows []model.BillAttachment
	if err := db.Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}

	canSeeAmt := canViewAttachmentAmount(ctx, bt)
	isDraft := s.isBillDraft(ctx, bt, billID)

	resp := &AttachmentListResp{
		List: make([]AttachmentDTO, 0, len(rows)),
	}
	invoiceSum := decimal.Zero
	hasInvoiceAmt := false

	for i := range rows {
		r := &rows[i]
		dto := toAttachmentDTO(r, canSeeAmt, canDeleteAttachment(ctx, r, isDraft))
		resp.List = append(resp.List, dto)
		if r.Category == model.AttachmentCategoryContract {
			resp.ContractCount++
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

// CountAttachmentsByBills 批量统计多张单据的附件数量，供列表页展示角标。
func (s *Service) CountAttachmentsByBills(ctx context.Context, bt string, billIDs []uuid.UUID) (map[string]int64, error) {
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
	if err := pgdb.DB(ctx).Model(&model.BillAttachment{}).
		Select("bill_id, COUNT(*) AS cnt").
		Where("bill_type = ? AND bill_id IN ?", bt, billIDs).
		Group("bill_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.BillID.String()] = r.Cnt
	}
	return out, nil
}

// UploadAttachment 上传文件并登记为指定单据的凭证附件（允许已审核/已完成单据补传，写入动作日志）。
func (s *Service) UploadAttachment(ctx context.Context, in UploadAttachmentInput) (*AttachmentDTO, error) {
	if s.fileSvc == nil {
		return nil, httpx.Internal("附件存储服务未装配", nil)
	}
	bt := strings.TrimSpace(in.BillType)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("无效的单据类型: " + bt)
	}
	if in.BillID == uuid.Nil {
		return nil, httpx.BadRequest("单据 ID 不能为空")
	}
	cat := normalizeAttachmentCategory(in.Category)
	if !model.IsValidAttachmentCategory(cat) {
		return nil, httpx.BadRequest("不支持的凭证分类: " + cat)
	}

	meta, err := s.fileSvc.SaveBytes(ctx, in.Data, fileapi.SaveOpts{
		BizType:  bt,
		BizID:    &in.BillID,
		Tag:      cat,
		OrigName: in.OrigName,
		MimeType: in.MimeType,
		IsTemp:   false,
	})
	if err != nil {
		return nil, err
	}

	var amt *decimal.Decimal
	if in.Amount != nil {
		v := money.RoundAmount(*in.Amount)
		amt = &v
	}

	rec := model.BillAttachment{
		BillType:  bt,
		BillID:    in.BillID,
		FileID:    meta.ID,
		Category:  cat,
		DocNo:     strings.TrimSpace(in.DocNo),
		DocDate:   in.DocDate,
		Amount:    amt,
		FileName:  meta.OrigName,
		MimeType:  meta.MimeType,
		SizeBytes: meta.SizeBytes,
		HasThumb:  meta.HasThumb,
		Remark:    strings.TrimSpace(in.Remark),
	}
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		u := id.UserID
		rec.UploadedBy = &u
		rec.UploadedByName = id.Username
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(&rec).Error; err != nil {
			return err
		}
		comment := fmt.Sprintf("上传[%s] %s", attachmentCategoryLabel(cat), rec.FileName)
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		return s.LogAction(txCtx, api.DocLogInput{
			BillType: bt,
			BillID:   in.BillID,
			BillNo:   strings.TrimSpace(in.BillNo),
			Action:   ActionAttachAdd,
			Comment:  comment,
		})
	}); err != nil {
		_ = s.fileSvc.Delete(ctx, meta.ID)
		return nil, err
	}

	dto := toAttachmentDTO(&rec, canViewAttachmentAmount(ctx, bt), true)
	return &dto, nil
}

// LinkAttachmentFile 复用已有凭证文件关联到另一张单据（支持框架合同/合并发票一证多单）。
func (s *Service) LinkAttachmentFile(ctx context.Context, req LinkAttachmentFileReq) (*AttachmentDTO, error) {
	bt := strings.TrimSpace(req.BillType)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("无效的单据类型: " + bt)
	}
	if req.BillID == uuid.Nil {
		return nil, httpx.BadRequest("单据 ID 不能为空")
	}

	var src model.BillAttachment
	if req.SourceAttachID != nil && *req.SourceAttachID != uuid.Nil {
		if err := pgdb.DB(ctx).First(&src, "id = ?", *req.SourceAttachID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFound("源凭证记录不存在")
			}
			return nil, err
		}
	} else if req.FileID != nil && *req.FileID != uuid.Nil {
		if err := pgdb.DB(ctx).First(&src, "file_id = ?", *req.FileID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFound("未找到可复用的文件记录")
			}
			return nil, err
		}
	} else {
		return nil, httpx.BadRequest("请提供 sourceAttachId 或 fileId")
	}

	cat := normalizeAttachmentCategory(req.Category)
	if req.Category == "" {
		cat = src.Category
	}
	if !model.IsValidAttachmentCategory(cat) {
		return nil, httpx.BadRequest("不支持的凭证分类: " + cat)
	}

	docNo := strings.TrimSpace(req.DocNo)
	if docNo == "" {
		docNo = src.DocNo
	}
	docDate := req.DocDate
	if docDate == nil {
		docDate = src.DocDate
	}
	var amt *decimal.Decimal
	if req.Amount != nil {
		v := money.RoundAmount(*req.Amount)
		amt = &v
	}

	rec := model.BillAttachment{
		BillType:  bt,
		BillID:    req.BillID,
		FileID:    src.FileID,
		Category:  cat,
		DocNo:     docNo,
		DocDate:   docDate,
		Amount:    amt,
		FileName:  src.FileName,
		MimeType:  src.MimeType,
		SizeBytes: src.SizeBytes,
		HasThumb:  src.HasThumb,
		Remark:    strings.TrimSpace(req.Remark),
	}
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		u := id.UserID
		rec.UploadedBy = &u
		rec.UploadedByName = id.Username
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(&rec).Error; err != nil {
			return err
		}
		comment := fmt.Sprintf("关联[%s] %s", attachmentCategoryLabel(cat), rec.FileName)
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		return s.LogAction(txCtx, api.DocLogInput{
			BillType: bt,
			BillID:   req.BillID,
			BillNo:   strings.TrimSpace(req.BillNo),
			Action:   ActionAttachAdd,
			Comment:  comment,
		})
	}); err != nil {
		return nil, err
	}

	dto := toAttachmentDTO(&rec, canViewAttachmentAmount(ctx, bt), true)
	return &dto, nil
}

// UpdateAttachment 更新单据凭证附件的分类、合同号/发票号、日期、金额与备注。
func (s *Service) UpdateAttachment(ctx context.Context, id uuid.UUID, req UpdateAttachmentReq) (*AttachmentDTO, error) {
	var rec model.BillAttachment
	if err := pgdb.DB(ctx).First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("凭证附件不存在")
		}
		return nil, err
	}
	cat := normalizeAttachmentCategory(req.Category)
	if !model.IsValidAttachmentCategory(cat) {
		return nil, httpx.BadRequest("不支持的凭证分类: " + cat)
	}
	var amt *decimal.Decimal
	if req.Amount != nil {
		v := money.RoundAmount(*req.Amount)
		amt = &v
	}

	updates := map[string]any{
		"category": cat,
		"doc_no":   strings.TrimSpace(req.DocNo),
		"doc_date": req.DocDate,
		"amount":   amt,
		"remark":   strings.TrimSpace(req.Remark),
	}
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&rec).Updates(updates).Error; err != nil {
			return err
		}
		comment := fmt.Sprintf("编辑[%s] %s", attachmentCategoryLabel(cat), rec.FileName)
		if docNo := strings.TrimSpace(req.DocNo); docNo != "" {
			comment += fmt.Sprintf("（编号：%s）", docNo)
		}
		return s.LogAction(txCtx, api.DocLogInput{
			BillType: rec.BillType,
			BillID:   rec.BillID,
			Action:   ActionAttachEdit,
			Comment:  comment,
		})
	}); err != nil {
		return nil, err
	}
	rec.Category = cat
	rec.DocNo = strings.TrimSpace(req.DocNo)
	rec.DocDate = req.DocDate
	rec.Amount = amt
	rec.Remark = strings.TrimSpace(req.Remark)

	isDraft := s.isBillDraft(ctx, rec.BillType, rec.BillID)
	dto := toAttachmentDTO(&rec, canViewAttachmentAmount(ctx, rec.BillType), canDeleteAttachment(ctx, &rec, isDraft))
	return &dto, nil
}

// DeleteAttachment 删除单据凭证附件（分级控制：草稿态允许操作，已审核后仅上传人本人或具 bill:attachment:delete/管理员可删）。
func (s *Service) DeleteAttachment(ctx context.Context, id uuid.UUID, billNo string) error {
	var rec model.BillAttachment
	if err := pgdb.DB(ctx).First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("凭证附件不存在")
		}
		return err
	}
	isDraft := s.isBillDraft(ctx, rec.BillType, rec.BillID)
	if !canDeleteAttachment(ctx, &rec, isDraft) {
		return httpx.Forbidden("单据已生效，仅上传人本人或具备凭证删除权限的管理员可删除")
	}

	var remainRefs int64
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Delete(&rec).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.BillAttachment{}).
			Where("file_id = ?", rec.FileID).
			Count(&remainRefs).Error; err != nil {
			return err
		}
		comment := fmt.Sprintf("删除[%s] %s", attachmentCategoryLabel(rec.Category), rec.FileName)
		if rec.DocNo != "" {
			comment += fmt.Sprintf("（编号：%s）", rec.DocNo)
		}
		return s.LogAction(txCtx, api.DocLogInput{
			BillType: rec.BillType,
			BillID:   rec.BillID,
			BillNo:   strings.TrimSpace(billNo),
			Action:   ActionAttachRemove,
			Comment:  comment,
		})
	}); err != nil {
		return err
	}

	// 若底层文件不再被其他单据引用，则尽力清理存储对象。
	if remainRefs == 0 && s.fileSvc != nil {
		_ = s.fileSvc.Delete(ctx, rec.FileID)
	}
	return nil
}

// isBillDraft 查询单据当前是否处于草稿或驳回态（未生效态）；未注册生命周期的单据默认按非草稿处理。
func (s *Service) isBillDraft(ctx context.Context, bt string, billID uuid.UUID) bool {
	s.mu.RLock()
	spec, ok := s.specs[bt]
	s.mu.RUnlock()
	if !ok || spec.LoadState == nil {
		return false
	}
	st, err := spec.LoadState(ctx, billID, false)
	if err != nil {
		return false
	}
	return st.DocStatus == docstate.Draft || st.DocStatus == docstate.Rejected
}

func canDeleteAttachment(ctx context.Context, rec *model.BillAttachment, isDraft bool) bool {
	sc, ok := authz.FromCtx(ctx)
	if ok && sc != nil {
		if sc.IsAdmin || sc.HasPerm("bill:attachment:delete") {
			return true
		}
		// 非强制删除权：仅允许草稿/驳回态且为上传人本人，并具备凭证上传权限时删除
		if isDraft && sc.HasPerm("bill:attachment:upload") {
			if me, okMe := auth.FromCtx(ctx); okMe && rec.UploadedBy != nil && *rec.UploadedBy == me.UserID {
				return true
			}
		}
		return false
	}
	return false
}

func canViewAttachmentAmount(ctx context.Context, bt string) bool {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return true
	}
	if sc.IsAdmin {
		return true
	}
	switch {
	case strings.HasPrefix(bt, "pur_"):
		return sc.HasPerm(mask.PermPurPrice)
	case strings.HasPrefix(bt, "sal_"):
		return sc.HasPerm(mask.PermSalPrice)
	default:
		return true
	}
}

func normalizeAttachmentCategory(cat string) string {
	c := strings.ToLower(strings.TrimSpace(cat))
	if c == "" {
		return model.AttachmentCategoryOther
	}
	return c
}

func attachmentCategoryLabel(cat string) string {
	switch cat {
	case model.AttachmentCategoryContract:
		return "合同协议"
	case model.AttachmentCategoryInvoice:
		return "发票凭证"
	case model.AttachmentCategoryDeliveryNote:
		return "送货/物流回单"
	case model.AttachmentCategoryPaymentVoucher:
		return "收付款回单"
	case model.AttachmentCategoryQualityCert:
		return "质检报告"
	default:
		return "其他附件"
	}
}

func toAttachmentDTO(r *model.BillAttachment, canSeeAmt, canDel bool) AttachmentDTO {
	var amt *decimal.Decimal
	if canSeeAmt && r.Amount != nil {
		v := *r.Amount
		amt = &v
	}
	return AttachmentDTO{
		ID:             r.ID,
		BillType:       r.BillType,
		BillID:         r.BillID,
		FileID:         r.FileID,
		Category:       r.Category,
		DocNo:          r.DocNo,
		DocDate:        r.DocDate,
		Amount:         amt,
		FileName:       r.FileName,
		MimeType:       r.MimeType,
		SizeBytes:      r.SizeBytes,
		HasThumb:       r.HasThumb,
		Remark:         r.Remark,
		UploadedBy:     r.UploadedBy,
		UploadedByName: r.UploadedByName,
		CreatedAt:      r.CreatedAt,
		CanDelete:      canDel,
	}
}
