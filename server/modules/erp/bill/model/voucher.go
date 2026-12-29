package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// 票据与合同台账状态常量。
const (
	VoucherStatusPendingFile = "pending_file" // 待补传文件
	VoucherStatusArchived    = "archived"     // 已归档
	VoucherStatusVoided      = "voided"       // 已作废
)

// 编号生成方式常量。
const (
	VoucherCodeModeAuto   = "auto"   // 系统自动生成
	VoucherCodeModeManual = "manual" // 手动输入
	VoucherCodeModeNone   = "none"   // 无编号
)

// IsValidVoucherStatus 校验票据归档状态是否合法。
func IsValidVoucherStatus(st string) bool {
	switch st {
	case VoucherStatusPendingFile, VoucherStatusArchived, VoucherStatusVoided:
		return true
	default:
		return false
	}
}

// BillVoucher 票据与合同台账主表（bill_voucher）。
// 支持先生成/登记合同编号（file_id 为空，状态 pending_file），后续补传扫描件（自动转为 archived），
// 并经 bill_voucher_ref 关联 0~N 张业务单据。
type BillVoucher struct {
	pgdb.BaseModel
	Category       string           `gorm:"column:category;size:32;not null;default:'other'" json:"category"`
	DocNo          string           `gorm:"column:doc_no;size:80;not null;default:''" json:"docNo"`
	CodeMode       string           `gorm:"column:code_mode;size:16;not null;default:'manual'" json:"codeMode"`
	Status         string           `gorm:"column:status;size:16;not null;default:'pending_file'" json:"status"`
	DocDate        *time.Time       `gorm:"column:doc_date;type:date" json:"docDate,omitempty"`
	Amount         *decimal.Decimal `gorm:"column:amount;type:numeric(20,2)" json:"amount,omitempty"`
	FileID         *uuid.UUID       `gorm:"column:file_id;type:uuid" json:"fileId,omitempty"`
	FileName       string           `gorm:"column:file_name;size:255;not null;default:''" json:"fileName"`
	MimeType       string           `gorm:"column:mime_type;size:128;not null;default:''" json:"mimeType"`
	SizeBytes      int64            `gorm:"column:size_bytes;not null;default:0" json:"sizeBytes"`
	HasThumb       bool             `gorm:"column:has_thumb;not null;default:false" json:"hasThumb"`
	Remark         string           `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
	DeptID         *uuid.UUID       `gorm:"column:dept_id;type:uuid" json:"deptId,omitempty"`
	UploadedBy     *uuid.UUID       `gorm:"column:uploaded_by;type:uuid" json:"uploadedBy,omitempty"`
	UploadedByName string           `gorm:"column:uploaded_by_name;size:64;not null;default:''" json:"uploadedByName"`
}

func (BillVoucher) TableName() string { return "bill_voucher" }

// BillVoucherRef 票据与业务单据多对多关联表（bill_voucher_ref）。
type BillVoucherRef struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	VoucherID uuid.UUID  `gorm:"column:voucher_id;type:uuid;not null" json:"voucherId"`
	BillType  string     `gorm:"column:bill_type;size:40;not null" json:"billType"`
	BillID    uuid.UUID  `gorm:"column:bill_id;type:uuid;not null" json:"billId"`
	BillNo    string     `gorm:"column:bill_no;size:40;not null;default:''" json:"billNo"`
	CreatedBy *uuid.UUID `gorm:"column:created_by;type:uuid" json:"createdBy,omitempty"`
	CreatedAt time.Time  `gorm:"column:created_at;not null" json:"createdAt"`
}

func (BillVoucherRef) TableName() string { return "bill_voucher_ref" }

func (r *BillVoucherRef) BeforeCreate(_ *gorm.DB) error {
	if r.ID == uuid.Nil {
		r.ID = pgdb.NewID()
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	return nil
}
