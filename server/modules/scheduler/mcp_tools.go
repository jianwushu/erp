package scheduler

import (
	"context"

	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
)

func clampSchedulerPage(page, pageSize int) httpx.PageQuery {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return httpx.PageQuery{Page: page, PageSize: pageSize}
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type listJobsIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"任务 Key 或名称关键词"`
		Status   *int16 `json:"status,omitempty" desc:"状态筛选：1 启用 / 0 停用"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"scheduler_job_list",
		"分页查询定时任务列表、Cron 表达式与最近执行结果（每页最多 50 条）",
		PermJobList,
		ext.RiskRead,
		func(ctx context.Context, in listJobsIn) (any, error) {
			pq := clampSchedulerPage(in.Page, in.PageSize)
			return m.svc.ListJobs(ctx, pq, in.Keyword, in.Status)
		},
	))

	type listLogsIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		JobKey   string `json:"jobKey,omitempty" desc:"任务 Key 关键词"`
		Status   string `json:"status,omitempty" desc:"执行状态筛选：success/failed/running"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"scheduler_log_list",
		"分页查询定时任务执行历史日志（每页最多 50 条）",
		PermLogList,
		ext.RiskRead,
		func(ctx context.Context, in listLogsIn) (any, error) {
			pq := clampSchedulerPage(in.Page, in.PageSize)
			return m.svc.ListLogs(ctx, pq, in.JobKey, in.Status)
		},
	))
}
