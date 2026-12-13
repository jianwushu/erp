# mfg — 生产管理模块（WP-16）

## 概述

实现生产订单（MO）全生命周期、下达库存预扣（部分/严格齐套）、替代料检测与一键替换、缺料记录与通知（补采由人工在工单详情触发，带增量防重复 `pr_qty`）、缺料再预扣、`inv.SupplyDemandProvider` 供需注册与生产任务动态预览（`POST /api/v1/mfg/preview`）。

> 缺料明细合并在生产订单详情的用料明细（`GET /mfg/orders/:id` 的 `boms`：`shortageQty / supplyType / pendingQty / relatedDocs`）中查看；「缺料跟踪」独立页面已下线，下达/再预扣不再自动生成采购申请。补料按用料行人工处理：外购/委外件调用 `POST /mfg/orders/:id/trigger-shortage-pr`（body 可带 `orderBomIds` 限定行）生成采购申请，自制件调用 `POST /mfg/orders/:id/shortage-mo` 生成下级生产订单草稿。
>
> `relatedDocs` 实时校验关联单据：采购申请通过 `pur.RequisitionBriefs` 判断是否已删除/作废/关闭，下级生产订单按 `src_line_id` 查未删除记录；失效后 `pendingQty` 恢复为正数，可再次发起补料。
>
> 单据层层下推（均生成草稿并写 `bill_link` 追溯，不改表结构）：`POST /mfg/orders/:id/push-pick`（生产订单 → 领料）、`POST /mfg/picks/:id/push-return`（领料 → 退料）、`POST /mfg/picks/:id/push-receipt`（领料 → 完工入库）。

## 人工执行 SQL

```powershell
psql -d base_admin -f server/modules/mfg/sql/schema.sql
psql -d base_admin -f server/modules/mfg/sql/seed.sql
# 多租户场景：
psql -d base_admin -f server/modules/mfg/sql/tenant.sql
```

> 已有环境升级时请重新执行 `seed.sql`：其中包含删除已下线「缺料跟踪」菜单（`00000000-0000-7000-8000-000000007020`）与废弃缺料动作字典的清理语句，并把补采按钮挂到「生产订单」菜单下。
> 缺料不再自动建采购申请，原业务参数 `mfg.shortage.action` 已废弃，存量库可手动清理：`DELETE FROM bill_param WHERE param_key = 'mfg.shortage.action';`

## 相关业务参数（`bill_param`）

- `mfg.order.auto_release_on_approve`：审核通过后是否自动下达预扣（默认 `true`）
- `mfg.reserve.mode`：预扣模式 `partial`（默认）/ `strict`
- `mfg.shortage.buffer_days`：人工触发缺料补采时，采购申请需求日期提前缓冲天数（默认 `2`）
- `mfg.pick.allow_over`：是否允许超领（默认 `true`）
