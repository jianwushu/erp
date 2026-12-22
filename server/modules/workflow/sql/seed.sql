-- =============================================================================
-- workflow 模块种子数据（菜单、按钮权限与业务字典，幂等可重复执行）
-- =============================================================================

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：工作流
  ('00000000-0000-7000-8000-000000000500', NULL, 'workflow', 'D', '审批中心', 'workflow.menu.root', '/workflow', '', '', 'Stamp', 20, true, 1),

  -- 我的待办
  ('00000000-0000-7000-8000-000000000510', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '我的待办', 'workflow.menu.todo', 'todo', 'workflow/todo', 'workflow:todo:list', 'Bell', 1, true, 1),
  ('00000000-0000-7000-8000-000000000511', '00000000-0000-7000-8000-000000000510', 'workflow', 'B', '审批处理', '', '', '', 'workflow:task:handle', '', 1, true, 1),

  -- 我的已办
  ('00000000-0000-7000-8000-000000000520', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '我的已办', 'workflow.menu.done', 'done', 'workflow/done', 'workflow:done:list', 'CircleCheck', 2, true, 1),

  -- 抄送我的
  ('00000000-0000-7000-8000-000000000525', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '抄送我的', 'workflow.menu.cc', 'cc', 'workflow/cc', 'workflow:cc:list', 'Message', 3, true, 1),

  -- 我发起的
  ('00000000-0000-7000-8000-000000000530', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '我发起的', 'workflow.menu.mine', 'mine', 'workflow/mine', 'workflow:instance:mine', 'Promotion', 4, true, 1),
  ('00000000-0000-7000-8000-000000000531', '00000000-0000-7000-8000-000000000530', 'workflow', 'B', '发起审批', '', '', '', 'workflow:instance:start', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000532', '00000000-0000-7000-8000-000000000530', 'workflow', 'B', '撤回审批', '', '', '', 'workflow:instance:withdraw', '', 2, true, 1),

  -- 审批代理
  ('00000000-0000-7000-8000-000000000535', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '审批代理', 'workflow.menu.delegates', 'delegates', 'workflow/delegates', 'workflow:delegate:manage', 'Switch', 5, true, 1),

  -- 流程实例（管理员视图）
  ('00000000-0000-7000-8000-000000000540', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '流程实例', 'workflow.menu.instances', 'instances', 'workflow/instances', 'workflow:instance:list', 'Document', 6, true, 1),

  -- 流程定义
  ('00000000-0000-7000-8000-000000000545', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '流程定义', 'workflow.menu.definitions', 'definitions', 'workflow/definitions', 'workflow:definition:list', 'Operation', 7, true, 1),
  ('00000000-0000-7000-8000-000000000546', '00000000-0000-7000-8000-000000000545', 'workflow', 'B', '定义新增', '', '', '', 'workflow:definition:add', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000547', '00000000-0000-7000-8000-000000000545', 'workflow', 'B', '定义修改', '', '', '', 'workflow:definition:edit', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000548', '00000000-0000-7000-8000-000000000545', 'workflow', 'B', '定义删除', '', '', '', 'workflow:definition:remove', '', 3, true, 1),
  ('00000000-0000-7000-8000-00000000054a', '00000000-0000-7000-8000-000000000545', 'workflow', 'B', '定义导出', '', '', '', 'workflow:definition:export', '', 4, true, 1),
  ('00000000-0000-7000-8000-00000000054b', '00000000-0000-7000-8000-000000000545', 'workflow', 'B', '定义导入', '', '', '', 'workflow:definition:import', '', 5, true, 1),
  ('00000000-0000-7000-8000-000000000549', '00000000-0000-7000-8000-000000000500', 'workflow', 'M', '流程设计', 'workflow.menu.definitionDesign', 'definitions/design', 'workflow/definition-design', '', 'EditPen', 0, false, 1)
ON CONFLICT (id) DO NOTHING;

-- 存量库幂等修正：隐藏设计页移至目录 D 下，不穿插在按钮中间
UPDATE sys_menu
SET parent_id = '00000000-0000-7000-8000-000000000500',
    path = 'definitions/design',
    sort = 0,
    updated_at = NOW()
WHERE id = '00000000-0000-7000-8000-000000000549' AND deleted_at IS NULL;

-- 为平台内置「基础用户 (user)」默认授予工作流个人审批 8 项权限（不含流程定义与全量实例管理）
INSERT INTO sys_role_menu (role_id, menu_id)
SELECT '01900000-0000-7000-8000-000000000011'::uuid, m.id
FROM sys_menu m
WHERE m.id IN (
  '00000000-0000-7000-8000-000000000500',
  '00000000-0000-7000-8000-000000000510',
  '00000000-0000-7000-8000-000000000511',
  '00000000-0000-7000-8000-000000000520',
  '00000000-0000-7000-8000-000000000525',
  '00000000-0000-7000-8000-000000000530',
  '00000000-0000-7000-8000-000000000531',
  '00000000-0000-7000-8000-000000000532',
  '00000000-0000-7000-8000-000000000535'
)
  AND EXISTS (SELECT 1 FROM sys_role WHERE id = '01900000-0000-7000-8000-000000000011')
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 字典类型
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000000550', '审批实例状态', 'wf_instance_status', 1, '工作流审批实例状态'),
  ('00000000-0000-7000-8000-000000000551', '审批任务状态', 'wf_task_status',     1, '工作流审批任务状态'),
  ('00000000-0000-7000-8000-000000000552', '审批流程分类', 'wf_category',        1, '工作流流程定义分类')
ON CONFLICT (id) DO NOTHING;

-- 字典数据
INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  -- wf_instance_status
  ('00000000-0000-7000-8000-000000000560', 'wf_instance_status', '审批中', '{"en-US":"Pending"}'::jsonb,   'pending',   'warning', 1, 1),
  ('00000000-0000-7000-8000-000000000561', 'wf_instance_status', '已通过', '{"en-US":"Approved"}'::jsonb,  'approved',  'success', 2, 1),
  ('00000000-0000-7000-8000-000000000562', 'wf_instance_status', '已驳回', '{"en-US":"Rejected"}'::jsonb,  'rejected',  'danger',  3, 1),
  ('00000000-0000-7000-8000-000000000563', 'wf_instance_status', '已撤回', '{"en-US":"Withdrawn"}'::jsonb, 'withdrawn', 'info',    4, 1),

  -- wf_task_status
  ('00000000-0000-7000-8000-000000000570', 'wf_task_status', '待审批', '{"en-US":"Pending"}'::jsonb,     'pending',     'warning', 1, 1),
  ('00000000-0000-7000-8000-000000000571', 'wf_task_status', '已同意', '{"en-US":"Approved"}'::jsonb,    'approved',    'success', 2, 1),
  ('00000000-0000-7000-8000-000000000572', 'wf_task_status', '已驳回', '{"en-US":"Rejected"}'::jsonb,    'rejected',    'danger',  3, 1),
  ('00000000-0000-7000-8000-000000000573', 'wf_task_status', '已取消', '{"en-US":"Cancelled"}'::jsonb,   'cancelled',   'info',    4, 1),
  ('00000000-0000-7000-8000-000000000574', 'wf_task_status', '已转办', '{"en-US":"Transferred"}'::jsonb, 'transferred', 'primary', 5, 1),
  ('00000000-0000-7000-8000-000000000575', 'wf_task_status', '已退回', '{"en-US":"Returned"}'::jsonb,    'returned',    'danger',  6, 1),
  ('00000000-0000-7000-8000-000000000576', 'wf_task_status', '等待加签', '{"en-US":"Waiting"}'::jsonb,   'waiting',     'info',    7, 1),

  -- wf_category
  ('00000000-0000-7000-8000-000000000580', 'wf_category', '通用审批', '{"en-US":"General"}'::jsonb, 'general', 'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000581', 'wf_category', '人事行政', '{"en-US":"HR & Admin"}'::jsonb, 'hr', 'success', 2, 1),
  ('00000000-0000-7000-8000-000000000582', 'wf_category', '财务报销', '{"en-US":"Finance"}'::jsonb, 'finance', 'warning', 3, 1),
  ('00000000-0000-7000-8000-000000000583', 'wf_category', '业务单据', '{"en-US":"Business"}'::jsonb, 'business', 'info', 4, 1)
ON CONFLICT (id) DO NOTHING;
