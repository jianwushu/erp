-- bill 单据中台模块种子数据（可重复执行，UUID 段：00000000-0000-7000-8000-0000000010xx ~ 14xx）

-- 0. 历史数据迁移：原独立模块 bill / mdm / scm / qms 已统一并入 erp，存量菜单 module 同步归口为 erp
UPDATE sys_menu
SET module = 'erp', updated_at = NOW()
WHERE module IN ('bill', 'mdm', 'scm', 'qms') AND deleted_at IS NULL;

-- 1. 一级目录「单据与配置」与二级菜单/按钮权限（与 bill/perms.go 严格一致）
INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：单据与配置
  ('00000000-0000-7000-8000-000000001000', NULL, 'erp', 'D', '单据与配置', 'bill.menu.root', '/bill', '', '', 'Files', 90, true, 1),

  -- 编码规则
  ('00000000-0000-7000-8000-000000001010', '00000000-0000-7000-8000-000000001000', 'erp', 'M', '编码规则', 'bill.menu.codeRule', 'code-rule', 'bill/code-rule/index', 'bill:code_rule:list', 'Ticket', 1, true, 1),
  ('00000000-0000-7000-8000-000000001011', '00000000-0000-7000-8000-000000001010', 'erp', 'B', '编辑编码规则', '', '', '', 'bill:code_rule:edit', '', 1, true, 1),

  -- 转换规则（BOTP）
  ('00000000-0000-7000-8000-000000001020', '00000000-0000-7000-8000-000000001000', 'erp', 'M', '转换规则', 'bill.menu.convertRule', 'convert-rule', 'bill/convert-rule/index', 'bill:convert_rule:list', 'Connection', 2, true, 1),
  ('00000000-0000-7000-8000-000000001021', '00000000-0000-7000-8000-000000001020', 'erp', 'B', '编辑转换规则', '', '', '', 'bill:convert_rule:edit', '', 1, true, 1),

  -- 业务参数
  ('00000000-0000-7000-8000-000000001040', '00000000-0000-7000-8000-000000001000', 'erp', 'M', '业务参数', 'bill.menu.param', 'param', 'bill/param/index', 'bill:param:list', 'Operation', 3, true, 1),
  ('00000000-0000-7000-8000-000000001041', '00000000-0000-7000-8000-000000001040', 'erp', 'B', '编辑业务参数', '', '', '', 'bill:param:edit', '', 1, true, 1),

  -- 每日对账报告
  ('00000000-0000-7000-8000-000000001065', '00000000-0000-7000-8000-000000001000', 'erp', 'M', '每日对账报告', 'bill.menu.reconcile', 'reconcile', 'bill/reconcile/index', 'bill:reconcile:list', 'Checked', 4, true, 1),
  ('00000000-0000-7000-8000-000000001066', '00000000-0000-7000-8000-000000001065', 'erp', 'B', '手动执行对账', '', '', '', 'bill:reconcile:run', '', 1, true, 1),

  -- 票据与合同台账（外部台账权限 bill:voucher:* 高于单据内附件权限 bill:attachment:*）
  ('00000000-0000-7000-8000-000000001090', '00000000-0000-7000-8000-000000001000', 'erp', 'M', '票据与合同', 'bill.menu.voucher', 'voucher', 'bill/voucher/index', 'bill:voucher:list', 'FolderChecked', 5, true, 1),
  ('00000000-0000-7000-8000-000000001092', '00000000-0000-7000-8000-000000001090', 'erp', 'B', '编辑票据与合同', '', '', '', 'bill:voucher:edit', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001093', '00000000-0000-7000-8000-000000001090', 'erp', 'B', '删除票据与合同', '', '', '', 'bill:voucher:delete', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000001091', '00000000-0000-7000-8000-000000001090', 'erp', 'B', '已完结单据凭证特权维护', '', '', '', 'bill:voucher:override', '', 3, true, 1),

  -- 一级目录：工作台 & AI 草稿箱
  ('00000000-0000-7000-8000-000000001080', NULL, 'erp', 'D', '工作台', 'bill.menu.workspace', '/workspace', '', '', 'Odometer', 10, true, 1),
  ('00000000-0000-7000-8000-000000001081', '00000000-0000-7000-8000-000000001080', 'erp', 'M', '供应链驾驶舱', 'bill.menu.dashboard', 'dashboard', 'bill/dashboard/index', 'bill:dashboard:view', 'DataAnalysis', 1, true, 1),
  ('00000000-0000-7000-8000-000000001082', '00000000-0000-7000-8000-000000001080', 'erp', 'M', 'AI 草稿箱', 'bill.menu.aiDrafts', 'ai-drafts', 'bill/ai-drafts/index', 'bill:ai_draft:list', 'MagicStick', 2, true, 1),
  ('00000000-0000-7000-8000-000000001083', '00000000-0000-7000-8000-000000001082', 'erp', 'B', '确认或作废AI草稿', '', '', '', 'bill:ai_draft:confirm', '', 1, true, 1),

  -- 虚拟权限分组（visible=false，侧边栏不展示，仅用于角色授权树层级归组）：单据通用能力
  ('00000000-0000-7000-8000-000000001088', '00000000-0000-7000-8000-000000001000', 'erp', 'D', '单据通用能力', '', '', '', '', 'Key', 5, false, 1),
  ('00000000-0000-7000-8000-000000001084', '00000000-0000-7000-8000-000000001088', 'erp', 'B', '单据全链路追溯', '', '', '', 'bill:trace:view', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001062', '00000000-0000-7000-8000-000000001088', 'erp', 'B', '单据动作日志查询', '', '', '', 'bill:doc_log:list', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000001085', '00000000-0000-7000-8000-000000001088', 'erp', 'B', '单据凭证/合同上传与编辑', '', '', '', 'bill:attachment:upload', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000001086', '00000000-0000-7000-8000-000000001088', 'erp', 'B', '单据凭证/合同强制删除', '', '', '', 'bill:attachment:delete', '', 4, true, 1),

  -- 虚拟权限分组（visible=false）：L5 敏感字段权限
  ('00000000-0000-7000-8000-000000001070', '00000000-0000-7000-8000-000000001000', 'erp', 'D', '数据字段权限（L5 脱敏）', '', '', '', '', 'Lock', 6, false, 1),
  ('00000000-0000-7000-8000-000000001071', '00000000-0000-7000-8000-000000001070', 'erp', 'B', '查看采购价', '', '', '', 'erp:field:pur_price', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000001072', '00000000-0000-7000-8000-000000001070', 'erp', 'B', '查看销售价', '', '', '', 'erp:field:sal_price', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000001073', '00000000-0000-7000-8000-000000001070', 'erp', 'B', '查看库存成本', '', '', '', 'erp:field:inv_cost', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000001074', '00000000-0000-7000-8000-000000001070', 'erp', 'B', '查看毛利', '', '', '', 'erp:field:margin', '', 4, true, 1),
  ('00000000-0000-7000-8000-000000001075', '00000000-0000-7000-8000-000000001070', 'erp', 'B', '查看伙伴联系方式', '', '', '', 'erp:field:partner_contact', '', 5, true, 1),
  ('00000000-0000-7000-8000-000000001076', '00000000-0000-7000-8000-000000001070', 'erp', 'B', '查看采购申请预估金额', '', '', '', 'erp:field:pur_est_price', '', 6, true, 1)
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

-- 3. 预置单据编码规则（32 条，不区分租户的通用预设；各租户按个性化要求修改即可）
INSERT INTO bill_code_rule (id, bill_type, name, prefix, date_fmt, seq_len, reset_policy, allow_gap, remark)
VALUES
  -- 单据中台扩展规则 (bill)
  ('00000000-0000-7000-8000-000000001301', 'bill_voucher_contract', '合同编号',       'ZCW', 'yyyyMMdd', 3, 'day', true,  '合同编号默认规则：ZCW + 年月日 + 3位按日重置流水号'),
  -- 采购 (pur)
  ('00000000-0000-7000-8000-000000001302', 'pur_requisition',  '采购申请单',     'PR',  'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001303', 'pur_price_list',   '采购价目表',     'PPL', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001304', 'pur_price_change', '采购价目变更单', 'PPC', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001305', 'pur_rfq',          '采购询价单',     'RFQ', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001306', 'pur_quote',        '供应商报价单',   'PQ',  'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001307', 'pur_order',        '采购订单',       'PO',  'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001308', 'pur_order_change', '采购订单变更单', 'POC', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001309', 'pur_receive',      '采购收料单',     'PRV', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001310', 'pur_receipt',      '采购入库单',     'GRN', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001311', 'pur_return',       '采购退料单',     'PRT', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001312', 'pur_shipment',     '采购发运单',     'PSH', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  -- 销售 (sal)
  ('00000000-0000-7000-8000-000000001313', 'sal_quotation',    '销售报价单',     'SQ',  'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001314', 'sal_price_list',   '销售价目表',     'SPL', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001315', 'sal_price_change', '销售价目变更单', 'SPC', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001316', 'sal_order',        '销售订单',       'SO',  'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001317', 'sal_order_change', '销售订单变更单', 'SOC', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001318', 'sal_outbound',     '销售出库单',     'SOT', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001319', 'sal_shipment',     '发运物流单',     'SHP', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001320', 'sal_return',       '销售退货单',     'SRT', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  -- 库存 (inv)
  ('00000000-0000-7000-8000-000000001321', 'inv_init',         '期初库存单',     'INI', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001322', 'inv_other_in',     '其他入库单',     'OIN', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001323', 'inv_other_out',    '其他出库单',     'OOT', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001324', 'inv_transfer',     '调拨单',         'TRF', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001325', 'inv_count_plan',   '盘点方案',       'CNP', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001326', 'inv_count',        '盘点单',         'CNT', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001327', 'inv_count_diff',   '盘盈盘亏单',     'CND', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001333', 'inv_requisition',  '领用申请单',     'IRQ', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  -- 生产 (mfg)
  ('00000000-0000-7000-8000-000000001328', 'mfg_order',        '生产订单',       'MO',  'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001329', 'mfg_order_change', '生产订单变更单', 'MOC', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001330', 'mfg_pick',         '生产领料单',     'MPK', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001331', 'mfg_return',       '生产退料单',     'MRT', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则'),
  ('00000000-0000-7000-8000-000000001332', 'mfg_receipt',      '生产入库单',     'MRC', 'yyyyMMdd', 4, 'day', false, '系统预置编码规则')
ON CONFLICT DO NOTHING;

-- 4. 预置采购流程管控规则（仅保留 4 条采购路线开关与超收容差；拆单/合单全由前台手动作业）
INSERT INTO bill_convert_rule (id, rule_code, name, src_type, tgt_type, enabled, merge_policy, split_policy, over_tolerance, require_src_approved, field_mapping, remark)
VALUES
  ('00000000-0000-7000-8000-000000001201', 'pur_req_to_po',          '采购申请转采购订单', 'pur_requisition', 'pur_order',   true, 'none', 'none', 0, true, '{}'::jsonb, '采购申请下推采购订单（停用时强制请购先走询比价）'),
  ('00000000-0000-7000-8000-000000001202', 'pur_po_to_receive',      '采购订单转采购收料', 'pur_order',       'pur_receive', true, 'none', 'none', 0, true, '{}'::jsonb, '采购订单下推采购收料单（支持配置超收容差）'),
  ('00000000-0000-7000-8000-000000001212', 'pur_receive_to_receipt', '采购收料转采购入库', 'pur_receive',     'pur_receipt', true, 'none', 'none', 0, true, '{}'::jsonb, '采购收料单需入库行下推采购入库单（支持配置超收容差）'),
  ('00000000-0000-7000-8000-000000001203', 'pur_po_to_receipt',      '采购订单转采购入库', 'pur_order',       'pur_receipt', true, 'none', 'none', 0, true, '{}'::jsonb, '采购订单直接下推采购入库单（停用时强制先收料后入库）')
ON CONFLICT DO NOTHING;

-- 5. 预置业务参数（20 条，不区分租户的通用预设；各租户按个性化要求修改即可）
INSERT INTO bill_param (id, param_key, module, name, value_type, param_value, options, remark)
VALUES
  ('00000000-0000-7000-8000-000000001401', 'bill.price.tax_included',           'bill', '默认按含税单价录入',         'bool',    'true',    '[]'::jsonb, '单据行默认以含税单价录入并反推未税单价'),
  ('00000000-0000-7000-8000-000000001402', 'bill.push.over_tolerance',          'bill', '下推超额容差(%)',            'decimal', '0',       '[]'::jsonb, '全局默认下推超额容差百分比，转换规则或物料可覆盖'),
  ('00000000-0000-7000-8000-000000001403', 'bill.voucher.post_done_grace_days', 'bill', '完结单据补传凭证宽限天数',   'int',     '0',       '[]'::jsonb, '单据完结后允许普通用户一次性补传待归档文件的天数，0 表示完结即锁定'),
  ('00000000-0000-7000-8000-000000001404', 'inv.cost.scope',                    'inv',  '库存成本核算范围',           'enum',    'tenant',  '["tenant","warehouse"]'::jsonb, 'tenant 全局移动加权 / warehouse 按仓库移动加权'),
  ('00000000-0000-7000-8000-000000001405', 'inv.allow_negative',                'inv',  '允许负库存出库',             'bool',    'false',   '[]'::jsonb, '全局负库存开关（仓库级可覆盖为更严格）'),
  ('00000000-0000-7000-8000-000000001406', 'pur.tax.deductible',                'pur',  '采购进项税可抵扣',           'bool',    'true',    '[]'::jsonb, 'true 时入库成本取未税金额，false 时取价税合计'),
  ('00000000-0000-7000-8000-000000001407', 'pur.compare.weight_price',          'pur',  '采购比价价格权重',           'decimal', '60',      '[]'::jsonb, '候选供应商比价综合评分的价格权重'),
  ('00000000-0000-7000-8000-000000001408', 'pur.compare.weight_lead',           'pur',  '采购比价交期权重',           'decimal', '20',      '[]'::jsonb, '候选供应商比价综合评分的交期权重'),
  ('00000000-0000-7000-8000-000000001409', 'pur.compare.weight_credit',         'pur',  '采购比价信誉权重',           'decimal', '20',      '[]'::jsonb, '候选供应商比价综合评分的供应商信誉权重'),
  ('00000000-0000-7000-8000-000000001410', 'sal.margin.min_rate',               'sal',  '销售最低毛利率红线(%)',      'decimal', '10',      '[]'::jsonb, '低于该毛利率时销售订单标记为低毛利（lowMargin）'),
  ('00000000-0000-7000-8000-000000001411', 'sal.order.reserve_on_approve',      'sal',  '销售订单审核后自动锁库',     'bool',    'true',    '[]'::jsonb, 'true 时销售订单审核通过后自动执行库存硬预留'),
  ('00000000-0000-7000-8000-000000001412', 'sal.order.reserve_partial',         'sal',  '销售锁库允许部分预留',       'bool',    'true',    '[]'::jsonb, '现货不足时是否允许按可用量部分锁库'),
  ('00000000-0000-7000-8000-000000001417', 'sal.delivery.sender_company',       'sal',  '送货单默认送货单位',         'string',  '',        '[]'::jsonb, '销售出库/送货单打印默认送货单位（留空时自动取当前租户或顶级部门名称）'),
  ('00000000-0000-7000-8000-000000001418', 'sal.delivery.sender_contact',       'sal',  '送货单默认送货联系人',       'string',  '',        '[]'::jsonb, '销售出库/送货单打印默认送货联系人（留空时自动取发货仓库负责人、租户联系人或制单人）'),
  ('00000000-0000-7000-8000-000000001419', 'sal.delivery.sender_phone',         'sal',  '送货单默认送货联系电话',     'string',  '',        '[]'::jsonb, '销售出库/送货单打印默认送货联系电话（留空时自动取发货仓库负责人或租户联系电话）'),
  ('00000000-0000-7000-8000-000000001420', 'sal.delivery.sender_address',       'sal',  '送货单默认送货联系地址',     'string',  '',        '[]'::jsonb, '销售出库/送货单打印默认送货联系地址（留空时自动取发货仓库地址）'),
  ('00000000-0000-7000-8000-000000001413', 'mfg.order.auto_release_on_approve', 'mfg',  '生产订单审核后自动下达预扣', 'bool',    'true',    '[]'::jsonb, 'true 时生产订单审批通过后自动执行下达并预扣库存'),
  ('00000000-0000-7000-8000-000000001414', 'mfg.reserve.mode',                  'mfg',  '生产预扣模式',               'enum',    'partial', '["partial","strict"]'::jsonb, 'partial 有多少扣多少并触发缺料处理 / strict 齐套才允许下达'),
  ('00000000-0000-7000-8000-000000001415', 'mfg.shortage.buffer_days',          'mfg',  '缺料采购提前缓冲天数',       'int',     '2',       '[]'::jsonb, '人工触发缺料补采时，采购申请需求日期 = 工单开工日 - 缓冲天数'),
  ('00000000-0000-7000-8000-000000001416', 'mfg.pick.allow_over',               'mfg',  '允许生产超领',               'bool',    'true',    '[]'::jsonb, '允许超过工单BOM应领数量领料（超领触发审批条件 overPick=true）')
ON CONFLICT DO NOTHING;

-- 6. 存量库幂等清理：移除已下线/未使用的编码规则、转换规则与业务参数
DELETE FROM bill_code_rule
WHERE bill_type IN ('mdm_item', 'mdm_supplier', 'mdm_customer', 'mdm_bom', 'pur_rfq_award');

DELETE FROM bill_convert_rule
WHERE rule_code NOT IN (
  'pur_req_to_po', 'pur_po_to_receive', 'pur_receive_to_receipt', 'pur_po_to_receipt'
);

DELETE FROM bill_param
WHERE param_key IN ('erp.mcp.max_sensitivity', 'mfg.shortage.action');
