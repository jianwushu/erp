package types

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 出参 ====================

// PeriodSummaryRow 收发存汇总表行视图（金额列经 erp:field:inv_cost 脱敏）。
type PeriodSummaryRow struct {
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WhName             string           `json:"whName,omitempty"`
	ItemID             uuid.UUID        `json:"itemId"`
	ItemCode           string           `json:"itemCode,omitempty"`
	ItemName           string           `json:"itemName,omitempty"`
	Spec               string           `json:"spec,omitempty"`
	UnitName           string           `json:"unitName,omitempty"`
	BeginQty           decimal.Decimal  `json:"beginQty"`
	BeginAmount        *decimal.Decimal `json:"beginAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	BeginAmountWithTax *decimal.Decimal `json:"beginAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	InQty              decimal.Decimal  `json:"inQty"`
	InAmount           *decimal.Decimal `json:"inAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	InAmountWithTax    *decimal.Decimal `json:"inAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	OutQty             decimal.Decimal  `json:"outQty"`
	OutAmount          *decimal.Decimal `json:"outAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	OutAmountWithTax   *decimal.Decimal `json:"outAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EndQty             decimal.Decimal  `json:"endQty"`
	EndAmount          *decimal.Decimal `json:"endAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EndTaxAmount       *decimal.Decimal `json:"endTaxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EndAmountWithTax   *decimal.Decimal `json:"endAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AvgCost            *decimal.Decimal `json:"avgCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AvgCostWithTax     *decimal.Decimal `json:"avgCostWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
}
