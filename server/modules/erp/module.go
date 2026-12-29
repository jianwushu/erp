package erp

import (
	"context"
	"strings"

	"base-admin/modules/erp/bill"
	"base-admin/modules/erp/inv"
	"base-admin/modules/erp/mdm"
	"base-admin/modules/erp/mfg"
	"base-admin/modules/erp/pur"
	"base-admin/modules/erp/qms"
	"base-admin/modules/erp/sal"
	platformapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 业务大模块：统一装配单据中台（bill）、主数据（mdm）、库存（inv）、
// 采购（pur）、销售（sal）、生产（mfg）与质量（qms）七个扁平子域。
// 对外暴露唯一一级模块名 erp；各子域路由前缀、表前缀与权限码保持不变，子域间仍严格经 api/ 通信。
type Module struct {
	bill *bill.Module
	mdm  *mdm.Module
	inv  *inv.Module
	pur  *pur.Module
	sal  *sal.Module
	mfg  *mfg.Module
	qms  *qms.Module
}

// Option 控制 erp 内部可选子域的按需裁剪。
type Option func(*options)

type options struct {
	disableMfg bool
	disableQMS bool
}

// WithoutMfg 拆卸生产管理（mfg）子域。
func WithoutMfg() Option {
	return func(o *options) { o.disableMfg = true }
}

// WithoutQMS 拆卸质量管理（qms）子域。
func WithoutQMS() Option {
	return func(o *options) { o.disableQMS = true }
}

// New 按 DAG 依赖顺序装配 ERP 各子域：bill/mdm -> inv -> pur -> sal -> mfg -> qms。
func New(impexpReg erpimpexp.Registry, opts ...Option) *Module {
	var cfg options
	for _, fn := range opts {
		if fn != nil {
			fn(&cfg)
		}
	}

	billMod := bill.New()
	mdmMod := mdm.New(impexpReg)
	invMod := inv.New(mdmMod.API(), billMod.API(), impexpReg)
	purMod := pur.New(mdmMod.API(), billMod.API(), invMod.API(), impexpReg)
	salMod := sal.New(mdmMod.API(), billMod.API(), invMod.API(), purMod.API(), impexpReg)

	var mfgMod *mfg.Module
	if !cfg.disableMfg {
		mfgMod = mfg.New(mdmMod.API(), billMod.API(), invMod.API(), purMod.API(), impexpReg)
	}
	var qmsMod *qms.Module
	if !cfg.disableQMS {
		qmsMod = qms.New(mdmMod.API(), purMod.API())
	}

	return &Module{
		bill: billMod,
		mdm:  mdmMod,
		inv:  invMod,
		pur:  purMod,
		sal:  salMod,
		mfg:  mfgMod,
		qms:  qmsMod,
	}
}

// WithFileService 注入平台文件服务并透传给 bill（单据凭证）与 mdm（物料/BOM 图纸）。
func (m *Module) WithFileService(svc platformapi.Service) *Module {
	m.bill.WithFileService(svc)
	m.mdm.WithFileService(svc)
	return m
}

// WithMessageSender 注入消息中心 Sender 并透传给 inv（库存预警推送）。
func (m *Module) WithMessageSender(sender platformapi.Sender) *Module {
	m.inv.WithMessageSender(sender)
	return m
}

func (m *Module) Name() string { return "erp" }

func (m *Module) DependsOn() []string {
	if m.mfg != nil {
		return []string{"core", "platform"}
	}
	return []string{"core"}
}

// SubModules 暴露内部已装配子域，供启动装配校验 DependsOn 与子域外部依赖声明一致。
func (m *Module) SubModules() []boot.Module {
	subs := []boot.Module{m.bill, m.mdm, m.inv, m.pur, m.sal}
	if m.mfg != nil {
		subs = append(subs, m.mfg)
	}
	if m.qms != nil {
		subs = append(subs, m.qms)
	}
	return subs
}

// Perms 聚合已装配子域的全部权限码（唯一来源仍在各子域 perms.go）。
func (m *Module) Perms() []authz.Perm {
	out := make([]authz.Perm, 0, 260)
	for _, sub := range m.SubModules() {
		if pd, ok := sub.(boot.PermDeclarer); ok {
			out = append(out, pd.Perms()...)
		}
	}
	return out
}

func (m *Module) Setup(k *boot.Kernel) error {
	for _, sub := range m.SubModules() {
		if err := sub.Setup(k); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) Start(ctx context.Context) error {
	for _, sub := range m.SubModules() {
		if lc, ok := sub.(boot.Lifecycle); ok {
			if err := lc.Start(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Module) Stop(ctx context.Context) error {
	subs := m.SubModules()
	for i := len(subs) - 1; i >= 0; i-- {
		if lc, ok := subs[i].(boot.Lifecycle); ok {
			if err := lc.Stop(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

// Schema 汇总已装配子域的表声明，DDL/种子/租户脚本各自维护于 server/modules/erp/<domain>/sql/。
func (m *Module) Schema() schema.Requirement {
	subs := m.SubModules()
	names := make([]string, 0, len(subs))
	var tables []schema.TableSpec
	for _, sub := range subs {
		names = append(names, sub.Name())
		if sd, ok := sub.(boot.SchemaDeclarer); ok {
			tables = append(tables, sd.Schema().Tables...)
		}
	}
	pattern := "{" + strings.Join(names, ",") + "}"
	return schema.Requirement{
		Module:     "erp",
		SchemaFile: "server/modules/erp/" + pattern + "/sql/schema.sql",
		SeedFile:   "server/modules/erp/" + pattern + "/sql/seed.sql",
		TenantFile: "server/modules/erp/" + pattern + "/sql/tenant.sql",
		Tables:     tables,
	}
}

func (m *Module) Routes(r *boot.Router) {
	for _, sub := range m.SubModules() {
		sub.Routes(r)
	}
}
