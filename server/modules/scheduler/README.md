# scheduler 模块（定时任务调度中心）

本模块负责统一调度各业务模块通过 `k.Ext.JobRegistry` 注册的定时任务，提供：
- 基于 `github.com/robfig/cron/v3` 的标准 5 段 Cron 调度与热重载；
- 任务定义、最近执行状态、执行日志均按租户隔离（`job_definition`、`job_run_log` 为租户表）；
- 基于 PostgreSQL Advisory Lock（`pg_try_advisory_lock`）的多实例防重复执行，锁键按「租户 + 任务」隔离；
- 任务定义管理（从注册任务下拉创建、Cron/超时/默认参数修改、启停、删除、带参数手动触发）、同步默认任务与执行日志分页查询；
- 单次执行超时控制（`timeout_sec`，默认 300 秒，最大 86400 秒），超时状态记为 `timeout`；
- 平台级任务（`Scope: platform`）仅在平台租户创建并在平台上下文（可跨租户）中执行。

## 配置参数

在 `config.yaml` 中可选配置：

```yaml
scheduler:
  timezone: Asia/Shanghai
  autoProvision: all       # all（默认）| platform | off
  autoProvisionStatus: 0   # 自动创建实例的默认状态：1启用 0停用（默认 0）
```

`autoProvision` 说明：
- `all`：启动时为所有启用且未过期租户补齐缺失任务实例；新建租户时通过 `TenantInitHook` 补齐；
- `platform`：仅平台租户自动补齐，其他租户在前台通过「新增任务」下拉创建；
- `off`：不自动创建，全部由前台下拉创建。
- 补齐只插入缺失的 `job_key`，不覆盖已有配置、不复活已软删除的任务；已存在任务始终保留租户自己的配置。

## 启用步骤

1. 在 `server/modules/registry.go` 中注册 `scheduler.New()`；
2. 人工执行 SQL：
   ```bash
   psql "$BA_DATABASE_DSN" -f server/modules/scheduler/sql/schema.sql
   psql "$BA_DATABASE_DSN" -f server/modules/scheduler/sql/tenant.sql   # 注册了 tenant 模块时执行
   psql "$BA_DATABASE_DSN" -f server/modules/scheduler/sql/seed.sql
   ```
3. 执行 `go run ./cmd/server --check` 验证通过后启动。

## 业务模块接入方式

业务模块在 `Setup(k *boot.Kernel)` 中向 `k.Ext.JobRegistry` 注册任务即可，注册项会自动成为前台「新增任务」下拉选项与参数表单描述：

```go
k.Ext.JobRegistry.Add(m.Name(), ext.Job{
    Key:         "demo.daily_check",
    Name:        "每日业务巡检",
    Description: "巡检当前租户的业务数据",
    DefaultCron: "0 2 * * *",
    Timeout:     5 * time.Minute, // 默认 300s，最大 24h
    Scope:       ext.JobScopeTenant, // 默认 tenant；平台级任务用 ext.JobScopePlatform
    Params: []ext.JobParam{
        {
            Key: "days", Label: "巡检天数", Type: "number", Required: false, Default: 7,
        },
    },
    Run: func(ctx context.Context, params map[string]any) error {
        // 租户任务：ctx 已绑定当前租户，直接使用 pgdb.DB(ctx) 即可；
        // 平台任务：ctx 已声明平台上下文，可跨租户查询。
        return nil
    },
})
```

注意事项：
- 调度器按「租户 × 任务」分别调度，`Run` 无需再调用 `tenant.Each`；
- `Params` 支持 `string | number | boolean | select | datetime`，服务端会按声明做必填/类型/枚举校验，参数序列化后上限 8KB；`number` 类型统一以 `float64` 传入 `Run`；
- `seed.sql` 新增了「任务新增」「同步默认任务」「任务删除」按钮权限，已有角色如需使用请到角色管理中重新授权；
- 业务任务必须响应 `ctx` 取消（数据库查询透传 ctx、循环检查 `ctx.Err()`），超时后调度器会取消上下文并记录 `timeout` 状态。
