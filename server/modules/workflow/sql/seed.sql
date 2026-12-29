-- workflow 模块种子数据（精简 4 主入口菜单、按钮权限与业务字典，幂等可重复执行）
-- UUID 段使用 00000000-0000-7000-8000-0000000005xx

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：审批中心
  ('00000000-0000-7000-8000-000000000500', NULL, 'workflow', 'D', '审批中心', 'workflow.menu.root', '/workflow', '', '', 'Stamp', 20, true, 1),

  -- 1. 发起申请（分组目录）
  ('00000000-0000-7000-8000-000000000501', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '发起申请', 'workflow.menu.apply', 'apply', 'workflow/apply', 'workflow:instance:start', 'Promotion', 1, true, 1),

  -- 2. 我的审批（聚合待办/已办/抄送/我发起的 + 审批代理快捷弹窗）
  ('00000000-0000-7000-8000-000000000502', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '我的审批', 'workflow.menu.center', 'center', 'workflow/center', 'workflow:center:view', 'Bell', 2, true, 1),
  ('00000000-0000-7000-8000-000000000510', '00000000-0000-7000-8000-000000000502', 'workflow', 'B', '审批处理', '', '', '', 'workflow:task:handle', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000511', '00000000-0000-7000-8000-000000000502', 'workflow', 'B', '撤回申请', '', '', '', 'workflow:instance:withdraw', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000512', '00000000-0000-7000-8000-000000000502', 'workflow', 'B', '催办申请', '', '', '', 'workflow:instance:remind', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000000513', '00000000-0000-7000-8000-000000000502', 'workflow', 'B', '审批代理', '', '', '', 'workflow:delegate:manage', '', 4, true, 1),

  -- 3. 流程管理（流程列表 + 飞书式设计器 + 表单编排 + AI JSON 导入导出）
  ('00000000-0000-7000-8000-000000000503', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '流程管理', 'workflow.menu.definitions', 'definitions', 'workflow/definitions', 'workflow:definition:list', 'Operation', 3, true, 1),
  ('00000000-0000-7000-8000-000000000514', '00000000-0000-7000-8000-000000000503', 'workflow', 'B', '新增流程', '', '', '', 'workflow:definition:add', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000515', '00000000-0000-7000-8000-000000000503', 'workflow', 'B', '编辑流程', '', '', '', 'workflow:definition:edit', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000516', '00000000-0000-7000-8000-000000000503', 'workflow', 'B', '发布流程', '', '', '', 'workflow:definition:publish', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000000517', '00000000-0000-7000-8000-000000000503', 'workflow', 'B', '删除流程', '', '', '', 'workflow:definition:remove', '', 4, true, 1),
  ('00000000-0000-7000-8000-000000000518', '00000000-0000-7000-8000-000000000503', 'workflow', 'B', '导入导出', '', '', '', 'workflow:definition:io', '', 5, true, 1),

  -- 4. 流程监控（管理员全局查询、强制终止、导出、清理）
  ('00000000-0000-7000-8000-000000000504', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '流程监控', 'workflow.menu.monitor', 'monitor', 'workflow/monitor', 'workflow:instance:list', 'Monitor', 4, true, 1),
  ('00000000-0000-7000-8000-000000000519', '00000000-0000-7000-8000-000000000504', 'workflow', 'B', '实例导出', '', '', '', 'workflow:instance:export', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000520', '00000000-0000-7000-8000-000000000504', 'workflow', 'B', '强制终止', '', '', '', 'workflow:instance:terminate', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000521', '00000000-0000-7000-8000-000000000504', 'workflow', 'B', '实例清理', '', '', '', 'workflow:instance:remove', '', 3, true, 1),

  -- 隐藏路由：流程设计器
  ('00000000-0000-7000-8000-000000000508', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '流程设计', 'workflow.menu.design', 'definitions/design', 'workflow/definition-design', '', 'EditPen', 0, false, 1),

  -- 隐藏路由：填写申请单
  ('00000000-0000-7000-8000-000000000509', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '填写申请', 'workflow.menu.applyCreate', 'apply/create', 'workflow/apply-create', '', 'Edit', 0, false, 1),

  -- 隐藏路由：审批单详情
  ('00000000-0000-7000-8000-00000000050a', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '审批单详情', 'workflow.menu.instanceDetail', 'instances/detail', 'workflow/instance-detail', '', 'Document', 0, false, 1)
ON CONFLICT (id) DO NOTHING;

-- 为平台内置「普通用户」角色默认授予个人审批相关菜单与按钮
INSERT INTO sys_role_menu (role_id, menu_id)
SELECT '01900000-0000-7000-8000-000000000011'::uuid, m.id
FROM sys_menu m
WHERE m.id IN (
  '00000000-0000-7000-8000-000000000500',
  '00000000-0000-7000-8000-000000000501',
  '00000000-0000-7000-8000-000000000502',
  '00000000-0000-7000-8000-000000000509',
  '00000000-0000-7000-8000-00000000050a',
  '00000000-0000-7000-8000-000000000510',
  '00000000-0000-7000-8000-000000000511',
  '00000000-0000-7000-8000-000000000512',
  '00000000-0000-7000-8000-000000000513'
)
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 业务字典
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000000530', '流程实例状态', 'wf_instance_status', 1, '工作流实例状态'),
  ('00000000-0000-7000-8000-000000000531', '审批任务状态', 'wf_task_status', 1, '工作流任务状态'),
  ('00000000-0000-7000-8000-000000000532', '流程分类', 'wf_category', 1, '流程定义分类')
ON CONFLICT DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000000540', 'wf_instance_status', '草稿',   '{"en-US":"Draft"}'::jsonb,     'draft',      'info',    1, 1),
  ('00000000-0000-7000-8000-000000000541', 'wf_instance_status', '审批中', '{"en-US":"Running"}'::jsonb,   'running',    'primary', 2, 1),
  ('00000000-0000-7000-8000-000000000542', 'wf_instance_status', '已通过', '{"en-US":"Approved"}'::jsonb,  'approved',   'success', 3, 1),
  ('00000000-0000-7000-8000-000000000543', 'wf_instance_status', '已驳回', '{"en-US":"Rejected"}'::jsonb,  'rejected',   'danger',  4, 1),
  ('00000000-0000-7000-8000-000000000544', 'wf_instance_status', '已撤回', '{"en-US":"Withdrawn"}'::jsonb, 'withdrawn',  'warning', 5, 1),
  ('00000000-0000-7000-8000-000000000545', 'wf_instance_status', '已终止', '{"en-US":"Terminated"}'::jsonb,'terminated', 'info',    6, 1),

  ('00000000-0000-7000-8000-000000000550', 'wf_task_status', '待处理', '{"en-US":"Pending"}'::jsonb,     'pending',     'warning', 1, 1),
  ('00000000-0000-7000-8000-000000000551', 'wf_task_status', '已同意', '{"en-US":"Approved"}'::jsonb,    'approved',    'success', 2, 1),
  ('00000000-0000-7000-8000-000000000552', 'wf_task_status', '已驳回', '{"en-US":"Rejected"}'::jsonb,    'rejected',    'danger',  3, 1),
  ('00000000-0000-7000-8000-000000000553', 'wf_task_status', '已取消', '{"en-US":"Cancelled"}'::jsonb,   'cancelled',   'info',    4, 1),
  ('00000000-0000-7000-8000-000000000554', 'wf_task_status', '已转办', '{"en-US":"Transferred"}'::jsonb, 'transferred', 'info',    5, 1),
  ('00000000-0000-7000-8000-000000000555', 'wf_task_status', '等待中', '{"en-US":"Waiting"}'::jsonb,     'waiting',     'info',    6, 1),

  ('00000000-0000-7000-8000-000000000560', 'wf_category', '通用',   '{"en-US":"General"}'::jsonb,  'general',  'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000561', 'wf_category', '人事',   '{"en-US":"HR"}'::jsonb,       'hr',       'success', 2, 1),
  ('00000000-0000-7000-8000-000000000562', 'wf_category', '财务',   '{"en-US":"Finance"}'::jsonb,  'finance',  'warning', 3, 1),
  ('00000000-0000-7000-8000-000000000563', 'wf_category', '采购',   '{"en-US":"Purchase"}'::jsonb, 'purchase', 'info',    4, 1),
  ('00000000-0000-7000-8000-000000000564', 'wf_category', '其他',   '{"en-US":"Other"}'::jsonb,    'other',    'info',    5, 1)
ON CONFLICT DO NOTHING;
