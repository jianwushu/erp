package types

import (
	"time"

	"github.com/google/uuid"
)

// ==================== 入参 ====================

// DocListQuery 库内单据通用分页查询条件。
type DocListQuery struct {
	WarehouseID *uuid.UUID
	FromWhID    *uuid.UUID
	ToWhID      *uuid.UUID
	BillNo      string
	DocStatus   string
	InStatus    string
	DateFrom    *time.Time
	DateTo      *time.Time
	Page        int
	PageSize    int
}
