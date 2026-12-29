package model

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestBillLinkCreateWritesCountQty 保证 TraceOnly(false) 关系落库时写入 count_qty=false。
// 回归背景：count_qty 曾声明 `default:true`，GORM 会把带常量默认值的零值字段替换成该默认值，
// 导致“采购订单 → 采购订单变更单”等仅追溯关系被写成 count_qty=true，被计入上游行已关联数量，
// 进而使采购订单下推入库时误报“超出下推上限”。
func TestBillLinkCreateWritesCountQty(t *testing.T) {
	db, err := gorm.Open(
		postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x"}),
		&gorm.Config{DryRun: true, SkipDefaultTransaction: true, DisableAutomaticPing: true, Logger: logger.Discard},
	)
	if err != nil {
		t.Fatalf("open dry-run gorm: %v", err)
	}

	now := time.Now()
	row := BillLink{
		ID:        uuid.New(),
		SrcType:   "pur_order",
		SrcID:     uuid.New(),
		SrcLineID: uuid.New(),
		TgtType:   "pur_order_change",
		TgtID:     uuid.New(),
		TgtLineID: uuid.New(),
		Qty:       decimal.NewFromInt(2),
		RuleCode:  "pur_po_to_change",
		TgtStatus: "approved",
		CountQty:  false,
		CreatedAt: now,
		UpdatedAt: now,
	}

	stmt := db.Session(&gorm.Session{DryRun: true}).Create(&row).Statement
	if err := stmt.Error; err != nil {
		t.Fatalf("build insert: %v", err)
	}
	// 单行 struct Create 的绑定参数顺序与 Schema.DBNames 一致，取 count_qty 位置上的实际写入值。
	pos := -1
	for i, name := range stmt.Schema.DBNames {
		if name == "count_qty" {
			pos = i
			break
		}
	}
	if pos < 0 || pos >= len(stmt.Vars) {
		t.Fatalf("count_qty 未参与 INSERT 绑定: %s", stmt.SQL.String())
	}
	if got, isBool := stmt.Vars[pos].(bool); !isBool || got {
		t.Fatalf("count_qty 实际写入值为 %#v，TraceOnly 关系会被计入上游已关联数量", stmt.Vars[pos])
	}
}
