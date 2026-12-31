# 星辰 ERP — 供应链管理系统

基于 `base-admin` 前后端一体化底座构建的轻量供应链 ERP，采用「模块化 + 注册即启用 + 多租户无感 + 单据中台」架构。

当前代码库已实现的业务域已统一收敛为 **`erp` 业务大模块**（包含 `bill` 单据中台、`mdm` 基础资料、`inv` 库存、`pur` 采购、`sal` 销售、`mfg` 生产、`qms` 质量管理 7 个扁平子域），配套树形工作流 V3 审批引擎、导入导出、消息中心与场景路由、防泄密水印、定时任务、附件存储、AI/MCP 接入与供应链驾驶舱。**不包含**独立的计划（MRP）与财务（fin）模块。

## 1. 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.24、Gin、GORM、PostgreSQL（唯一支持数据库）、Redis（可选，单机部署可留空用进程内缓存）、`shopspring/decimal` |
| 前端 | Vue 3、TypeScript、Vite 6、Element Plus、Pinia、Vue Router、Tailwind CSS 4、`decimal.js` |
| 协议 | REST `/api/v1/*`；MCP Streamable HTTP `POST /mcp`；OpenAPI `/openapi.json` 与 `/docs`（开发模式） |

## 2. 目录结构

```text
erp/
├── AGENTS.md                     # 二次开发规范（AI 必读）
├── docs/                         # 架构总览、模块集成、租户隔离、基础技术与 MCP 接入规范（01~05）
├── server/
│   ├── cmd/server/               # 服务入口（支持 --check 只读自检、--dump 装配清单）
│   ├── cmd/dbinit/               # 数据库初始化 / 演示数据 / 清理 / 对账 / 演示图片生成工具
│   ├── config/config.example.yaml
│   ├── modules/
│   │   ├── registry.go           # 唯一模块装配清单（注册即启用）
│   │   ├── core/                 # 系统核心（RBAC/组织/字典/日志/在线用户 + internal/notice 通知公告）
│   │   ├── tenant/               # 多租户隔离与双登录入口
│   │   ├── platform/             # 平台能力聚合：file / message / impexp / watermark
│   │   ├── print/                # 打印中心（可视化模板 / 套打 / 热敏标签 / 条码二维码 / 打印审计）
│   │   ├── workflow/             # 树形工作流 V3 审批引擎
│   │   ├── scheduler/            # Cron 定时任务调度中心
│   │   ├── mcp/                  # AI Agent / MCP 协议端点与令牌管理
│   │   └── erp/                  # ERP 业务大模块（bill / mdm / inv / pur / sal / mfg / qms，各子域独立 api/model/internal/types/sql）
│   ├── pkg/
│   │   ├── appkit/               # 底座内核与通用能力（boot/auth/authz/pgdb/tenant/ext/impexp 等）
│   │   └── erpkit/               # ERP 纯函数库（billtype/docstate/money/pricing/uom/mask 等）
│   └── scripts/
│       ├── migrate_super_admin.sql # 存量库角色升级：新增 admin/super_admin 并降级 demo_admin
│       ├── remove_tenant.sql     # 存量多租户库迁移为单体无租户模式的 SQL 脚本
│       └── demo_seed/            # 演示环境基础资料种子（01~03）、业务清理脚本与演示图片
└── web/
    └── src/
        ├── modules/              # 前端模块（与后端模块一一对应，统一使用 api/ 目录聚合导出）
        ├── kit/                  # 通用列表布局、列配置、页面引导组件
        ├── erp-kit/              # ERP 单据页组件、导入导出弹窗与价税计算（utils/pricing.ts）
        ├── kernel/ layout/       # 底座（禁止直接修改）
        └── overrides/            # 二开覆盖入口（站点标题、首页、布局等）
```

## 3. 功能模块

### 3.1 平台与通用底座

| 模块 | 文档 | 主要能力 |
|---|---|---|
| `core` | [`core/README.md`](server/modules/core/README.md) | 登录（图形验证码、失败锁定）、JWT 轮换、用户/角色（菜单 + 5 档数据权限）/菜单/部门/字典/参数、登录与操作日志、在线用户、通知公告（[`internal/notice`](server/modules/core/internal/notice/README.md)） |
| `tenant`（未启用） | [`tenant/README.md`](server/modules/tenant/README.md) | 可选多租户模块（当前已从 `registry.go` 移除，以单体无租户模式运行） |
| `platform` | [`platform/README.md`](server/modules/platform/README.md) | 平台能力聚合模块：[`file`](server/modules/platform/file/README.md)（local/S3 附件与缩略图、临时文件清理）、[`impexp`](server/modules/platform/impexp/README.md)（Excel 模板/分组解析/两阶段导入/异步导出）、[`message`](server/modules/platform/message/README.md)（可拆卸：站内信、企微/钉钉/飞书/SMTP 渠道、场景路由与邮箱身份解析）、[`watermark`](server/modules/platform/watermark/README.md)（可拆卸：全局防泄密水印配置与登录态生效下发） |
| `print` | [`print/README.md`](server/modules/print/README.md) | 通用打印中心：可视化模板设计器（`vue-plugin-hiprint`）、普通单据模板（分页/表头重复/金额大写）、套打（扫描底图/打印隐藏/两级毫米偏移校准/十字校准页）、热敏标签（条码/二维码/多排联打/按数量拆标）、静默打印适配与打印审计日志 |
| `workflow` | [`workflow/README.md`](server/modules/workflow/README.md) | 树形工作流 V3 审批引擎：飞书式结构化节点树、表单与公式引擎、多维审批人解析、或签/会签/依次审批、退回/加签/转办/抄送/代理、AI JSON 导入、模拟试跑、**同事务同步业务回调 `BizHandler`** |
| `scheduler` | [`scheduler/README.md`](server/modules/scheduler/README.md) | 5 段 Cron 定时任务、PG Advisory Lock 多实例防重、租户级与平台级任务、超时控制、手动触发与执行日志 |
| `mcp` | [`mcp/README.md`](server/modules/mcp/README.md) | `POST /mcp` Streamable HTTP 端点、PAT 令牌、敏感级别上限（`S0/S1/S2`）、权限收窄、限流与审计；各业务模块注册只读查询与写草稿工具 |

### 3.2 ERP 业务大模块 `erp`

详见 [`server/modules/erp/README.md`](server/modules/erp/README.md)（前端 `web/src/modules/erp/`，对外保持 `/api/v1/{bill,mdm,inv,pur,sal,mfg,qms}` 路由前缀、独立表前缀与权限码，支持 `WithoutMfg()` / `WithoutQMS()` 按需裁剪）

| 子域 | 文档 | 主要能力 |
|---|---|---|
| `bill` 单据中台 | [`bill/README.md`](server/modules/erp/bill/README.md) | 编码规则、转换规则、业务参数、`bill_link` 行级追溯、统一生命周期与操作日志、票据与合同台账、供应链驾驶舱、每日对账（I1~I10）、AI 草稿箱 |
| `mdm` 基础资料 | [`mdm/README.md`](server/modules/erp/mdm/README.md) | 物料分类/单位/税率/币种/结算条件、物料主档（规格型号/多单位/多图）、多版本 BOM 与脑图、供应商/客户、仓库/库位与 L4 仓权、导入导出与精简分页选项 |
| `inv` 库存 | [`inv/README.md`](server/modules/erp/inv/README.md) | 唯一库存写核心（过账/冲销/预留/释放/可用量/移动加权平均成本/10w+ 序列号池 `inv_bill_serial`）、期初/其他出入库/领用申请/调拨、盘点与冻结、6 类库存预警、收发存汇总 |
| `pur` 采购 | [`pur/README.md`](server/modules/erp/pur/README.md) | 采购价目与变更、采购申请、询比价定标、采购订单与变更、采购收料/入库（超收容差/序列号池/IQC 质检守卫）/退料、采购发运、批量拆合单下推、采购分析与导入导出 |
| `sal` 销售 | [`sal/README.md`](server/modules/erp/sal/README.md) | 销售价目与变更、4 级取价、销售报价、销售订单（`DataScope` 隔离、毛利红线、预估成本快照与自动锁库）、订单变更、单张/批量下推出库、销售发运、销售退货、销售分析与导入导出 |
| `mfg` 生产 | [`mfg/README.md`](server/modules/erp/mfg/README.md) | 生产订单（BOM 展开、下达预扣、替代料替换、工单结案成本核算）、订单变更、缺料补料、生产领料/退料/完工入库（含领料匹配校验与序列号池）、工单下推 MES |
| `qms` 质量管理 | [`qms/README.md`](server/modules/erp/qms/README.md) | GB/T 2828.1 IQC 来料检验单（逐样本实测/SN 校验/Excel 回填）、采购入库质检守卫、AQL 计算器与转移策略、检验项模板与导入 |

### 3.6 数据一致性与安全红线

- 库存变动只能经 `inv` 过账接口产生不可变流水，业务模块禁止直写库存表
- 上下游数量经 `bill_link` 反写，禁止手工修改 `linked_qty / executed_qty / exec_status`
- 价税计算统一走 `server/pkg/erpkit/pricing` 与前端 `web/src/erp-kit/utils/pricing.ts`，金额/数量使用 `decimal`，禁止 `float`
- 含价格/成本/毛利/伙伴联系方式的响应与 MCP 输出统一经 `server/pkg/erpkit/mask` 脱敏（字段级权限码 `erp:field:*`）
- 跨模块下拉选项一律通过业务模块聚合只读 options 接口拉取，禁止前端直接跨模块调受权限保护的列表接口
- 主键为应用侧生成的 UUIDv7；软删除表唯一索引带 `WHERE deleted_at IS NULL`

## 4. 快速开始

### 4.1 环境要求

- Go 1.24+
- PostgreSQL（建议 14+）
- Node.js + pnpm
- Redis（可选，`deploy: single` 且 `redis.addr` 为空时使用进程内实现）

### 4.2 后端配置与初始化

```powershell
cd server
# 1. 复制配置并按本机环境修改 database.dsn 等
copy config\config.example.yaml config\config.yaml

# 2. 初始化全部模块表结构与系统种子（单体无租户模式）
#    依次执行各模块 sql/schema.sql → sql/seed.sql
go run ./cmd/dbinit -mode init
# 若是从旧的多租户库迁移为单体模式，请先备份数据库并人工执行：
# psql "$DB_DSN" -f scripts/remove_tenant.sql

# 3. 只读自检（表/列/权限码/租户一致性）
go run ./cmd/server --check

# 3.1（可选）输出模块、扩展点与配置段只读 JSON 快照（敏感项已脱敏）
go run ./cmd/server --dump

# 4. 启动后端
go run ./cmd/server
```

> 端口提示：`config.example.yaml` 中 `server.addr` 为 `:8080`，而前端 `web/vite.config.ts` 的开发代理目标为 `http://127.0.0.1:8070`。本地联调请将 `server/config/config.yaml` 的 `server.addr` 设为 `:8070`（或修改 Vite 代理目标），保持两端一致。

### 4.3 前端启动

```powershell
cd web
pnpm install
pnpm dev        # http://localhost:5173
```

### 4.4 登录与默认账号

- **单体登录入口**（`/login`）：
  - 内置超级管理员 `super_admin` / `Admin@123`（内置最高权限，不可删除、不可修改，首次登录后请立即修改）；
  - 默认普通管理员 `admin` / `Admin@123`（受 RBAC 角色 `admin` 控制，首次登录后请立即修改）。

### 4.5 演示数据与清理

```powershell
cd server
# 1. 初始化全量表结构与模块基础种子（内置角色/账号、菜单/权限/字典/编码规则/业务参数/通用基础档案）
go run ./cmd/dbinit -mode init

# 2. 导入演示基础资料（01~03 SQL）与演示图片，并执行对账校验
.\scripts\demo_seed\seed_all.ps1
# 或：go run ./cmd/dbinit -mode demo-seed

# 3. 仅清理业务单据/库存账实/日志（保留系统配置与 MDM 基础资料）
go run ./cmd/dbinit -mode cleanup-biz

# 4. 仅清理演示图片目录 data/files/demo（演示数据清空仍使用 cleanup-biz）
go run ./cmd/dbinit -mode demo-cleanup
```

`cmd/dbinit` 支持的 `-mode`：`init` | `demo-seed` | `demo-cleanup` | `cleanup-biz` | `reconcile` | `gen-assets`；也可用 `-file <path>` 执行单个 SQL 文件。详见 [`server/scripts/demo_seed/README.md`](server/scripts/demo_seed/README.md)。

## 5. 常用命令

```powershell
# 后端（server/ 下）
go build ./...
go vet ./...
go test ./...
go run ./cmd/server --check

# 前端（web/ 下）
pnpm typecheck
pnpm build
pnpm verify:pricing      # 前后端价税共享向量校验
```

## 6. 数据库约定

- 仅支持 PostgreSQL；**禁止自动建表/自动迁移**，表结构写在模块 `sql/schema.sql`，菜单/权限/字典写在 `sql/seed.sql`，租户隔离在 `sql/tenant.sql` 中调用 `tenant_enable(...)`，均由人工执行（或通过 `cmd/dbinit`）。
- 业务大模块 `erp` 不维护聚合 SQL，各子域脚本独立维护于 `server/modules/erp/{bill,mdm,inv,pur,sal,mfg,qms}/sql/{schema,seed,tenant}.sql`，`cmd/dbinit` 按 `bill → mdm → inv → pur → sal → mfg → qms` 顺序直接执行。
- 业务代码与 SQL 中不得出现 `tenant_id`，隔离由 `tenant` 模块的 GORM 全局回调自动完成；非 HTTP 场景使用 `tenant.Each / With / AsPlatform`。

## 7. 文档索引

| 文档 | 说明 |
|---|---|
| [`AGENTS.md`](AGENTS.md) | 二次开发规范与模块开发检查清单 |
| [`docs/01-架构总览.md`](docs/01-架构总览.md) | 整体架构、模块清单与目录约定 |
| [`docs/02-模块集成规范.md`](docs/02-模块集成规范.md) | 新增/修改模块、扩展点与前端模块规范 |
| [`docs/03-租户隔离设计.md`](docs/03-租户隔离设计.md) | 多租户隔离机制与非 HTTP 场景用法 |
| [`docs/04-基础技术规范.md`](docs/04-基础技术规范.md) | 认证、缓存、权限、数据、接口、日志与前端约定 |
| [`docs/05-AI与MCP接入设计.md`](docs/05-AI与MCP接入设计.md) | AI Agent 与 MCP 协议接入规范 |
| [`server/scripts/migrate_super_admin.sql`](server/scripts/migrate_super_admin.sql) | 存量库升级普通管理员角色、内置超级管理员角色与账号 |
| [`server/scripts/remove_tenant.sql`](server/scripts/remove_tenant.sql) | 存量多租户库迁移为单体无租户模式的 SQL 脚本 |
| [`server/scripts/demo_seed/README.md`](server/scripts/demo_seed/README.md) | 演示账号、物料/BOM 清单、MCP 令牌与初始化/清理手册 |
| 各模块 `README.md` | 见上文第 3 节表格中各模块与子域文档链接 |
