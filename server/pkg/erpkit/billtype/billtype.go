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
	PurRequisition  = "pur_requisition"
	PurRFQ          = "pur_rfq"
	PurQuote        = "pur_quote"
	PurCompare      = "pur_compare"
	PurPriceList    = "pur_price_list"
	PurOrder        = "pur_order"
	PurReceipt      = "pur_receipt"
	PurReturn       = "pur_return"
	PurSupplierEval = "pur_supplier_eval"

	// 销售管理 (sal)
	SalOpportunity  = "sal_opportunity"
	SalForecast     = "sal_forecast"
	SalQuotation    = "sal_quotation"
	SalPriceList    = "sal_price_list"
	SalOrder        = "sal_order"
	SalOutbound     = "sal_outbound"
	SalReturn       = "sal_return"
	SalCreditAdjust = "sal_credit_adjust"
	SalCustomerEval = "sal_customer_eval"

	// 库存管理 (inv)
	InvInit      = "inv_init"
	InvOtherIn   = "inv_other_in"
	InvOtherOut  = "inv_other_out"
	InvTransfer  = "inv_transfer"
	InvCountPlan = "inv_count_plan"
	InvCount     = "inv_count"
	InvCountDiff = "inv_count_diff"

	// 计划管理 (plan)
	PlanDemand = "plan_demand"
	PlanOrder  = "plan_order"

	// 生产管理 (mfg)
	MfgOrder   = "mfg_order"
	MfgPick    = "mfg_pick"
	MfgReturn  = "mfg_return"
	MfgReceipt = "mfg_receipt"

	// 财务接口 (fin)
	FinAP         = "fin_ap"
	FinAR         = "fin_ar"
	FinPayment    = "fin_payment"
	FinCollection = "fin_collection"
	FinVoucher    = "fin_voucher"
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
	MdmItem:         {Code: MdmItem, Name: "物料", Prefix: "ITM", Module: "mdm"},
	MdmSupplier:     {Code: MdmSupplier, Name: "供应商", Prefix: "SUP", Module: "mdm"},
	MdmCustomer:     {Code: MdmCustomer, Name: "客户", Prefix: "CUS", Module: "mdm"},
	MdmBom:          {Code: MdmBom, Name: "物料清单", Prefix: "BOM", Module: "mdm"},
	PurRequisition:  {Code: PurRequisition, Name: "采购申请单", Prefix: "PR", Module: "pur"},
	PurRFQ:          {Code: PurRFQ, Name: "询价单", Prefix: "RFQ", Module: "pur"},
	PurQuote:        {Code: PurQuote, Name: "供应商报价单", Prefix: "QT", Module: "pur"},
	PurCompare:      {Code: PurCompare, Name: "比价定标单", Prefix: "CMP", Module: "pur"},
	PurPriceList:    {Code: PurPriceList, Name: "采购价目表", Prefix: "PPL", Module: "pur"},
	PurOrder:        {Code: PurOrder, Name: "采购订单", Prefix: "PO", Module: "pur"},
	PurReceipt:      {Code: PurReceipt, Name: "采购入库单", Prefix: "GRN", Module: "pur", HasInventory: true},
	PurReturn:       {Code: PurReturn, Name: "采购退料单", Prefix: "PRT", Module: "pur", HasInventory: true},
	PurSupplierEval: {Code: PurSupplierEval, Name: "供应商考评单", Prefix: "SEV", Module: "pur"},
	SalOpportunity:  {Code: SalOpportunity, Name: "商机", Prefix: "OPP", Module: "sal"},
	SalForecast:     {Code: SalForecast, Name: "销售计划", Prefix: "SFC", Module: "sal"},
	SalQuotation:    {Code: SalQuotation, Name: "销售报价单", Prefix: "SQ", Module: "sal"},
	SalPriceList:    {Code: SalPriceList, Name: "销售价目表", Prefix: "SPL", Module: "sal"},
	SalOrder:        {Code: SalOrder, Name: "销售订单", Prefix: "SO", Module: "sal"},
	SalOutbound:     {Code: SalOutbound, Name: "销售出库单", Prefix: "SOT", Module: "sal", HasInventory: true},
	SalReturn:       {Code: SalReturn, Name: "销售退货单", Prefix: "SRT", Module: "sal", HasInventory: true},
	SalCreditAdjust: {Code: SalCreditAdjust, Name: "信用额度调整单", Prefix: "CRA", Module: "sal"},
	SalCustomerEval: {Code: SalCustomerEval, Name: "客户评价单", Prefix: "CEV", Module: "sal"},
	InvInit:         {Code: InvInit, Name: "期初库存单", Prefix: "INI", Module: "inv", HasInventory: true},
	InvOtherIn:      {Code: InvOtherIn, Name: "其他入库单", Prefix: "OIN", Module: "inv", HasInventory: true},
	InvOtherOut:     {Code: InvOtherOut, Name: "其他出库单", Prefix: "OOT", Module: "inv", HasInventory: true},
	InvTransfer:     {Code: InvTransfer, Name: "调拨单", Prefix: "TRF", Module: "inv", HasInventory: true},
	InvCountPlan:    {Code: InvCountPlan, Name: "盘点方案", Prefix: "CNP", Module: "inv"},
	InvCount:        {Code: InvCount, Name: "盘点单", Prefix: "CNT", Module: "inv"},
	InvCountDiff:    {Code: InvCountDiff, Name: "盘盈盘亏单", Prefix: "CND", Module: "inv", HasInventory: true},
	PlanDemand:      {Code: PlanDemand, Name: "需求单", Prefix: "DMD", Module: "plan"},
	PlanOrder:       {Code: PlanOrder, Name: "计划订单", Prefix: "PLO", Module: "plan"},
	MfgOrder:        {Code: MfgOrder, Name: "生产订单", Prefix: "MO", Module: "mfg"},
	MfgPick:         {Code: MfgPick, Name: "生产领料单", Prefix: "MPK", Module: "mfg", HasInventory: true},
	MfgReturn:       {Code: MfgReturn, Name: "生产退料单", Prefix: "MRT", Module: "mfg", HasInventory: true},
	MfgReceipt:      {Code: MfgReceipt, Name: "生产入库单", Prefix: "MRC", Module: "mfg", HasInventory: true},
	FinAP:           {Code: FinAP, Name: "应付单", Prefix: "AP", Module: "fin"},
	FinAR:           {Code: FinAR, Name: "应收单", Prefix: "AR", Module: "fin"},
	FinPayment:      {Code: FinPayment, Name: "付款单", Prefix: "PAY", Module: "fin"},
	FinCollection:   {Code: FinCollection, Name: "收款单", Prefix: "REC", Module: "fin"},
	FinVoucher:      {Code: FinVoucher, Name: "业务凭证", Prefix: "VCH", Module: "fin"},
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
