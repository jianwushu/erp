-- ============================================================================
-- 修复 bill_link.count_qty 被错误写成 true 的历史数据（2026-12-14）
--
-- 现象：采购订单做「发起变更」增加数量并审核后，再点「下推入库」报
--       上游单据 POxxx 第 N 行超出下推上限：最大可关联 X，当前剩余可用 0，本次提交 Y
--
-- 原因：bill_link.count_qty 声明了 DEFAULT true，模型标签也带 `default:true`，
--       GORM 插入时会把 CountQty=false 的零值替换成标签默认值 true，
--       使「采购订单 → 采购订单变更单」等 TraceOnly（仅追溯）关系被当成计入型关系，
--       被 SUM 进上游行的已关联数量，从而超过 qty×(1+容差%) 上限。
--       代码侧已移除该 default 标签（见 server/modules/bill/model/link.go）。
--
-- 执行方式：psql 连接本项目库后执行本脚本（DSN 的 search_path 为 erp）
-- 幂等，可重复执行。
-- ============================================================================

BEGIN;

-- 1) 设计上恒为「仅追溯」的转换规则：一律不计数量
UPDATE bill_link
   SET count_qty = false, updated_at = now()
 WHERE count_qty
   AND rule_code IN (
       'pur_po_to_change',         -- 采购订单 → 采购订单变更单
       'sal_so_to_change',         -- 销售订单 → 销售订单变更单
       'mfg_mo_to_change',         -- 生产订单 → 生产订单变更单
       'mfg_order_to_pick',        -- 生产订单 → 生产领料单
       'mfg_pick_to_return',       -- 生产领料单 → 生产退料单
       'mfg_pick_to_receipt',      -- 生产领料单 → 完工入库单
       'mfg_shortage_to_pr',       -- 生产工单缺料 → 采购申请单
       'sal_outbound_to_shipment'  -- 销售出库 → 发货单
   );

-- 2) 采购申请 → 采购订单：目标订单行已「业务终止」时仅追溯，不占用申请数量
UPDATE bill_link l
   SET count_qty = false, updated_at = now()
 WHERE l.count_qty
   AND l.rule_code = 'pur_req_to_po'
   AND EXISTS (SELECT 1 FROM pur_order_item i WHERE i.id = l.tgt_line_id AND i.closed);

-- 3) 按修复后的关系重算上游行数量（与 bill/link.go recalcAndWriteback 口径一致：
--    linked_qty = 未作废关系之和，executed_qty = 已审核关系之和）
UPDATE pur_order_item i
   SET linked_qty = COALESCE((
           SELECT SUM(l.qty) FROM bill_link l
            WHERE l.src_type = 'pur_order' AND l.src_line_id = i.id
              AND l.count_qty AND l.tgt_status <> 'voided'), 0),
       executed_qty = COALESCE((
           SELECT SUM(l.qty) FROM bill_link l
            WHERE l.src_type = 'pur_order' AND l.src_line_id = i.id
              AND l.count_qty AND l.tgt_status = 'approved'), 0);

UPDATE pur_requisition_item i
   SET linked_qty = COALESCE((
           SELECT SUM(l.qty) FROM bill_link l
            WHERE l.src_type = 'pur_requisition' AND l.src_line_id = i.id
              AND l.count_qty AND l.tgt_status <> 'voided'), 0),
       executed_qty = COALESCE((
           SELECT SUM(l.qty) FROM bill_link l
            WHERE l.src_type = 'pur_requisition' AND l.src_line_id = i.id
              AND l.count_qty AND l.tgt_status = 'approved'), 0);

COMMIT;

-- 复核（执行后应无返回行）：仍存在 qty > 0 却因“仅追溯”关系被占用数量的上游行
-- SELECT i.order_id, i.line_no, i.qty, i.linked_qty, i.executed_qty
--   FROM pur_order_item i
--  WHERE i.linked_qty > i.qty;
