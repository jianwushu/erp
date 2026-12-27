package scm

import (
	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	msgapi "base-admin/modules/platform/api"
	"base-admin/modules/scm/inv"
	"base-admin/modules/scm/mfg"
	"base-admin/modules/scm/pur"
	purapi "base-admin/modules/scm/pur/api"
	"base-admin/modules/scm/sal"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 供应链模块（SCM）：统一装配采购、销售、库存与生产四个业务域。
// 对外仍沿用 /api/v1/{pur,sal,inv,mfg} 路由前缀与既有表前缀/权限码，内部按子域独立分包。
type Module struct {
	inv *inv.Module
	pur *pur.Module
	sal *sal.Module
	mfg *mfg.Module
}

// New 创建供应链模块实例：按库存 → 采购 → 销售 → 生产顺序构造子域并显式注入依赖。
func New(
	mdmSvc mdmapi.Service,
	billSvc billapi.Service,
	impexpReg ...erpimpexp.Registry,
) *Module {
	invMod := inv.New(mdmSvc, billSvc, impexpReg...)
	purMod := pur.New(mdmSvc, billSvc, invMod.API(), impexpReg...)
	salMod := sal.New(mdmSvc, billSvc, invMod.API(), purMod.API(), impexpReg...)
	mfgMod := mfg.New(mdmSvc, billSvc, invMod.API(), purMod.API(), impexpReg...)
	return &Module{inv: invMod, pur: purMod, sal: salMod, mfg: mfgMod}
}

func (m *Module) Name() string { return "scm" }

func (m *Module) DependsOn() []string {
	return []string{"core", "bill", "mdm", "platform"}
}

// SubModules 暴露内部子域，供启动装配校验 DependsOn 与子域外部依赖声明一致。
func (m *Module) SubModules() []boot.Module {
	return []boot.Module{m.inv, m.pur, m.sal, m.mfg}
}

// PurAPI 返回采购子域对外服务接口（供 qms 等外部模块跨模块调用）。
func (m *Module) PurAPI() purapi.Service { return m.pur.API() }

// WithMessageSender 注入消息中心 Sender 并透传给库存子域（用于库存预警场景注册与推送）。
func (m *Module) WithMessageSender(sender msgapi.Sender) *Module {
	m.inv.WithMessageSender(sender)
	return m
}

// Perms 聚合四个业务域的全部权限码（唯一来源仍在各子域 perms.go）。
func (m *Module) Perms() []authz.Perm {
	out := make([]authz.Perm, 0, 160)
	out = append(out, m.inv.Perms()...)
	out = append(out, m.pur.Perms()...)
	out = append(out, m.sal.Perms()...)
	out = append(out, m.mfg.Perms()...)
	return out
}

func (m *Module) Setup(k *boot.Kernel) error {
	for _, sub := range []boot.Module{m.inv, m.pur, m.sal, m.mfg} {
		if err := sub.Setup(k); err != nil {
			return err
		}
	}
	return nil
}

// Schema 汇总四个业务域的表声明，DDL/种子/租户脚本各自维护于 server/modules/scm/{inv,pur,sal,mfg}/sql/。
func (m *Module) Schema() schema.Requirement {
	req := schema.Requirement{
		Module:     "scm",
		SchemaFile: "server/modules/scm/{inv,pur,sal,mfg}/sql/schema.sql",
		SeedFile:   "server/modules/scm/{inv,pur,sal,mfg}/sql/seed.sql",
		TenantFile: "server/modules/scm/{inv,pur,sal,mfg}/sql/tenant.sql",
	}
	for _, sub := range []interface {
		Schema() schema.Requirement
	}{m.inv, m.pur, m.sal, m.mfg} {
		req.Tables = append(req.Tables, sub.Schema().Tables...)
	}
	return req
}

func (m *Module) Routes(r *boot.Router) {
	m.inv.Routes(r)
	m.pur.Routes(r)
	m.sal.Routes(r)
	m.mfg.Routes(r)
}
