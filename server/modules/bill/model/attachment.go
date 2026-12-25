package model

// 单据凭证/票据分类常量。
const (
	AttachmentCategoryContract       = "contract"        // 合同协议
	AttachmentCategoryInvoice        = "invoice"         // 发票凭证
	AttachmentCategoryDeliveryNote   = "delivery_note"   // 送货单/装箱单/物流回单
	AttachmentCategoryPaymentVoucher = "payment_voucher" // 收付款回单
	AttachmentCategoryQualityCert    = "quality_cert"    // 质检报告/合格证
	AttachmentCategoryECOrder        = "ec_order"        // 电商订单
	AttachmentCategoryReceiptTicket  = "receipt_ticket"  // 实体小票
	AttachmentCategoryOther          = "other"           // 其他附件
)

// IsValidAttachmentCategory 校验凭证/票据分类是否合法。
func IsValidAttachmentCategory(cat string) bool {
	switch cat {
	case AttachmentCategoryContract,
		AttachmentCategoryInvoice,
		AttachmentCategoryDeliveryNote,
		AttachmentCategoryPaymentVoucher,
		AttachmentCategoryQualityCert,
		AttachmentCategoryECOrder,
		AttachmentCategoryReceiptTicket,
		AttachmentCategoryOther:
		return true
	default:
		return false
	}
}
