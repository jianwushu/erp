-- ============================================================================
-- ERP 演示租户种子数据 01：租户、组织部门、8 类角色与账号、L4 仓库权限、MCP 演示 PAT
-- 采购内控（模式 B · 收发分离）：采购专员无定标权、无入库/退料制单权、无订单下推入库权；
-- 采购经理保留入库/退料查询但不制单/不审核；入库/退料由「仓库主管（wh_manager）」全程制单并审核过账。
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
  'ERP 基础资料演示租户（可由 cleanup_demo_tenant.sql 一键安全移除）'
)
ON CONFLICT (id) DO NOTHING;

-- 2. 组织部门树（5 个部门，对应当前采购/销售/仓储/生产模块）
INSERT INTO sys_dept (id, tenant_id, parent_id, ancestors, name, sort, leader, phone, email, status)
VALUES
  ('00000099-0000-7000-8000-000100000001', '00000000-0000-7000-8000-000000000099', NULL, '{}'::uuid[], '星辰智能制造总部', 1, '张明', '13800138001', 'ceo@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '采购部', 2, '王磊', '13800138003', 'pur@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '销售部', 3, '赵敏', '13800138005', 'sal@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '仓储物流部', 4, '孙强', '13800138006', 'wh@xingchen-demo.cn', 1),
  ('00000099-0000-7000-8000-000100000005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', ARRAY['00000099-0000-7000-8000-000100000001']::uuid[], '生产部', 5, '周涛', '13800138007', 'mfg@xingchen-demo.cn', 1)
ON CONFLICT (id) DO NOTHING;

-- 3. 8 类业务角色（data_scope: 1=全部, 2=自定义部门, 3=本部门, 4=本部门及以下, 5=仅本人）
INSERT INTO sys_role (id, tenant_id, name, code, sort, data_scope, status, is_builtin, remark)
VALUES
  ('00000099-0000-7000-8000-000100010001', '00000000-0000-7000-8000-000000000099', '租户管理员', 'demo_admin',  1, 1, 1, true,  '演示租户全权限管理员（含所有模块与字段权限）'),
  ('00000099-0000-7000-8000-000100010002', '00000000-0000-7000-8000-000000000099', '采购专员',   'pur_buyer',   2, 1, 1, false, '采购日常制单、订单/入库/退料，可见采购价'),
  ('00000099-0000-7000-8000-000100010003', '00000000-0000-7000-8000-000000000099', '采购经理',   'pur_manager', 3, 1, 1, false, '采购审批与订单变更审核，可见采购价与库存成本'),
  ('00000099-0000-7000-8000-000100010004', '00000000-0000-7000-8000-000000000099', '销售专员',   'sal_rep',     4, 4, 1, false, '销售报价/订单/出库制单，可见销售价，不可见成本与毛利'),
  ('00000099-0000-7000-8000-000100010005', '00000000-0000-7000-8000-000000000099', '销售经理',   'sal_manager', 5, 4, 1, false, '销售审批与订单变更审核，可见销售价、库存成本与毛利'),
  ('00000099-0000-7000-8000-000100010006', '00000000-0000-7000-8000-000000000099', '成品仓管员', 'wh_keeper',   6, 4, 1, false, '仅授权成品仓(WH-FG)且无价格/成本/毛利字段权限，用于验证 L4 仓权与 L5 脱敏'),
  ('00000099-0000-7000-8000-000100010007', '00000000-0000-7000-8000-000000000099', '生产主管',   'mfg_lead',    7, 4, 1, false, '负责 BOM 维护、生产工单、领退料与完工入库，可见库存成本'),
  ('00000099-0000-7000-8000-000100010008', '00000000-0000-7000-8000-000000000099', '仓库主管',   'wh_manager',  8, 1, 1, false, '采购收发分离：由仓库从采购订单下推入库，负责入库/退料制单与审核过账，无采购价字段权限')
ON CONFLICT (id) DO NOTHING;

-- 4. 8 个预设演示账号（统一密码: Admin@123）
INSERT INTO sys_user (id, tenant_id, dept_id, username, password_hash, nickname, email, phone, gender, status, remark)
VALUES
  ('00000099-0000-7000-8000-000100020001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', 'demo_admin', '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '张明（管理员）',   'admin@xingchen-demo.cn',  '13800138001', 'male',   1, '租户管理员'),
  ('00000099-0000-7000-8000-000100020002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000002', 'pur_buyer',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '李静（采购专员）', 'buyer@xingchen-demo.cn',  '13800138002', 'female', 1, '采购专员'),
  ('00000099-0000-7000-8000-000100020003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000002', 'pur_mgr',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '王磊（采购经理）', 'purmgr@xingchen-demo.cn', '13800138003', 'male',   1, '采购经理'),
  ('00000099-0000-7000-8000-000100020004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000003', 'sal_rep',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '陈晨（销售专员）', 'salrep@xingchen-demo.cn', '13800138004', 'male',   1, '销售专员'),
  ('00000099-0000-7000-8000-000100020005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000003', 'sal_mgr',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '赵敏（销售经理）', 'salmgr@xingchen-demo.cn', '13800138005', 'female', 1, '销售经理'),
  ('00000099-0000-7000-8000-000100020006', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000004', 'wh_keeper',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '孙强（成品仓管）', 'wh@xingchen-demo.cn',     '13800138006', 'male',   1, '仅授权成品仓且无价格成本权限'),
  ('00000099-0000-7000-8000-000100020007', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000005', 'mfg_lead',   '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '周涛（生产主管）', 'mfg@xingchen-demo.cn',    '13800138007', 'male',   1, '生产主管'),
  ('00000099-0000-7000-8000-000100020008', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000004', 'wh_mgr',     '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '钱伟（仓库主管）', 'whmgr@xingchen-demo.cn', '13800138008', 'male',   1, '仓库主管（采购收发分离）')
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

-- 6.2 采购专员：pur + mdm + inv(查看) + bill(工作台/追溯) + workflow + message + file + impexp + mcp(个人令牌/调用) + erp:field:pur_price/pur_est_price/partner_contact
--     审批动作（*:audit / *:unaudit）归采购经理与租户管理员，采购专员只能「提交审批」。
--     收发分离：采购专员无定标权（pur:rfq:award）、无订单下推入库权（pur:order:push）、无入库/退料制单权（receipt/return 的 add/edit/remove/push）；入库/退料仅保留 list 查询跟踪。
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010002', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id IN ('00000000-0000-7000-8000-000000004000', '00000000-0000-7000-8000-000000003900'))) AND m.perms NOT LIKE '%:audit' AND m.perms NOT LIKE '%:unaudit'
      AND m.perms NOT IN ('pur:rfq:award', 'pur:order:push', 'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:push', 'pur:return:add', 'pur:return:edit', 'pur:return:remove'))
    OR m.module IN ('mdm', 'platform')
    OR (m.module = 'workflow' AND (m.id = '00000000-0000-7000-8000-000000000500' OR m.perms IN ('workflow:todo:list', 'workflow:task:handle', 'workflow:done:list', 'workflow:cc:list', 'workflow:instance:mine', 'workflow:instance:start', 'workflow:instance:withdraw', 'workflow:delegate:manage')))
    OR m.id IN ('00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list', 'bill:ai_draft:list', 'bill:attachment:upload', 'inv:stock:list', 'inv:ledger:list', 'erp:field:pur_price', 'erp:field:pur_est_price', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.2.1 幂等回收：若历史上已授予采购专员审核/反审核、定标、订单下推入库或入库/退料制单按钮，则删除（杜绝自审自批与采购代收货）
DELETE FROM sys_role_menu rm
USING sys_menu m
WHERE rm.menu_id = m.id
  AND rm.role_id = '00000099-0000-7000-8000-000100010002'
  AND m.module = 'scm' AND m.perms LIKE 'pur:%'
  AND (
    m.perms LIKE '%:audit' OR m.perms LIKE '%:unaudit'
    OR m.perms IN ('pur:rfq:award', 'pur:order:push', 'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:push', 'pur:return:add', 'pur:return:edit', 'pur:return:remove')
  );

-- 6.3 采购经理：同采购专员 + erp:field:inv_cost（含 pur_price/pur_est_price/partner_contact）+ bill:ai_draft:confirm + mcp(个人令牌/调用)
--     收发分离：采购经理保留入库/退料查询（list），但无入库/退料制单、审核、反审核、下推权，也无订单下推入库权（改由仓库主管操作）。
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010003', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id IN ('00000000-0000-7000-8000-000000004000', '00000000-0000-7000-8000-000000003900')))
      AND m.perms NOT IN ('pur:order:push', 'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:audit', 'pur:receipt:unaudit', 'pur:receipt:push', 'pur:return:add', 'pur:return:edit', 'pur:return:remove', 'pur:return:audit', 'pur:return:unaudit'))
    OR m.module IN ('mdm', 'platform')
    OR (m.module = 'workflow' AND (m.id = '00000000-0000-7000-8000-000000000500' OR m.perms IN ('workflow:todo:list', 'workflow:task:handle', 'workflow:done:list', 'workflow:cc:list', 'workflow:instance:mine', 'workflow:instance:start', 'workflow:instance:withdraw', 'workflow:delegate:manage')))
    OR m.id IN ('00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list', 'bill:ai_draft:list', 'bill:ai_draft:confirm', 'bill:attachment:upload', 'bill:attachment:delete', 'inv:stock:list', 'inv:ledger:list', 'erp:field:pur_price', 'erp:field:pur_est_price', 'erp:field:inv_cost', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.3.1 幂等回收：采购经理不得保留订单下推入库、入库/退料制单、审核、反审核与下推退料按钮（收发分离，仅保留 list 查询）
DELETE FROM sys_role_menu rm
USING sys_menu m
WHERE rm.menu_id = m.id
  AND rm.role_id = '00000099-0000-7000-8000-000100010003'
  AND m.module = 'scm' AND m.perms LIKE 'pur:%'
  AND m.perms IN ('pur:order:push', 'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:audit', 'pur:receipt:unaudit', 'pur:receipt:push', 'pur:return:add', 'pur:return:edit', 'pur:return:remove', 'pur:return:audit', 'pur:return:unaudit');

-- 6.4 销售专员：sal + mdm + workflow + message + file + impexp + mcp(个人令牌/调用) + erp:field:sal_price/partner_contact（无成本与毛利权限）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010004', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'sal:%' OR m.id IN ('00000000-0000-7000-8000-000000005000', '00000000-0000-7000-8000-000000003900'))) OR m.module IN ('mdm', 'platform')
    OR (m.module = 'workflow' AND (m.id = '00000000-0000-7000-8000-000000000500' OR m.perms IN ('workflow:todo:list', 'workflow:task:handle', 'workflow:done:list', 'workflow:cc:list', 'workflow:instance:mine', 'workflow:instance:start', 'workflow:instance:withdraw', 'workflow:delegate:manage'))))
    OR ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id = '00000000-0000-7000-8000-000000004000')) AND (m.perms IN ('pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit')))
    OR m.id IN ('00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list', 'bill:ai_draft:list', 'bill:attachment:upload', 'inv:stock:list', 'erp:field:sal_price', 'erp:field:pur_est_price', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.5 销售经理：同销售专员 + erp:field:inv_cost + erp:field:margin + bill:ai_draft:confirm + mcp(个人令牌/调用)
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010005', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'sal:%' OR m.id IN ('00000000-0000-7000-8000-000000005000', '00000000-0000-7000-8000-000000003900'))) OR m.module IN ('mdm', 'platform')
    OR (m.module = 'workflow' AND (m.id = '00000000-0000-7000-8000-000000000500' OR m.perms IN ('workflow:todo:list', 'workflow:task:handle', 'workflow:done:list', 'workflow:cc:list', 'workflow:instance:mine', 'workflow:instance:start', 'workflow:instance:withdraw', 'workflow:delegate:manage'))))
    OR ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id = '00000000-0000-7000-8000-000000004000')) AND (m.perms IN ('pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit')))
    OR m.id IN ('00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list', 'bill:ai_draft:list', 'bill:ai_draft:confirm', 'bill:attachment:upload', 'bill:attachment:delete', 'inv:stock:list', 'erp:field:sal_price', 'erp:field:pur_est_price', 'erp:field:inv_cost', 'erp:field:margin', 'erp:field:partner_contact')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.6 成品仓管员：inv + mdm(基础) + message + file + 需求侧采购申请提报（仅授予申请预估金额 erp:field:pur_est_price，严禁授予采购价/成本/毛利与 MCP 准入权限！）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010006', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'inv:%' OR m.id = '00000000-0000-7000-8000-000000003000')) OR m.module IN ('platform'))
    OR ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id = '00000000-0000-7000-8000-000000004000')) AND (m.perms IN ('pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit')))
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list', 'mdm:item:list', 'mdm:warehouse:list', 'mdm:location:list', 'erp:field:pur_est_price')
    OR (m.module IN ('bill', 'mdm') AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.7 生产主管：mfg + mdm + inv + workflow + message + file + impexp + mcp(个人令牌/调用) + erp:field:inv_cost/pur_est_price + 需求侧采购申请提报
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010007', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'mfg:%' OR m.perms LIKE 'inv:%' OR m.id IN ('00000000-0000-7000-8000-000000007000','00000000-0000-7000-8000-000000003000'))) OR m.module IN ('mdm', 'platform')
    OR (m.module = 'workflow' AND (m.id = '00000000-0000-7000-8000-000000000500' OR m.perms IN ('workflow:todo:list', 'workflow:task:handle', 'workflow:done:list', 'workflow:cc:list', 'workflow:instance:mine', 'workflow:instance:start', 'workflow:instance:withdraw', 'workflow:delegate:manage'))))
    OR ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id = '00000000-0000-7000-8000-000000004000')) AND (m.perms IN ('pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit')))
    OR m.id IN ('00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302')
    OR m.perms IN ('bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list', 'erp:field:inv_cost', 'erp:field:pur_est_price')
    OR (m.module = 'bill' AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.8 仓库主管（采购收发分离）：从采购订单下推入库，负责入库/退料制单与审核过账，全仓，无采购价/成本字段权限
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010008', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.id IN ('00000000-0000-7000-8000-000000004000', '00000000-0000-7000-8000-000000003000', '00000000-0000-7000-8000-000000003900')
    OR m.perms IN (
      'pur:requisition:list', 'pur:order:list', 'pur:order:push',
      'pur:shipment:list', 'pur:shipment:deliver',
      'pur:receipt:list', 'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:audit', 'pur:receipt:unaudit', 'pur:receipt:push',
      'pur:return:list', 'pur:return:add', 'pur:return:edit', 'pur:return:remove', 'pur:return:audit', 'pur:return:unaudit',
      'mdm:item:list', 'mdm:warehouse:list', 'mdm:location:list',
      'bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list', 'bill:attachment:upload',
      'inv:stock:list', 'inv:ledger:list'
    )
    OR m.module = 'platform'
    OR (m.module IN ('bill', 'mdm') AND m.menu_type = 'D')
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.9 幂等回收：普通业务角色不得保留工作流管理员权限（流程实例全量查询、流程定义增删改与流程设计），
--     仅保留个人审批相关权限（待办/已办/抄送/我发起的/发起/撤回/审批代理）。
DELETE FROM sys_role_menu rm
USING sys_menu m
WHERE rm.menu_id = m.id
  AND rm.role_id IN (
    '00000099-0000-7000-8000-000100010002',
    '00000099-0000-7000-8000-000100010003',
    '00000099-0000-7000-8000-000100010004',
    '00000099-0000-7000-8000-000100010005',
    '00000099-0000-7000-8000-000100010007'
  )
  AND m.module = 'workflow'
  AND m.id NOT IN (
    '00000000-0000-7000-8000-000000000500',
    '00000000-0000-7000-8000-000000000510',
    '00000000-0000-7000-8000-000000000511',
    '00000000-0000-7000-8000-000000000520',
    '00000000-0000-7000-8000-000000000525',
    '00000000-0000-7000-8000-000000000530',
    '00000000-0000-7000-8000-000000000531',
    '00000000-0000-7000-8000-000000000532',
    '00000000-0000-7000-8000-000000000535'
  );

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
    '00000099-0000-7000-8000-000100020001',
    'AI 业务分析令牌 (S2 含价税)',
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
