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
- 单据凭证附件（`bill_attachment`）：由 `platform/file` 提供存储与安全校验（含 `.ofd` 数电票白名单），支持在单据审核前后随时上传合同、发票、物流回单、收付款凭证并记录编号/日期/金额与 `bill_doc_log` 留痕；存量库重新执行 `schema.sql` / `seed.sql` / `tenant.sql` 即可生效。
