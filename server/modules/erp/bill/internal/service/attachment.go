package service

import (
	"context"
	"strings"

	"base-admin/modules/erp/bill/model"
	fileapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
)

const (
	// ActionAttachAdd 单据凭证附件上传动作日志编码。
	ActionAttachAdd = "attach_add"
	// ActionAttachEdit 单据凭证附件编辑动作日志编码。
	ActionAttachEdit = "attach_edit"
	// ActionAttachRemove 单据凭证附件删除动作日志编码。
	ActionAttachRemove = "attach_remove"
)

// SetFileService 注入 platform/file 对外服务契约。
func (s *Service) SetFileService(svc fileapi.Service) {
	s.fileSvc = svc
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
