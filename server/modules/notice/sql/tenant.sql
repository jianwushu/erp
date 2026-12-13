-- notice 模块租户隔离补丁（仅在注册了 tenant 模块时人工执行）
SELECT tenant_enable('notice_item');
