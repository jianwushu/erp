-- ============================================================================
-- WP-22 演示租户种子数据 02：编码规则、BOTP 转换规则、业务流程、参数、会计期间、DAG 审批流与待办
-- 租户 ID: 00000000-0000-7000-8000-000000000099
-- ============================================================================

-- 1. 编码规则（覆盖核心单据类型）
INSERT INTO bill_code_rule (id, tenant_id, bill_type, name, prefix, date_fmt, seq_len, reset_policy, allow_gap, remark)
VALUES
  ('00000099-0000-7000-8000-000200010001', '00000000-0000-7000-8000-000000000099', 'pur_requisition', '采购申请单', 'PR',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010002', '00000000-0000-7000-8000-000000000099', 'pur_rfq',         '询价单',     'RFQ', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010003', '00000000-0000-7000-8000-000000000099', 'pur_quote',       '供应商报价', 'QT',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010004', '00000000-0000-7000-8000-000000000099', 'pur_compare',     '比价定标单', 'CMP', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010005', '00000000-0000-7000-8000-000000000099', 'pur_price_list',  '采购价目表', 'PPL', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010006', '00000000-0000-7000-8000-000000000099', 'pur_order',       '采购订单',   'PO',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010007', '00000000-0000-7000-8000-000000000099', 'pur_receipt',     '采购入库单', 'GRN', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010008', '00000000-0000-7000-8000-000000000099', 'pur_return',      '采购退料单', 'PRT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010009', '00000000-0000-7000-8000-000000000099', 'sal_opportunity', '销售商机',   'OPP', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010010', '00000000-0000-7000-8000-000000000099', 'sal_forecast',    '销售计划',   'SFC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010011', '00000000-0000-7000-8000-000000000099', 'sal_quotation',   '销售报价单', 'SQ',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010012', '00000000-0000-7000-8000-000000000099', 'sal_price_list',  '销售价目表', 'SPL', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010013', '00000000-0000-7000-8000-000000000099', 'sal_order',       '销售订单',   'SO',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010014', '00000000-0000-7000-8000-000000000099', 'sal_outbound',    '销售出库单', 'SOT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010015', '00000000-0000-7000-8000-000000000099', 'sal_return',      '销售退货单', 'SRT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010016', '00000000-0000-7000-8000-000000000099', 'inv_init',        '期初库存单', 'INI', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010017', '00000000-0000-7000-8000-000000000099', 'inv_other_in',    '其他入库单', 'OIN', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010018', '00000000-0000-7000-8000-000000000099', 'inv_other_out',   '其他出库单', 'OOT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010019', '00000000-0000-7000-8000-000000000099', 'inv_transfer',    '调拨单',     'TRF', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010020', '00000000-0000-7000-8000-000000000099', 'inv_count_plan',  '盘点方案',   'CNP', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010021', '00000000-0000-7000-8000-000000000099', 'inv_count',       '盘点单',     'CNT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010022', '00000000-0000-7000-8000-000000000099', 'inv_count_diff',  '盘盈盘亏单', 'CND', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010023', '00000000-0000-7000-8000-000000000099', 'plan_demand',     '需求单',     'DMD', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010024', '00000000-0000-7000-8000-000000000099', 'plan_order',      '计划订单',   'PLO', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010025', '00000000-0000-7000-8000-000000000099', 'mfg_order',       '生产订单',   'MO',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010026', '00000000-0000-7000-8000-000000000099', 'mfg_pick',        '生产领料单', 'MPK', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010027', '00000000-0000-7000-8000-000000000099', 'mfg_return',      '生产退料单', 'MRT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010028', '00000000-0000-7000-8000-000000000099', 'mfg_receipt',     '生产入库单', 'MRC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010029', '00000000-0000-7000-8000-000000000099', 'fin_ap',          '应付单',     'AP',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010030', '00000000-0000-7000-8000-000000000099', 'fin_ar',          '应收单',     'AR',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010031', '00000000-0000-7000-8000-000000000099', 'fin_payment',     '付款单',     'PAY', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010032', '00000000-0000-7000-8000-000000000099', 'fin_collection',  '收款单',     'REC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010033', '00000000-0000-7000-8000-000000000099', 'fin_voucher',     '业务凭证',   'VCH', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则')
ON CONFLICT (id) DO NOTHING;

-- 2. 单据转换规则（BOTP）
INSERT INTO bill_convert_rule (id, tenant_id, rule_code, name, src_type, tgt_type, enabled, merge_policy, split_policy, over_tolerance, require_src_approved, field_mapping, remark)
VALUES
  ('00000099-0000-7000-8000-000200020001', '00000000-0000-7000-8000-000000000099', 'pur_req_to_po',          '采购申请转采购订单',   'pur_requisition', 'pur_order',       true, 'by_partner', 'by_supplier', 0, true,  '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020002', '00000000-0000-7000-8000-000000000099', 'pur_compare_to_po',      '比价定标转采购订单',   'pur_compare',     'pur_order',       true, 'by_partner', 'by_supplier', 0, true,  '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020003', '00000000-0000-7000-8000-000000000099', 'pur_po_to_receipt',      '采购订单转采购入库',   'pur_order',       'pur_receipt',     true, 'by_partner', 'none',        5, true,  '{}'::jsonb, '允许 5% 超收容差'),
  ('00000099-0000-7000-8000-000200020004', '00000000-0000-7000-8000-000000000099', 'pur_receipt_to_return',  '采购入库转采购退料',   'pur_receipt',     'pur_return',      true, 'none',       'none',        0, true,  '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020005', '00000000-0000-7000-8000-000000000099', 'sal_quote_to_order',     '销售报价转销售订单',   'sal_quotation',   'sal_order',       true, 'none',       'none',        0, true,  '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020006', '00000000-0000-7000-8000-000000000099', 'sal_order_to_outbound',  '销售订单转销售出库',   'sal_order',       'sal_outbound',    true, 'by_partner', 'by_warehouse',0, true,  '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020007', '00000000-0000-7000-8000-000000000099', 'sal_outbound_to_return', '销售出库转销售退货',   'sal_outbound',    'sal_return',      true, 'none',       'none',        0, true,  '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020008', '00000000-0000-7000-8000-000000000099', 'plan_order_to_mfg',      '计划订单投放生产订单', 'plan_order',      'mfg_order',       true, 'none',       'none',        0, false, '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020009', '00000000-0000-7000-8000-000000000099', 'plan_order_to_pr',       '计划订单投放采购申请', 'plan_order',      'pur_requisition', true, 'none',       'none',        0, false, '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020010', '00000000-0000-7000-8000-000000000099', 'mfg_order_to_pick',      '生产订单转生产领料',   'mfg_order',       'mfg_pick',        true, 'none',       'by_warehouse',0, true,  '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020011', '00000000-0000-7000-8000-000000000099', 'mfg_order_to_receipt',   '生产订单转完工入库',   'mfg_order',       'mfg_receipt',     true, 'none',       'none',        0, true,  '{}'::jsonb, '演示租户 BOTP')
ON CONFLICT (id) DO NOTHING;

-- 3. 业务参数（租户级）
-- 缺料补采已改为人工触发，清理历史自动动作参数
DELETE FROM bill_param WHERE param_key = 'mfg.shortage.action';
INSERT INTO bill_param (id, tenant_id, param_key, module, name, value_type, param_value, options, remark)
VALUES
  ('00000099-0000-7000-8000-000200030001', '00000000-0000-7000-8000-000000000099', 'bill.price.tax_included',         'bill', '默认按含税价录入',     'bool',   'true',     '[]'::jsonb, '单据默认含税单价录入'),
  ('00000099-0000-7000-8000-000200030002', '00000000-0000-7000-8000-000000000099', 'bill.push.over_tolerance',        'bill', '下推超额容差(%)',      'number', '5',        '[]'::jsonb, '允许 5% 收货容差'),
  ('00000099-0000-7000-8000-000200030003', '00000000-0000-7000-8000-000000000099', 'inv.cost.scope',                  'inv',  '成本核算范围',         'enum',   'tenant',   '["tenant","warehouse"]'::jsonb, '全租户统一移动加权成本'),
  ('00000099-0000-7000-8000-000200030004', '00000000-0000-7000-8000-000000000099', 'inv.allow_negative',              'inv',  '全局允许负库存',       'bool',   'false',    '[]'::jsonb, '严禁负库存'),
  ('00000099-0000-7000-8000-000200030005', '00000000-0000-7000-8000-000000000099', 'pur.compare.min_quotes',          'pur',  '货比三家最少报价数',   'number', '3',        '[]'::jsonb, '至少 3 家有效报价'),
  ('00000099-0000-7000-8000-000200030006', '00000000-0000-7000-8000-000000000099', 'pur.compare.amount_threshold',    'pur',  '强制比价金额门槛',     'number', '10000.00', '[]'::jsonb, '超过 1 万元需比价'),
  ('00000099-0000-7000-8000-000200030007', '00000000-0000-7000-8000-000000000099', 'sal.credit.control',              'sal',  '客户信用控制模式',     'enum',   'warn',     '["off","warn","approve","block"]'::jsonb, '超信用预警并触发特批'),
  ('00000099-0000-7000-8000-000200030008', '00000000-0000-7000-8000-000000000099', 'sal.preview.cost_basis',          'sal',  '销售预览成本口径',     'enum',   'avg',      '["avg","latest_pur","price_list","standard","bom_rollup"]'::jsonb, '优先移动平均成本'),
  ('00000099-0000-7000-8000-000200030010', '00000000-0000-7000-8000-000000000099', 'mfg.order.auto_release_on_approve','mfg', '工单审核后自动下达',   'bool',   'true',     '[]'::jsonb, '审核通过即刻下达并预扣库存'),
  ('00000099-0000-7000-8000-000200030011', '00000000-0000-7000-8000-000000000099', 'erp.mcp.max_sensitivity',         'bill', 'MCP 最高返回敏感级',   'enum',   'S1',       '["S0","S1","S2","S3"]'::jsonb, '默认脱敏至 S1')
ON CONFLICT (id) DO NOTHING;

-- 4. 会计期间（2026-11 已关账 + 2026-12 开放）
INSERT INTO bill_period (id, tenant_id, year, month, inv_status, fin_status, inv_closed_at, inv_closed_by, fin_closed_at, fin_closed_by, remark)
VALUES
  ('00000099-0000-7000-8000-000200040001', '00000000-0000-7000-8000-000000000099', 2026, 11, 'closed', 'closed', '2026-12-01 09:00:00+08', '00000099-0000-7000-8000-000100020008', '2026-12-01 10:00:00+08', '00000099-0000-7000-8000-000100020008', '上月已完成对账与月结关账'),
  ('00000099-0000-7000-8000-000200040002', '00000000-0000-7000-8000-000000000099', 2026, 12, 'open',   'open',   NULL, NULL, NULL, NULL, '当前业务期间（开放中）')
ON CONFLICT (id) DO NOTHING;

-- 5. 业务流程编排（bill_biz_flow）
INSERT INTO bill_biz_flow (id, tenant_id, bill_type, trigger_event, name, actions, enabled, remark)
VALUES
  (
    '00000099-0000-7000-8000-000200050001',
    '00000000-0000-7000-8000-000000000099',
    'pur_order',
    'on_approved',
    '采购订单审核后通知仓管备货',
    '[{"type":"notify","roles":["wh_keeper"],"title":"采购订单已审核，请关注预计到货"}]'::jsonb,
    true,
    '演示流程编排'
  ),
  (
    '00000099-0000-7000-8000-000200050002',
    '00000000-0000-7000-8000-000000000099',
    'sal_order',
    'on_approved',
    '销售订单审核后通知计划部排产',
    '[{"type":"notify","roles":["plan_mfg_lead"],"title":"新销售订单已锁库审核，请评估排产"}]'::jsonb,
    true,
    '演示流程编排'
  )
ON CONFLICT (id) DO NOTHING;

-- 6. 4 条可视化 DAG 审批流定义（wf_definition）
INSERT INTO wf_definition (id, tenant_id, code, name, category, description, nodes, graph, settings, form_schema, status, version, created_by)
VALUES
  (
    '00000099-0000-7000-8000-000200060001',
    '00000000-0000-7000-8000-000000000099',
    'pur_order',
    '采购订单分级审批（金额分流+财务会签）',
    'pur',
    '含税金额 <= 50,000 由采购经理审批；> 50,000 需采购经理+财务+总经理并行会签并抄送财务',
    '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020003"]},
      {"key":"exec_countersign","name":"财务与总经理会签","approveMode":"all","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020008","00000099-0000-7000-8000-000100020001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"发起采购订单","x":80,"y":160},
        {"id":"cond_amt","type":"exclusive_gateway","name":"金额分流(>5万)","x":260,"y":160},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":460,"y":80,"approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020003"]},
        {"id":"n_countersign","type":"approval","name":"财务+总经理会签","x":460,"y":240,"approveMode":"all","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020008","00000099-0000-7000-8000-000100020001"]},
        {"id":"n_cc_fin","type":"cc","name":"抄送财务部","x":680,"y":160,"approverType":"user","approverIds":["00000099-0000-7000-8000-000100020008"]},
        {"id":"end","type":"end","name":"审批完成","x":860,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_amt","priority":1},
        {"id":"e2","from":"cond_amt","to":"n_pur_mgr","label":"<= 50000","priority":1,"conditions":[{"field":"totalAmountWithTax","operator":"lte","value":50000}]},
        {"id":"e3","from":"cond_amt","to":"n_countersign","label":"> 50000","priority":2,"conditions":[{"field":"totalAmountWithTax","operator":"gt","value":50000}]},
        {"id":"e4","from":"n_pur_mgr","to":"n_cc_fin","priority":1},
        {"id":"e5","from":"n_countersign","to":"n_cc_fin","priority":1},
        {"id":"e6","from":"n_cc_fin","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060002',
    '00000000-0000-7000-8000-000000000099',
    'sal_order',
    '销售订单审批（超信用/低毛利特批）',
    'sal',
    '常规订单由销售经理审批；超信用或低毛利订单追加总经理特批',
    '[
      {"key":"sal_mgr_approve","name":"销售经理审批","approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020005"]},
      {"key":"ceo_special","name":"总经理特批","approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交销售订单","x":80,"y":160},
        {"id":"n_sal_mgr","type":"approval","name":"销售经理审批","x":280,"y":160,"approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020005"]},
        {"id":"cond_risk","type":"exclusive_gateway","name":"超信用或低毛利?","x":480,"y":160},
        {"id":"n_ceo","type":"approval","name":"总经理特批","x":680,"y":80,"approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020001"]},
        {"id":"end","type":"end","name":"锁库生效","x":880,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_sal_mgr","priority":1},
        {"id":"e2","from":"n_sal_mgr","to":"cond_risk","priority":1},
        {"id":"e3","from":"cond_risk","to":"n_ceo","label":"需特批","priority":1,"conditions":[{"field":"creditExceeded","operator":"eq","value":true}]},
        {"id":"e4","from":"cond_risk","to":"end","label":"正常","priority":2,"isDefault":true},
        {"id":"e5","from":"n_ceo","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060003',
    '00000000-0000-7000-8000-000000000099',
    'inv_count_diff',
    '盘盈盘亏调账审批',
    'inv',
    '盘点差异单经财务核对后由管理员审批生效',
    '[
      {"key":"fin_check","name":"财务复核","approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020008"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交盘盈亏单","x":80,"y":140},
        {"id":"n_fin","type":"approval","name":"财务复核","x":320,"y":140,"approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020008"]},
        {"id":"end","type":"end","name":"过账生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_fin","priority":1},
        {"id":"e2","from":"n_fin","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060004',
    '00000000-0000-7000-8000-000000000099',
    'mdm_bom',
    'BOM 版本发布与变更审批',
    'mdm',
    'BOM 变更经计划生产主管审核后正式启用',
    '[
      {"key":"plan_lead_approve","name":"计划生产主管审核","approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020007"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交 BOM 变更","x":80,"y":140},
        {"id":"n_plan","type":"approval","name":"计划生产主管审核","x":320,"y":140,"approveMode":"any","approverType":"user","approverIds":["00000099-0000-7000-8000-000100020007"]},
        {"id":"end","type":"end","name":"BOM 生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_plan","priority":1},
        {"id":"e2","from":"n_plan","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  )
ON CONFLICT (id) DO NOTHING;

-- 7. 预置 2 条进行中审批实例 + 3 条待办任务 + 1 条未读抄送（关联 05 中的待审 PO 与 06 中的待审超信用 SO）
INSERT INTO wf_instance (id, tenant_id, definition_id, definition_code, definition_name, definition_version, active_nodes, biz_type, biz_id, title, summary, form_data, initiator_id, initiator_name, initiator_dept_id, current_node_index, current_node_name, status, created_by)
VALUES
  (
    '00000099-0000-7000-8000-000200070001',
    '00000000-0000-7000-8000-000000000099',
    '00000099-0000-7000-8000-000200060001',
    'pur_order',
    '采购订单分级审批（金额分流+财务会签）',
    1,
    '["n_countersign"]'::jsonb,
    'pur_order',
    '00000099-0000-7000-8000-000500060003',
    '采购订单 PO202612120003 审批（大额补货 61,020 元）',
    '供应商：华芯微电子科技；含税金额：61,020.00 元，触发财务+总经理并行会签',
    '{"billNo":"PO202612120003","totalAmountWithTax":61020.00}'::jsonb,
    '00000099-0000-7000-8000-000100020002',
    '李静（采购专员）',
    '00000099-0000-7000-8000-000100000002',
    1,
    '财务+总经理会签',
    'pending',
    '00000099-0000-7000-8000-000100020002'
  ),
  (
    '00000099-0000-7000-8000-000200070002',
    '00000000-0000-7000-8000-000000000099',
    '00000099-0000-7000-8000-000200060002',
    'sal_order',
    '销售订单审批（超信用/低毛利特批）',
    1,
    '["n_sal_mgr"]'::jsonb,
    'sal_order',
    '00000099-0000-7000-8000-000600050002',
    '销售订单 SO202612120002 审批（蓝海能源超信用特批）',
    '客户：蓝海能源科技；含税金额：92,500.00 元，超出信用额度 80,000.00 元',
    '{"billNo":"SO202612120002","totalAmountWithTax":92500.00,"creditExceeded":true}'::jsonb,
    '00000099-0000-7000-8000-000100020004',
    '陈晨（销售专员）',
    '00000099-0000-7000-8000-000100000003',
    0,
    '销售经理审批',
    'pending',
    '00000099-0000-7000-8000-000100020004'
  )
ON CONFLICT (id) DO NOTHING;

-- 3 条待审任务（张明、吴芳各 1 条会签任务 + 赵敏 1 条超信用销售审批任务）
INSERT INTO wf_task (id, tenant_id, instance_id, node_index, node_key, node_id, node_name, approve_mode, assignee_id, assignee_name, status, due_at)
VALUES
  ('00000099-0000-7000-8000-000200080001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000200070001', 1, 'exec_countersign', 'n_countersign', '财务+总经理会签', 'all', '00000099-0000-7000-8000-000100020001', '张明（管理员）',   'pending', '2026-12-16 18:00:00+08'),
  ('00000099-0000-7000-8000-000200080002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000200070001', 1, 'exec_countersign', 'n_countersign', '财务+总经理会签', 'all', '00000099-0000-7000-8000-000100020008', '吴芳（财务专员）', 'pending', '2026-12-16 18:00:00+08'),
  ('00000099-0000-7000-8000-000200080003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000200070002', 0, 'sal_mgr_approve',  'n_sal_mgr',     '销售经理审批',     'any', '00000099-0000-7000-8000-000100020005', '赵敏（销售经理）', 'pending', '2026-12-15 18:00:00+08')
ON CONFLICT (id) DO NOTHING;

-- 1 条抄送记录（抄送给吴芳）
INSERT INTO wf_cc (id, tenant_id, instance_id, node_id, node_name, user_id, user_name, is_read)
VALUES (
  '00000099-0000-7000-8000-000200090001',
  '00000000-0000-7000-8000-000000000099',
  '00000099-0000-7000-8000-000200070001',
  'n_cc_fin',
  '抄送财务部',
  '00000099-0000-7000-8000-000100020008',
  '吴芳（财务专员）',
  false
)
ON CONFLICT (id) DO NOTHING;

-- 审批历史记录
INSERT INTO wf_history (id, tenant_id, instance_id, node_key, node_name, action, operator_id, operator_name, comment)
VALUES
  ('00000099-0000-7000-8000-000200100001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000200070001', 'start', '发起采购订单', 'submit', '00000099-0000-7000-8000-000100020002', '李静（采购专员）', '提交大额芯片补货采购订单审批'),
  ('00000099-0000-7000-8000-000200100002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000200070002', 'start', '提交销售订单', 'submit', '00000099-0000-7000-8000-000100020004', '陈晨（销售专员）', '蓝海能源紧急增补订单，申请超信用特批')
ON CONFLICT (id) DO NOTHING;
