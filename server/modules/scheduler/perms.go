package scheduler

import "base-admin/pkg/appkit/authz"

var (
	PermJobList = authz.Perm{Code: "scheduler:job:list", Name: "任务查询"}
	PermJobEdit = authz.Perm{Code: "scheduler:job:edit", Name: "任务修改"}
	PermJobRun  = authz.Perm{Code: "scheduler:job:run", Name: "任务立即执行"}
	PermLogList = authz.Perm{Code: "scheduler:log:list", Name: "执行日志查询"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermJobList, PermJobEdit, PermJobRun, PermLogList}
}
