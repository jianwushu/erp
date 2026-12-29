# `erp` 业务大模块

`erp` 是星辰 ERP 的唯一一级业务聚合模块，实现 `boot.SubModules()` 与 `boot.Lifecycle`，按 DAG 依赖顺序统一装配 7 个扁平子域：

```text
server/modules/erp/
├── module.go            # 聚合装配入口（支持 WithoutMfg / WithoutQMS 按需裁剪）
├── internal/whhelper/   # 仓库辅助公共工具
├── bill/                # 单据中台与业务流程编排（DependsOn: core）
├── mdm/                 # 基础资料、BOM 与 L4 仓库权限（DependsOn: core）
├── inv/                 # 库存核心（DependsOn: core, bill, mdm）
├── pur/                 # 采购管理（DependsOn: core, bill, mdm, inv）
├── sal/                 # 销售管理（DependsOn: core, bill, mdm, inv, pur）
├── mfg/                 # 生产管理（DependsOn: core, bill, mdm, inv, pur, platform）
└── qms/                 # 质量管理（DependsOn: core, mdm, pur）
```

## 架构与分层约定

1. **子域边界**：各子域之间严禁直接 import 对方的 `model` 或直连对方的表，统一通过 `api/` 子包通信；对外仍沿用既有 `/api/v1/{bill,mdm,inv,pur,sal,mfg,qms}` 路由前缀、表名前缀与权限码。
2. **三类 Tag 隔离（`internal/types`）**：每个子域统一拆分为 `model/`（仅含 `gorm` 持久化标签）、`internal/types/`（上方入参含 `binding`/`form`、下方出参含 `mask`/`sens` 脱敏标签）、`internal/service/`（纯业务编排）与 `internal/handler/`（HTTP 适配）。
3. **按需选项与增量分页**：
   - `GET /api/v1/{mdm,inv,pur,sal,mfg,qms}/(org-)options` 均支持 `?include=...` 按需裁剪与 `sync.WaitGroup` 并发查库；
   - 高基数主数据（物料、客户、供应商）提供只读分页接口 `/options/{items,customers,suppliers}?keyword=&page=1&pageSize=10`，前端统一配合 `@/erp-kit` 的 `RemoteSelect` 懒加载与触底翻页；
   - 列表页与只读详情页（`mode=view`）首屏 0 次全量 `org-options` 请求。
4. **存量库菜单归口**：原独立模块 `bill` / `mdm` / `scm` / `qms` 的 `sys_menu.module` 已统一归口为 `'erp'`，幂等迁移 SQL 位于 `bill/sql/seed.sql` 顶部。
