# mdm — ERP 基础资料与仓库权限模块

管理全系统共享主数据：物料分类、计量单位、税率、币种、结算条件、物料主档（多单位换算与多图）、BOM 物料清单（多版本、图纸画廊、DFS 防环、单/多层展开、反查与多 BOM 并排矩阵对比）、供应商/客户（多联系人与多地址）、仓库/库位，以及 L4 角色仓库数据权限。

## 人工执行的 SQL

在 PostgreSQL 中按以下顺序执行：

```bash
psql "$DB_DSN" -f server/modules/mdm/sql/schema.sql
psql "$DB_DSN" -f server/modules/mdm/sql/seed.sql
psql "$DB_DSN" -f server/modules/mdm/sql/tenant.sql
```

执行后可通过 `go run ./cmd/server --check` 校验表、列、权限码与租户隔离一致性。

## 模块装配

在 `server/modules/registry.go` 中注册：

```go
mdmMod := mdm.New(impexpMod.Registry())
```

可通过 `mdmMod.API()` 获取 `mdm/api.Service` 供 `inv` / `pur` / `sal` / `plan` / `mfg` / `fin` / `mcp` 等业务模块依赖。

## 已注册的导入导出 Provider

- `mdm.item`（物料档案，含价格/成本导出列权限剔除）
- `mdm.category`（物料分类）
- `mdm.unit`（计量单位）
- `mdm.supplier`（供应商档案，含税号/银行账号导出列权限剔除）
- `mdm.customer`（客户档案，含税号/银行账号导出列权限剔除）
- `mdm.warehouse`（仓库档案）
- `mdm.bom`（BOM 物料清单，支持按 `bomCode` 聚合多行子件导入与展平导出）
