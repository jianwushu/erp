package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	invapi "base-admin/modules/erp/inv/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	purapi "base-admin/modules/erp/pur/api"
	purtypes "base-admin/modules/erp/pur/internal/types"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	defaultWeightPrice  = decimal.NewFromInt(60)
	defaultWeightLead   = decimal.NewFromInt(20)
	defaultWeightCredit = decimal.NewFromInt(20)
	defaultTaxRatePct   = decimal.NewFromInt(13)
)

// Service pur 采购管理核心服务（实现 purapi.Service）。
type Service struct {
	mdm          mdmapi.Service
	bill         billapi.Service
	inv          invapi.Service
	tx           *pgdb.TxManager
	inspectGuard purapi.ReceiptInspectGuard
}

var _ purapi.Service = (*Service)(nil)

// New 创建 pur 核心服务实例。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service) *Service {
	return &Service{
		mdm:  mdmSvc,
		bill: billSvc,
		inv:  invSvc,
	}
}

// MDM 返回 mdm 只读服务供同模块 impexp Provider 使用。
func (s *Service) MDM() mdmapi.Service { return s.mdm }

// RegisterReceiptInspectGuard 注册采购入库单审核前的来料检验守卫（供 QMS 模块注册）。
func (s *Service) RegisterReceiptInspectGuard(guard purapi.ReceiptInspectGuard) {
	s.inspectGuard = guard
}

// ListOrgOptions 返回采购单据公用下拉选项（部门/人员 + 供应商/税率/币种/结算条件/物料/仓库(按 L4 过滤)/库位精简选项）。
// 支持通过 includes 按需裁剪（可选值：users,depts,suppliers,items,warehouses,locations,taxRates,currencies,paymentTerms）；
// 未传入 includes 时默认返回全量以保持兼容。
func (s *Service) ListOrgOptions(ctx context.Context, includes ...string) (*purtypes.RefOptionsResp, error) {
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

	res := &purtypes.RefOptionsResp{
		OrgOptions: auditmeta.OrgOptions{
			Users: make([]auditmeta.UserOption, 0),
			Depts: make([]auditmeta.DeptOption, 0),
		},
		Suppliers:    make([]mdmapi.SupplierOption, 0),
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
			if need("users") && org.Users != nil {
				res.Users = org.Users
			}
			if need("depts") && org.Depts != nil {
				res.Depts = org.Depts
			}
		}()
	}

	if s.mdm != nil {
		if need("suppliers") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveSuppliers(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				if v != nil {
					res.Suppliers = v
				}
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
				if v != nil {
					res.TaxRates = v
				}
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
				if v != nil {
					res.Currencies = v
				}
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
				if v != nil {
					res.PaymentTerms = v
				}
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
				if v != nil {
					res.Items = v
				}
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
				} else if whs != nil {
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
				if v != nil {
					res.Locations = v
				}
			}()
		}
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return res, nil
}

// PageSupplierOptions 分页检索启用中的供应商精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageSupplierOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.SupplierOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.SupplierOption, 0), 0, nil
	}
	return s.mdm.PageActiveSuppliers(ctx, keyword, page, pageSize)
}

// PageItemOptions 分页检索启用中的物料精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageItemOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.ItemOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.ItemOption, 0), 0, nil
	}
	return s.mdm.PageActiveItems(ctx, keyword, page, pageSize)
}

// BindKernel 绑定内核事务管理器并向 bill/inv 中台注册提供者。
func (s *Service) BindKernel(k *boot.Kernel) {
	if k != nil {
		s.tx = k.Tx
	}
	if s.bill != nil {
		s.bill.RegisterSource(billtype.PurRequisition, &prSourceProvider{})
		s.bill.RegisterSource(billtype.PurPriceList, &purTraceOnlyProvider{bt: billtype.PurPriceList})
		s.bill.RegisterSource(billtype.PurPriceChange, &purTraceOnlyProvider{bt: billtype.PurPriceChange})
		s.bill.RegisterSource(billtype.PurRFQ, &purTraceOnlyProvider{bt: billtype.PurRFQ})
		s.bill.RegisterSource(billtype.PurQuote, &purTraceOnlyProvider{bt: billtype.PurQuote})
		s.bill.RegisterSource(billtype.PurOrder, &poSourceProvider{})
		s.bill.RegisterSource(billtype.PurOrderChange, &purTraceOnlyProvider{bt: billtype.PurOrderChange})
		s.bill.RegisterSource(billtype.PurReceive, &receiveSourceProvider{})
		s.bill.RegisterSource(billtype.PurReceipt, &receiptSourceProvider{})
		s.bill.RegisterSource(billtype.PurShipment, &purTraceOnlyProvider{bt: billtype.PurShipment})
		s.bill.RegisterSource(billtype.PurReturn, &purTraceOnlyProvider{bt: billtype.PurReturn})
		for _, bt := range []string{
			billtype.PurRequisition,
			billtype.PurPriceList,
			billtype.PurPriceChange,
			billtype.PurRFQ,
			billtype.PurQuote,
			billtype.PurOrder,
			billtype.PurOrderChange,
			billtype.PurReceive,
			billtype.PurReceipt,
			billtype.PurShipment,
			billtype.PurReturn,
		} {
			s.bill.RegisterDetailProvider(bt, &purDetailProvider{svc: s, bt: bt})
		}
		s.bill.RegisterReconcileChecker("pur", s)
		s.bill.RegisterDashboardProvider("pur", s.DashboardMetrics)
		// 注册单据生命周期规格：提交/审核/反审核统一由 bill 引擎驱动（含审批流同步回调）
		s.registerBillTypes()
	}
	if s.mdm != nil {
		s.mdm.RegisterRefChecker("pur", s.CheckMDMRef)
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
	return fmt.Sprintf("%s-%s-%s", fallbackPrefix, time.Now().Format("20060102"), strings.ToUpper(pgdb.NewID().String()[:6])), nil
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

func (s *Service) getCompareWeights(ctx context.Context) (wPrice, wLead, wCredit decimal.Decimal) {
	wPrice, wLead, wCredit = defaultWeightPrice, defaultWeightLead, defaultWeightCredit
	if s.bill != nil {
		wPrice = s.bill.GetDecimal(ctx, "pur.compare.weight_price", defaultWeightPrice)
		wLead = s.bill.GetDecimal(ctx, "pur.compare.weight_lead", defaultWeightLead)
		wCredit = s.bill.GetDecimal(ctx, "pur.compare.weight_credit", defaultWeightCredit)
	}
	return wPrice, wLead, wCredit
}

func (s *Service) validateSupplierActive(ctx context.Context, supplierID uuid.UUID) (*mdmapi.PartnerInfo, error) {
	if supplierID == uuid.Nil {
		return nil, httpx.BadRequest("supplierId 不能为空")
	}
	if s.mdm == nil {
		return nil, nil
	}
	p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, supplierID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, httpx.NotFound("供应商不存在")
	}
	if p.Status == mdmapi.PartnerStatusFrozen || p.Status == mdmapi.PartnerStatusBlacklist {
		return nil, httpx.BadRequestKey("pur.error.supplier_blocked")
	}
	return p, nil
}

// prefetchSuppliers 批量预取供应商摘要；查询失败时返回空 map，保持列表视图字段留空不阻断查询。
func (s *Service) prefetchSuppliers(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]mdmapi.PartnerInfo {
	if s.mdm == nil || len(ids) == 0 {
		return map[uuid.UUID]mdmapi.PartnerInfo{}
	}
	m, err := s.mdm.GetPartners(ctx, mdmapi.PartnerTypeSupplier, ids)
	if err != nil || m == nil {
		return map[uuid.UUID]mdmapi.PartnerInfo{}
	}
	return m
}

// prefetchWarehouses 批量预取仓库信息；查询失败时返回空 map，保持列表视图字段留空不阻断查询。
func (s *Service) prefetchWarehouses(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]mdmapi.WarehouseInfo {
	if s.mdm == nil || len(ids) == 0 {
		return map[uuid.UUID]mdmapi.WarehouseInfo{}
	}
	m, err := s.mdm.GetWarehouses(ctx, ids)
	if err != nil || m == nil {
		return map[uuid.UUID]mdmapi.WarehouseInfo{}
	}
	return m
}

// prefetchLocations 批量预取库位名称（仅在存在非空库位 ID 时按需查询）。
func (s *Service) prefetchLocations(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]string {
	if s.mdm == nil || len(ids) == 0 {
		return map[uuid.UUID]string{}
	}
	want := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id != uuid.Nil {
			want[id] = struct{}{}
		}
	}
	if len(want) == 0 {
		return map[uuid.UUID]string{}
	}
	locs, err := s.mdm.ListActiveLocations(ctx, nil)
	if err != nil || len(locs) == 0 {
		return map[uuid.UUID]string{}
	}
	out := make(map[uuid.UUID]string, len(want))
	for _, loc := range locs {
		if _, ok := want[loc.ID]; ok {
			if loc.LocName != "" {
				out[loc.ID] = loc.LocName
			} else {
				out[loc.ID] = loc.LocCode
			}
		}
	}
	return out
}

func (s *Service) resolveTaxRate(ctx context.Context, taxRateID *uuid.UUID, fallback decimal.Decimal) decimal.Decimal {
	if taxRateID != nil && *taxRateID != uuid.Nil && s.mdm != nil {
		if tr, err := s.mdm.GetTaxRate(ctx, *taxRateID); err == nil && tr != nil {
			return tr.Rate
		}
	}
	return fallback
}
