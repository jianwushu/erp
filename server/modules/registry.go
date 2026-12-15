package modules

import (
	"base-admin/modules/bill"
	"base-admin/modules/core"
	"base-admin/modules/file"
	"base-admin/modules/impexp"
	"base-admin/modules/mcp"
	"base-admin/modules/mdm"
	"base-admin/modules/message"
	"base-admin/modules/notice"
	"base-admin/modules/scm"
	"base-admin/modules/scheduler"
	"base-admin/modules/tenant"
	"base-admin/modules/workflow"
	"base-admin/pkg/appkit/boot"
)

// All 是唯一的模块装配清单：注册即启用，不存在 enabled 开关配置。
// 新增或移除模块只需在此增删一行并重新编译。
func All() []boot.Module {
	fileMod := file.New()
	impexpMod := impexp.New(fileMod.API())
	msgMod := message.New()
	billMod := bill.New(msgMod.Sender())
	mdmMod := mdm.New(impexpMod.Registry())
	scmMod := scm.New(mdmMod.API(), billMod.API(), msgMod.Sender(), impexpMod.Registry())

	return []boot.Module{
		core.New(),
		notice.New(),
		mcp.New(),
		tenant.New(),
		workflow.New(),
		scheduler.New(),
		msgMod,
		fileMod,
		impexpMod,
		billMod,
		mdmMod,
		scmMod,
		// 后续可选模块：
		// monitor.New(),
	}
}
