package scheduler

import (
	"context"

	"base-admin/modules/scheduler/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

type Module struct {
	svc *Service
	h   *handler
}

func New() *Module { return &Module{} }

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
	svc, err := newService(k, cfg)
	if err != nil {
		return err
	}
	m.svc = svc
	m.h = newHandler(m.svc)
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
		Tables: []schema.TableSpec{
			{
				Name: "job_definition",
				Columns: []string{
					"id", "job_key", "name", "cron_expr", "status",
					"last_run_at", "last_status", "last_duration_ms", "last_error", "remark", "version",
				},
				Tenant: false,
			},
			{
				Name: "job_run_log",
				Columns: []string{
					"id", "job_key", "job_name", "trigger_type", "status",
					"started_at", "finished_at", "duration_ms", "error_msg",
				},
				Tenant: false,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/scheduler")
	g.GET("/jobs", r.Perm(PermJobList), m.h.listJobs)
	g.PUT("/jobs/:id", r.Perm(PermJobEdit), r.OperLog("定时任务", httpx.OpUpdate), m.h.updateJob)
	g.POST("/jobs/:id/run", r.Perm(PermJobRun), r.OperLog("定时任务", httpx.OpOther), m.h.runJob)
	g.GET("/logs", r.Perm(PermLogList), m.h.listLogs)
}
