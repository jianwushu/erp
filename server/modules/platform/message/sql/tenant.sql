-- message 模块租户隔离补丁（仅在注册了 tenant 模块时人工执行）
SELECT tenant_enable('msg_inbox');
SELECT tenant_enable('msg_channel_config');
