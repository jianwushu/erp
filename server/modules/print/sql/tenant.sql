-- print 打印模块租户隔离补丁（仅在注册了 tenant 模块时人工执行）
SELECT tenant_enable('print_template');
SELECT tenant_enable('print_log');

-- 模板编码改为租户内唯一
DROP INDEX IF EXISTS uk_print_template_code;
CREATE UNIQUE INDEX uk_print_template_code
  ON print_template (tenant_id, code) WHERE deleted_at IS NULL;

-- 同一业务类型在租户内仅允许一个默认模板
DROP INDEX IF EXISTS uk_print_template_biz_default;
CREATE UNIQUE INDEX uk_print_template_biz_default
  ON print_template (tenant_id, biz_type) WHERE deleted_at IS NULL AND is_default = TRUE;
