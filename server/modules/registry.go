package modules

import (
	"base-admin/modules/bill"
	"base-admin/modules/core"
	"base-admin/modules/mcp"
	"base-admin/modules/mdm"
	"base-admin/modules/platform"
	"base-admin/modules/qms"
	"base-admin/modules/scheduler"
	"base-admin/modules/scm"
	"base-admin/modules/tenant"
	"base-admin/modules/workflow"
	"base-admin/pkg/appkit/boot"
)

// All 是唯一的模块装配清单：注册即启用，不存在 enabled 开关配置。
// 新增或移除模块只需在此增删一行并重新编译。
// platform 统一承载通用附件（file）、消息通知与推送（message）、导入导出引擎（impexp）；
// 通知公告（notice）已并入 core。
func All() []boot.Module {
	coreMod := core.New()
	platformMod := platform.New(coreMod.API())
	billMod := bill.New().WithFileService(platformMod.FileAPI())
	mdmMod := mdm.New(platformMod.Registry()).WithFileService(platformMod.FileAPI())
	scmMod := scm.New(mdmMod.API(), billMod.API(), platformMod.Registry()).WithMessageSender(platformMod.Sender())
	qmsMod := qms.New(mdmMod.API(), scmMod.PurAPI())

	return []boot.Module{
		coreMod,
		platformMod,
		mcp.New(coreMod.API()),
		tenant.New(coreMod.API()).WithAuthAPI(coreMod.AuthAPI()),
		workflow.New(coreMod.OrgAPI(), platformMod.Sender(), platformMod.FileAPI()),
		scheduler.New(coreMod.API()),
		billMod,
		mdmMod,
		scmMod,
		qmsMod,
		// 后续可选模块：
		// monitor.New(),
	}
}
