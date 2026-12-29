package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 出参 ====================

// LineChangeSummary 上游单据行的最新变更摘要（列表与详情行展示用）。
type LineChangeSummary struct {
	Status   string
	BillNo   string
	Seq      int
	Count    int
	ChangeAt *time.Time
}

// LineChangeItemView 单条变更明细（下钻抽屉用）。
type LineChangeItemView struct {
	ChangeID        uuid.UUID        `json:"changeId"`
	ChangeBillNo    string           `json:"changeBillNo"`
	ChangeSeq       int              `json:"changeSeq"`
	ChangeType      string           `json:"changeType"`
	ChangeReason    string           `json:"changeReason"`
	ApprovedAt      *time.Time       `json:"approvedAt,omitempty"`
	OldQty          decimal.Decimal  `json:"oldQty"`
	NewQty          decimal.Decimal  `json:"newQty"`
	ExecutedQty     decimal.Decimal  `json:"executedQty"`
	OldPrice        *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPrice        *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OldPriceWithTax *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NewPriceWithTax *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	OldTaxRate      decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate      decimal.Decimal  `json:"newTaxRate"`
	OldExpectedDate string           `json:"oldExpectedDate,omitempty"`
	NewExpectedDate string           `json:"newExpectedDate,omitempty"`
	OldClosed       bool             `json:"oldClosed"`
	NewClosed       bool             `json:"newClosed"`
	MinQty          *decimal.Decimal `json:"minQty,omitempty"`
	OldLeadTimeDays *int             `json:"oldLeadTimeDays,omitempty"`
	NewLeadTimeDays *int             `json:"newLeadTimeDays,omitempty"`
	Remark          string           `json:"remark"`
}
