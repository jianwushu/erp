package qms

import "base-admin/pkg/appkit/authz"

var (
	PermIQCList           = authz.Perm{Code: "qms:iqc:list", Name: "IQC 检验单查询"}
	PermIQCAdd            = authz.Perm{Code: "qms:iqc:add", Name: "新建 IQC 检验单"}
	PermIQCInspect        = authz.Perm{Code: "qms:iqc:inspect", Name: "录入 IQC 检验结果"}
	PermIQCRemove         = authz.Perm{Code: "qms:iqc:remove", Name: "删除 IQC 检验单"}
	PermIQCExport         = authz.Perm{Code: "qms:iqc:export", Name: "导出 IQC 检验单"}
	PermIQCRuleList       = authz.Perm{Code: "qms:iqc_rule:list", Name: "IQC 转移策略查询"}
	PermIQCRuleSave       = authz.Perm{Code: "qms:iqc_rule:save", Name: "配置 IQC 转移策略"}
	PermIQCRuleRemove     = authz.Perm{Code: "qms:iqc_rule:remove", Name: "删除 IQC 转移策略"}
	PermIQCTemplateList   = authz.Perm{Code: "qms:iqc_template:list", Name: "IQC 检验项模板查询"}
	PermIQCTemplateSave   = authz.Perm{Code: "qms:iqc_template:save", Name: "保存 IQC 检验项模板"}
	PermIQCTemplateRemove = authz.Perm{Code: "qms:iqc_template:remove", Name: "删除 IQC 检验项模板"}
	PermIQCTemplateImport = authz.Perm{Code: "qms:iqc_template:import", Name: "导入 IQC 检验项模板"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermIQCList,
		PermIQCAdd,
		PermIQCInspect,
		PermIQCRemove,
		PermIQCExport,
		PermIQCRuleList,
		PermIQCRuleSave,
		PermIQCRuleRemove,
		PermIQCTemplateList,
		PermIQCTemplateSave,
		PermIQCTemplateRemove,
		PermIQCTemplateImport,
	}
}
