-- file 模块菜单与按钮权限种子（可重复执行）
-- UUID 段：00000000-0000-7000-8000-0000000008xx

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  ('00000000-0000-7000-8000-000000000800', '01900000-0000-7000-8000-000000000100', 'file', 'M', '附件管理', 'file.menu', '/file/objects', 'file/objects', 'file:list', 'Folder', 12, true, 1),
  ('00000000-0000-7000-8000-000000000801', '00000000-0000-7000-8000-000000000800', 'file', 'B', '上传附件', '', '', '', 'file:upload', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000802', '00000000-0000-7000-8000-000000000800', 'file', 'B', '删除附件', '', '', '', 'file:remove', '', 2, true, 1)
ON CONFLICT (id) DO NOTHING;
