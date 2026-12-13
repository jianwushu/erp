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

// 供需推演阶段常量。
const (
	SupplyDemandStagePendingAudit = "pending_audit"
	SupplyDemandStageOpenOrder    = "open_order"
	SupplyDemandStageDraft        = "draft"
)

// Outbox 事件主题常量（对齐 docs/90-附录/91-术语与编码字典.md §8）。
const (
	TopicLedgerPosted = "inv.ledger.posted"
	TopicAlertRaised  = "inv.alert.raised"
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
	Qty             decimal.Decimal `json:"qty"`                   // 正数基本单位数量
	UnitCost        decimal.Decimal `json:"unitCost"`              // 入库单价（若 Amount 为 0 则按 UnitCost*Qty 计算）
	Amount          decimal.Decimal `json:"amount"`                // 入库金额（本位币未税金额，优先于 UnitCost）
	SerialNos       []string        `json:"serialNos,omitempty"`   // 序列号管理物料必填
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
	UnitCost    decimal.Decimal `json:"unitCost"`
	Amount      decimal.Decimal `json:"amount"`
	CostMethod  string          `json:"costMethod"`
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

// SupplyDemandFilter 供需推演查询过滤条件。
type SupplyDemandFilter struct {
	WarehouseIDs []uuid.UUID `json:"warehouseIds,omitempty"`
	ItemIDs      []uuid.UUID `json:"itemIds,omitempty"`
	FromDate     *time.Time  `json:"fromDate,omitempty"`
	ToDate       *time.Time  `json:"toDate,omitempty"`
	IncludeDraft bool        `json:"includeDraft,omitempty"`
}

// SupplyDemandItem 单笔流程中预计入/出供需项。
type SupplyDemandItem struct {
	Direction     string          `json:"direction"` // in | out
	Stage         string          `json:"stage"`     // pending_audit | open_order | draft
	BillType      string          `json:"billType"`
	BillID        uuid.UUID       `json:"billId"`
	BillNo        string          `json:"billNo"`
	BillLineID    uuid.UUID       `json:"billLineId"`
	WarehouseID   uuid.UUID       `json:"warehouseId"`
	ItemID        uuid.UUID       `json:"itemId"`
	ExpectedDate  time.Time       `json:"expectedDate"`
	Qty           decimal.Decimal `json:"qty"`
	UnreservedQty decimal.Decimal `json:"unreservedQty"` // 出库方向未预留部分，用于计算 projected_available 防重复扣减
	OwnerID       *uuid.UUID      `json:"ownerId,omitempty"`
	PlanTrackNo   string          `json:"planTrackNo,omitempty"`
}

// SupplyDemandProvider 供 pur/sal/mfg/plan 注册预计入/出供需数据源的扩展口。
type SupplyDemandProvider interface {
	Name() string
	ListSupplyDemand(ctx context.Context, filter SupplyDemandFilter) ([]SupplyDemandItem, error)
}

// FreezeTarget 盘点冻结维度目标（ItemID/LocationID 为 ZeroUUID 表示整仓/全库位通配）。
type FreezeTarget struct {
	WarehouseID uuid.UUID `json:"warehouseId"`
	LocationID  uuid.UUID `json:"locationId"`
	ItemID      uuid.UUID `json:"itemId"`
}

// Service inv 库存核心对外服务接口（全系统唯一写库存入口）。
type Service interface {
	Post(txCtx context.Context, cmd PostCmd) ([]LedgerResult, error)
	Reverse(txCtx context.Context, billType string, billID uuid.UUID, postSeq int) ([]LedgerResult, error)
	Reserve(txCtx context.Context, cmd ReserveCmd) (*ReserveResult, error)
	ReleaseReserve(txCtx context.Context, billType string, billID uuid.UUID, lineIDs []uuid.UUID) error
	QueryAvailable(ctx context.Context, filter AvailableFilter) ([]AvailableSummary, error)
	RegisterSupplyDemand(provider SupplyDemandProvider)
	ListSupplyDemand(ctx context.Context, filter SupplyDemandFilter) ([]SupplyDemandItem, error)
	CheckFrozen(txCtx context.Context, whID, itemID, locID uuid.UUID) error
	Freeze(txCtx context.Context, planID uuid.UUID, items []FreezeTarget) error
	Unfreeze(txCtx context.Context, planID uuid.UUID) error
	GetAvgCost(ctx context.Context, whID, itemID uuid.UUID) (decimal.Decimal, error)
	ActiveLedgerBillIDs(ctx context.Context, billType string) (map[uuid.UUID]bool, error)
}
