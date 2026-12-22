-- =============================================================================
-- tenant 模块种子数据（幂等可重复执行，ON CONFLICT DO NOTHING）
-- =============================================================================

-- 1. 内置平台租户（固定 ID，不可删除/停用）
INSERT INTO sys_tenant (id, code, name, domain, status, remark)
VALUES (
  '00000000-0000-7000-8000-000000000001',
  'platform',
  '平台租户',
  '',
  1,
  '系统内置平台管理租户'
)
ON CONFLICT (id) DO NOTHING;

-- 2. 租户管理菜单与按钮权限（仅平台租户可见，与 tenant/perms.go 严格一致）
INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：租户管理
  ('00000000-0000-7000-8000-000000000400', NULL, 'tenant', 'D', '租户管理', 'tenant.menu.root', '/tenant', '', '', 'OfficeBuilding', 130, true, 1),

  -- 租户列表
  ('00000000-0000-7000-8000-000000000410', '00000000-0000-7000-8000-000000000400', 'tenant', 'M', '租户列表', 'tenant.menu.list', 'list', 'tenant/list', 'tenant:list', 'Suitcase', 1, true, 1),
  ('00000000-0000-7000-8000-000000000411', '00000000-0000-7000-8000-000000000410', 'tenant', 'B', '租户新增', '', '', '', 'tenant:add', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000412', '00000000-0000-7000-8000-000000000410', 'tenant', 'B', '租户修改', '', '', '', 'tenant:edit', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000413', '00000000-0000-7000-8000-000000000410', 'tenant', 'B', '租户删除', '', '', '', 'tenant:remove', '', 3, true, 1),

  -- 租户套餐
  ('00000000-0000-7000-8000-000000000420', '00000000-0000-7000-8000-000000000400', 'tenant', 'M', '租户套餐', 'tenant.menu.package', 'package', 'tenant/package', 'tenant:package:list', 'Box', 2, true, 1),
  ('00000000-0000-7000-8000-000000000421', '00000000-0000-7000-8000-000000000420', 'tenant', 'B', '套餐新增', '', '', '', 'tenant:package:add', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000422', '00000000-0000-7000-8000-000000000420', 'tenant', 'B', '套餐修改', '', '', '', 'tenant:package:edit', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000423', '00000000-0000-7000-8000-000000000420', 'tenant', 'B', '套餐删除', '', '', '', 'tenant:package:remove', '', 3, true, 1)
ON CONFLICT (id) DO NOTHING;

UPDATE sys_menu SET sort = 130, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000000400' AND deleted_at IS NULL;
