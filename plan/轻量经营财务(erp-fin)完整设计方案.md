# 轻量经营财务（`erp/fin`）完整设计方案

> **文档状态**：设计方案（评审稿，尚未动代码）  
> **适用项目**：星辰 ERP（`server/modules/erp` + `web/src/modules/erp`）  
> **定位说明**：结合金蝶（云星辰/精斗云）与用友（畅捷通 T+/好生意）的经营性财务实践，整合**「往来对账确认（不维护两套账）」**与**「每期赚了多少 / 亏了多少（管理口径经营损益）」**两大核心诉求，取代原轻量应收应付对账草稿并明确放弃 `bill_outbox` / `mfg_cost_variance` 占位方案。

---

## 一、定位与边界：绝不维护两套账

本方案面向**“财务部继续使用第三方财务软件（金蝶/用友等）做完整法定总账，同时老板和业务团队需要在 ERP 内确认往来欠款、看清每期经营盈亏”**的真实企业场景。

### 1. 职责边界表

| 维度 | ERP 轻量经营财务（`erp/fin`） | 第三方财务软件（金蝶 / 用友） |
|---|---|---|
| **核心目标** | ① 锁死业务往来事实（该收/付多少、对平了没、还差多少）<br>② 给老板看每期赚了多少 / 亏了多少（管理口径） | 满足法定会计与税务要求（借贷凭证、税票认证、银行对账、法定三大报表） |
| **主要使用者** | 老板/管理层、采购/销售主管、财务（仅确认/导出/月底填总数） | 财务部（出纳、总账会计、税务会计） |
| **坚决不做** | ❌ 会计科目表与借贷凭证<br>❌ 银行账户余额表与现金日记账<br>❌ 日常逐笔费用报销与待摊凭证<br>❌ 其他应收应付（员工借款/押金）<br>❌ 税务发票核验与红字信息表 | 由第三方软件独立完成 |
| **协作方式** | 上游事实源：导出标准 Excel 给财务入账；回写极简结清状态；月底回填 5~8 个期间费用大类汇总数 | 账务事实源：记法定账、出月报、管资金与税务 |

### 2. 守住“不双账”的四条铁律
1. **对账单合二为一**：不单独拆“应收单 + 对账单 + 核销单”三层重单据，直接用**应收/应付对账单**合并轧差、调差抹零，确认即锁死上游单据反审核。
2. **收付款回执化**：收付款记录只登记“确认日期、金额、外部凭证号/回单号、发票号、附件”，**不维护银行账户余额**；提供「一键确认结清」把财务操作压到 10 秒以内。
3. **费用只录月度大类汇总**：不在 ERP 录逐笔报销明细；财务月底出完外部月报后，仅花 2 分钟在 ERP 填/导入 **5~8 个期间费用大类总数**（人工、房租水电、物流运费、营销推广、办公折旧、税费、营业外收支），即可合成完整经营净利润。
4. **业务锁账日防漂移**：不做财务期末结转凭证，但提供极简**业务锁账日（`fin.lock_date`）**，防止导完账后历史单据被反审核篡改，并在锁账时固化当月经营损益快照。

---

## 二、系统架构与现有子域集成

### 1. 子域位置与装配顺序
在 `erp` 聚合模块下新增扁平子域 **`fin`**，严格遵循现有多实体子域分包规范：

```text
server/modules/erp/fin/
├── module.go           # 子域注册、路由、定时/对账/驾驶舱挂载
├── perms.go            # 权限码声明（r.Perm 引用，严禁手写字符串）
├── api/                # 对外契约（如 LockDateGuard / CheckStatementRef）
├── model/              # GORM 持久化模型（仅 gorm 标签，无 tenant_id）
├── internal/
│   ├── types/          # 入参 *Req/*Query + 出参 *View/*DTO（含 mask/sens 标签）
│   ├── service/        # 对账、确认回执、期初、锁账、经营损益聚合与快照
│   ├── handler/        # HTTP 路由适配
│   └── impexp/         # 对账单导出、期初欠款导入、回执批量导入、费用大类导入
├── locales/            # 国际化文案
├── sql/
│   ├── schema.sql      # 5 张表建表 + 完整 COMMENT ON COLUMN
│   ├── tenant.sql      # tenant_enable(...) 租户隔离声明
│   └── seed.sql        # 菜单（module='erp'）、按钮权限、字典、编码规则、业务参数
└── README.md
```

在 `server/modules/erp/module.go` 中按单向 DAG 装配（新增可选裁剪项 `WithoutFin()`）：
```text
bill / mdm -> inv -> pur -> sal -> mfg(可选) -> qms(可选) -> fin(可选)
```
> 当调用 `WithoutMfg()` 裁剪生产模块时，`fin` 自动感知 `mfgAPI == nil`，经营损益表自动隐藏「生产结案差异」与「在制品占用」行。

### 2. 跨子域集成与最小改动点（零循环依赖）

遵循现有 `pur.RegisterReceiptInspectGuard` 回调守卫范式，保持严格单向依赖：

| 依赖/对接点 | 改动位置 | 说明 |
|---|---|---|
| **拉取未对账单据与损益源数据** | `pur/api`、`sal/api`、`inv/api`、`mfg/api` | 各子域 `api.Service` 补充精简只读查询接口：<br>• `pur/api`：已审核采购入库/退料待对账列表、期间非入库零散采购汇总（`pur_receive.need_stock = false`）<br>• `sal/api`：已审核销售出库/退货待对账列表、期间销售净收入与成本汇总<br>• `inv/api`：期间盘盈盘亏（`inv_count_diff`）、其他出入库（`inv_other_out` 按用途分组、`inv_other_in`）汇总、期末存货余额<br>• `mfg/api`：期间工单结案差异汇总、期末在制品（WIP）估算余额 |
| **反审核拦截 + 锁账日校验** | `bill/api` 或各子域守卫回调 | `fin` 启动时向 `bill`（或 `inv`/`pur`/`sal`/`mfg`）注册两个守卫回调：<br>1. `LockDateGuard(ctx, billDate)`：拦截业务日期 `<= fin.lock_date` 的新增/修改/审核/反审核/作废；<br>2. `StatementRefGuard(ctx, srcType, srcID)`：拦截已被未作废 `fin_statement_item` 引用的出入库/退货单反审核。 |
| **跨模块选项聚合** | `mdm/api` | 复用 `mdm/api` 精简只读客户/供应商分页与币种选项，经 `/api/v1/fin/org-options?include=...` 与 `/api/v1/fin/options/{customers,suppliers}` 提供给前端 `RemoteSelect`，前端绝不跨模块调用 `mdm` 列表接口。 |
| **底座能力复用** | `bill` / `platform` | • `bill.CodeGenerator`：对账单号（`AR202612-0001`、`AP202612-0001`）、回执号（`FP202612-0001`）<br>• `bill.ParamReader`：存放 `fin.lock_date`、`fin.profit.tax_mode`（默认跟随 `pur.tax.deductible`）<br>• `bill.SourceProvider` / `DetailProvider`：接入全链路追溯图与速览浮卡<br>• `bill.ReconcileChecker`：接入每日对账巡检（核验对账单金额与明细一致、已结金额与回执一致）<br>• `platform/file`：回单/发票扫描件附件挂接<br>• `platform/impexp`：标准 Excel 导入导出 |

---

## 三、数据模型设计（极简 5 张表 + 2 个业务参数）

> 全部遵循项目数据库铁律：仅 PostgreSQL；**模型与 DDL 均不含 `tenant_id`**（由 `sql/tenant.sql` 统一 `tenant_enable` 接管）；应用侧 UUIDv7 主键；金额一律 `numeric(18,2)`；软删除表唯一索引带 `WHERE deleted_at IS NULL`；所有列具备 `COMMENT ON COLUMN`。

### 1. `fin_statement`（往来对账单主表，AR/AP 共表）

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` / 审计 / `deleted_at` | `pgdb.BaseModel` | UUIDv7 主键 + 审计字段 + 软删除 |
| `bill_no` | `varchar(64)` | 对账单号（唯一索引 `WHERE deleted_at IS NULL`） |
| `biz_type` | `varchar(8)` | 往来方向：`ar` 应收 / `ap` 应付 |
| `src_mode` | `varchar(16)` | 来源模式：`business` 业务单据对账 / `opening` 期初欠款导入 |
| `partner_id` | `uuid` | 客户 ID（`ar`）或供应商 ID（`ap`） |
| `bill_date` | `date` | 对账日期（受 `fin.lock_date` 约束；决定调差归属的损益期间） |
| `period_from` / `period_to` | `date` | 对账起止日期（期初模式可空） |
| `due_date` | `date` | 约定到期日（驱动账龄与逾期统计，默认按伙伴付款条款推导，可手工调整） |
| `currency_code` | `varchar(16)` | 币种（默认本位币 `CNY`） |
| `raw_amount` | `numeric(18,2)` | 来源单据轧差原额（`SUM(direction * reconcile_amount)`） |
| `adjust_amount` | `numeric(18,2)` | 手工调差/抹零/折让/扣款（可正可负，归口至当期经营损益） |
| `adjust_reason` | `varchar(255)` | 调差原因说明（`adjust_amount != 0` 时必填） |
| `payable_amount` | `numeric(18,2)` | 最终应收/应付净额（`= raw_amount + adjust_amount`） |
| `settled_amount` | `numeric(18,2)` | 已确认收/付金额（由 `fin_payment` 同事务重算） |
| `unsettled_amount` | `numeric(18,2)` | 未结余额（`= payable_amount - settled_amount`） |
| `doc_status` | `varchar(16)` | 单据状态：`draft` 草稿 / `confirmed` 已确认 / `voided` 已作废 |
| `settle_status` | `varchar(16)` | 结算状态：`unpaid` 未结 / `partial` 部分结清 / `paid` 已结清 |
| `export_status` | `varchar(16)` | 外部财务导出状态：`unexported` 未导出 / `exported` 已导出 |
| `exported_at` | `timestamptz` | 最近一次导出给第三方财务软件的时间 |
| `external_voucher_no` | `varchar(64)` | 外部财务凭证号（财务入账后可选回填，便于双系统追溯） |
| `confirmed_by` / `confirmed_at` | `uuid` / `timestamptz` | 确认人与确认时间 |
| `remark` | `text` | 备注 |

### 2. `fin_statement_item`（往来对账单明细表）

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` / `created_at` / `updated_at` | `uuid` / `timestamptz` | 主键与时间戳（随主表级联管理） |
| `statement_id` | `uuid` | 所属对账单 ID |
| `line_no` | `int` | 行号 |
| `src_type` | `varchar(32)` | 来源类型：`sal_outbound` / `sal_return` / `pur_receipt` / `pur_return` |
| `src_id` | `uuid` | 来源单据 ID |
| `src_bill_no` | `varchar(64)` | 来源单据号（快照冗余，方便列表与导出） |
| `src_bill_date` | `date` | 来源单据业务日期 |
| `direction` | `smallint` | 方向：`+1` 出库/入库正向，`-1` 退货/退料冲减 |
| `src_amount` | `numeric(18,2)` | 来源单据含税总金额（快照） |
| `reconcile_amount` | `numeric(18,2)` | 本次纳入对账金额（支持整单或部分对账） |
| `remark` | `varchar(255)` | 行备注 |

### 3. `fin_payment`（外部收付款 / 开票确认回执表）

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` / 审计 / `deleted_at` | `pgdb.BaseModel` | UUIDv7 主键 + 审计字段 + 软删除 |
| `bill_no` | `varchar(64)` | 确认回执单号（唯一索引 `WHERE deleted_at IS NULL`） |
| `biz_type` | `varchar(8)` | `ar` 收款确认 / `ap` 付款确认 |
| `record_type` | `varchar(16)` | 记录类型：`payment` 收付款确认 / `invoice` 仅发票登记 |
| `statement_id` | `uuid` | 关联的对账单 ID |
| `partner_id` | `uuid` | 冗余客户/供应商 ID（加速按伙伴查回执流水） |
| `confirm_date` | `date` | 实收/实付/开票日期（受 `fin.lock_date` 约束） |
| `amount` | `numeric(18,2)` | 本次确认金额（`record_type = 'payment'` 时冲减对账单余额） |
| `external_ref_no` | `varchar(64)` | 第三方财务凭证号 / 银行回单号 |
| `invoice_no` | `varchar(64)` | 发票号（可随收付款同录，也可单独登记） |
| `status` | `varchar(16)` | 状态：`confirmed` 有效 / `voided` 已作废 |
| `remark` | `text` | 备注（如付款方式文字说明，不关联银行账户表） |

> 银行回单、发票 PDF/图片直接挂接 `platform/file` 业务附件，不另建附件表。

### 4. `fin_period_expense`（月度期间费用大类汇总表）

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` / 审计 / `deleted_at` | `pgdb.BaseModel` | UUIDv7 主键 + 审计字段 + 软删除 |
| `period` | `varchar(7)` | 所属会计/经营月份，格式 `YYYY-MM`（如 `2026-12`） |
| `category_code` | `varchar(32)` | 费用/收支大类编码（字典 `fin_expense_category`，见下方预设） |
| `direction` | `smallint` | 方向：`-1` 费用支出（默认），`+1` 营业外/其他收入 |
| `amount` | `numeric(18,2)` | 本月该大类汇总金额（非负，与损益口径一致） |
| `source` | `varchar(16)` | 来源：`manual` 手工填报 / `import` 外部报表导入 |
| `remark` | `text` | 备注（如“取自金蝶 12 月利润表”） |

* 唯一索引：`(period, category_code) WHERE deleted_at IS NULL`（每月每个大类仅一条汇总记录，支持反复覆盖更新，直至该月锁账）。
* 预设字典 `fin_expense_category`（可租户自定义增减）：
  - `payroll` 人工薪资社保（`-1`）
  - `rent_utility` 房租物业水电（`-1`）
  - `logistics` 物流运输快递（`-1`）
  - `marketing` 营销推广与招待（`-1`）
  - `office_depr` 办公折旧与杂费（`-1`）
  - `tax_surcharge` 税金及附加（`-1`）
  - `other_expense` 其他经营支出（`-1`）
  - `non_op_income` 营业外/其他收入（`+1`，如返利、政府补贴、废品变卖）

### 5. `fin_profit_snapshot`（月度经营盈亏快照表）

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` / 审计 | `uuid` / 审计字段 | 主键与生成审计（无软删除，按 `period` 唯一索引） |
| `period` | `varchar(7)` | 月份 `YYYY-MM`（唯一索引） |
| `tax_mode` | `varchar(16)` | 生成时使用的税务口径：`excl_tax` 未税 / `incl_tax` 含税 |
| `sal_revenue_net` | `numeric(18,2)` | 销售出库净收入（出库 − 退货） |
| `ar_adjust_net` | `numeric(18,2)` | 应收对账调差净额 |
| `sal_cogs_net` | `numeric(18,2)` | 销售出库净成本（COGS） |
| `gross_profit` | `numeric(18,2)` | 一、销售毛利 |
| `ap_adjust_net` | `numeric(18,2)` | 应付对账调差净额 |
| `inv_count_diff_net` | `numeric(18,2)` | 库存盘盈盘亏净额 |
| `inv_other_out_cost` | `numeric(18,2)` | 内部领用与报废损耗成本 |
| `inv_other_in_value` | `numeric(18,2)` | 其他入库净额 |
| `pur_non_stock_cost` | `numeric(18,2)` | 非入库零散采购支出 |
| `mfg_variance_net` | `numeric(18,2)` | 生产工单结案差异/报废净额 |
| `biz_gross_profit` | `numeric(18,2)` | 二、业务经营毛利 |
| `period_expense_total` | `numeric(18,2)` | 期间经营费用大类合计 |
| `non_op_income_total` | `numeric(18,2)` | 营业外/其他收入合计 |
| `net_profit` | `numeric(18,2)` | 三、本期经营净盈亏 |
| `cash_in_confirmed` | `numeric(18,2)` | 本期确认收款合计（辅助资金对照） |
| `cash_out_confirmed` | `numeric(18,2)` | 本期确认付款合计（辅助资金对照） |
| `ending_ar_balance` | `numeric(18,2)` | 期末应收余额快照 |
| `ending_ap_balance` | `numeric(18,2)` | 期末应付余额快照 |
| `ending_inv_value` | `numeric(18,2)` | 期末存货金额快照 |
| `ending_wip_value` | `numeric(18,2)` | 期末在制品（WIP）金额快照 |
| `locked` | `bool` | 是否已随月度锁账固化（`true` 时直接读快照；未锁账月份实时聚合） |
| `snapshot_detail` | `jsonb` | 各大类费用明细与领用用途细分 JSON（供快速展开） |

### 6. 业务参数（`bill_param`）

| 参数键 | 默认值 | 说明 |
|---|---|---|
| `fin.lock_date` | `""`（未锁账） | 业务锁账截止日（如 `2026-12-31`），该日及之前的损益与往来单据禁止修改/反审核/作废 |
| `fin.profit.tax_mode` | `auto` | 损益口径：`auto`（自动跟随 `pur.tax.deductible`：可抵扣用未税，不可抵扣用含税）/ `excl_tax` / `incl_tax` |

---

## 四、两条核心业务流与一致性铁律

### 1. 往来对账与确认流

```mermaid
flowchart LR
  subgraph BIZ["1. 业务单据（已审核）"]
    PR["采购入库(+) / 退料(-)"]
    SO["销售出库(+) / 退货(-)"]
    OP["期初欠款导入 (opening)"]
  end

  subgraph ST["2. 往来对账单 (fin_statement)"]
    DR["草稿 draft<br/>拉取未对账单据 → 自动轧差<br/>可填调差/抹零与到期日"]
    CF["已确认 confirmed<br/>锁死上游单据反审核"]
    VD["已作废 voided<br/>释放上游单据"]
  end

  subgraph EXT["3. 第三方财务软件"]
    EX["标准 Excel 导出<br/>标记 exported"]
    GL["金蝶 / 用友<br/>入账 · 税票 · 银行收付"]
  end

  subgraph ACK["4. 结算确认 (fin_payment)"]
    PA["登记回执 / 一键确认结清<br/>记录外部凭证号·发票号·附件"]
  end

  PR --> DR
  SO --> DR
  OP --> DR
  DR -- "确认" --> CF
  DR -- "删除 / 作废" --> VD
  CF -- "仅未核销且未锁账" --> VD
  CF --> EX --> GL --> PA
  PA -- "同事务重算<br/>settled / unsettled" --> CF
```

**强一致校验规则（均在同一数据库事务内完成）**：
1. **防重复对账**：保存/确认对账单时，对来源单据加锁并校验 `SUM(reconcile_amount) <= src_amount`（仅统计未作废对账单）。
2. **反审核闭环**：采购入库/退料、销售出库/退货执行反审核前，校验未被未作废对账单引用且单据日期 `> fin.lock_date`。
3. **作废闭环**：对账单下存在有效 `fin_payment` 时禁止作废（需先作废回执）；`bill_date <= fin.lock_date` 的对账单与回执禁止修改或作废，跨期差额统一在下个未锁期间调差。
4. **防超额核销**：`record_type = 'payment'` 时，校验同一对账单下有效回执总额 `<= payable_amount`；支持「一键确认结清」自动带入 `unsettled_amount`。

### 2. 期间经营损益与锁账快照流

```text
  (+) 销售出库净收入          ← sal_outbound − sal_return（对齐 fin.profit.tax_mode 口径）
  (±) 应收对账调差净额        ← fin_statement(ar, confirmed).adjust_amount
  (−) 销售出库净成本 (COGS)   ← inv_ledger 移动加权平均成本（出库 − 退货冲回）
─────────────────────────────────────────────────────────────
＝ 一、销售毛利 & 毛利率       （支持按客户 / 商品品类 / 部门 / 业务员下钻）

  (±) 应付对账调差净额        ← fin_statement(ap, confirmed).adjust_amount
  (±) 库存盘盈 / 盘亏净额     ← inv_count_diff
  (−) 内部领用与报废损耗      ← inv_other_out（按 purpose 展开：样品/研发/部门消耗/报废）
  (+) 其他入库净额            ← inv_other_in
  (−) 非入库零散采购支出      ← pur_receive（need_stock = false）
  (±) 生产工单结案差异/报废   ← mfg_order 结案差异（未结案领料算 WIP 资产，不计当期亏损）
─────────────────────────────────────────────────────────────
＝ 二、业务经营毛利            （ERP 自动实时聚合，零手工录入）

  (−) 期间经营费用（大类汇总） ← fin_period_expense（direction = -1）
  (+) 营业外 / 其他收入       ← fin_period_expense（direction = +1）
─────────────────────────────────────────────────────────────
＝ 三、本期经营净盈亏          （老板最终看的“本期赚了多少 / 亏了多少”）
```

**关键设计细节**：
1. **已锁账读快照，未锁账实时算**：查询任意期间范围（月/季/年）时，已过 `fin.lock_date` 的月份直接读 `fin_profit_snapshot`，未锁账的当月实时聚合，兼顾性能与绝对不漂移。
2. **明细单据穿透**：损益表每一项业务汇总行（如“销售出库净收入”、“内部领用损耗”、“应收调差”）均可点击弹出明细抽屉，直接穿透查看构成该数字的原始单据列表并跳转详情。
3. **利润 vs 资金对照栏**：在损益表旁并列展示「本期确认收款 − 确认付款」、「应收余额变动」、「应付余额变动」、「期末存货 + 在制品变动」，无需银行账户表也能让老板一眼看懂“账面赚钱但现金少了，钱压在客户还是仓库里”。
4. **反锁账审计**：允许管理员在特殊情况下将 `fin.lock_date` 往前回调（反锁账），必须填写原因并记录操作日志；反锁后对应月份快照标记 `locked = false`，重新推进锁账时自动覆盖刷新快照。

---

## 五、接口、导入导出与 MCP 规划

### 1. REST API 清单（前缀 `/api/v1/fin`）

| 分组 | 接口 | 说明 |
|---|---|---|
| **按需选项** | `GET /fin/org-options?include=...`<br>`GET /fin/options/{customers,suppliers}` | 并发聚合只读选项 + 高基数客户/供应商分页（供 `RemoteSelect`） |
| **经营总览与损益** | `GET /fin/dashboard`<br>`GET /fin/profit`（`?periodFrom=&periodTo=&granularity=month\|quarter\|year`）<br>`GET /fin/profit/drilldown`（`?metric=&period=`）<br>`GET /fin/profit/trend`（近 12 期趋势） | 经营总览、阶梯式损益表、单据穿透明细、月度趋势 |
| **期间费用大类** | `GET /fin/period-expenses?period=2026-12`<br>`PUT /fin/period-expenses`（整月批量保存 5~8 个大类） | 财务月底 2 分钟回填期间费用大类（受锁账日保护） |
| **应收/应付对账单** | `GET /fin/statements?bizType=ar\|ap`<br>`GET /fin/statements/pending-sources`（拉取未对账出入库/退货单）<br>`POST /fin/statements` / `PUT /fin/statements/:id` / `DELETE /fin/statements/:id`<br>`POST /fin/statements/:id/confirm` / `POST /fin/statements/:id/void`<br>`POST /fin/statements/:id/quick-settle`（一键确认结清）<br>`POST /fin/statements/mark-exported` | AR/AP 对账单全生命周期（后端共一套接口，路由权限按 `bizType` 区分 `fin:ar:*` / `fin:ap:*`） |
| **结算确认回执** | `GET /fin/payments`<br>`POST /fin/payments` / `POST /fin/payments/:id/void` | 收付款与发票确认回执流水管理 |
| **往来账龄** | `GET /fin/aging?bizType=ar\|ap&asOfDate=` | 按 0~30 / 31~60 / 61~90 / 90+ 天统计账龄与逾期 Top |
| **期初与锁账** | `POST /fin/openings`（录入期初欠款）<br>`GET /fin/lock` / `POST /fin/lock/advance` / `POST /fin/lock/reopen` | 往来期初录入 + 锁账日推进（同步固化快照）与反锁 |

### 2. 导入导出 Provider（复用 `platform/impexp`）
1. `fin.statement`：对账单标准 Excel 导出（适配金蝶/用友导入格式，导出后支持一键打 `exported` 标）
2. `fin.opening`：期初应收/应付欠款批量导入
3. `fin.payment`：外部收付款回执批量导入（按对账单号匹配自动核销结清）
4. `fin.period_expense`：月度期间费用大类模板导入

### 3. MCP 只读工具（按需在阶段 2 补充）
- `erp.fin.profit_summary`（查某期间经营损益与毛利/净利）
- `erp.fin.aging_summary`（查客户/供应商欠款与逾期排行）
- `erp.fin.statement_list` / `erp.fin.statement_get`（查对账单进度）

---

## 六、前端菜单、页面与组件复用

### 1. 菜单树（`module = 'erp'`，UUID 段 `00000000-0000-7000-8000-0000000090xx`，`sort = 85`）

位于「生产管理（80）」与「单据与配置（90）」之间：

```text
经营财务 (/fin)  [sort=85]
├── 经营总览          (fin/dashboard/index)     # 本期毛利/净盈亏、近12期趋势、应收/应付逾期、存货/WIP资金占用
├── 期间经营损益      (fin/profit/index)        # 阶梯式损益表、同比/环比、单据穿透抽屉、右上角「录入/导入本期费用」
├── 应收对账单        (fin/ar/index)            # 列表页 + 隐藏专属编辑页 (/fin/ar/edit)
├── 应付对账单        (fin/ap/index)            # 列表页 + 隐藏专属编辑页 (/fin/ap/edit)
├── 结算确认记录      (fin/payment/index)       # 收付款/开票回执流水 + 批量导入外部回执
├── 往来账龄表        (fin/aging/index)         # AR/AP 账龄分档 + 逾期提醒 + 导出
└── 期初与锁账        (fin/setting/index)       # 往来期初录入/导入 + 业务锁账日推进/反锁 + 快照状态
```

### 2. 前端规范与组件复用
- API 目录位于 `web/src/modules/erp/fin/api/`（按 `statement.ts` / `payment.ts` / `profit.ts` / `setting.ts` / `common.ts` 拆分，经 `api/index.ts` 统一导出，页面一律 `@/modules/erp/fin/api` 导入）；
- **AR / AP 共用一套页面内核组件**（通过 `bizType: 'ar' | 'ap'` 驱动标题、伙伴类型、权限码与文案），减少 50% 重复代码；
- 列表页统一复用 `web/src/kit` 的 `ListPageLayout`、`useColumnConfig`、`AuditColumns`、`FieldLabel`；
- 表单页统一复用 `web/src/erp-kit` 的 `DocFormPage`、`DocHeaderCard`、`DocBodyCard`、`DocActionBar`、`DocAttachmentsPanel`、`RemoteSelect`、`ImpExpDialog`；
- 列表页与 `mode=view` 详情页严格遵守**首屏 0 次全量 `org-options` 请求**规范。

---

## 七、权限码与角色分配矩阵

### 1. `fin/perms.go` 权限码（约 26 个）
- **经营总览与损益**：`fin:dashboard:view`、`fin:profit:view`、`fin:profit:export`、`fin:period_expense:manage`
- **应收对账单**：`fin:ar:{list,add,edit,remove,confirm,void,export}`
- **应付对账单**：`fin:ap:{list,add,edit,remove,confirm,void,export}`
- **结算确认回执**：`fin:payment:{list,add,void,import,export}`
- **账龄、期初与锁账**：`fin:aging:{list,export}`、`fin:opening:{list,add,import}`、`fin:lock:manage`

### 2. 岗位角色分配建议

| 能力 / 岗位 | 采购员 / 销售员 | 采购 / 销售主管 | 财务确认（会计/出纳） | 老板 / 管理层 | 仓库专员 |
|---|:---:|:---:|:---:|:---:|:---:|
| **经营总览 / 期间经营损益** | ❌ | ❌（或仅看业务毛利） | ✅ 查看 / 导出 / 填报期间费用 | ✅ 全部查看与下钻 | ❌ |
| **应收对账单** | 销售：查/拟草稿 | 销售：本部门全操作+确认 | ✅ 查/确认/作废/导出 | 仅查 | ❌ |
| **应付对账单** | 采购：查/拟草稿 | 采购：本部门全操作+确认 | ✅ 查/确认/作废/导出 | 仅查 | ❌ |
| **结算确认记录** | 仅看进度 | 仅看进度 | ✅ 全部操作 + 批量导入 | 仅查 | ❌ |
| **往来账龄表** | ❌ | 本部门 | ✅ 全部 | ✅ 全部 | ❌ |
| **期初与锁账** | ❌ | ❌ | ✅ 录期初 / 推进锁账（反锁限管理员） | 仅查 | ❌ |
| **L5 字段脱敏** | 对应 `pur_price`/`sal_price` | 对应价格权限 | 全部金额可见 | 全部 + `inv_cost` / `margin` | ❌ 无价格 |

---

## 八、财务部门月度 4 步协作 SOP

1. **平时（对账确认）**：业务员拉取未对账出入库/退货单生成对账单并填好抹零调差 → 财务核对点击「确认」并导出标准 Excel 导入金蝶/用友。
2. **收付款后（状态回执）**：在外部软件/网银完成收付款后 → 在 ERP 对账单点「一键确认结清」（或月末批量导入外部回执 Excel）。
3. **月底出表后（2 分钟填大类）**：外部财务软件出完月度利润表 → 在「期间经营损益」点「录入/导入本期费用」，填入 5~8 个大类汇总数。
4. **月度锁账（固化快照）**：在「期初与锁账」将 `fin.lock_date` 推进到当月最后一天 → 锁死该月历史单据禁止篡改，同时自动固化 `fin_profit_snapshot`，老板随时翻看历史各期盈亏。

---

## 九、分阶段实施路线

| 阶段 | 核心交付物 | 验收标准 |
|---|---|---|
| **阶段 0：前置清理** | 清理 `bill` 中 `checkOutboxDead` 占位方法（`bill/internal/service/reconcile.go`），及 `inv/api/api.go`、`mfg/api/api.go`、`sal/internal/service/{outbound,return}.go`、`mfg/internal/service/receipt_cost.go`、`bill/README.md` 中关于 `bill_outbox`、`TopicOrderShortage`、`mfg_cost_variance` 的废弃常量与注释 | `go build ./... && go vet ./... && go test ./...` 全通过，无死代码 |
| **阶段 1：往来对账与锁账 MVP** | 1. `fin/sql/{schema,tenant,seed}.sql`（先落全部 5 表结构，避免二次建表迁移）<br>2. `pur/api` & `sal/api` 待对账单据只读查询接口<br>3. AR/AP 对账单 + 期初欠款 + 确认回执（一键结清）+ 账龄表 + `fin.lock_date` 锁账与反审核守卫<br>4. 标准 Excel 导出与导入（`fin.statement` / `fin.opening` / `fin.payment`）<br>5. 前端 AR/AP 对账单、确认记录、账龄表、期初与锁账页面 | 采购/销售出入库可拉取轧差生成对账单；确认后拦截上游反审核；推进锁账日拦截历史单据操作；`pnpm typecheck` 与后端单测全通过 |
| **阶段 2：期间经营损益与总览** | 1. `inv/api` / `pur/api` / `sal/api` / `mfg/api` 期间损益聚合只读接口<br>2. `fin_period_expense` 填报/导入与 `fin_profit_snapshot` 锁账固化<br>3. 《期间经营损益表》（含单据明细穿透、同比/环比、利润 vs 资金对照）与《经营总览》看板<br>4. 接入 `bill` 全链路追溯、每日对账巡检与 MCP 只读工具 | 未锁账月份实时算准业务毛利与净盈亏；推进锁账后自动生成快照且历史不漂移；点击任一业务项可穿透原始单据 |
| **阶段 3：未来按需演进** | 若未来不再依赖第三方财务软件，可在 `erp/fin` 下平滑追加 `fin_account`（资金账户）、`fin_expense`（逐笔报销）或总账凭证 | 现有 5 张表、菜单与权限零推翻 |
