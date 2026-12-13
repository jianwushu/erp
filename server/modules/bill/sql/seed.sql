-- bill 单据中台模块种子数据（可重复执行，UUID 段：00000000-0000-7000-8000-0000000010xx ~ 12xx）

-- 1. 一级目录「单据与配置」与二级菜单/按钮权限（与 bill/perms.go 严格一致）
INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：单据与配置
  ('00000000-0000-7000-8000-000000001000', NULL, 'bill', 'D', '单据与配置', 'bill.menu.root', '/bill', '', '', 'Files', 90, true, 1),

  -- 编码规则
  ('00000000-0000-7000-8000-000000001010', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '编码规则', 'bill.menu.codeRule', 'code-rule', 'bill/code-rule/index', 'bill:code_rule:list', 'Ticket', 1, true, 1),
  ('00000000-0000-7000-8000-000000001011', '00000000-0000-7000-8000-000000001010', 'bill', 'B', '编辑编码规则', '', '', '', 'bill:code_rule:edit', '', 1, true, 1),

  -- 转换规则（BOTP）
  ('00000000-0000-7000-8000-000000001020', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '转换规则', 'bill.menu.convertRule', 'convert-rule', 'bill/convert-rule/index', 'bill:convert_rule:list', 'Connection', 2, true, 1),
  ('00000000-0000-7000-8000-000000001021', '00000000-0000-7000-8000-000000001020', 'bill', 'B', '编辑转换规则', '', '', '', 'bill:convert_rule:edit', '', 1, true, 1),

  -- 业务流程编排
  ('00000000-0000-7000-8000-000000001030', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '业务流程编排', 'bill.menu.bizFlow', 'biz-flow', 'bill/biz-flow/index', 'bill:biz_flow:list', 'Share', 3, true, 1),
  ('00000000-0000-7000-8000-000000001031', '00000000-0000-7000-8000-000000001030', 'bill', 'B', '编辑业务流程', '', '', '', 'bill:biz_flow:edit', '', 1, true, 1),

  -- 业务参数
  ('00000000-0000-7000-8000-000000001040', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '业务参数', 'bill.menu.param', 'param', 'bill/param/index', 'bill:param:list', 'Operation', 4, true, 1),
  ('00000000-0000-7000-8000-000000001041', '00000000-0000-7000-8000-000000001040', 'bill', 'B', '编辑业务参数', '', '', '', 'bill:param:edit', '', 1, true, 1),

  -- 会计期间与关账
  ('00000000-0000-7000-8000-000000001050', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '会计期间与关账', 'bill.menu.period', 'period', 'bill/period/index', 'bill:period:list', 'Calendar', 5, true, 1),
  ('00000000-0000-7000-8000-000000001051', '00000000-0000-7000-8000-000000001050', 'bill', 'B', '初始化期间', '', '', '', 'bill:period:add', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001052', '00000000-0000-7000-8000-000000001050', 'bill', 'B', '期间关账', '', '', '', 'bill:period:close', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000001053', '00000000-0000-7000-8000-000000001050', 'bill', 'B', '期间反关账', '', '', '', 'bill:period:reopen', '', 3, true, 1),

  -- 可靠事件与死信重试
  ('00000000-0000-7000-8000-000000001060', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '可靠事件中心', 'bill.menu.outbox', 'outbox', 'bill/outbox/index', 'bill:outbox:list', 'Promotion', 6, true, 1),
  ('00000000-0000-7000-8000-000000001061', '00000000-0000-7000-8000-000000001060', 'bill', 'B', '死信重试', '', '', '', 'bill:outbox:retry', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001062', '00000000-0000-7000-8000-000000001060', 'bill', 'B', '单据动作日志查询', '', '', '', 'bill:doc_log:list', '', 2, true, 1),

  -- 每日对账报告（WP-21）
  ('00000000-0000-7000-8000-000000001065', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '每日对账报告', 'bill.menu.reconcile', 'reconcile', 'bill/reconcile/index', 'bill:reconcile:list', 'Checked', 7, true, 1),
  ('00000000-0000-7000-8000-000000001066', '00000000-0000-7000-8000-000000001065', 'bill', 'B', '手动执行对账', '', '', '', 'bill:reconcile:run', '', 1, true, 1),

  -- 一级目录：工作台（驾驶舱已合并至首页 /dashboard，此处保留权限节点并隐藏重复菜单） & AI 草稿箱（WP-20）
  ('00000000-0000-7000-8000-000000001080', NULL, 'bill', 'D', '工作台', 'bill.menu.workspace', '/workspace', '', '', 'Odometer', 1, true, 1),
  ('00000000-0000-7000-8000-000000001081', '00000000-0000-7000-8000-000000001080', 'bill', 'M', '供应链驾驶舱', 'bill.menu.dashboard', 'dashboard', 'bill/dashboard/index', 'bill:dashboard:view', 'DataAnalysis', 1, false, 1),
  ('00000000-0000-7000-8000-000000001082', '00000000-0000-7000-8000-000000001080', 'bill', 'M', 'AI 草稿箱', 'bill.menu.aiDrafts', 'ai-drafts', 'bill/ai-drafts/index', 'bill:ai_draft:list', 'MagicStick', 2, true, 1),
  ('00000000-0000-7000-8000-000000001083', '00000000-0000-7000-8000-000000001082', 'bill', 'B', '确认或作废AI草稿', '', '', '', 'bill:ai_draft:confirm', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001084', '00000000-0000-7000-8000-000000001081', 'bill', 'B', '单据全链路追溯', '', '', '', 'bill:trace:view', '', 1, true, 1),

  -- L5 字段级敏感权限（挂载于单据与配置目录下，供角色精细授权）
  ('00000000-0000-7000-8000-000000001071', '00000000-0000-7000-8000-000000001000', 'bill', 'B', '字段权限：查看采购价', '', '', '', 'erp:field:pur_price', '', 91, true, 1),
  ('00000000-0000-7000-8000-000000001072', '00000000-0000-7000-8000-000000001000', 'bill', 'B', '字段权限：查看销售价', '', '', '', 'erp:field:sal_price', '', 92, true, 1),
  ('00000000-0000-7000-8000-000000001073', '00000000-0000-7000-8000-000000001000', 'bill', 'B', '字段权限：查看库存成本', '', '', '', 'erp:field:inv_cost', '', 93, true, 1),
  ('00000000-0000-7000-8000-000000001074', '00000000-0000-7000-8000-000000001000', 'bill', 'B', '字段权限：查看毛利', '', '', '', 'erp:field:margin', '', 94, true, 1),
  ('00000000-0000-7000-8000-000000001075', '00000000-0000-7000-8000-000000001000', 'bill', 'B', '字段权限：查看伙伴联系方式', '', '', '', 'erp:field:partner_contact', '', 95, true, 1)
ON CONFLICT (id) DO NOTHING;

-- 2. ERP 通用字典（对齐 91-术语与编码字典.md §3~4）
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000001101', '单据审批状态', 'erp_doc_status',     1, 'ERP 单据统一审批生命周期状态'),
  ('00000000-0000-7000-8000-000000001102', '单据执行状态', 'erp_exec_status',    1, 'ERP 执行型单据执行进度'),
  ('00000000-0000-7000-8000-000000001103', '单据来源渠道', 'erp_source_channel', 1, 'ERP 单据来源渠道'),
  ('00000000-0000-7000-8000-000000001104', '单据动作',     'erp_doc_action',     1, 'ERP 单据动作日志枚举')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  -- erp_doc_status
  ('00000000-0000-7000-8000-000000001111', 'erp_doc_status', '草稿',   '{"en-US":"Draft"}'::jsonb,    'draft',    'info',    1, 1),
  ('00000000-0000-7000-8000-000000001112', 'erp_doc_status', '审批中', '{"en-US":"Pending"}'::jsonb,  'pending',  'warning', 2, 1),
  ('00000000-0000-7000-8000-000000001113', 'erp_doc_status', '已驳回', '{"en-US":"Rejected"}'::jsonb, 'rejected', 'danger',  3, 1),
  ('00000000-0000-7000-8000-000000001114', 'erp_doc_status', '已审核', '{"en-US":"Approved"}'::jsonb, 'approved', 'success', 4, 1),
  ('00000000-0000-7000-8000-000000001115', 'erp_doc_status', '已作废', '{"en-US":"Voided"}'::jsonb,   'voided',   'info',    5, 1),

  -- erp_exec_status
  ('00000000-0000-7000-8000-000000001121', 'erp_exec_status', '未执行',   '{"en-US":"Not Started"}'::jsonb, 'none',    'info',    1, 1),
  ('00000000-0000-7000-8000-000000001122', 'erp_exec_status', '部分执行', '{"en-US":"Partial"}'::jsonb,     'partial', 'warning', 2, 1),
  ('00000000-0000-7000-8000-000000001123', 'erp_exec_status', '执行完毕', '{"en-US":"Completed"}'::jsonb,   'done',    'success', 3, 1),

  -- erp_source_channel
  ('00000000-0000-7000-8000-000000001131', 'erp_source_channel', '人工录入', '{"en-US":"Manual"}'::jsonb, 'manual', 'info',    1, 1),
  ('00000000-0000-7000-8000-000000001132', 'erp_source_channel', '上游下推', '{"en-US":"Push"}'::jsonb,   'push',   'primary', 2, 1),
  ('00000000-0000-7000-8000-000000001133', 'erp_source_channel', 'Excel导入','{"en-US":"Import"}'::jsonb, 'import', 'warning', 3, 1),
  ('00000000-0000-7000-8000-000000001134', 'erp_source_channel', 'AI/MCP',  '{"en-US":"AI/MCP"}'::jsonb, 'mcp',    'danger',  4, 1),
  ('00000000-0000-7000-8000-000000001135', 'erp_source_channel', '系统自动', '{"en-US":"System"}'::jsonb, 'system', 'success', 5, 1),

  -- erp_doc_action
  ('00000000-0000-7000-8000-000000001141', 'erp_doc_action', '保存',      '{"en-US":"Save"}'::jsonb,       'save',       'info',    1, 1),
  ('00000000-0000-7000-8000-000000001142', 'erp_doc_action', '提交',      '{"en-US":"Submit"}'::jsonb,     'submit',     'primary', 2, 1),
  ('00000000-0000-7000-8000-000000001143', 'erp_doc_action', '撤回',      '{"en-US":"Withdraw"}'::jsonb,   'withdraw',   'warning', 3, 1),
  ('00000000-0000-7000-8000-000000001144', 'erp_doc_action', '审批通过',  '{"en-US":"Approve"}'::jsonb,    'approve',    'success', 4, 1),
  ('00000000-0000-7000-8000-000000001145', 'erp_doc_action', '驳回',      '{"en-US":"Reject"}'::jsonb,     'reject',     'danger',  5, 1),
  ('00000000-0000-7000-8000-000000001146', 'erp_doc_action', '直接审核',  '{"en-US":"Audit"}'::jsonb,      'audit',      'success', 6, 1),
  ('00000000-0000-7000-8000-000000001147', 'erp_doc_action', '反审核',    '{"en-US":"Unaudit"}'::jsonb,    'unaudit',    'warning', 7, 1),
  ('00000000-0000-7000-8000-000000001148', 'erp_doc_action', '作废',      '{"en-US":"Void"}'::jsonb,       'void',       'info',    8, 1),
  ('00000000-0000-7000-8000-000000001149', 'erp_doc_action', '关闭',      '{"en-US":"Close"}'::jsonb,      'close',      'info',    9, 1),
  ('00000000-0000-7000-8000-000000001150', 'erp_doc_action', '反关闭',    '{"en-US":"Reopen"}'::jsonb,     'reopen',     'primary', 10, 1),
  ('00000000-0000-7000-8000-000000001151', 'erp_doc_action', '下推',      '{"en-US":"Push"}'::jsonb,       'push',       'primary', 11, 1),
  ('00000000-0000-7000-8000-000000001152', 'erp_doc_action', '导入',      '{"en-US":"Import"}'::jsonb,     'import',     'warning', 12, 1),
  ('00000000-0000-7000-8000-000000001153', 'erp_doc_action', '确认AI草稿','{"en-US":"Confirm AI"}'::jsonb, 'confirm_ai', 'success', 13, 1)
ON CONFLICT (id) DO NOTHING;

-- 3. 预置核心单据转换规则（BOTP）
INSERT INTO bill_convert_rule (id, rule_code, name, src_type, tgt_type, enabled, merge_policy, split_policy, over_tolerance, require_src_approved, field_mapping, remark)
VALUES
  ('00000000-0000-7000-8000-000000001201', 'pur_req_to_po',        '采购申请转采购订单',   'pur_requisition', 'pur_order',    true, 'by_partner', 'by_supplier', 0, true, '{}'::jsonb, '允许采购申请直接下推采购订单'),
  ('00000000-0000-7000-8000-000000001202', 'pur_compare_to_po',    '比价定标转采购订单',   'pur_compare',     'pur_order',    true, 'by_partner', 'by_supplier', 0, true, '{}'::jsonb, '比价定标单审核后生成采购订单'),
  ('00000000-0000-7000-8000-000000001203', 'pur_po_to_receipt',    '采购订单转采购入库',   'pur_order',       'pur_receipt',  true, 'by_partner', 'none',        0, true, '{}'::jsonb, '采购订单下推采购入库单'),
  ('00000000-0000-7000-8000-000000001204', 'pur_receipt_to_return','采购入库转采购退料',   'pur_receipt',     'pur_return',   true, 'none',       'none',        0, true, '{}'::jsonb, '基于原入库单行退料'),
  ('00000000-0000-7000-8000-000000001205', 'sal_quote_to_order',   '销售报价转销售订单',   'sal_quotation',   'sal_order',    true, 'none',       'none',        0, true, '{}'::jsonb, '销售报价下推销售订单'),
  ('00000000-0000-7000-8000-000000001206', 'sal_order_to_outbound','销售订单转销售出库',   'sal_order',       'sal_outbound', true, 'by_partner', 'by_warehouse',0, true, '{}'::jsonb, '销售订单下推销售出库单'),
  ('00000000-0000-7000-8000-000000001207', 'sal_outbound_to_return','销售出库转销售退货',  'sal_outbound',    'sal_return',   true, 'none',       'none',        0, true, '{}'::jsonb, '基于原出库单行退货'),
  ('00000000-0000-7000-8000-000000001208', 'plan_order_to_mfg',    '计划订单投放生产订单', 'plan_order',      'mfg_order',    true, 'none',       'none',        0, false,'{}'::jsonb, 'MRP 自制计划订单投放生产订单'),
  ('00000000-0000-7000-8000-000000001209', 'plan_order_to_pr',     '计划订单投放采购申请', 'plan_order',      'pur_requisition',true,'none',      'none',        0, false,'{}'::jsonb, 'MRP 外购计划订单投放采购申请'),
  ('00000000-0000-7000-8000-000000001210', 'mfg_order_to_pick',    '生产订单转生产领料',   'mfg_order',       'mfg_pick',     true, 'none',       'by_warehouse',0, true, '{}'::jsonb, '生产订单下推领料单'),
  ('00000000-0000-7000-8000-000000001211', 'mfg_order_to_receipt', '生产订单转完工入库',   'mfg_order',       'mfg_receipt',  true, 'none',       'none',        0, true, '{}'::jsonb, '生产订单下推完工入库单')
ON CONFLICT (id) DO NOTHING;
