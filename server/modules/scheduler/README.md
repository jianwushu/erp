# scheduler 模块（定时任务调度中心）

本模块负责统一调度各业务模块通过 `k.Ext.JobRegistry` 注册的定时任务，提供：
- 基于 `github.com/robfig/cron/v3` 的标准 5 段 Cron 调度与热重载；
- 基于 PostgreSQL Advisory Lock（`pg_try_advisory_lock`）的多实例防重复执行；
- 任务定义管理（Cron 修改、启停、手动立即触发）与执行日志分页查询；
- `job_definition`、`job_run_log` 为全局系统表（非租户表），业务任务内部通过 `tenant.Each` 遍历租户执行。

## 配置参数

在 `config.yaml` 中可选配置（缺省时使用 `Asia/Shanghai`）：

```yaml
scheduler:
  timezone: Asia/Shanghai
```

## 启用步骤

1. 在 `server/modules/registry.go` 中注册 `scheduler.New()`；
2. 人工执行 SQL：
   ```bash
   psql "$BA_DATABASE_DSN" -f server/modules/scheduler/sql/schema.sql
   psql "$BA_DATABASE_DSN" -f server/modules/scheduler/sql/seed.sql
   ```
3. 执行 `go run ./cmd/server --check` 验证通过后启动。

## 业务模块接入方式

业务模块在 `Setup(k *boot.Kernel)` 中向 `k.Ext.JobRegistry` 注册任务即可：

```go
k.Ext.JobRegistry.Add(m.Name(), ext.Job{
    Key:         "erp.demo.daily_check",
    Name:        "每日业务巡检",
    DefaultCron: "0 2 * * *",
    Run: func(ctx context.Context) error {
        return tenant.Each(ctx, func(tctx context.Context) error {
            // 逐租户执行业务逻辑
            return nil
        })
    },
})
```
