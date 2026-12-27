# 星辰 ERP — 供应链管理系统

基于 `base-admin` 前后端一体化底座构建的轻量供应链 ERP，采用「模块化 + 注册即启用 + 多租户无感 + 单据中台」架构。

当前代码库已实现的业务范围为 **基础资料（`mdm`）+ 供应链（`scm`：`inv` 库存 / `pur` 采购 / `sal` 销售 / `mfg` 生产）+ 质量管理（`qms`：IQC 来料检验）**，配套单据中台、V2 DAG 审批流、导入导出、消息中心与场景路由、防泄密水印、定时任务、附件存储、AI/MCP 接入与供应链驾驶舱。**不包含**独立的计划（MRP）与财务（fin）模块。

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
│   │   ├── workflow/             # V2 DAG 审批流
│   │   ├── scheduler/            # Cron 定时任务调度中心
│   │   ├── mcp/                  # AI Agent / MCP 协议端点与令牌管理
│   │   ├── bill/                 # 单据中台与业务流程编排
│   │   ├── mdm/                  # 基础资料、BOM 与 L4 仓库权限
│   │   ├── scm/                  # 供应链聚合模块（inv / pur / sal / mfg，各子域独立 sql/）
│   │   └── qms/                  # 质量管理（GB/T 2828.1 IQC 来料检验）
│   ├── pkg/
│   │   ├── appkit/               # 底座内核与通用能力（boot/auth/authz/pgdb/tenant/ext/impexp 等）
│   │   └── erpkit/               # ERP 纯函数库（billtype/docstate/money/pricing/uom/mask 等）
│   └── scripts/
│       ├── tenant_seed/          # 租户共有预设初始化函数（新建业务租户通用）
│       └── demo_seed/            # 演示租户 demo_mfg 专属种子、清理脚本与演示图片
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
| `tenant` | [`tenant/README.md`](server/modules/tenant/README.md) | 多租户管理、租户套餐（菜单裁剪）、基于 GORM 全局回调的自动 `tenant_id` 隔离（不依赖 RLS）、租户与平台双登录入口隔离 |
| `platform` | [`platform/README.md`](server/modules/platform/README.md) | 平台能力聚合模块：[`file`](server/modules/platform/file/README.md)（local/S3 附件与缩略图、临时文件清理）、[`impexp`](server/modules/platform/impexp/README.md)（Excel 模板/分组解析/两阶段导入/异步导出）、[`message`](server/modules/platform/message/README.md)（可拆卸：站内信、企微/钉钉/飞书/SMTP 渠道、场景路由与邮箱身份解析）、[`watermark`](server/modules/platform/watermark/README.md)（可拆卸：全局防泄密水印配置与登录态生效下发） |
| `workflow` | [`workflow/README.md`](server/modules/workflow/README.md) | V2 DAG 审批流：6 类节点、6 类审批人解析、或签/会签/比例会签/依次审批、退回/加签/转办/抄送/代理、流程导入导出、模拟试跑、**同事务同步业务回调 `BizHandler`** |
| `scheduler` | [`scheduler/README.md`](server/modules/scheduler/README.md) | 5 段 Cron 定时任务、PG Advisory Lock 多实例防重、租户级与平台级任务、超时控制、手动触发与执行日志 |
| `mcp` | [`mcp/README.md`](server/modules/mcp/README.md) | `POST /mcp` Streamable HTTP 端点、PAT 令牌、敏感级别上限（`S0/S1/S2`）、权限收窄、限流与审计；各业务模块注册只读查询与写草稿工具 |

### 3.2 单据中台 `bill`

详见 [`server/modules/bill/README.md`](server/modules/bill/README.md)（前端 `web/src/modules/bill`）

- 单据编码规则、4 条受控采购转换规则、业务参数中心
- 行级关系 `bill_link`（BOTP）：上下游反写 `linked_qty / executed_qty / exec_status`、批量下推、物料/单位一致性与容差校验、全链路追溯与速览（`/api/v1/bill/trace`、`/trace/detail`）
- 统一单据生命周期：提交审批、直审、反审核、关闭/反关闭、审批流同事务同步回调、单据操作日志
- 票据与合同台账（`bill_voucher` / `bill_voucher_ref`，支持占号待补传、一证多单、完结单据只读锁控与宽限期）
- 供应链驾驶舱（默认首页，`/api/v1/bill/dashboard`）、每日对账（`/api/v1/bill/reconcile`，不变式 I1~I10）、AI 草稿箱（`/api/v1/bill/ai-drafts`，人工确认/作废）

### 3.3 基础资料 `mdm`

详见 [`server/modules/mdm/README.md`](server/modules/mdm/README.md)（前端 `web/src/modules/mdm`）

- 物料分类、计量单位、税率、币种、结算条件
- 物料主档（规格与型号独立列与检索、多单位换算、多图封面、入库开关 `need_stock`、质检开关 `need_inspect`、追踪/效期/参考价）
- BOM：多版本与审批生命周期、按子件行挂接多候选替代料、图纸画廊、DFS 防环、单/多层展开、反查、脑图跨 BOM 移动子件与多 BOM 矩阵对比
- 供应商/客户（多联系人与地址）、仓库/库位、L4 角色仓库数据权限、跨模块引用检查守卫与精简只读选项聚合
- 导入导出 Provider（7 个）：`mdm.{item,category,unit,supplier,customer,warehouse,bom}`

### 3.4 供应链 `scm`

详见 [`server/modules/scm/README.md`](server/modules/scm/README.md)（后端聚合 `inv / pur / sal / mfg` 四子域，前端 `web/src/modules/scm/`，对外保持 `/api/v1/{inv,pur,sal,mfg}` 路由前缀、独立表前缀与权限码）

| 子域 | 文档 | 主要能力 |
|---|---|---|
| `inv` 库存 | [`inv/README.md`](server/modules/scm/inv/README.md) | 唯一库存写核心（过账/冲销/预留/释放/可用量/移动加权平均成本/10w+ 序列号池 `inv_bill_serial`）、期初/其他出入库/一步与两步调拨、6 类盘点与冻结、6 类库存预警（每日巡检 + 实时增量队列 + 消息场景推送）、收发存汇总、全租户每日对账调度 |
| `pur` 采购 | [`pur/README.md`](server/modules/scm/pur/README.md) | 采购价目表与价目变更单、采购申请、询价（发布后可增补/移出供应商）/报价/货比三家比价定标、采购订单与变更单、采购收料单（区分需入库/非入库物料并统一承接零散采购）、采购入库（超收容差/批次效期序列号池/IQC 质检守卫）/退料、采购发运（归并至物流管理）、批量拆合单下推、采购分析与导入导出 |
| `sal` 销售 | [`sal/README.md`](server/modules/scm/sal/README.md) | 销售价目表与价目变更单（底价红线）、4 级取价、销售报价、销售订单（`DataScope` 隔离、毛利红线监控、审核固化预估成本/毛利快照与自动锁库）、订单变更单、单张/批量下推出库、销售发运（归并至物流管理）、销售退货、销售分析与导入导出 |
| `mfg` 生产 | [`mfg/README.md`](server/modules/scm/mfg/README.md) | 生产订单（BOM 展开、审批生命周期、下达预扣 `partial/strict` 与反下达、齐套领料建议、替代料一键替换、工单结案成本核算）、订单变更单、用料缺料人工补料（支持单工单合并生成采购申请或下级生产订单）、生产领料/退料/完工入库（含领料匹配校验、反审核守卫与序列号池） |

### 3.5 质量管理 `qms`

详见 [`server/modules/qms/README.md`](server/modules/qms/README.md)（前端 `web/src/modules/qms`）

- 基于 **GB/T 2828.1-2012（ISO 2859-1）** 的 IQC 来料检验单（支持关联采购入库单、逐样本实测录入、按需开启样本序列号 SN 校验、结果 Excel 模板下载与回填导入）
- 采购入库质检闭环守卫：采购入库审核时强制校验所有待检物料（`need_inspect = true`）均已取得合格/免检/特采 IQC 检验结论
- GB/T 2828.1 AQL 抽样计算器与标准表、免检/加严/放宽自动转移策略、按物料编码维护的 IQC 检验项模板与导入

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

# 2. 初始化全部模块表结构、多租户隔离、系统种子与租户共有预设函数
#    依次执行各模块 sql/schema.sql → sql/tenant.sql → sql/seed.sql → scripts/tenant_seed/seed_tenant_common.sql
go run ./cmd/dbinit -mode init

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

### 4.4 登录与演示账号

- **租户登录入口**（`/login`）：仅用于普通业务租户登录，不展示也不允许登录平台租户。演示租户 `demo_mfg`（星辰智能制造有限公司），统一初始密码 `Admin@123`：

| 账号 | 角色 | 说明 |
|---|---|---|
| `demo_admin` | 租户管理员 | 全模块全权限 |
| `pur_buyer` | 采购专员 | 采购申请/询价/订单制单（收发分离，无定标/关闭/入库制单权） |
| `pur_mgr` | 采购经理 | 采购定标/审批/反审/关闭与凭证强删 |
| `sal_rep` | 销售专员 | 仅本人数据权限，销售报价/订单制单与客户维护 |
| `sal_mgr` | 销售经理 | 本部门及以下数据权限，销售价目/审批/关闭/分析 |
| `wh_keeper` | 仓管员 | 仅成品仓 `WH-FG` 权限，价/成本/毛利全量脱敏 |
| `wh_mgr` | 仓库主管 | 全仓权限，承接订单下推收料/入库/退料/出库/发运审核过账 |
| `mfg_lead` | 生产主管 | BOM、生产工单、替代料、领退料与完工入库 |
| `staff` | 普通员工 | 仅基础权限，用于验证首页/审批中心/站内信零 403 报警 |

- **平台管理登录入口**（`/platform/auth/login`）：独立后台管理入口，与租户登录页无互相跳转链接；默认平台管理员 `admin` / `Admin@123`（首次登录后请立即修改）。

### 4.5 租户预设、演示数据与清理

```powershell
cd server
# 1. 导入演示租户基础资料（01~03 SQL）与演示图片
.\scripts\demo_seed\seed_all.ps1
# 或：go run ./cmd/dbinit -mode demo-seed

# 2.（可选）为新建业务租户一键补齐共有预设（编码/转换规则/业务参数/常用基础档案）
# psql "$DB_DSN" -c "SELECT erp_seed_tenant_common_by_code('test_tenant');"

# 3. 仅清理业务单据/库存账实/日志（保留系统配置与 MDM 基础资料）
go run ./cmd/dbinit -mode cleanup-biz

# 4. 彻底移除演示租户数据与演示图片（零残留）
.\scripts\demo_seed\cleanup_demo_tenant.ps1
```

`cmd/dbinit` 支持的 `-mode`：`init` | `demo-seed` | `demo-cleanup` | `cleanup-biz` | `reconcile` | `gen-assets`；也可用 `-file <path>` 执行单个 SQL 文件。详见 [`server/scripts/tenant_seed/README.md`](server/scripts/tenant_seed/README.md) 与 [`server/scripts/demo_seed/README.md`](server/scripts/demo_seed/README.md)。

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
- 供应链模块 `scm` 不维护聚合 SQL，各子域脚本独立维护于 `server/modules/scm/{inv,pur,sal,mfg}/sql/{schema,seed,tenant}.sql`，`cmd/dbinit` 按 `inv → pur → sal → mfg` 顺序直接执行。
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
| [`server/scripts/tenant_seed/README.md`](server/scripts/tenant_seed/README.md) | 租户共有预设种子与新租户初始化手册 |
| [`server/scripts/demo_seed/README.md`](server/scripts/demo_seed/README.md) | 演示租户账号、物料/BOM 清单、MCP 令牌与清理手册 |
| 各模块 `README.md` | 见上文第 3 节表格中各模块与子域文档链接 |
