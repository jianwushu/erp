package types

import (
	"time"

	"github.com/google/uuid"
)

// ==================== 入参 ====================

// ListAIDraftsQuery 分页查询 AI 草稿箱入参。
type ListAIDraftsQuery struct {
	Status   string `form:"status"`
	BillType string `form:"billType"`
	Keyword  string `form:"keyword"`
	Page     int    `form:"page"`
	PageSize int    `form:"pageSize"`
}

// AIDraftActionReq 确认或作废 AI 草稿入参。
type AIDraftActionReq struct {
	Remark string `json:"remark"`
}

// ==================== 出参 ====================

// AIDraftListItem AI 草稿箱列表项。
type AIDraftListItem struct {
	ID            uuid.UUID  `json:"id"`
	BillType      string     `json:"billType"`
	BillID        uuid.UUID  `json:"billId"`
	BillNo        string     `json:"billNo"`
	Title         string     `json:"title"`
	ToolName      string     `json:"toolName"`
	TokenName     string     `json:"tokenName"`
	PromptSummary string     `json:"promptSummary"`
	ConfirmURL    string     `json:"confirmUrl"`
	Status        string     `json:"status"`
	ConfirmedBy   *uuid.UUID `json:"confirmedBy,omitempty"`
	ConfirmedAt   *time.Time `json:"confirmedAt,omitempty"`
	VoidedBy      *uuid.UUID `json:"voidedBy,omitempty"`
	VoidedAt      *time.Time `json:"voidedAt,omitempty"`
	Remark        string     `json:"remark"`
	CreatedAt     time.Time  `json:"createdAt"`
}
