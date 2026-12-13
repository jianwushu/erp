# fin — 财务接口模块（WP-19）

定位：面向供应链与外部总账软件（金蝶云星空 / 用友 U8 / YonSuite）的轻量化财务接口模块，提供业务侧应收/应付、收付款与核销、往来对账单、借贷平衡业务凭证引擎及多格式导入导出。

## 人工执行 SQL（按序）

1. `server/modules/fin/sql/schema.sql` — 创建 8 张财务接口表
2. `server/modules/fin/sql/seed.sql` — 写入财务菜单、按钮权限与结算方式字典（幂等）
3. `server/modules/fin/sql/tenant.sql` — 多租户模式下执行（开启 8 张表隔离并重建租户内唯一索引）

## 核心特性

- **Outbox 自动生成**：订阅 `bill.doc.approved`，幂等将采购入库/退料转为应付单（蓝/红字），将销售出库/退货转为应收单（蓝/红字）。
- **核销与信用联动**：支持按到期日 FIFO 自动核销与手工核销，强制不变式 I10（`balance_amount = amount_with_tax - settled_amount`）；自动向 `sal` 注入精确 `ArBalance` 与客户回款准时率。
- **凭证引擎与导入导出**：支持模板逐单生成与手工制证，强制校验借贷平衡；注册 `fin.voucher`（标准导入/导出与外部凭证号回写）、`fin.voucher.kingdee`（金蝶云星空格式导出）、`fin.voucher.yonyou`（用友 U8/YonSuite 格式导出）。
