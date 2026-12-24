-- ============================================================================
-- ERP 演示租户种子数据 02：编码规则、BOTP 转换规则、业务参数、DAG 审批流定义（仅配置，不造业务实例）
-- 租户 ID: 00000000-0000-7000-8000-000000000099
-- ============================================================================

-- 1. 编码规则（与实际调用 NextCode 的单据类型及扩展规则严格一致）
INSERT INTO bill_code_rule (id, tenant_id, bill_type, name, prefix, date_fmt, seq_len, reset_policy, allow_gap, remark)
VALUES
  -- 单据中台扩展规则 (bill)
  ('00000099-0000-7000-8000-000200010044', '00000000-0000-7000-8000-000000000099', 'bill_voucher_contract', '合同编号',       'ZCW', 'yyyyMMdd', 3, 'day', true,  '演示租户编码规则'),
  -- 采购 (pur)
  ('00000099-0000-7000-8000-000200010001', '00000000-0000-7000-8000-000000000099', 'pur_requisition',  '采购申请单',     'PR',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010005', '00000000-0000-7000-8000-000000000099', 'pur_price_list',   '采购价目表',     'PPL', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010038', '00000000-0000-7000-8000-000000000099', 'pur_price_change', '采购价目变更单', 'PPC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010039', '00000000-0000-7000-8000-000000000099', 'pur_rfq',          '采购询价单',     'RFQ', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010040', '00000000-0000-7000-8000-000000000099', 'pur_quote',        '供应商报价单',   'PQ',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010006', '00000000-0000-7000-8000-000000000099', 'pur_order',        '采购订单',       'PO',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010034', '00000000-0000-7000-8000-000000000099', 'pur_order_change', '采购订单变更单', 'POC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010043', '00000000-0000-7000-8000-000000000099', 'pur_receive',      '采购收料单',     'PRV', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010007', '00000000-0000-7000-8000-000000000099', 'pur_receipt',      '采购入库单',     'GRN', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010008', '00000000-0000-7000-8000-000000000099', 'pur_return',       '采购退料单',     'PRT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010041', '00000000-0000-7000-8000-000000000099', 'pur_shipment',     '采购发运物流单', 'PSH', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  -- 销售 (sal)
  ('00000099-0000-7000-8000-000200010011', '00000000-0000-7000-8000-000000000099', 'sal_quotation',    '销售报价单',     'SQ',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010012', '00000000-0000-7000-8000-000000000099', 'sal_price_list',   '销售价目表',     'SPL', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010042', '00000000-0000-7000-8000-000000000099', 'sal_price_change', '销售价目变更单', 'SPC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010013', '00000000-0000-7000-8000-000000000099', 'sal_order',        '销售订单',       'SO',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010035', '00000000-0000-7000-8000-000000000099', 'sal_order_change', '销售订单变更单', 'SOC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010014', '00000000-0000-7000-8000-000000000099', 'sal_outbound',     '销售出库单',     'SOT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010036', '00000000-0000-7000-8000-000000000099', 'sal_shipment',     '发运物流单',     'SHP', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010015', '00000000-0000-7000-8000-000000000099', 'sal_return',       '销售退货单',     'SRT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  -- 库存 (inv)
  ('00000099-0000-7000-8000-000200010016', '00000000-0000-7000-8000-000000000099', 'inv_init',         '期初库存单',     'INI', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010017', '00000000-0000-7000-8000-000000000099', 'inv_other_in',     '其他入库单',     'OIN', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010018', '00000000-0000-7000-8000-000000000099', 'inv_other_out',    '其他出库单',     'OOT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010019', '00000000-0000-7000-8000-000000000099', 'inv_transfer',     '调拨单',         'TRF', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010020', '00000000-0000-7000-8000-000000000099', 'inv_count_plan',   '盘点方案',       'CNP', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010021', '00000000-0000-7000-8000-000000000099', 'inv_count',        '盘点单',         'CNT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010022', '00000000-0000-7000-8000-000000000099', 'inv_count_diff',   '盘盈盘亏单',     'CND', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  -- 生产 (mfg)
  ('00000099-0000-7000-8000-000200010025', '00000000-0000-7000-8000-000000000099', 'mfg_order',        '生产订单',       'MO',  'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010037', '00000000-0000-7000-8000-000000000099', 'mfg_order_change', '生产订单变更单', 'MOC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010026', '00000000-0000-7000-8000-000000000099', 'mfg_pick',         '生产领料单',     'MPK', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010027', '00000000-0000-7000-8000-000000000099', 'mfg_return',       '生产退料单',     'MRT', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则'),
  ('00000099-0000-7000-8000-000200010028', '00000000-0000-7000-8000-000000000099', 'mfg_receipt',      '生产入库单',     'MRC', 'yyyyMMdd', 4, 'day', false, '演示租户编码规则')
ON CONFLICT (id) DO NOTHING;

-- 2. 单据转换规则（BOTP，仅保留 8 条核心可配置流转，与 bill/sql/seed.sql 保持一致）
INSERT INTO bill_convert_rule (id, tenant_id, rule_code, name, src_type, tgt_type, enabled, merge_policy, split_policy, over_tolerance, require_src_approved, field_mapping, remark)
VALUES
  ('00000099-0000-7000-8000-000200020001', '00000000-0000-7000-8000-000000000099', 'pur_req_to_po',            '采购申请转采购订单', 'pur_requisition', 'pur_order',    true, 'by_partner', 'by_supplier',  0, true, '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020002', '00000000-0000-7000-8000-000000000099', 'pur_po_to_receive',        '采购订单转采购收料', 'pur_order',       'pur_receive',  true, 'by_partner', 'none',         5, true, '{}'::jsonb, '允许 5% 超收容差'),
  ('00000099-0000-7000-8000-000200020012', '00000000-0000-7000-8000-000000000099', 'pur_receive_to_receipt',   '采购收料转采购入库', 'pur_receive',     'pur_receipt',  true, 'by_partner', 'none',         0, true, '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020003', '00000000-0000-7000-8000-000000000099', 'pur_po_to_receipt',        '采购订单转采购入库', 'pur_order',       'pur_receipt',  true, 'by_partner', 'none',         5, true, '{}'::jsonb, '允许 5% 超收容差'),
  ('00000099-0000-7000-8000-000200020005', '00000000-0000-7000-8000-000000000099', 'sal_quote_to_order',       '销售报价转销售订单', 'sal_quotation',   'sal_order',    true, 'none',       'none',         0, true, '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020006', '00000000-0000-7000-8000-000000000099', 'sal_order_to_outbound',    '销售订单转销售出库', 'sal_order',       'sal_outbound', true, 'by_partner', 'by_warehouse', 0, true, '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020016', '00000000-0000-7000-8000-000000000099', 'sal_outbound_to_shipment', '销售出库转销售发运', 'sal_outbound',    'sal_shipment', true, 'by_partner', 'none',         0, true, '{}'::jsonb, '演示租户 BOTP'),
  ('00000099-0000-7000-8000-000200020010', '00000000-0000-7000-8000-000000000099', 'mfg_order_to_pick',        '生产订单转生产领料', 'mfg_order',       'mfg_pick',     true, 'none',       'by_warehouse', 0, true, '{}'::jsonb, '演示租户 BOTP')
ON CONFLICT (id) DO NOTHING;

-- 3. 业务参数（租户级，与 bill/internal/service/param.go 内置参数严格一致）
INSERT INTO bill_param (id, tenant_id, param_key, module, name, value_type, param_value, options, remark)
VALUES
  ('00000099-0000-7000-8000-000200030001', '00000000-0000-7000-8000-000000000099', 'bill.price.tax_included',          'bill', '默认按含税单价录入',         'bool',    'true',    '[]'::jsonb, '单据行默认以含税单价录入并反推未税单价'),
  ('00000099-0000-7000-8000-000200030002', '00000000-0000-7000-8000-000000000099', 'bill.push.over_tolerance',         'bill', '下推超额容差(%)',            'decimal', '0',       '[]'::jsonb, '全局默认 0%，允许超收由具体转换规则覆盖'),
  ('00000099-0000-7000-8000-000200030011', '00000000-0000-7000-8000-000000000099', 'bill.voucher.post_done_grace_days','bill', '完结单据补传凭证宽限天数',   'int',     '0',       '[]'::jsonb, '单据完结后允许普通用户一次性补传待归档文件的天数，0 表示完结即锁定'),
  ('00000099-0000-7000-8000-000200030003', '00000000-0000-7000-8000-000000000099', 'inv.cost.scope',                   'inv',  '库存成本核算范围',           'enum',    'tenant',  '["tenant","warehouse"]'::jsonb, '全租户统一移动加权成本'),
  ('00000099-0000-7000-8000-000200030004', '00000000-0000-7000-8000-000000000099', 'inv.allow_negative',               'inv',  '允许负库存出库',             'bool',    'false',   '[]'::jsonb, '严禁负库存'),
  ('00000099-0000-7000-8000-000200030005', '00000000-0000-7000-8000-000000000099', 'pur.tax.deductible',               'pur',  '采购进项税可抵扣',           'bool',    'true',    '[]'::jsonb, 'true 时入库成本取未税金额'),
  ('00000099-0000-7000-8000-000200030012', '00000000-0000-7000-8000-000000000099', 'pur.compare.weight_price',         'pur',  '采购比价价格权重',           'decimal', '60',      '[]'::jsonb, '候选供应商比价综合评分的价格权重'),
  ('00000099-0000-7000-8000-000200030013', '00000000-0000-7000-8000-000000000099', 'pur.compare.weight_lead',          'pur',  '采购比价交期权重',           'decimal', '20',      '[]'::jsonb, '候选供应商比价综合评分的交期权重'),
  ('00000099-0000-7000-8000-000200030014', '00000000-0000-7000-8000-000000000099', 'pur.compare.weight_credit',        'pur',  '采购比价信誉权重',           'decimal', '20',      '[]'::jsonb, '候选供应商比价综合评分的供应商信誉权重'),
  ('00000099-0000-7000-8000-000200030015', '00000000-0000-7000-8000-000000000099', 'sal.margin.min_rate',              'sal',  '销售最低毛利率红线(%)',      'decimal', '10',      '[]'::jsonb, '低于该毛利率时销售订单标记为低毛利（lowMargin）'),
  ('00000099-0000-7000-8000-000200030016', '00000000-0000-7000-8000-000000000099', 'sal.order.reserve_on_approve',     'sal',  '销售订单审核后自动锁库',     'bool',    'true',    '[]'::jsonb, 'true 时销售订单审核通过后自动执行库存硬预留'),
  ('00000099-0000-7000-8000-000200030017', '00000000-0000-7000-8000-000000000099', 'sal.order.reserve_partial',        'sal',  '销售锁库允许部分预留',       'bool',    'true',    '[]'::jsonb, '现货不足时是否允许按可用量部分锁库'),
  ('00000099-0000-7000-8000-000200030006', '00000000-0000-7000-8000-000000000099', 'mfg.order.auto_release_on_approve','mfg',  '生产订单审核后自动下达预扣', 'bool',    'true',    '[]'::jsonb, '审核通过即刻下达并预扣库存'),
  ('00000099-0000-7000-8000-000200030007', '00000000-0000-7000-8000-000000000099', 'mfg.reserve.mode',                 'mfg',  '生产预扣模式',               'enum',    'partial', '["partial","strict"]'::jsonb, 'partial 有多少扣多少 / strict 严格预扣，缺料禁止下达'),
  ('00000099-0000-7000-8000-000200030008', '00000000-0000-7000-8000-000000000099', 'mfg.shortage.buffer_days',         'mfg',  '缺料采购提前缓冲天数',       'int',     '2',       '[]'::jsonb, '人工触发缺料补采时，采购申请需求日期 = 工单开工日 - 缓冲天数'),
  ('00000099-0000-7000-8000-000200030009', '00000000-0000-7000-8000-000000000099', 'mfg.pick.allow_over',              'mfg',  '允许生产超领',               'bool',    'true',    '[]'::jsonb, '允许超过工单BOM应领数量领料')
ON CONFLICT (id) DO NOTHING;

-- 幂等清理已下线/未使用的编码规则、转换规则与业务参数
DELETE FROM bill_code_rule
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND bill_type IN ('mdm_item', 'mdm_supplier', 'mdm_customer', 'mdm_bom', 'pur_rfq_award');

DELETE FROM bill_convert_rule
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND rule_code NOT IN (
    'pur_req_to_po', 'pur_po_to_receive', 'pur_receive_to_receipt', 'pur_po_to_receipt',
    'sal_quote_to_order', 'sal_order_to_outbound', 'sal_outbound_to_shipment', 'mfg_order_to_pick'
  );

DELETE FROM bill_param
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND param_key IN ('erp.mcp.max_sensitivity', 'mfg.shortage.action');

-- 4. 9 条可视化 DAG 审批流定义（wf_definition，无预设运行实例）
--    审批节点统一开启 dedupeInitiator：审批人与制单人相同时自动跳过，杜绝自审自批。
INSERT INTO wf_definition (id, tenant_id, code, biz_type, name, category, description, nodes, graph, settings, form_schema, status, version, created_by)
VALUES
  (
    '00000099-0000-7000-8000-000200060001',
    '00000000-0000-7000-8000-000000000099',
    'pur_order',
    'pur_order',
    '采购订单分级审批（已批申请未超预算简化/金额分流）',
    'business',
    '来自已审核采购申请且金额未超剩余预算（fromApprovedPr=true 且 prAmountExceedPct<=0）由采购经理单签复核；其余订单（手工单、手工询价单、超申请预算单）含税金额 <= 50,000 由采购经理审批，> 50,000 由采购经理与总经理并行会签',
    '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]},
      {"key":"exec_countersign","name":"采购经理与总经理会签","approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"发起采购订单","x":60,"y":180},
        {"id":"cond_src","type":"exclusive_gateway","name":"已批申请且未超预算?","x":220,"y":180},
        {"id":"n_pr_mgr","type":"approval","name":"采购经理单签复核(已批申请)","x":440,"y":60,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"cond_amt","type":"exclusive_gateway","name":"金额分流(>5万)","x":420,"y":300},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":640,"y":220,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"n_countersign","type":"approval","name":"采购经理+总经理会签","x":640,"y":380,"approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"审批完成","x":900,"y":180}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_src","priority":1},
        {"id":"e_pr","from":"cond_src","to":"n_pr_mgr","label":"已批申请未超预算","priority":1,"conditions":[{"field":"fromApprovedPr","operator":"eq","value":true},{"field":"prAmountExceedPct","operator":"lte","value":0}]},
        {"id":"e_norm","from":"cond_src","to":"cond_amt","label":"无申请或超预算","priority":2,"isDefault":true},
        {"id":"e_low","from":"cond_amt","to":"n_pur_mgr","label":"<= 50000","priority":1,"conditions":[{"field":"totalAmountWithTax","operator":"lte","value":50000}]},
        {"id":"e_high","from":"cond_amt","to":"n_countersign","label":"> 50000","priority":2,"conditions":[{"field":"totalAmountWithTax","operator":"gt","value":50000}]},
        {"id":"e_pr_end","from":"n_pr_mgr","to":"end","priority":1},
        {"id":"e_low_end","from":"n_pur_mgr","to":"end","priority":1},
        {"id":"e_high_end","from":"n_countersign","to":"end","priority":1}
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
    'sal_order',
    '销售订单审批（超信用/低毛利特批）',
    'business',
    '常规订单由销售经理审批；超信用或低毛利订单追加总经理特批',
    '[
      {"key":"sal_mgr_approve","name":"销售经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"]},
      {"key":"ceo_special","name":"总经理特批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交销售订单","x":80,"y":160},
        {"id":"n_sal_mgr","type":"approval","name":"销售经理审批","x":280,"y":160,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"]},
        {"id":"cond_risk","type":"exclusive_gateway","name":"超信用或低毛利?","x":480,"y":160},
        {"id":"n_ceo","type":"approval","name":"总经理特批","x":680,"y":80,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"]},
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
    'inv_count_diff',
    '盘盈盘亏调账审批',
    'business',
    '盘点差异单经租户管理员复核后过账生效',
    '[
      {"key":"admin_check","name":"管理员复核","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交盘盈亏单","x":80,"y":140},
        {"id":"n_admin","type":"approval","name":"管理员复核","x":320,"y":140,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"]},
        {"id":"end","type":"end","name":"过账生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_admin","priority":1},
        {"id":"e2","from":"n_admin","to":"end","priority":1}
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
    'mdm_bom',
    'BOM 版本发布与变更审批',
    'business',
    'BOM 变更经生产主管审核后正式启用',
    '[
      {"key":"mfg_lead_approve","name":"生产主管审核","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010007"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交 BOM 变更","x":80,"y":140},
        {"id":"n_mfg","type":"approval","name":"生产主管审核","x":320,"y":140,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010007"]},
        {"id":"end","type":"end","name":"BOM 生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_mfg","priority":1},
        {"id":"e2","from":"n_mfg","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060005',
    '00000000-0000-7000-8000-000000000099',
    'pur_requisition',
    'pur_requisition',
    '采购申请分级审批（金额分流）',
    'business',
    '预估含税金额 <= 50,000 由采购经理审批；> 50,000 由采购经理与总经理会签；制单人自动跳过',
    '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]},
      {"key":"req_countersign","name":"采购经理与总经理会签","approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"发起采购申请","x":80,"y":160},
        {"id":"cond_amt","type":"exclusive_gateway","name":"金额分流(>5万)","x":260,"y":160},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":480,"y":80,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"n_countersign","type":"approval","name":"采购经理+总经理会签","x":480,"y":240,"approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"审批完成","x":740,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_amt","priority":1},
        {"id":"e2","from":"cond_amt","to":"n_pur_mgr","label":"<= 50000","priority":1,"conditions":[{"field":"totalAmountWithTax","operator":"lte","value":50000}]},
        {"id":"e3","from":"cond_amt","to":"n_countersign","label":"> 50000","priority":2,"conditions":[{"field":"totalAmountWithTax","operator":"gt","value":50000}]},
        {"id":"e4","from":"n_pur_mgr","to":"end","priority":1},
        {"id":"e5","from":"n_countersign","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060006',
    '00000000-0000-7000-8000-000000000099',
    'pur_price_list',
    'pur_price_list',
    '采购价目表审批',
    'business',
    '供应商协议价生效前由采购经理复核，防止越权定价',
    '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交价目表","x":80,"y":140},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":320,"y":140,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"价目表生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_pur_mgr","priority":1},
        {"id":"e2","from":"n_pur_mgr","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060007',
    '00000000-0000-7000-8000-000000000099',
    'pur_order_change',
    'pur_order_change',
    '采购订单变更分级审批（增额超阈值会签）',
    'business',
    '已审核采购订单的数量/价格/交期变更：变更后含税金额 > 50,000 且金额增加（amountDiff > 0）由采购经理与总经理会签，其余由采购经理单签审批后原子生效',
    '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]},
      {"key":"chg_countersign","name":"采购经理与总经理会签","approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交订单变更","x":80,"y":160},
        {"id":"cond_amt","type":"exclusive_gateway","name":"增额且>5万?","x":260,"y":160},
        {"id":"n_countersign","type":"approval","name":"采购经理+总经理会签","x":480,"y":80,"approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":480,"y":240,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"变更生效","x":740,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_amt","priority":1},
        {"id":"e2","from":"cond_amt","to":"n_countersign","label":"增额且>50000","priority":1,"conditions":[{"field":"totalAmountWithTax","operator":"gt","value":50000},{"field":"amountDiff","operator":"gt","value":0}]},
        {"id":"e3","from":"cond_amt","to":"n_pur_mgr","label":"其余变更","priority":2,"isDefault":true},
        {"id":"e4","from":"n_countersign","to":"end","priority":1},
        {"id":"e5","from":"n_pur_mgr","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060008',
    '00000000-0000-7000-8000-000000000099',
    'pur_price_change',
    'pur_price_change',
    '采购价目变更审批',
    'business',
    '已审核价目表的调价/增行/停用需经采购经理审批后生效',
    '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交价目变更","x":80,"y":140},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":320,"y":140,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"调价生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_pur_mgr","priority":1},
        {"id":"e2","from":"n_pur_mgr","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060010',
    '00000000-0000-7000-8000-000000000099',
    'pur_rfq_award',
    'pur_rfq_award',
    '采购询价定标审批（非最低价/超阈值会签）',
    'business',
    '询价单草稿发布无需审批；比价定标后发布生效前走审批：含非最低价中标（hasNonLowest=true）或中标含税总额 > 50,000 由采购经理与总经理会签，其余由采购经理单签审批；制单人自动跳过',
    '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]},
      {"key":"award_countersign","name":"采购经理与总经理会签","approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交比价定标","x":80,"y":160},
        {"id":"cond_award","type":"exclusive_gateway","name":"非最低价或>5万?","x":260,"y":160},
        {"id":"n_countersign","type":"approval","name":"采购经理+总经理会签","x":480,"y":80,"approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":480,"y":240,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"定标生效","x":740,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_award","priority":1},
        {"id":"e2","from":"cond_award","to":"n_countersign","label":"非最低价中标","priority":1,"conditions":[{"field":"hasNonLowest","operator":"eq","value":true}]},
        {"id":"e3","from":"cond_award","to":"n_countersign","label":"中标额>50000","priority":2,"conditions":[{"field":"awardedAmountWithTax","operator":"gt","value":50000}]},
        {"id":"e4","from":"cond_award","to":"n_pur_mgr","label":"最低价且<=50000","priority":3,"isDefault":true},
        {"id":"e5","from":"n_countersign","to":"end","priority":1},
        {"id":"e6","from":"n_pur_mgr","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  )
ON CONFLICT (id) DO UPDATE
SET biz_type = EXCLUDED.biz_type
WHERE wf_definition.biz_type = '';

-- 5. 幂等修正：为既有流程定义的审批节点补 dedupeInitiator（审批人与制单人相同时自动跳过，杜绝自审自批）
--    因第 4 步使用 ON CONFLICT DO NOTHING，历史库中已存在的定义不会随 INSERT 更新，故此处单独兜底。
UPDATE wf_definition d
SET graph = jsonb_set(
      d.graph,
      '{nodes}',
      (
        SELECT jsonb_agg(
                 CASE WHEN n->>'type' = 'approval'
                      THEN n || '{"dedupeInitiator": true}'::jsonb
                      ELSE n END
               )
        FROM jsonb_array_elements(d.graph->'nodes') AS n
      )
    ),
    nodes = CASE
      WHEN jsonb_typeof(d.nodes) = 'array' AND jsonb_array_length(d.nodes) > 0 THEN (
        SELECT jsonb_agg(
                 CASE WHEN n->>'type' = 'approval'
                      THEN n || '{"dedupeInitiator": true}'::jsonb
                      ELSE n END
               )
        FROM jsonb_array_elements(d.nodes) AS n
      )
      ELSE d.nodes
    END,
    updated_at = now()
WHERE d.code IN ('pur_order', 'pur_requisition', 'pur_rfq_award', 'pur_price_list', 'pur_price_change', 'pur_order_change')
  AND jsonb_typeof(d.graph->'nodes') = 'array'
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements(d.graph->'nodes') AS n
    WHERE n->>'type' = 'approval' AND n->'dedupeInitiator' IS NULL
  );

-- ============================================================================
-- 6. 幂等修正：审批节点由「指定用户」改为「按角色」（approverType = 'role'，approverIds 存 sys_role.id）
--    目的：人员变动/换岗只需调整用户角色，无需修改流程定义。
--    第 4 步新库已直接写入角色；因 ON CONFLICT DO NOTHING 不更新历史库，
--    本步将历史库中仍为 approverType='user' 的审批节点一次性替换为对应角色，执行后条件不再命中，可重复执行。
--    角色口径：采购经理=000100010003、租户管理员(兼总经理)=000100010001、销售经理=000100010005、生产主管=000100010007。
-- ============================================================================
WITH role_map(kind, node_key, role_ids) AS (
  VALUES
    -- graph.nodes 以 id 标识节点
    ('g', 'n_pur_mgr',     '["00000099-0000-7000-8000-000100010003"]'::jsonb),
    ('g', 'n_countersign', '["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]'::jsonb),
    ('g', 'n_sal_mgr',     '["00000099-0000-7000-8000-000100010005"]'::jsonb),
    ('g', 'n_ceo',         '["00000099-0000-7000-8000-000100010001"]'::jsonb),
    ('g', 'n_admin',       '["00000099-0000-7000-8000-000100010001"]'::jsonb),
    ('g', 'n_mfg',         '["00000099-0000-7000-8000-000100010007"]'::jsonb),
    -- nodes 数组以 key 标识节点
    ('n', 'pur_mgr_approve',  '["00000099-0000-7000-8000-000100010003"]'::jsonb),
    ('n', 'exec_countersign', '["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]'::jsonb),
    ('n', 'req_countersign',  '["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]'::jsonb),
    ('n', 'sal_mgr_approve',  '["00000099-0000-7000-8000-000100010005"]'::jsonb),
    ('n', 'ceo_special',      '["00000099-0000-7000-8000-000100010001"]'::jsonb),
    ('n', 'admin_check',      '["00000099-0000-7000-8000-000100010001"]'::jsonb),
    ('n', 'mfg_lead_approve', '["00000099-0000-7000-8000-000100010007"]'::jsonb)
),
target AS (
  SELECT d.id
  FROM wf_definition d
  WHERE d.tenant_id = '00000000-0000-7000-8000-000000000099'
    AND d.id IN (
      '00000099-0000-7000-8000-000200060001', '00000099-0000-7000-8000-000200060002',
      '00000099-0000-7000-8000-000200060003', '00000099-0000-7000-8000-000200060004',
      '00000099-0000-7000-8000-000200060005', '00000099-0000-7000-8000-000200060006',
      '00000099-0000-7000-8000-000200060007', '00000099-0000-7000-8000-000200060008',
      '00000099-0000-7000-8000-000200060009'
    )
    AND (
      d.graph @> '{"nodes":[{"approverType":"user"}]}'::jsonb
      OR (jsonb_typeof(d.nodes) = 'array' AND d.nodes @> '[{"approverType":"user"}]'::jsonb)
    )
)
UPDATE wf_definition d
SET graph = jsonb_set(d.graph, '{nodes}', (
      SELECT jsonb_agg(
               CASE WHEN mg.node_key IS NOT NULL
                    THEN n || jsonb_build_object('approverType', 'role', 'approverIds', mg.role_ids)
                    ELSE n END ORDER BY e.ord)
      FROM jsonb_array_elements(d.graph->'nodes') WITH ORDINALITY AS e(n, ord)
      LEFT JOIN role_map mg ON mg.kind = 'g' AND mg.node_key = n->>'id'
    )),
    nodes = CASE WHEN jsonb_typeof(d.nodes) = 'array' AND jsonb_array_length(d.nodes) > 0 THEN (
      SELECT jsonb_agg(
               CASE WHEN mn.node_key IS NOT NULL
                    THEN n || jsonb_build_object('approverType', 'role', 'approverIds', mn.role_ids)
                    ELSE n END ORDER BY e.ord)
      FROM jsonb_array_elements(d.nodes) WITH ORDINALITY AS e(n, ord)
      LEFT JOIN role_map mn ON mn.kind = 'n' AND mn.node_key = n->>'key'
    ) ELSE d.nodes END,
    updated_at = now()
WHERE d.id IN (SELECT id FROM target);

-- ============================================================================
-- 7. 幂等修正：统一采购申请、采购订单与采购订单变更单的审批阈值（50,000）及简化条件
--    - pur_requisition：<= 50,000 采购经理单签，> 50,000 采购经理 + 总经理会签；
--    - pur_order：来自已批采购申请且未超剩余预算（fromApprovedPr=true 且 prAmountExceedPct<=0）走采购经理单签复核，
--                 其余订单（手工单/手工询价单/超预算单）按 50,000 分流；
--    - pur_order_change：增额且变更后含税金额 > 50,000 走会签，其余走采购经理单签。
--    第 4 步为 ON CONFLICT DO NOTHING，历史库不会自动更新，故此处覆盖 graph/nodes。
-- ============================================================================
UPDATE wf_definition d
SET name = '采购申请分级审批（金额分流）',
    description = '预估含税金额 <= 50,000 由采购经理审批；> 50,000 由采购经理与总经理会签；制单人自动跳过',
    graph = '{
      "nodes":[
        {"id":"start","type":"start","name":"发起采购申请","x":80,"y":160},
        {"id":"cond_amt","type":"exclusive_gateway","name":"金额分流(>5万)","x":260,"y":160},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":480,"y":80,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"n_countersign","type":"approval","name":"采购经理+总经理会签","x":480,"y":240,"approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"审批完成","x":740,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_amt","priority":1},
        {"id":"e2","from":"cond_amt","to":"n_pur_mgr","label":"<= 50000","priority":1,"conditions":[{"field":"totalAmountWithTax","operator":"lte","value":50000}]},
        {"id":"e3","from":"cond_amt","to":"n_countersign","label":"> 50000","priority":2,"conditions":[{"field":"totalAmountWithTax","operator":"gt","value":50000}]},
        {"id":"e4","from":"n_pur_mgr","to":"end","priority":1},
        {"id":"e5","from":"n_countersign","to":"end","priority":1}
      ]
    }'::jsonb,
    nodes = '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]},
      {"key":"req_countersign","name":"采购经理与总经理会签","approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    updated_at = now()
WHERE d.tenant_id = '00000000-0000-7000-8000-000000000099'
  AND d.code = 'pur_requisition';

UPDATE wf_definition d
SET name = '采购订单分级审批（已批申请未超预算简化/金额分流）',
    description = '来自已审核采购申请且金额未超剩余预算（fromApprovedPr=true 且 prAmountExceedPct<=0）由采购经理单签复核；其余订单（手工单、手工询价单、超申请预算单）含税金额 <= 50,000 由采购经理审批，> 50,000 由采购经理与总经理并行会签',
    graph = '{
      "nodes":[
        {"id":"start","type":"start","name":"发起采购订单","x":60,"y":180},
        {"id":"cond_src","type":"exclusive_gateway","name":"已批申请且未超预算?","x":220,"y":180},
        {"id":"n_pr_mgr","type":"approval","name":"采购经理单签复核(已批申请)","x":440,"y":60,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"cond_amt","type":"exclusive_gateway","name":"金额分流(>5万)","x":420,"y":300},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":640,"y":220,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"n_countersign","type":"approval","name":"采购经理+总经理会签","x":640,"y":380,"approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"审批完成","x":900,"y":180}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_src","priority":1},
        {"id":"e_pr","from":"cond_src","to":"n_pr_mgr","label":"已批申请未超预算","priority":1,"conditions":[{"field":"fromApprovedPr","operator":"eq","value":true},{"field":"prAmountExceedPct","operator":"lte","value":0}]},
        {"id":"e_norm","from":"cond_src","to":"cond_amt","label":"无申请或超预算","priority":2,"isDefault":true},
        {"id":"e_low","from":"cond_amt","to":"n_pur_mgr","label":"<= 50000","priority":1,"conditions":[{"field":"totalAmountWithTax","operator":"lte","value":50000}]},
        {"id":"e_high","from":"cond_amt","to":"n_countersign","label":"> 50000","priority":2,"conditions":[{"field":"totalAmountWithTax","operator":"gt","value":50000}]},
        {"id":"e_pr_end","from":"n_pr_mgr","to":"end","priority":1},
        {"id":"e_low_end","from":"n_pur_mgr","to":"end","priority":1},
        {"id":"e_high_end","from":"n_countersign","to":"end","priority":1}
      ]
    }'::jsonb,
    nodes = '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]},
      {"key":"exec_countersign","name":"采购经理与总经理会签","approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    updated_at = now()
WHERE d.tenant_id = '00000000-0000-7000-8000-000000000099'
  AND d.code = 'pur_order';

UPDATE wf_definition d
SET name = '采购订单变更分级审批（增额超阈值会签）',
    description = '已审核采购订单的数量/价格/交期变更：变更后含税金额 > 50,000 且金额增加（amountDiff > 0）由采购经理与总经理会签，其余由采购经理单签审批后原子生效',
    graph = '{
      "nodes":[
        {"id":"start","type":"start","name":"提交订单变更","x":80,"y":160},
        {"id":"cond_amt","type":"exclusive_gateway","name":"增额且>5万?","x":260,"y":160},
        {"id":"n_countersign","type":"approval","name":"采购经理+总经理会签","x":480,"y":80,"approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"n_pur_mgr","type":"approval","name":"采购经理审批","x":480,"y":240,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"变更生效","x":740,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"cond_amt","priority":1},
        {"id":"e2","from":"cond_amt","to":"n_countersign","label":"增额且>50000","priority":1,"conditions":[{"field":"totalAmountWithTax","operator":"gt","value":50000},{"field":"amountDiff","operator":"gt","value":0}]},
        {"id":"e3","from":"cond_amt","to":"n_pur_mgr","label":"其余变更","priority":2,"isDefault":true},
        {"id":"e4","from":"n_countersign","to":"end","priority":1},
        {"id":"e5","from":"n_pur_mgr","to":"end","priority":1}
      ]
    }'::jsonb,
    nodes = '[
      {"key":"pur_mgr_approve","name":"采购经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003"]},
      {"key":"chg_countersign","name":"采购经理与总经理会签","approveMode":"all","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
    ]'::jsonb,
    updated_at = now()
WHERE d.tenant_id = '00000000-0000-7000-8000-000000000099'
  AND d.code = 'pur_order_change';

-- ============================================================================
-- 8. 幂等清理：移除 6 类走审批流采购单据的废弃直审按钮权限（保留 pur_receipt/pur_return 审核过账）
-- ============================================================================
DELETE FROM sys_role_menu
WHERE menu_id IN (
  SELECT id FROM sys_menu
  WHERE perms IN (
    'pur:price_list:audit',
    'pur:price_change:audit',
    'pur:requisition:audit',
    'pur:rfq:audit',
    'pur:order:audit',
    'pur:order_change:audit'
  )
);

DELETE FROM sys_menu
WHERE perms IN (
  'pur:price_list:audit',
  'pur:price_change:audit',
  'pur:requisition:audit',
  'pur:rfq:audit',
  'pur:order:audit',
  'pur:order_change:audit'
);

-- ============================================================================
-- 9. 幂等修正：停用旧的采购询价发布审批流（pur_rfq 发布已改为直通，改为对定标 pur_rfq_award 审批）
-- ============================================================================
UPDATE wf_definition
SET status = 0,
    updated_at = now()
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND biz_type = 'pur_rfq'
  AND status = 1;
