package types

import (
	mdmapi "base-admin/modules/erp/mdm/api"
	"github.com/google/uuid"
)

// ============================================================================
// 出参（Option / Resp）
// ============================================================================

// UnitOption 计量单位精简选项。
type UnitOption struct {
	ID        uuid.UUID `json:"id"`
	UnitCode  string    `json:"unitCode"`
	UnitName  string    `json:"unitName"`
	Precision int16     `json:"precision"`
	Status    string    `json:"status"`
}

// MdmOptionsResp MDM 内部页面公共精简只读下拉聚合。
type MdmOptionsResp struct {
	Categories   []mdmapi.CategoryOption    `json:"categories"`
	Units        []UnitOption               `json:"units"`
	TaxRates     []mdmapi.TaxRateInfo       `json:"taxRates"`
	Currencies   []mdmapi.CurrencyInfo      `json:"currencies"`
	PaymentTerms []mdmapi.PaymentTermOption `json:"paymentTerms"`
	Warehouses   []mdmapi.WarehouseInfo     `json:"warehouses"`
	Locations    []mdmapi.LocationOption    `json:"locations"`
	Items        []mdmapi.ItemOption        `json:"items"`
}
