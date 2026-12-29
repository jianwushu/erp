# `qms` 质量管理模块（IQC 来料检验）

提供基于 **GB/T 2828.1-2012（ISO 2859-1）** 的 IQC 来料抽样检验、抽样转移策略及采购入库质检闭环守卫能力。

## 核心能力

- **IQC 来料检验单（`qms_iqc_order`）**：
  - 支持关联采购入库单（`pur_receipt`，新建时强校验供应商一致及物料属于该入库单明细）或手工选择供应商/物料新建；自动匹配抽样转移策略并带出物料检验项模板；
  - 检验录入支持逐样本填报实测值、上下限/固定值自动判定，支持按需开启录入**样本产品序列号（SN）**（开启时校验填满 `inspectedQty` 个、非空、单内唯一、长度 ≤ 128）；
  - 内置结果 Excel 模板下载与回填导入（第 2 行预设文本格式 `@` 保护 SN 前导零）及检验单导出；单号按 `IQC + yyyyMMddHHmmss + UUID前4位` 生成。
- **采购入库质检闭环守卫**：在 `BindKernel` 中向 `erp/pur` 注册 `RegisterReceiptInspectGuard(ValidateReceiptInspection)`——采购入库单审核时，强制校验所有开启 `need_inspect = true` 的待检物料均已有 `status = COMPLETED` 且判定为 `PASS / EXEMPT_PASS / CONCESSION` 的 IQC 检验单（支持按批次号 `BatchNo` 聚合数量匹配，兼容历史单据按 `receipt_no` 匹配）。
- **GB/T 2828.1 AQL 抽样计算器与标准表**：实时计算正常/加严/放宽/免检抽样方案（Ac/Re/样本量）并支持查阅标准字码与抽样表。
- **免检与加严转移策略（`qms_iqc_rule`）**：按「供应商 + 物料」或「物料通用」维度维护抽样参数，提交结果后自动执行正常 ↔ 加严 ↔ 放宽 ↔ 免检转移与停收预警。
- **IQC 检验项模板（`qms_iqc_inspection_template`）**：按物料编码（`item_code`）维护有序检验项，支持模块内置 Excel 模板下载与批量导入。

## 模块装配与依赖

- **依赖**：`DependsOn = ["core", "mdm", "pur"]`（隶属 `erp` 聚合模块，支持 `erp.WithoutQMS()` 按需拆卸）。
- **装配**（由 `server/modules/erp/module.go` 统一装配）：
  ```go
  qmsMod := qms.New(mdmMod.API(), purMod.API())
  ```
- 无独立 `api/` 子包（通过回调注册接入 `erp/pur`），无定时任务、无 MCP 工具、无 `platform/impexp` Provider（Excel 模板与结果导入由模块内接口直接提供）。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/erp/qms/sql/schema.sql
psql "$DB_DSN" -f server/modules/erp/qms/sql/seed.sql
# 启用 tenant 模块时执行（通过 tenant_enable + GORM 全局回调隔离，不依赖 RLS）：
psql "$DB_DSN" -f server/modules/erp/qms/sql/tenant.sql
```

- **数据表（3 张，全部租户隔离）**：`qms_iqc_inspection_template`、`qms_iqc_rule`、`qms_iqc_order`（含 `sample_serial_nos jsonb`）。
- **业务字典（2 组）**：`qms_iqc_strictness`（`NORMAL / TIGHTENED / REDUCED / EXEMPT`）、`qms_iqc_result`（`PENDING / PASS / EXEMPT_PASS / FAIL / CONCESSION`）。

> 已有库单独补齐 SN 字段参考：`ALTER TABLE qms_iqc_order ADD COLUMN IF NOT EXISTS sample_serial_nos jsonb NOT NULL DEFAULT '[]'::jsonb;`（已包含在 `schema.sql` 幂等段）。

## 权限码、HTTP 路由与前端

- **权限码（共 12 个）**：`qms:iqc:{list,add,inspect,remove,export}`、`qms:iqc_rule:{list,save,remove}`、`qms:iqc_template:{list,save,remove,import}`。
- **HTTP 路由（`/api/v1/qms/iqc`）**：
  - 聚合只读选项：`GET /options`（支持 `?include=suppliers,items,receipts` 按需裁剪与并发查询）、`GET /options/suppliers`、`GET /options/items`、`GET /receipt-options/:id`
  - AQL：`GET/POST /aql/calc`、`GET /aql/tables`
  - 检验项模板：`GET /templates`、`GET /templates/by-code`、`GET/PUT/DELETE /template`、`POST /template/import-template`、`POST /template/import`
  - 转移策略：`GET/POST /rules`、`PUT/DELETE /rules/:id`
  - 检验单：`GET/POST /orders`、`GET/DELETE /orders/:id`、`POST /orders/inspect`、`POST /orders/inspect/excel/{template,import}`、`POST /orders/export`
- **前端（`web/src/modules/erp/qms`）**：2 个视图：`iqc/index.vue`（检验单、AQL 计算器、转移策略三 Tab）与 `iqc-items/index.vue`（检验项模板维护）；API 封装于 `api/{iqc,index}.ts`。

## 移除方式

在 `server/modules/registry.go` 创建 `erp` 模块时传入 `erp.WithoutQMS()` 即可按需卸载（入库质检守卫自动解除）。
