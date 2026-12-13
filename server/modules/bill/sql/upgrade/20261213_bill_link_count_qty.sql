-- ============================================================================
-- bill_link 增加 count_qty：区分“计入数量的关系”与“仅追溯的关系”
--
-- 背景：采购申请 → 询价单 原本也写一条数量关系，导致询价审核后采购申请行
--       linked_qty / executed_qty 被提前吃满（甚至显示“已执行”），
--       之后比价定标下推采购订单时又被同一行重复计数，报“超出下推上限”。
--
-- 本脚本：1) 加列；2) 把现有“采购申请→询价单”关系回填为仅追溯；3) 重算受影响申请行与单头。
-- 可重复执行。需要人工执行（连库时带 search_path=erp，与 server/config/config.yaml 一致）：
--   psql "$DATABASE_URL" -f server/modules/bill/sql/upgrade/20261213_bill_link_count_qty.sql
-- ============================================================================

BEGIN;

-- 1. 加列（默认 true 兼容历史数据：历史关系默认仍计入数量）
ALTER TABLE bill_link ADD COLUMN IF NOT EXISTS count_qty boolean NOT NULL DEFAULT true;

-- 2. 询价关系回填为“仅追溯”，不再占用申请数量
UPDATE bill_link
SET count_qty = false, updated_at = now()
WHERE rule_code = 'pur_req_to_rfq' AND count_qty IS DISTINCT FROM false;

-- 3. 重算采购申请行（只统计计入型关系，口径同 bill.recalcAndWriteback）
UPDATE pur_requisition_item i
SET linked_qty = COALESCE((
        SELECT SUM(l.qty) FROM bill_link l
        WHERE l.src_type = 'pur_requisition' AND l.src_line_id = i.id
          AND l.count_qty AND l.tgt_status <> 'voided'), 0),
    executed_qty = COALESCE((
        SELECT SUM(l.qty) FROM bill_link l
        WHERE l.src_type = 'pur_requisition' AND l.src_line_id = i.id
          AND l.count_qty AND l.tgt_status = 'approved'), 0)
WHERE EXISTS (SELECT 1 FROM bill_link l
              WHERE l.src_type = 'pur_requisition' AND l.src_line_id = i.id);

-- 4. 重算采购申请单头 exec_status（口径同 prSourceProvider.Writeback）
UPDATE pur_requisition h SET exec_status = CASE
        WHEN NOT EXISTS (SELECT 1 FROM pur_requisition_item i
                         WHERE i.requisition_id = h.id) THEN 'none'
        WHEN NOT EXISTS (SELECT 1 FROM pur_requisition_item i
                         WHERE i.requisition_id = h.id AND NOT i.closed AND i.executed_qty < i.qty) THEN 'done'
        WHEN EXISTS (SELECT 1 FROM pur_requisition_item i
                     WHERE i.requisition_id = h.id AND (i.linked_qty > 0 OR i.executed_qty > 0)) THEN 'partial'
        ELSE 'none'
    END,
    updated_at = now()
WHERE h.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM pur_requisition_item i WHERE i.requisition_id = h.id);

COMMIT;
