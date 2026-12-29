package types

import "github.com/shopspring/decimal"

// ============================================================================
// 入参（Query / Req）
// ============================================================================

type SaveUnitReq struct {
	UnitCode  string `json:"unitCode" binding:"required"`
	UnitName  string `json:"unitName" binding:"required"`
	Precision int16  `json:"precision"`
	Status    string `json:"status"`
	Remark    string `json:"remark"`
}

type SaveTaxRateReq struct {
	TaxCode   string          `json:"taxCode" binding:"required"`
	TaxName   string          `json:"taxName" binding:"required"`
	Rate      decimal.Decimal `json:"rate"`
	IsDefault bool            `json:"isDefault"`
	Status    string          `json:"status"`
	Remark    string          `json:"remark"`
}

type SaveCurrencyReq struct {
	CurrencyCode string          `json:"currencyCode" binding:"required"`
	CurrencyName string          `json:"currencyName" binding:"required"`
	Symbol       string          `json:"symbol"`
	ExchangeRate decimal.Decimal `json:"exchangeRate"`
	IsBase       bool            `json:"isBase"`
	Status       string          `json:"status"`
	Remark       string          `json:"remark"`
}

// PaymentStageReq 结算条件分期入参项。
type PaymentStageReq struct {
	Name   string          `json:"name"`
	Ratio  decimal.Decimal `json:"ratio"`
	Days   int             `json:"days"`
	Remark string          `json:"remark,omitempty"`
}

type SavePaymentTermReq struct {
	TermCode   string            `json:"termCode" binding:"required"`
	TermName   string            `json:"termName" binding:"required"`
	CreditDays int               `json:"creditDays"`
	Stages     []PaymentStageReq `json:"stages"`
	Status     string            `json:"status"`
	Remark     string            `json:"remark"`
}
