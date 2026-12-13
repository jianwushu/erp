package service

import (
	"context"
	"fmt"
	"strings"

	mdmapi "base-admin/modules/mdm/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 客户信用管理（docs/24 §5）：
// 信用占用 = 已审核未关闭未出库 SO 含税额 + 应收余额（未启用 fin 时按 SO 估算）
// ============================================================================

// CheckCredit 检查指定客户新增一笔含税订单金额后的信用占用情况。
func (s *Service) CheckCredit(ctx context.Context, customerID uuid.UUID, addAmountWithTax decimal.Decimal, excludeSOID *uuid.UUID) (*salapi.CreditCheckResp, error) {
	controlMode := "warn"
	if s.bill != nil {
		if v, err := s.bill.GetParam(ctx, "sal.credit.control"); err == nil && strings.TrimSpace(v) != "" {
			controlMode = strings.TrimSpace(v)
		}
	}

	var creditLimit decimal.Decimal
	var customerName string
	if s.mdm != nil && customerID != uuid.Nil {
		if cust, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, customerID); err == nil && cust != nil {
			creditLimit = cust.CreditLimit
			customerName = cust.Name
		}
	}

	openSO := s.queryCustomerOpenSOAmount(ctx, customerID, excludeSOID)
	arBal := decimal.Zero
	if s.finAr != nil && customerID != uuid.Nil {
		if bal, _, err := s.finAr.CustomerArBalance(ctx, customerID); err == nil {
			arBal = bal
		}
	}
	return EvaluateCredit(customerID, customerName, controlMode, creditLimit, openSO, arBal, addAmountWithTax), nil
}

// EvaluateCredit 纯函数：根据信用控制模式、额度与占用计算是否超额及提示信息。
func EvaluateCredit(customerID uuid.UUID, customerName, controlMode string, creditLimit, openSO, arBal, addAmount decimal.Decimal) *salapi.CreditCheckResp {
	used := money.RoundAmount(openSO.Add(arBal))
	add := money.RoundAmount(addAmount)
	projected := money.RoundAmount(used.Add(add))
	avail := money.RoundAmount(creditLimit.Sub(used))
	if avail.IsNegative() {
		avail = decimal.Zero
	}
	exceeded := false
	exceededAmt := decimal.Zero
	msg := ""
	if controlMode != "off" && creditLimit.IsPositive() && projected.GreaterThan(creditLimit) {
		exceeded = true
		exceededAmt = money.RoundAmount(projected.Sub(creditLimit))
		msg = fmt.Sprintf("客户信用超额 %s（额度 %s，已占 %s，本单 %s）",
			exceededAmt.StringFixed(2), creditLimit.StringFixed(2), used.StringFixed(2), add.StringFixed(2))
	}
	return &salapi.CreditCheckResp{
		CustomerID:      customerID,
		CustomerName:    customerName,
		ControlMode:     controlMode,
		CreditLimit:     money.RoundAmount(creditLimit),
		OpenSOAmount:    money.RoundAmount(openSO),
		ArBalance:       money.RoundAmount(arBal),
		UsedCredit:      used,
		AddAmount:       add,
		ProjectedUsed:   projected,
		AvailableCredit: avail,
		Exceeded:        exceeded,
		ExceededAmount:  exceededAmt,
		Message:         msg,
	}
}

// queryCustomerOpenSOAmount 查询客户已审核、未关闭且未完全出库的销售订单本位币含税未执行余额。
func (s *Service) queryCustomerOpenSOAmount(ctx context.Context, customerID uuid.UUID, excludeSOID *uuid.UUID) decimal.Decimal {
	if customerID == uuid.Nil {
		return decimal.Zero
	}
	defer func() { _ = recover() }()
	db := pgdb.DB(ctx)
	if db == nil {
		return decimal.Zero
	}
	type sumRow struct {
		OpenAmt decimal.Decimal
	}
	q := db.Table("sal_order").
		Select("COALESCE(SUM(GREATEST(base_amount_with_tax - actual_out_revenue_with_tax + actual_return_revenue_with_tax, 0)), 0) AS open_amt").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ? AND closed = FALSE", customerID, docstate.Approved)
	if excludeSOID != nil && *excludeSOID != uuid.Nil {
		q = q.Where("id <> ?", *excludeSOID)
	}
	var r sumRow
	if err := q.Scan(&r).Error; err != nil {
		return decimal.Zero
	}
	return money.RoundAmount(r.OpenAmt)
}
