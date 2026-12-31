# `print` 打印中心模块

通用打印中心一级模块（`server/modules/print` + `web/src/modules/print`），统一支持：
- **可视化模板设计器**：基于 `vue-plugin-hiprint` 的毫米（mm）级画布，自动加载业务 Provider 字段树与动态明细表，支持一键套用推荐布局与 JSON 导入导出。
- **普通单据模板打印**：标准 A4 / A5 / 241 等分纸单据，支持页眉页脚、动态明细表自动分页与重复表头、人民币大写金额（`api.ToChineseUpper`）、防重复打单提醒与打印审计日志。
- **套打（预印纸 / 针式联单）**：通过 `platform/file` 上传实物扫描底图铺底，设计态可调透明度与显隐，打印态自动隐藏底图；支持「模板级 + 本机级」两级毫米偏移校准及十字校准测试页。
- **热敏标签 / 条形码 / 二维码**：支持自定义毫米尺寸（40×30 / 60×40 / 80×50 / 100×150 等）、多排联打拼版（列数/列间距/边距）、Code128 一维码、QR Code 二维码，以及按总数量/每箱规格自动拆标（注入 `packQty` / `packSeq` / `batchNo`）。
- **双模式输出**：默认零安装浏览器打印 / 导出 PDF；检测到本机运行 `electron-hiprint` 静默打印助手（`http://localhost:17521`）时自动解锁静默直打与按模板记忆物理打印机。

## 装配与移除（类似审批的内核扩展点模式）

在 `server/modules/registry.go` 中直接加入 `printmod.New(...)` 即启用，**无需向任何业务模块透传 Registry**（与 `workflow` 的 `k.Ext.ApprovalGateway` 完全对称）：

```go
printmod.New(platformMod.FileAPI()),
```

- `print` 模块在 `Setup(k)` 中自动将打印注册中心挂载到内核扩展点 `k.Ext.PrintGateway`（底座扩展点位于 `server/pkg/appkit/ext/contracts.go`，通用增强可同步回馈 `base-admin`），并向 `k.Ext.Capability` 声明 `print.enabled = true`。
- 移除方式：从 `registry.go` 删除 `printmod.New(...)` 即可，业务模块与前端表单页均零侵入、自动隐藏打印操作。

## 业务注册与列表操作自动带出打印

1. **后端注册**：业务模块在 `Setup(k)` 中实现 `print/api.Provider`，调用 `printapi.RegisterProvider(k.Ext.PrintGateway.Get(), provider)` 完成零耦合注册（未装配 `print` 模块时安全返回 `false`）。
2. **前端自动带出**：
   - 前端提供全局打印注册感知能力 `usePrintRegistry()`（从 `/system/capabilities` 与 `GET /print/biz-types` 单例缓存已注册的业务类型，未启用 `print` 模块时零请求降级）与全局单例弹窗触发器 `openPrintDialog()`。
   - 列表行操作组件 `<TableRowActions>` 已内置自动打印能力：只需传入 `biz-type` 与 `:biz-id="row.id"`，当且仅当后端已装配 `print` 模块、注册了该业务类型的打印 Provider、**当前租户存在至少 1 个启用状态的可用打印模板**且用户具备对应 `RequiredPerm` 读权限时，行「操作」列自动带出「打印」选项并拉起全局单例 `<PrintDialog>`；**未注册或没有可用打印模板时不显示打印**；编辑/查看页（`<DocFormPage>`）不额外新增打印按钮。
   - 未配置打印模板时，打印弹窗提供快捷跳转至「打印中心 -> 打印模板」引导创建。
   - 标签类特殊列表页（如物料标签打印）可调用 `usePrintRegistry().canPrint('mdm.item_label')` 控制按钮显隐。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/print/sql/schema.sql   # print_template / print_log
psql "$DB_DSN" -f server/modules/print/sql/seed.sql     # 菜单、按钮权限与业务字典（幂等可重复执行）
# 启用 tenant 模块时执行：
psql "$DB_DSN" -f server/modules/print/sql/tenant.sql   # tenant_enable 与租户唯一索引
```

## 已接入的业务 Provider（共 32 类）

| 所属子域 | 已注册 `bizType` | 支持模板类型 | 权限与安全 |
|---|---|---|---|
| `erp/pur`（11 类） | `pur.requisition`、`pur.price_list`、`pur.price_change`、`pur.rfq`、`pur.quote`、`pur.order`、`pur.order_change`、`pur.receive`、`pur.receipt`、`pur.return`、`pur.shipment` | `doc` / `overlay` | 校验各单据 `:list` 权限，经 `DataScope` + `erpkit/mask` 脱敏 |
| `erp/sal`（9 类） | `sal.price_list`、`sal.price_change`、`sal.quotation`、`sal.order`、`sal.order_change`、`sal.outbound`、`sal.return`、`sal.shipment`、`sal.statement`（客户对账单） | `doc` / `overlay` | 校验各单据 `:list` / `sal:analytics:view` 权限，经 `DataScope` + `erpkit/mask` 脱敏 |
| `erp/inv`（5 类） | `inv.init`、`inv.other_in`、`inv.other_out`、`inv.transfer`、`inv.requisition` | `doc` / `overlay` | 校验各单据 `:list` 权限，经 `DataScope` + `erpkit/mask` 脱敏 |
| `erp/mfg`（5 类） | `mfg.order`、`mfg.order_change`、`mfg.pick`、`mfg.receipt`、`mfg.return` | `doc` / `overlay` | 校验各单据 `:list` 权限，经 `DataScope` + `erpkit/mask` 脱敏 |
| `erp/mdm`（2 类） | `mdm.item_label`、`mdm.location_label` | `label` / `doc` | 校验 `mdm:item:list` / `mdm:warehouse:list`，支持按数量拆标 |

新增业务打印只需在对应模块实现 `print/api.Provider` 并在 `Setup(k)` 中调用 `printapi.RegisterProvider(k.Ext.PrintGateway.Get(), provider)` 注册；已接入 `<TableRowActions biz-type="..." :biz-id="row.id">` 的列表页无需任何前端改动即可在「操作」中自动带出打印（未注册则不显示）。
