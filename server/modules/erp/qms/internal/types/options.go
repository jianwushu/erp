package types

import (
	mdmapi "base-admin/modules/erp/mdm/api"
	purapi "base-admin/modules/erp/pur/api"
)

// ==================== 出参 ====================

// IQCOptionsResp QMS IQC 页面聚合精简只读下拉选项（避免前端直接调用受权限码保护的 mdm/pur 列表接口）。
type IQCOptionsResp struct {
	Suppliers []mdmapi.SupplierOption `json:"suppliers"`
	Items     []mdmapi.ItemOption     `json:"items"`
	Receipts  []purapi.ReceiptOption  `json:"receipts"`
}
