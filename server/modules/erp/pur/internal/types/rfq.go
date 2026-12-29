package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type RFQQuery struct {
	BillNo    string
	Title     string
	DocStatus string
	RFQStatus string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	BuyerID  *uuid.UUID
	Page     int
	PageSize int
}

type RFQItemReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	RequiredDate *time.Time      `json:"requiredDate"`
	TargetPrice  decimal.Decimal `json:"targetPrice"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type RFQSupplierReq struct {
	SupplierID   uuid.UUID `json:"supplierId"`
	ContactName  string    `json:"contactName"`
	ContactPhone string    `json:"contactPhone"`
	Remark       string    `json:"remark"`
}

type SaveRFQReq struct {
	Title        string           `json:"title"`
	BillDate     *time.Time       `json:"billDate"`
	DeadlineAt   *time.Time       `json:"deadlineAt"`
	BuyerID      *uuid.UUID       `json:"buyerId"`
	DeptID       *uuid.UUID       `json:"deptId"`
	CurrencyCode string           `json:"currencyCode"`
	TaxIncluded  *bool            `json:"taxIncluded"`
	SourcePRID   *uuid.UUID       `json:"sourcePrId"`
	Remark       string           `json:"remark"`
	Items        []RFQItemReq     `json:"items"`
	Suppliers    []RFQSupplierReq `json:"suppliers"`
}

type AwardLineReq struct {
	RFQItemID   uuid.UUID       `json:"rfqItemId"`
	QuoteItemID uuid.UUID       `json:"quoteItemId"`
	WinQty      decimal.Decimal `json:"winQty"`
}

type AwardRFQReq struct {
	AwardReason string         `json:"awardReason"`
	Lines       []AwardLineReq `json:"lines"`
}

type PushRFQToPriceListReq struct {
	Mode          string     `json:"mode"` // new | change (default: new)
	EffectiveFrom *time.Time `json:"effectiveFrom"`
	EffectiveTo   *time.Time `json:"effectiveTo"`
	Remark        string     `json:"remark"`
}

// ==================== 出参 ====================

type RFQView struct {
	ID                uuid.UUID  `json:"id"`
	BillNo            string     `json:"billNo"`
	Title             string     `json:"title"`
	BillDate          string     `json:"billDate"`
	DeadlineAt        *time.Time `json:"deadlineAt,omitempty"`
	BuyerID           *uuid.UUID `json:"buyerId,omitempty"`
	BuyerName         string     `json:"buyerName,omitempty"`
	DeptID            *uuid.UUID `json:"deptId,omitempty"`
	CurrencyCode      string     `json:"currencyCode"`
	TaxIncluded       bool       `json:"taxIncluded"`
	SourcePRID        *uuid.UUID `json:"sourcePrId,omitempty"`
	SourcePRNo        string     `json:"sourcePrNo,omitempty"`
	DocStatus         string     `json:"docStatus"`
	RFQStatus         string     `json:"rfqStatus"`
	AwardStatus       string     `json:"awardStatus"`
	AwardWfInstanceID *uuid.UUID `json:"awardWfInstanceId,omitempty"`
	Status            string     `json:"status"`
	StatusLabel       string     `json:"statusLabel"`
	StatusTag         string     `json:"statusTag"`
	AwardedAt         *time.Time `json:"awardedAt,omitempty"`
	AwardReason       string     `json:"awardReason"`
	Closed            bool       `json:"closed"`
	ClosedAt          *time.Time `json:"closedAt,omitempty"`
	CloseReason       string     `json:"closeReason"`
	ItemCount         int        `json:"itemCount"`
	SupplierCount     int        `json:"supplierCount"`
	QuotedCount       int        `json:"quotedCount"`
	PushedOrderNos    []string   `json:"pushedOrderNos,omitempty"`
	Remark            string     `json:"remark"`
	ApprovedAt        *time.Time `json:"approvedAt,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
}

type RFQItemView struct {
	ID                  uuid.UUID        `json:"id"`
	RFQID               uuid.UUID        `json:"rfqId"`
	LineNo              int              `json:"lineNo"`
	ItemID              uuid.UUID        `json:"itemId"`
	ItemCode            string           `json:"itemCode,omitempty"`
	ItemName            string           `json:"itemName,omitempty"`
	Spec                string           `json:"spec,omitempty"`
	UnitID              uuid.UUID        `json:"unitId"`
	UnitName            string           `json:"unitName,omitempty"`
	Qty                 decimal.Decimal  `json:"qty"`
	RequiredDate        *time.Time       `json:"requiredDate,omitempty"`
	TargetPrice         *decimal.Decimal `json:"targetPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	SrcType             string           `json:"srcType,omitempty"`
	SrcID               *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID           *uuid.UUID       `json:"srcLineId,omitempty"`
	AwardedQuoteItemID  *uuid.UUID       `json:"awardedQuoteItemId,omitempty"`
	AwardedSupplierID   *uuid.UUID       `json:"awardedSupplierId,omitempty"`
	AwardedSupplierName string           `json:"awardedSupplierName,omitempty"`
	AwardedPrice        *decimal.Decimal `json:"awardedPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark              string           `json:"remark"`
}

type RFQSupplierView struct {
	ID                 uuid.UUID        `json:"id"`
	RFQID              uuid.UUID        `json:"rfqId"`
	SupplierID         uuid.UUID        `json:"supplierId"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	InviteStatus       string           `json:"inviteStatus"`
	QuoteID            *uuid.UUID       `json:"quoteId,omitempty"`
	QuoteBillNo        string           `json:"quoteBillNo,omitempty"`
	QuoteStatus        string           `json:"quoteStatus,omitempty"`
	QuoteAmountWithTax *decimal.Decimal `json:"quoteAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	QuotedAt           *time.Time       `json:"quotedAt,omitempty"`
	ContactName        string           `json:"contactName"`
	ContactPhone       string           `json:"contactPhone" mask:"erp:field:partner_contact" sens:"S2"`
	Remark             string           `json:"remark"`
}

type RFQDetailResp struct {
	RFQView
	auditmeta.Names
	UpdatedAt time.Time         `json:"updatedAt"`
	Items     []RFQItemView     `json:"items"`
	Suppliers []RFQSupplierView `json:"suppliers"`
}

// CompareMatrixQuoteCell 比价矩阵中单个供应商对某询价行的报价单元格。
type CompareMatrixQuoteCell struct {
	QuoteID           uuid.UUID        `json:"quoteId"`
	QuoteBillNo       string           `json:"quoteBillNo"`
	QuoteItemID       uuid.UUID        `json:"quoteItemId"`
	SupplierID        uuid.UUID        `json:"supplierId"`
	SupplierCode      string           `json:"supplierCode"`
	SupplierName      string           `json:"supplierName"`
	CurrencyCode      string           `json:"currencyCode"`
	MinQty            decimal.Decimal  `json:"minQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays      int              `json:"leadTimeDays"`
	MeetsMOQ          bool             `json:"meetsMoq"`
	IsMatchedTier     bool             `json:"isMatchedTier"`
	IsLowest          bool             `json:"isLowest"`
	IsWinner          bool             `json:"isWinner"`
	WinQty            decimal.Decimal  `json:"winQty"`
	DiffFromLowest    *decimal.Decimal `json:"diffFromLowest,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiffFromLowestPct string           `json:"diffFromLowestPct,omitempty"`
	DiffFromRefPct    string           `json:"diffFromRefPct,omitempty"`
	Remark            string           `json:"remark"`
}

type CompareMatrixRow struct {
	RFQItemID          uuid.UUID                `json:"rfqItemId"`
	LineNo             int                      `json:"lineNo"`
	ItemID             uuid.UUID                `json:"itemId"`
	ItemCode           string                   `json:"itemCode"`
	ItemName           string                   `json:"itemName"`
	Spec               string                   `json:"spec"`
	UnitName           string                   `json:"unitName"`
	Qty                decimal.Decimal          `json:"qty"`
	TargetPrice        *decimal.Decimal         `json:"targetPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	CurrentListPrice   *decimal.Decimal         `json:"currentListPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LowestPriceWithTax *decimal.Decimal         `json:"lowestPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AwardedQuoteItemID *uuid.UUID               `json:"awardedQuoteItemId,omitempty"`
	AwardedSupplierID  *uuid.UUID               `json:"awardedSupplierId,omitempty"`
	Quotes             []CompareMatrixQuoteCell `json:"quotes"`
}

type RFQCompareMatrixResp struct {
	RFQID             uuid.UUID          `json:"rfqId"`
	BillNo            string             `json:"billNo"`
	Title             string             `json:"title"`
	RFQStatus         string             `json:"rfqStatus"`
	AwardStatus       string             `json:"awardStatus"`
	AwardWfInstanceID *uuid.UUID         `json:"awardWfInstanceId,omitempty"`
	TaxIncluded       bool               `json:"taxIncluded"`
	Closed            bool               `json:"closed"`
	AwardedAt         *time.Time         `json:"awardedAt,omitempty"`
	AwardReason       string             `json:"awardReason"`
	SupplierCount     int                `json:"supplierCount"`
	QuotedCount       int                `json:"quotedCount"`
	PushedOrderNos    []string           `json:"pushedOrderNos,omitempty"`
	Rows              []CompareMatrixRow `json:"rows"`
}

type PushRFQResult struct {
	CreatedIDs     []uuid.UUID `json:"createdIds"`
	CreatedBillNos []string    `json:"createdBillNos"`
	TargetType     string      `json:"targetType"`
}
