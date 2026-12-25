-- scheduler 模块菜单、权限与字典种子（可重复执行）
-- UUID 段严格使用 00000000-0000-7000-8000-0000000006xx

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：定时任务
  ('00000000-0000-7000-8000-000000000600', NULL, 'scheduler', 'D', '定时任务', 'scheduler.menu.root', '/scheduler', '', '', 'Timer', 90, true, 1),

  -- 任务管理
  ('00000000-0000-7000-8000-000000000601', '00000000-0000-7000-8000-000000000600', 'scheduler', 'M', '任务管理', 'scheduler.menu.jobs', 'jobs', 'scheduler/jobs', 'scheduler:job:list', 'Clock', 1, true, 1),
  ('00000000-0000-7000-8000-000000000602', '00000000-0000-7000-8000-000000000601', 'scheduler', 'B', '任务修改', '', '', '', 'scheduler:job:edit', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000603', '00000000-0000-7000-8000-000000000601', 'scheduler', 'B', '立即执行', '', '', '', 'scheduler:job:run', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000605', '00000000-0000-7000-8000-000000000601', 'scheduler', 'B', '任务新增', '', '', '', 'scheduler:job:create', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000000606', '00000000-0000-7000-8000-000000000601', 'scheduler', 'B', '同步默认任务', '', '', '', 'scheduler:job:sync', '', 4, true, 1),
  ('00000000-0000-7000-8000-000000000607', '00000000-0000-7000-8000-000000000601', 'scheduler', 'B', '任务删除', '', '', '', 'scheduler:job:remove', '', 5, true, 1),

  -- 执行日志
  ('00000000-0000-7000-8000-000000000604', '00000000-0000-7000-8000-000000000600', 'scheduler', 'M', '执行日志', 'scheduler.menu.logs', 'logs', 'scheduler/logs', 'scheduler:log:list', 'Document', 2, true, 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000000610', '任务执行状态', 'job_run_status',   1, '定时任务执行结果状态'),
  ('00000000-0000-7000-8000-000000000611', '任务触发方式', 'job_trigger_type', 1, '定时任务触发来源')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000000621', 'job_run_status', '执行中', '{"en-US":"Running"}'::jsonb, 'running', 'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000622', 'job_run_status', '成功',   '{"en-US":"Success"}'::jsonb, 'success', 'success', 2, 1),
  ('00000000-0000-7000-8000-000000000623', 'job_run_status', '失败',   '{"en-US":"Failed"}'::jsonb,  'failed',  'danger',  3, 1),
  ('00000000-0000-7000-8000-000000000624', 'job_run_status', '跳过',   '{"en-US":"Skipped"}'::jsonb, 'skipped', 'info',    4, 1),
  ('00000000-0000-7000-8000-000000000625', 'job_run_status', '超时',   '{"en-US":"Timeout"}'::jsonb, 'timeout', 'warning', 5, 1),

  ('00000000-0000-7000-8000-000000000631', 'job_trigger_type', '定时触发', '{"en-US":"Cron"}'::jsonb,   'cron',   'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000632', 'job_trigger_type', '手动触发', '{"en-US":"Manual"}'::jsonb, 'manual', 'warning', 2, 1)
ON CONFLICT (id) DO NOTHING;
