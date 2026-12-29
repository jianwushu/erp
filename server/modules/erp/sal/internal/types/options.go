package types

import (
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
)

// ==================== 入参 ====================

// SubmitReq 提交审批入参（可附审批说明）。
type SubmitReq struct {
	Comment string `json:"comment"`
}

// OrderStockPickFilter 销售订单库存选择器查询条件。
type OrderStockPickFilter struct {
	Keyword     string
	WarehouseID *uuid.UUID
	ItemID      *uuid.UUID
	OnlyNonZero bool
	Page        int
	PageSize    int
}

// ==================== 出参 ====================

// RefOptionsResp 销售单据公用下拉选项：部门/人员 + 客户/税率/币种/结算条件/物料/仓库(L4)/库位精简只读选项。
// 基础资料由 mdm 对外 api 提供精简字段，销售/仓管角色无需被授予 mdm 列表权限即可获取下拉数据。
type RefOptionsResp struct {
	auditmeta.OrgOptions
	Customers    []mdmapi.CustomerOption    `json:"customers"`
	TaxRates     []mdmapi.TaxRateInfo       `json:"taxRates"`
	Currencies   []mdmapi.CurrencyInfo      `json:"currencies"`
	PaymentTerms []mdmapi.PaymentTermOption `json:"paymentTerms"`
	Items        []mdmapi.ItemOption        `json:"items"`
	Warehouses   []mdmapi.WarehouseInfo     `json:"warehouses"`
	Locations    []mdmapi.LocationOption    `json:"locations"`
}
