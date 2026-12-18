-- ============================================================================
-- 采购模块行级数据权限（data_scope）升级脚本（幂等，可重复执行；已建库必须执行一次）
-- 背景：采购申请/采购订单/采购询价列表、详情、导出已按角色 data_scope 做行级过滤。
--      种子 sql 使用 ON CONFLICT DO NOTHING，不会更新已存在角色的 data_scope，需先执行本脚本再发布代码。
-- 口径（data_scope: 1=全部, 2=自定义部门, 3=本部门, 4=本部门及以下, 5=仅本人）：
--   采购专员/采购经理/仓库主管 = 全部（采购角色需看到各部门提交的申请与全部订单）
--   销售专员/销售经理/成品仓管员/生产主管 = 本部门及以下
-- 风险：仅更新 sys_role.data_scope，不改权限码与菜单授权，可重复执行。
-- ============================================================================
UPDATE sys_role SET data_scope = 1, updated_at = now()
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND deleted_at IS NULL
  AND code IN ('pur_buyer', 'pur_manager', 'wh_manager');

UPDATE sys_role SET data_scope = 4, updated_at = now()
WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
  AND deleted_at IS NULL
  AND code IN ('sal_rep', 'sal_manager', 'wh_keeper', 'mfg_lead');

-- 校验：应返回 pur_buyer/pur_manager/wh_manager=1，sal_rep/sal_manager/wh_keeper/mfg_lead=4
-- SELECT code, name, data_scope FROM sys_role
-- WHERE tenant_id = '00000000-0000-7000-8000-000000000099'
--   AND deleted_at IS NULL AND code IN ('pur_buyer','pur_manager','wh_manager','sal_rep','sal_manager','wh_keeper','mfg_lead')
-- ORDER BY code;
