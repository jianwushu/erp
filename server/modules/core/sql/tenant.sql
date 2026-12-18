-- core 模块租户隔离补丁（仅在注册了 tenant 模块时人工执行，需在 modules/tenant/sql/schema.sql 之后执行）

SELECT tenant_enable('sys_dept');
SELECT tenant_enable('sys_user');
SELECT tenant_enable('sys_role');
SELECT tenant_enable('sys_user_role');
SELECT tenant_enable('sys_role_menu');
SELECT tenant_enable('sys_role_dept');
SELECT tenant_enable('sys_config');
SELECT tenant_enable('sys_login_log');
SELECT tenant_enable('sys_oper_log');
SELECT tenant_enable('notice_item');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS uk_sys_user_username;
CREATE UNIQUE INDEX uk_sys_user_username ON sys_user (tenant_id, username) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_sys_role_code;
CREATE UNIQUE INDEX uk_sys_role_code ON sys_role (tenant_id, code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_sys_config_key;
CREATE UNIQUE INDEX uk_sys_config_key ON sys_config (tenant_id, key) WHERE deleted_at IS NULL;

