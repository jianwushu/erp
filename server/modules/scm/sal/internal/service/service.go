package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/scm/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/scm/pur/api"
	salapi "base-admin/modules/scm/sal/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	auditmeta "base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	defaultTaxRatePct     = decimal.NewFromInt(13)
	defaultMinMarginRate  = decimal.NewFromInt(10)
	defaultMinOppPlanProb = decimal.NewFromInt(70)
	hundred               = decimal.NewFromInt(100)
)

// Service sal 销售管理核心服务（实现 salapi.Service）。
type Service struct {
	mdm  mdmapi.Service
	bill billapi.Service
	inv  invapi.Service
	pur  purapi.Service
	tx   *pgdb.TxManager
}

var _ salapi.Service = (*Service)(nil)

// New 创建 sal 核心服务实例。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service, purSvc purapi.Service) *Service {
	return &Service{
		mdm:  mdmSvc,
		bill: billSvc,
		inv:  invSvc,
		pur:  purSvc,
	}
}

// RefOptionsResp 销售单据公用下拉选项：部门/人员 + 客户/税率/币种/结算条件/物料/仓库(L4)/库位精简只读选项。
// 基础资料由 mdm 对外 api 提供精简字段，销售/仓管角色无需被授予 mdm 列表权限即可获取下拉数据。
type RefOptionsResp struct {
	auditmeta.OrgOptions
	Customers    []mdmapi.CustomerOption    `json:"customers"`
	TaxRates     []mdmapi.TaxRateInfo       `json:"taxRates"`
	Currencies   []mdmapi.CurrencyInfo      `json:"currencies"`
	PaymentTerms []mdmapi.PaymentTermOption `json:"paymentTerms"`
	Items        []mdmapi.ItemOption        `json:"items"`
	Warehouses   []mdmapi.WarehouseInfo     `json:"warehouses"`
	Locations    []mdmapi.LocationOption    `json:"locations"`
}

// ListOrgOptions 返回当前租户启用中的部门/人员与客户/税率/币种/结算条件/物料/仓库（按 L4 权限过滤）/库位精简选项。
// 支持通过 includes 按需裁剪（可选值：users,depts,customers,taxRates,currencies,paymentTerms,items,warehouses,locations）；
// 未传入 includes 时默认返回全量以保持兼容。
func (s *Service) ListOrgOptions(ctx context.Context, includes ...string) (*RefOptionsResp, error) {
	want := make(map[string]bool)
	for _, raw := range includes {
		for _, part := range strings.Split(raw, ",") {
			if k := strings.TrimSpace(part); k != "" {
				want[k] = true
			}
		}
	}
	all := len(want) == 0
	need := func(key string) bool { return all || want[key] }

	res := &RefOptionsResp{
		OrgOptions: auditmeta.OrgOptions{
			Users: make([]auditmeta.UserOption, 0),
			Depts: make([]auditmeta.DeptOption, 0),
		},
		Customers:    make([]mdmapi.CustomerOption, 0),
		TaxRates:     make([]mdmapi.TaxRateInfo, 0),
		Currencies:   make([]mdmapi.CurrencyInfo, 0),
		PaymentTerms: make([]mdmapi.PaymentTermOption, 0),
		Items:        make([]mdmapi.ItemOption, 0),
		Warehouses:   make([]mdmapi.WarehouseInfo, 0),
		Locations:    make([]mdmapi.LocationOption, 0),
	}

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	if need("users") || need("depts") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			org, err := auditmeta.ListOrgOptions(ctx)
			if err != nil {
				recordErr(err)
				return
			}
			if need("users") {
				res.Users = org.Users
			}
			if need("depts") {
				res.Depts = org.Depts
			}
		}()
	}

	if s.mdm != nil {
		if need("customers") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveCustomers(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				res.Customers = v
			}()
		}
		if need("taxRates") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveTaxRates(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				res.TaxRates = v
			}()
		}
		if need("currencies") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveCurrencies(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				res.Currencies = v
			}()
		}
		if need("paymentTerms") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActivePaymentTerms(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				res.PaymentTerms = v
			}()
		}
		if need("items") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveItems(ctx, "", 500)
				if err != nil {
					recordErr(err)
					return
				}
				res.Items = v
			}()
		}
		if need("warehouses") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				scope, err := s.mdm.UserWarehouses(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				whs, err := s.mdm.ListActiveWarehouses(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				if !scope.All {
					allowed := make(map[uuid.UUID]struct{}, len(scope.WarehouseIDs))
					for _, id := range scope.WarehouseIDs {
						allowed[id] = struct{}{}
					}
					filtered := make([]mdmapi.WarehouseInfo, 0, len(whs))
					for _, w := range whs {
						if _, ok := allowed[w.ID]; ok {
							filtered = append(filtered, w)
						}
					}
					res.Warehouses = filtered
				} else {
					res.Warehouses = whs
				}
			}()
		}
		if need("locations") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveLocations(ctx, nil)
				if err != nil {
					recordErr(err)
					return
				}
				res.Locations = v
			}()
		}
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return res, nil
}

// PageCustomerOptions 分页检索启用中的客户精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageCustomerOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.CustomerOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.CustomerOption, 0), 0, nil
	}
	return s.mdm.PageActiveCustomers(ctx, keyword, page, pageSize)
}

// PageItemOptions 分页检索启用中的物料精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageItemOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.ItemOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.ItemOption, 0), 0, nil
	}
	return s.mdm.PageActiveItems(ctx, keyword, page, pageSize)
}

// MDM 返回 mdm 只读服务供同模块 impexp Provider 使用。
func (s *Service) MDM() mdmapi.Service { return s.mdm }

// BindKernel 绑定内核事务管理器并向 bill/inv 中台注册提供者。
func (s *Service) BindKernel(k *boot.Kernel) {
	if k != nil {
		s.tx = k.Tx
	}
	if s.bill != nil {
		s.bill.RegisterSource(billtype.SalPriceList, &salTraceOnlyProvider{bt: billtype.SalPriceList})
		s.bill.RegisterSource(billtype.SalPriceChange, &salTraceOnlyProvider{bt: billtype.SalPriceChange})
		s.bill.RegisterSource(billtype.SalQuotation, &quotationSourceProvider{})
		s.bill.RegisterSource(billtype.SalOrder, &soSourceProvider{})
		s.bill.RegisterSource(billtype.SalOrderChange, &salTraceOnlyProvider{bt: billtype.SalOrderChange})
		s.bill.RegisterSource(billtype.SalOutbound, &outboundSourceProvider{})
		s.bill.RegisterSource(billtype.SalShipment, &salTraceOnlyProvider{bt: billtype.SalShipment})
		s.bill.RegisterSource(billtype.SalReturn, &salTraceOnlyProvider{bt: billtype.SalReturn})
		for _, bt := range []string{
			billtype.SalPriceList,
			billtype.SalPriceChange,
			billtype.SalQuotation,
			billtype.SalOrder,
			billtype.SalOrderChange,
			billtype.SalOutbound,
			billtype.SalShipment,
			billtype.SalReturn,
		} {
			s.bill.RegisterDetailProvider(bt, &salDetailProvider{svc: s, bt: bt})
		}
		s.bill.RegisterReconcileChecker("sal", s)
		s.bill.RegisterDashboardProvider("sal", s.DashboardMetrics)
		// 注册单据生命周期规格：提交/审核/反审核统一由 bill 引擎驱动（含审批流同步回调）
		s.registerBillTypes()
	}
	if s.mdm != nil {
		s.mdm.RegisterRefChecker("sal", s.CheckMDMRef)
	}
}

func (s *Service) inTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.tx != nil {
		return s.tx.InTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) nextCode(ctx context.Context, bt, fallbackPrefix string) (string, error) {
	if s.bill != nil {
		code, err := s.bill.NextCode(ctx, bt, nil)
		if err == nil && code != "" {
			return code, nil
		}
	}
	return fmt.Sprintf("%s%s%s", fallbackPrefix, time.Now().Format("20060102"), strings.ToUpper(pgdb.NewID().String()[:6])), nil
}

func currentUserID(ctx context.Context) *uuid.UUID {
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		uid := id.UserID
		return &uid
	}
	return nil
}

func decPtr(d decimal.Decimal) *decimal.Decimal {
	v := d
	return &v
}

type oppTotals struct {
	TotalQty decimal.Decimal
	pricing.DocResult
}

func sumPricingLines(lines []pricing.LineResult) pricing.DocResult {
	res := pricing.DocResult{Lines: lines}
	for _, r := range lines {
		res.Amount = res.Amount.Add(r.Amount)
		res.TaxAmount = res.TaxAmount.Add(r.TaxAmount)
		res.AmountWithTax = res.AmountWithTax.Add(r.AmountWithTax)
		res.AmountLocal = res.AmountLocal.Add(r.AmountLocal)
		res.TaxAmountLocal = res.TaxAmountLocal.Add(r.TaxAmountLocal)
		res.AmountWithTaxLocal = res.AmountWithTaxLocal.Add(r.AmountWithTaxLocal)
	}
	return res
}

func calcPricingLine(qty, price, priceWithTax, taxRate, discountRate decimal.Decimal, taxIncluded bool, rate decimal.Decimal) pricing.LineResult {
	if taxRate.IsNegative() {
		taxRate = decimal.Zero
	}
	if discountRate.IsNegative() {
		discountRate = decimal.Zero
	}
	if !rate.IsPositive() {
		rate = decimal.NewFromInt(1)
	}
	if taxIncluded && !priceWithTax.IsPositive() && price.IsPositive() {
		taxIncluded = false
	}
	if !taxIncluded && !price.IsPositive() && priceWithTax.IsPositive() {
		taxIncluded = true
	}
	lr, _ := pricing.CalcLine(pricing.LineInput{
		Qty:          qty,
		Price:        price,
		PriceWithTax: priceWithTax,
		TaxRate:      taxRate,
		DiscountRate: discountRate,
	}, taxIncluded, rate)
	return lr
}

func (s *Service) resolveExchangeRate(ctx context.Context, currencyCode string, inputRate decimal.Decimal) (string, decimal.Decimal) {
	code := strings.TrimSpace(currencyCode)
	if code == "" {
		code = "CNY"
	}
	if inputRate.IsPositive() {
		return code, inputRate
	}
	if strings.EqualFold(code, "CNY") {
		return "CNY", decimal.NewFromInt(1)
	}
	if s.mdm != nil {
		if cur, err := s.mdm.GetCurrency(ctx, code); err == nil && cur != nil && cur.ExchangeRate.IsPositive() {
			return cur.CurrencyCode, cur.ExchangeRate
		}
	}
	return code, decimal.NewFromInt(1)
}

func (s *Service) convertBaseQty(ctx context.Context, itemID, unitID uuid.UUID, qty decimal.Decimal) (decimal.Decimal, error) {
	if s.mdm == nil || itemID == uuid.Nil || unitID == uuid.Nil {
		return qty, nil
	}
	base, err := s.mdm.ConvertUom(ctx, itemID, unitID, qty)
	if err != nil {
		return qty, err
	}
	return base, nil
}

func (s *Service) assertWarehouseAllowed(ctx context.Context, whID uuid.UUID) error {
	if s.mdm == nil || whID == uuid.Nil {
		return nil
	}
	ok, err := s.mdm.AllowsWarehouse(ctx, whID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.Forbidden("当前角色无该仓库操作权限")
	}
	return nil
}

func (s *Service) getMinMarginRate(ctx context.Context) decimal.Decimal {
	if s.bill != nil {
		return s.bill.GetDecimal(ctx, "sal.margin.min_rate", defaultMinMarginRate)
	}
	return defaultMinMarginRate
}

func computeExecStatus(qtys, execs []decimal.Decimal) string {
	if len(qtys) == 0 {
		return docstate.ExecNone
	}
	allDone := true
	anyExec := false
	for i := range qtys {
		if execs[i].IsPositive() {
			anyExec = true
		}
		if execs[i].LessThan(qtys[i]) {
			allDone = false
		}
	}
	if allDone && anyExec {
		return docstate.ExecDone
	}
	if anyExec {
		return docstate.ExecPartial
	}
	return docstate.ExecNone
}

func splitSerialNos(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// NormalizePage 规范化分页参数。
func NormalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 500 {
		pageSize = 500
	}
	return page, pageSize
}

// ParseDate 支持 YYYY-MM-DD 与 RFC3339 解析。
func ParseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, httpx.BadRequest("日期不能为空")
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Truncate(24 * time.Hour), nil
	}
	return time.Time{}, httpx.BadRequest("日期格式错误，应为 YYYY-MM-DD")
}

// ParseOptionalDate 解析可选日期字符串。
func ParseOptionalDate(raw string) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	t, err := ParseDate(raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
