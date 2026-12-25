-- ============================================================================
-- ERP 演示租户种子数据 01：租户、组织部门、9 类角色与账号（基础用户+业务岗位多角色叠加）、L4 仓库权限、MCP 演示 PAT
-- 权限治理原则：
--   1. 「基础用户 (user)」承载全员共用的工作流个人审批（8 项）+ 站内消息 + 工作台基础查看；
--   2. 业务角色仅配置本岗位专属权限，不重复堆砌公共权限；一人可绑定多个角色实现权限叠加；
--   3. 「附件管理 (file:*)」与「推送渠道管理」仅管理员拥有；物料/BOM 图纸与单据凭证删除严格分级管控；
--   4. 采购内控（模式 B · 收发分离）：采购专员无定标/入库/退料制单/审核权；入库/退料由仓库主管全权执行。
-- 租户 ID: 00000000-0000-7000-8000-000000000099 (demo_mfg / 星辰智能制造有限公司)
-- 所有演示账号统一初始密码: Admin@123
-- 幂等可重复执行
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

-- 3. 9 类角色（1 管理员 + 1 基础用户 + 7 业务岗位角色；支持一人多角色叠加；幂等更新数据权限）
INSERT INTO sys_role (id, tenant_id, name, code, sort, data_scope, status, is_builtin, remark)
VALUES
  ('00000099-0000-7000-8000-000100010001', '00000000-0000-7000-8000-000000000099', '租户管理员', 'super_admin', 1, 1, 1, true,  '演示租户内置超级管理员（权限短路全量可见，无需 role_menu）'),
  ('00000099-0000-7000-8000-000100010009', '00000000-0000-7000-8000-000000000099', '基础用户',   'user',        2, 5, 1, false, '仅本人数据权限：全员基础权限包（工作流个人审批 + 站内消息 + 工作台追溯，支持与其他业务角色叠加）'),
  ('00000099-0000-7000-8000-000100010002', '00000000-0000-7000-8000-000000000099', '采购专员',   'pur_buyer',   3, 1, 1, false, '全部数据权限（承接各部门请购）：采购日常制单与供应商维护（收发分离，无定标/审核/关闭/收料入库制单权），可见采购价'),
  ('00000099-0000-7000-8000-000100010003', '00000000-0000-7000-8000-000000000099', '采购经理',   'pur_manager', 4, 1, 1, false, '全部数据权限：采购定标/反审/关闭/变更与凭证强删，可见采购价与库存成本'),
  ('00000099-0000-7000-8000-000100010004', '00000000-0000-7000-8000-000000000099', '销售专员',   'sal_rep',     5, 5, 1, false, '仅本人数据权限：销售报价/订单制单与客户维护（无价目变更/关闭/出库下推权），可见销售价，不可见成本与毛利'),
  ('00000099-0000-7000-8000-000100010005', '00000000-0000-7000-8000-000000000099', '销售经理',   'sal_manager', 6, 4, 1, false, '本部门及以下数据权限：销售审批/价目/关闭/分析与凭证强删（收发分离，无出库/退货制单审核权），可见销售价、库存成本与毛利'),
  ('00000099-0000-7000-8000-000100010006', '00000000-0000-7000-8000-000000000099', '成品仓管员', 'wh_keeper',   7, 4, 1, false, '本部门及以下 + 仅授权成品仓(WH-FG)且无价格/成本/毛利字段权限，用于验证 L4 仓权与 L5 脱敏'),
  ('00000099-0000-7000-8000-000100010007', '00000000-0000-7000-8000-000000000099', '生产主管',   'mfg_lead',    8, 4, 1, false, '本部门及以下数据权限：负责 BOM 维护、生产工单、领退料与完工入库，可见库存成本'),
  ('00000099-0000-7000-8000-000100010008', '00000000-0000-7000-8000-000000000099', '仓库主管',   'wh_manager',  9, 1, 1, false, '全部数据权限（跨部门承接采销单据）+ 全仓管理：负责收料/入库/退料/出库/发运制单与审核过账，无价格成本权限')
ON CONFLICT (id) DO UPDATE SET
  name       = EXCLUDED.name,
  sort       = EXCLUDED.sort,
  data_scope = EXCLUDED.data_scope,
  status     = EXCLUDED.status,
  remark     = EXCLUDED.remark,
  updated_at = NOW();

-- 清理演示角色历史残留的自定义部门数据权限配置（幂等）
DELETE FROM sys_role_dept
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND role_id IN (
    '00000099-0000-7000-8000-000100010001',
    '00000099-0000-7000-8000-000100010002',
    '00000099-0000-7000-8000-000100010003',
    '00000099-0000-7000-8000-000100010004',
    '00000099-0000-7000-8000-000100010005',
    '00000099-0000-7000-8000-000100010006',
    '00000099-0000-7000-8000-000100010007',
    '00000099-0000-7000-8000-000100010008',
    '00000099-0000-7000-8000-000100010009'
  );

-- 4. 9 个预设演示账号（统一密码: Admin@123）
INSERT INTO sys_user (id, tenant_id, dept_id, username, password_hash, nickname, email, phone, gender, status, remark)
VALUES
  ('00000099-0000-7000-8000-000100020001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', 'demo_admin', '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '张明（管理员）',   'admin@xingchen-demo.cn',  '13800138001', 'male',   1, '租户管理员'),
  ('00000099-0000-7000-8000-000100020002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000002', 'pur_buyer',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '李静（采购专员）', 'buyer@xingchen-demo.cn',  '13800138002', 'female', 1, '基础用户 + 采购专员'),
  ('00000099-0000-7000-8000-000100020003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000002', 'pur_mgr',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '王磊（采购经理）', 'purmgr@xingchen-demo.cn', '13800138003', 'male',   1, '基础用户 + 采购经理'),
  ('00000099-0000-7000-8000-000100020004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000003', 'sal_rep',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '陈晨（销售专员）', 'salrep@xingchen-demo.cn', '13800138004', 'male',   1, '基础用户 + 销售专员'),
  ('00000099-0000-7000-8000-000100020005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000003', 'sal_mgr',    '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '赵敏（销售经理）', 'salmgr@xingchen-demo.cn', '13800138005', 'female', 1, '基础用户 + 销售经理'),
  ('00000099-0000-7000-8000-000100020006', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000004', 'wh_keeper',  '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '孙强（成品仓管）', 'wh@xingchen-demo.cn',     '13800138006', 'male',   1, '基础用户 + 成品仓管员（仅WH-FG且脱敏）'),
  ('00000099-0000-7000-8000-000100020007', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000005', 'mfg_lead',   '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '周涛（生产主管）', 'mfg@xingchen-demo.cn',    '13800138007', 'male',   1, '基础用户 + 生产主管'),
  ('00000099-0000-7000-8000-000100020008', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000004', 'wh_mgr',     '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '钱伟（仓库主管）', 'whmgr@xingchen-demo.cn',  '13800138008', 'male',   1, '基础用户 + 仓库主管（收发分离）'),
  ('00000099-0000-7000-8000-000100020009', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100000001', 'staff',      '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa', '李明（基础员工）', 'staff@xingchen-demo.cn',  '13800138009', 'male',   1, '纯基础用户最小权限基线测试账号')
ON CONFLICT (id) DO NOTHING;

-- 5. 用户-角色关联（业务账号均采用「基础用户 + 业务岗位角色」多角色叠加）
INSERT INTO sys_user_role (tenant_id, user_id, role_id)
VALUES
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020001', '00000099-0000-7000-8000-000100010001'), -- demo_admin
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020002', '00000099-0000-7000-8000-000100010009'), -- pur_buyer + user
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020002', '00000099-0000-7000-8000-000100010002'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020003', '00000099-0000-7000-8000-000100010009'), -- pur_mgr + user
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020003', '00000099-0000-7000-8000-000100010003'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100010009'), -- sal_rep + user
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100010004'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020005', '00000099-0000-7000-8000-000100010009'), -- sal_mgr + user
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020005', '00000099-0000-7000-8000-000100010005'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020006', '00000099-0000-7000-8000-000100010009'), -- wh_keeper + user
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020006', '00000099-0000-7000-8000-000100010006'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020007', '00000099-0000-7000-8000-000100010009'), -- mfg_lead + user
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020007', '00000099-0000-7000-8000-000100010007'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020008', '00000099-0000-7000-8000-000100010009'), -- wh_mgr + user
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020008', '00000099-0000-7000-8000-000100010008'),
  ('00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100020009', '00000099-0000-7000-8000-000100010009')  -- staff (仅 user)
ON CONFLICT (user_id, role_id) DO NOTHING;

-- 6. 角色-菜单权限授权（幂等重置非管理员演示角色，彻底回收历史过宽权限，按最小权限精确分配）
DELETE FROM sys_role_menu
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND role_id IN (
    '00000099-0000-7000-8000-000100010002',
    '00000099-0000-7000-8000-000100010003',
    '00000099-0000-7000-8000-000100010004',
    '00000099-0000-7000-8000-000100010005',
    '00000099-0000-7000-8000-000100010006',
    '00000099-0000-7000-8000-000100010007',
    '00000099-0000-7000-8000-000100010008',
    '00000099-0000-7000-8000-000100010009'
  );

-- 6.1 租户管理员（super_admin）：内置超管走权限短路，不写入 sys_role_menu（同时清理历史冗余记录）
DELETE FROM sys_role_menu
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND role_id = '00000099-0000-7000-8000-000100010001';

-- 6.2 基础用户（user）：工作流个人审批 8 项 + 站内消息 + 工作台驾驶舱/追溯/操作日志（无仓权、无敏感价格、无附件管理）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010009', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    m.id IN (
      '00000000-0000-7000-8000-000000000500', -- 审批中心目录
      '00000000-0000-7000-8000-000000000700', -- 消息中心目录
      '00000000-0000-7000-8000-000000001080', -- 工作台目录
      '00000000-0000-7000-8000-000000001000', -- 单据与配置目录（挂载通用能力）
      '00000000-0000-7000-8000-000000001088'  -- 单据通用能力分组
    )
    OR m.perms IN (
      'workflow:todo:list', 'workflow:task:handle', 'workflow:done:list', 'workflow:cc:list',
      'workflow:instance:mine', 'workflow:instance:start', 'workflow:instance:withdraw', 'workflow:delegate:manage',
      'message:inbox:list',
      'bill:dashboard:view', 'bill:trace:view', 'bill:doc_log:list'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.3 采购专员（pur_buyer）：仅配置采购专属权限 + 供应商维护 + 物料/仓库只读 + 实时库存查看 + 凭证上传 + MCP个人 + 采购价/联系字段
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010002', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id IN ('00000000-0000-7000-8000-000000004000', '00000000-0000-7000-8000-000000003900')))
      AND m.perms NOT LIKE '%:audit' AND m.perms NOT LIKE '%:unaudit'
      AND m.perms NOT IN (
        'pur:rfq:award', 'pur:rfq:close', 'pur:rfq:reopen',
        'pur:price_list:close',
        'pur:requisition:close', 'pur:requisition:reopen',
        'pur:order:close', 'pur:order:reopen', 'pur:order:push',
        'pur:receive:add', 'pur:receive:edit', 'pur:receive:remove', 'pur:receive:push',
        'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:push',
        'pur:return:add', 'pur:return:edit', 'pur:return:remove'
      ))
    OR m.id IN (
      '00000000-0000-7000-8000-000000002000', -- 基础资料目录
      '00000000-0000-7000-8000-000000003000', -- 库存管理目录
      '00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302',
      '00000000-0000-7000-8000-000000001070'  -- 字段权限分组
    )
    OR m.perms IN (
      'mdm:item:list', 'mdm:category:list', 'mdm:unit:list', 'mdm:warehouse:list',
      'mdm:supplier:list', 'mdm:supplier:add', 'mdm:supplier:edit', 'mdm:supplier:import', 'mdm:supplier:export',
      'inv:stock:list', 'inv:ledger:list',
      'bill:ai_draft:list', 'bill:voucher:list', 'bill:attachment:upload',
      'erp:field:pur_price', 'erp:field:pur_est_price', 'erp:field:partner_contact'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.4 采购经理（pur_manager）：采购全管理（定标/反审/关闭，收发分离仍无入库/退料制单审核与订单下推入库）+ 凭证强删 + AI草稿确认 + 库存成本字段
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010003', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'pur:%' OR m.id IN ('00000000-0000-7000-8000-000000004000', '00000000-0000-7000-8000-000000003900')))
      AND m.perms NOT IN ('pur:order:push', 'pur:receive:push', 'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:audit', 'pur:receipt:unaudit', 'pur:receipt:push', 'pur:return:add', 'pur:return:edit', 'pur:return:remove', 'pur:return:audit', 'pur:return:unaudit'))
    OR m.id IN (
      '00000000-0000-7000-8000-000000002000',
      '00000000-0000-7000-8000-000000003000',
      '00000000-0000-7000-8000-000000008000',
      '00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302',
      '00000000-0000-7000-8000-000000001070'
    )
    OR m.perms IN (
      'mdm:item:list', 'mdm:category:list', 'mdm:unit:list', 'mdm:warehouse:list', 'mdm:tax_rate:list', 'mdm:currency:list', 'mdm:payment_term:list',
      'mdm:supplier:list', 'mdm:supplier:add', 'mdm:supplier:edit', 'mdm:supplier:remove', 'mdm:supplier:import', 'mdm:supplier:export',
      'inv:stock:list', 'inv:ledger:list', 'inv:summary:list',
      'qms:iqc:list', 'qms:iqc_rule:list', 'qms:iqc_template:list',
      'bill:ai_draft:list', 'bill:ai_draft:confirm', 'bill:voucher:list', 'bill:voucher:edit', 'bill:voucher:delete', 'bill:attachment:upload', 'bill:attachment:delete',
      'erp:field:pur_price', 'erp:field:pur_est_price', 'erp:field:inv_cost', 'erp:field:partner_contact'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.5 销售专员（sal_rep）：销售制单 + 客户维护 + 需求侧采购申请提报 + 销售价/联系字段（无成本、无毛利、无凭证强删）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010004', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'sal:%' OR m.id IN ('00000000-0000-7000-8000-000000005000', '00000000-0000-7000-8000-000000003900')))
      AND m.perms NOT LIKE '%:audit' AND m.perms NOT LIKE '%:unaudit'
      AND m.perms NOT IN (
        'sal:price_list:add', 'sal:price_list:edit', 'sal:price_list:remove', 'sal:price_list:submit', 'sal:price_list:close',
        'sal:price_change:add', 'sal:price_change:edit', 'sal:price_change:remove', 'sal:price_change:submit',
        'sal:quotation:close', 'sal:quotation:reopen',
        'sal:order:close', 'sal:order:reopen', 'sal:order:push',
        'sal:outbound:add', 'sal:outbound:edit', 'sal:outbound:remove', 'sal:outbound:push',
        'sal:return:add', 'sal:return:edit', 'sal:return:remove'
      ))
    OR m.id IN (
      '00000000-0000-7000-8000-000000002000',
      '00000000-0000-7000-8000-000000003000',
      '00000000-0000-7000-8000-000000004000',
      '00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302',
      '00000000-0000-7000-8000-000000001070'
    )
    OR m.perms IN (
      'pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit',
      'mdm:item:list', 'mdm:category:list', 'mdm:unit:list', 'mdm:warehouse:list',
      'mdm:customer:list', 'mdm:customer:add', 'mdm:customer:edit', 'mdm:customer:import', 'mdm:customer:export',
      'inv:stock:list',
      'bill:ai_draft:list', 'bill:voucher:list', 'bill:attachment:upload',
      'erp:field:sal_price', 'erp:field:pur_est_price', 'erp:field:partner_contact'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.6 销售经理（sal_manager）：销售全权（含价目/反审/分析）+ 客户全权 + 凭证强删 + AI草稿确认 + 销售价/成本/毛利字段
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010005', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'sal:%' OR m.id IN ('00000000-0000-7000-8000-000000005000', '00000000-0000-7000-8000-000000003900')))
      AND m.perms NOT IN (
        'sal:order:push',
        'sal:outbound:add', 'sal:outbound:edit', 'sal:outbound:remove', 'sal:outbound:audit', 'sal:outbound:unaudit', 'sal:outbound:push',
        'sal:return:add', 'sal:return:edit', 'sal:return:remove', 'sal:return:audit', 'sal:return:unaudit'
      ))
    OR m.id IN (
      '00000000-0000-7000-8000-000000002000',
      '00000000-0000-7000-8000-000000003000',
      '00000000-0000-7000-8000-000000004000',
      '00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302',
      '00000000-0000-7000-8000-000000001070'
    )
    OR m.perms IN (
      'pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit',
      'mdm:item:list', 'mdm:category:list', 'mdm:unit:list', 'mdm:warehouse:list', 'mdm:tax_rate:list', 'mdm:currency:list', 'mdm:payment_term:list',
      'mdm:customer:list', 'mdm:customer:add', 'mdm:customer:edit', 'mdm:customer:remove', 'mdm:customer:import', 'mdm:customer:export',
      'inv:stock:list', 'inv:summary:list',
      'bill:ai_draft:list', 'bill:ai_draft:confirm', 'bill:voucher:list', 'bill:voucher:edit', 'bill:voucher:delete', 'bill:attachment:upload', 'bill:attachment:delete',
      'erp:field:sal_price', 'erp:field:pur_est_price', 'erp:field:inv_cost', 'erp:field:margin', 'erp:field:partner_contact'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.7 成品仓管员（wh_keeper）：库存日常作业 + 销售出库/发运制单 + 采购申请提报（仅 WH-FG，无价格/成本/毛利，无 MCP，无附件管理）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010006', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    ((m.module = 'scm' AND (m.perms LIKE 'inv:%' OR m.id = '00000000-0000-7000-8000-000000003000'))
      AND m.perms NOT LIKE 'inv:init:%' AND m.perms NOT LIKE '%:unaudit')
    OR m.id IN (
      '00000000-0000-7000-8000-000000002000',
      '00000000-0000-7000-8000-000000004000',
      '00000000-0000-7000-8000-000000005000',
      '00000000-0000-7000-8000-000000003900',
      '00000000-0000-7000-8000-000000001070'
    )
    OR m.perms IN (
      'pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit',
      'sal:outbound:list', 'sal:outbound:add', 'sal:outbound:edit',
      'sal:return:list', 'sal:return:add', 'sal:return:edit',
      'sal:shipment:list', 'sal:shipment:add', 'sal:shipment:edit', 'sal:shipment:deliver',
      'mdm:item:list', 'mdm:warehouse:list', 'mdm:location:list',
      'bill:attachment:upload',
      'erp:field:pur_est_price'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.8 生产主管（mfg_lead）：生产全模块 + BOM 维护（含图纸上传、不含图纸删除）+ 库存查看 + 采购申请提报 + 库存成本字段
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010007', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    (m.module = 'scm' AND (m.perms LIKE 'mfg:%' OR m.id = '00000000-0000-7000-8000-000000007000'))
    OR m.id IN (
      '00000000-0000-7000-8000-000000002000',
      '00000000-0000-7000-8000-000000003000',
      '00000000-0000-7000-8000-000000004000',
      '00000000-0000-7000-8000-000000008000',
      '00000000-0000-7000-8000-000000000300', '00000000-0000-7000-8000-000000000301', '00000000-0000-7000-8000-000000000302',
      '00000000-0000-7000-8000-000000001070'
    )
    OR m.perms IN (
      'mdm:item:list', 'mdm:category:list', 'mdm:unit:list', 'mdm:warehouse:list',
      'mdm:bom:list', 'mdm:bom:add', 'mdm:bom:edit', 'mdm:bom:remove', 'mdm:bom:audit', 'mdm:bom:unaudit', 'mdm:bom:import', 'mdm:bom:export', 'mdm:bom:media_upload',
      'inv:stock:list', 'inv:ledger:list', 'inv:batch:list', 'inv:serial:list', 'inv:summary:list',
      'qms:iqc:list', 'qms:iqc_template:list',
      'pur:requisition:list', 'pur:requisition:add', 'pur:requisition:edit', 'pur:requisition:remove', 'pur:requisition:submit',
      'bill:attachment:upload',
      'erp:field:inv_cost', 'erp:field:pur_est_price'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.9 仓库主管（wh_manager）：全仓管理 + 采购收发分离（入库/退料制单审核与订单下推入库）+ 销售出库/退货/发运审核 + 仓库库位维护（无价格/成本字段）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010008', m.id
FROM sys_menu m
WHERE m.deleted_at IS NULL
  AND (
    (m.module = 'scm' AND (m.perms LIKE 'inv:%' OR m.id IN ('00000000-0000-7000-8000-000000003000', '00000000-0000-7000-8000-000000004000', '00000000-0000-7000-8000-000000005000', '00000000-0000-7000-8000-000000003900')))
    OR m.module = 'qms'
    OR m.id IN ('00000000-0000-7000-8000-000000002000')
    OR m.perms IN (
      'pur:requisition:list', 'pur:order:list', 'pur:order:push',
      'pur:shipment:list', 'pur:shipment:deliver',
      'pur:receive:list', 'pur:receive:add', 'pur:receive:edit', 'pur:receive:remove', 'pur:receive:audit', 'pur:receive:unaudit', 'pur:receive:push',
      'pur:receipt:list', 'pur:receipt:add', 'pur:receipt:edit', 'pur:receipt:remove', 'pur:receipt:audit', 'pur:receipt:unaudit', 'pur:receipt:push',
      'pur:return:list', 'pur:return:add', 'pur:return:edit', 'pur:return:remove', 'pur:return:audit', 'pur:return:unaudit',
      'sal:order:list', 'sal:order:push',
      'sal:outbound:list', 'sal:outbound:add', 'sal:outbound:edit', 'sal:outbound:remove', 'sal:outbound:audit', 'sal:outbound:unaudit', 'sal:outbound:push',
      'sal:return:list', 'sal:return:add', 'sal:return:edit', 'sal:return:remove', 'sal:return:audit', 'sal:return:unaudit',
      'sal:shipment:list', 'sal:shipment:add', 'sal:shipment:edit', 'sal:shipment:remove', 'sal:shipment:deliver',
      'mdm:item:list', 'mdm:category:list', 'mdm:unit:list',
      'mdm:warehouse:list', 'mdm:warehouse:add', 'mdm:warehouse:edit', 'mdm:location:list', 'mdm:location:add', 'mdm:location:edit', 'mdm:location:remove',
      'bill:attachment:upload'
    )
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 6.10 自动为演示租户拥有列表菜单的角色补齐对应隐藏编辑页路由（幂等）
INSERT INTO sys_role_menu (tenant_id, role_id, menu_id)
SELECT DISTINCT rm.tenant_id, rm.role_id, v.edit_menu_id::uuid
FROM (VALUES
  ('00000000-0000-7000-8000-000000003060'::uuid, '00000000-0000-7000-8000-0000000030e1'),
  ('00000000-0000-7000-8000-000000003070'::uuid, '00000000-0000-7000-8000-0000000030e2'),
  ('00000000-0000-7000-8000-000000003080'::uuid, '00000000-0000-7000-8000-0000000030e3'),
  ('00000000-0000-7000-8000-000000003090'::uuid, '00000000-0000-7000-8000-0000000030e4'),
  ('00000000-0000-7000-8000-000000004010'::uuid, '00000000-0000-7000-8000-000000004201'),
  ('00000000-0000-7000-8000-0000000040b0'::uuid, '00000000-0000-7000-8000-000000004202'),
  ('00000000-0000-7000-8000-000000004020'::uuid, '00000000-0000-7000-8000-000000004203'),
  ('00000000-0000-7000-8000-0000000040c0'::uuid, '00000000-0000-7000-8000-000000004204'),
  ('00000000-0000-7000-8000-0000000040d0'::uuid, '00000000-0000-7000-8000-000000004205'),
  ('00000000-0000-7000-8000-000000004060'::uuid, '00000000-0000-7000-8000-000000004206'),
  ('00000000-0000-7000-8000-000000004090'::uuid, '00000000-0000-7000-8000-000000004207'),
  ('00000000-0000-7000-8000-0000000040a0'::uuid, '00000000-0000-7000-8000-00000000420b'),
  ('00000000-0000-7000-8000-000000004070'::uuid, '00000000-0000-7000-8000-000000004208'),
  ('00000000-0000-7000-8000-0000000040f0'::uuid, '00000000-0000-7000-8000-000000004209'),
  ('00000000-0000-7000-8000-000000004080'::uuid, '00000000-0000-7000-8000-00000000420a'),
  ('00000000-0000-7000-8000-000000005050'::uuid, '00000000-0000-7000-8000-0000000050d0'),
  ('00000000-0000-7000-8000-000000005030'::uuid, '00000000-0000-7000-8000-0000000050e1'),
  ('00000000-0000-7000-8000-000000005040'::uuid, '00000000-0000-7000-8000-0000000050e2'),
  ('00000000-0000-7000-8000-000000005090'::uuid, '00000000-0000-7000-8000-0000000050e3'),
  ('00000000-0000-7000-8000-000000005060'::uuid, '00000000-0000-7000-8000-0000000050e4'),
  ('00000000-0000-7000-8000-000000005070'::uuid, '00000000-0000-7000-8000-0000000050e5'),
  ('00000000-0000-7000-8000-000000005080'::uuid, '00000000-0000-7000-8000-0000000050e6'),
  ('00000000-0000-7000-8000-0000000050b0'::uuid, '00000000-0000-7000-8000-0000000050e7'),
  ('00000000-0000-7000-8000-000000007010'::uuid, '00000000-0000-7000-8000-0000000070e1'),
  ('00000000-0000-7000-8000-000000007060'::uuid, '00000000-0000-7000-8000-0000000070e2'),
  ('00000000-0000-7000-8000-000000007030'::uuid, '00000000-0000-7000-8000-0000000070e3'),
  ('00000000-0000-7000-8000-000000007040'::uuid, '00000000-0000-7000-8000-0000000070e4'),
  ('00000000-0000-7000-8000-000000007050'::uuid, '00000000-0000-7000-8000-0000000070e5')
) AS v(list_menu_id, edit_menu_id)
JOIN sys_role_menu rm ON rm.menu_id = v.list_menu_id
WHERE rm.tenant_id = '00000000-0000-7000-8000-000000000099'
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 7. L4 仓库权限扩展配置（user 基础角色无仓权，wh_keeper 仅授权成品仓 WH-FG，其他业务角色全仓；幂等更新）
INSERT INTO mdm_role_ext (id, tenant_id, role_id, all_warehouse)
VALUES
  ('00000099-0000-7000-8000-000100040001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010001', true),
  ('00000099-0000-7000-8000-000100040002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010002', true),
  ('00000099-0000-7000-8000-000100040003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010003', true),
  ('00000099-0000-7000-8000-000100040004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010004', true),
  ('00000099-0000-7000-8000-000100040005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010005', true),
  ('00000099-0000-7000-8000-000100040006', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010006', false),
  ('00000099-0000-7000-8000-000100040007', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010007', true),
  ('00000099-0000-7000-8000-000100040008', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010008', true),
  ('00000099-0000-7000-8000-000100040009', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000100010009', false)
ON CONFLICT (id) DO UPDATE SET
  all_warehouse = EXCLUDED.all_warehouse,
  updated_at    = NOW();

-- 幂等重置演示角色指定仓库授权：成品仓管员仅绑定 WH-FG (00000099-0000-7000-8000-000300060002)
DELETE FROM mdm_role_warehouse
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND role_id IN (
    '00000099-0000-7000-8000-000100010001',
    '00000099-0000-7000-8000-000100010002',
    '00000099-0000-7000-8000-000100010003',
    '00000099-0000-7000-8000-000100010004',
    '00000099-0000-7000-8000-000100010005',
    '00000099-0000-7000-8000-000100010006',
    '00000099-0000-7000-8000-000100010007',
    '00000099-0000-7000-8000-000100010008',
    '00000099-0000-7000-8000-000100010009'
  );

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

-- 9. 系统内置参数（与 core/sql/seed.sql 及 core.InitTenant 保持一致）
INSERT INTO sys_config (id, tenant_id, name, key, value, is_builtin, remark)
VALUES
  ('00000099-0000-7000-8000-000100060001', '00000000-0000-7000-8000-000000000099', '登录验证码开关',   'sys.captcha.enabled',   'true',      true, 'true开启 false关闭'),
  ('00000099-0000-7000-8000-000100060002', '00000000-0000-7000-8000-000000000099', '新用户初始密码',   'sys.user.initPassword', 'Admin@123', true, '新增用户或重置密码未填写时使用'),
  ('00000099-0000-7000-8000-000100060003', '00000000-0000-7000-8000-000000000099', '登录最大失败次数', 'sys.login.maxRetry',    '5',         true, '连续失败达到此次数将锁定账号'),
  ('00000099-0000-7000-8000-000100060004', '00000000-0000-7000-8000-000000000099', '账号锁定时长(分)', 'sys.login.lockMinutes', '15',        true, '登录失败锁定分钟数')
ON CONFLICT DO NOTHING;
