-- ============================================================================
-- ERP 演示租户种子数据 02：演示租户个性化流程管控与 V3 结构化审批流定义
-- 租户 ID: 00000000-0000-7000-8000-000000000099
-- 说明：编码规则（bill_code_rule）、业务参数（bill_param）与基础转换规则（bill_convert_rule）
--       已收口为系统预设种子（modules/erp/bill/sql/seed.sql），并由 erp_seed_tenant_common 自动补齐；
--       本文件仅保留演示租户个性化超收容差覆盖及绑定演示角色的 11 条 V3 树形审批流定义。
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

-- 2. 11 条 V3 飞书式结构化审批流定义（wf_definition，绑定演示租户角色，直接发布生效）
--    角色口径：总经理/租户管理员=000100010001、采购经理=000100010003、销售经理=000100010005、仓库主管=000100010008。
--    审批节点统一开启 dedupeInitiator：审批人与制单人相同时自动跳过，杜绝自审自批。
WITH wf_rows(id, code, biz_type, name, category, description, flow_tree) AS (
  VALUES
    (
      '00000099-0000-7000-8000-000200060001'::uuid,
      'pur_order',
      'pur_order',
      '采购订单分级审批（已批申请未超预算简化/金额分流）',
      'purchase',
      '来自已审核采购申请且金额未超剩余预算（fromApprovedPr=true 且 prAmountExceedPct<=0）由采购经理单签复核；其余订单（手工单、手工询价单、超申请预算单）含税金额 <= 50,000 由采购经理审批，> 50,000 由采购经理与总经理会签',
      '{
        "id":"start","type":"start","name":"发起采购订单",
        "next":{
          "id":"cond_src","type":"condition","name":"已批申请且未超预算?",
          "branches":[
            {
              "id":"b_pr","name":"已批申请未超预算","priority":1,
              "condition":{"logic":"and","rules":[
                {"field":"fromApprovedPr","operator":"eq","value":true},
                {"field":"prAmountExceedPct","operator":"lte","value":0}
              ]},
              "next":{
                "id":"n_pr_mgr","type":"approve","name":"采购经理单签复核(已批申请)",
                "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
                "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003"]}
              }
            },
            {
              "id":"b_norm","name":"无申请或超预算","priority":2,"isDefault":true,
              "next":{
                "id":"cond_amt","type":"condition","name":"金额分流(>5万)",
                "branches":[
                  {
                    "id":"b_high","name":"> 50000","priority":1,
                    "condition":{"logic":"and","rules":[
                      {"field":"totalAmountWithTax","operator":"gt","value":50000}
                    ]},
                    "next":{
                      "id":"n_countersign","type":"approve","name":"采购经理+总经理会签",
                      "multiMode":"all","emptyAction":"auto_pass","dedupeInitiator":true,
                      "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
                    }
                  },
                  {
                    "id":"b_low","name":"<= 50000","priority":2,"isDefault":true,
                    "next":{
                      "id":"n_pur_mgr","type":"approve","name":"采购经理审批",
                      "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
                      "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003"]}
                    }
                  }
                ]
              }
            }
          ]
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060002'::uuid,
      'sal_order',
      'sal_order',
      '销售订单审批（低毛利/低于底价特批）',
      'general',
      '常规订单由销售经理审批；低于毛利红线（lowMargin=true）或低于底价（belowFloorPrice=true）追加总经理特批；制单人自动跳过',
      '{
        "id":"start","type":"start","name":"提交销售订单",
        "next":{
          "id":"n_sal_mgr","type":"approve","name":"销售经理审批",
          "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
          "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010005"]},
          "next":{
            "id":"cond_risk","type":"condition","name":"低毛利或低于底价?",
            "branches":[
              {
                "id":"b_risk","name":"低于毛利红线或底价","priority":1,
                "condition":{"logic":"or","rules":[
                  {"field":"lowMargin","operator":"eq","value":true},
                  {"field":"belowFloorPrice","operator":"eq","value":true}
                ]},
                "next":{
                  "id":"n_ceo","type":"approve","name":"总经理特批",
                  "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
                  "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010001"]}
                }
              },
              {
                "id":"b_normal","name":"正常","priority":2,"isDefault":true
              }
            ]
          }
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060011'::uuid,
      'sal_order_change',
      'sal_order_change',
      '销售订单变更审批',
      'general',
      '已审核销售订单的数量/价格/交期变更需经销售经理审批后原子生效，防止专员绕过审批改单；制单人自动跳过',
      '{
        "id":"start","type":"start","name":"提交销售订单变更",
        "next":{
          "id":"n_sal_mgr","type":"approve","name":"销售经理审批",
          "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
          "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010005"]}
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060012'::uuid,
      'sal_price_list',
      'sal_price_list',
      '销售价目表审批',
      'general',
      '销售价目表与底价红线生效前由销售经理复核；制单人自动跳过',
      '{
        "id":"start","type":"start","name":"提交销售价目表",
        "next":{
          "id":"n_sal_mgr","type":"approve","name":"销售经理审批",
          "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
          "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010005"]}
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060013'::uuid,
      'sal_price_change',
      'sal_price_change',
      '销售价目变更审批',
      'general',
      '已审核销售价目表的调价/增行/停用需经销售经理审批后生效；制单人自动跳过',
      '{
        "id":"start","type":"start","name":"提交销售价目变更",
        "next":{
          "id":"n_sal_mgr","type":"approve","name":"销售经理审批",
          "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
          "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010005"]}
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060005'::uuid,
      'pur_requisition',
      'pur_requisition',
      '采购申请分级审批（金额分流）',
      'purchase',
      '预估含税金额 <= 50,000 由采购经理审批；> 50,000 由采购经理与总经理会签；制单人自动跳过',
      '{
        "id":"start","type":"start","name":"发起采购申请",
        "next":{
          "id":"cond_amt","type":"condition","name":"金额分流(>5万)",
          "branches":[
            {
              "id":"b_high","name":"> 50000","priority":1,
              "condition":{"logic":"and","rules":[
                {"field":"totalAmountWithTax","operator":"gt","value":50000}
              ]},
              "next":{
                "id":"n_countersign","type":"approve","name":"采购经理+总经理会签",
                "multiMode":"all","emptyAction":"auto_pass","dedupeInitiator":true,
                "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
              }
            },
            {
              "id":"b_low","name":"<= 50000","priority":2,"isDefault":true,
              "next":{
                "id":"n_pur_mgr","type":"approve","name":"采购经理审批",
                "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
                "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003"]}
              }
            }
          ]
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060006'::uuid,
      'pur_price_list',
      'pur_price_list',
      '采购价目表审批',
      'purchase',
      '供应商协议价生效前由采购经理复核，防止越权定价',
      '{
        "id":"start","type":"start","name":"提交价目表",
        "next":{
          "id":"n_pur_mgr","type":"approve","name":"采购经理审批",
          "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
          "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003"]}
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060007'::uuid,
      'pur_order_change',
      'pur_order_change',
      '采购订单变更分级审批（增额超阈值会签）',
      'purchase',
      '已审核采购订单的数量/价格/交期变更：变更后含税金额 > 50,000 且金额增加（amountDiff > 0）由采购经理与总经理会签，其余由采购经理单签审批后原子生效',
      '{
        "id":"start","type":"start","name":"提交订单变更",
        "next":{
          "id":"cond_amt","type":"condition","name":"增额且>5万?",
          "branches":[
            {
              "id":"b_high","name":"增额且>50000","priority":1,
              "condition":{"logic":"and","rules":[
                {"field":"totalAmountWithTax","operator":"gt","value":50000},
                {"field":"amountDiff","operator":"gt","value":0}
              ]},
              "next":{
                "id":"n_countersign","type":"approve","name":"采购经理+总经理会签",
                "multiMode":"all","emptyAction":"auto_pass","dedupeInitiator":true,
                "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
              }
            },
            {
              "id":"b_norm","name":"其余变更","priority":2,"isDefault":true,
              "next":{
                "id":"n_pur_mgr","type":"approve","name":"采购经理审批",
                "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
                "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003"]}
              }
            }
          ]
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060008'::uuid,
      'pur_price_change',
      'pur_price_change',
      '采购价目变更审批',
      'purchase',
      '已审核价目表的调价/增行/停用需经采购经理审批后生效',
      '{
        "id":"start","type":"start","name":"提交价目变更",
        "next":{
          "id":"n_pur_mgr","type":"approve","name":"采购经理审批",
          "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
          "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003"]}
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060010'::uuid,
      'pur_rfq_award',
      'pur_rfq_award',
      '采购询价定标审批（非最低价/超阈值会签）',
      'purchase',
      '询价单草稿发布无需审批；比价定标后发布生效前走审批：含非最低价中标（hasNonLowest=true）或中标含税总额 > 50,000 由采购经理与总经理会签，其余由采购经理单签审批；制单人自动跳过',
      '{
        "id":"start","type":"start","name":"提交比价定标",
        "next":{
          "id":"cond_award","type":"condition","name":"非最低价或>5万?",
          "branches":[
            {
              "id":"b_high","name":"非最低价或中标额>50000","priority":1,
              "condition":{"logic":"or","rules":[
                {"field":"hasNonLowest","operator":"eq","value":true},
                {"field":"awardedAmountWithTax","operator":"gt","value":50000}
              ]},
              "next":{
                "id":"n_countersign","type":"approve","name":"采购经理+总经理会签",
                "multiMode":"all","emptyAction":"auto_pass","dedupeInitiator":true,
                "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003","00000099-0000-7000-8000-000100010001"]}
              }
            },
            {
              "id":"b_norm","name":"最低价且<=50000","priority":2,"isDefault":true,
              "next":{
                "id":"n_pur_mgr","type":"approve","name":"采购经理审批",
                "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
                "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010003"]}
              }
            }
          ]
        }
      }'::jsonb
    ),
    (
      '00000099-0000-7000-8000-000200060015'::uuid,
      'inv_requisition',
      'inv_requisition',
      '领用申请审批（仓库复核/高额追加审批）',
      'general',
      '个人领用、部门消耗、研发试制、设备维保等非生产领用申请先由仓库主管复核；预估金额 > 5,000 追加总经理审批；制单人自动跳过',
      '{
        "id":"start","type":"start","name":"提交领用申请",
        "next":{
          "id":"n_wh_mgr","type":"approve","name":"仓库主管审批",
          "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
          "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010008"]},
          "next":{
            "id":"cond_amt","type":"condition","name":"预估金额 > 5000?",
            "branches":[
              {
                "id":"b_high","name":"> 5000","priority":1,
                "condition":{"logic":"and","rules":[
                  {"field":"estAmount","operator":"gt","value":5000}
                ]},
                "next":{
                  "id":"n_ceo","type":"approve","name":"总经理审批",
                  "multiMode":"any","emptyAction":"auto_pass","dedupeInitiator":true,
                  "approver":{"type":"role","roleIds":["00000099-0000-7000-8000-000100010001"]}
                }
              },
              {
                "id":"b_norm","name":"<= 5000","priority":2,"isDefault":true
              }
            ]
          }
        }
      }'::jsonb
    )
)
INSERT INTO wf_definition (
  id, tenant_id, code, biz_type, name, category, description,
  start_scope, settings, draft_flow, draft_form, published_flow, published_form,
  published_version, published_at, status, version, created_by
)
SELECT
  id,
  '00000000-0000-7000-8000-000000000099'::uuid,
  code,
  biz_type,
  name,
  category,
  description,
  '{"mode":"all"}'::jsonb,
  '{"allowWithdrawAfterFirstApprove":true}'::jsonb,
  flow_tree,
  '[]'::jsonb,
  flow_tree,
  '[]'::jsonb,
  1,
  now(),
  1,
  1,
  '00000099-0000-7000-8000-000100020001'::uuid
FROM wf_rows
ON CONFLICT (id) DO UPDATE
SET biz_type          = EXCLUDED.biz_type,
    name              = EXCLUDED.name,
    category          = EXCLUDED.category,
    description       = EXCLUDED.description,
    settings          = EXCLUDED.settings,
    draft_flow        = EXCLUDED.draft_flow,
    published_flow    = EXCLUDED.published_flow,
    published_version = GREATEST(wf_definition.published_version, 1),
    published_at      = COALESCE(wf_definition.published_at, now()),
    status            = 1,
    updated_at        = now();
