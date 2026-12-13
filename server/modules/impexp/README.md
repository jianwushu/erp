# impexp 通用导入导出引擎模块

提供统一的 Excel（`.xlsx`）模板生成、主子表分组键合并解析、两阶段导入（预检 → 确认落库）、敏感列权限剔除导出以及同步/异步任务记录管理。

## 人工执行的 SQL

1. 建表（必选）：
   - `server/modules/impexp/sql/schema.sql`
2. 菜单、权限与字典（必选，可重复执行）：
   - `server/modules/impexp/sql/seed.sql`
3. 租户隔离（仅在启用 `tenant` 模块时执行）：
   - `server/modules/impexp/sql/tenant.sql`

## 模块注册与 Provider 接入

- 在 `server/modules/registry.go` 中注册 `impexp.New(fileMod.API())`（不传 `fileSvc` 时自动降级为仅内存/不落盘 `file_id`）。
- 各业务模块实现 `impexp/api.Provider` 接口，并通过 `impexpMod.RegisterProvider(p)` 或注入 `impexp/api.Registry` 完成注册。
- 导入超过 **500 行** 自动转异步任务；导出超过 **2000 行** 或请求带 `?async=1` 自动转异步任务。
- 通过 `file` 模块保存的导入原件、导出结果和错误回执默认保留 **7 天**（`ExpiresAt`）。
