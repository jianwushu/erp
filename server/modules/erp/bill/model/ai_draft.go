package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

const (
	AIDraftPending   = "pending"
	AIDraftConfirmed = "confirmed"
	AIDraftVoided    = "voided"
)

// BillAIDraft AI/MCP 生成的草稿单据统一收件箱与人工确认留痕表（bill_ai_draft）。
type BillAIDraft struct {
	pgdb.BaseModel
	BillType      string     `gorm:"column:bill_type;size:40;not null" json:"billType"`
	BillID        uuid.UUID  `gorm:"column:bill_id;type:uuid;not null" json:"billId"`
	BillNo        string     `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	Title         string     `gorm:"column:title;size:200;not null;default:''" json:"title"`
	ToolName      string     `gorm:"column:tool_name;size:80;not null;default:''" json:"toolName"`
	TokenName     string     `gorm:"column:token_name;size:64;not null;default:''" json:"tokenName"`
	PromptSummary string     `gorm:"column:prompt_summary;size:500;not null;default:''" json:"promptSummary"`
	ConfirmURL    string     `gorm:"column:confirm_url;size:200;not null;default:''" json:"confirmUrl"`
	Status        string     `gorm:"column:status;size:16;not null;default:'pending'" json:"status"` // pending | confirmed | voided
	ConfirmedBy   *uuid.UUID `gorm:"column:confirmed_by;type:uuid" json:"confirmedBy,omitempty"`
	ConfirmedAt   *time.Time `gorm:"column:confirmed_at" json:"confirmedAt,omitempty"`
	VoidedBy      *uuid.UUID `gorm:"column:voided_by;type:uuid" json:"voidedBy,omitempty"`
	VoidedAt      *time.Time `gorm:"column:voided_at" json:"voidedAt,omitempty"`
	Remark        string     `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
}

func (BillAIDraft) TableName() string { return "bill_ai_draft" }
