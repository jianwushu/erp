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

  -- 业务参数
  ('00000000-0000-7000-8000-000000001040', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '业务参数', 'bill.menu.param', 'param', 'bill/param/index', 'bill:param:list', 'Operation', 3, true, 1),
  ('00000000-0000-7000-8000-000000001041', '00000000-0000-7000-8000-000000001040', 'bill', 'B', '编辑业务参数', '', '', '', 'bill:param:edit', '', 1, true, 1),

  -- 每日对账报告
  ('00000000-0000-7000-8000-000000001065', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '每日对账报告', 'bill.menu.reconcile', 'reconcile', 'bill/reconcile/index', 'bill:reconcile:list', 'Checked', 4, true, 1),
  ('00000000-0000-7000-8000-000000001066', '00000000-0000-7000-8000-000000001065', 'bill', 'B', '手动执行对账', '', '', '', 'bill:reconcile:run', '', 1, true, 1),

  -- 票据与合同台账（外部台账权限 bill:voucher:* 高于单据内附件权限 bill:attachment:*）
  ('00000000-0000-7000-8000-000000001090', '00000000-0000-7000-8000-000000001000', 'bill', 'M', '票据与合同', 'bill.menu.voucher', 'voucher', 'bill/voucher/index', 'bill:voucher:list', 'FolderChecked', 5, true, 1),
  ('00000000-0000-7000-8000-000000001092', '00000000-0000-7000-8000-000000001090', 'bill', 'B', '编辑票据与合同', '', '', '', 'bill:voucher:edit', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001093', '00000000-0000-7000-8000-000000001090', 'bill', 'B', '删除票据与合同', '', '', '', 'bill:voucher:delete', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000001091', '00000000-0000-7000-8000-000000001090', 'bill', 'B', '已完结单据凭证特权维护', '', '', '', 'bill:voucher:override', '', 3, true, 1),

  -- 一级目录：工作台 & AI 草稿箱
  ('00000000-0000-7000-8000-000000001080', NULL, 'bill', 'D', '工作台', 'bill.menu.workspace', '/workspace', '', '', 'Odometer', 10, true, 1),
  ('00000000-0000-7000-8000-000000001081', '00000000-0000-7000-8000-000000001080', 'bill', 'M', '供应链驾驶舱', 'bill.menu.dashboard', 'dashboard', 'bill/dashboard/index', 'bill:dashboard:view', 'DataAnalysis', 1, true, 1),
  ('00000000-0000-7000-8000-000000001082', '00000000-0000-7000-8000-000000001080', 'bill', 'M', 'AI 草稿箱', 'bill.menu.aiDrafts', 'ai-drafts', 'bill/ai-drafts/index', 'bill:ai_draft:list', 'MagicStick', 2, true, 1),
  ('00000000-0000-7000-8000-000000001083', '00000000-0000-7000-8000-000000001082', 'bill', 'B', '确认或作废AI草稿', '', '', '', 'bill:ai_draft:confirm', '', 1, true, 1),

  -- 虚拟权限分组（visible=false，侧边栏不展示，仅用于角色授权树层级归组）：单据通用能力
  ('00000000-0000-7000-8000-000000001088', '00000000-0000-7000-8000-000000001000', 'bill', 'D', '单据通用能力', '', '', '', '', 'Key', 5, false, 1),
  ('00000000-0000-7000-8000-000000001084', '00000000-0000-7000-8000-000000001088', 'bill', 'B', '单据全链路追溯', '', '', '', 'bill:trace:view', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001062', '00000000-0000-7000-8000-000000001088', 'bill', 'B', '单据动作日志查询', '', '', '', 'bill:doc_log:list', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000001085', '00000000-0000-7000-8000-000000001088', 'bill', 'B', '单据凭证/合同上传与编辑', '', '', '', 'bill:attachment:upload', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000001086', '00000000-0000-7000-8000-000000001088', 'bill', 'B', '单据凭证/合同强制删除', '', '', '', 'bill:attachment:delete', '', 4, true, 1),

  -- 虚拟权限分组（visible=false）：L5 敏感字段权限
  ('00000000-0000-7000-8000-000000001070', '00000000-0000-7000-8000-000000001000', 'bill', 'D', '数据字段权限（L5 脱敏）', '', '', '', '', 'Lock', 6, false, 1),
  ('00000000-0000-7000-8000-000000001071', '00000000-0000-7000-8000-000000001070', 'bill', 'B', '查看采购价', '', '', '', 'erp:field:pur_price', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001072', '00000000-0000-7000-8000-000000001070', 'bill', 'B', '查看销售价', '', '', '', 'erp:field:sal_price', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000001073', '00000000-0000-7000-8000-000000001070', 'bill', 'B', '查看库存成本', '', '', '', 'erp:field:inv_cost', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000001074', '00000000-0000-7000-8000-000000001070', 'bill', 'B', '查看毛利', '', '', '', 'erp:field:margin', '', 4, true, 1),
  ('00000000-0000-7000-8000-000000001075', '00000000-0000-7000-8000-000000001070', 'bill', 'B', '查看伙伴联系方式', '', '', '', 'erp:field:partner_contact', '', 5, true, 1),
  ('00000000-0000-7000-8000-000000001076', '00000000-0000-7000-8000-000000001070', 'bill', 'B', '查看采购申请预估金额', '', '', '', 'erp:field:pur_est_price', '', 6, true, 1)
ON CONFLICT (id) DO NOTHING;

-- 存量库幂等迁移：归组散落按钮与调整目录排序；供应链驾驶舱从首页迁回工作台菜单后恢复可见
UPDATE sys_menu SET sort = 10, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000001080' AND deleted_at IS NULL;
UPDATE sys_menu SET visible = true, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000001081' AND deleted_at IS NULL;
UPDATE sys_menu SET parent_id = '00000000-0000-7000-8000-000000001088', sort = 1, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000001084' AND deleted_at IS NULL;
UPDATE sys_menu SET parent_id = '00000000-0000-7000-8000-000000001088', sort = 2, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000001062' AND deleted_at IS NULL;
UPDATE sys_menu SET parent_id = '00000000-0000-7000-8000-000000001088', name = '单据凭证/合同上传与编辑', sort = 3, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000001085' AND deleted_at IS NULL;
UPDATE sys_menu SET parent_id = '00000000-0000-7000-8000-000000001088', name = '单据凭证/合同强制删除', sort = 4, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000001086' AND deleted_at IS NULL;
UPDATE sys_menu SET parent_id = '00000000-0000-7000-8000-000000001000', sort = 5, updated_at = NOW() WHERE id = '00000000-0000-7000-8000-000000001090' AND deleted_at IS NULL;
UPDATE sys_menu SET parent_id = '00000000-0000-7000-8000-000000001070', updated_at = NOW() WHERE id IN (
  '00000000-0000-7000-8000-000000001071', '00000000-0000-7000-8000-000000001072',
  '00000000-0000-7000-8000-000000001073', '00000000-0000-7000-8000-000000001074',
  '00000000-0000-7000-8000-000000001075', '00000000-0000-7000-8000-000000001076'
) AND deleted_at IS NULL;

-- 为平台内置「基础用户 (user)」默认授予工作台驾驶舱、单据追溯与操作日志基础权限
INSERT INTO sys_role_menu (role_id, menu_id)
SELECT '01900000-0000-7000-8000-000000000011'::uuid, m.id
FROM sys_menu m
WHERE m.id IN (
  '00000000-0000-7000-8000-000000001080',
  '00000000-0000-7000-8000-000000001081',
  '00000000-0000-7000-8000-000000001088',
  '00000000-0000-7000-8000-000000001084',
  '00000000-0000-7000-8000-000000001062'
)
  AND EXISTS (SELECT 1 FROM sys_role WHERE id = '01900000-0000-7000-8000-000000000011')
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 2. ERP 通用字典
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000001101', '单据审批状态', 'erp_doc_status',     1, 'ERP 单据统一审批生命周期状态'),
  ('00000000-0000-7000-8000-000000001102', '单据执行状态', 'erp_exec_status',    1, 'ERP 执行型单据执行进度'),
  ('00000000-0000-7000-8000-000000001103', '单据来源渠道', 'erp_source_channel', 1, 'ERP 单据来源渠道'),
  ('00000000-0000-7000-8000-000000001104', '单据动作',     'erp_doc_action',     1, 'ERP 单据动作日志枚举'),
  ('00000000-0000-7000-8000-000000001105', '单据凭证附件分类', 'bill_attachment_category', 1, 'ERP 单据合同、发票、回单等凭证附件分类'),
  ('00000000-0000-7000-8000-000000001106', '票据与合同归档状态', 'bill_voucher_status', 1, 'ERP 票据与合同台账归档状态')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000001111', 'erp_doc_status', '草稿',   '{"en-US":"Draft"}'::jsonb,    'draft',    'info',    1, 1),
  ('00000000-0000-7000-8000-000000001112', 'erp_doc_status', '审批中', '{"en-US":"Pending"}'::jsonb,  'pending',  'warning', 2, 1),
  ('00000000-0000-7000-8000-000000001113', 'erp_doc_status', '已驳回', '{"en-US":"Rejected"}'::jsonb, 'rejected', 'danger',  3, 1),
  ('00000000-0000-7000-8000-000000001114', 'erp_doc_status', '已审核', '{"en-US":"Approved"}'::jsonb, 'approved', 'success', 4, 1),
  ('00000000-0000-7000-8000-000000001115', 'erp_doc_status', '已作废', '{"en-US":"Voided"}'::jsonb,   'voided',   'info',    5, 1),

  ('00000000-0000-7000-8000-000000001121', 'erp_exec_status', '未执行',   '{"en-US":"Not Started"}'::jsonb, 'none',    'info',    1, 1),
  ('00000000-0000-7000-8000-000000001122', 'erp_exec_status', '部分执行', '{"en-US":"Partial"}'::jsonb,     'partial', 'warning', 2, 1),
  ('00000000-0000-7000-8000-000000001123', 'erp_exec_status', '执行完毕', '{"en-US":"Completed"}'::jsonb,   'done',    'success', 3, 1),

  ('00000000-0000-7000-8000-000000001131', 'erp_source_channel', '人工录入', '{"en-US":"Manual"}'::jsonb, 'manual', 'info',    1, 1),
  ('00000000-0000-7000-8000-000000001132', 'erp_source_channel', '上游下推', '{"en-US":"Push"}'::jsonb,   'push',   'primary', 2, 1),
  ('00000000-0000-7000-8000-000000001133', 'erp_source_channel', 'Excel导入','{"en-US":"Import"}'::jsonb, 'import', 'warning', 3, 1),
  ('00000000-0000-7000-8000-000000001134', 'erp_source_channel', 'AI/MCP',  '{"en-US":"AI/MCP"}'::jsonb, 'mcp',    'danger',  4, 1),
  ('00000000-0000-7000-8000-000000001135', 'erp_source_channel', '系统自动', '{"en-US":"System"}'::jsonb, 'system', 'success', 5, 1),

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
  ('00000000-0000-7000-8000-000000001153', 'erp_doc_action', '确认AI草稿','{"en-US":"Confirm AI"}'::jsonb, 'confirm_ai', 'success', 13, 1),
  ('00000000-0000-7000-8000-000000001154', 'erp_doc_action', '上传凭证',  '{"en-US":"Upload Attachment"}'::jsonb, 'attach_add',    'primary', 14, 1),
  ('00000000-0000-7000-8000-000000001155', 'erp_doc_action', '删除凭证',  '{"en-US":"Remove Attachment"}'::jsonb, 'attach_remove', 'warning', 15, 1),

  ('00000000-0000-7000-8000-000000001161', 'bill_attachment_category', '合同协议',      '{"en-US":"Contract"}'::jsonb,        'contract',        'primary', 1, 1),
  ('00000000-0000-7000-8000-000000001162', 'bill_attachment_category', '发票凭证',      '{"en-US":"Invoice"}'::jsonb,         'invoice',         'success', 2, 1),
  ('00000000-0000-7000-8000-000000001163', 'bill_attachment_category', '送货/物流回单', '{"en-US":"Delivery Note"}'::jsonb,   'delivery_note',   'warning', 3, 1),
  ('00000000-0000-7000-8000-000000001164', 'bill_attachment_category', '收付款回单',    '{"en-US":"Payment Voucher"}'::jsonb, 'payment_voucher', 'info',    4, 1),
  ('00000000-0000-7000-8000-000000001165', 'bill_attachment_category', '质检报告',      '{"en-US":"Quality Cert"}'::jsonb,    'quality_cert',    'primary', 5, 1),
  ('00000000-0000-7000-8000-000000001167', 'bill_attachment_category', '电商订单',      '{"en-US":"E-Commerce Order"}'::jsonb,'ec_order',        'warning', 6, 1),
  ('00000000-0000-7000-8000-000000001168', 'bill_attachment_category', '实体小票',      '{"en-US":"Store Receipt"}'::jsonb,   'receipt_ticket',  'info',    7, 1),
  ('00000000-0000-7000-8000-000000001166', 'bill_attachment_category', '其他附件',      '{"en-US":"Other"}'::jsonb,           'other',           'info',    8, 1),

  ('00000000-0000-7000-8000-000000001171', 'bill_voucher_status', '待补传', '{"en-US":"Pending File"}'::jsonb, 'pending_file', 'warning', 1, 1),
  ('00000000-0000-7000-8000-000000001172', 'bill_voucher_status', '已归档', '{"en-US":"Archived"}'::jsonb,     'archived',     'success', 2, 1),
  ('00000000-0000-7000-8000-000000001173', 'bill_voucher_status', '已作废', '{"en-US":"Voided"}'::jsonb,       'voided',       'info',    3, 1)
ON CONFLICT (id) DO NOTHING;

-- 3. 预置核心单据转换规则（BOTP）
INSERT INTO bill_convert_rule (id, rule_code, name, src_type, tgt_type, enabled, merge_policy, split_policy, over_tolerance, require_src_approved, field_mapping, remark)
VALUES
  ('00000000-0000-7000-8000-000000001201', 'pur_req_to_po',          '采购申请转采购订单', 'pur_requisition', 'pur_order',    true, 'by_partner', 'by_supplier',  0, true, '{}'::jsonb, '采购申请下推采购订单'),
  ('00000000-0000-7000-8000-000000001202', 'pur_po_to_receive',      '采购订单转采购收料', 'pur_order',       'pur_receive',  true, 'by_partner', 'none',         0, true, '{}'::jsonb, '采购订单下推采购收料单'),
  ('00000000-0000-7000-8000-000000001212', 'pur_receive_to_receipt', '采购收料转采购入库', 'pur_receive',     'pur_receipt',  true, 'by_partner', 'none',         0, true, '{}'::jsonb, '采购收料单需入库行下推采购入库单'),
  ('00000000-0000-7000-8000-000000001203', 'pur_po_to_receipt',      '采购订单转采购入库', 'pur_order',       'pur_receipt',  true, 'by_partner', 'none',         0, true, '{}'::jsonb, '采购订单直接下推采购入库单'),
  ('00000000-0000-7000-8000-000000001204', 'pur_receipt_to_return', '采购入库转采购退料', 'pur_receipt',     'pur_return',   true, 'none',       'none',         0, true, '{}'::jsonb, '基于原入库单行退料'),
  ('00000000-0000-7000-8000-000000001205', 'sal_quote_to_order',    '销售报价转销售订单', 'sal_quotation',   'sal_order',    true, 'none',       'none',         0, true, '{}'::jsonb, '销售报价下推销售订单'),
  ('00000000-0000-7000-8000-000000001206', 'sal_order_to_outbound', '销售订单转销售出库', 'sal_order',       'sal_outbound', true, 'by_partner', 'by_warehouse', 0, true, '{}'::jsonb, '销售订单下推销售出库单'),
  ('00000000-0000-7000-8000-000000001207', 'sal_outbound_to_return','销售出库转销售退货', 'sal_outbound',    'sal_return',   true, 'none',       'none',         0, true, '{}'::jsonb, '基于原出库单行退货'),
  ('00000000-0000-7000-8000-000000001210', 'mfg_order_to_pick',     '生产订单转生产领料', 'mfg_order',       'mfg_pick',     true, 'none',       'by_warehouse', 0, true, '{}'::jsonb, '生产订单下推领料单'),
  ('00000000-0000-7000-8000-000000001211', 'mfg_order_to_receipt',  '生产订单转完工入库', 'mfg_order',       'mfg_receipt',  true, 'none',       'none',         0, true, '{}'::jsonb, '生产订单下推完工入库单')
ON CONFLICT (id) DO NOTHING;
