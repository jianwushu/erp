package scheduler

import "base-admin/pkg/appkit/authz"

var (
	PermJobList   = authz.Perm{Code: "scheduler:job:list", Name: "任务查询"}
	PermJobCreate = authz.Perm{Code: "scheduler:job:create", Name: "任务新增"}
	PermJobEdit   = authz.Perm{Code: "scheduler:job:edit", Name: "任务修改"}
	PermJobRemove = authz.Perm{Code: "scheduler:job:remove", Name: "任务删除"}
	PermJobRun    = authz.Perm{Code: "scheduler:job:run", Name: "任务立即执行"}
	PermJobSync   = authz.Perm{Code: "scheduler:job:sync", Name: "同步默认任务"}
	PermLogList   = authz.Perm{Code: "scheduler:log:list", Name: "执行日志查询"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermJobList, PermJobCreate, PermJobEdit, PermJobRemove, PermJobRun, PermJobSync, PermLogList}
}
