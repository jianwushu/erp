-- ============================================================================
-- ERP 演示租户种子数据 02：演示租户个性化流程管控与 DAG 审批流定义
-- 租户 ID: 00000000-0000-7000-8000-000000000099
-- 说明：编码规则（bill_code_rule）、业务参数（bill_param）与基础转换规则（bill_convert_rule）
--       已收口为系统预设种子（modules/bill/sql/seed.sql），并由 erp_seed_tenant_common 自动补齐；
--       本文件仅保留演示租户个性化超收容差覆盖及绑定演示角色的 9 条审批流定义。
-- ============================================================================

-- 确保租户共有预设已就绪（幂等）
SELECT erp_seed_tenant_common('00000000-0000-7000-8000-000000000099');

-- 1. 演示租户个性化转换规则覆盖（采购订单收料/入库允许 5% 超收容差，预设默认为 0%）
UPDATE bill_convert_rule
SET over_tolerance = 5,
    remark         = '允许 5% 超收容差（演示租户定制）',
    updated_at     = now()
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND rule_code IN ('pur_po_to_receive', 'pur_po_to_receipt')
  AND over_tolerance = 0
  AND deleted_at IS NULL;

-- 幂等清理演示租户历史残留的已下线配置
DELETE FROM bill_code_rule
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND bill_type IN ('mdm_item', 'mdm_supplier', 'mdm_customer', 'mdm_bom', 'pur_rfq_award');

DELETE FROM bill_convert_rule
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND rule_code NOT IN (
    'pur_req_to_po', 'pur_po_to_receive', 'pur_receive_to_receipt', 'pur_po_to_receipt'
  );

DELETE FROM bill_param
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND param_key IN ('erp.mcp.max_sensitivity', 'mfg.shortage.action');

-- 2. 9 条可视化 DAG 审批流定义（wf_definition，绑定演示租户角色，无预设运行实例）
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
    '销售订单审批（低毛利/低于底价特批）',
    'business',
    '常规订单由销售经理审批；低于毛利红线（lowMargin=true）或低于底价（belowFloorPrice=true）追加总经理特批；制单人自动跳过',
    '[
      {"key":"sal_mgr_approve","name":"销售经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true},
      {"key":"ceo_special","name":"总经理特批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交销售订单","x":80,"y":160},
        {"id":"n_sal_mgr","type":"approval","name":"销售经理审批","x":280,"y":160,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true},
        {"id":"cond_risk","type":"exclusive_gateway","name":"低毛利或低于底价?","x":480,"y":160},
        {"id":"n_ceo","type":"approval","name":"总经理特批","x":680,"y":80,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"锁库生效","x":880,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_sal_mgr","priority":1},
        {"id":"e2","from":"n_sal_mgr","to":"cond_risk","priority":1},
        {"id":"e3_margin","from":"cond_risk","to":"n_ceo","label":"低于毛利红线","priority":1,"conditions":[{"field":"lowMargin","operator":"eq","value":true}]},
        {"id":"e3_floor","from":"cond_risk","to":"n_ceo","label":"低于底价","priority":2,"conditions":[{"field":"belowFloorPrice","operator":"eq","value":true}]},
        {"id":"e4","from":"cond_risk","to":"end","label":"正常","priority":3,"isDefault":true},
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
    '00000099-0000-7000-8000-000200060011',
    '00000000-0000-7000-8000-000000000099',
    'sal_order_change',
    'sal_order_change',
    '销售订单变更审批',
    'business',
    '已审核销售订单的数量/价格/交期变更需经销售经理审批后原子生效，防止专员绕过审批改单；制单人自动跳过',
    '[
      {"key":"sal_mgr_approve","name":"销售经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交销售订单变更","x":80,"y":140},
        {"id":"n_sal_mgr","type":"approval","name":"销售经理审批","x":320,"y":140,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"变更生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_sal_mgr","priority":1},
        {"id":"e2","from":"n_sal_mgr","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060012',
    '00000000-0000-7000-8000-000000000099',
    'sal_price_list',
    'sal_price_list',
    '销售价目表审批',
    'business',
    '销售价目表与底价红线生效前由销售经理复核；制单人自动跳过',
    '[
      {"key":"sal_mgr_approve","name":"销售经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交销售价目表","x":80,"y":140},
        {"id":"n_sal_mgr","type":"approval","name":"销售经理审批","x":320,"y":140,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"价目表生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_sal_mgr","priority":1},
        {"id":"e2","from":"n_sal_mgr","to":"end","priority":1}
      ]
    }'::jsonb,
    '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
    '[]'::jsonb,
    1,
    1,
    '00000099-0000-7000-8000-000100020001'
  ),
  (
    '00000099-0000-7000-8000-000200060013',
    '00000000-0000-7000-8000-000000000099',
    'sal_price_change',
    'sal_price_change',
    '销售价目变更审批',
    'business',
    '已审核销售价目表的调价/增行/停用需经销售经理审批后生效；制单人自动跳过',
    '[
      {"key":"sal_mgr_approve","name":"销售经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true}
    ]'::jsonb,
    '{
      "nodes":[
        {"id":"start","type":"start","name":"提交销售价目变更","x":80,"y":140},
        {"id":"n_sal_mgr","type":"approval","name":"销售经理审批","x":320,"y":140,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"调价生效","x":560,"y":140}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_sal_mgr","priority":1},
        {"id":"e2","from":"n_sal_mgr","to":"end","priority":1}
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
      '00000099-0000-7000-8000-000200060010'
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
-- 8. 幂等修正：停用旧的采购询价发布审批流与未接入工作流的幽灵定义（mdm_bom / inv_count_diff）
-- ============================================================================
UPDATE wf_definition
SET status = 0,
    updated_at = now()
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND biz_type IN ('pur_rfq', 'mdm_bom', 'inv_count_diff')
  AND status = 1;

-- ============================================================================
-- 9. 幂等修正：修复存量库 sal_order 审批流死分支（creditExceeded 已移除 -> lowMargin / belowFloorPrice）
-- ============================================================================
UPDATE wf_definition d
SET name = '销售订单审批（低毛利/低于底价特批）',
    description = '常规订单由销售经理审批；低于毛利红线（lowMargin=true）或低于底价（belowFloorPrice=true）追加总经理特批；制单人自动跳过',
    graph = '{
      "nodes":[
        {"id":"start","type":"start","name":"提交销售订单","x":80,"y":160},
        {"id":"n_sal_mgr","type":"approval","name":"销售经理审批","x":280,"y":160,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true},
        {"id":"cond_risk","type":"exclusive_gateway","name":"低毛利或低于底价?","x":480,"y":160},
        {"id":"n_ceo","type":"approval","name":"总经理特批","x":680,"y":80,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
        {"id":"end","type":"end","name":"锁库生效","x":880,"y":160}
      ],
      "edges":[
        {"id":"e1","from":"start","to":"n_sal_mgr","priority":1},
        {"id":"e2","from":"n_sal_mgr","to":"cond_risk","priority":1},
        {"id":"e3_margin","from":"cond_risk","to":"n_ceo","label":"低于毛利红线","priority":1,"conditions":[{"field":"lowMargin","operator":"eq","value":true}]},
        {"id":"e3_floor","from":"cond_risk","to":"n_ceo","label":"低于底价","priority":2,"conditions":[{"field":"belowFloorPrice","operator":"eq","value":true}]},
        {"id":"e4","from":"cond_risk","to":"end","label":"正常","priority":3,"isDefault":true},
        {"id":"e5","from":"n_ceo","to":"end","priority":1}
      ]
    }'::jsonb,
    nodes = '[
      {"key":"sal_mgr_approve","name":"销售经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010005"],"dedupeInitiator":true},
      {"key":"ceo_special","name":"总经理特批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true}
    ]'::jsonb,
    updated_at = now()
WHERE d.tenant_id = '00000000-0000-7000-8000-000000000099'
  AND d.code = 'sal_order';

-- ============================================================================
-- 10. 领用申请单审批流定义（inv_requisition：仓库主管复核 + 超 5,000 总经理追加审批）
-- ============================================================================
INSERT INTO wf_definition (id, tenant_id, code, biz_type, name, category, description, nodes, graph, settings, form_schema, status, version, created_by)
VALUES (
  '00000099-0000-7000-8000-000200060015',
  '00000000-0000-7000-8000-000000000099',
  'inv_requisition',
  'inv_requisition',
  '领用申请审批（仓库复核/高额追加审批）',
  'business',
  '个人领用、部门消耗、研发试制、设备维保等非生产领用申请先由仓库主管复核；预估金额 > 5,000 追加总经理审批；制单人自动跳过',
  '[
    {"key":"wh_mgr_approve","name":"仓库主管审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010008"],"dedupeInitiator":true},
    {"key":"ceo_high_amt","name":"总经理审批","approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true}
  ]'::jsonb,
  '{
    "nodes":[
      {"id":"start","type":"start","name":"提交领用申请","x":80,"y":160},
      {"id":"n_wh_mgr","type":"approval","name":"仓库主管审批","x":280,"y":160,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010008"],"dedupeInitiator":true},
      {"id":"cond_amt","type":"exclusive_gateway","name":"预估金额 > 5000?","x":480,"y":160},
      {"id":"n_ceo","type":"approval","name":"总经理审批","x":680,"y":80,"approveMode":"any","approverType":"role","approverIds":["00000099-0000-7000-8000-000100010001"],"dedupeInitiator":true},
      {"id":"end","type":"end","name":"审批通过可发料","x":880,"y":160}
    ],
    "edges":[
      {"id":"e1","from":"start","to":"n_wh_mgr","priority":1},
      {"id":"e2","from":"n_wh_mgr","to":"cond_amt","priority":1},
      {"id":"e3_high","from":"cond_amt","to":"n_ceo","label":"> 5000","priority":1,"conditions":[{"field":"estAmount","operator":"gt","value":5000}]},
      {"id":"e4_norm","from":"cond_amt","to":"end","label":"<= 5000","priority":2,"isDefault":true},
      {"id":"e5","from":"n_ceo","to":"end","priority":1}
    ]
  }'::jsonb,
  '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
  '[]'::jsonb,
  1,
  1,
  '00000099-0000-7000-8000-000100020001'
)
ON CONFLICT (id) DO NOTHING;
