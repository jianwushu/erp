-- ============================================================================
-- WP-22 演示租户种子数据 06：销售全链路（价目表/商机/销售计划/报价/SO+硬预留/出库发运/退货/客户360）
-- 租户 ID: 00000000-0000-7000-8000-000000000099
-- ============================================================================

-- 1. 销售价目表（含底价控制）
INSERT INTO sal_price_list (id, tenant_id, bill_no, name, price_level, currency_code, tax_included, effective_from, effective_to, doc_status, remark, approved_by, approved_at, created_by)
VALUES (
  '00000099-0000-7000-8000-000600010001',
  '00000000-0000-7000-8000-000000000099',
  'SPL202610010001',
  '2026Q4 产成品标准销售价目表',
  'STD',
  'CNY',
  true,
  '2026-10-01',
  '2027-03-31',
  'approved',
  '含底价红线，低于底价需销售经理审批',
  '00000099-0000-7000-8000-000100020005',
  '2026-10-01 09:30:00+08',
  '00000099-0000-7000-8000-000100020004'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_price_list_item (id, tenant_id, price_list_id, line_no, item_id, unit_id, min_qty, price, tax_rate, price_with_tax, floor_price, floor_price_with_tax)
VALUES
  ('00000099-0000-7000-8000-000600011001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600010001', 1, '00000099-0000-7000-8000-000300080001', '00000099-0000-7000-8000-000300020002', 1, 1200.00, 13, 1356.00, 1050.00, 1186.50),
  ('00000099-0000-7000-8000-000600011002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600010001', 2, '00000099-0000-7000-8000-000300080002', '00000099-0000-7000-8000-000300020002', 1, 1850.00, 13, 2090.50, 1600.00, 1808.00)
ON CONFLICT (id) DO NOTHING;

-- 2. 2 个销售商机（1 个已赢单转 SO，1 个 75% 谈判中可直接点「下达生产」）
INSERT INTO sal_opportunity (id, tenant_id, bill_no, bill_date, title, customer_id, owner_id, dept_id, stage, win_prob, expected_close_date, currency_code, exchange_rate, tax_included, plan_track_no, total_qty, total_amount, total_tax_amount, total_amount_with_tax, weighted_amount, weighted_amount_with_tax, est_cost, est_profit, est_margin_rate, exec_status, remark, created_by)
VALUES
  ('00000099-0000-7000-8000-000600020001', '00000000-0000-7000-8000-000000000099', 'OPP202611150001', '2026-11-15', '智联自动化产线升级 20 套 X1 控制器项目', '00000099-0000-7000-8000-000300110001', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003', 'won',         100, '2026-12-01', 'CNY', 1, true, 'MTO-2612-001', 20, 24000.00, 3120.00, 27120.00, 24000.00, 27120.00, 13600.00, 10400.00, 43.3333, 'done', '已赢单并转为正式销售订单 SO202612010001', '00000099-0000-7000-8000-000100020004'),
  ('00000099-0000-7000-8000-000600020002', '00000000-0000-7000-8000-000000000099', 'OPP202612100002', '2026-12-10', '东方重工 15 套工业网关 G2 集采项目',     '00000099-0000-7000-8000-000300110002', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003', 'negotiation',  75, '2026-12-25', 'CNY', 1, true, 'MTO-2612-002', 15, 27750.00, 3607.50, 31357.50, 20812.50, 23518.13, 15750.00, 12000.00, 43.2432, 'none', '高概率商机（75%），可直接体验「一键下达生产」', '00000099-0000-7000-8000-000100020004')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_opportunity_item (id, tenant_id, opportunity_id, line_no, item_id, unit_id, qty, base_qty, est_price, tax_rate, est_price_with_tax, est_amount, est_tax_amount, est_amount_with_tax, expected_date)
VALUES
  ('00000099-0000-7000-8000-000600021001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600020001', 1, '00000099-0000-7000-8000-000300080001', '00000099-0000-7000-8000-000300020002', 20, 20, 1200.00, 13, 1356.00, 24000.00, 3120.00, 27120.00, '2026-12-10'),
  ('00000099-0000-7000-8000-000600021002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600020002', 1, '00000099-0000-7000-8000-000300080002', '00000099-0000-7000-8000-000300020002', 15, 15, 1850.00, 13, 2090.50, 27750.00, 3607.50, 31357.50, '2026-12-28')
ON CONFLICT (id) DO NOTHING;

-- 3. 月度销售计划（SFC202612010001，供需求池预测冲减演示）
INSERT INTO sal_forecast (id, tenant_id, bill_no, bill_date, title, period_type, period_start, period_end, owner_id, dept_id, currency_code, exchange_rate, tax_included, doc_status, exec_status, source_channel, total_qty, total_amount, total_tax_amount, total_amount_with_tax, remark, approved_by, approved_at, created_by)
VALUES (
  '00000099-0000-7000-8000-000600030001',
  '00000000-0000-7000-8000-000000000099',
  'SFC202612010001',
  '2026-12-01',
  '2026年12月华东区月度销售预测',
  'month',
  '2026-12-01',
  '2026-12-31',
  '00000099-0000-7000-8000-000100020005',
  '00000099-0000-7000-8000-000100000003',
  'CNY', 1, true, 'approved', 'partial', 'manual',
  30, 36000.00, 4680.00, 40680.00,
  '已由正式销售订单 SO202612010001 冲减 20 套，净预测 10 套',
  '00000099-0000-7000-8000-000100020005',
  '2026-12-01 09:00:00+08',
  '00000099-0000-7000-8000-000100020004'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_forecast_item (id, tenant_id, forecast_id, line_no, customer_id, item_id, unit_id, qty, base_qty, consumed_qty, target_price, tax_rate, target_price_with_tax, est_amount, est_tax_amount, est_amount_with_tax, expected_date)
VALUES (
  '00000099-0000-7000-8000-000600031001',
  '00000000-0000-7000-8000-000000000099',
  '00000099-0000-7000-8000-000600030001',
  1,
  '00000099-0000-7000-8000-000300110001',
  '00000099-0000-7000-8000-000300080001',
  '00000099-0000-7000-8000-000300020002',
  30, 30, 20, 1200.00, 13, 1356.00, 36000.00, 4680.00, 40680.00, '2026-12-25'
)
ON CONFLICT (id) DO NOTHING;

-- 4. 销售报价单（含历史报价供客户 360 售价走势图）
INSERT INTO sal_quotation (id, tenant_id, bill_no, bill_date, customer_id, owner_id, dept_id, source_opp_id, quote_version, valid_from, valid_to, currency_code, exchange_rate, tax_included, payment_term_id, source_channel, doc_status, exec_status, total_qty, total_amount, total_tax_amount, total_amount_with_tax, base_amount, base_amount_with_tax, est_cost, est_profit, est_margin_rate, approved_by, approved_at, created_by)
VALUES
  ('00000099-0000-7000-8000-000600040001', '00000000-0000-7000-8000-000000000099', 'SQ202611250001', '2026-11-25', '00000099-0000-7000-8000-000300110001', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003', '00000099-0000-7000-8000-000600020001', 1, '2026-11-25', '2026-12-25', 'CNY', 1, true, '00000099-0000-7000-8000-000300050002', 'push',   'approved', 'done', 20, 24000.00, 3120.00, 27120.00, 24000.00, 27120.00, 13600.00, 10400.00, 43.3333, '00000099-0000-7000-8000-000100020005', '2026-11-25 14:00:00+08', '00000099-0000-7000-8000-000100020004'),
  ('00000099-0000-7000-8000-000600040002', '00000000-0000-7000-8000-000000000099', 'SQ202609100001', '2026-09-10', '00000099-0000-7000-8000-000300110001', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003', NULL,                                   1, '2026-09-10', '2026-10-10', 'CNY', 1, true, '00000099-0000-7000-8000-000300050002', 'manual', 'approved', 'none', 10, 11800.00, 1534.00, 13334.00, 11800.00, 13334.00,  6800.00,  5000.00, 42.3729, '00000099-0000-7000-8000-000100020005', '2026-09-10 14:00:00+08', '00000099-0000-7000-8000-000100020004')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_quotation_item (id, tenant_id, quotation_id, line_no, item_id, unit_id, qty, base_qty, linked_qty, executed_qty, price, tax_rate, price_with_tax, amount, tax_amount, amount_with_tax, base_amount, base_amount_with_tax, price_source, floor_price, delivery_date)
VALUES
  ('00000099-0000-7000-8000-000600041001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600040001', 1, '00000099-0000-7000-8000-000300080001', '00000099-0000-7000-8000-000300020002', 20, 20, 20, 20, 1200.00, 13, 1356.00, 24000.00, 3120.00, 27120.00, 24000.00, 27120.00, 'price_list', 1050.00, '2026-12-10'),
  ('00000099-0000-7000-8000-000600041002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600040002', 1, '00000099-0000-7000-8000-000300080001', '00000099-0000-7000-8000-000300020002', 10, 10,  0,  0, 1180.00, 13, 1333.40, 11800.00, 1534.00, 13334.00, 11800.00, 13334.00, 'manual',     1050.00, '2026-09-25')
ON CONFLICT (id) DO NOTHING;

-- 5. 2 张销售订单（SO01 已审核部分出库+硬预留10套；SO02 审批中超信用+低毛利特批）
INSERT INTO sal_order (id, tenant_id, bill_no, bill_date, customer_id, owner_id, dept_id, warehouse_id, currency_code, exchange_rate, tax_included, payment_term_id, expected_date, source_quote_id, source_opp_id, plan_track_no, credit_exceeded, credit_warning, below_floor_price, low_margin, reserved, source_channel, doc_status, exec_status, total_qty, total_amount, total_tax_amount, total_amount_with_tax, base_amount, base_amount_with_tax, est_revenue, est_cost, est_profit, est_margin_rate, actual_out_revenue, actual_out_revenue_with_tax, actual_out_cost, actual_return_revenue, actual_return_revenue_with_tax, actual_return_cost, remark, approved_by, approved_at, created_by)
VALUES
  ('00000099-0000-7000-8000-000600050001', '00000000-0000-7000-8000-000000000099', 'SO202612010001', '2026-12-01', '00000099-0000-7000-8000-000300110001', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003', '00000099-0000-7000-8000-000300060002', 'CNY', 1, true, '00000099-0000-7000-8000-000300050002', '2026-12-20', '00000099-0000-7000-8000-000600040001', '00000099-0000-7000-8000-000600020001', 'MTO-2612-001', false, '', false, false, true,  'push',   'approved', 'partial', 20, 24000.00,  3120.00, 27120.00, 24000.00, 27120.00, 24000.00, 13600.00, 10400.00, 43.3333, 12000.00, 13560.00, 6800.00, 1200.00, 1356.00, 680.00, '已发货 10 套，剩余 10 套硬预留锁库', '00000099-0000-7000-8000-000100020005', '2026-12-01 11:00:00+08', '00000099-0000-7000-8000-000100020004'),
  ('00000099-0000-7000-8000-000600050002', '00000000-0000-7000-8000-000000000099', 'SO202612120002', '2026-12-12', '00000099-0000-7000-8000-000300110003', '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003', '00000099-0000-7000-8000-000300060002', 'CNY', 1, true, '00000099-0000-7000-8000-000300050001', '2026-12-30', NULL,                                   NULL,                                   '',             true,  '订单含税金额 92,500.00 超出客户信用额度 80,000.00', true, true, false, 'manual', 'pending',  'none',    50, 81858.41, 10641.59, 92500.00, 81858.41, 92500.00, 81858.41, 52500.00, 29358.41, 35.8649,     0.00,     0.00,    0.00,    0.00,    0.00,   0.00, '蓝海能源超信用+低价特批订单（审批中）', NULL, NULL, '00000099-0000-7000-8000-000100020004')
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_order_item (id, tenant_id, order_id, line_no, item_id, unit_id, qty, base_qty, linked_qty, executed_qty, returned_qty, reserved_qty, price, tax_rate, price_with_tax, amount, tax_amount, amount_with_tax, base_amount, base_amount_with_tax, price_source, floor_price, below_floor, expected_date, warehouse_id, src_type, src_id, src_line_id)
VALUES
  ('00000099-0000-7000-8000-000600051001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600050001', 1, '00000099-0000-7000-8000-000300080001', '00000099-0000-7000-8000-000300020002', 20, 20, 10, 10, 1, 10, 1200.00, 13, 1356.00, 24000.00,  3120.00, 27120.00, 24000.00, 27120.00, 'price_list', 1050.00, false, '2026-12-20', '00000099-0000-7000-8000-000300060002', 'sal_quotation', '00000099-0000-7000-8000-000600040001', '00000099-0000-7000-8000-000600041001'),
  ('00000099-0000-7000-8000-000600051002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000600050002', 1, '00000099-0000-7000-8000-000300080002', '00000099-0000-7000-8000-000300020002', 50, 50,  0,  0, 0,  0, 1637.168142, 13, 1850.00, 81858.41, 10641.59, 92500.00, 81858.41, 92500.00, 'manual', 1600.00, true, '2026-12-30', '00000099-0000-7000-8000-000300060002', '', NULL, NULL)
ON CONFLICT (id) DO NOTHING;

-- 销售订单硬预留记录（20 套已核销 10 套，剩余 10 套锁定成品仓 FG-X1）
INSERT INTO inv_reserve (id, tenant_id, reserve_type, bill_type, bill_id, bill_no, bill_line_id, plan_track_no, warehouse_id, location_id, item_id, batch_id, stock_status, qty, consumed_qty, released_qty, status, created_by)
VALUES (
  '00000099-0000-7000-8000-000600052001',
  '00000000-0000-7000-8000-000000000099',
  'hard',
  'sal_order',
  '00000099-0000-7000-8000-000600050001',
  'SO202612010001',
  '00000099-0000-7000-8000-000600051001',
  'MTO-2612-001',
  '00000099-0000-7000-8000-000300060002',
  '00000099-0000-7000-8000-000300070003',
  '00000099-0000-7000-8000-000300080001',
  '00000000-0000-0000-0000-000000000000',
  'normal',
  20, 10, 0, 'partial',
  '00000099-0000-7000-8000-000100020005'
)
ON CONFLICT (id) DO NOTHING;

-- 6. 销售出库单 SOT202612050001（已审核过账）+ 发运签收 + 销售退货单 SRT202612080001（已审核过账）
INSERT INTO sal_outbound (id, tenant_id, bill_no, bill_date, customer_id, warehouse_id, order_id, currency_code, exchange_rate, tax_included, source_channel, doc_status, exec_status, post_seq, total_qty, total_amount, total_tax_amount, total_amount_with_tax, base_amount, base_amount_with_tax, total_cost_amount, actual_profit, actual_margin_rate, on_time_delivery, remark, approved_by, approved_at, created_by)
VALUES (
  '00000099-0000-7000-8000-000600060001',
  '00000000-0000-7000-8000-000000000099',
  'SOT202612050001',
  '2026-12-05',
  '00000099-0000-7000-8000-000300110001',
  '00000099-0000-7000-8000-000300060002',
  '00000099-0000-7000-8000-000600050001',
  'CNY', 1, true, 'push', 'approved', 'partial', 1,
  10, 12000.00, 1560.00, 13560.00, 12000.00, 13560.00, 6800.00, 5200.00, 43.3333, true,
  '智联自动化首批 10 套出库（含序列号追溯）',
  '00000099-0000-7000-8000-000100020005',
  '2026-12-05 14:30:00+08',
  '00000099-0000-7000-8000-000100020006'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_outbound_item (id, tenant_id, outbound_id, line_no, so_id, so_item_id, item_id, unit_id, qty, base_qty, linked_qty, returned_qty, warehouse_id, location_id, serial_nos, price, tax_rate, price_with_tax, amount, tax_amount, amount_with_tax, base_amount, base_amount_with_tax, cost_unit_price, cost_amount, line_profit, on_time)
VALUES (
  '00000099-0000-7000-8000-000600061001',
  '00000000-0000-7000-8000-000000000099',
  '00000099-0000-7000-8000-000600060001',
  1,
  '00000099-0000-7000-8000-000600050001',
  '00000099-0000-7000-8000-000600051001',
  '00000099-0000-7000-8000-000300080001',
  '00000099-0000-7000-8000-000300020002',
  10, 10, 1, 1,
  '00000099-0000-7000-8000-000300060002',
  '00000099-0000-7000-8000-000300070003',
  'SN-X1-2611001,SN-X1-2611002',
  1200.00, 13, 1356.00, 12000.00, 1560.00, 13560.00, 12000.00, 13560.00, 680.00, 6800.00, 5200.00, true
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_shipment (id, tenant_id, shipment_no, customer_id, outbound_ids, outbound_nos, carrier, tracking_no, ship_status, shipped_at, delivered_at, receiver_name, receiver_phone, shipping_address, freight_amount, receipt_note, created_by)
VALUES (
  '00000099-0000-7000-8000-000600070001',
  '00000000-0000-7000-8000-000000000099',
  'SHP202612050001',
  '00000099-0000-7000-8000-000300110001',
  '["00000099-0000-7000-8000-000600060001"]',
  'SOT202612050001',
  '顺丰速运',
  'SF202612058888',
  'delivered',
  '2026-12-05 16:00:00+08',
  '2026-12-06 10:30:00+08',
  '黄伟',
  '13987650001',
  '上海市浦东新区张江高科技园区科苑路88号',
  120.00,
  '外包装完好，客户签收确认',
  '00000099-0000-7000-8000-000100020006'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_return (id, tenant_id, bill_no, bill_date, customer_id, warehouse_id, return_type, outbound_id, order_id, currency_code, exchange_rate, tax_included, return_reason, is_quality_issue, source_channel, doc_status, post_seq, total_qty, total_amount, total_tax_amount, total_amount_with_tax, base_amount, base_amount_with_tax, total_cost_amount, remark, approved_by, approved_at, created_by)
VALUES (
  '00000099-0000-7000-8000-000600080001',
  '00000000-0000-7000-8000-000000000099',
  'SRT202612080001',
  '2026-12-08',
  '00000099-0000-7000-8000-000300110001',
  '00000099-0000-7000-8000-000300060002',
  'good',
  '00000099-0000-7000-8000-000600060001',
  '00000099-0000-7000-8000-000600050001',
  'CNY', 1, true, '客户现场多订 1 套未拆封良品退回', false, 'push', 'approved', 1,
  1, 1200.00, 156.00, 1356.00, 1200.00, 1356.00, 680.00,
  '良品退回成品仓，按原出库成本 680.00 冲回',
  '00000099-0000-7000-8000-000100020005',
  '2026-12-08 15:00:00+08',
  '00000099-0000-7000-8000-000100020004'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_return_item (id, tenant_id, return_id, line_no, outbound_id, outbound_item_id, so_id, so_item_id, item_id, unit_id, qty, base_qty, warehouse_id, location_id, price, tax_rate, price_with_tax, amount, tax_amount, amount_with_tax, base_amount, base_amount_with_tax, cost_unit_price, cost_amount)
VALUES (
  '00000099-0000-7000-8000-000600081001',
  '00000000-0000-7000-8000-000000000099',
  '00000099-0000-7000-8000-000600080001',
  1,
  '00000099-0000-7000-8000-000600060001',
  '00000099-0000-7000-8000-000600061001',
  '00000099-0000-7000-8000-000600050001',
  '00000099-0000-7000-8000-000600051001',
  '00000099-0000-7000-8000-000300080001',
  '00000099-0000-7000-8000-000300020002',
  1, 1,
  '00000099-0000-7000-8000-000300060002',
  '00000099-0000-7000-8000-000300070003',
  1200.00, 13, 1356.00, 1200.00, 156.00, 1356.00, 1200.00, 1356.00, 680.00, 680.00
)
ON CONFLICT (id) DO NOTHING;

-- 7. 单据关系（bill_link，严格保证 I4_SAL 一致性）
INSERT INTO bill_link (id, tenant_id, src_type, src_id, src_line_id, tgt_type, tgt_id, tgt_line_id, qty, rule_code, tgt_status, created_by)
VALUES
  ('00000099-0000-7000-8000-000600090001', '00000000-0000-7000-8000-000000000099', 'sal_quotation', '00000099-0000-7000-8000-000600040001', '00000099-0000-7000-8000-000600041001', 'sal_order',    '00000099-0000-7000-8000-000600050001', '00000099-0000-7000-8000-000600051001', 20, 'sal_quote_to_order',     'approved', '00000099-0000-7000-8000-000100020004'),
  ('00000099-0000-7000-8000-000600090002', '00000000-0000-7000-8000-000000000099', 'sal_order',     '00000099-0000-7000-8000-000600050001', '00000099-0000-7000-8000-000600051001', 'sal_outbound', '00000099-0000-7000-8000-000600060001', '00000099-0000-7000-8000-000600061001', 10, 'sal_order_to_outbound',  'approved', '00000099-0000-7000-8000-000100020006'),
  ('00000099-0000-7000-8000-000600090003', '00000000-0000-7000-8000-000000000099', 'sal_outbound',  '00000099-0000-7000-8000-000600060001', '00000099-0000-7000-8000-000600061001', 'sal_return',   '00000099-0000-7000-8000-000600080001', '00000099-0000-7000-8000-000600081001',  1, 'sal_outbound_to_return', 'approved', '00000099-0000-7000-8000-000100020004')
ON CONFLICT (id) DO NOTHING;

-- 8. 销售出库与退货对应的库存流水（inv_ledger，严格保证 I8_SAL）
INSERT INTO inv_ledger (id, tenant_id, ledger_no, warehouse_id, location_id, item_id, batch_id, stock_status, bill_type, bill_id, bill_no, bill_line_id, post_seq, direction, qty, before_qty, after_qty, unit_cost, amount, cost_method, cost_scope_id, posted_at, posted_by)
VALUES
  ('00000099-0000-7000-8000-000600100001', '00000000-0000-7000-8000-000000000099', 'LDG202612050001', '00000099-0000-7000-8000-000300060002', '00000099-0000-7000-8000-000300070003', '00000099-0000-7000-8000-000300080001', '00000000-0000-0000-0000-000000000000', 'normal', 'sal_outbound', '00000099-0000-7000-8000-000600060001', 'SOT202612050001', '00000099-0000-7000-8000-000600061001', 1, 'out', 10, 40, 30, 680.00, 6800.00, 'mwa', '00000000-0000-0000-0000-000000000000', '2026-12-05 14:30:00+08', '00000099-0000-7000-8000-000100020006'),
  ('00000099-0000-7000-8000-000600100002', '00000000-0000-7000-8000-000000000099', 'LDG202612080001', '00000099-0000-7000-8000-000300060002', '00000099-0000-7000-8000-000300070003', '00000099-0000-7000-8000-000300080001', '00000000-0000-0000-0000-000000000000', 'normal', 'sal_return',   '00000099-0000-7000-8000-000600080001', 'SRT202612080001', '00000099-0000-7000-8000-000600081001', 1, 'in',   1, 30, 31, 680.00,  680.00, 'mwa', '00000000-0000-0000-0000-000000000000', '2026-12-08 15:00:00+08', '00000099-0000-7000-8000-000100020005')
ON CONFLICT (id) DO NOTHING;

-- 9. 客户 360：月度信誉评分、客户评价与异常事件
INSERT INTO sal_customer_score (id, tenant_id, customer_id, period_month, payment_on_time_rate, payment_score, return_rate, return_score, fulfill_rate, fulfill_score, eval_raw_avg, eval_score, incident_deduct, total_score, grade, outbound_qty, non_quality_return_qty, order_count, cancelled_count, eval_count, incident_count, has_fin_data)
VALUES
  ('00000099-0000-7000-8000-000600110001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300110001', '2026-11', 98.00, 34.30, 96.00, 19.20, 95.00, 14.25, 87.50, 26.25, 0.00, 94.00, 'A', 50, 1, 5, 0, 2, 0, true),
  ('00000099-0000-7000-8000-000600110002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300110002', '2026-11', 90.00, 31.50, 95.00, 19.00, 80.00, 12.00, 68.33, 20.50, 0.00, 83.00, 'B', 30, 0, 3, 0, 1, 0, true),
  ('00000099-0000-7000-8000-000600110003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300110003', '2026-11', 82.00, 28.70, 90.00, 18.00, 75.00, 11.25, 60.17, 18.05, 0.00, 76.00, 'B', 20, 0, 2, 0, 1, 0, true),
  ('00000099-0000-7000-8000-000600110004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300110004', '2026-11', 68.00, 23.80, 88.00, 17.60, 70.00, 10.50, 63.67, 19.10, 7.00, 64.00, 'C', 15, 2, 2, 1, 1, 1, true)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_customer_eval (id, tenant_id, bill_no, bill_date, customer_id, eval_mode, eval_period, star_rating, communication_score, payment_willingness_score, potential_score, cooperation_score, total_score, tags, comment, doc_status, evaluator_id, approved_by, approved_at, created_by)
VALUES (
  '00000099-0000-7000-8000-000600120001',
  '00000000-0000-7000-8000-000000000099',
  'CEV202611300001',
  '2026-11-30',
  '00000099-0000-7000-8000-000300110001',
  'period',
  '2026-11',
  5, 92, 95, 94, 90, 92.75, '回款准时,高复购', '战略重点客户，付款及时且需求稳定增长', 'approved',
  '00000099-0000-7000-8000-000100020004',
  '00000099-0000-7000-8000-000100020005',
  '2026-11-30 16:30:00+08',
  '00000099-0000-7000-8000-000100020004'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO sal_customer_incident (id, tenant_id, customer_id, incident_date, incident_type, severity, title, description, deduct_score, status, recorded_by, created_by)
VALUES (
  '00000099-0000-7000-8000-000600130001',
  '00000000-0000-7000-8000-000000000099',
  '00000099-0000-7000-8000-000300110004',
  '2026-11-22',
  'overdue',
  'medium',
  '三季度货款逾期 18 天',
  '货款超出信用账期 18 天经财务二次催收后结清，扣 7 分',
  7.00,
  'resolved',
  '00000099-0000-7000-8000-000100020008',
  '00000099-0000-7000-8000-000100020008'
)
ON CONFLICT (id) DO NOTHING;
