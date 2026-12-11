-- ============================================================================
-- 099_tenant_seed.sql
-- 默认演示租户（tenant_code = 'demo'）开箱即用种子数据（幂等可重入）
-- 默认租户 ID : 01900000-0000-7000-8000-000000000100
-- 默认管理员  : admin / admin123
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

DO $$
DECLARE
    v_tid         UUID := '01900000-0000-7000-8000-000000000100'::uuid;
    v_dept_root   UUID := '01900000-0000-7000-8000-000000000201'::uuid;
    v_user_admin  UUID := '01900000-0000-7000-8000-000000000301'::uuid;
    v_role_admin  UUID := '01900000-0000-7000-8000-000000000401'::uuid;
    v_role_buyer  UUID := '01900000-0000-7000-8000-000000000402'::uuid;
    v_role_sales  UUID := '01900000-0000-7000-8000-000000000403'::uuid;
    v_role_wh     UUID := '01900000-0000-7000-8000-000000000404'::uuid;
    v_role_mgr    UUID := '01900000-0000-7000-8000-000000000405'::uuid;
BEGIN
    -- 1. 默认根部门
    INSERT INTO sys_dept (id, tenant_id, dept_code, dept_name, tree_path, sort, status, created_by, updated_by)
    VALUES (v_dept_root, v_tid, 'ROOT', '总部', '/' || v_dept_root::text || '/', 1, 1, 'system', 'system')
    ON CONFLICT DO NOTHING;

    -- 2. 默认租户超管（admin / admin123）
    INSERT INTO sys_user (id, tenant_id, dept_id, username, password_hash, nickname, is_tenant_admin, status, created_by, updated_by)
    VALUES (
        v_user_admin, v_tid, v_dept_root, 'admin',
        '$2a$10$7JB720yubVSZvUI0rEqK/.VqGOZTH.ulu33dHOiBE8ByOhJIrdAu2',
        '租户管理员', TRUE, 1, 'system', 'system'
    ) ON CONFLICT DO NOTHING;

    -- 3. 五大开箱即用标准角色
    INSERT INTO sys_role (id, tenant_id, role_code, role_name, data_scope, ext_scopes, sort, status, created_by, updated_by) VALUES
        (v_role_admin, v_tid, 'tenant_admin', '租户管理员', 1, '{"warehouseScope":"all"}'::jsonb, 1, 1, 'system', 'system'),
        (v_role_buyer, v_tid, 'buyer',        '采购专员',   2, '{"warehouseScope":"all"}'::jsonb, 2, 1, 'system', 'system'),
        (v_role_sales, v_tid, 'salesperson',  '销售专员',   2, '{"warehouseScope":"all"}'::jsonb, 3, 1, 'system', 'system'),
        (v_role_wh,    v_tid, 'warehouse',    '仓库管理员', 1, '{"warehouseScope":"custom"}'::jsonb, 4, 1, 'system', 'system'),
        (v_role_mgr,   v_tid, 'scm_manager',  '供应链经理', 3, '{"warehouseScope":"all"}'::jsonb, 5, 1, 'system', 'system')
    ON CONFLICT DO NOTHING;

    INSERT INTO sys_user_role (tenant_id, user_id, role_id)
    VALUES (v_tid, v_user_admin, v_role_admin)
    ON CONFLICT DO NOTHING;

    -- 4. 默认常用计量单位
    INSERT INTO scm_unit (tenant_id, unit_code, unit_name, precision, status, created_by, updated_by) VALUES
        (v_tid, 'PCS', '个',   0, 1, 'system', 'system'),
        (v_tid, 'BOX', '箱',   0, 1, 'system', 'system'),
        (v_tid, 'SET', '套',   0, 1, 'system', 'system'),
        (v_tid, 'KG',  '千克', 4, 1, 'system', 'system'),
        (v_tid, 'M',   '米',   2, 1, 'system', 'system')
    ON CONFLICT DO NOTHING;

    -- 5. 默认主仓库与残次品仓
    INSERT INTO scm_warehouse (tenant_id, wh_code, wh_name, wh_type, allow_negative, enable_location, is_default, status, created_by, updated_by) VALUES
        (v_tid, 'WH-MAIN',   '默认主仓库', 'normal', FALSE, FALSE, TRUE,  1, 'system', 'system'),
        (v_tid, 'WH-DEFECT', '残次品仓库', 'defect', FALSE, FALSE, FALSE, 1, 'system', 'system')
    ON CONFLICT DO NOTHING;

    -- 6. 默认单据编号规则
    INSERT INTO sys_code_rule (tenant_id, rule_code, rule_name, prefix, date_format, seq_length, separator, created_by, updated_by) VALUES
        (v_tid, 'PR',   '采购申请单',   'PR',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'PO',   '采购订单',     'PO',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'GRN',  '采购收货单',   'GRN',  'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'PRET', '采购退货单',   'PRET', 'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'SO',   '销售订单',     'SO',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'DN',   '销售出库单',   'DN',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'SHIP', '发货物流记录', 'SHIP', 'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'SRET', '客户退货单',   'SRET', 'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'IO',   '其他出入库单', 'IO',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'TR',   '库存调拨单',   'TR',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'ST',   '库存盘点单',   'ST',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'MO',   '生产工单',     'MO',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'MI',   '生产领料单',   'MI',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'MR',   '生产退料单',   'MR',   'YYYYMMDD', 4, '-', 'system', 'system'),
        (v_tid, 'MFGR', '完工入库单',   'MFGR', 'YYYYMMDD', 4, '-', 'system', 'system')
    ON CONFLICT DO NOTHING;
END $$;
