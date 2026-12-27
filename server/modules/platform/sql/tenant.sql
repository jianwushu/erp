-- platform 模块租户隔离补丁（仅在注册了 tenant 模块时人工执行）
-- file
SELECT tenant_enable('file_object');
-- message
SELECT tenant_enable('msg_inbox');
SELECT tenant_enable('msg_channel_config');
SELECT tenant_enable('msg_scene_route');
DROP INDEX IF EXISTS uk_msg_scene_route_code;
CREATE UNIQUE INDEX uk_msg_scene_route_code
    ON msg_scene_route (tenant_id, scene_code) WHERE deleted_at IS NULL;
-- impexp
SELECT tenant_enable('impexp_job');
-- watermark
SELECT tenant_enable('sys_watermark_config');
DROP INDEX IF EXISTS uk_sys_watermark_config_key;
CREATE UNIQUE INDEX uk_sys_watermark_config_key
    ON sys_watermark_config (tenant_id, config_key) WHERE deleted_at IS NULL;
