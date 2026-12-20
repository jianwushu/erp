-- workflow 模块租户隔离补丁（仅在注册了 tenant 模块时人工执行）
SELECT tenant_enable('wf_definition');
SELECT tenant_enable('wf_instance');
SELECT tenant_enable('wf_task');
SELECT tenant_enable('wf_history');
SELECT tenant_enable('wf_cc');
SELECT tenant_enable('wf_delegate');

-- 流程定义编码改为租户内唯一
DROP INDEX IF EXISTS uk_wf_definition_code;
CREATE UNIQUE INDEX uk_wf_definition_code ON wf_definition (tenant_id, code) WHERE deleted_at IS NULL;

-- 同一业务对象在租户内仅允许一条启用流程
DROP INDEX IF EXISTS uk_wf_definition_biz_active;
CREATE UNIQUE INDEX uk_wf_definition_biz_active
  ON wf_definition (tenant_id, biz_type)
  WHERE deleted_at IS NULL AND status = 1 AND biz_type <> '';
