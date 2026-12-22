-- =============================================================================
-- mcp 模块种子数据（菜单与权限，幂等可重复执行）
-- =============================================================================

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status) VALUES
('00000000-0000-7000-8000-000000000300', NULL, 'mcp', 'M', 'MCP 接入', 'mcp.menu', '/mcp/tokens', 'mcp/tokens', '', 'Connection', 120, true, 1),
('00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000300', 'mcp', 'B', 'MCP 工具调用', '', '', '', 'mcp:call', '', 1, true, 1),
('00000000-0000-7000-8000-000000000302', '00000000-0000-7000-8000-000000000300', 'mcp', 'B', '个人令牌管理', '', '', '', 'mcp:token:self', '', 2, true, 1),
('00000000-0000-7000-8000-000000000303', '00000000-0000-7000-8000-000000000300', 'mcp', 'B', '全部令牌管理', '', '', '', 'mcp:token:manage', '', 3, true, 1)
ON CONFLICT (id) DO NOTHING;

UPDATE sys_menu SET sort = 120, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000000300' AND deleted_at IS NULL;

-- 操作日志类型追加 MCP 标签（支持中英文）
INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000000310', 'sys_oper_type', 'MCP 调用', '{"en-US":"MCP"}'::jsonb, 'MCP', 'primary', 7, 1)
ON CONFLICT (id) DO NOTHING;
