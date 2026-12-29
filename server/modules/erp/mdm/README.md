# `mdm` 基础资料与仓库权限模块

管理全系统共享主数据（`DependsOn = ["core"]`）：物料分类、计量单位、税率、币种、结算条件、物料主档、多版本 BOM 与替代料、供应商/客户（多联系人与多地址）、仓库/库位及 L4 角色仓库数据权限。

## 核心能力

- **物料分类编码规则（`mdm_category` / `mdm_category_code_seq`）**：分类支持仿照单据编码规则维护日期段（`date_fmt`：`yyyyMMdd` / `yyyyMM` / `yyyy` / 无日期段）、流水位数（`seq_len`：2~10）、重置策略（`reset_policy`：`day` / `month` / `year` / `never`）、允许跳号（`allow_gap`）及**使用全局流水号（`use_global_seq`）**；前缀自动由「上级编码 + 下级编码」（`ancestors` 链与当前 `cat_code` 拼接，返回字段 `codePrefix`）带出；开启「使用全局流水号」后共享编码为 `ALL` 的分类的流水号序列、流水位数、重置策略与跳号设置；分类编码唯一性按同一上级分类（含顶级）校验，同时全局校验各分类的编号预览不重复；提供 `POST /api/v1/mdm/categories/preview` 实时预览；新建物料时若已选分类且留空物料编码，自动按所属分类编码规则并发安全发号。
- **物料主档（`mdm_item`）**：支持规格（`spec`）与型号（`model`）分列展示与模糊检索、多单位换算（`mdm_item_uom`）、多图与封面（`mdm_item_image` / `cover_file_id`）、入库开关（`need_stock`）、来料质检开关（`need_inspect`）、追踪方式/效期天数/标准人工与制造费用。
- **BOM 物料清单**：多版本与默认版本切换、审批生命周期（`submit / audit / unaudit / void / set-default`）、图纸画廊、按子件行挂接多候选替代料、DFS 防环、单/多层展开、反查、一键克隆、脑图跨 BOM 拖拽移动子件（`POST /boms/move-item`）与多 BOM 矩阵对比。
- **引用检查守卫（`RegisterRefChecker`）**：删除、停用或修改物料关键属性前，统一检查内部 BOM 引用及外部业务子域（如 `erp/inv` 等）注册的引用校验器。
- **L4 角色仓库权限**：通过 `mdm_role_ext` / `mdm_role_warehouse` 控制各角色可见与可操作的仓库范围，供库存与业务单据调用 `UserWarehouses / AllowsWarehouse / ApplyWarehouseScope`。

## 模块装配与对外契约

```go
mdmMod := mdm.New(platformMod.Registry()).WithFileService(platformMod.FileAPI())
```

通过 `mdmMod.API()` 向 `erp` 其余子域（`inv/pur/sal/mfg/qms`）暴露 `mdm/api.Service`：
- **详情与基础查询**：`GetItems / GetItemByCode / GetItemImages / GetPartner(s) / GetWarehouse(s) / GetLocation(s) / GetTaxRate / GetCurrency / ConvertUom`；
- **BOM 与仓权**：`GetBomSummary / GetDefaultBom / ListBomSubstitutes / ExplodeBom / CompareBoms / ListActiveBomsByParent`、`UserWarehouses / AllowsWarehouse / ApplyWarehouseScope`、`RegisterRefChecker`；
- **跨模块只读选项（供业务模块聚合下拉，免触发 403）**：

| 方法 | 返回 | 字段口径 |
|---|---|---|
| `ListActiveSuppliers(ctx)` / `PageActiveSuppliers(ctx, keyword, page, pageSize)` | `[]SupplierOption` | `id / supplierCode / supplierName / shortName / currencyCode`（不含联系人/银行/税号；支持分页增量加载） |
| `ListActiveCustomers(ctx)` / `PageActiveCustomers(ctx, keyword, page, pageSize)` | `[]CustomerOption` | `id / customerCode / customerName / shortName / currencyCode / priceLevel / paymentTermId`（不含联系人/银行/税号；支持分页增量加载） |
| `ListActivePaymentTerms(ctx)` / `GetPaymentTerm(ctx, id)` | `[]PaymentTermOption` / `*PaymentTermOption` | `id / termCode / termName / creditDays` |
| `ListActiveWarehouses(ctx)` | `[]WarehouseInfo` | 启用仓库精简信息 |
| `ListActiveTaxRates(ctx)` | `[]TaxRateInfo` | `id / taxCode / taxName / rate / isDefault` |
| `ListActiveCurrencies(ctx)` | `[]CurrencyInfo` | `id / currencyCode / currencyName / symbol / exchangeRate / isBase` |
| `ListActiveItems(ctx, keyword, limit)` / `PageActiveItems(ctx, keyword, page, pageSize)` | `[]ItemOption` | 启用物料精简信息（含 `model / uoms / needStock / needInspect / enableExpiry / shelfLifeDays / leadTimeDays / defaultTaxRateId / defaultWhId / coverFileId`；`refPurPrice` / `refSalPrice` 按 `erp:field:pur_price` / `erp:field:sal_price` 脱敏返回；支持分页增量加载） |
| `ListActiveCategories(ctx)` | `[]CategoryOption` | 启用物料分类精简信息（含 `dateFmt / seqLen / resetPolicy / allowGap` 编码规则字段） |
| `ListActiveLocations(ctx, warehouseID)` | `[]LocationOption` | 启用库位精简信息（强制应用 L4 仓库数据权限） |
| `ListActiveBomsByParent(ctx, parentItemID)` | `[]BomOption` | 指定父物料的启用 BOM 列表 |

本模块亦向登录用户暴露聚合并脱敏后的 `GET /api/v1/mdm/options`（支持 `?include=...` 按需裁剪与并发查库）及 `GET /api/v1/mdm/options/items` 物料分页检索接口。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/erp/mdm/sql/schema.sql
psql "$DB_DSN" -f server/modules/erp/mdm/sql/seed.sql
# 启用 tenant 模块时执行：
psql "$DB_DSN" -f server/modules/erp/mdm/sql/tenant.sql
```

- **数据表（21 张，全部租户隔离）**：`mdm_category`、`mdm_category_code_seq`、`mdm_unit`、`mdm_tax_rate`、`mdm_currency`、`mdm_payment_term`、`mdm_item`、`mdm_item_uom`、`mdm_item_image`、`mdm_supplier`、`mdm_customer`、`mdm_partner_contact`、`mdm_partner_address`、`mdm_warehouse`、`mdm_location`、`mdm_role_ext`、`mdm_role_warehouse`、`mdm_bom`、`mdm_bom_item`、`mdm_bom_substitute`、`mdm_bom_image`。
- **存量库升级**：`server/modules/erp/mdm/sql/schema.sql` 已内置 `ALTER TABLE mdm_category ADD COLUMN IF NOT EXISTS` 与 `CREATE TABLE IF NOT EXISTS mdm_category_code_seq`，重跑 `schema.sql` 与 `tenant.sql` 即可幂等升级。
- **字典与预置**：8 组字典（`mdm_item_type`、`mdm_supply_type`、`mdm_track_mode`、`mdm_wh_type`、`mdm_partner_status`、`erp_partner_grade`、`mdm_bom_type`、`mdm_bom_image_tag`）及常用计量单位/税率/币种/结算条件预置。

## 权限码、导入导出、MCP 与前端

- **权限码（共 68 个）**：覆盖 `mdm:{category,unit,tax_rate,currency,payment_term,item,supplier,customer,warehouse,location,wh_perm,bom}:*`。
- **导入导出 Provider（7 个）**：`mdm.item`、`mdm.category`、`mdm.unit`、`mdm.supplier`、`mdm.customer`、`mdm.warehouse`、`mdm.bom`（价格/成本/税号/银行账号列按权限自动剔除）。
- **MCP（15 只读工具 + 1 资源）**：`erp.item.{search,get}`、`erp.bom.{get,list,where_used,compare}`、`erp.partner.search`、`erp.mdm.{supplier_list,supplier_get,customer_list,customer_get,category_list,unit_list,tax_rate_list,currency_list,payment_term_list,warehouse_list,location_list}` 及资源 `erp://warehouses`。
- **前端（`web/src/modules/erp/mdm`）**：10 个菜单视图（`item`、`category`、`unit`、`supplier`、`customer`、`warehouse`、`finance`、`payment-term`、`wh-perm`、`bom`）及 `BomEditorDrawer / BomCompareDrawer / BomMindMap` 组件。
