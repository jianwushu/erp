-- notice 模块菜单、权限与字典种子（可重复执行）

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  ('01900000-0000-7000-8000-000000000200', '01900000-0000-7000-8000-000000000100', 'notice', 'M', '通知公告', 'notice.menu', 'notice', 'notice/index', 'notice:list', 'Bell', 9, true, 1),
  ('01900000-0000-7000-8000-000000000201', '01900000-0000-7000-8000-000000000200', 'notice', 'B', '公告新增', '', '', '', 'notice:add', '', 1, true, 1),
  ('01900000-0000-7000-8000-000000000202', '01900000-0000-7000-8000-000000000200', 'notice', 'B', '公告修改', '', '', '', 'notice:edit', '', 2, true, 1),
  ('01900000-0000-7000-8000-000000000203', '01900000-0000-7000-8000-000000000200', 'notice', 'B', '公告删除', '', '', '', 'notice:remove', '', 3, true, 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES ('01900000-0000-7000-8000-000000000310', '公告类型', 'notice_type', 1, '通知公告模块类型枚举')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('01900000-0000-7000-8000-000000000441', 'notice_type', '通知', '{"en-US":"Notice"}'::jsonb,       'notice',       'primary', 1, 1),
  ('01900000-0000-7000-8000-000000000442', 'notice_type', '公告', '{"en-US":"Announcement"}'::jsonb, 'announcement', 'warning', 2, 1)
ON CONFLICT (id) DO NOTHING;
