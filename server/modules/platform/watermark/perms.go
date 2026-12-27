package watermark

import "base-admin/pkg/appkit/authz"

var (
	PermWatermarkView = authz.Perm{Code: "watermark:config:view", Name: "查看水印配置"}
	PermWatermarkEdit = authz.Perm{Code: "watermark:config:edit", Name: "修改水印配置"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermWatermarkView, PermWatermarkEdit}
}
