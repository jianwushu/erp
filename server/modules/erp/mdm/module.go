package mdm

import (
	erpimpexp "base-admin/pkg/appkit/impexp"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mdm/internal/handler"
	mdmimpexp "base-admin/modules/erp/mdm/internal/impexp"
	mdmprint "base-admin/modules/erp/mdm/internal/print"
	"base-admin/modules/erp/mdm/internal/service"
	"base-admin/modules/erp/mdm/locales"
	fileapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 基础资料与 L4 仓库数据权限模块。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	impexpReg erpimpexp.Registry
}

// New 创建 mdm 模块实例，可选注入 impexp.Registry 以自动注册基础资料导入导出 Provider。
func New(impexpReg ...erpimpexp.Registry) *Module {
	var reg erpimpexp.Registry
	if len(impexpReg) > 0 {
		reg = impexpReg[0]
	}
	svc := service.New()
	return &Module{
		svc:       svc,
		h:         handler.New(svc),
		impexpReg: reg,
	}
}

// WithFileService 注入平台文件服务（用于物料图纸/主图及 BOM 工程图纸专属上传与删除）。
func (m *Module) WithFileService(svc fileapi.Service) *Module {
	m.svc.SetFileService(svc)
	return m
}

func (m *Module) Name() string { return "mdm" }

func (m *Module) DependsOn() []string { return []string{"core"} }

// API 返回供业务模块（inv/pur/sal/mfg/mcp）依赖的 mdm/api.Service。
func (m *Module) API() mdmapi.Service { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)
	mdmimpexp.Register(m.impexpReg, m.svc, mdmimpexp.Perms{
		CategoryImport:  PermCategoryImport,
		CategoryExport:  PermCategoryExport,
		UnitImport:      PermUnitImport,
		UnitExport:      PermUnitExport,
		ItemImport:      PermItemImport,
		ItemExport:      PermItemExport,
		SupplierImport:  PermSupplierImport,
		SupplierExport:  PermSupplierExport,
		CustomerImport:  PermCustomerImport,
		CustomerExport:  PermCustomerExport,
		WarehouseImport: PermWarehouseImport,
		WarehouseExport: PermWarehouseExport,
		BomImport:       PermBomImport,
		BomExport:       PermBomExport,
	})
	mdmprint.Register(k.Ext.PrintGateway.Get(), m.svc, PermItemList.Code, PermWarehouseList.Code)
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "mdm",
		SchemaFile: "server/modules/erp/mdm/sql/schema.sql",
		SeedFile:   "server/modules/erp/mdm/sql/seed.sql",
		TenantFile: "server/modules/erp/mdm/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "mdm_category",
				Columns: []string{"id", "cat_code", "cat_name", "parent_id", "ancestors", "date_fmt", "seq_len", "reset_policy", "allow_gap", "use_global_seq", "sort", "status"},
				Tenant:  true,
			},
			{
				Name:    "mdm_category_code_seq",
				Columns: []string{"id", "category_id", "scope_key", "seq", "updated_at"},
				Tenant:  true,
			},
			{
				Name:    "mdm_unit",
				Columns: []string{"id", "unit_code", "unit_name", "precision", "status"},
				Tenant:  true,
			},
			{
				Name:    "mdm_tax_rate",
				Columns: []string{"id", "tax_code", "tax_name", "rate", "is_default", "status"},
				Tenant:  true,
			},
			{
				Name:    "mdm_currency",
				Columns: []string{"id", "currency_code", "currency_name", "symbol", "exchange_rate", "is_base", "status"},
				Tenant:  true,
			},
			{
				Name:    "mdm_payment_term",
				Columns: []string{"id", "term_code", "term_name", "credit_days", "stages", "status"},
				Tenant:  true,
			},
			{
				Name: "mdm_item",
				Columns: []string{
					"id", "item_code", "item_name", "spec", "model", "barcode", "category_id",
					"item_type", "need_stock", "supply_type", "base_unit_id", "track_mode", "enable_expiry", "shelf_life_days", "need_inspect",
					"safety_stock", "min_stock", "max_stock", "lead_time_days",
					"ref_pur_price", "ref_sal_price", "std_cost", "std_labor_cost", "std_overhead_cost",
					"default_tax_rate_id", "default_wh_id", "cover_file_id", "ext_attrs", "status",
				},
				Tenant: true,
			},
			{
				Name:    "mdm_item_uom",
				Columns: []string{"id", "item_id", "unit_id", "conversion_rate", "barcode", "is_pur_default", "is_sal_default"},
				Tenant:  true,
			},
			{
				Name:    "mdm_item_image",
				Columns: []string{"id", "item_id", "file_id", "is_cover", "sort"},
				Tenant:  true,
			},
			{
				Name: "mdm_supplier",
				Columns: []string{
					"id", "supplier_code", "supplier_name", "short_name", "category", "grade", "credit_score",
					"status", "tax_no", "bank_name", "bank_account", "default_tax_rate_id", "currency_code",
					"payment_term_id", "owner_id", "dept_id",
				},
				Tenant: true,
			},
			{
				Name: "mdm_customer",
				Columns: []string{
					"id", "customer_code", "customer_name", "short_name", "category", "grade", "credit_score",
					"status", "credit_limit", "credit_days", "price_level", "tax_no", "bank_name", "bank_account",
					"default_tax_rate_id", "currency_code", "payment_term_id", "salesman_id", "dept_id",
				},
				Tenant: true,
			},
			{
				Name:    "mdm_partner_contact",
				Columns: []string{"id", "partner_type", "partner_id", "name", "title", "phone", "email", "is_default"},
				Tenant:  true,
			},
			{
				Name:    "mdm_partner_address",
				Columns: []string{"id", "partner_type", "partner_id", "label", "address", "receiver", "phone", "is_default"},
				Tenant:  true,
			},
			{
				Name:    "mdm_warehouse",
				Columns: []string{"id", "wh_code", "wh_name", "wh_type", "manager_id", "allow_negative", "enable_location", "status"},
				Tenant:  true,
			},
			{
				Name:    "mdm_location",
				Columns: []string{"id", "warehouse_id", "loc_code", "loc_name", "zone", "status"},
				Tenant:  true,
			},
			{
				Name:    "mdm_role_ext",
				Columns: []string{"id", "role_id", "all_warehouse"},
				Tenant:  true,
			},
			{
				Name:    "mdm_role_warehouse",
				Columns: []string{"id", "role_id", "warehouse_id"},
				Tenant:  true,
			},
			{
				Name: "mdm_bom",
				Columns: []string{
					"id", "bom_code", "parent_item_id", "bom_name", "bom_type", "version",
					"is_default", "base_qty", "effective_from", "effective_to", "doc_status",
					"cover_file_id", "source_bom_id", "custom_attrs", "remark",
				},
				Tenant: true,
			},
			{
				Name: "mdm_bom_item",
				Columns: []string{
					"id", "bom_id", "line_no", "child_item_id", "unit_id", "qty",
					"scrap_rate", "position_no", "is_key", "item_role", "option_group", "sort",
					"issue_wh_id", "child_bom_id", "remark",
				},
				Tenant: true,
			},
			{
				Name: "mdm_bom_substitute",
				Columns: []string{
					"id", "bom_id", "bom_item_id", "sub_item_id", "conversion_rate",
					"priority", "sub_type", "group_no", "status", "remark",
				},
				Tenant: true,
			},
			{
				Name:    "mdm_bom_image",
				Columns: []string{"id", "bom_id", "file_id", "tag", "caption", "version", "is_cover", "sort"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/mdm")

	// 精简只读下拉聚合（登录态可用，价格脱敏 + L4 仓权过滤）
	g.GET("/options", m.h.GetMdmOptions)
	g.GET("/options/items", m.h.PageItemOptions)

	// 物料分类
	g.GET("/categories", r.Perm(PermCategoryList), m.h.ListCategories)
	g.POST("/categories/preview", r.Perm(PermCategoryList), m.h.PreviewCategoryCode)
	g.POST("/categories", r.Perm(PermCategoryAdd), r.OperLog("物料分类", httpx.OpCreate), m.h.CreateCategory)
	g.PUT("/categories/:id", r.Perm(PermCategoryEdit), r.OperLog("物料分类", httpx.OpUpdate), m.h.UpdateCategory)
	g.DELETE("/categories/:id", r.Perm(PermCategoryRemove), r.OperLog("物料分类", httpx.OpDelete), m.h.DeleteCategory)

	// 计量单位
	g.GET("/units", r.Perm(PermUnitList), m.h.ListUnits)
	g.POST("/units", r.Perm(PermUnitAdd), r.OperLog("计量单位", httpx.OpCreate), m.h.CreateUnit)
	g.PUT("/units/:id", r.Perm(PermUnitEdit), r.OperLog("计量单位", httpx.OpUpdate), m.h.UpdateUnit)
	g.DELETE("/units/:id", r.Perm(PermUnitRemove), r.OperLog("计量单位", httpx.OpDelete), m.h.DeleteUnit)

	// 税率
	g.GET("/tax-rates", r.Perm(PermTaxRateList), m.h.ListTaxRates)
	g.POST("/tax-rates", r.Perm(PermTaxRateAdd), r.OperLog("税率档案", httpx.OpCreate), m.h.CreateTaxRate)
	g.PUT("/tax-rates/:id", r.Perm(PermTaxRateEdit), r.OperLog("税率档案", httpx.OpUpdate), m.h.UpdateTaxRate)
	g.DELETE("/tax-rates/:id", r.Perm(PermTaxRateRemove), r.OperLog("税率档案", httpx.OpDelete), m.h.DeleteTaxRate)

	// 币种
	g.GET("/currencies", r.Perm(PermCurrencyList), m.h.ListCurrencies)
	g.POST("/currencies", r.Perm(PermCurrencyAdd), r.OperLog("币种档案", httpx.OpCreate), m.h.CreateCurrency)
	g.PUT("/currencies/:id", r.Perm(PermCurrencyEdit), r.OperLog("币种档案", httpx.OpUpdate), m.h.UpdateCurrency)
	g.DELETE("/currencies/:id", r.Perm(PermCurrencyRemove), r.OperLog("币种档案", httpx.OpDelete), m.h.DeleteCurrency)

	// 结算条件
	g.GET("/payment-terms", r.Perm(PermPaymentTermList), m.h.ListPaymentTerms)
	g.POST("/payment-terms", r.Perm(PermPaymentTermAdd), r.OperLog("结算条件", httpx.OpCreate), m.h.CreatePaymentTerm)
	g.PUT("/payment-terms/:id", r.Perm(PermPaymentTermEdit), r.OperLog("结算条件", httpx.OpUpdate), m.h.UpdatePaymentTerm)
	g.DELETE("/payment-terms/:id", r.Perm(PermPaymentTermRemove), r.OperLog("结算条件", httpx.OpDelete), m.h.DeletePaymentTerm)

	// 物料档案
	g.GET("/items", r.Perm(PermItemList), m.h.ListItems)
	g.POST("/items", r.Perm(PermItemAdd), r.OperLog("物料档案", httpx.OpCreate), m.h.CreateItem)
	g.POST("/items/media", r.Perm(PermItemMediaUpload), r.OperLog("物料图纸上传", httpx.OpCreate), m.h.UploadItemMedia)
	g.DELETE("/items/media/:fileId", r.Perm(PermItemMediaDelete), r.OperLog("物料图纸删除", httpx.OpDelete), m.h.DeleteItemMedia)
	g.GET("/items/:id", r.Perm(PermItemList), m.h.GetItem)
	g.PUT("/items/:id", r.Perm(PermItemEdit), r.OperLog("物料档案", httpx.OpUpdate), m.h.UpdateItem)
	g.PUT("/items/:id/status", r.Perm(PermItemEdit), r.OperLog("物料状态", httpx.OpUpdate), m.h.UpdateItemStatus)
	g.DELETE("/items/:id", r.Perm(PermItemRemove), r.OperLog("物料档案", httpx.OpDelete), m.h.DeleteItem)

	// 供应商
	g.GET("/suppliers", r.Perm(PermSupplierList), m.h.ListSuppliers)
	g.POST("/suppliers", r.Perm(PermSupplierAdd), r.OperLog("供应商档案", httpx.OpCreate), m.h.CreateSupplier)
	g.GET("/suppliers/:id", r.Perm(PermSupplierList), m.h.GetSupplier)
	g.PUT("/suppliers/:id", r.Perm(PermSupplierEdit), r.OperLog("供应商档案", httpx.OpUpdate), m.h.UpdateSupplier)
	g.DELETE("/suppliers/:id", r.Perm(PermSupplierRemove), r.OperLog("供应商档案", httpx.OpDelete), m.h.DeleteSupplier)

	// 客户
	g.GET("/customers", r.Perm(PermCustomerList), m.h.ListCustomers)
	g.POST("/customers", r.Perm(PermCustomerAdd), r.OperLog("客户档案", httpx.OpCreate), m.h.CreateCustomer)
	g.GET("/customers/:id", r.Perm(PermCustomerList), m.h.GetCustomer)
	g.PUT("/customers/:id", r.Perm(PermCustomerEdit), r.OperLog("客户档案", httpx.OpUpdate), m.h.UpdateCustomer)
	g.DELETE("/customers/:id", r.Perm(PermCustomerRemove), r.OperLog("客户档案", httpx.OpDelete), m.h.DeleteCustomer)

	// 仓库与库位
	g.GET("/warehouses", r.Perm(PermWarehouseList), m.h.ListWarehouses)
	g.POST("/warehouses", r.Perm(PermWarehouseAdd), r.OperLog("仓库档案", httpx.OpCreate), m.h.CreateWarehouse)
	g.GET("/warehouses/:id", r.Perm(PermWarehouseList), m.h.GetWarehouse)
	g.PUT("/warehouses/:id", r.Perm(PermWarehouseEdit), r.OperLog("仓库档案", httpx.OpUpdate), m.h.UpdateWarehouse)
	g.DELETE("/warehouses/:id", r.Perm(PermWarehouseRemove), r.OperLog("仓库档案", httpx.OpDelete), m.h.DeleteWarehouse)

	g.GET("/locations", r.Perm(PermLocationList), m.h.ListLocations)
	g.POST("/locations", r.Perm(PermLocationAdd), r.OperLog("库位档案", httpx.OpCreate), m.h.CreateLocation)
	g.PUT("/locations/:id", r.Perm(PermLocationEdit), r.OperLog("库位档案", httpx.OpUpdate), m.h.UpdateLocation)
	g.DELETE("/locations/:id", r.Perm(PermLocationRemove), r.OperLog("库位档案", httpx.OpDelete), m.h.DeleteLocation)

	// L4 角色仓库权限
	g.GET("/role-warehouses", r.Perm(PermWhPermList), m.h.ListRoleWarehouses)
	g.GET("/role-warehouses/:roleId", r.Perm(PermWhPermList), m.h.GetRoleWarehouse)
	g.PUT("/role-warehouses/:roleId", r.Perm(PermWhPermEdit), r.OperLog("角色仓库权限", httpx.OpUpdate), m.h.UpdateRoleWarehouse)

	// BOM 物料清单（静态路由优先于 :id）
	g.GET("/boms", r.Perm(PermBomList), m.h.ListBoms)
	g.POST("/boms", r.Perm(PermBomAdd), r.OperLog("BOM 物料清单", httpx.OpCreate), m.h.CreateBom)
	g.POST("/boms/media", r.Perm(PermBomMediaUpload), r.OperLog("BOM图纸上传", httpx.OpCreate), m.h.UploadBomMedia)
	g.DELETE("/boms/media/:fileId", r.Perm(PermBomMediaDelete), r.OperLog("BOM图纸删除", httpx.OpDelete), m.h.DeleteBomMedia)
	g.GET("/boms/by-parent/:itemId", r.Perm(PermBomList), m.h.ListBomsByParent)
	g.GET("/boms/mindmap/by-item/:itemId", r.Perm(PermBomList), m.h.GetItemBomMindMap)
	g.POST("/boms/move-item", r.Perm(PermBomEdit), r.OperLog("BOM 移动子件", httpx.OpUpdate), m.h.MoveBomItem)
	g.GET("/boms/compare", r.Perm(PermBomList), m.h.CompareBoms)
	g.GET("/boms/where-used/:itemId", r.Perm(PermBomList), m.h.WhereUsedBom)
	g.GET("/boms/:id", r.Perm(PermBomList), m.h.GetBom)
	g.PUT("/boms/:id", r.Perm(PermBomEdit), r.OperLog("BOM 物料清单", httpx.OpUpdate), m.h.UpdateBom)
	g.DELETE("/boms/:id", r.Perm(PermBomRemove), r.OperLog("BOM 物料清单", httpx.OpDelete), m.h.DeleteBom)
	g.POST("/boms/:id/clone", r.Perm(PermBomAdd), r.OperLog("BOM 克隆派生", httpx.OpCreate), m.h.CloneBom)
	g.POST("/boms/:id/submit", r.Perm(PermBomEdit), r.OperLog("BOM 提交", httpx.OpUpdate), m.h.SubmitBom)
	g.POST("/boms/:id/audit", r.Perm(PermBomAudit), r.OperLog("BOM 审核", httpx.OpUpdate), m.h.AuditBom)
	g.POST("/boms/:id/unaudit", r.Perm(PermBomUnaudit), r.OperLog("BOM 反审核", httpx.OpUpdate), m.h.UnauditBom)
	g.POST("/boms/:id/void", r.Perm(PermBomEdit), r.OperLog("BOM 作废", httpx.OpUpdate), m.h.VoidBom)
	g.POST("/boms/:id/set-default", r.Perm(PermBomEdit), r.OperLog("BOM 设为默认", httpx.OpUpdate), m.h.SetDefaultBom)
	g.GET("/boms/:id/explode", r.Perm(PermBomList), m.h.ExplodeBom)
}
