package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	invapi "base-admin/modules/erp/inv/api"
	mfgapi "base-admin/modules/erp/mfg/api"
	mfgtypes "base-admin/modules/erp/mfg/internal/types"
	"base-admin/modules/erp/mfg/model"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
)

var hundred = decimal.NewFromInt(100)

// Service mfg 生产管理核心服务（实现 mfgapi.Service）。
type Service struct {
	mdm  mdmapi.Service
	bill billapi.Service
	inv  invapi.Service
	pur  purapi.Service
	tx   *pgdb.TxManager
}

var _ mfgapi.Service = (*Service)(nil)

// New 创建 mfg 核心服务实例。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service, purSvc purapi.Service) *Service {
	return &Service{
		mdm:  mdmSvc,
		bill: billSvc,
		inv:  invSvc,
		pur:  purSvc,
	}
}

// MDM 返回 mdm 只读服务供同模块 impexp Provider 使用。
func (s *Service) MDM() mdmapi.Service { return s.mdm }

// ListOrgOptions 返回当前租户启用中的部门、人员、物料、仓库（按 L4 权限过滤）与库位选项。
// 支持通过 includes 按需裁剪（可选值：users,depts,items,warehouses,locations）；
// 未传入 includes 时默认返回全量以保持兼容。
func (s *Service) ListOrgOptions(ctx context.Context, includes ...string) (*mfgtypes.OrgOptions, error) {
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

	res := &mfgtypes.OrgOptions{
		OrgOptions: auditmeta.OrgOptions{
			Users: make([]auditmeta.UserOption, 0),
			Depts: make([]auditmeta.DeptOption, 0),
		},
		Items:      make([]mdmapi.ItemOption, 0),
		Warehouses: make([]mdmapi.WarehouseInfo, 0),
		Locations:  make([]mdmapi.LocationOption, 0),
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

// PageItemOptions 分页检索启用中的物料精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageItemOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.ItemOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.ItemOption, 0), 0, nil
	}
	return s.mdm.PageActiveItems(ctx, keyword, page, pageSize)
}

// BindKernel 绑定事务管理器并向 bill/inv 注册提供者。
func (s *Service) BindKernel(k *boot.Kernel) {
	if k != nil {
		s.tx = k.Tx
	}
	if s.bill != nil {
		s.bill.RegisterSource(billtype.MfgOrder, &moSourceProvider{})
		s.bill.RegisterSource(billtype.MfgOrderChange, &mfgTraceOnlyProvider{bt: billtype.MfgOrderChange})
		s.bill.RegisterSource(billtype.MfgPick, &mfgTraceOnlyProvider{bt: billtype.MfgPick})
		s.bill.RegisterSource(billtype.MfgReturn, &mfgTraceOnlyProvider{bt: billtype.MfgReturn})
		s.bill.RegisterSource(billtype.MfgReceipt, &mfgTraceOnlyProvider{bt: billtype.MfgReceipt})
		for _, bt := range []string{
			billtype.MfgOrder,
			billtype.MfgOrderChange,
			billtype.MfgPick,
			billtype.MfgReturn,
			billtype.MfgReceipt,
		} {
			s.bill.RegisterDetailProvider(bt, &mfgDetailProvider{svc: s, bt: bt})
		}
		s.bill.RegisterUnlinkHook(billtype.PurRequisition, s.onShortagePRUnlinked)
		s.bill.RegisterReconcileChecker("mfg", s)
		s.bill.RegisterDashboardProvider("mfg", s.DashboardMetrics)
		s.registerBillTypes()
	}
	if s.mdm != nil {
		s.mdm.RegisterRefChecker("mfg", s.CheckMDMRef)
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

// ============================================================================
// bill.SourceProvider（mfg_order）
// ============================================================================

type moSourceProvider struct{}

func (p *moSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lineIDs))
	if len(lineIDs) == 0 {
		return out, nil
	}
	var orders []model.MfgOrder
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", lineIDs).Find(&orders).Error; err != nil {
		return nil, err
	}
	for _, o := range orders {
		out[o.ID] = billapi.SourceLineInfo{
			SrcID:  o.ID,
			LineID: o.ID,
			LineNo: 1,
			ItemID: o.ItemID,
			UnitID: o.UnitID,
			Qty:    o.PlanQty,
			Closed: o.Closed,
		}
	}
	return out, nil
}

func (p *moSourceProvider) Writeback(_ context.Context, _ []billapi.WritebackItem) error {
	// mfg_order 的 completed_qty / exec_status / mfg_status 由生产入库审核/反审核（AuditReceipt/UnauditReceipt）
	// 与生产订单变更（AuditOrderChange）直接维护；以 mfg_order 为上游的 bill_link 均为追溯或子件补料关系，严禁覆盖工单完工量。
	return nil
}

func (p *moSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var o model.MfgOrder
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&o).Error; err != nil {
		return nil, nil
	}
	extra := map[string]string{}
	if o.MfgStatus != "" {
		extra["mfgStatus"] = o.MfgStatus
	}
	if o.PlanEndDate != nil {
		extra["计划完工"] = o.PlanEndDate.Format("2006-01-02")
	}
	proj := docstate.Project(billtype.MfgOrder, docstate.Facts{
		DocStatus:  o.DocStatus,
		ExecStatus: o.ExecStatus,
		MfgStatus:  o.MfgStatus,
		Closed:     o.Closed,
	})
	return &billapi.DocSummary{
		BillType:      billtype.MfgOrder,
		BillID:        o.ID.String(),
		BillNo:        o.BillNo,
		DocStatus:     o.DocStatus,
		ExecStatus:    o.ExecStatus,
		Closed:        o.Closed,
		Status:        string(proj.Status),
		StatusLabel:   proj.Label,
		StatusTag:     proj.Tag,
		BillDate:      o.BillDate.Format("2006-01-02"),
		AmountWithTax: o.EstTotalCost.StringFixed(2),
		TotalQty:      o.PlanQty.String(),
		CompletedQty:  o.CompletedQty.String(),
		Remark:        o.Remark,
		Extra:         extra,
	}, nil
}
