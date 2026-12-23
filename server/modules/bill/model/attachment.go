package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 单据凭证附件分类常量。
const (
	AttachmentCategoryContract       = "contract"        // 合同协议
	AttachmentCategoryInvoice        = "invoice"         // 发票凭证
	AttachmentCategoryDeliveryNote   = "delivery_note"   // 送货单/装箱单/物流回单
	AttachmentCategoryPaymentVoucher = "payment_voucher" // 收付款回单
	AttachmentCategoryQualityCert    = "quality_cert"    // 质检报告/合格证
	AttachmentCategoryECOrder        = "ec_order"        // 电商订单
	AttachmentCategoryReceiptTicket  = "receipt_ticket"  // 实体小票
	AttachmentCategoryOther          = "other"           // 其他附件
)

// IsValidAttachmentCategory 校验凭证附件分类是否合法。
func IsValidAttachmentCategory(cat string) bool {
	switch cat {
	case AttachmentCategoryContract,
		AttachmentCategoryInvoice,
		AttachmentCategoryDeliveryNote,
		AttachmentCategoryPaymentVoucher,
		AttachmentCategoryQualityCert,
		AttachmentCategoryECOrder,
		AttachmentCategoryReceiptTicket,
		AttachmentCategoryOther:
		return true
	default:
		return false
	}
}

// BillAttachment 单据凭证附件台账（bill_attachment），关联 platform/file 的 file_object.id，
// 支持合同/发票/回单的结构化元数据登记与多单据共享同一文件。
type BillAttachment struct {
	pgdb.BaseModel
	BillType       string           `gorm:"column:bill_type;size:40;not null" json:"billType"`
	BillID         uuid.UUID        `gorm:"column:bill_id;type:uuid;not null" json:"billId"`
	FileID         uuid.UUID        `gorm:"column:file_id;type:uuid;not null" json:"fileId"`
	Category       string           `gorm:"column:category;size:32;not null;default:'other'" json:"category"`
	DocNo          string           `gorm:"column:doc_no;size:80;not null;default:''" json:"docNo"`
	DocDate        *time.Time       `gorm:"column:doc_date;type:date" json:"docDate,omitempty"`
	Amount         *decimal.Decimal `gorm:"column:amount;type:numeric(20,2)" json:"amount,omitempty"`
	FileName       string           `gorm:"column:file_name;size:255;not null;default:''" json:"fileName"`
	MimeType       string           `gorm:"column:mime_type;size:128;not null;default:'application/octet-stream'" json:"mimeType"`
	SizeBytes      int64            `gorm:"column:size_bytes;not null;default:0" json:"sizeBytes"`
	HasThumb       bool             `gorm:"column:has_thumb;not null;default:false" json:"hasThumb"`
	Remark         string           `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
	UploadedBy     *uuid.UUID       `gorm:"column:uploaded_by;type:uuid" json:"uploadedBy,omitempty"`
	UploadedByName string           `gorm:"column:uploaded_by_name;size:64;not null;default:''" json:"uploadedByName"`
}

func (BillAttachment) TableName() string { return "bill_attachment" }
