package handler

import (
	"fmt"
	"strings"

	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxSerialImportFileBytes = 25 << 20 // 25MB，可轻松承载 50w+ 序列号文件

func parsePoolIDParam(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(c.Param("poolId")))
	if err != nil || id == uuid.Nil {
		httpx.Fail(c, httpx.BadRequest("poolId 参数无效"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) ListSerialPool(c *gin.Context) {
	poolID, ok := parsePoolIDParam(c)
	if !ok {
		return
	}
	page, pageSize := parsePageParams(c)
	resp, err := h.svc.ListSerialPool(c.Request.Context(), poolID, c.Query("keyword"), page, pageSize)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func parseCSVUUIDs(raw string) ([]uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		id, err := uuid.Parse(p)
		if err != nil || id == uuid.Nil {
			return nil, httpx.BadRequest("excludePoolIds 参数无效")
		}
		out = append(out, id)
	}
	return out, nil
}

func (h *Handler) AppendSerialPool(c *gin.Context) {
	poolID, ok := parsePoolIDParam(c)
	if !ok {
		return
	}
	var req struct {
		SerialNos      []string    `json:"serialNos"`
		Text           string      `json:"text"`
		ExcludePoolIDs []uuid.UUID `json:"excludePoolIds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	inputs := req.SerialNos
	if strings.TrimSpace(req.Text) != "" {
		inputs = append(inputs, req.Text)
	}
	resp, err := h.svc.AppendSerialPool(c.Request.Context(), poolID, inputs, req.ExcludePoolIDs...)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ImportSerialPool(c *gin.Context) {
	poolID, ok := parsePoolIDParam(c)
	if !ok {
		return
	}
	excludePoolIDs, err := parseCSVUUIDs(c.PostForm("excludePoolIds"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	fh, err := c.FormFile("file")
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("请上传序列号文件（字段名 file）"))
		return
	}
	if fh.Size > maxSerialImportFileBytes {
		httpx.Fail(c, httpx.BadRequest("文件过大，单个文件不能超过 25MB"))
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("打开上传文件失败"))
		return
	}
	defer f.Close()

	resp, err := h.svc.ImportSerialPool(c.Request.Context(), poolID, fh.Filename, f, excludePoolIDs...)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListInStockSerialOptions(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	excludePoolID, err := parseOptionalUUID(c.Query("excludePoolId"), "excludePoolId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	excludePoolIDs, err := parseCSVUUIDs(c.Query("excludePoolIds"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	list, total, err := h.svc.ListInStockSerialOptions(c.Request.Context(), invtypes.InStockSerialQuery{
		WarehouseID:    whID,
		ItemID:         itemID,
		Keyword:        strings.TrimSpace(c.Query("keyword")),
		ExcludePoolID:  excludePoolID,
		ExcludePoolIDs: excludePoolIDs,
		Page:           page,
		PageSize:       pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, list, total, page, pageSize)
}

func (h *Handler) PickInStockSerials(c *gin.Context) {
	poolID, ok := parsePoolIDParam(c)
	if !ok {
		return
	}
	var req invtypes.PickInStockSerialReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	resp, err := h.svc.PickInStockSerials(c.Request.Context(), poolID, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ValidateSerialPool(c *gin.Context) {
	poolID, ok := parsePoolIDParam(c)
	if !ok {
		return
	}
	var req invtypes.ValidateSerialPoolReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	resp, err := h.svc.ValidateSerialPool(c.Request.Context(), poolID, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) RemoveSerialPoolItems(c *gin.Context) {
	poolID, ok := parsePoolIDParam(c)
	if !ok {
		return
	}
	var req struct {
		SerialNos []string `json:"serialNos"`
		ClearAll  bool     `json:"clearAll"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数无效"))
		return
	}
	resp, err := h.svc.RemoveSerialPoolItems(c.Request.Context(), poolID, req.SerialNos, req.ClearAll)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ExportSerialPool(c *gin.Context) {
	poolID, ok := parsePoolIDParam(c)
	if !ok {
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="serials_%s.csv"`, poolID.String()[:8]))
	if err := h.svc.ExportSerialPoolCSV(c.Request.Context(), poolID, c.Writer); err != nil {
		httpx.Fail(c, err)
		return
	}
}
