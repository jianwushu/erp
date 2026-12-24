# 星辰 ERP — 供应链管理系统

基于 `base-admin` 前后端一体化底座构建的轻量供应链 ERP，采用「模块化 + 注册即启用 + 多租户无感 + 单据中台」架构。

当前代码库已实现的业务范围为 **基础资料（mdm）+ 库存（inv）+ 采购（pur）+ 销售（sal）+ 生产（mfg）**，配套单据中台、DAG 审批流、导入导出、消息预警、定时任务、附件、AI/MCP 接入与供应链驾驶舱。**不包含**独立的计划（MRP）与财务（fin）模块。

## 1. 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.24、Gin、GORM、PostgreSQL（唯一支持数据库）、Redis（可选，单机部署可留空用进程内缓存）、`shopspring/decimal` |
| 前端 | Vue 3、TypeScript、Vite 6、Element Plus、Pinia、Vue Router、Tailwind CSS 4、decimal.js |
| 协议 | REST `/api/v1/*`；MCP Streamable HTTP `POST /mcp`；OpenAPI `/openapi.json` 与 `/docs`（开发模式） |

## 2. 目录结构

```text
erp/
├── AGENTS.md                     # 二次开发规范（AI 必读）
├── docs/                         # 使用手册与需求变更文档
├── server/
│   ├── cmd/server/               # 服务入口（支持 --check 只读自检、--dump 装配清单）
│   ├── cmd/dbinit/               # 数据库初始化 / 演示数据 / 清理 / 对账工具
│   ├── config/config.example.yaml
│   ├── modules/
│   │   ├── registry.go           # 唯一模块装配清单（注册即启用）
│   │   ├── core/ tenant/         # 系统管理（含通知公告）、多租户
│   │   ├── workflow/             # V2 DAG 审批流
│   │   ├── platform/             # 通用附件 file / 消息通知 message / 导入导出 impexp
│   │   ├── scheduler/ mcp/
│   │   ├── bill/                 # 单据中台与业务流程编排
│   │   ├── mdm/                  # 基础资料与 BOM
│   │   └── scm/                  # 供应链模块（inv / pur / sal / mfg + 合并 sql/）
│   ├── pkg/
│   │   ├── appkit/               # 底座内核与通用能力（boot/auth/authz/pgdb/tenant/ext/impexp 等）
│   │   └── erpkit/               # ERP 纯函数库（billtype/docstate/money/pricing/uom/mask 等）
│   └── scripts/demo_seed/        # 演示租户种子、清理脚本与演示图片
└── web/
    └── src/
        ├── modules/              # 前端模块（与后端模块一一对应）
        ├── erp-kit/              # 前端公共组件与价税计算
        ├── kernel/ layout/       # 底座（禁止直接修改）
        └── overrides/            # 二开覆盖入口（站点标题、首页、布局等）
```

## 3. 功能模块

### 3.1 平台与通用能力

| 模块 | 路径 | 主要能力 |
|---|---|---|
| `core` | `server/modules/core` | 登录（图形验证码、失败锁定）、JWT 刷新、用户/角色（菜单权限 + 5 档数据权限）/菜单/部门/字典/参数、登录与操作日志、在线用户、通知公告（`internal/notice`，原 notice 模块并入） |
| `tenant` | `server/modules/tenant` | 多租户管理、租户套餐（菜单裁剪）、基于 GORM 回调的自动 `tenant_id` 隔离、租户编码/域名登录 |
| `platform` | `server/modules/platform` | 平台通用能力，按子域分包：`file` 本地/S3 附件存储与临时附件清理；`message` 站内消息收件箱与外部推送渠道（企业微信/钉钉/飞书/SMTP）；`impexp` Excel 模板、主子表分组解析、两阶段导入（预检→确认）、超阈值异步任务、敏感列权限剔除（业务页内嵌 `ImpExpDialog` 使用） |
| `workflow` | `server/modules/workflow` | V2 DAG 审批流：6 类节点、6 类审批人解析、或签/会签/比例会签/依次审批、退回/加签/转办/抄送/代理、可视化设计器与模拟试跑、**同事务同步业务回调 `BizHandler`** |
| `scheduler` | `server/modules/scheduler` | Cron 定时任务、PG Advisory Lock 多实例防重、启停/手动触发/执行日志 |
| `mcp` | `server/modules/mcp` | `POST /mcp` 协议端点、PAT 令牌、敏感上限（S0/S1/S2）、权限收窄、限流与审计；各业务模块注册只读查询与草稿工具 |

### 3.2 单据中台 `bill`

`server/modules/bill` / `web/src/modules/bill`

- 单据编码规则、单据转换规则、业务参数中心、会计期间与关账
- 行级关系 `bill_link`：上下游反写 `linked_qty / executed_qty / exec_status`、超额校验、全链路追溯（`/api/v1/bill/trace`）
- 统一单据生命周期：提交审批、直审、反审核、审批流同步回调、单据操作日志
- 可靠事件 Outbox（`bill.outbox.dispatch` 每分钟补偿）
- 供应链驾驶舱（默认首页，`/api/v1/bill/dashboard`）
- 每日对账（`/api/v1/bill/reconcile`、`reconcile/run`，不变式检查 I1~I10）
- AI 草稿箱（`/api/v1/bill/ai-drafts`，人工确认/作废，MCP 不可自我确认）

### 3.3 基础资料 `mdm`

`server/modules/mdm` / `web/src/modules/mdm`

- 物料分类、计量单位、税率、币种、结算条件
- 物料主档（多单位换算、多图、追踪方式/补货方式/参考价）
- BOM：多版本、替代料（按 BOM 子件行挂接、多候选优先级）、图纸、DFS 防环、单/多层展开、反查、多 BOM 并排与矩阵差异对比
- 供应商/客户（多联系人与地址）、仓库/库位
- L4 角色仓库数据权限
- 导入导出 Provider：`mdm.item / category / unit / supplier / customer / warehouse / bom`

### 3.4 供应链 `scm`

后端 `server/modules/scm/`（根模块聚合 `inv / pur / sal / mfg` 四个子域），前端 `web/src/modules/scm/`，对外仍沿用 `/api/v1/{inv,pur,sal,mfg}` 路由前缀与各自表前缀、权限码。

| 子域 | 主要能力 |
|---|---|
| `inv` 库存 | 核心引擎（过账/冲销/预留/释放/可用量/供需注册、移动加权平均成本）、期初/其他出入库、一步与两步调拨、6 类盘点（盲盘/冻结/复盘/盘盈盘亏）、6 类预警与每日巡检、供需推演、收发存汇总、月结关账 |
| `pur` 采购 | 采购价目表（供应商专属/通用）、价目变更单、采购申请、询价/报价、货比三家比价定标（拆单生成订单）、采购订单与变更单、采购入库（超收容差/批次效期序列号/库存过账）、采购退料、采购任务动态预览（`POST /api/v1/pur/preview`）、导入导出 |
| `sal` 销售 | 销售价目表、报价单、销售订单（信用控制、审核锁库、预估成本毛利快照）、订单变更单、销售出库（核销锁库）、发运签收、销售退货、销售任务动态预览（`POST /api/v1/sal/preview`）、导入导出；提交/直审/反审核统一接入 `bill` 生命周期 |
| `mfg` 生产 | 生产订单（BOM 展开、提交审批、审核自动下达预扣 `partial/strict`）、替代料检测与一键替换、缺料补料（生成采购申请/下级生产订单，支持工单内合并申请）、生产领料/退料/完工入库、工单结案成本核算与差异记录、生产任务预览（`POST /api/v1/mfg/preview`）、下推建单与反审核守卫 |

### 3.5 数据一致性与安全

- 库存变动只能经 `inv` 过账接口产生不可变流水，业务模块禁止直写库存表
- 上下游数量经 `bill_link` 反写，禁止手工修改 `linked_qty / executed_qty / exec_status`
- 价税计算统一走 `server/pkg/erpkit/pricing` 与前端 `web/src/erp-kit/pricing.ts`，金额/数量用 decimal，禁止 float
- 含价格/成本/毛利/伙伴联系方式的响应与 MCP 输出统一经 `server/pkg/erpkit/mask` 脱敏
- 字段级权限码 `erp:field:*`（采购价、销售价、库存成本、毛利、伙伴联系方式等）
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

# 2. 初始化全部模块表结构、多租户隔离与基础种子
#    依次执行各模块 sql/schema.sql → sql/tenant.sql → sql/seed.sql
go run ./cmd/dbinit -mode init

# 3. 只读自检（表/列/权限码/租户一致性）
go run ./cmd/server --check

# 3.1 输出模块、扩展点与配置段清单（JSON，只读，敏感配置已脱敏）
go run ./cmd/server --dump

# 4. 启动后端
go run ./cmd/server
```

> 端口提示：`config.example.yaml` 中 `server.addr` 为 `:8080`，而前端 `web/vite.config.ts` 的开发代理目标为 `http://127.0.0.1:8070`。本地联调请把 `server/config/config.yaml` 的 `server.addr` 设为 `:8070`（或修改 Vite 代理目标），保持两端一致。

### 4.3 前端启动

```powershell
cd web
pnpm install
pnpm dev        # http://localhost:5173
```

### 4.4 登录

- **租户登录入口**（`/login`）：仅用于普通业务租户登录，不展示也不允许登录平台租户；演示租户 `demo_mfg`（星辰智能制造有限公司），账号统一密码 `Admin@123`：

| 账号 | 角色 | 说明 |
|---|---|---|
| `demo_admin` | 租户管理员 | 全模块全权限 |
| `pur_buyer` | 采购专员 | 采购申请/订单/入库/退料 |
| `pur_mgr` | 采购经理 | 采购审批、供应商 360 |
| `sal_rep` | 销售专员 | 销售报价/订单/出库/退货 |
| `sal_mgr` | 销售经理 | 销售审批、信用/毛利校验 |
| `wh_keeper` | 仓管员 | 仅成品仓权限，无价格/成本权限 |
| `mfg_lead` | 生产主管 | BOM、生产工单、领退料、完工入库 |

- **平台管理登录入口**（`/platform/auth/login`）：独立后台管理入口，与租户登录页无互相跳转链接；默认管理员 `admin` / `Admin@123`（首次登录后请立即修改）。

### 4.5 演示数据与清理

```powershell
cd server
# 导入演示租户基础资料（01~03 SQL）与演示图片，并执行对账校验
.\scripts\demo_seed\seed_all.ps1
# 或：go run ./cmd/dbinit -mode demo-seed

# 仅清理业务单据/库存账实/日志（保留配置与基础资料）
go run ./cmd/dbinit -mode cleanup-biz

# 彻底移除演示租户数据与演示图片
.\scripts\demo_seed\cleanup_demo_tenant.ps1
```

`dbinit` 支持的 `-mode`：`init` | `demo-seed` | `demo-cleanup` | `cleanup-biz` | `reconcile` | `gen-assets`；也可用 `-file <path>` 执行单个 SQL 文件。演示账号、物料/BOM 清单与 MCP 演示令牌详见 [`server/scripts/demo_seed/README.md`](server/scripts/demo_seed/README.md)。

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
- 供应链模块 `scm` 不再维护聚合 SQL，各子域脚本独立维护于 `server/modules/scm/{inv,pur,sal,mfg}/sql/{schema,seed,tenant}.sql`，`cmd/dbinit` 按子域顺序直接执行。
- 业务代码与 SQL 中不得出现 `tenant_id`，隔离由 GORM 回调自动完成；非 HTTP 场景使用 `tenant.Each / With / AsPlatform`。

## 7. 文档索引

| 文档 | 说明 |
|---|---|
| [`AGENTS.md`](AGENTS.md) | 二次开发规范与模块开发检查清单 |
| [`docs/ERP使用手册/README.md`](docs/ERP使用手册/README.md) | 操作手册（登录、业务模块、管理与通用操作） |
| [`docs/需求变更/`](docs/需求变更) | 采购/销售流程简版需求描述 |
| `server/modules/*/README.md`、`server/modules/scm/*/README.md` | 各模块职责、人工执行 SQL、业务参数与接口说明 |
| [`server/scripts/demo_seed/README.md`](server/scripts/demo_seed/README.md) | 演示租户账号、种子数据与清理手册 |

> `docs/` 下的使用手册与需求文档编写时间较早，部分内容可能滞后于当前实现；模块能力、接口与参数以代码及各模块 `README.md` 为准。
