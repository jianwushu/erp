package file

import "base-admin/pkg/appkit/authz"

var (
	PermFileList   = authz.Perm{Code: "file:list", Name: "附件查询"}
	PermFileUpload = authz.Perm{Code: "file:upload", Name: "附件上传"}
	PermFileRemove = authz.Perm{Code: "file:remove", Name: "附件删除"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermFileList, PermFileUpload, PermFileRemove}
}
