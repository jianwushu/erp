-- platform 模块菜单、权限与字典种子（可重复执行）
-- 包含 file / message / impexp 三个子域；原独立模块已并入 platform，模块列统一为 platform
-- UUID 段：file 00000000-0000-7000-8000-0000000008xx，message 00000000-0000-7000-8000-0000000007xx，impexp 00000000-0000-7000-8000-0000000009xx

-- 1. 历史数据迁移：已部署环境中旧菜单的 module 与 i18n_key 仍为 file/message，需同步为 platform
UPDATE sys_menu
SET i18n_key = 'platform.' || i18n_key
WHERE module IN ('file', 'message')
  AND i18n_key <> ''
  AND i18n_key NOT LIKE 'platform.%';

UPDATE sys_menu
SET module = 'platform'
WHERE module IN ('file', 'message');

-- 2. 菜单（file & watermark，仅管理员可见，挂在「系统管理」下）
INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  ('00000000-0000-7000-8000-000000000800', '01900000-0000-7000-8000-000000000100', 'platform', 'M', '附件管理', 'platform.file.menu', 'file/objects', 'file/objects', 'file:list', 'Folder', 10, true, 1),
  ('00000000-0000-7000-8000-000000000801', '00000000-0000-7000-8000-000000000800', 'platform', 'B', '上传附件', '', '', '', 'file:upload', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000802', '00000000-0000-7000-8000-000000000800', 'platform', 'B', '删除附件', '', '', '', 'file:remove', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000810', '01900000-0000-7000-8000-000000000100', 'platform', 'M', '水印配置', 'platform.watermark.menu', 'watermark/config', 'watermark/config', 'watermark:config:view', 'Stamp', 11, true, 1),
  ('00000000-0000-7000-8000-000000000811', '00000000-0000-7000-8000-000000000810', 'platform', 'B', '修改水印配置', '', '', '', 'watermark:config:edit', '', 1, true, 1)
ON CONFLICT (id) DO NOTHING;

-- 3. 菜单（message）
INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  ('00000000-0000-7000-8000-000000000700', NULL,                                   'platform', 'D', '消息中心', 'platform.message.menu.root',     '/message', '',                 '',                      'Message',  100, true, 1),
  ('00000000-0000-7000-8000-000000000701', '00000000-0000-7000-8000-000000000700', 'platform', 'M', '站内消息', 'platform.message.menu.inbox',    'inbox',    'message/inbox',    'message:inbox:list',    'Bell',       1, true, 1),
  ('00000000-0000-7000-8000-000000000702', '00000000-0000-7000-8000-000000000700', 'platform', 'M', '推送渠道', 'platform.message.menu.channels', 'channels', 'message/channels', 'message:channel:list',  'Promotion',  2, true, 1),
  ('00000000-0000-7000-8000-000000000703', '00000000-0000-7000-8000-000000000702', 'platform', 'B', '推送渠道管理', '',                   '',         '',                 'message:channel:manage', '',         1, true, 1)
ON CONFLICT (id) DO NOTHING;

-- 存量库幂等修正
UPDATE sys_menu SET path = 'file/objects', sort = 10, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000000800' AND deleted_at IS NULL;
UPDATE sys_menu SET sort = 100, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000000700' AND deleted_at IS NULL;

-- 为平台内置「基础用户 (user)」默认授予站内消息收件箱（不包含附件管理与推送渠道）
INSERT INTO sys_role_menu (role_id, menu_id)
SELECT '01900000-0000-7000-8000-000000000011'::uuid, m.id
FROM sys_menu m
WHERE m.id IN ('00000000-0000-7000-8000-000000000700', '00000000-0000-7000-8000-000000000701')
  AND EXISTS (SELECT 1 FROM sys_role WHERE id = '01900000-0000-7000-8000-000000000011')
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 4. impexp：已下线独立「导入导出」页面，清理旧菜单与角色授权
DELETE FROM sys_role_menu WHERE menu_id = '00000000-0000-7000-8000-000000000900';
DELETE FROM sys_menu WHERE id = '00000000-0000-7000-8000-000000000900';

-- 5. 字典
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000000710', '消息分类',     'msg_category',     1, '消息中心业务分类'),
  ('00000000-0000-7000-8000-000000000711', '消息级别',     'msg_level',        1, '消息中心重要程度级别'),
  ('00000000-0000-7000-8000-000000000712', '推送渠道类型', 'msg_channel_type', 1, '外部推送渠道类型'),
  ('00000000-0000-7000-8000-000000000910', '导入导出任务类型', 'impexp_job_type',   1, '导入导出引擎任务类型枚举'),
  ('00000000-0000-7000-8000-000000000911', '导入导出任务状态', 'impexp_job_status', 1, '导入导出引擎任务状态枚举')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000000720', 'msg_category', '审批通知', '{"en-US":"Approval"}'::jsonb, 'approval', 'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000721', 'msg_category', '异常预警', '{"en-US":"Alert"}'::jsonb,    'alert',    'warning', 2, 1),
  ('00000000-0000-7000-8000-000000000722', 'msg_category', '库存缺货', '{"en-US":"Shortage"}'::jsonb, 'shortage', 'danger',  3, 1),
  ('00000000-0000-7000-8000-000000000723', 'msg_category', '系统消息', '{"en-US":"System"}'::jsonb,   'system',   'info',    4, 1),

  ('00000000-0000-7000-8000-000000000730', 'msg_level', '普通', '{"en-US":"Info"}'::jsonb,    'info',   'info',    1, 1),
  ('00000000-0000-7000-8000-000000000731', 'msg_level', '重要', '{"en-US":"Warning"}'::jsonb, 'warn',   'warning', 2, 1),
  ('00000000-0000-7000-8000-000000000732', 'msg_level', '紧急', '{"en-US":"Urgent"}'::jsonb,  'urgent', 'danger',  3, 1),

  ('00000000-0000-7000-8000-000000000740', 'msg_channel_type', '企业微信', '{"en-US":"WeCom"}'::jsonb,      'wecom',    'success', 1, 1),
  ('00000000-0000-7000-8000-000000000741', 'msg_channel_type', '钉钉',     '{"en-US":"DingTalk"}'::jsonb,   'dingtalk', 'primary', 2, 1),
  ('00000000-0000-7000-8000-000000000742', 'msg_channel_type', '飞书',     '{"en-US":"Feishu"}'::jsonb,     'feishu',   'warning', 3, 1),
  ('00000000-0000-7000-8000-000000000743', 'msg_channel_type', '邮件SMTP', '{"en-US":"SMTP Email"}'::jsonb, 'smtp',     'info',    4, 1),
  ('00000000-0000-7000-8000-000000000744', 'msg_channel_type', '企业微信应用(专人)', '{"en-US":"WeCom App (per user)"}'::jsonb, 'wecom_app',  'success', 5, 1),
  ('00000000-0000-7000-8000-000000000745', 'msg_channel_type', '飞书应用(专人)',     '{"en-US":"Feishu App (per user)"}'::jsonb, 'feishu_app', 'warning', 6, 1),

  ('00000000-0000-7000-8000-000000000921', 'impexp_job_type', '导入', '{"en-US":"Import"}'::jsonb, 'import', 'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000922', 'impexp_job_type', '导出', '{"en-US":"Export"}'::jsonb, 'export', 'success', 2, 1),

  ('00000000-0000-7000-8000-000000000931', 'impexp_job_status', '排队中',   '{"en-US":"Queued"}'::jsonb,         'queued',         'info',    1, 1),
  ('00000000-0000-7000-8000-000000000932', 'impexp_job_status', '执行中',   '{"en-US":"Running"}'::jsonb,        'running',        'warning', 2, 1),
  ('00000000-0000-7000-8000-000000000933', 'impexp_job_status', '成功',     '{"en-US":"Success"}'::jsonb,        'success',        'success', 3, 1),
  ('00000000-0000-7000-8000-000000000934', 'impexp_job_status', '部分失败', '{"en-US":"Partial Failed"}'::jsonb, 'partial_failed', 'warning', 4, 1),
  ('00000000-0000-7000-8000-000000000935', 'impexp_job_status', '失败',     '{"en-US":"Failed"}'::jsonb,         'failed',         'danger',  5, 1)
ON CONFLICT (id) DO NOTHING;
