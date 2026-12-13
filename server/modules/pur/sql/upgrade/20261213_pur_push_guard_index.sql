-- =============================================================================
-- pur：下推守卫与“已下推”标识所需的两个支撑索引
--   1. ix_pur_rfq_item_src_pr_line：反查“该采购申请行是否已有进行中的询价单”
--   2. ix_pur_order_source_compare：反查“该比价定标单是否已生成采购订单”
-- 说明：
--   * 仅新增索引，不改变任何表结构与数据，可重复执行（IF NOT EXISTS）。
--   * 执行：psql "$DATABASE_URL" -f server/modules/pur/sql/upgrade/20261213_pur_push_guard_index.sql
--   * 与 schema.sql 中的定义保持一致。
-- =============================================================================

CREATE INDEX IF NOT EXISTS ix_pur_rfq_item_src_pr_line
    ON pur_rfq_item (src_pr_line_id) WHERE src_pr_line_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_pur_order_source_compare
    ON pur_order (source_compare_id) WHERE deleted_at IS NULL AND source_compare_id IS NOT NULL;
