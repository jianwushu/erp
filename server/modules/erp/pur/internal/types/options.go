package types

import (
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/erpkit/auditmeta"
)

// ==================== 入参 ====================

// SubmitReq 提交审批入参（可附审批说明）。
type SubmitReq struct {
	Comment string `json:"comment"`
}

// ==================== 出参 ====================

// RefOptionsResp 采购单据公用下拉选项：部门/人员 + 供应商/税率/币种/结算条件/物料/仓库(L4)/库位精简只读选项。
// 基础资料由 mdm 对外 api 提供精简字段，采购角色无需被授予 mdm 列表权限即可获取下拉数据。
type RefOptionsResp struct {
	auditmeta.OrgOptions
	Suppliers    []mdmapi.SupplierOption    `json:"suppliers"`
	TaxRates     []mdmapi.TaxRateInfo       `json:"taxRates"`
	Currencies   []mdmapi.CurrencyInfo      `json:"currencies"`
	PaymentTerms []mdmapi.PaymentTermOption `json:"paymentTerms"`
	Items        []mdmapi.ItemOption        `json:"items"`
	Warehouses   []mdmapi.WarehouseInfo     `json:"warehouses"`
	Locations    []mdmapi.LocationOption    `json:"locations"`
}
