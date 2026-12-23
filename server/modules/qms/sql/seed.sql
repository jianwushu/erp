-- qms 质量管理模块（IQC）种子数据（可重复执行，UUID 段：00000000-0000-7000-8000-0000000080xx ~ 81xx）

-- 1. 一级目录「QMS 质量管理」、IQC 二级菜单与全部按钮权限（与 qms/perms.go 100% 一致）
INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  ('00000000-0000-7000-8000-000000008000', NULL, 'qms', 'D', 'QMS 质量管理', 'qms.menu.root', '/qms', '', '', 'Checked', 75, true, 1),

  -- IQC 抽样检验
  ('00000000-0000-7000-8000-000000008010', '00000000-0000-7000-8000-000000008000', 'qms', 'M', 'IQC 抽样检验', 'qms.menu.iqc', 'iqc', 'qms/iqc/index', 'qms:iqc:list', 'DocumentChecked', 1, true, 1),
  ('00000000-0000-7000-8000-000000008011', '00000000-0000-7000-8000-000000008010', 'qms', 'B', '新建 IQC 检验单', '', '', '', 'qms:iqc:add', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000008012', '00000000-0000-7000-8000-000000008010', 'qms', 'B', '录入 IQC 检验结果', '', '', '', 'qms:iqc:inspect', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000008013', '00000000-0000-7000-8000-000000008010', 'qms', 'B', '删除 IQC 检验单', '', '', '', 'qms:iqc:remove', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000008014', '00000000-0000-7000-8000-000000008010', 'qms', 'B', '导出 IQC 检验单', '', '', '', 'qms:iqc:export', '', 4, true, 1),
  ('00000000-0000-7000-8000-000000008015', '00000000-0000-7000-8000-000000008010', 'qms', 'B', '查看转移策略', '', '', '', 'qms:iqc_rule:list', '', 5, true, 1),
  ('00000000-0000-7000-8000-000000008016', '00000000-0000-7000-8000-000000008010', 'qms', 'B', '配置转移策略', '', '', '', 'qms:iqc_rule:save', '', 6, true, 1),
  ('00000000-0000-7000-8000-000000008017', '00000000-0000-7000-8000-000000008010', 'qms', 'B', '删除转移策略', '', '', '', 'qms:iqc_rule:remove', '', 7, true, 1),

  -- IQC 检验项维护
  ('00000000-0000-7000-8000-000000008020', '00000000-0000-7000-8000-000000008000', 'qms', 'M', 'IQC 检验项维护', 'qms.menu.iqcItems', 'iqc-items', 'qms/iqc-items/index', 'qms:iqc_template:list', 'List', 2, true, 1),
  ('00000000-0000-7000-8000-000000008021', '00000000-0000-7000-8000-000000008020', 'qms', 'B', '保存检验项模板', '', '', '', 'qms:iqc_template:save', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000008022', '00000000-0000-7000-8000-000000008020', 'qms', 'B', '删除检验项模板', '', '', '', 'qms:iqc_template:remove', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000008023', '00000000-0000-7000-8000-000000008020', 'qms', 'B', '导入检验项模板', '', '', '', 'qms:iqc_template:import', '', 3, true, 1)
ON CONFLICT DO NOTHING;

-- 2. IQC 业务字典
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000008101', 'IQC 检验严格度', 'qms_iqc_strictness', 1, 'GB/T 2828.1 转移阶段与严格度'),
  ('00000000-0000-7000-8000-000000008102', 'IQC 检验结果',   'qms_iqc_result',     1, 'IQC 来料检验判定结果')
ON CONFLICT DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000008111', 'qms_iqc_strictness', '正常检验', '{"en-US":"Normal"}'::jsonb,    'NORMAL',    'primary', 1, 1),
  ('00000000-0000-7000-8000-000000008112', 'qms_iqc_strictness', '加严检验', '{"en-US":"Tightened"}'::jsonb, 'TIGHTENED', 'danger',  2, 1),
  ('00000000-0000-7000-8000-000000008113', 'qms_iqc_strictness', '放宽检验', '{"en-US":"Reduced"}'::jsonb,   'REDUCED',   'warning', 3, 1),
  ('00000000-0000-7000-8000-000000008114', 'qms_iqc_strictness', '免检放行', '{"en-US":"Exempt"}'::jsonb,    'EXEMPT',    'success', 4, 1),

  ('00000000-0000-7000-8000-000000008121', 'qms_iqc_result', '待检验',   '{"en-US":"Pending"}'::jsonb,     'PENDING',     'info',    1, 1),
  ('00000000-0000-7000-8000-000000008122', 'qms_iqc_result', '合格',     '{"en-US":"Pass"}'::jsonb,        'PASS',        'success', 2, 1),
  ('00000000-0000-7000-8000-000000008123', 'qms_iqc_result', '免检放行', '{"en-US":"Exempt Pass"}'::jsonb, 'EXEMPT_PASS', 'success', 3, 1),
  ('00000000-0000-7000-8000-000000008124', 'qms_iqc_result', '不合格',   '{"en-US":"Fail"}'::jsonb,        'FAIL',        'danger',  4, 1),
  ('00000000-0000-7000-8000-000000008125', 'qms_iqc_result', '特采放行', '{"en-US":"Concession"}'::jsonb,  'CONCESSION',  'warning', 5, 1)
ON CONFLICT DO NOTHING;
