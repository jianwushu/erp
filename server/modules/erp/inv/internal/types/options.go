package types

import (
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/shopspring/decimal"
)

// ==================== 出参 ====================

// InvOptionsResp 库存业务页面下拉精简聚合选项（避免前端直接调用受权限码保护的 mdm 列表接口）。
// 支持通过 ?include=warehouses,locations,items,categories,users,depts,taxRates 按需裁剪；不传时默认返回全量。
type InvOptionsResp struct {
	Items      []mdmapi.ItemOption     `json:"items"`
	Warehouses []mdmapi.WarehouseInfo  `json:"warehouses"`
	Categories []mdmapi.CategoryOption `json:"categories"`
	Locations  []mdmapi.LocationOption `json:"locations"`
	Users      []auditmeta.UserOption  `json:"users"`
	Depts      []auditmeta.DeptOption  `json:"depts"`
	TaxRates   []mdmapi.TaxRateInfo    `json:"taxRates"`
}

// BatchStockOption 选批辅助选项（不含单价成本，严格受 L4 仓库过滤）。
type BatchStockOption struct {
	BatchNo      string          `json:"batchNo"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	Qty          decimal.Decimal `json:"qty"`
	MfgDate      string          `json:"mfgDate,omitempty"`
	ExpDate      string          `json:"expDate,omitempty"`
}

// SerialOption 选序列号辅助选项（不含成本，受 L4 仓库过滤）。
type SerialOption struct {
	SerialNo string `gorm:"column:serial_no" json:"serialNo"`
	BatchNo  string `gorm:"column:batch_no" json:"batchNo,omitempty"`
	Status   string `gorm:"column:status" json:"status"`
}
