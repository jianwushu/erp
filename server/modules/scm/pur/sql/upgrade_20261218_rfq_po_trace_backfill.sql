-- 2026-12-18：为历史由供应商报价单定标下推的采购订单补齐 bill_link 追溯关系（可重复执行，幂等，兼容单租户与多租户）
-- 说明：此前 PushRFQToOrder 写入 bill_link 时传了 qty=0 且忽略了校验错误，导致 pur_quote -> pur_order 链路缺失。
DO $$
BEGIN
  IF EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'bill_link'
      AND column_name = 'tenant_id'
  ) THEN
    EXECUTE $sql$
      INSERT INTO bill_link (
        id, tenant_id, src_type, src_id, src_line_id, tgt_type, tgt_id, tgt_line_id,
        qty, rule_code, tgt_status, count_qty, created_by, created_at, updated_at
      )
      SELECT
        gen_random_uuid(),
        o.tenant_id,
        'pur_quote',
        oi.src_id,
        oi.src_line_id,
        'pur_order',
        o.id,
        oi.id,
        oi.qty,
        'pur_quote_to_po',
        o.doc_status,
        false,
        o.created_by,
        o.created_at,
        NOW()
      FROM pur_order o
      JOIN pur_order_item oi ON oi.order_id = o.id
      WHERE o.deleted_at IS NULL
        AND o.doc_status <> 'voided'
        AND oi.src_type = 'pur_quote'
        AND oi.src_id IS NOT NULL
        AND oi.src_line_id IS NOT NULL
        AND oi.qty > 0
        AND NOT EXISTS (
          SELECT 1
          FROM bill_link bl
          WHERE bl.tenant_id = o.tenant_id
            AND bl.tgt_type = 'pur_order'
            AND bl.tgt_line_id = oi.id
            AND bl.src_line_id = oi.src_line_id
        )
    $sql$;
  ELSE
    INSERT INTO bill_link (
      id, src_type, src_id, src_line_id, tgt_type, tgt_id, tgt_line_id,
      qty, rule_code, tgt_status, count_qty, created_by, created_at, updated_at
    )
    SELECT
      gen_random_uuid(),
      'pur_quote',
      oi.src_id,
      oi.src_line_id,
      'pur_order',
      o.id,
      oi.id,
      oi.qty,
      'pur_quote_to_po',
      o.doc_status,
      false,
      o.created_by,
      o.created_at,
      NOW()
    FROM pur_order o
    JOIN pur_order_item oi ON oi.order_id = o.id
    WHERE o.deleted_at IS NULL
      AND o.doc_status <> 'voided'
      AND oi.src_type = 'pur_quote'
      AND oi.src_id IS NOT NULL
      AND oi.src_line_id IS NOT NULL
      AND oi.qty > 0
      AND NOT EXISTS (
        SELECT 1
        FROM bill_link bl
        WHERE bl.tgt_type = 'pur_order'
          AND bl.tgt_line_id = oi.id
          AND bl.src_line_id = oi.src_line_id
      );
  END IF;
END $$;
