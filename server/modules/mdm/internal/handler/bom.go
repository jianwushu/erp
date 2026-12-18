package handler

import (
	"strconv"
	"strings"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/internal/service"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func (h *Handler) ListBoms(c *gin.Context) {
	var q service.BomListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.Fail(c, httpx.BadRequest("查询参数格式错误"))
		return
	}
	res, err := h.svc.ListBoms(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.GetBomDetail(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateBom(c *gin.Context) {
	var req service.SaveBomReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.CreateBom(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UpdateBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveBomReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
		return
	}
	res, err := h.svc.UpdateBom(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) DeleteBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteBom(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SubmitBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.SubmitBom(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) AuditBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.AuditBom(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) UnauditBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.UnauditBom(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) VoidBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.VoidBom(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) SetDefaultBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.SetDefaultBom(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListBomsByParent(c *gin.Context) {
	itemID, ok := parseUUIDParam(c, "itemId")
	if !ok {
		return
	}
	res, err := h.svc.ListBomsByParent(c.Request.Context(), itemID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CompareBoms(c *gin.Context) {
	raw := strings.TrimSpace(c.Query("ids"))
	if raw == "" {
		httpx.Fail(c, httpx.BadRequest("请提供需要对比的 BOM ID 列表（ids=id1,id2）"))
		return
	}
	parts := strings.Split(raw, ",")
	ids := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" {
			continue
		}
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("BOM ID 格式无效: "+s))
			return
		}
		ids = append(ids, id)
	}
	res, err := h.svc.CompareBoms(c.Request.Context(), ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ExplodeBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	qty := decimal.NewFromInt(1)
	if rawQty := strings.TrimSpace(c.Query("qty")); rawQty != "" {
		parsed, err := decimal.NewFromString(rawQty)
		if err != nil || !parsed.GreaterThan(decimal.Zero) {
			httpx.Fail(c, httpx.BadRequest("qty 必须为大于 0 的数值"))
			return
		}
		qty = parsed
	}
	multiLevel := strings.EqualFold(c.Query("multiLevel"), "true") || c.Query("multiLevel") == "1"
	mergeSame := strings.EqualFold(c.Query("mergeSame"), "true") || c.Query("mergeSame") == "1"
	includeScrap := true
	if rawScrap := strings.TrimSpace(c.Query("includeScrap")); rawScrap != "" {
		includeScrap = !(strings.EqualFold(rawScrap, "false") || rawScrap == "0")
	}

	res, err := h.svc.ExplodeBom(c.Request.Context(), id, qty, mdmapi.BomExplodeOpts{
		MultiLevel:   multiLevel,
		MergeSame:    mergeSame,
		IncludeScrap: includeScrap,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) WhereUsedBom(c *gin.Context) {
	itemID, ok := parseUUIDParam(c, "itemId")
	if !ok {
		return
	}
	res, err := h.svc.WhereUsed(c.Request.Context(), itemID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func parseBomMindMapOpts(c *gin.Context) (service.BomMindMapOpts, error) {
	opts := service.BomMindMapOpts{
		MaxDepth:           6,
		IncludeVoided:      strings.EqualFold(c.Query("includeVoided"), "true") || c.Query("includeVoided") == "1",
		IncludeSubstitutes: true,
	}
	if rawSub := strings.TrimSpace(c.Query("includeSubstitutes")); rawSub != "" {
		opts.IncludeSubstitutes = !(strings.EqualFold(rawSub, "false") || rawSub == "0")
	}
	if rawDepth := strings.TrimSpace(c.Query("maxDepth")); rawDepth != "" {
		d, err := strconv.Atoi(rawDepth)
		if err != nil || d < 1 || d > 20 {
			return opts, httpx.BadRequest("maxDepth 必须为 1~20 的整数")
		}
		opts.MaxDepth = d
	}
	if rawBomID := strings.TrimSpace(c.Query("bomId")); rawBomID != "" {
		bid, err := uuid.Parse(rawBomID)
		if err != nil {
			return opts, httpx.BadRequest("bomId 格式无效")
		}
		opts.BomID = &bid
	}
	if rawOv := strings.TrimSpace(c.Query("childBomOverrides")); rawOv != "" {
		ov := make(map[uuid.UUID]uuid.UUID)
		for _, pair := range strings.Split(rawOv, ",") {
			kv := strings.Split(strings.TrimSpace(pair), ":")
			if len(kv) != 2 {
				continue
			}
			k, err1 := uuid.Parse(strings.TrimSpace(kv[0]))
			v, err2 := uuid.Parse(strings.TrimSpace(kv[1]))
			if err1 == nil && err2 == nil {
				ov[k] = v
			}
		}
		if len(ov) > 0 {
			opts.ChildBomOverrides = ov
		}
	}
	return opts, nil
}

func (h *Handler) GetItemBomMindMap(c *gin.Context) {
	itemID, ok := parseUUIDParam(c, "itemId")
	if !ok {
		return
	}
	opts, err := parseBomMindMapOpts(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetItemBomMindMap(c.Request.Context(), itemID, opts)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetBomMindMap(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	opts, err := parseBomMindMapOpts(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.GetBomMindMap(c.Request.Context(), id, opts)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CloneBom(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req service.CloneBomReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			httpx.Fail(c, httpx.BadRequest("请求参数格式错误"))
			return
		}
	}
	res, err := h.svc.CloneBom(c.Request.Context(), id, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}
