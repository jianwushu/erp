package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/pur/internal/contract"
	printapi "base-admin/modules/print/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/mask"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ExportOrderContract 根据采购订单信息填充「紫辰微-采购合同模板.docx」，返回下载文件名与 docx 字节流。
// 数据权限（DataScope）与采购价格脱敏（erp:field:pur_price）由 GetOrder 统一执行；
// 供应商收款银行/账号按 erp:field:partner_contact（S3）校验后填充。
func (s *Service) ExportOrderContract(ctx context.Context, id uuid.UUID) (string, []byte, error) {
	doc, err := s.GetOrder(ctx, id)
	if err != nil {
		return "", nil, err
	}

	// 合同编号取自单据附件中生成的合同/票据编号（bill_voucher.doc_no），未生成时拦截下载
	contractNo := ""
	if s.bill != nil {
		if no, err := s.bill.LatestVoucherDocNo(ctx, billtype.PurOrder, doc.ID); err == nil {
			contractNo = strings.TrimSpace(no)
		}
	}
	if contractNo == "" {
		return "", nil, httpx.BadRequest("请先在附件中生成合同编号后再下载合同")
	}

	var bankName, bankAccount string
	if s.mdm != nil && doc.SupplierID != uuid.Nil && mask.HasFieldPerm(ctx, mask.PermPartnerContact, mask.S3) {
		if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, doc.SupplierID); err == nil && sup != nil {
			bankName = strings.TrimSpace(sup.BankName)
			bankAccount = strings.TrimSpace(sup.BankAccount)
		}
	}

	// 批量查询物料型号（mdm_item.model），与物料名称组合展示
	itemModelMap := make(map[uuid.UUID]string, len(doc.Items))
	if s.mdm != nil && len(doc.Items) > 0 {
		itemIDs := make([]uuid.UUID, 0, len(doc.Items))
		for _, it := range doc.Items {
			if it.ItemID != uuid.Nil {
				itemIDs = append(itemIDs, it.ItemID)
			}
		}
		if infos, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
			for itemID, info := range infos {
				if m := strings.TrimSpace(info.Model); m != "" {
					itemModelMap[itemID] = m
				}
			}
		}
	}

	defaultExp := ""
	if doc.ExpectedDate != nil {
		defaultExp = doc.ExpectedDate.Format("2006-01-02")
	}

	contractItems := make([]contract.OrderContractItem, 0, len(doc.Items))
	seenNames := make(map[string]struct{}, len(doc.Items))
	uniqueNames := make([]string, 0, len(doc.Items))
	for i, it := range doc.Items {
		name := strings.TrimSpace(it.ItemName)
		if name == "" {
			name = strings.TrimSpace(it.ItemCode)
		}
		if name != "" {
			if _, ok := seenNames[name]; !ok {
				seenNames[name] = struct{}{}
				uniqueNames = append(uniqueNames, name)
			}
		}
		modelText := name
		if m := itemModelMap[it.ItemID]; m != "" && !strings.Contains(modelText, m) {
			if modelText != "" {
				modelText = modelText + " " + m
			} else {
				modelText = m
			}
		}

		qtyStr := formatContractQty(it.Qty)
		if u := strings.TrimSpace(it.UnitName); u != "" {
			qtyStr += u
		}

		expDate := defaultExp
		if it.ExpectedDate != nil {
			expDate = it.ExpectedDate.Format("2006-01-02")
		}

		lineNo := it.LineNo
		if lineNo <= 0 {
			lineNo = i + 1
		}
		contractItems = append(contractItems, contract.OrderContractItem{
			LineNo:        lineNo,
			Model:         modelText,
			Spec:          strings.TrimSpace(it.Spec),
			Qty:           qtyStr,
			PriceWithTax:  formatContractMoney(it.PriceWithTax),
			AmountWithTax: formatContractMoney(it.AmountWithTax),
			ExpectedDate:  expDate,
		})
	}

	productSummary := ""
	if len(uniqueNames) > 0 {
		if len(uniqueNames) <= 3 {
			productSummary = strings.Join(uniqueNames, "、")
		} else {
			productSummary = strings.Join(uniqueNames[:3], "、") + "等"
		}
	}

	totalAmtStr := formatContractMoney(doc.TotalAmountWithTax)
	totalAmtUpper := "***"
	if doc.TotalAmountWithTax != nil {
		totalAmtUpper = printapi.ToChineseUpper(*doc.TotalAmountWithTax)
	}

	docxBytes, err := contract.RenderOrderContract(contract.OrderContractData{
		ContractNo:         contractNo,
		SignDate:           time.Now(),
		SupplierName:       doc.SupplierName,
		ProductSummary:     productSummary,
		Items:              contractItems,
		TotalQty:           formatContractQty(doc.TotalQty),
		TotalAmountWithTax: totalAmtStr,
		TotalAmountUpper:   totalAmtUpper,
		BankName:           bankName,
		BankAccount:        bankAccount,
	})
	if err != nil {
		return "", nil, err
	}

	filename := fmt.Sprintf("采购合同_%s.docx", contractNo)
	return filename, docxBytes, nil
}

func formatContractQty(v decimal.Decimal) string {
	s := v.String()
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

func formatContractMoney(v *decimal.Decimal) string {
	if v == nil {
		return "***"
	}
	return v.StringFixed(2)
}
