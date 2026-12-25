# `bill` 单据中台与业务流程编排模块

`bill` 是 ERP 业务域的公共中台模块，提供编码发号、行级关系与反写（BOTP）、全链路追溯、业务流程编排、业务参数中心、会计期间与关账、可靠事件（Transactional Outbox）以及统一单据生命周期框架。

## 需人工执行的 SQL（按顺序）

```bash
psql "$DATABASE_URL" -f server/modules/bill/sql/schema.sql
psql "$DATABASE_URL" -f server/modules/bill/sql/seed.sql
psql "$DATABASE_URL" -f server/modules/bill/sql/tenant.sql   # 注册 tenant 模块时执行
```

## 核心能力与 API 契约

- 外部依赖入口：`base-admin/modules/bill/api`（`api.Service`）
- 行级关系分两类：`count_qty = true` 计入上游 `linked_qty/executed_qty` 并参与超额校验；`LinkInput.TraceOnly = true` 写入 `count_qty = false`，仅用于全链路追溯（如采购申请→询价单）
- 定时补偿任务：`bill.outbox.dispatch`（每分钟扫描待重试 Outbox 事件，由 `scheduler` 模块统一调度）
- 审批流集成：在 `RegisterBillType` 与 `Start` 时自动向 `workflow V2` 注册同步回调 `BizHandler`，确保审批终态与业务审核效果（过账/预留/反写）在同一数据库事务内提交或回滚。
- **票据与合同台账（`bill_voucher` / `bill_voucher_ref`）**（原 `bill_attachment` 已下线）：
  - 复用 `bill_code_rule` 扩展编码键 `bill_voucher_contract`（默认 `ZCW` + 当天 `yyyyMMdd` + 3 位按日重置流水，如 `ZCW20261222001`），支持自动发号防撞与手动输入；
  - 支持先在订单生成/登记合同编号（`pending_file` 待补传）后回传扫描件（自动变为 `archived` 已归档），以及一证多单关联与全局台账查询（菜单「票据与合同」）；
  - 权限分层：外部「票据与合同」台账拥有独立的 `bill:voucher:list / edit / delete / override` 管理权限（权限高于单据详情页内 `bill:attachment:upload / delete`），支持单条与批量删除（`POST /bill/vouchers/batch-delete`）；单据详情页内的按钮操作权限与行级 `DataScope` 保持严格一致；
  - 完结单据自动只读锁控：关联单据进入终态（`done`/`closed`/`voided`）后，普通用户自动只读；可通过业务参数 `bill.voucher.post_done_grace_days`（默认 `0`）配置完结后一次性补传宽限天数；具 `bill:voucher:override` 权限或管理员可免审批维护并写入 `bill_doc_log` 留痕；
  - 存量库重新按序执行 `schema.sql` / `seed.sql` / `tenant.sql` 即可建表、迁入存量附件并注册菜单权限。
  - 存量库清理已下线/未使用的编码规则、转换规则与业务参数：
    ```sql
    DELETE FROM bill_code_rule WHERE bill_type IN ('mdm_item', 'mdm_supplier', 'mdm_customer', 'mdm_bom', 'pur_rfq_award');
    DELETE FROM bill_convert_rule WHERE rule_code NOT IN (
      'pur_req_to_po', 'pur_po_to_receive', 'pur_receive_to_receipt', 'pur_po_to_receipt',
      'sal_quote_to_order', 'sal_order_to_outbound', 'sal_outbound_to_shipment', 'mfg_order_to_pick'
    );
    DELETE FROM bill_param WHERE param_key IN ('erp.mcp.max_sensitivity', 'mfg.shortage.action');
    -- 确认历史 bill_attachment 数据已通过 tenant.sql 迁入 bill_voucher 后，可执行：
    -- DROP TABLE IF EXISTS bill_attachment;
    ```
