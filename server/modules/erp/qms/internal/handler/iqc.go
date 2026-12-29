package handler

import (
	"strconv"
	"strings"

	"base-admin/modules/erp/qms/internal/service"
	"base-admin/modules/erp/qms/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func parsePageParams(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	return page, pageSize
}

func parsePathUUID(c *gin.Context, name string) (uuid.UUID, error) {
	raw := strings.TrimSpace(c.Param(name))
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, httpx.BadRequest("无效的 ID: " + raw)
	}
	return id, nil
}

func parseOptionalUUID(raw, field string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, httpx.BadRequest("无效的 " + field)
	}
	return &id, nil
}

func parseOptionPage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = 10
	} else if size > 100 {
		size = 100
	}
	return page, size
}

// GetOptions 聚合 QMS IQC 页面下拉选项（供应商、物料、采购入库单）；支持 ?include=suppliers,items,receipts 按需裁剪。
func (h *Handler) GetOptions(c *gin.Context) {
	resp, err := h.svc.GetOptions(c.Request.Context(), c.Query("include"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// PageSupplierOptions GET /api/v1/qms/iqc/options/suppliers — 供应商增量分页只读选项。
func (h *Handler) PageSupplierOptions(c *gin.Context) {
	page, size := parseOptionPage(c)
	list, total, err := h.svc.PageSupplierOptions(c.Request.Context(), c.Query("keyword"), page, size)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{
		"list":     list,
		"total":    total,
		"page":     page,
		"pageSize": size,
		"hasMore":  int64(page*size) < total,
	})
}

// PageItemOptions GET /api/v1/qms/iqc/options/items — 物料增量分页只读选项。
func (h *Handler) PageItemOptions(c *gin.Context) {
	page, size := parseOptionPage(c)
	list, total, err := h.svc.PageItemOptions(c.Request.Context(), c.Query("keyword"), page, size)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{
		"list":     list,
		"total":    total,
		"page":     page,
		"pageSize": size,
		"hasMore":  int64(page*size) < total,
	})
}

// GetReceiptOption 查询采购入库单明细精简只读选项。
func (h *Handler) GetReceiptOption(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	resp, err := h.svc.GetReceiptOption(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

// ==================== AQL 抽样计算器 & 标准表 ====================

func (h *Handler) CalculateAQL(c *gin.Context) {
	var req types.AQLCalcReq
	if c.Request.Method == "GET" {
		_ = c.ShouldBindQuery(&req)
	} else if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("参数格式错误: "+err.Error()))
		return
	}
	res, err := h.svc.CalculatePlan(req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ReferenceTables(c *gin.Context) {
	httpx.OK(c, h.svc.GetReferenceTables())
}

// ==================== IQC 转移策略 ====================

func (h *Handler) ListRules(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	list, total, err := h.svc.ListRules(c.Request.Context(), types.RuleQuery{
		SupplierID:   supID,
		ItemID:       itemID,
		CurrentStage: c.Query("currentStage"),
		Keyword:      c.Query("keyword"),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) SaveRule(c *gin.Context) {
	var req types.SaveRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("参数格式错误: "+err.Error()))
		return
	}
	saved, err := h.svc.SaveRule(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, saved)
}

func (h *Handler) DeleteRule(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteRule(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// ==================== IQC 检验单 ====================

func (h *Handler) ListOrders(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	supID, err := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	list, total, err := h.svc.ListOrders(c.Request.Context(), types.OrderQuery{
		OrderNo:    c.Query("orderNo"),
		ReceiptNo:  c.Query("receiptNo"),
		SupplierID: supID,
		ItemID:     itemID,
		LotNo:      c.Query("lotNo"),
		Strictness: c.Query("strictness"),
		Status:     c.Query("status"),
		Result:     c.Query("result"),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) GetOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	item, err := h.svc.GetOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, item)
}

func (h *Handler) CreateOrder(c *gin.Context) {
	var req types.CreateOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("参数格式错误: "+err.Error()))
		return
	}
	created, err := h.svc.CreateOrder(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, created)
}

func (h *Handler) SubmitInspection(c *gin.Context) {
	var req types.InspectSubmitReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("参数格式错误: "+err.Error()))
		return
	}
	updated, err := h.svc.SubmitInspection(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, updated)
}

func (h *Handler) DeleteOrder(c *gin.Context) {
	id, err := parsePathUUID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteOrder(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ExportOrders(c *gin.Context) {
	supID, _ := parseOptionalUUID(c.Query("supplierId"), "supplierId")
	itemID, _ := parseOptionalUUID(c.Query("itemId"), "itemId")
	list, _, err := h.svc.ListOrders(c.Request.Context(), types.OrderQuery{
		OrderNo:    c.Query("orderNo"),
		ReceiptNo:  c.Query("receiptNo"),
		SupplierID: supID,
		ItemID:     itemID,
		LotNo:      c.Query("lotNo"),
		Strictness: c.Query("strictness"),
		Status:     c.Query("status"),
		Result:     c.Query("result"),
		NoLimit:    true,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	headers := []string{"检验单号", "关联入库单", "供应商", "物料编码", "物料名称", "来料批次", "来料批量", "检验水平", "AQL", "严格度", "字码", "抽样量", "Ac", "Re", "实抽数", "不良数", "判定结果", "样本序列号", "检验员", "检验时间", "转移说明"}
	rows := make([][]any, 0, len(list))
	for _, r := range list {
		inspectTime := ""
		if r.InspectTime != nil {
			inspectTime = r.InspectTime.Format("2006-01-02 15:04:05")
		}
		rows = append(rows, []any{
			r.OrderNo, r.ReceiptNo, r.SupplierName, r.ItemCode, r.ItemName,
			r.LotNo, r.LotQty.String(), r.InspectionLevel, r.AqlValue, r.Strictness,
			r.SampleCodeLetter, r.SampleSize, r.AcQty, r.ReQty, r.InspectedQty,
			r.DefectQty, r.Result, strings.Join(r.SampleSerialNos, ", "), r.Inspector, inspectTime, r.SwitchingLog,
		})
	}
	_ = writeXLSX(c, "IQC来料检验数据.xlsx", "IQC检验单", headers, rows)
}

// ==================== IQC 检验项模板 ====================

func (h *Handler) ListTemplates(c *gin.Context) {
	page, pageSize := parsePageParams(c)
	list, total, err := h.svc.ListTemplates(c.Request.Context(), types.TemplateQuery{
		ItemCode: c.Query("itemCode"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) GetTemplate(c *gin.Context) {
	item, err := h.svc.GetTemplateByItemCode(c.Request.Context(), c.Query("itemCode"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, item)
}

func (h *Handler) SaveTemplate(c *gin.Context) {
	var req types.SaveTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("参数格式错误: "+err.Error()))
		return
	}
	item, err := h.svc.SaveTemplate(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, item)
}

func (h *Handler) DeleteTemplate(c *gin.Context) {
	if err := h.svc.DeleteTemplate(c.Request.Context(), c.Query("itemCode")); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DownloadTemplateImportFile(c *gin.Context) {
	headers := []string{"物料类型IPN", "类别（来料、外观、尺寸、功能）", "检验项目", "检验要求（尺寸实测，mm）", "下限", "上限", "固定值", "检验方法", "工具", "建议抽样数目"}
	_ = writeXLSX(c, "IQC检验项导入模板.xlsx", "IQC检验项", headers, nil)
}

func (h *Handler) ImportTemplates(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("请上传 Excel 文件"))
		return
	}
	f, err := file.Open()
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("打开上传文件失败"))
		return
	}
	defer func() { _ = f.Close() }()
	rows, err := readXLSXRows(f)
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("解析文件失败，请上传 .xlsx 格式的 Excel 文件"))
		return
	}
	updateSupport := !strings.EqualFold(c.DefaultQuery("updateSupport", "true"), "false")
	msg, err := h.svc.ImportTemplates(c.Request.Context(), rows, updateSupport)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": msg})
}
