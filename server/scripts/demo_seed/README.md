# ERP 演示租户基础资料种子与清理手册

## 1. 演示租户信息

- **租户 ID**：`00000000-0000-7000-8000-000000000099`
- **租户编码**：`demo_mfg`
- **租户名称**：`星辰智能制造有限公司`
- **数据范围**：
  - 租户共有预设（`sys_config`、`bill_code_rule`、`bill_convert_rule`、`bill_param`、常用 `mdm_unit` / `mdm_tax_rate` / `mdm_currency` / `mdm_payment_term`）由 [`scripts/tenant_seed/seed_tenant_common.sql`](../tenant_seed/seed_tenant_common.sql) 从系统预设种子自动复制，**任何新建业务租户均可复用**；
  - 本目录仅存放 `demo_mfg` 专属的**组织权限、定制超收容差与审批流定义、精简物料/伙伴/仓库与 BOM 替代料**（不预置业务单据与库存流水），方便从零开展采购/销售/库存/生产全流程与替代料切换测试。
- **隔离说明**：与平台内置租户（`00000000-0000-7000-8000-000000000001`）完全隔离；所有记录均可由 `cleanup_demo_tenant.sql` 一键安全清除且零残留。

## 2. 预设演示账号（统一初始密码：`Admin@123`）

登录时选择或输入租户编码 **`demo_mfg`**（平台管理员账号仍为租户 `platform` / `admin` / `Admin@123`）：

| 用户名 | 姓名与角色组合（多角色叠加） | 数据权限 (L3) | 仓库权限 (L4) | 敏感字段权限 (L5) | 推荐测试场景 |
|---|---|---|---|---|---|
| `demo_admin` | 张明（`super_admin`） | 全部 | 全仓 | 全量可见 | 系统配置、附件管理（仅管理员）、图纸/凭证强删、审批定义、每日对账 |
| `pur_buyer` | 李静（`user` + `pur_buyer`） | 全部（承接全司请购） | 全仓 | 采购价 + 预估金额 + 伙伴联系 | 采购申请/询价/订单制单（收发分离，无定标/关闭/收料入库制单权） |
| `pur_mgr` | 王磊（`user` + `pur_manager`） | 全部 | 全仓 | 采购价 + 库存成本 + 伙伴联系 | 采购定标/审批/反审/关闭与凭证强删 |
| `sal_rep` | 陈晨（`user` + `sal_rep`） | **仅本人** | 全仓 | 销售价 + 伙伴联系（无成本/毛利） | 销售报价/订单制单与客户维护（验证 L3 仅本人隔离，无价目变更/关闭/出库下推权） |
| `sal_mgr` | 赵敏（`user` + `sal_manager`） | **本部门及以下** | 全仓 | 销售价 + 库存成本 + 毛利 + 伙伴联系 | 销售价目/审批/关闭/分析与凭证强删（验证 L3 本部门全览，收发分离无出库退货制单审核权） |
| `wh_keeper` | 孙强（`user` + `wh_keeper`） | 本部门及以下 | **仅成品仓 WH-FG** | 仅采购申请预估金额（全量价/成本/毛利脱敏） | 验证 L4 仓权隔离 + L5 全量金额脱敏 + 盘点/出库作业 |
| `wh_mgr` | 钱伟（`user` + `wh_manager`） | 全部（跨部门收发） | 全仓 | 无采购价/成本/毛利权限 | 采购/销售收发分离：从订单下推收料/入库/退料/出库/发运审核过账 |
| `mfg_lead` | 周涛（`user` + `mfg_lead`） | 本部门及以下 | 全仓 | 库存成本 + 预估金额 | BOM 维护（图纸可传不可删）、生产工单/替代料/领退入库 |
| `staff` | 李明（仅 `user`） | **仅本人** | 无仓权 | 无价格/成本/毛利权限 | 验证纯基础员工进入首页/审批中心/站内信零 403 报警 |

## 3. 精简基础资料清单（`03_mdm_master_bom.sql`）

- **仓库 / 库位**：`WH-RAW` 原料仓（`RAW-A01` / `RAW-B01`）、`WH-FG` 成品仓（`FG-A01`）、`WH-DEF` 不良品仓
- **供应商（3 家）**：`SUP-001` 华芯微电子（A 级）、`SUP-002` 捷迅精密（B 级）、`SUP-003` 宏达电路（C 级）
- **客户（2 家）**：`CUS-001` 智联自动化（A 级，VIP 价级）、`CUS-002` 蓝海能源（B 级，STD 价级）（注：客户表 `credit_limit` 仅作静态档案参考，不参与销售订单拦截）
- **物料（10 种）**：
  - 产成品：`FG-X1` 智能控制器 X1（序列号跟踪，带主图）
  - 半成品：`SEMI-PCBA-X1` X1 主控板 PCBA（批次跟踪）
  - 原材料主料：`RAW-MCU-01` STM32H7（批次+效期）、`RAW-PCB-01` 6 层 PCB 空板、`RAW-CAP-01` 固态电容包（多单位 `1 BOX = 10 PCS`）、`RAW-ALU-01` CNC 铝合金外壳
  - 原材料替代料：`RAW-MCU-02` GD32H7（替代芯片）、`RAW-CAP-02` 替代电解电容包（2:1 替代）、`RAW-ALU-02` 阻燃 ABS 外壳、`RAW-CAP-03` 经济型电解电容包（3:1 替代，优先级2候选）
- **BOM 与替代料（3 套 BOM，6 条替代料）**：
  - `BOM-X1-V1`（默认标准版）：`SEMI-PCBA-X1`（挂接二层 BOM）+ `RAW-ALU-01`（替代 `RAW-ALU-02`, 1:1）+ `RAW-CAP-01`（替代 `RAW-CAP-02`, 2:1 优先级1 / `RAW-CAP-03`, 3:1 优先级2）
  - `BOM-X1-V2`（降本工程版）：用于多版本 BOM 对比，`RAW-ALU-02`（替代 `RAW-ALU-01`, 1:1）
  - `BOM-PCBA-X1`（二层半成品 BOM）：`RAW-MCU-01`（替代 `RAW-MCU-02`, 1:1）+ `RAW-PCB-01` + `RAW-CAP-01`（替代 `RAW-CAP-02`, 2:1）
  - 说明：替代料严格挂在各自 BOM 的子件行上，不同 BOM 版本之间不混搭；同一行多候选按 `priority` 升序取用。

## 4. MCP 演示 PAT（仅供本地演示验证）

| 名称 | 敏感级别 | 写草稿 | 明文令牌 |
|---|---|---|---|
| AI 助手演示令牌 (S1 默认) | `S1` | 允许 | `ba_pat_demo_s1_readonly_2026_xingchen_erp01` |
| AI 业务分析令牌 (S2 含价税) | `S2` | 禁止 | `ba_pat_demo_s2_finance_2026_xingchen_erp02` |

## 5. 一键初始化、导入与清理命令

在 `server/` 目录下执行：

```powershell
# 1. 初始化全量表结构 + 多租户改造 + 模块预设种子（菜单/权限/字典/编码规则/业务参数/通用基础档案）+ 租户共有初始化函数
go run ./cmd/dbinit -mode init

# 2. 导入演示租户基础资料种子 (01~03) 与演示图片，并执行对账校验
.\scripts\demo_seed\seed_all.ps1

# 2.1（可选）新增测试租户后，可一键复制租户共有预设数据（不区分租户，各租户可再个性化修改）
# psql "$DB_DSN" -c "SELECT erp_seed_tenant_common_by_code('test_tenant');"

# 3. 启动只读自检（验证表/列/权限码/租户一致性）
go run ./cmd/server --check

# 4. 仅清理业务单据/库存账实/日志（保留系统配置与 MDM 基础资料）
go run ./cmd/dbinit -mode cleanup-biz

# 5. 一键彻底移除演示租户数据与演示图片（零残留）
.\scripts\demo_seed\cleanup_demo_tenant.ps1
```

> 已有库升级提示：`02_bill_wf_config.sql` 可重复执行；每次流程定义有新增或调整后，重跑一次 `02_bill_wf_config.sql`（或重新执行 `seed_all.ps1`）即可幂等更新。校验 SQL：`SELECT code, status FROM wf_definition WHERE tenant_id='00000000-0000-7000-8000-000000000099' AND status = 1 ORDER BY code;`（应为 10 条启用流程：采购 6 条 `pur_order` / `pur_order_change` / `pur_price_change` / `pur_price_list` / `pur_requisition` / `pur_rfq_award` + 销售 4 条 `sal_order` / `sal_order_change` / `sal_price_change` / `sal_price_list`）。
