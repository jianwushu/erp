-- pur 采购模块审批流接入补丁（既有库人工执行一次，可重复执行）
-- 说明：schema.sql 已包含 wf_instance_id 字段，全新安装无需执行本文件；
--       已建库请先执行本补丁，再重启服务（启动自检会校验该字段）。
-- 依赖：workflow 模块（wf_definition / wf_instance）。

ALTER TABLE pur_requisition  ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE pur_price_list   ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE pur_price_change ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE pur_order        ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE pur_order_change ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE pur_receipt      ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE pur_return       ADD COLUMN IF NOT EXISTS wf_instance_id UUID;

-- 审批中心反查单据：按流程实例 ID 定位业务单据
CREATE INDEX IF NOT EXISTS ix_pur_requisition_wf  ON pur_requisition  (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_list_wf   ON pur_price_list   (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_change_wf ON pur_price_change (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_wf        ON pur_order        (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_change_wf ON pur_order_change (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receipt_wf      ON pur_receipt      (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_return_wf       ON pur_return       (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;

-- 待审批单据列表（审批中心 / 待办提醒）
CREATE INDEX IF NOT EXISTS ix_pur_requisition_pending  ON pur_requisition  (doc_status) WHERE doc_status = 'pending' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_list_pending   ON pur_price_list   (doc_status) WHERE doc_status = 'pending' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_change_pending ON pur_price_change (doc_status) WHERE doc_status = 'pending' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_pending        ON pur_order        (doc_status) WHERE doc_status = 'pending' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_change_pending ON pur_order_change (doc_status) WHERE doc_status = 'pending' AND deleted_at IS NULL;
