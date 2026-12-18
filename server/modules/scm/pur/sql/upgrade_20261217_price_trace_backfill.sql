-- 2026-12-17：为历史已审核的采购价目变更单与到期替换价目表补齐 bill_link 追溯关系（可重复执行，幂等）
-- 1. pur_price_list -> pur_price_change（TraceOnly，count_qty = false）
INSERT INTO bill_link (
  id, src_type, src_id, src_line_id, tgt_type, tgt_id, tgt_line_id,
  qty, rule_code, tgt_status, count_qty, created_by, created_at, updated_at
)
SELECT
  gen_random_uuid(),
  'pur_price_list',
  c.price_list_id,
  COALESCE(ci.price_list_item_id, c.price_list_id),
  'pur_price_change',
  c.id,
  ci.id,
  0,
  'pur_price_list_to_change',
  c.doc_status,
  false,
  c.created_by,
  COALESCE(c.approved_at, c.created_at),
  NOW()
FROM pur_price_change c
JOIN pur_price_change_item ci ON ci.change_id = c.id
WHERE c.deleted_at IS NULL
  AND c.doc_status = 'approved'
ON CONFLICT (tgt_type, tgt_line_id, src_line_id) DO NOTHING;

-- 2. pur_price_list (旧表) -> pur_price_list (替换新表)（TraceOnly，count_qty = false）
INSERT INTO bill_link (
  id, src_type, src_id, src_line_id, tgt_type, tgt_id, tgt_line_id,
  qty, rule_code, tgt_status, count_qty, created_by, created_at, updated_at
)
SELECT
  gen_random_uuid(),
  'pur_price_list',
  pl.replaced_from_id,
  pl.replaced_from_id,
  'pur_price_list',
  pl.id,
  pl.id,
  0,
  'pur_price_list_replace',
  pl.doc_status,
  false,
  pl.created_by,
  COALESCE(pl.approved_at, pl.created_at),
  NOW()
FROM pur_price_list pl
WHERE pl.deleted_at IS NULL
  AND pl.doc_status = 'approved'
  AND pl.replaced_from_id IS NOT NULL
ON CONFLICT (tgt_type, tgt_line_id, src_line_id) DO NOTHING;
