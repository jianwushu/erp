-- =============================================================================
-- 存量库角色与超级管理员升级脚本（幂等可重复执行）
-- =============================================================================
-- 执行步骤：
--   第一步：新增普通管理员角色 admin（is_builtin = false），并赋予全部菜单/权限与全仓权限
--           （若库中已存在演示管理员角色 00000099-0000-7000-8000-000100010001，则将其直接降级为
--            admin 角色，确保既有 wf_definition 审批节点引用不断链）
--   第二步：将 demo_admin 账号从 super_admin 角色切换为 admin 角色
--   第三步：新增内置超级管理员角色 super_admin（is_builtin = true，最高权限不可删不可改）
--           与内置超级管理员账号 super_admin（初始密码 Admin@123，请首次登录后修改）
--
-- 说明：仅适用于已执行去租户化脚本（单体无租户模式）的 PostgreSQL 数据库。
-- =============================================================================

BEGIN;

DO $$
DECLARE
    v_admin_role_id uuid;
    v_super_role_id uuid := '01900000-0000-7000-8000-000000000010'::uuid;
    v_super_user_id uuid := '01900000-0000-7000-8000-000000000020'::uuid;
    v_demo_role_id  uuid := '00000099-0000-7000-8000-000100010001'::uuid;
    v_root_dept_id  uuid;
    v_demo_user_id  uuid;
    v_pwd_hash      text := '$2a$10$vU95LxUszRhjVp04Bv3gc.5fcoie4htvTwACucql7Vsshr3IeFgHa'; -- Admin@123
BEGIN
    -- -------------------------------------------------------------------------
    -- 第一步：新增/确定普通管理员角色 admin，并赋予全部菜单权限 + 全仓权限
    -- -------------------------------------------------------------------------
    SELECT id INTO v_admin_role_id
    FROM sys_role
    WHERE code = 'admin' AND deleted_at IS NULL
    LIMIT 1;

    IF v_admin_role_id IS NULL THEN
        -- 若存在旧的演示管理员角色（已被审批流 wf_definition 引用），直接原地降级为 admin 角色以不断链
        IF EXISTS (SELECT 1 FROM sys_role WHERE id = v_demo_role_id AND deleted_at IS NULL) THEN
            UPDATE sys_role
            SET name       = '管理员',
                code       = 'admin',
                sort       = 2,
                data_scope = 1,
                status     = 1,
                is_builtin = false,
                remark     = '普通管理员角色（受 RBAC 菜单与权限控制）',
                updated_at = NOW()
            WHERE id = v_demo_role_id;
            v_admin_role_id := v_demo_role_id;
        ELSE
            v_admin_role_id := '01900000-0000-7000-8000-000000000012'::uuid;
            INSERT INTO sys_role (id, name, code, sort, data_scope, status, is_builtin, remark)
            VALUES (
                v_admin_role_id,
                '管理员',
                'admin',
                2,
                1,
                1,
                false,
                '普通管理员角色（受 RBAC 菜单与权限控制）'
            )
            ON CONFLICT (id) DO UPDATE SET
                name       = EXCLUDED.name,
                code       = EXCLUDED.code,
                sort       = EXCLUDED.sort,
                data_scope = EXCLUDED.data_scope,
                status     = EXCLUDED.status,
                is_builtin = false,
                remark     = EXCLUDED.remark,
                updated_at = NOW();
        END IF;
    END IF;

    -- 为 admin 角色赋予当前全部未删除菜单与按钮权限
    INSERT INTO sys_role_menu (role_id, menu_id)
    SELECT v_admin_role_id, m.id
    FROM sys_menu m
    WHERE m.deleted_at IS NULL
    ON CONFLICT (role_id, menu_id) DO NOTHING;

    -- 为 admin 角色赋予全部仓库权限（若 mdm_role_ext 存在）
    IF to_regclass('mdm_role_ext') IS NOT NULL THEN
        IF EXISTS (SELECT 1 FROM mdm_role_ext WHERE role_id = v_admin_role_id) THEN
            UPDATE mdm_role_ext
            SET all_warehouse = true,
                updated_at    = NOW()
            WHERE role_id = v_admin_role_id;
        ELSE
            INSERT INTO mdm_role_ext (id, role_id, all_warehouse)
            VALUES (gen_random_uuid(), v_admin_role_id, true);
        END IF;
    END IF;

    -- -------------------------------------------------------------------------
    -- 第二步：修改 demo_admin 用户为 admin 角色（解绑 super_admin，绑定 admin）
    -- -------------------------------------------------------------------------
    SELECT id INTO v_demo_user_id
    FROM sys_user
    WHERE username = 'demo_admin' AND deleted_at IS NULL
    LIMIT 1;

    IF v_demo_user_id IS NOT NULL THEN
        -- 解绑内置 super_admin 角色
        DELETE FROM sys_user_role
        WHERE user_id = v_demo_user_id
          AND role_id IN (SELECT id FROM sys_role WHERE code = 'super_admin');

        -- 绑定普通管理员 admin 角色
        INSERT INTO sys_user_role (user_id, role_id)
        VALUES (v_demo_user_id, v_admin_role_id)
        ON CONFLICT (user_id, role_id) DO NOTHING;

        -- 递增 token_version 强制旧令牌刷新鉴权
        UPDATE sys_user
        SET token_version = token_version + 1,
            remark        = '普通管理员账号（RBAC admin 角色控制）',
            updated_at    = NOW()
        WHERE id = v_demo_user_id;
    END IF;

    -- -------------------------------------------------------------------------
    -- 第三步：新增内置超级管理员角色 super_admin 与内置 super_admin 账号
    -- -------------------------------------------------------------------------
    -- 3.1 内置 super_admin 角色（拥有最高权限，不可删除、不可修改）
    IF EXISTS (SELECT 1 FROM sys_role WHERE code = 'super_admin' AND deleted_at IS NULL) THEN
        SELECT id INTO v_super_role_id
        FROM sys_role
        WHERE code = 'super_admin' AND deleted_at IS NULL
        LIMIT 1;

        UPDATE sys_role
        SET name       = '超级管理员',
            sort       = 1,
            data_scope = 1,
            status     = 1,
            is_builtin = true,
            remark     = '系统内置超级管理员角色（拥有最高权限，不可删除、不可修改）',
            updated_at = NOW()
        WHERE id = v_super_role_id;
    ELSE
        -- 避免固定 ID 与已占用记录冲突
        IF EXISTS (SELECT 1 FROM sys_role WHERE id = v_super_role_id) THEN
            v_super_role_id := gen_random_uuid();
        END IF;
        INSERT INTO sys_role (id, name, code, sort, data_scope, status, is_builtin, remark)
        VALUES (
            v_super_role_id,
            '超级管理员',
            'super_admin',
            1,
            1,
            1,
            true,
            '系统内置超级管理员角色（拥有最高权限，不可删除、不可修改）'
        );
    END IF;

    -- super_admin 走内置权限短路，清理冗余的 sys_role_menu 记录
    DELETE FROM sys_role_menu WHERE role_id = v_super_role_id;

    -- 3.2 确定根部门（用于新建 super_admin 账号）
    SELECT id INTO v_root_dept_id
    FROM sys_dept
    WHERE parent_id IS NULL AND deleted_at IS NULL
    ORDER BY sort ASC, created_at ASC
    LIMIT 1;

    -- 3.3 新增或确保内置 super_admin 账号存在并绑定 super_admin 角色
    IF EXISTS (SELECT 1 FROM sys_user WHERE username = 'super_admin' AND deleted_at IS NULL) THEN
        SELECT id INTO v_super_user_id
        FROM sys_user
        WHERE username = 'super_admin' AND deleted_at IS NULL
        LIMIT 1;
    ELSE
        IF EXISTS (SELECT 1 FROM sys_user WHERE id = v_super_user_id) THEN
            v_super_user_id := gen_random_uuid();
        END IF;
        INSERT INTO sys_user (id, dept_id, username, password_hash, nickname, gender, status, token_version, remark)
        VALUES (
            v_super_user_id,
            v_root_dept_id,
            'super_admin',
            v_pwd_hash,
            '超级管理员',
            'unknown',
            1,
            1,
            '系统内置超级管理员（请首次登录后修改密码）'
        );
    END IF;

    INSERT INTO sys_user_role (user_id, role_id)
    VALUES (v_super_user_id, v_super_role_id)
    ON CONFLICT (user_id, role_id) DO NOTHING;

END $$;

COMMIT;
