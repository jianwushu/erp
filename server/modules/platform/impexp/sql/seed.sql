-- impexp 模块菜单、权限与字典种子（可重复执行，UUID 段：00000000-0000-7000-8000-0000000009xx）

-- 已下线「导入导出」独立页面：导入导出改为各业务页面内的工具入口，后续并入 core 作为工具
DELETE FROM sys_role_menu WHERE menu_id = '00000000-0000-7000-8000-000000000900';
DELETE FROM sys_menu WHERE id = '00000000-0000-7000-8000-000000000900';

INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000000910', '导入导出任务类型', 'impexp_job_type',   1, '导入导出引擎任务类型枚举'),
  ('00000000-0000-7000-8000-000000000911', '导入导出任务状态', 'impexp_job_status', 1, '导入导出引擎任务状态枚举')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000000921', 'impexp_job_type', '导入', '{"en-US":"Import"}'::jsonb, 'import', 'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000922', 'impexp_job_type', '导出', '{"en-US":"Export"}'::jsonb, 'export', 'success', 2, 1),

  ('00000000-0000-7000-8000-000000000931', 'impexp_job_status', '排队中',   '{"en-US":"Queued"}'::jsonb,         'queued',         'info',    1, 1),
  ('00000000-0000-7000-8000-000000000932', 'impexp_job_status', '执行中',   '{"en-US":"Running"}'::jsonb,        'running',        'warning', 2, 1),
  ('00000000-0000-7000-8000-000000000933', 'impexp_job_status', '成功',     '{"en-US":"Success"}'::jsonb,        'success',        'success', 3, 1),
  ('00000000-0000-7000-8000-000000000934', 'impexp_job_status', '部分失败', '{"en-US":"Partial Failed"}'::jsonb, 'partial_failed', 'warning', 4, 1),
  ('00000000-0000-7000-8000-000000000935', 'impexp_job_status', '失败',     '{"en-US":"Failed"}'::jsonb,         'failed',         'danger',  5, 1)
ON CONFLICT (id) DO NOTHING;
