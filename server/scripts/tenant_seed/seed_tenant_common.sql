-- ============================================================================
-- 租户共有预设种子初始化函数（从系统预设种子复制到指定业务租户，幂等可重复执行）
-- 适用场景：
--   1. demo_mfg 演示租户初始化（由 demo_seed 调用）
--   2. 后续新增业务租户测试时，快速补齐租户共有预设（不区分租户的通用起点，各租户可按需修改）
-- 覆盖范围（仅复制通用预设，不含组织/用户/角色/权限/业务物料/BOM/工作流实例）：
--   - 系统内置参数：sys_config
--   - 单据中台预设：bill_code_rule（32 条）、bill_convert_rule（4 条）、bill_param（16 条）
--   - 基础资料通用预设：mdm_unit、mdm_tax_rate、mdm_currency、mdm_payment_term
-- 前置条件：已执行各模块 schema.sql / tenant.sql / seed.sql（源预设归属平台租户 00000000-0000-7000-8000-000000000001）
-- 用法示例：
--   SELECT erp_seed_tenant_common('00000000-0000-7000-8000-000000000099');
--   SELECT erp_seed_tenant_common_by_code('test_tenant');
-- ============================================================================

CREATE OR REPLACE FUNCTION erp_seed_tenant_common(
    p_tenant_id     uuid,
    p_source_tenant uuid DEFAULT '00000000-0000-7000-8000-000000000001'::uuid
) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    IF p_tenant_id IS NULL THEN
        RAISE EXCEPTION 'p_tenant_id 不能为空';
    END IF;

    IF p_tenant_id = p_source_tenant THEN
        RETURN;
    END IF;

    IF to_regclass('sys_tenant') IS NULL THEN
        RAISE EXCEPTION '未检测到 sys_tenant 表，请先执行 tenant 模块建表脚本';
    END IF;

    IF NOT EXISTS (SELECT 1 FROM sys_tenant WHERE id = p_tenant_id AND deleted_at IS NULL) THEN
        RAISE EXCEPTION '目标租户 (%) 不存在或已删除，请先创建租户记录', p_tenant_id;
    END IF;

    -- 1. 系统内置参数（core）
    IF to_regclass('sys_config') IS NOT NULL THEN
        INSERT INTO sys_config (id, tenant_id, name, key, value, is_builtin, remark)
        SELECT gen_random_uuid(), p_tenant_id, s.name, s.key, s.value, s.is_builtin, s.remark
        FROM sys_config s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM sys_config t
              WHERE t.tenant_id = p_tenant_id AND t.key = s.key AND t.deleted_at IS NULL
          );
    END IF;

    -- 2. 单据编码规则预设（bill）
    IF to_regclass('bill_code_rule') IS NOT NULL THEN
        INSERT INTO bill_code_rule (id, tenant_id, bill_type, name, prefix, date_fmt, seq_len, reset_policy, allow_gap, remark, version)
        SELECT gen_random_uuid(), p_tenant_id, s.bill_type, s.name, s.prefix, s.date_fmt, s.seq_len, s.reset_policy, s.allow_gap, s.remark, 1
        FROM bill_code_rule s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM bill_code_rule t
              WHERE t.tenant_id = p_tenant_id AND t.bill_type = s.bill_type AND t.deleted_at IS NULL
          );
    END IF;

    -- 3. 单据转换规则预设（bill）
    IF to_regclass('bill_convert_rule') IS NOT NULL THEN
        INSERT INTO bill_convert_rule (
            id, tenant_id, rule_code, name, src_type, tgt_type, enabled,
            merge_policy, split_policy, over_tolerance, require_src_approved, field_mapping, remark, version
        )
        SELECT
            gen_random_uuid(), p_tenant_id, s.rule_code, s.name, s.src_type, s.tgt_type, s.enabled,
            s.merge_policy, s.split_policy, s.over_tolerance, s.require_src_approved, s.field_mapping, s.remark, 1
        FROM bill_convert_rule s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM bill_convert_rule t
              WHERE t.tenant_id = p_tenant_id AND t.rule_code = s.rule_code AND t.deleted_at IS NULL
          );
    END IF;

    -- 4. 业务参数预设（bill）
    IF to_regclass('bill_param') IS NOT NULL THEN
        INSERT INTO bill_param (id, tenant_id, param_key, module, name, value_type, param_value, options, remark, version)
        SELECT gen_random_uuid(), p_tenant_id, s.param_key, s.module, s.name, s.value_type, s.param_value, s.options, s.remark, 1
        FROM bill_param s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM bill_param t
              WHERE t.tenant_id = p_tenant_id AND t.param_key = s.param_key AND t.deleted_at IS NULL
          );
    END IF;

    -- 5. 通用基础档案预设（mdm：计量单位 / 税率 / 币种 / 结算条件）
    IF to_regclass('mdm_unit') IS NOT NULL THEN
        INSERT INTO mdm_unit (id, tenant_id, unit_code, unit_name, precision, status, remark)
        SELECT gen_random_uuid(), p_tenant_id, s.unit_code, s.unit_name, s.precision, s.status, s.remark
        FROM mdm_unit s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM mdm_unit t
              WHERE t.tenant_id = p_tenant_id AND t.unit_code = s.unit_code AND t.deleted_at IS NULL
          );
    END IF;

    IF to_regclass('mdm_tax_rate') IS NOT NULL THEN
        INSERT INTO mdm_tax_rate (id, tenant_id, tax_code, tax_name, rate, is_default, status, remark)
        SELECT gen_random_uuid(), p_tenant_id, s.tax_code, s.tax_name, s.rate, s.is_default, s.status, s.remark
        FROM mdm_tax_rate s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM mdm_tax_rate t
              WHERE t.tenant_id = p_tenant_id AND t.tax_code = s.tax_code AND t.deleted_at IS NULL
          );
    END IF;

    IF to_regclass('mdm_currency') IS NOT NULL THEN
        INSERT INTO mdm_currency (id, tenant_id, currency_code, currency_name, symbol, exchange_rate, is_base, status, remark)
        SELECT gen_random_uuid(), p_tenant_id, s.currency_code, s.currency_name, s.symbol, s.exchange_rate, s.is_base, s.status, s.remark
        FROM mdm_currency s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM mdm_currency t
              WHERE t.tenant_id = p_tenant_id AND t.currency_code = s.currency_code AND t.deleted_at IS NULL
          );
    END IF;

    IF to_regclass('mdm_payment_term') IS NOT NULL THEN
        INSERT INTO mdm_payment_term (id, tenant_id, term_code, term_name, credit_days, stages, status, remark)
        SELECT gen_random_uuid(), p_tenant_id, s.term_code, s.term_name, s.credit_days, s.stages, s.status, s.remark
        FROM mdm_payment_term s
        WHERE s.tenant_id = p_source_tenant
          AND s.deleted_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM mdm_payment_term t
              WHERE t.tenant_id = p_tenant_id AND t.term_code = s.term_code AND t.deleted_at IS NULL
          );
    END IF;
END $$;

-- 按租户编码初始化租户共有预设数据的便捷封装
CREATE OR REPLACE FUNCTION erp_seed_tenant_common_by_code(
    p_tenant_code   text,
    p_source_tenant uuid DEFAULT '00000000-0000-7000-8000-000000000001'::uuid
) RETURNS uuid
LANGUAGE plpgsql AS $$
DECLARE
    v_tid uuid;
BEGIN
    SELECT id INTO v_tid
    FROM sys_tenant
    WHERE code = p_tenant_code AND deleted_at IS NULL
    LIMIT 1;

    IF v_tid IS NULL THEN
        RAISE EXCEPTION '未找到编码为 % 的有效租户', p_tenant_code;
    END IF;

    PERFORM erp_seed_tenant_common(v_tid, p_source_tenant);
    RETURN v_tid;
END $$;
