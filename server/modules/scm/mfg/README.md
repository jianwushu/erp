# mfg — 生产管理模块（WP-16）

## 概述

实现生产订单（MO）全生命周期、提交审批/直审/反审核（`bill` 单据生命周期）、下达库存预扣（部分/严格预扣）、替代料检测与一键替换、缺料记录与外部渠道预警通知（不写站内信；补采由人工在工单详情触发，带增量防重复 `pr_qty`）、缺料再预扣、`inv.SupplyDemandProvider` 供需注册与生产任务动态预览（`POST /api/v1/mfg/preview`）。

> 生产订单不再计算/展示订单级齐套率与缺料项数（`kitting_rate` / `shortage_count` 保留为存量兼容列，不再写入），库存准备状态由前台按用料行实时可用库存计算：`缺料 = 剩余需求量 − 可用库存 − 本单已预扣`。列表与详情接口均返回每行实时可用库存（列表为 `stockLines`，详情复用 `boms[].availableQty / onHandQty / inTransitQty`），草稿状态即可查看准备状态。
>
> 生产订单已接入 `bill` 生命周期：`POST /mfg/orders/:id/submit` 提交审批（无启用审批流时同事务直审）、`POST /mfg/orders/:id/audit` 直审、`POST /mfg/orders/:id/unaudit` 反审核。反审核仅允许未开工/未完工/未结案、无领料且无下游领料/退料/入库单的生产订单，会释放库存预扣并回到草稿，随后可修改或删除。新增权限 `mfg:order:submit`。
>
> 缺料明细合并在生产订单详情的用料明细（`GET /mfg/orders/:id` 的 `boms`：`shortageQty / supplyType / pendingQty / relatedDocs`）中查看；「缺料跟踪」独立页面已下线，下达/再预扣不再自动生成采购申请。补料按用料行人工处理：外购/委外件调用 `POST /mfg/orders/:id/trigger-shortage-pr`（body 可带 `orderBomIds` 限定行）生成采购申请，自制件调用 `POST /mfg/orders/:id/shortage-mo` 生成下级生产订单草稿。
>
> 采购补料支持**单工单内合并申请**：前端的「补料」弹窗可多选外购/委外缺料行（默认勾选全部待安排行），一次提交多个 `orderBomIds` 只生成**一张**采购申请草稿（明细按用料行逐行生成，每行保留 `SrcLineID` 追溯，不做同物料合行），并按行累加 `pr_qty`。已安排的增量行（`shortage_qty - pr_qty <= 0`）会被自动跳过，全部已安排时返回「暂无新增增量缺口」。
>
> `relatedDocs` 实时校验关联单据：采购申请通过 `pur.RequisitionBriefs` 判断是否已删除/作废/关闭，下级生产订单按 `src_line_id` 查未删除记录；失效后 `pendingQty` 恢复为正数，可再次发起补料。
>
> 单据层层下推（均生成草稿并写 `bill_link` 追溯，不改表结构）：`POST /mfg/orders/:id/push-pick`（生产订单 → 领料）、`POST /mfg/picks/:id/push-return`（领料 → 退料）、`POST /mfg/picks/:id/push-receipt`（领料 → 完工入库）。下推建单与写关联在同一事务内完成，关联失败会整体回滚。
>
> 生产领料/退料/完工入库反审核守卫（对齐 `bill.Unaudit`）：存在未作废下游单据（如领料已下推退料/入库）禁止反审核；关联工单存在已审核完工入库单时禁止反审核领料/退料（避免追溯改写已入库成本）；领料反审核不得使用料行净已领量为负（已退料超过剩余已领时需先反审核退料）；领料反审核会同步回补 `mfg_order_bom.reserved_qty`，全部领料反审核后工单由 `started` 退回 `released`；退料审核时重新校验可退量；执行单据审核/反审核同步 `bill.Execute` 更新 `bill_link.tgt_status`。列表/详情响应统一返回 `canUnaudit` 与 `unauditBlockedReason`，前端据此隐藏不可用的「反审核」按钮。

## 人工执行 SQL

```powershell
psql -d base_admin -f server/modules/scm/sql/schema.sql
psql -d base_admin -f server/modules/scm/sql/seed.sql
# 多租户场景：
psql -d base_admin -f server/modules/scm/sql/tenant.sql
```

> 已有环境升级时请重新执行 `server/modules/scm/sql/schema.sql` 与 `seed.sql`：`schema.sql` 末尾包含 `ALTER TABLE mfg_order ADD COLUMN IF NOT EXISTS wf_instance_id UUID;`（生产订单接入审批流）以及 `mfg_pick_item / mfg_return_item / mfg_receipt_item` 的 `serial_pool_id / serial_count` 序列号池增量列，`seed.sql` 新增 `mfg:order:submit` 权限按钮并包含清理已下线「缺料跟踪」菜单的语句。
> 生产退料单序列号支持：`schema.sql` 末尾包含 `ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS serial_nos`，已有库需人工执行。
> 缺料不再自动建采购申请，原业务参数 `mfg.shortage.action` 已废弃，存量库可手动清理：`DELETE FROM bill_param WHERE param_key = 'mfg.shortage.action';`

## 相关业务参数（`bill_param`）

- `mfg.order.auto_release_on_approve`：审核通过后是否自动下达预扣（默认 `true`）
- `mfg.reserve.mode`：预扣模式 `partial`（默认，有多少扣多少）/ `strict`（严格预扣：缺料禁止下达）
- `mfg.shortage.buffer_days`：人工触发缺料补采时，采购申请需求日期提前缓冲天数（默认 `2`）
- `mfg.pick.allow_over`：是否允许超领（默认 `true`）

## 生产单据隐藏菜单路由（`seed.sql`）

生产订单、生产订单变更、生产领料、生产退料、生产入库 5 类单据的新建、编辑、查看统一改为隐藏菜单专属页（`/mfg/<doc>/edit`，无 `id` 为新建、`?id=xxx` 为编辑、`?id=xxx&mode=view` 为只读查看），隐藏菜单 ID 段 `00000000-0000-7000-8000-0000000070e1` ~ `70e5`。已有库升级请重新执行 `server/modules/scm/mfg/sql/seed.sql`（幂等插入隐藏菜单并自动按租户复制授权给已拥有对应列表菜单的角色）。
