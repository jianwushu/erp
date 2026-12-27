package platform

import (
	coreapi "base-admin/modules/core/api"
	api "base-admin/modules/platform/api"
	"base-admin/modules/platform/file"
	"base-admin/modules/platform/impexp"
	"base-admin/modules/platform/message"
	"base-admin/modules/platform/watermark"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/pkg/appkit/schema"
)

// Module 平台能力模块：统一装配通用附件存储（file）、消息通知与推送（message）、
// 通用导入导出引擎（impexp）三个子域。对外仅暴露 platform 一个模块名，
// 子域内部保持独立分包，路由前缀、权限码与表名均与拆分前一致。
type Module struct {
	file      *file.Module
	msg       *message.Module
	impexp    *impexp.Module
	watermark *watermark.Module
}

// Option 控制 platform 内部可选子域的装配（支持按需拆卸 message / watermark 子域而不影响其他模块）。
type Option func(*options)

type options struct {
	disableMessage   bool
	disableWatermark bool
}

// WithoutMessage 拆卸 message 消息子域：卸载其路由/权限/表检查，Sender() 自动返回 NoopSender。
func WithoutMessage() Option {
	return func(o *options) { o.disableMessage = true }
}

// WithoutWatermark 拆卸 watermark 水印子域：卸载其路由/权限/表检查。
func WithoutWatermark() Option {
	return func(o *options) { o.disableWatermark = true }
}

// New 创建平台能力模块实例，并完成子域之间的依赖装配（impexp 依赖 file 持久化附件，
// message 通过 core/api.UserDirectory 查询角色成员与外部推送身份，可选依赖 file 读取附件）。
func New(coreAPI coreapi.UserDirectory, opts ...Option) *Module {
	var cfg options
	for _, fn := range opts {
		if fn != nil {
			fn(&cfg)
		}
	}
	fileMod := file.New(coreAPI)
	var msgMod *message.Module
	if !cfg.disableMessage {
		msgMod = message.New(coreAPI, fileMod.API())
	}
	impexpMod := impexp.New(fileMod.API())
	var wmMod *watermark.Module
	if !cfg.disableWatermark {
		wmMod = watermark.New()
	}
	return &Module{
		file:      fileMod,
		msg:       msgMod,
		impexp:    impexpMod,
		watermark: wmMod,
	}
}

func (m *Module) Name() string { return "platform" }

func (m *Module) DependsOn() []string { return []string{"core"} }

// SubModules 暴露内部子域，供启动装配校验 DependsOn 与子域外部依赖声明一致。
func (m *Module) SubModules() []boot.Module {
	subs := []boot.Module{m.file}
	if m.msg != nil {
		subs = append(subs, m.msg)
	}
	subs = append(subs, m.impexp)
	if m.watermark != nil {
		subs = append(subs, m.watermark)
	}
	return subs
}

// FileAPI 暴露附件服务契约，供其他模块在装配阶段注入依赖。
func (m *Module) FileAPI() api.Service { return m.file.API() }

// Sender 暴露消息发送契约，供其他模块在装配阶段注入依赖。
// 当 message 子域被拆卸（WithoutMessage）时返回 api.NoopSender，业务模块零侵入。
func (m *Module) Sender() api.Sender {
	if m.msg == nil {
		return api.NoopSender{}
	}
	return m.msg.Sender()
}

// Registry 暴露导入导出提供者注册中心，供业务模块注册自己的 Provider。
func (m *Module) Registry() erpimpexp.Registry { return m.impexp.Registry() }

// Perms 聚合各子域声明的权限码（唯一来源仍在各子域 perms.go）。
func (m *Module) Perms() []authz.Perm {
	out := make([]authz.Perm, 0, 10)
	out = append(out, m.file.Perms()...)
	if m.msg != nil {
		out = append(out, m.msg.Perms()...)
	}
	out = append(out, m.impexp.Perms()...)
	if m.watermark != nil {
		out = append(out, m.watermark.Perms()...)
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

// Schema 汇总已装配子域的表声明，DDL/种子/租户脚本合并于 server/modules/platform/sql/。
func (m *Module) Schema() schema.Requirement {
	req := schema.Requirement{
		Module:     "platform",
		SchemaFile: "server/modules/platform/sql/schema.sql",
		SeedFile:   "server/modules/platform/sql/seed.sql",
		TenantFile: "server/modules/platform/sql/tenant.sql",
	}
	subs := []interface{ Schema() schema.Requirement }{m.file}
	if m.msg != nil {
		subs = append(subs, m.msg)
	}
	subs = append(subs, m.impexp)
	if m.watermark != nil {
		subs = append(subs, m.watermark)
	}
	for _, sub := range subs {
		req.Tables = append(req.Tables, sub.Schema().Tables...)
	}
	return req
}

func (m *Module) Routes(r *boot.Router) {
	m.file.Routes(r)
	if m.msg != nil {
		m.msg.Routes(r)
	}
	m.impexp.Routes(r)
	if m.watermark != nil {
		m.watermark.Routes(r)
	}
}
