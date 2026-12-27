# `scheduler` 定时任务调度中心模块

统一调度各业务模块通过 `k.Ext.JobRegistry` 注册的定时任务，基于 `robfig/cron/v3` 实现标准 5 段 Cron 调度、热重载、多实例防重、执行超时控制与日志追踪。

## 核心能力

- **租户隔离与平台级任务**：`job_definition` 与 `job_run_log` 为租户表，按「租户 × 任务」分别调度；`Scope: ext.JobScopePlatform` 任务仅在平台租户创建并在平台上下文运行（如全租户每日对账）。
- **多实例防重**：基于 PostgreSQL Advisory Lock（`pg_try_advisory_lock`），锁键按「租户 + 任务」隔离。
- **超时与手动触发**：支持配置单次执行超时 `timeout_sec`（默认 300s，上限 86400s），超时自动取消 `ctx` 并记录 `timeout` 状态；支持前台按参数描述表单手动触发及同步默认任务。
- **新租户自动补齐**：注册 `TenantInitHook`，新租户创建时按 `autoProvision` 策略幂等补齐缺失任务实例。

## 模块装配与依赖

- **依赖**：`DependsOn = ["core"]`。
- **装配**：在 `server/modules/registry.go` 中注册 `scheduler.New(coreMod.API())`（传入 `UserDirectory` 用于回填审计人与触发人姓名）。

## 配置参数（`config.yaml` 可选）

```yaml
scheduler:
  timezone: Asia/Shanghai
  autoProvision: all       # all（默认）| platform | off
  autoProvisionStatus: 0   # 自动创建实例的默认状态：1启用 0停用（默认 0）
```

- `all`：启动时及新建租户时为所有启用且未过期租户补齐缺失任务；`platform`：仅平台租户自动补齐；`off`：全部由前台手动创建。补齐只插入缺失 `job_key`，不覆盖已有配置或复活已软删除任务。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/scheduler/sql/schema.sql
psql "$DB_DSN" -f server/modules/scheduler/sql/tenant.sql   # 启用 tenant 模块时执行
psql "$DB_DSN" -f server/modules/scheduler/sql/seed.sql
```

- **数据表（2 张，均租户隔离）**：`job_definition`、`job_run_log`。
- **业务字典（2 组）**：`job_run_status`（`running / success / failed / skipped / timeout`）、`job_trigger_type`（`cron / manual`）。

## 权限码、路由、MCP 与前端

- **权限码（共 7 个）**：`scheduler:job:{list,create,edit,remove,run,sync}`、`scheduler:log:list`。
- **HTTP 路由（`/api/v1/scheduler`）**：`GET /job-types`、`GET/POST /jobs`、`PUT/DELETE /jobs/:id`、`POST /jobs/:id/run`、`POST /sync-jobs`、`GET /logs`。
- **MCP 工具（2 个）**：`scheduler_job_list`、`scheduler_log_list`。
- **前端（`web/src/modules/scheduler`）**：视图 `scheduler/jobs`（`JobListView.vue`）、`scheduler/logs`（`RunLogView.vue`），支持参数动态表单 `ParamForm.vue`。

## 业务模块接入方式

在业务模块 `Setup(k *boot.Kernel)` 中向 `k.Ext.JobRegistry` 注册即可：

```go
k.Ext.JobRegistry.Add(m.Name(), ext.Job{
    Key:         "demo.daily_check",
    Name:        "每日业务巡检",
    Description: "巡检当前租户的业务数据",
    DefaultCron: "0 2 * * *",
    Timeout:     5 * time.Minute,
    Scope:       ext.JobScopeTenant, // 平台级跨租户任务使用 ext.JobScopePlatform
    Params: []ext.JobParam{
        {Key: "days", Label: "巡检天数", Type: "number", Required: false, Default: 7},
    },
    Run: func(ctx context.Context, params map[string]any) error {
        // 租户任务 ctx 已绑定当前租户，直接使用 pgdb.DB(ctx)；必须响应 ctx 取消。
        return nil
    },
})
```

- 参数支持 `string | number | boolean | select | datetime`，序列化上限 8KB；`number` 类型以 `float64` 传入 `Run`。
