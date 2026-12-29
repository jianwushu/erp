package billtype

// 单据类型常量（唯一事实来源：docs/90-附录/91-术语与编码字典.md §2）。
// 规则：bill_type = 单据主表名，同时作为工作流 code、库存流水 bill_type、单据关系 src_type/tgt_type、编码规则键、导入导出 Provider 键。
const (
	// 基础资料 (mdm)
	MdmItem     = "mdm_item"
	MdmSupplier = "mdm_supplier"
	MdmCustomer = "mdm_customer"
	MdmBom      = "mdm_bom"

	// 采购管理 (pur)
	PurRequisition = "pur_requisition"
	PurPriceList   = "pur_price_list"
	PurPriceChange = "pur_price_change"
	PurRFQ         = "pur_rfq"
	PurRFQAward    = "pur_rfq_award"
	PurQuote       = "pur_quote"
	PurOrder       = "pur_order"
	PurOrderChange = "pur_order_change"
	PurReceive     = "pur_receive"
	PurReceipt     = "pur_receipt"
	PurShipment    = "pur_shipment"
	PurReturn      = "pur_return"

	// 销售管理 (sal)
	SalQuotation    = "sal_quotation"
	SalPriceList    = "sal_price_list"
	SalPriceChange  = "sal_price_change"
	SalOrder        = "sal_order"
	SalOrderChange  = "sal_order_change"
	SalOutbound     = "sal_outbound"
	SalShipment     = "sal_shipment"
	SalReturn       = "sal_return"

	// 库存管理 (inv)
	InvInit        = "inv_init"
	InvOtherIn     = "inv_other_in"
	InvOtherOut    = "inv_other_out"
	InvTransfer    = "inv_transfer"
	InvCountPlan   = "inv_count_plan"
	InvCount       = "inv_count"
	InvCountDiff   = "inv_count_diff"
	InvRequisition = "inv_requisition"

	// 生产管理 (mfg)
	MfgOrder       = "mfg_order"
	MfgOrderChange = "mfg_order_change"
	MfgPick        = "mfg_pick"
	MfgReturn      = "mfg_return"
	MfgReceipt     = "mfg_receipt"
)

// Meta 描述单据类型的基础元数据。
type Meta struct {
	Code         string
	Name         string
	Prefix       string
	Module       string
	HasInventory bool
}

var registry = map[string]Meta{
	MdmItem:        {Code: MdmItem, Name: "物料", Prefix: "ITM", Module: "mdm"},
	MdmSupplier:    {Code: MdmSupplier, Name: "供应商", Prefix: "SUP", Module: "mdm"},
	MdmCustomer:    {Code: MdmCustomer, Name: "客户", Prefix: "CUS", Module: "mdm"},
	MdmBom:         {Code: MdmBom, Name: "物料清单", Prefix: "BOM", Module: "mdm"},
	PurRequisition: {Code: PurRequisition, Name: "采购申请单", Prefix: "PR", Module: "pur"},
	PurPriceList:   {Code: PurPriceList, Name: "采购价目表", Prefix: "PPL", Module: "pur"},
	PurPriceChange: {Code: PurPriceChange, Name: "采购价目变更单", Prefix: "PPC", Module: "pur"},
	PurRFQ:         {Code: PurRFQ, Name: "采购询价单", Prefix: "RFQ", Module: "pur"},
	PurRFQAward:    {Code: PurRFQAward, Name: "采购询价定标", Prefix: "RFQ", Module: "pur"},
	PurQuote:       {Code: PurQuote, Name: "供应商报价单", Prefix: "PQ", Module: "pur"},
	PurOrder:       {Code: PurOrder, Name: "采购订单", Prefix: "PO", Module: "pur"},
	PurOrderChange: {Code: PurOrderChange, Name: "采购订单变更单", Prefix: "POC", Module: "pur"},
	PurReceive:     {Code: PurReceive, Name: "采购收料单", Prefix: "PRV", Module: "pur"},
	PurReceipt:     {Code: PurReceipt, Name: "采购入库单", Prefix: "GRN", Module: "pur", HasInventory: true},
	PurShipment:    {Code: PurShipment, Name: "采购发运单", Prefix: "PSH", Module: "pur"},
	PurReturn:      {Code: PurReturn, Name: "采购退料单", Prefix: "PRT", Module: "pur", HasInventory: true},
	SalQuotation:   {Code: SalQuotation, Name: "销售报价单", Prefix: "SQ", Module: "sal"},
	SalPriceList:   {Code: SalPriceList, Name: "销售价目表", Prefix: "SPL", Module: "sal"},
	SalPriceChange: {Code: SalPriceChange, Name: "销售价目变更单", Prefix: "SPC", Module: "sal"},
	SalOrder:       {Code: SalOrder, Name: "销售订单", Prefix: "SO", Module: "sal"},
	SalOrderChange: {Code: SalOrderChange, Name: "销售订单变更单", Prefix: "SOC", Module: "sal"},
	SalOutbound:    {Code: SalOutbound, Name: "销售出库单", Prefix: "SOT", Module: "sal", HasInventory: true},
	SalShipment:    {Code: SalShipment, Name: "发运物流单", Prefix: "SHP", Module: "sal"},
	SalReturn:      {Code: SalReturn, Name: "销售退货单", Prefix: "SRT", Module: "sal", HasInventory: true},
	InvInit:        {Code: InvInit, Name: "期初库存单", Prefix: "INI", Module: "inv", HasInventory: true},
	InvOtherIn:     {Code: InvOtherIn, Name: "其他入库单", Prefix: "OIN", Module: "inv", HasInventory: true},
	InvOtherOut:    {Code: InvOtherOut, Name: "其他出库单", Prefix: "OOT", Module: "inv", HasInventory: true},
	InvTransfer:    {Code: InvTransfer, Name: "调拨单", Prefix: "TRF", Module: "inv", HasInventory: true},
	InvCountPlan:   {Code: InvCountPlan, Name: "盘点方案", Prefix: "CNP", Module: "inv"},
	InvCount:       {Code: InvCount, Name: "盘点单", Prefix: "CNT", Module: "inv"},
	InvCountDiff:   {Code: InvCountDiff, Name: "盘盈盘亏单", Prefix: "CND", Module: "inv", HasInventory: true},
	InvRequisition: {Code: InvRequisition, Name: "领用申请单", Prefix: "IRQ", Module: "inv"},
	MfgOrder:       {Code: MfgOrder, Name: "生产订单", Prefix: "MO", Module: "mfg"},
	MfgOrderChange: {Code: MfgOrderChange, Name: "生产订单变更单", Prefix: "MOC", Module: "mfg"},
	MfgPick:        {Code: MfgPick, Name: "生产领料单", Prefix: "MPK", Module: "mfg", HasInventory: true},
	MfgReturn:      {Code: MfgReturn, Name: "生产退料单", Prefix: "MRT", Module: "mfg", HasInventory: true},
	MfgReceipt:     {Code: MfgReceipt, Name: "生产入库单", Prefix: "MRC", Module: "mfg", HasInventory: true},
}

// Lookup 查询单据类型元数据。
func Lookup(code string) (Meta, bool) {
	m, ok := registry[code]
	return m, ok
}

// IsValid 判断是否为已登记的单据类型。
func IsValid(code string) bool {
	_, ok := registry[code]
	return ok
}

// All 返回全部已登记的单据类型元数据副本。
func All() []Meta {
	out := make([]Meta, 0, len(registry))
	for _, m := range registry {
		out = append(out, m)
	}
	return out
}
