package service

import (
	"context"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// InitTenant 新建租户时初始化 core 基础数据（根部门、内置角色、租户管理员账号、系统默认参数）。
// 调用方已处于新租户的 RLS 事务上下文中，所有写入自动带入 tenant_id。
func (s *Service) InitTenant(ctx context.Context, _ uuid.UUID, adminPassword string) error {
	db := pgdb.DB(ctx)

	if strings.TrimSpace(adminPassword) == "" {
		adminPassword = "Admin@123"
	}
	pwdHash, err := auth.HashPassword(adminPassword)
	if err != nil {
		return err
	}

	// 1. 根部门
	rootDept := &model.SysDept{
		Name:   "总公司",
		Sort:   1,
		Leader: "管理员",
		Status: 1,
	}
	if err := db.Create(rootDept).Error; err != nil {
		return err
	}

	// 2. 内置角色（租户管理员 + 普通用户）
	adminRole := &model.SysRole{
		Name:      "超级管理员",
		Code:      coreapi.RoleCodeSuperAdmin,
		Sort:      1,
		DataScope: authz.ScopeAll,
		Status:    1,
		IsBuiltin: true,
		Remark:    "租户内置管理员角色",
	}
	userRole := &model.SysRole{
		Name:      "基础用户",
		Code:      "user",
		Sort:      2,
		DataScope: authz.ScopeSelfOnly,
		Status:    1,
		IsBuiltin: false,
		Remark:    "默认基础用户角色（含工作流个人审批与站内消息，支持多角色叠加）",
	}
	if err := db.Create(adminRole).Error; err != nil {
		return err
	}
	if err := db.Create(userRole).Error; err != nil {
		return err
	}

	// 为新租户的基础用户角色默认授予工作流个人审批、站内消息与工作台基础查看权限（若对应模块菜单存在）
	var baseMenuIDs []uuid.UUID
	baseMenuUUIDs := []string{
		"00000000-0000-7000-8000-000000000500", // 审批中心目录
		"00000000-0000-7000-8000-000000000501", // 发起申请
		"00000000-0000-7000-8000-000000000502", // 我的审批
		"00000000-0000-7000-8000-000000000509", // 填写申请（隐藏路由）
		"00000000-0000-7000-8000-00000000050a", // 审批单详情（隐藏路由）
		"00000000-0000-7000-8000-000000000510", // 审批处理
		"00000000-0000-7000-8000-000000000511", // 撤回申请
		"00000000-0000-7000-8000-000000000512", // 催办申请
		"00000000-0000-7000-8000-000000000513", // 审批代理
		"00000000-0000-7000-8000-000000000700", // 消息中心目录
		"00000000-0000-7000-8000-000000000701", // 站内消息
		"00000000-0000-7000-8000-000000001080", // 工作台目录
		"00000000-0000-7000-8000-000000001081", // 供应链驾驶舱
		"00000000-0000-7000-8000-000000001088", // 单据通用能力分组
		"00000000-0000-7000-8000-000000001084", // 单据全链路追溯
		"00000000-0000-7000-8000-000000001062", // 单据动作日志查询
	}
	if err := db.Model(&model.SysMenu{}).Where("id IN ?", baseMenuUUIDs).Pluck("id", &baseMenuIDs).Error; err != nil {
		return err
	}
	for _, mid := range baseMenuIDs {
		if err := db.Create(&model.SysRoleMenu{RoleID: userRole.ID, MenuID: mid}).Error; err != nil {
			return err
		}
	}

	// 3. 租户管理员账号
	deptID := rootDept.ID
	adminUser := &model.SysUser{
		DeptID:       &deptID,
		Username:     "admin",
		PasswordHash: pwdHash,
		Nickname:     "管理员",
		Gender:       "unknown",
		Status:       1,
		TokenVersion: 1,
		Remark:       "租户初始化管理员（请首次登录后修改密码）",
	}
	if err := db.Create(adminUser).Error; err != nil {
		return err
	}
	if err := db.Create(&model.SysUserRole{UserID: adminUser.ID, RoleID: adminRole.ID}).Error; err != nil {
		return err
	}

	// 4. 默认内置参数
	configs := []model.SysConfig{
		{Name: "登录验证码开关", Key: "sys.captcha.enabled", Value: "true", IsBuiltin: true, Remark: "true开启 false关闭"},
		{Name: "新用户初始密码", Key: "sys.user.initPassword", Value: "Admin@123", IsBuiltin: true, Remark: "新增用户或重置密码未填写时使用"},
		{Name: "登录最大失败次数", Key: "sys.login.maxRetry", Value: "5", IsBuiltin: true, Remark: "连续失败达到此次数将锁定账号"},
		{Name: "账号锁定时长(分)", Key: "sys.login.lockMinutes", Value: "15", IsBuiltin: true, Remark: "登录失败锁定分钟数"},
		{Name: "系统标题", Key: "sys.site.title", Value: "", IsBuiltin: true, Remark: "留空时使用前端默认标题"},
		{Name: "系统副标题", Key: "sys.site.subtitle", Value: "", IsBuiltin: true, Remark: "登录页副标题，留空使用默认值"},
		{Name: "系统Logo地址", Key: "sys.site.logo", Value: "", IsBuiltin: true, Remark: "支持 http(s) 或站内路径，留空显示默认图标"},
		{Name: "默认主题主色", Key: "sys.site.primaryColor", Value: "#409eff", IsBuiltin: true, Remark: "HEX 颜色值，如 #409eff / #2563eb / #10b981"},
		{Name: "默认侧边栏风格", Key: "sys.site.sidebarTheme", Value: "dark", IsBuiltin: true, Remark: "dark(深色) / obsidian(暗夜) / light(浅色)"},
	}
	for i := range configs {
		if err := db.Create(&configs[i]).Error; err != nil {
			return err
		}
	}
	return nil
}
