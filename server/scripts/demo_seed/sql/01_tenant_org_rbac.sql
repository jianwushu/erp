-- ============================================================================
-- WP-22 演示租户种子数据 01：租户、组织部门、8 类角色与账号、仓库权限、MCP 演示 PAT
-- 租户 ID: 00000000-0000-7000-8000-000000000099 (demo_mfg / 星辰智能制造有限公司)
-- 所有演示账号统一初始密码: Admin@123
-- 幂等可重复执行（ON CONFLICT DO NOTHING）
-- ============================================================================

-- 1. 创建独立演示租户（与平台内置租户 00000000-0000-7000-8000-000000000001 完全隔离）
INSERT INTO sys_tenant (id, code, name, domain, contact_name, contact_phone, status, remark)
VALUES (
  '00000000-0000-7000-8000-000000000099',
  'demo_mfg',
  '星辰智能制造有限公司',
  '',
  '张明',
  '13800138099',
  1,
  'ERP 全模块演示租户（可由 cleanup_demo_tenant.sql 一键安全移除）'
)
ON CONFLICT (id) DO NOTHING;

-- 2. 组织部门树（6 个部门）
INSERT INTO sys_dept (id, tenant_id, parent_id, ancestors, name, sort, leader, phone, email, status)
VALUES
  ('00000099-0000-7000-8000-000100000001', '00000000-0000-7000-8000-000000000099', NULL, '{}'::uuid[], '星辰智能制造总部', 1, '张明', '13800138001', 'ceo@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '采购部', 2, '王磊', '13800138003', 'pur@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '销售部', 3, '赵敏', '13800138005', 'sal@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '仓储物流部', 4, '孙强', '13800138006', 'wh@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '计划生产部', 5, '周涛', '13800138007', 'mfg@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000006', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '财务部', 6, '吴芳', '13800138008', 'fin@xingchen-demo.cn', 1)
ON CONFLICT (id) DO NOTHING;

-- 3. 8 类业务角色（data_scope: 1=全部, 3=本部门及以下, 4=本部门, 5=仅本人）
INSERT INTO sys_role (id, tenant_id, name, code, sort, data_scope, status, is_builtin, remark)
VALUES
  ('00000099-0000-7000-8000-000100010001', '00000000-0000-7000-8000-000000000099', '租户管理员',   'demo_admin',    1, 1, 1, true,  '演示租户全权限管理员（含所有模块与字段权限）'),
  ('00000099-0000-7000-8000-000100010002', '00000000-0000-7000-8000-000000000099', '采购专员',     'pur_buyer',     2, 4, 1, false, '采购日常制单、询比价与入库，可见采购价'),
  ('00000099-0000-7000-8000-000100010003', '00000000-0000-7000-8000-000000000099', '采购经理',     'pur_manager',   3, 1, 1, false, '采购审批、定标与供应商考评，可见采购价与库存成本'),
  ('00000099-0000-7000-8000-000100010004', '00000000-0000-7000-8000-000000000099', '销售专员',     'sal_rep',       4, 4, 1, false, '商机/报价/销售订单制单，可见销售价，不可见成本与毛利'),
  ('00000099-0000-7000-8000-000100010005', '00000000-0000-7000-8000-000000000099', '销售经理',     'sal_manager',   5, 1, 1, false, '销售审批与特批，可见销售价、库存成本与毛利'),
  ('00000099-0000-7000-8000-000100010006', '00000000-0000-7000-8000-000000000099', '成品仓管员',   'wh_keeper',     6, 4, 1, false, '仅授权成品仓(WH-FG)且无价格/成本/毛利字段权限，用于验证 L4 仓权与 L5 脱敏'),
  ('00000099-0000-7000-8000-000100010007', '00000000-0000-7000-8000-000000000099', '计划生产主管', 'plan_mfg_lead', 7, 1, 1, false, '负责 MRP 运算、计划投放与生产工单执行，可见库存成本'),
  ('00000099-0000-7000-8000-000100010008', '00000000-0000-7000-8000-000000000099', '财务专员',     'fin_staff',     8, 1, 1, false, '负责应收应付、收付款核销、凭证与关账，可见全量价格成本')
ON CONFLICT (id) DO NOTHING;

-- 4. 8 个预设演示账号（统一密码: Admin@123）
INSERT INTO sys_user (id, tenant_id, dept_id, username, password_hash, nickname, email, phone, gender, status, remark)
VALUES
  ('00000099-0000-7000-8000-000100020001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', 'demo_admin', '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '张明（管理员）',   'admin@xingchen-demo.cn', '13800138001', 'male',   1, '租户管理员'),
  ('00000099-0000-7000-8000-000100020002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000002', 'pur_buyer',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '李静（采购专员）', 'buyer@xingchen-demo.cn', '13800138002', 'female', 1, '采购专员'),
  ('00000099-0000-7000-8000-000100020003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000002', 'pur_mgr',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '王磊（采购经理）', 'purmgr@xingchen-demo.cn','13800138003', 'male',   1, '采购经理'),
  ('00000099-0000-7000-8000-000100020004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000003', 'sal_rep',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '陈晨（销售专员）', 'salrep@xingchen-demo.cn','13800138004', 'male',   1, '销售专员'),
  ('00000099-0000-7000-8000-000100020005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000003', 'sal_mgr',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '赵敏（销售经理）', 'salmgr@xingchen-demo.cn','13800138005', 'female', 1, '销售经理'),
  ('00000099-0000-7000-8000-000100020006', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000004', 'wh_keeper',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '孙强（成品仓管）', 'wh@xingchen-demo.cn',    '13800138006', 'male',   1, '仅授权成品仓且无价格成本权限'),
  ('00000099-0000-7000-8000-000100020007', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000005', 'plan_lead',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '周涛（计划生产）', 'plan@xingchen-demo.cn',  '13800138007', 'male',   1, '计划生产主管'),
  ('00000099-0000-7000-8000-000100020008', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000006', 'fin_staff',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '吴芳（财务专员）', 'fin@xingchen-demo.cn',   '13800138008', 'female', 1, '财务专员')
ON CONFLICT (id) DO NOTHING;

-- 5. 用户-角色关联
INSERT INTO sys_user_role (tenant_id, user_id, role_id)
VALUES
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020001', '00000099-0000-7000-8000-000100010001'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020002', '00000099-0000-7000-8000-000100010002'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020003', '00000099-0000-7000-8000-000100010003'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100010004'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020005', '00000099-0000-7000-8000-000100010005'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020006', '00000099-0000-7000-8000-000100010006'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020007', '00000099-0000-7000-8000-000100010007'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020008', '00000099-0000-7000-8000-000100010008')
ON CONFLICT (user_id, role_id) DO NOTHING;

-- 6. 角色-菜单权限授权（按模块和 L5 字段权限精确分配）
-- 6.1 租户管理员：授予除平台租户管理外的所有菜单与全部字段权限
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010001', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL AND m.module <> 'tenant'
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.2 采购专员：pur + mdm(基础) + inv(查看) + bill(工作台/追溯) + workflow + message + file + impexp + erp:field:pur_price/partner_contact
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010002', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.module IN ('pur', 'mdm', 'workflow', 'message', 'file', 'impexp')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:ai_draft:list', 'inv:stock:list', 'inv:ledger:list', 'erp:field:pur_price', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.3 采购经理：同采购专员 + erp:field:inv_cost + bill:ai_draft:confirm
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010003', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.module IN ('pur', 'mdm', 'workflow', 'message', 'file', 'impexp')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:ai_draft:list', 'bill:ai_draft:confirm', 'inv:stock:list', 'inv:ledger:list', 'erp:field:pur_price', 'erp:field:inv_cost', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.4 销售专员：sal + mdm + workflow + message + file + impexp + erp:field:sal_price/partner_contact（无成本与毛利权限）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010004', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.module IN ('sal', 'mdm', 'workflow', 'message', 'file', 'impexp')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:ai_draft:list', 'inv:stock:list', 'erp:field:sal_price', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.5 销售经理：同销售专员 + erp:field:inv_cost + erp:field:margin + bill:ai_draft:confirm
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010005', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.module IN ('sal', 'mdm', 'workflow', 'message', 'file', 'impexp')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:ai_draft:list', 'bill:ai_draft:confirm', 'inv:stock:list', 'erp:field:sal_price', 'erp:field:inv_cost', 'erp:field:margin', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.6 成品仓管员：inv + mdm(基础) + message + file（严禁授予任何 erp:field:* 价格/成本/毛利权限！）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010006', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.module IN ('inv', 'message', 'file')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'mdm:item:list', 'mdm:warehouse:list', 'mdm:location:list')
    OR (m.module IN ('bill', 'mdm') AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.7 计划生产主管：plan + mfg + mdm + inv + workflow + message + file + impexp + erp:field:inv_cost
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010007', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.module IN ('plan', 'mfg', 'mdm', 'inv', 'workflow', 'message', 'file', 'impexp')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'erp:field:inv_cost')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.8 财务专员：fin + bill + inv + pur/sal 只读 + workflow + message + file + impexp + 全部 erp:field:*
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010008', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.module IN ('fin', 'bill', 'workflow', 'message', 'file', 'impexp')
    OR m.perms LIKE 'erp:field:%'
    OR m.perms IN ('inv:stock:list', 'inv:ledger:list', 'inv:period:list', 'pur:order:list', 'pur:receipt:list', 'sal:order:list', 'sal:outbound:list', 'mdm:supplier:list', 'mdm:customer:list')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 7. L4 仓库权限扩展配置（wh_keeper 仅授权成品仓 WH-FG，其他角色全仓）
INSERT INTO mdm_role_ext (id, tenant_id, role_id, all_warehouse)
VALUES
  ('00000099-0000-7000-8000-000100040001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010001', true),
  ('00000099-0000-7000-8000-000100040002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010002', true),
  ('00000099-0000-7000-8000-000100040003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010003', true),
  ('00000099-0000-7000-8000-000100040004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010004', true),
  ('00000099-0000-7000-8000-000100040005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010005', true),
  ('00000099-0000-7000-8000-000100040006', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010006', false),
  ('00000099-0000-7000-8000-000100040007', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010007', true),
  ('00000099-0000-7000-8000-000100040008', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010008', true)
ON CONFLICT (id) DO NOTHING;

-- 成品仓管员仅绑定 WH-FG (00000099-0000-7000-8000-000300060002)
INSERT INTO mdm_role_warehouse (id, tenant_id, role_id, warehouse_id)
VALUES (
  '00000099-0000-7000-8000-000100050001',
  '00000000-0000-7000-8000-000000000099',
  '00000099-0000-7000-8000-000100010006',
  '00000099-0000-7000-8000-000300060002'
)
ON CONFLICT (id) DO NOTHING;

-- 8. 2 个 MCP 演示 PAT（明文见 demo_seed/README.md，使用 PG 内置 sha256() 计算哈希）
INSERT INTO mcp_token (id, tenant_id, user_id, name, token_prefix, token_hash, allow_write, max_sensitivity, allowed_tools, allowed_perms, status, remark, created_by)
VALUES
  (
    '00000099-0000-7000-8000-000100030001',
    '00000000-0000-7000-8000-000000000099',
    '00000099-0000-7000-8000-000100020001',
    'AI 助手演示令牌 (S1 默认)',
    'ba_pat_demo_s1_r',
    encode(sha256('ba_pat_demo_s1_readonly_2026_xingchen_erp01'::bytea), 'hex'),
    true,
    'S1',
    '[]'::jsonb,
    '[]'::jsonb,
    1,
    '演示默认 S1 令牌（允许查询 S0/S1 与生成单据草稿，价税成本自动脱敏）',
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000100030002',
    '00000000-0000-7000-8000-000000000099',
    '00000099-0000-7000-8000-000100020008',
    'AI 财务分析令牌 (S2 含价税)',
    'ba_pat_demo_s2_f',
    encode(sha256('ba_pat_demo_s2_finance_2026_xingchen_erp02'::bytea), 'hex'),
    false,
    'S2',
    '[]'::jsonb,
    '[]'::jsonb,
    1,
    '演示授权 S2 只读令牌（可查看价税金额，不可写单）',
    '00000099-0000-7000-8000-000100020001'
  )
ON CONFLICT (id) DO NOTHING;
