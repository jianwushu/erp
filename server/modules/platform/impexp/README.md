# impexp 通用导入导出引擎模块

提供统一的 Excel（`.xlsx`）模板生成、主子表分组键合并解析、两阶段导入（预检 → 确认落库）、敏感列权限剔除导出以及同步/异步任务记录管理。

> 说明：系统管理下的独立「导入导出」页面（`impexp/jobs`）已下线，导入导出改为各业务页面内的工具入口（`ImpExpDialog` 或页面导出按钮直调 `/impexp/*` 接口），已随本模块并入 `platform` 平台能力模块。`GET /impexp/jobs`、`GET /impexp/jobs/:id` 接口与 `impexp:job:list` 权限码已移除，任务记录仍由引擎写入 `impexp_job`。**已部署环境请重新执行 `server/modules/platform/sql/seed.sql`，其中的清理语句会移除旧菜单与角色授权。**

## 人工执行的 SQL

1. 建表（必选）：
   - `server/modules/platform/sql/schema.sql`
2. 菜单、权限与字典（必选，可重复执行）：
   - `server/modules/platform/sql/seed.sql`
3. 租户隔离（仅在启用 `tenant` 模块时执行）：
   - `server/modules/platform/sql/tenant.sql`

## 模块注册与 Provider 接入

- 在 `server/modules/registry.go` 中通过 `platform.New()` 装配（内部自动注入 file 服务；未注入时自动降级为仅内存/不落盘 `file_id`）。
- 纯 Excel 引擎（模板生成/解析/分组继承/错误回执/导出剔除）与 Provider 契约位于 `server/pkg/appkit/impexp`，无 DB/HTTP/模块依赖。
- 各业务模块实现 `erpimpexp.Provider` 接口（`server/pkg/appkit/impexp`），并通过注入 `erpimpexp.Registry` 完成注册；本包仅保留任务表、编排、异步、文件落盘与路由等运行时能力。
- 导入超过 **500 行** 自动转异步任务；导出超过 **2000 行** 或请求带 `?async=1` 自动转异步任务。
- 通过 `file` 子域保存的导入原件、导出结果和错误回执默认保留 **7 天**（`ExpiresAt`）。
