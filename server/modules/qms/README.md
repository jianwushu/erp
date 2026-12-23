# QMS 质量管理模块（IQC 来料检验）

提供基于 GB/T 2828.1-2012 (ISO 2859-1) 的 IQC 来料抽样检验能力：

- **IQC 来料检验单**：支持关联采购入库单（`pur_receipt`）或手工选择供应商/物料新建检验单，自动匹配抽样转移策略并带出物料检验项模板；支持逐样本录入实测值、按需开启录入样本产品序列号、自动上下限/固定值校验、结果模板下载与 Excel 回填导入、检验单导出。
- **GB/T 2828.1 AQL 抽样表与计算器**：支持正常/加严/放宽/免检方案实时计算与标准表查阅。
- **免检与加严转移策略**：按「供应商 + 物料」或「物料通用」维度维护抽样参数，提交检验结果后自动执行正常↔加严↔放宽↔免检转移与停收预警。
- **IQC 检验项维护**：按物料编码（IPN / `item_code`）维护有序检验项模板，支持 Excel 模板下载与批量导入。

## 人工执行 SQL（`erp` 模式）

按顺序在 PostgreSQL `erp` 模式下执行：

1. `server/modules/qms/sql/schema.sql`（建表、索引与幂等增量列）
2. `server/modules/qms/sql/tenant.sql`（多租户 RLS 隔离与租户内唯一索引）
3. `server/modules/qms/sql/seed.sql`（QMS 菜单、按钮权限与业务字典，可重复执行）

若已建表环境仅需升级样本产品序列号字段，可单独执行：

```sql
ALTER TABLE qms_iqc_order
    ADD COLUMN IF NOT EXISTS sample_serial_nos jsonb NOT NULL DEFAULT '[]'::jsonb;
```

## 移除方式

从 `server/modules/registry.go` 移除 `qmsMod` 注册并删除 `server/modules/qms/` 与 `web/src/modules/qms/` 即可。
