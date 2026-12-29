# AGENTS.md — base-admin 二开规范（AI 必读）

本项目是前后端一体化系统底座，二次开发主要由 AI 完成。动手前必须先读本文件，涉及具体领域时再读对应文档。

## 必读文档

| 场景 | 文档 |
|---|---|
| 整体架构、模块清单、目录 | `docs/01-架构总览.md` |
| 新增/修改模块、扩展点、前端模块 | `docs/02-模块集成规范.md` |
| 租户相关 | `docs/03-租户隔离设计.md` |
| 认证、缓存、权限、数据、接口、日志、前端约定 | `docs/04-基础技术规范.md` |
| AI Agent / MCP 接入 | `docs/05-AI与MCP接入设计.md` |
| 新增业务模块的完整步骤 | `.agents/skills/module-dev/SKILL.md`（模块结构可参考 `server/modules/platform/message`） |

## 核心规则（违反即视为错误）

1. **模块化**：新功能一律做成模块（`server/modules/<name>` + `web/src/modules/<name>`），在 `server/modules/registry.go` 注册即启用；不存在 enabled 开关配置。**ERP 业务域已统一合并为聚合模块 `erp`**（`server/modules/erp/{bill,mdm,inv,pur,sal,mfg,qms}` + `web/src/modules/erp/`，支持 `WithoutMfg()` / `WithoutQMS()` 按需裁剪），新增 ERP 业务功能放到对应子域，不要另起一级模块。**通用附件/消息通知/导入导出/水印已合并为平台能力模块 `platform`**（`server/modules/platform/{file,message,impexp,watermark}` + `web/src/modules/platform/`），附件与消息契约走 `server/modules/platform/api`，导入导出纯引擎与 Provider 契约在 `server/pkg/appkit/impexp`；**通知公告已并入 `core`**（`server/modules/core/internal/notice` + `web/src/modules/system/views/notice`）。聚合模块（如 `platform`、`erp`）实现 `boot.SubModules()`，其 `DependsOn()` 须等于子域外部依赖并集。
2. **不改底座**：禁止修改 `server/pkg/appkit/`、`server/modules/core/`、`web/src/kernel/`、`web/src/layout/`。需要增强时使用扩展点（docs/02 §5）、插槽或 `web/src/overrides/`；确需改底座时先说明原因并征得用户同意。
3. **依赖方向**：内核不得 import 模块；模块之间只能 import 对方的 `api` 子包，不得访问对方的表。
4. **数据库**：只支持 PostgreSQL。**禁止自动建表/自动迁移**（不得调用 `AutoMigrate`）；表结构写在模块 `sql/schema.sql`，菜单/权限/字典写在 `sql/seed.sql`（可重复执行），由用户人工执行。**建表脚本必须为每个字段写 `COMMENT ON COLUMN` 备注**（含审计字段；枚举列注明取值；旧库 `ALTER TABLE ADD COLUMN` 后同步补备注）。
5. **租户无感**：模型、SQL、业务代码中不得出现 `tenant_id`；需要隔离的表只在模块 `sql/tenant.sql` 中调用 `tenant_enable(...)`。tenant 模块通过 GORM 全局回调自动注入/过滤 `tenant_id`（不依赖 RLS）；非 HTTP 场景使用 `tenant.Each / With / AsPlatform`，手写 `Raw` SQL 需自行处理租户条件。
6. **数据库访问**：一律通过 `pgdb.DB(ctx)`（多数据源显式用 `pgdb.DBOf(ctx, name)` 或 `pgdb.Use(ctx, name)`），事务使用 `Tx.InTx(ctx, fn)` / `Tx.InTxOf(ctx, name, fn)`（不支持跨库分布式事务）；禁止持有全局 `*gorm.DB`，禁止包级全局变量。
7. **权限码**：在模块 `perms.go` 中声明，路由通过 `r.Perm(变量)` 引用，禁止手写权限字符串；`seed.sql` 中的 `sys_menu.perms` 必须与声明一致。
8. **数据权限**：需要按部门/本人过滤的查询，显式调用 `authz.DataScope(...)`。
9. **数据规范**：主键为应用侧生成的 UUIDv7；金额/数量用 decimal，禁止 float；软删除表的唯一索引必须带 `WHERE deleted_at IS NULL`。
10. **工程纪律**：先读真实代码再修改；不堆砌未要求的抽象、假数据和过度兜底；声称完成前必须给出真实的编译/测试结果，未验证项如实说明。
11. **跨模块选项聚合**：前端业务页面的下拉/引用选项不得直接调用其他模块受权限码保护的列表接口（如某角色缺少 `mdm:supplier:list`，页面初始化调用即触发全局 403 提示、选项为空）。由数据归属模块在 `api` 子包提供启用状态的**精简只读选项方法**（仅 id/编码/名称/必要业务字段，禁止返回联系人、银行、税号等敏感列），使用方模块聚合到本模块的只读 options 接口供前端一次拉取；前端只调用本模块 options 接口，不跨模块拉列表。
12. **UI 统一与公共能力复用**：新增或调整业务功能与前台页面时，**必须先参考同类/同域现有页面的布局与交互范式**，保持全站 UI 风格、表单/列表/详情结构与操作习惯一致，优先复用既有公共组件、Hooks/Composables 与平台/业务底座能力（如 `web/src/kit` 的 `ListPageLayout` / `useColumnConfig` / `AuditColumns` / `FieldLabel` / `PageTour`、`web/src/erp-kit` 的 `DocFormPage` / `DocHeaderCard` / `DocBodyCard` / `DocActionBar` / `DocAttachmentsPanel` / `ImpExpDialog` / `RemoteSelect` / `useDocPricing` / `useFieldPerm`、`web/src/modules/erp/components` 公共弹窗，以及后端 `platform` / `erp/bill` / `erpkit` 等公共能力），**严禁重复造轮子或引入割裂的页面风格**；仅在用户明确提出个性化设计或特殊交互需求时方可按需定制。
13. **文档同步与项目整洁**：修改或新增业务功能（涉及模块职责、表结构/升级 SQL、接口、权限码、业务参数、定时任务、MCP 工具、导入导出、配置项或前端路由/视图变更）时，**必须同步更新对应模块的 `README.md`**；若涉及新增/合并/拆卸模块、全局架构或初始化脚本变更，须同步更新根目录总 `README.md` 及相关说明。功能迭代中同步清理废弃的死代码、无用菜单/配置与过时注释，保障项目长期可维护与整洁。

## 常用命令

```powershell
# 后端（在 server/ 下）
go build ./...
go vet ./...
go test ./...
go run ./cmd/server --check      # 只做启动自检（表/权限码/租户一致性）
go run ./cmd/server --dump       # 只读输出模块/扩展点/配置段 JSON 快照
go run ./cmd/server              # 启动

# 前端（在 web/ 下）
pnpm install
pnpm dev
pnpm typecheck
pnpm build
```

## 新增业务模块检查清单

- [ ] `server/modules/<name>/`：module.go、perms.go、handler/service/model、sql/schema.sql、sql/seed.sql、README.md
- [ ] `sql/schema.sql` 每个字段均有 `COMMENT ON COLUMN` 备注（枚举列注明取值，含审计字段）
- [ ] 租户表需要隔离时补充 `sql/tenant.sql`
- [ ] 在 `registry.go` 注册
- [ ] `web/src/modules/<name>/index.ts` 使用 `defineModule`，`views` 的 key 与 `seed.sql` 中菜单的 `component` 一致
- [ ] 按钮使用 `v-perm`，枚举展示使用字典；页面布局与交互对齐现有同类页面，优先复用 `web/src/kit`、`web/src/erp-kit` 及各模块公共组件/能力（个性化需求除外）
- [ ] `go build ./... && go vet ./...`、`pnpm typecheck` 通过
- [ ] 同步更新对应模块 `README.md`（写明人工执行的 SQL、配置/业务参数与核心能力），涉及全局变更时同步更新根目录 `README.md`

---

## ERP 重构补充规范（本项目必读）

1. **先读代码与模块说明**：动手前先读对应模块的 `README.md` 与真实代码；单据类型、字典、权限码等以代码与各模块 `sql/seed.sql` 为唯一事实来源。
2. **数据一致性铁律**：
   - 严禁绕过 `inv` 库存核心直接写库存表；
   - 严禁业务代码自行修改 `linked_qty / executed_qty / exec_status`，一律经 `bill_link` 反写；
   - 价税计算统一调用 `server/pkg/erpkit/pricing`（前端 `web/src/erp-kit/utils/pricing.ts`），严禁 `float`；
   - 含价格/成本/毛利/伙伴联系方式的响应与 MCP 输出必须经 `server/pkg/erpkit/mask` 脱敏。
3. **旧原型归档**：`legacy/` 目录仅供查阅参考，严禁被新代码 import。
4. **底座定制与回馈**：本项目允许按 ERP 需求定制 `base-admin`，通用增强在对应模块 `README.md` 说明并同步回馈 `e:\Golang\base-admin`。
5. **模块目录分包与公共资源复用**：
   - 仅含单个实体的轻量模块（如 `notice`）可根包平铺；多实体的 ERP 业务子域（`erp/{bill,mdm,inv,pur,sal,mfg,qms}`）统一分包：`module.go`、`perms.go`、`api/`、`model/`（仅持久化实体与 `gorm` 标签）、`internal/types/`（按单据拆文件，上方入参 `*Query/*Req`、下方出参 `*View/*ListItem/*Resp` 含 `mask/sens` 标签）、`internal/service/`、`internal/handler/`、`internal/impexp/`、`locales/`、`sql/`。
   - 不强制所有表都嵌套 `pgdb.BaseModel`（如不可变流水表、无软删除关联/余额表可按需显式声明字段），但**无特殊需求时优先统一复用 `pgdb.BaseModel`**，避免重复手写主键/审计/软删除字段及钩子。
6. **跨模块下拉/引用选项（聚合只读与按需分页）**：前端业务页面不得为下拉选项直接调用其他模块受权限码保护的列表接口（如 `mdm:supplier:list` / `mdm:tax_rate:list` / `mdm:currency:list`），否则无该权限的业务角色打开页面会触发全局 403 提示且选项为空。数据归属模块在 `api` 子包提供启用状态的**精简只读选项与分页方法**（仅 id/编码/名称/必要业务字段，禁止返回联系人、银行、税号等敏感列），使用方子域在 `org-options`/`options` 接口中支持 `?include=` 按需裁剪与并发查库，并对客户/供应商/物料提供 `/options/{customers,suppliers,items}` 分页接口；前端列表页与只读详情页（`mode=view`）首屏 0 次全量 `org-options`，高基数下拉统一使用 `@/erp-kit` 的 `RemoteSelect`。
7. **前端 API 目录与导入规范**：所有前端模块（含 `erp` 的 `bill/mdm/inv/mfg/pur/sal/qms` 子域）统一使用 `api/` 目录，禁止使用顶层单文件 `api.ts`；多实体/多领域模块按领域或实体拆分为 `<domain>.ts`（公共选项/工具放 `common.ts`）并通过 `api/index.ts`（`export * from './...'`）统一聚合导出；轻量单实体模块（代码量较少，如 `mcp`/`scheduler`/`tenant`）可直接写在 `api/index.ts` 中无需过度拆分。业务页面与组件导入模块 API 一律使用 `@/` 别名聚合路径（如 `import { ... } from '@/modules/erp/mdm/api'`、`'@/modules/erp/pur/api'`），禁止使用 `../../api` 等相对路径或绕过 `index.ts` 导入子文件。
