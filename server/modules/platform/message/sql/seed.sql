-- message 模块菜单、权限与字典种子（可重复执行）
-- UUID 段严格使用 00000000-0000-7000-8000-0000000007xx

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  ('00000000-0000-7000-8000-000000000700', NULL,                                   'message', 'D', '消息中心', 'message.menu.root',     '/message', '',                 '',                      'Message',   90, true, 1),
  ('00000000-0000-7000-8000-000000000701', '00000000-0000-7000-8000-000000000700', 'message', 'M', '站内消息', 'message.menu.inbox',    'inbox',    'message/inbox',    'message:inbox:list',    'Bell',       1, true, 1),
  ('00000000-0000-7000-8000-000000000702', '00000000-0000-7000-8000-000000000700', 'message', 'M', '推送渠道', 'message.menu.channels', 'channels', 'message/channels', 'message:channel:list',  'Promotion',  2, true, 1),
  ('00000000-0000-7000-8000-000000000703', '00000000-0000-7000-8000-000000000702', 'message', 'B', '推送渠道管理', '',                   '',         '',                 'message:channel:manage', '',         1, true, 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000000710', '消息分类',     'msg_category',     1, '消息中心业务分类'),
  ('00000000-0000-7000-8000-000000000711', '消息级别',     'msg_level',        1, '消息中心重要程度级别'),
  ('00000000-0000-7000-8000-000000000712', '推送渠道类型', 'msg_channel_type', 1, '外部推送渠道类型')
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
  ('00000000-0000-7000-8000-000000000745', 'msg_channel_type', '飞书应用(专人)',     '{"en-US":"Feishu App (per user)"}'::jsonb, 'feishu_app', 'warning', 6, 1)
ON CONFLICT (id) DO NOTHING;
