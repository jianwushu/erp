-- core 模块基础种子数据（可重复执行，不覆盖已有基础角色与账号）
-- 基础种子只维护系统必需的内置角色（super_admin / admin）与默认基础用户角色（user）；
-- 演示组织、业务角色、演示账号、审批流与演示物料等由 scripts/demo_seed/sql/01~03 单独导入。
-- 默认内置超级管理员：super_admin / Admin@123（内置最高权限，不可删除、不可修改）
-- 默认普通管理员：admin / Admin@123（RBAC 角色 admin 控制）

-- 1. 根部门
INSERT INTO sys_dept (id, parent_id, ancestors, name, sort, leader, status)
VALUES ('01900000-0000-7000-8000-000000000001', NULL, '{}', '总公司', 1, '管理员', 1)
ON CONFLICT DO NOTHING;

-- 2. 基础角色（super_admin 不可删除/不可修改、拥有最高权限；admin 受 RBAC 菜单与权限控制；user 为默认基础用户角色）
-- ON CONFLICT DO NOTHING（不指定目标）同时兼容主键冲突与 code 唯一索引冲突，便于旧库重复执行
INSERT INTO sys_role (id, name, code, sort, data_scope, status, is_builtin, remark)
VALUES
  ('01900000-0000-7000-8000-000000000010', '超级管理员', 'super_admin', 1, 1, 1, true,  '系统内置超级管理员角色（拥有最高权限，不可删除、不可修改）'),
  ('01900000-0000-7000-8000-000000000012', '管理员',     'admin',       2, 1, 1, false, '普通管理员角色（受 RBAC 菜单与权限控制）'),
  ('01900000-0000-7000-8000-000000000011', '基础用户',   'user',        3, 5, 1, false, '默认基础用户角色（含工作流个人审批与站内消息，支持多角色叠加）')
ON CONFLICT DO NOTHING;

-- 3. 默认超级管理员与普通管理员账号（密码均为 Admin@123，bcrypt cost=10）
-- 仅在用户名不存在时插入，避免旧库已存在同名账号时触发唯一索引冲突，也不会覆盖已有账号
INSERT INTO sys_user (id, dept_id, username, password_hash, nickname, status, token_version, remark)
SELECT '01900000-0000-7000-8000-000000000020', '01900000-0000-7000-8000-000000000001',
       'super_admin', '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa',
       '超级管理员', 1, 1, '系统内置超级管理员（请首次登录后修改密码）'
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE username = 'super_admin' AND deleted_at IS NULL)
ON CONFLICT DO NOTHING;

INSERT INTO sys_user (id, dept_id, username, password_hash, nickname, status, token_version, remark)
SELECT '01900000-0000-7000-8000-000000000021', '01900000-0000-7000-8000-000000000001',
       'admin', '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa',
       '管理员', 1, 1, '普通管理员账号（受 RBAC 角色 admin 控制，请首次登录后修改密码）'
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE username = 'admin' AND deleted_at IS NULL)
ON CONFLICT DO NOTHING;

-- 按用户名与角色 code 关联，兼容旧库角色/账号 ID 与当前固定 ID 不一致的情况
INSERT INTO sys_user_role (user_id, role_id)
SELECT u.id, r.id
FROM sys_user u
JOIN sys_role r ON r.deleted_at IS NULL
WHERE u.deleted_at IS NULL
  AND ((u.username = 'super_admin' AND r.code = 'super_admin')
    OR (u.username = 'admin' AND r.code = 'admin'))
ON CONFLICT DO NOTHING;

-- 4. 系统管理菜单与按钮权限（与 core/perms.go 严格一致）
INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：系统管理
  ('01900000-0000-7000-8000-000000000100', NULL, 'core', 'D', '系统管理', 'system.menu.root', '/system', '', '', 'Setting', 140, true, 1),

  -- 用户管理
  ('01900000-0000-7000-8000-000000000110', '01900000-0000-7000-8000-000000000100', 'core', 'M', '用户管理', 'system.menu.user', 'user', 'system/user', 'system:user:list', 'User', 1, true, 1),
  ('01900000-0000-7000-8000-000000000111', '01900000-0000-7000-8000-000000000110', 'core', 'B', '用户新增', '', '', '', 'system:user:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000112', '01900000-0000-7000-8000-000000000110', 'core', 'B', '用户修改', '', '', '', 'system:user:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000113', '01900000-0000-7000-8000-000000000110', 'core', 'B', '用户删除', '', '', '', 'system:user:remove', '', 3, true, 1),
  ('01900000-0000-7000-8000-000000000114', '01900000-0000-7000-8000-000000000110', 'core', 'B', '重置密码', '', '', '', 'system:user:resetPwd', '', 4, true, 1),

  -- 角色管理
  ('01900000-0000-7000-8000-000000000120', '01900000-0000-7000-8000-000000000100', 'core', 'M', '角色管理', 'system.menu.role', 'role', 'system/role', 'system:role:list', 'UserFilled', 2, true, 1),
  ('01900000-0000-7000-8000-000000000121', '01900000-0000-7000-8000-000000000120', 'core', 'B', '角色新增', '', '', '', 'system:role:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000122', '01900000-0000-7000-8000-000000000120', 'core', 'B', '角色修改', '', '', '', 'system:role:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000123', '01900000-0000-7000-8000-000000000120', 'core', 'B', '角色删除', '', '', '', 'system:role:remove', '', 3, true, 1),

  -- 菜单管理
  ('01900000-0000-7000-8000-000000000130', '01900000-0000-7000-8000-000000000100', 'core', 'M', '菜单管理', 'system.menu.menu', 'menu', 'system/menu', 'system:menu:list', 'Menu', 3, true, 1),
  ('01900000-0000-7000-8000-000000000131', '01900000-0000-7000-8000-000000000130', 'core', 'B', '菜单新增', '', '', '', 'system:menu:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000132', '01900000-0000-7000-8000-000000000130', 'core', 'B', '菜单修改', '', '', '', 'system:menu:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000133', '01900000-0000-7000-8000-000000000130', 'core', 'B', '菜单删除', '', '', '', 'system:menu:remove', '', 3, true, 1),

  -- 部门管理
  ('01900000-0000-7000-8000-000000000140', '01900000-0000-7000-8000-000000000100', 'core', 'M', '部门管理', 'system.menu.dept', 'dept', 'system/dept', 'system:dept:list', 'OfficeBuilding', 4, true, 1),
  ('01900000-0000-7000-8000-000000000141', '01900000-0000-7000-8000-000000000140', 'core', 'B', '部门新增', '', '', '', 'system:dept:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000142', '01900000-0000-7000-8000-000000000140', 'core', 'B', '部门修改', '', '', '', 'system:dept:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000143', '01900000-0000-7000-8000-000000000140', 'core', 'B', '部门删除', '', '', '', 'system:dept:remove', '', 3, true, 1),

  -- 字典管理
  ('01900000-0000-7000-8000-000000000150', '01900000-0000-7000-8000-000000000100', 'core', 'M', '字典管理', 'system.menu.dict', 'dict', 'system/dict', 'system:dict:list', 'Collection', 5, true, 1),
  ('01900000-0000-7000-8000-000000000151', '01900000-0000-7000-8000-000000000150', 'core', 'B', '字典新增', '', '', '', 'system:dict:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000152', '01900000-0000-7000-8000-000000000150', 'core', 'B', '字典修改', '', '', '', 'system:dict:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000153', '01900000-0000-7000-8000-000000000150', 'core', 'B', '字典删除', '', '', '', 'system:dict:remove', '', 3, true, 1),

  -- 参数设置
  ('01900000-0000-7000-8000-000000000160', '01900000-0000-7000-8000-000000000100', 'core', 'M', '参数设置', 'system.menu.config', 'config', 'system/config', 'system:config:list', 'Tools', 6, true, 1),
  ('01900000-0000-7000-8000-000000000161', '01900000-0000-7000-8000-000000000160', 'core', 'B', '参数新增', '', '', '', 'system:config:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000162', '01900000-0000-7000-8000-000000000160', 'core', 'B', '参数修改', '', '', '', 'system:config:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000163', '01900000-0000-7000-8000-000000000160', 'core', 'B', '参数删除', '', '', '', 'system:config:remove', '', 3, true, 1),

  -- 在线用户
  ('01900000-0000-7000-8000-000000000170', '01900000-0000-7000-8000-000000000100', 'core', 'M', '在线用户', 'system.menu.online', 'online', 'system/online', 'system:online:list', 'Connection', 7, true, 1),
  ('01900000-0000-7000-8000-000000000171', '01900000-0000-7000-8000-000000000170', 'core', 'B', '强退用户', '', '', '', 'system:online:forceLogout', '', 1, true, 1),

  -- 日志管理（含登录日志 + 操作日志 Tab）
  ('01900000-0000-7000-8000-000000000180', '01900000-0000-7000-8000-000000000100', 'core', 'M', '日志管理', 'system.menu.log', 'log', 'system/log', 'system:log:list', 'Document', 8, true, 1)
ON CONFLICT (id) DO NOTHING;

UPDATE sys_menu SET sort = 140, updated_at = NOW() WHERE id = '01900000-0000-7000-8000-000000000100' AND deleted_at IS NULL;

-- 5. 默认字典
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('01900000-0000-7000-8000-000000000301', '通用状态', 'sys_common_status', 1, '1正常 0停用'),
  ('01900000-0000-7000-8000-000000000302', '用户性别', 'sys_user_gender',   1, '用户性别枚举'),
  ('01900000-0000-7000-8000-000000000303', '操作类型', 'sys_oper_type',     1, '操作日志类型'),
  ('01900000-0000-7000-8000-000000000304', '数据范围', 'sys_data_scope',    1, '角色数据权限范围')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('01900000-0000-7000-8000-000000000401', 'sys_common_status', '正常', '{"en-US":"Enabled"}'::jsonb,  '1', 'success', 1, 1),
  ('01900000-0000-7000-8000-000000000402', 'sys_common_status', '停用', '{"en-US":"Disabled"}'::jsonb, '0', 'danger',  2, 1),

  ('01900000-0000-7000-8000-000000000411', 'sys_user_gender', '男',   '{"en-US":"Male"}'::jsonb,    'male',    'primary', 1, 1),
  ('01900000-0000-7000-8000-000000000412', 'sys_user_gender', '女',   '{"en-US":"Female"}'::jsonb,  'female',  'danger',  2, 1),
  ('01900000-0000-7000-8000-000000000413', 'sys_user_gender', '未知', '{"en-US":"Unknown"}'::jsonb, 'unknown', 'info',    3, 1),

  ('01900000-0000-7000-8000-000000000421', 'sys_oper_type', '新增', '{"en-US":"Create"}'::jsonb, 'create', 'success', 1, 1),
  ('01900000-0000-7000-8000-000000000422', 'sys_oper_type', '修改', '{"en-US":"Update"}'::jsonb, 'update', 'warning', 2, 1),
  ('01900000-0000-7000-8000-000000000423', 'sys_oper_type', '删除', '{"en-US":"Delete"}'::jsonb, 'delete', 'danger',  3, 1),
  ('01900000-0000-7000-8000-000000000424', 'sys_oper_type', '强退', '{"en-US":"Force"}'::jsonb,  'force',  'danger',  4, 1),
  ('01900000-0000-7000-8000-000000000425', 'sys_oper_type', '导出', '{"en-US":"Export"}'::jsonb, 'export', 'info',    5, 1),
  ('01900000-0000-7000-8000-000000000426', 'sys_oper_type', '其他', '{"en-US":"Other"}'::jsonb,  'other',  'info',    6, 1),

  ('01900000-0000-7000-8000-000000000431', 'sys_data_scope', '全部数据',     '{"en-US":"All Data"}'::jsonb,       '1', 'danger',  1, 1),
  ('01900000-0000-7000-8000-000000000432', 'sys_data_scope', '自定义部门',   '{"en-US":"Custom Depts"}'::jsonb,   '2', 'warning', 2, 1),
  ('01900000-0000-7000-8000-000000000433', 'sys_data_scope', '本部门数据',   '{"en-US":"Own Dept"}'::jsonb,       '3', 'primary', 3, 1),
  ('01900000-0000-7000-8000-000000000434', 'sys_data_scope', '本部门及以下', '{"en-US":"Dept & Sub"}'::jsonb,     '4', 'success', 4, 1),
  ('01900000-0000-7000-8000-000000000435', 'sys_data_scope', '仅本人数据',   '{"en-US":"Self Only"}'::jsonb,      '5', 'info',    5, 1)
ON CONFLICT (id) DO NOTHING;

-- 6. 系统内置参数
INSERT INTO sys_config (id, name, key, value, is_builtin, remark)
VALUES
  ('01900000-0000-7000-8000-000000000501', '登录验证码开关',   'sys.captcha.enabled',   'true',      true, 'true开启 false关闭'),
  ('01900000-0000-7000-8000-000000000502', '新用户初始密码',   'sys.user.initPassword', 'Admin@123', true, '新增用户或重置密码未填写时使用'),
  ('01900000-0000-7000-8000-000000000503', '登录最大失败次数', 'sys.login.maxRetry',    '5',         true, '连续失败达到此次数将锁定账号'),
  ('01900000-0000-7000-8000-000000000504', '账号锁定时长(分)', 'sys.login.lockMinutes', '15',        true, '登录失败锁定分钟数'),
  ('01900000-0000-7000-8000-000000000505', '系统标题',         'sys.site.title',        '',          true, '留空时使用前端默认标题'),
  ('01900000-0000-7000-8000-000000000506', '系统副标题',       'sys.site.subtitle',     '',          true, '登录页副标题，留空使用默认值'),
  ('01900000-0000-7000-8000-000000000507', '系统Logo地址',     'sys.site.logo',         '',          true, '支持 http(s) 或站内路径，留空显示默认图标'),
  ('01900000-0000-7000-8000-000000000508', '默认主题主色',     'sys.site.primaryColor', '#409eff',   true, 'HEX 颜色值，如 #409eff / #2563eb / #10b981'),
  ('01900000-0000-7000-8000-000000000509', '默认侧边栏风格',   'sys.site.sidebarTheme', 'dark',      true, 'dark(深色) / obsidian(暗夜) / light(浅色)')
ON CONFLICT (id) DO NOTHING;

-- 7. 通知公告（原 notice 模块并入 core，模块列统一为 core，i18n_key 使用 system 命名空间）
-- 已部署环境迁移旧菜单：module notice -> core，i18n_key notice.menu -> system.notice.menu
UPDATE sys_menu
SET i18n_key = 'system.notice.menu'
WHERE module = 'notice' AND i18n_key = 'notice.menu';

UPDATE sys_menu
SET module = 'core'
WHERE module = 'notice';

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  ('01900000-0000-7000-8000-000000000200', '01900000-0000-7000-8000-000000000100', 'core', 'M', '通知公告', 'system.notice.menu', 'notice', 'notice/index', 'notice:list', 'Bell', 9, true, 1),
  ('01900000-0000-7000-8000-000000000201', '01900000-0000-7000-8000-000000000200', 'core', 'B', '公告新增', '', '', '', 'notice:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000202', '01900000-0000-7000-8000-000000000200', 'core', 'B', '公告修改', '', '', '', 'notice:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000203', '01900000-0000-7000-8000-000000000200', 'core', 'B', '公告删除', '', '', '', 'notice:remove', '', 3, true, 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES ('01900000-0000-7000-8000-000000000310', '公告类型', 'notice_type', 1, '通知公告模块类型枚举')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('01900000-0000-7000-8000-000000000441', 'notice_type', '通知', '{"en-US":"Notice"}'::jsonb,       'notice',       'primary', 1, 1),
  ('01900000-0000-7000-8000-000000000442', 'notice_type', '公告', '{"en-US":"Announcement"}'::jsonb, 'announcement', 'warning', 2, 1)
ON CONFLICT (id) DO NOTHING;
