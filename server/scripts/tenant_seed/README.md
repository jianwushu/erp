# 租户共有预设种子（Tenant Common Preset Seed）

本目录用于管理**不区分业务租户的通用预设数据**与**新建租户快速初始化脚本**，与 `scripts/demo_seed/`（仅演示租户 `demo_mfg` 专用的组织/账号/演示物料与 BOM）清晰隔离。

## 1. 预设种子来源（由 `dbinit -mode init` 写入）

| 类别 | 表名 | 所属模块脚本 | 说明 |
|---|---|---|---|
| 全局共享配置 | `sys_menu`、`sys_dict_type`、`sys_dict_data` | 各模块 `sql/seed.sql` | 无 `tenant_id`，全租户共用 |
| 系统内置参数 | `sys_config`（4 项） | `core/sql/seed.sql` | 租户表，各租户可独立修改 |
| 单据编码规则 | `bill_code_rule`（32 条） | `bill/sql/seed.sql` | 租户表，各租户可按个性化规则修改 |
| 单据转换规则 | `bill_convert_rule`（4 条） | `bill/sql/seed.sql` | 租户表，各租户可按采购管控需求修改 |
| 业务参数中心 | `bill_param`（16 条） | `bill/sql/seed.sql` | 租户表，各租户可按业务需求修改 |
| 通用基础档案 | `mdm_unit`、`mdm_tax_rate`、`mdm_currency`、`mdm_payment_term` | `mdm/sql/seed.sql` | 租户表，预置常用单位/税率/币种/结算条件 |

## 2. 新增测试租户时一键补齐共有预设

无论是通过平台「租户管理」页面新建租户，还是通过 SQL 手工插入 `sys_tenant`，都可以直接执行下方函数为指定租户幂等补齐全部共有预设（已存在的键/编码自动跳过，不会覆盖租户个性化修改）：

```sql
-- 按租户编码补齐
SELECT erp_seed_tenant_common_by_code('test_tenant');

-- 或按租户 ID 补齐
SELECT erp_seed_tenant_common('00000000-0000-7000-8000-000000000101');
```

> 若数据库中尚未安装 `erp_seed_tenant_common` 函数，先执行一次 `go run ./cmd/dbinit -file scripts/tenant_seed/seed_tenant_common.sql`（`dbinit -mode init` 与 `demo-seed` 均会自动安装该函数）。
