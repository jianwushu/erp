package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ZeroUUID 哨兵 UUID（未启用库位/批次、或租户级成本核算范围时使用）。
var ZeroUUID = uuid.Nil

// 库存流水方向常量（字典 inv_direction）。
const (
	DirectionIn  = "in"
	DirectionOut = "out"
)

// 库存状态常量（字典 inv_stock_status）。
const (
	StockStatusNormal  = "normal"
	StockStatusInspect = "inspect"
	StockStatusFrozen  = "frozen"
)

// 预留类型常量（字典 inv_reserve_type）。
const (
	ReserveTypeHard = "hard"
	ReserveTypeSoft = "soft"
)

// 预留状态常量（字典 inv_reserve_status）。
const (
	ReserveStatusActive   = "active"
	ReserveStatusPartial  = "partial"
	ReserveStatusConsumed = "consumed"
	ReserveStatusReleased = "released"
)

// 成本方法与成本核算范围常量。
const (
	CostMethodMWA      = "mwa"
	CostScopeTenant    = "tenant"
	CostScopeWarehouse = "warehouse"
)

// 批次与序列号状态常量。
const (
	BatchStatusNormal  = "normal"
	BatchStatusFrozen  = "frozen"
	BatchStatusExpired = "expired"

	SerialStatusInStock   = "in_stock"
	SerialStatusOutStock  = "out_stock"
	SerialStatusInTransit = "in_transit"
	SerialStatusScrapped  = "scrapped"
)

// 常见业务哨兵错误。
var (
	ErrInsufficientStock = errors.New("inv: 可用库存不足")
	ErrNegativeStock     = errors.New("inv: 禁止负库存")
	ErrStockFrozen       = errors.New("inv: 库存正在盘点冻结中")
)

// DimKey 库存维度键（warehouse_id, location_id, item_id, batch_id, stock_status）。
type DimKey struct {
	WarehouseID uuid.UUID `json:"warehouseId"`
	LocationID  uuid.UUID `json:"locationId"`
	ItemID      uuid.UUID `json:"itemId"`
	BatchID     uuid.UUID `json:"batchId"`
	StockStatus string    `json:"stockStatus"`
}

// Normalize 规范化维度键（默认 stock_status 为 normal）。
func (k DimKey) Normalize() DimKey {
	if strings.TrimSpace(k.StockStatus) == "" {
		k.StockStatus = StockStatusNormal
	}
	return k
}

// Compare 按字典序比较两个库存维度键，用于全局统一加锁顺序防死锁。
func (k DimKey) Compare(other DimKey) int {
	a := k.Normalize()
	b := other.Normalize()
	if c := strings.Compare(a.WarehouseID.String(), b.WarehouseID.String()); c != 0 {
		return c
	}
	if c := strings.Compare(a.LocationID.String(), b.LocationID.String()); c != 0 {
		return c
	}
	if c := strings.Compare(a.ItemID.String(), b.ItemID.String()); c != 0 {
		return c
	}
	if c := strings.Compare(a.BatchID.String(), b.BatchID.String()); c != 0 {
		return c
	}
	return strings.Compare(a.StockStatus, b.StockStatus)
}

// PostLine 单条出入库过账明细。
type PostLine struct {
	BillLineID      uuid.UUID       `json:"billLineId"`
	Direction       string          `json:"direction"` // in | out
	WarehouseID     uuid.UUID       `json:"warehouseId"`
	LocationID      uuid.UUID       `json:"locationId"` // 未启用库位传 ZeroUUID
	ItemID          uuid.UUID       `json:"itemId"`
	BatchID         uuid.UUID       `json:"batchId"`    // 未启用批次传 ZeroUUID；若填 BatchNo 则自动匹配或建档
	BatchNo         string          `json:"batchNo,omitempty"`
	ProdDate        *time.Time      `json:"prodDate,omitempty"`
	ExpiryDate      *time.Time      `json:"expiryDate,omitempty"`
	SupplierID      *uuid.UUID      `json:"supplierId,omitempty"`
	StockStatus     string          `json:"stockStatus,omitempty"` // 默认 normal
	Qty             decimal.Decimal `json:"qty"`                       // 正数基本单位数量
	UnitCost        decimal.Decimal `json:"unitCost"`                  // 入库未税单价（若 Amount 为 0 则按 UnitCost*Qty 计算）
	Amount          decimal.Decimal `json:"amount"`                    // 入库未税金额（本位币未税金额，优先于 UnitCost）
	TaxRate         decimal.Decimal `json:"taxRate,omitempty"`         // 税率(%)，可选
	UnitCostWithTax decimal.Decimal `json:"unitCostWithTax,omitempty"` // 入库含税单价，可选
	TaxAmount       decimal.Decimal `json:"taxAmount,omitempty"`       // 入库税额（本位币），可选
	AmountWithTax   decimal.Decimal `json:"amountWithTax,omitempty"`   // 入库含税金额（本位币），可选
	SerialNos       []string        `json:"serialNos,omitempty"`       // 序列号管理物料必填（小批量直传兼容）
	SerialPoolID    uuid.UUID       `json:"serialPoolId,omitempty"`    // 序列号池 ID（大批量托管，优先于 SerialNos）
	ReserveBillType string          `json:"reserveBillType,omitempty"`
	ReserveBillID   uuid.UUID       `json:"reserveBillId,omitempty"`
	ReserveLineID   uuid.UUID       `json:"reserveLineId,omitempty"`
	PlanTrackNo     string          `json:"planTrackNo,omitempty"`
	Remark          string          `json:"remark,omitempty"`
}

// PostCmd 统一过账入参。
type PostCmd struct {
	BillType string     `json:"billType"`
	BillID   uuid.UUID  `json:"billId"`
	BillNo   string     `json:"billNo"`
	BillDate time.Time  `json:"billDate"`
	PostSeq  int        `json:"postSeq"` // 默认 1，支持审核→反审核→再审核递增
	Lines    []PostLine `json:"lines"`
}

// LedgerResult 过账/冲销生成的流水结果。
type LedgerResult struct {
	LedgerID    uuid.UUID       `json:"ledgerId"`
	LedgerNo    string          `json:"ledgerNo"`
	BillLineID  uuid.UUID       `json:"billLineId"`
	Direction   string          `json:"direction"`
	WarehouseID uuid.UUID       `json:"warehouseId"`
	LocationID  uuid.UUID       `json:"locationId"`
	ItemID      uuid.UUID       `json:"itemId"`
	BatchID     uuid.UUID       `json:"batchId"`
	StockStatus string          `json:"stockStatus"`
	Qty         decimal.Decimal `json:"qty"`
	BeforeQty   decimal.Decimal `json:"beforeQty"`
	AfterQty    decimal.Decimal `json:"afterQty"`
	UnitCost        decimal.Decimal `json:"unitCost"`
	Amount          decimal.Decimal `json:"amount"`
	TaxRate         decimal.Decimal `json:"taxRate"`
	UnitCostWithTax decimal.Decimal `json:"unitCostWithTax"`
	TaxAmount       decimal.Decimal `json:"taxAmount"`
	AmountWithTax   decimal.Decimal `json:"amountWithTax"`
	CostMethod      string          `json:"costMethod"`
	ReversalOf  *uuid.UUID      `json:"reversalOf,omitempty"`
	PostedAt    time.Time       `json:"postedAt"`
}

// LedgerPostedEvent 写入 bill_outbox（inv.ledger.posted）的事件负载。
type LedgerPostedEvent struct {
	BillType   string         `json:"billType"`
	BillID     uuid.UUID      `json:"billId"`
	BillNo     string         `json:"billNo"`
	PostSeq    int            `json:"postSeq"`
	IsReversal bool           `json:"isReversal"`
	PostedAt   time.Time      `json:"postedAt"`
	Ledgers    []LedgerResult `json:"ledgers"`
}

// ReserveLine 单条预留请求明细。
type ReserveLine struct {
	BillLineID  uuid.UUID       `json:"billLineId"`
	WarehouseID uuid.UUID       `json:"warehouseId"`
	LocationID  uuid.UUID       `json:"locationId"`
	ItemID      uuid.UUID       `json:"itemId"`
	BatchID     uuid.UUID       `json:"batchId"`
	StockStatus string          `json:"stockStatus,omitempty"` // 默认 normal
	PlanTrackNo string          `json:"planTrackNo,omitempty"` // MTO 计划跟踪号
	Qty         decimal.Decimal `json:"qty"`
	ReserveType string          `json:"reserveType,omitempty"` // 默认 hard
}

// ReserveCmd 预留请求。
type ReserveCmd struct {
	BillType       string        `json:"billType"`
	BillID         uuid.UUID     `json:"billId"`
	BillNo         string        `json:"billNo"`
	PartialAllowed bool          `json:"partialAllowed"` // false 时存在任何缺口均拒绝并回滚
	Lines          []ReserveLine `json:"lines"`
}

// Shortage 结构化库存缺口明细。
type Shortage struct {
	BillLineID   uuid.UUID       `json:"billLineId"`
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	LocationID   uuid.UUID       `json:"locationId"`
	ItemID       uuid.UUID       `json:"itemId"`
	BatchID      uuid.UUID       `json:"batchId"`
	PlanTrackNo  string          `json:"planTrackNo,omitempty"`
	RequiredQty  decimal.Decimal `json:"requiredQty"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	ShortageQty  decimal.Decimal `json:"shortageQty"`
}

// ShortageError 严格预留失败时返回的结构化缺口错误。
type ShortageError struct {
	Shortages []Shortage `json:"shortages"`
}

func (e *ShortageError) Error() string {
	return fmt.Sprintf("inv: 可用库存不足，存在 %d 项缺口", len(e.Shortages))
}

func (e *ShortageError) Unwrap() error {
	return ErrInsufficientStock
}

// ReserveResult 预留执行结果。
type ReserveResult struct {
	Success     bool        `json:"success"`
	ReservedIDs []uuid.UUID `json:"reservedIds"`
	Shortages   []Shortage  `json:"shortages,omitempty"`
}

// AvailableFilter 批量可用量查询条件。
type AvailableFilter struct {
	WarehouseIDs        []uuid.UUID `json:"warehouseIds,omitempty"`
	ItemIDs             []uuid.UUID `json:"itemIds,omitempty"`
	LocationID          *uuid.UUID  `json:"locationId,omitempty"`
	BatchID             *uuid.UUID  `json:"batchId,omitempty"`
	IncludeDraft        bool        `json:"includeDraft,omitempty"`
	IncludeSupplyDemand bool        `json:"includeSupplyDemand,omitempty"`
}

// AvailableSummary 物料/仓库维度可用量汇总。
type AvailableSummary struct {
	WarehouseID           uuid.UUID       `json:"warehouseId"`
	ItemID                uuid.UUID       `json:"itemId"`
	OnHandQty             decimal.Decimal `json:"onHandQty"`
	ReservedQty           decimal.Decimal `json:"reservedQty"`
	AvailableQty          decimal.Decimal `json:"availableQty"`
	InTransitQty          decimal.Decimal `json:"inTransitQty"`
	ExpectedInQty         decimal.Decimal `json:"expectedInQty"`
	ExpectedOutQty        decimal.Decimal `json:"expectedOutQty"`
	ProjectedAvailableQty decimal.Decimal `json:"projectedAvailableQty"`
}

// StockPickFilter 库存选择器查询条件（仓库+物料汇总粒度，供上游单据录单快速选库存）。
type StockPickFilter struct {
	Keyword     string
	WarehouseID *uuid.UUID
	ItemID      *uuid.UUID
	OnlyNonZero bool
	Page        int
	PageSize    int
}

// StockPickRow 库存选择器行：仓库+物料维度汇总的现存/预留/可用/在途（不含成本字段）。
type StockPickRow struct {
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	WhCode       string          `json:"whCode"`
	WhName       string          `json:"whName"`
	ItemID       uuid.UUID       `json:"itemId"`
	ItemCode     string          `json:"itemCode"`
	ItemName     string          `json:"itemName"`
	Spec         string          `json:"spec"`
	UnitName     string          `json:"unitName"`
	OnHandQty    decimal.Decimal `json:"onHandQty"`
	ReservedQty  decimal.Decimal `json:"reservedQty"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	InTransitQty decimal.Decimal `json:"inTransitQty"`
}

// FreezeTarget 盘点冻结维度目标（ItemID/LocationID 为 ZeroUUID 表示整仓/全库位通配）。
type FreezeTarget struct {
	WarehouseID uuid.UUID `json:"warehouseId"`
	LocationID  uuid.UUID `json:"locationId"`
	ItemID      uuid.UUID `json:"itemId"`
}

// SerialPoolSummary 序列号池摘要信息（供业务单据展示总数与样本预览，避免传输全量数组）。
type SerialPoolSummary struct {
	PoolID  uuid.UUID `json:"poolId"`
	Count   int       `json:"count"`
	Preview []string  `json:"preview,omitempty"`
}

// SerialLineRef 单据明细行序列号引用（用于跨行重复序列号校验）。
type SerialLineRef struct {
	LineNo       int        `json:"lineNo"`
	ItemID       uuid.UUID  `json:"itemId"`
	SerialPoolID *uuid.UUID `json:"serialPoolId,omitempty"`
	SerialNos    []string   `json:"serialNos,omitempty"`
}

// BatchCheckLine 入库单据明细行批次号防重校验入参。
type BatchCheckLine struct {
	LineNo  int       `json:"lineNo"`
	ItemID  uuid.UUID `json:"itemId"`
	BatchNo string    `json:"batchNo"`
}

// Service inv 库存核心对外服务接口（全系统唯一写库存入口）。
type Service interface {
	Post(txCtx context.Context, cmd PostCmd) ([]LedgerResult, error)
	Reverse(txCtx context.Context, billType string, billID uuid.UUID, postSeq int) ([]LedgerResult, error)
	Reserve(txCtx context.Context, cmd ReserveCmd) (*ReserveResult, error)
	ReleaseReserve(txCtx context.Context, billType string, billID uuid.UUID, lineIDs []uuid.UUID) error
	QueryAvailable(ctx context.Context, filter AvailableFilter) ([]AvailableSummary, error)
	QueryStockPick(ctx context.Context, filter StockPickFilter) ([]StockPickRow, int64, error)
	CheckFrozen(txCtx context.Context, whID, itemID, locID uuid.UUID) error
	Freeze(txCtx context.Context, planID uuid.UUID, items []FreezeTarget) error
	Unfreeze(txCtx context.Context, planID uuid.UUID) error
	GetAvgCost(ctx context.Context, whID, itemID uuid.UUID) (decimal.Decimal, error)
	ActiveLedgerBillIDs(ctx context.Context, billType string) (map[uuid.UUID]bool, error)
	GetSerialPoolSummaries(ctx context.Context, poolIDs []uuid.UUID) (map[uuid.UUID]SerialPoolSummary, error)
	CheckDuplicateSerialsAcrossLines(ctx context.Context, lines []SerialLineRef) error
	CheckDuplicateInboundBatches(ctx context.Context, excludeBillType string, excludeBillID uuid.UUID, lines []BatchCheckLine) error
}
