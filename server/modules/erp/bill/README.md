# `bill` 单据中台与业务流程编排模块

`bill` 是 ERP 业务域的公共中台模块（`DependsOn = ["core"]`），提供单据编码发号、行级关系与反写（BOTP）、批量下推与容差校验、全链路追溯与速览、统一单据生命周期、业务参数中心、票据与合同台账、供应链驾驶舱、每日对账与 AI 草稿箱。

## 模块装配与扩展点

- **装配**（由 `server/modules/erp/module.go` 统一装配并注入平台文件服务）：
  ```go
  billMod := bill.New().WithFileService(platformMod.FileAPI())
  ```
- **对外契约（`server/modules/erp/bill/api.Service`）**：
  - 编码与参数：`NextCode`、`GetParam / GetBool / GetInt / GetDecimal`（支持 Redis PubSub `bill:param:invalidate` 集群缓存失效）；
  - 行级关系与 BOTP：`RegisterSource / DetailProvider / UnlinkHook`、`ResolveConvertRule / ResolvePushTolerance`、`Link / UnlinkTarget / Execute`、`HasActiveDownstream`、`ListDownstreamLineLinks`、`ListTargetLinks`、`Trace / TraceDetail`；
  - 生命周期与治理：`RegisterBillType`、`Submit / Audit / Unaudit / Void / Close / Reopen`、`LogAction`、`RegisterReconcileChecker / AggregateSourceLinks / RunReconcile / RunReconcileAllTenants`、`RegisterDashboardProvider`、`RegisterAIDraft / IsAIDraftConfirmed`；
  - 进程内事件：`TopicDocStatusChanged = "bill.doc.status_changed"`。
- **内核扩展注册**：
  - `MeExtender`：向 `/api/v1/system/auth/me` 注入当前用户的 `erpFieldPerms`；
  - `TenantInitHook`：新建租户时自动初始化 4 条预置采购转换规则；
  - `Start()`：向 `ApprovalGateway` 绑定 `workflow V3` 同步回调 `BizHandler` 并注册 `BizObjectOption`，确保审批终态与业务审核（过账/预留/反写）在同一数据库事务内提交或回滚。

## 核心能力说明

- **行级关系与容差控制（BOTP）**：
  - `count_qty = true` 计入上游 `linked_qty / executed_qty` 并参与超额校验；`LinkInput.TraceOnly = true` 写 `count_qty = false`（仅追溯，如采购申请 → 询价单）；
  - 下推时校验 `ItemID / UnitID` 一致性，支持行级 `SourceLineInfo.OverTolerance` 覆盖与全局参数 `bill.push.over_tolerance`；`HasActiveDownstream` 按实时单据摘要过滤已软删除/作废目标单；
  - 预置并受控保留 **4 条采购转换规则**：`pur_req_to_po`、`pur_po_to_receive`、`pur_receive_to_receipt`、`pur_po_to_receipt`（`merge_policy`/`split_policy` 固定为 `none`，后 3 条允许配置 `over_tolerance`）。
- **票据与合同台账（`bill_voucher` / `bill_voucher_ref`）**：
  - 复用 `bill_code_rule` 键 `bill_voucher_contract`（默认 `ZCW` + `yyyyMMdd` + 3 位日流水），支持「先占号待补传（`pending_file`）→ 回传归档（`archived`）」、一证多单关联与全局台账管理；
  - 支持 8 类凭证分类（含 `ec_order` 电商订单、`receipt_ticket` 实体小票）；
  - 权限分层：全局台账使用 `bill:voucher:{list,edit,delete,override}`（支持批量删除），单据详情页内嵌 `DocAttachmentsPanel.vue` 使用 `bill:attachment:{upload,delete}` 并遵循行级 `DataScope`；完结单据自动只读锁控，可通过 `bill.voucher.post_done_grace_days`（默认 `0`）配置完结后一次性补传宽限天数，`bill:voucher:override` 维护自动记入 `bill_doc_log`。
- **每日对账、驾驶舱与 AI 草稿箱**：
  - 每日对账汇总各业务模块注册的 `ReconcileChecker`（不变式 I1~I10），`RunReconcileAllTenants` 由 `erp/inv` 的平台定时任务 `inv.reconcile.daily` 统一调度（`bill` 本身不直接注册 Cron 任务）；
  - AI 草稿箱供 MCP 写草稿工具登记待人工确认/作废的业务草稿（MCP 不可自我确认）。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/erp/bill/sql/schema.sql
psql "$DB_DSN" -f server/modules/erp/bill/sql/seed.sql
# 启用 tenant 模块时执行：
psql "$DB_DSN" -f server/modules/erp/bill/sql/tenant.sql
```

- **数据表（10 张，全部租户隔离）**：`bill_code_rule`、`bill_code_seq`、`bill_convert_rule`、`bill_link`、`bill_param`、`bill_doc_log`、`bill_reconcile_log`、`bill_ai_draft`、`bill_voucher`、`bill_voucher_ref`。
- **预置数据**：32 条编码规则、4 条采购转换规则、16 条业务参数、6 组字典（`erp_doc_status`、`erp_exec_status`、`erp_source_channel`、`erp_doc_action`、`bill_attachment_category`、`bill_voucher_status`）。

> 存量库清理已下线规则/参数参考：
> ```sql
> DELETE FROM bill_code_rule WHERE bill_type IN ('mdm_item', 'mdm_supplier', 'mdm_customer', 'mdm_bom', 'pur_rfq_award');
> DELETE FROM bill_convert_rule WHERE rule_code NOT IN ('pur_req_to_po', 'pur_po_to_receive', 'pur_receive_to_receipt', 'pur_po_to_receipt');
> DELETE FROM bill_param WHERE param_key IN ('erp.mcp.max_sensitivity', 'mfg.shortage.action');
> ```

## 权限码、路由、MCP 与前端

- **权限码（共 25 个）**：`bill:code_rule:{list,edit}`、`bill:convert_rule:{list,edit}`、`bill:param:{list,edit}`、`bill:doc_log:list`、`bill:trace:view`、`bill:dashboard:view`、`bill:reconcile:{list,run}`、`bill:ai_draft:{list,confirm}`、`bill:attachment:{upload,delete}`、`bill:voucher:{list,edit,delete,override}` 及 6 个 L5 字段权限 `erp:field:{pur_price,pur_est_price,sal_price,inv_cost,margin,partner_contact}`。
- **HTTP 路由（`/api/v1/bill`）**：`/types`、`/trace`、`/trace/detail`、`/doc-logs`、`/code-rules*`、`/convert-rules`、`/params*`、`/dashboard`、`/reconcile*`、`/ai-drafts*`、`/vouchers*`。
- **MCP（10 只读工具 + 1 资源）**：`erp.bill.{trace,dashboard,reconcile_list,reconcile_get,doc_log_list,ai_draft_list,param_list,code_rule_list,convert_rule_list,types}` 及资源 `erp://dicts/all`。
- **前端（`web/src/modules/erp/bill`）**：7 个视图（`DashboardView`、`CodeRuleView`、`ConvertRuleView`、`ParamView`、`ReconcileView`、`AiDraftsView`、`VoucherView`），单据详情附件面板位于 `web/src/erp-kit/components/doc/DocAttachmentsPanel.vue`。
