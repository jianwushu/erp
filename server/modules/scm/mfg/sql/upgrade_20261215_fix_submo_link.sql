-- mfg 存量库修复脚本：修复「缺料自制补产（mfg_shortage_to_mo）」误写 count_qty=true 导致的父工单 completed_qty / exec_status 污染（可重复执行）

-- 1. 将历史 mfg_shortage_to_mo 关联改为仅追溯（count_qty = false）
UPDATE bill_link
SET count_qty = FALSE,
    updated_at = NOW()
WHERE src_type = 'mfg_order'
  AND tgt_type = 'mfg_order'
  AND rule_code = 'mfg_shortage_to_mo'
  AND count_qty = TRUE;

-- 2. 按真实已审核生产完工入库单（mfg_receipt）重算工单 completed_qty / exec_status / mfg_status
WITH real_rec AS (
    SELECT o.id AS order_id,
           COALESCE(SUM(r.total_good_qty), 0) AS good_qty
    FROM mfg_order o
    LEFT JOIN mfg_receipt r
      ON r.order_id = o.id
     AND r.doc_status = 'approved'
     AND r.deleted_at IS NULL
    WHERE o.deleted_at IS NULL
    GROUP BY o.id
)
UPDATE mfg_order o
SET completed_qty = rr.good_qty,
    exec_status = CASE
        WHEN rr.good_qty >= o.plan_qty AND o.plan_qty > 0 THEN 'done'
        WHEN rr.good_qty > 0 THEN 'partial'
        ELSE 'none'
    END,
    mfg_status = CASE
        WHEN o.closed THEN 'closed'
        WHEN o.mfg_status = 'finished' AND rr.good_qty < o.plan_qty THEN 'started'
        ELSE o.mfg_status
    END,
    updated_at = NOW()
FROM real_rec rr
WHERE o.id = rr.order_id
  AND (
      o.completed_qty <> rr.good_qty
      OR o.exec_status <> CASE
          WHEN rr.good_qty >= o.plan_qty AND o.plan_qty > 0 THEN 'done'
          WHEN rr.good_qty > 0 THEN 'partial'
          ELSE 'none'
      END
  );
