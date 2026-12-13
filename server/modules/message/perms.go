package message

import "base-admin/pkg/appkit/authz"

var (
	PermInboxList     = authz.Perm{Code: "message:inbox:list", Name: "站内消息查询"}
	PermChannelList   = authz.Perm{Code: "message:channel:list", Name: "推送渠道查询"}
	PermChannelManage = authz.Perm{Code: "message:channel:manage", Name: "推送渠道管理"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermInboxList, PermChannelList, PermChannelManage}
}
