package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

// ListVouchersQuery 全局票据与合同台账查询参数。
type ListVouchersQuery struct {
	Category string `form:"category"`
	Status   string `form:"status"`
	BillType string `form:"billType"`
	Keyword  string `form:"keyword"`
	DateFrom string `form:"dateFrom"`
	DateTo   string `form:"dateTo"`
	Page     int    `form:"page"`
	PageSize int    `form:"pageSize"`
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

// VoidVoucherReq 作废票据/合同请求。
type VoidVoucherReq struct {
	Remark string `json:"remark"`
}

// BatchDeleteVouchersReq 批量删除票据/合同请求。
type BatchDeleteVouchersReq struct {
	IDs []string `json:"ids"`
}

// ==================== 出参 ====================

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

// ListVouchersResp 全局票据与合同台账分页响应。
type ListVouchersResp struct {
	List                 []VoucherDTO `json:"list"`
	Total                int64        `json:"total"`
	PendingTotalCount    int64        `json:"pendingTotalCount"`
	PendingContractCount int64        `json:"pendingContractCount"`
	CanOverride          bool         `json:"canOverride"`
}
