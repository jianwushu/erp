package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ArBalanceResp 客户应收余额摘要（供 sal 信用控制与客户 360 调用）。
type ArBalanceResp struct {
	CustomerID    uuid.UUID       `json:"customerId"`
	TotalBalance  decimal.Decimal `json:"totalBalance"`
	OverdueAmount decimal.Decimal `json:"overdueAmount"`
}

// Service fin 财务接口对外服务契约。
type Service interface {
	// ArBalance 查询客户当前未核销应收总余额与已逾期金额。
	ArBalance(ctx context.Context, customerID uuid.UUID) (*ArBalanceResp, error)
	// CustomerArBalance 适配 sal.FinArProvider 信用控制接口。
	CustomerArBalance(ctx context.Context, customerID uuid.UUID) (balance decimal.Decimal, overdue decimal.Decimal, err error)
	// CustomerOnTimePaymentRate 适配 sal.FinArProvider 客户回款准时率评分接口。
	CustomerOnTimePaymentRate(ctx context.Context, customerID uuid.UUID, since time.Time) (rate decimal.Decimal, hasData bool, err error)
	// HasSettledOrVouchered 检查来源单据对应的应付/应收是否已核销或已生成凭证（反审核守卫）。
	HasSettledOrVouchered(ctx context.Context, sourceBillType string, sourceBillID uuid.UUID) (bool, error)
}
