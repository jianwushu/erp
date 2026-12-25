package scheduler

import (
	"context"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/scheduler/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

type Module struct {
	svc     *Service
	h       *handler
	userDir coreapi.UserDirectory
}

func New(userDirs ...coreapi.UserDirectory) *Module {
	var userDir coreapi.UserDirectory
	if len(userDirs) > 0 {
		userDir = userDirs[0]
	}
	return &Module{userDir: userDir}
}

func (m *Module) Name() string { return "scheduler" }

func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	cfg := Config{Timezone: defaultTimezone}
	if err := k.Config.Section(m.Name(), &cfg); err != nil {
		return err
	}
	svc, err := newService(k, cfg, m.userDir)
	if err != nil {
		return err
	}
	m.svc = svc
	m.h = newHandler(m.svc)
	// 新建租户时按 autoProvision 配置补齐默认任务实例（事务内执行）。
	k.Ext.TenantInitHook.Add(m.Name(), m.svc.InitTenant)
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Start(ctx context.Context) error {
	return m.svc.Start(ctx)
}

func (m *Module) Stop(ctx context.Context) error {
	return m.svc.Stop(ctx)
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "scheduler",
		SchemaFile: "server/modules/scheduler/sql/schema.sql",
		SeedFile:   "server/modules/scheduler/sql/seed.sql",
		TenantFile: "server/modules/scheduler/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name: "job_definition",
				Columns: []string{
					"id", "job_key", "name", "cron_expr", "status", "timeout_sec", "params",
					"last_run_at", "last_status", "last_duration_ms", "last_error", "remark", "version",
				},
				Tenant: true,
			},
			{
				Name: "job_run_log",
				Columns: []string{
					"id", "job_key", "job_name", "trigger_type", "status", "params", "timeout_sec", "triggered_by",
					"started_at", "finished_at", "duration_ms", "error_msg",
				},
				Tenant: true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/scheduler")
	g.GET("/job-types", r.Perm(PermJobList), m.h.listJobTypes)
	g.GET("/jobs", r.Perm(PermJobList), m.h.listJobs)
	g.POST("/jobs", r.Perm(PermJobCreate), r.OperLog("定时任务", httpx.OpCreate), m.h.createJob)
	g.PUT("/jobs/:id", r.Perm(PermJobEdit), r.OperLog("定时任务", httpx.OpUpdate), m.h.updateJob)
	g.DELETE("/jobs/:id", r.Perm(PermJobRemove), r.OperLog("定时任务", httpx.OpDelete), m.h.deleteJob)
	g.POST("/jobs/:id/run", r.Perm(PermJobRun), r.OperLog("定时任务", httpx.OpOther), m.h.runJob)
	g.POST("/sync-jobs", r.Perm(PermJobSync), r.OperLog("定时任务", httpx.OpOther), m.h.syncJobs)
	g.GET("/logs", r.Perm(PermLogList), m.h.listLogs)
}
