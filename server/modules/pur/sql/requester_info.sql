-- pur 采购订单需求方信息补丁（既有库人工执行一次，可重复执行）
-- 说明：schema.sql 已包含 requester_id / requester_dept_id 字段及索引，全新安装无需执行本文件；
--       已建库请先执行本补丁，再重启服务（启动自检会校验该字段）。

ALTER TABLE pur_order ADD COLUMN IF NOT EXISTS requester_id UUID;
ALTER TABLE pur_order ADD COLUMN IF NOT EXISTS requester_dept_id UUID;

CREATE INDEX IF NOT EXISTS ix_pur_order_requester ON pur_order (requester_id, requester_dept_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_requisition_applicant ON pur_requisition (applicant_id, dept_id) WHERE deleted_at IS NULL;
