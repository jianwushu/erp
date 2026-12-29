package types

import (
	"time"

	"github.com/google/uuid"
)

// ==================== 入参 ====================

// InStockSerialQuery 在库序列号分页搜索条件。
type InStockSerialQuery struct {
	WarehouseID    *uuid.UUID
	ItemID         *uuid.UUID
	Keyword        string
	ExcludePoolID  *uuid.UUID
	ExcludePoolIDs []uuid.UUID
	Page           int
	PageSize       int
}

// PickInStockSerialReq 出库挑号入参。
type PickInStockSerialReq struct {
	WarehouseID    uuid.UUID   `json:"warehouseId"`
	ItemID         uuid.UUID   `json:"itemId"`
	Keyword        string      `json:"keyword"`
	Count          int         `json:"count"`          // >0 时按 FIFO 自动挑选前 N 个未入池的在库序列号
	SerialNos      []string    `json:"serialNos"`      // 显式勾选的序列号
	ExcludePoolIDs []uuid.UUID `json:"excludePoolIds"` // 同单其他明细行已占用的序列号池
}

// ValidateSerialPoolReq 序列号池预校验入参。
type ValidateSerialPoolReq struct {
	Direction      string      `json:"direction"` // in | out
	WarehouseID    uuid.UUID   `json:"warehouseId"`
	ItemID         uuid.UUID   `json:"itemId"`
	ExcludePoolIDs []uuid.UUID `json:"excludePoolIds"` // 同单其他明细行已占用的序列号池
}

// ==================== 出参 ====================

// SerialPoolListResp 序列号池分页查询结果。
type SerialPoolListResp struct {
	PoolID    uuid.UUID `json:"poolId"`
	List      []string  `json:"list"`
	Total     int64     `json:"total"`     // 过滤后的命中总数
	PoolTotal int64     `json:"poolTotal"` // 池内全部序列号总数
	Preview   []string  `json:"preview"`
	Page      int       `json:"page"`
	PageSize  int       `json:"pageSize"`
}

// SerialPoolMutateResp 序列号池写入/导入/挑号统计结果。
type SerialPoolMutateResp struct {
	PoolID          uuid.UUID `json:"poolId"`
	Added           int       `json:"added"`
	Duplicates      int       `json:"duplicates"`
	Conflicts       int       `json:"conflicts,omitempty"`
	ConflictPreview []string  `json:"conflictPreview,omitempty"`
	Invalid         int       `json:"invalid"`
	Total           int64     `json:"total"`
	Preview         []string  `json:"preview"`
}

// InStockSerialOption 在库序列号精简只读选项（供出库弹窗分页选号）。
type InStockSerialOption struct {
	SerialNo   string    `json:"serialNo"`
	BatchID    uuid.UUID `json:"batchId"`
	LocationID uuid.UUID `json:"locationId"`
	CreatedAt  time.Time `json:"createdAt"`
}

// SerialValidationIssue 单条序列号预校验异常。
type SerialValidationIssue struct {
	SerialNo string `json:"serialNo"`
	Reason   string `json:"reason"`
}

// ValidateSerialPoolResp 序列号池预校验结果。
type ValidateSerialPoolResp struct {
	Valid      bool                    `json:"valid"`
	Total      int64                   `json:"total"`
	ErrorCount int                     `json:"errorCount"`
	Errors     []SerialValidationIssue `json:"errors"`
}
