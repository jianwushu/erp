package mdm

import "base-admin/pkg/appkit/authz"

var (
	// 物料分类
	PermCategoryList   = authz.Perm{Code: "mdm:category:list", Name: "物料分类查询"}
	PermCategoryAdd    = authz.Perm{Code: "mdm:category:add", Name: "物料分类新增"}
	PermCategoryEdit   = authz.Perm{Code: "mdm:category:edit", Name: "物料分类编辑"}
	PermCategoryRemove = authz.Perm{Code: "mdm:category:remove", Name: "物料分类删除"}
	PermCategoryImport = authz.Perm{Code: "mdm:category:import", Name: "物料分类导入"}
	PermCategoryExport = authz.Perm{Code: "mdm:category:export", Name: "物料分类导出"}

	// 计量单位
	PermUnitList   = authz.Perm{Code: "mdm:unit:list", Name: "计量单位查询"}
	PermUnitAdd    = authz.Perm{Code: "mdm:unit:add", Name: "计量单位新增"}
	PermUnitEdit   = authz.Perm{Code: "mdm:unit:edit", Name: "计量单位编辑"}
	PermUnitRemove = authz.Perm{Code: "mdm:unit:remove", Name: "计量单位删除"}
	PermUnitImport = authz.Perm{Code: "mdm:unit:import", Name: "计量单位导入"}
	PermUnitExport = authz.Perm{Code: "mdm:unit:export", Name: "计量单位导出"}

	// 税率
	PermTaxRateList   = authz.Perm{Code: "mdm:tax_rate:list", Name: "税率查询"}
	PermTaxRateAdd    = authz.Perm{Code: "mdm:tax_rate:add", Name: "税率新增"}
	PermTaxRateEdit   = authz.Perm{Code: "mdm:tax_rate:edit", Name: "税率编辑"}
	PermTaxRateRemove = authz.Perm{Code: "mdm:tax_rate:remove", Name: "税率删除"}

	// 币种
	PermCurrencyList   = authz.Perm{Code: "mdm:currency:list", Name: "币种查询"}
	PermCurrencyAdd    = authz.Perm{Code: "mdm:currency:add", Name: "币种新增"}
	PermCurrencyEdit   = authz.Perm{Code: "mdm:currency:edit", Name: "币种编辑"}
	PermCurrencyRemove = authz.Perm{Code: "mdm:currency:remove", Name: "币种删除"}

	// 结算条件
	PermPaymentTermList   = authz.Perm{Code: "mdm:payment_term:list", Name: "结算条件查询"}
	PermPaymentTermAdd    = authz.Perm{Code: "mdm:payment_term:add", Name: "结算条件新增"}
	PermPaymentTermEdit   = authz.Perm{Code: "mdm:payment_term:edit", Name: "结算条件编辑"}
	PermPaymentTermRemove = authz.Perm{Code: "mdm:payment_term:remove", Name: "结算条件删除"}

	// 物料档案
	PermItemList        = authz.Perm{Code: "mdm:item:list", Name: "物料查询"}
	PermItemAdd         = authz.Perm{Code: "mdm:item:add", Name: "物料新增"}
	PermItemEdit        = authz.Perm{Code: "mdm:item:edit", Name: "物料编辑"}
	PermItemRemove      = authz.Perm{Code: "mdm:item:remove", Name: "物料删除"}
	PermItemImport      = authz.Perm{Code: "mdm:item:import", Name: "物料导入"}
	PermItemExport      = authz.Perm{Code: "mdm:item:export", Name: "物料导出"}
	PermItemMediaUpload = authz.Perm{Code: "mdm:item:media_upload", Name: "物料图纸/图片上传"}
	PermItemMediaDelete = authz.Perm{Code: "mdm:item:media_delete", Name: "物料图纸/图片删除"}

	// 供应商
	PermSupplierList   = authz.Perm{Code: "mdm:supplier:list", Name: "供应商查询"}
	PermSupplierAdd    = authz.Perm{Code: "mdm:supplier:add", Name: "供应商新增"}
	PermSupplierEdit   = authz.Perm{Code: "mdm:supplier:edit", Name: "供应商编辑"}
	PermSupplierRemove = authz.Perm{Code: "mdm:supplier:remove", Name: "供应商删除"}
	PermSupplierImport = authz.Perm{Code: "mdm:supplier:import", Name: "供应商导入"}
	PermSupplierExport = authz.Perm{Code: "mdm:supplier:export", Name: "供应商导出"}

	// 客户
	PermCustomerList   = authz.Perm{Code: "mdm:customer:list", Name: "客户查询"}
	PermCustomerAdd    = authz.Perm{Code: "mdm:customer:add", Name: "客户新增"}
	PermCustomerEdit   = authz.Perm{Code: "mdm:customer:edit", Name: "客户编辑"}
	PermCustomerRemove = authz.Perm{Code: "mdm:customer:remove", Name: "客户删除"}
	PermCustomerImport = authz.Perm{Code: "mdm:customer:import", Name: "客户导入"}
	PermCustomerExport = authz.Perm{Code: "mdm:customer:export", Name: "客户导出"}

	// 仓库
	PermWarehouseList   = authz.Perm{Code: "mdm:warehouse:list", Name: "仓库查询"}
	PermWarehouseAdd    = authz.Perm{Code: "mdm:warehouse:add", Name: "仓库新增"}
	PermWarehouseEdit   = authz.Perm{Code: "mdm:warehouse:edit", Name: "仓库编辑"}
	PermWarehouseRemove = authz.Perm{Code: "mdm:warehouse:remove", Name: "仓库删除"}
	PermWarehouseImport = authz.Perm{Code: "mdm:warehouse:import", Name: "仓库导入"}
	PermWarehouseExport = authz.Perm{Code: "mdm:warehouse:export", Name: "仓库导出"}

	// 库位
	PermLocationList   = authz.Perm{Code: "mdm:location:list", Name: "库位查询"}
	PermLocationAdd    = authz.Perm{Code: "mdm:location:add", Name: "库位新增"}
	PermLocationEdit   = authz.Perm{Code: "mdm:location:edit", Name: "库位编辑"}
	PermLocationRemove = authz.Perm{Code: "mdm:location:remove", Name: "库位删除"}

	// 角色仓库权限（L4）
	PermWhPermList = authz.Perm{Code: "mdm:wh_perm:list", Name: "仓库权限查询"}
	PermWhPermEdit = authz.Perm{Code: "mdm:wh_perm:edit", Name: "仓库权限编辑"}

	// BOM 物料清单
	PermBomList        = authz.Perm{Code: "mdm:bom:list", Name: "BOM 查询"}
	PermBomAdd         = authz.Perm{Code: "mdm:bom:add", Name: "BOM 新增"}
	PermBomEdit        = authz.Perm{Code: "mdm:bom:edit", Name: "BOM 编辑"}
	PermBomRemove      = authz.Perm{Code: "mdm:bom:remove", Name: "BOM 删除"}
	PermBomAudit       = authz.Perm{Code: "mdm:bom:audit", Name: "BOM 审核"}
	PermBomUnaudit     = authz.Perm{Code: "mdm:bom:unaudit", Name: "BOM 反审核"}
	PermBomImport      = authz.Perm{Code: "mdm:bom:import", Name: "BOM 导入"}
	PermBomExport      = authz.Perm{Code: "mdm:bom:export", Name: "BOM 导出"}
	PermBomMediaUpload = authz.Perm{Code: "mdm:bom:media_upload", Name: "BOM 图纸上传"}
	PermBomMediaDelete = authz.Perm{Code: "mdm:bom:media_delete", Name: "BOM 图纸删除"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermCategoryList, PermCategoryAdd, PermCategoryEdit, PermCategoryRemove, PermCategoryImport, PermCategoryExport,
		PermUnitList, PermUnitAdd, PermUnitEdit, PermUnitRemove, PermUnitImport, PermUnitExport,
		PermTaxRateList, PermTaxRateAdd, PermTaxRateEdit, PermTaxRateRemove,
		PermCurrencyList, PermCurrencyAdd, PermCurrencyEdit, PermCurrencyRemove,
		PermPaymentTermList, PermPaymentTermAdd, PermPaymentTermEdit, PermPaymentTermRemove,
		PermItemList, PermItemAdd, PermItemEdit, PermItemRemove, PermItemImport, PermItemExport, PermItemMediaUpload, PermItemMediaDelete,
		PermSupplierList, PermSupplierAdd, PermSupplierEdit, PermSupplierRemove, PermSupplierImport, PermSupplierExport,
		PermCustomerList, PermCustomerAdd, PermCustomerEdit, PermCustomerRemove, PermCustomerImport, PermCustomerExport,
		PermWarehouseList, PermWarehouseAdd, PermWarehouseEdit, PermWarehouseRemove, PermWarehouseImport, PermWarehouseExport,
		PermLocationList, PermLocationAdd, PermLocationEdit, PermLocationRemove,
		PermWhPermList, PermWhPermEdit,
		PermBomList, PermBomAdd, PermBomEdit, PermBomRemove, PermBomAudit, PermBomUnaudit, PermBomImport, PermBomExport, PermBomMediaUpload, PermBomMediaDelete,
	}
}
