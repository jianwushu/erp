package handler

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"base-admin/modules/workflow/internal/aispec"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/auth"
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

func currentIdent(c *gin.Context) (*auth.Identity, bool) {
	return auth.FromCtx(c.Request.Context())
}

func parseID(c *gin.Context, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param(param))
	if err != nil {
		return uuid.Nil, httpx.BadRequest("无效的 ID 参数")
	}
	return id, nil
}

func parsePage(c *gin.Context) httpx.PageQuery {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return httpx.PageQuery{Page: page, PageSize: size}
}

// ==================== 元数据与 AI 规范 ====================

func (h *Handler) ListExtensions(c *gin.Context) {
	httpx.OK(c, h.svc.ListExtensions(c.Query("bizType")))
}

func (h *Handler) ListOrgOptions(c *gin.Context) {
	data, err := h.svc.ListOrgOptions(c.Request.Context(), c.Query("keyword"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, data)
}

func (h *Handler) GetAISpec(c *gin.Context) {
	spec, err := aispec.Build(c.Request.Context(), h.svc, c.Query("bizType"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, spec)
}

func (h *Handler) ExecutePreload(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	var in service.PreloadInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.ExecutePreload(c.Request.Context(), ident, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 流程定义管理 ====================

func (h *Handler) ListDefinitions(c *gin.Context) {
	q := service.DefinitionQuery{
		PageQuery: parsePage(c),
		Keyword:   c.Query("keyword"),
		Category:  c.Query("category"),
		BizType:   c.Query("bizType"),
	}
	if s := c.Query("status"); s != "" {
		if v, err := strconv.Atoi(s); err == nil {
			st := int16(v)
			q.Status = &st
		}
	}
	res, err := h.svc.ListDefinitions(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetDefinition(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	def, err := h.svc.GetDefinitionForUser(c.Request.Context(), ident, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) CreateDefinition(c *gin.Context) {
	var in service.CreateDefinitionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	def, err := h.svc.CreateDefinition(c.Request.Context(), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) UpdateDefinition(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.UpdateDefinitionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	def, err := h.svc.UpdateDefinition(c.Request.Context(), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) SaveDesign(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.SaveDesignInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	def, issues, err := h.svc.SaveDesign(c.Request.Context(), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"definition": def, "issues": issues})
}

func (h *Handler) ValidateDesign(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.SaveDesignInput
	_ = c.ShouldBindJSON(&in)
	issues, err := h.svc.ValidateDesign(c.Request.Context(), id, &in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"valid": !engine.HasErrors(issues), "issues": issues})
}

func (h *Handler) PublishDefinition(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		AutoEnable bool `json:"autoEnable"`
	}
	body.AutoEnable = true
	_ = c.ShouldBindJSON(&body)
	def, err := h.svc.PublishDefinition(c.Request.Context(), id, body.AutoEnable)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) SetDefinitionStatus(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Status int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	if err := h.svc.SetDefinitionStatus(c.Request.Context(), id, body.Status); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"status": body.Status})
}

func (h *Handler) DeleteDefinition(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteDefinition(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ExportDefinition(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	pkg, err := h.svc.ExportDefinition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, pkg)
}

func (h *Handler) PreviewImport(c *gin.Context) {
	var pkg service.DefinitionPackage
	if err := c.ShouldBindJSON(&pkg); err != nil {
		httpx.Fail(c, httpx.BadRequest("JSON 格式解析失败: "+err.Error()))
		return
	}
	res, err := h.svc.PreviewImport(c.Request.Context(), pkg)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ImportDefinition(c *gin.Context) {
	var body struct {
		TargetID *uuid.UUID                `json:"targetId,omitempty"`
		Package  service.DefinitionPackage `json:"package"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest("JSON 格式解析失败: "+err.Error()))
		return
	}
	def, issues, err := h.svc.ImportDefinition(c.Request.Context(), body.Package, body.TargetID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"definition": def, "issues": issues})
}

func (h *Handler) PredictPath(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	def, err := h.svc.GetDefinitionForUser(c.Request.Context(), ident, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		FormData map[string]any `json:"formData"`
		UseDraft bool           `json:"useDraft"`
	}
	_ = c.ShouldBindJSON(&body)
	root := def.PublishedFlow.Root
	if (body.UseDraft || root == nil) && def.DraftFlow.Root != nil {
		root = def.DraftFlow.Root
	}
	httpx.OK(c, engine.PredictPath(root, body.FormData))
}

func (h *Handler) SimulateDefinition(c *gin.Context) {
	ident, _ := currentIdent(c)
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.SimulateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	res, err := h.svc.SimulateDefinition(c.Request.Context(), ident, id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 发起申请与实例流转 ====================

func (h *Handler) ListApplyCatalog(c *gin.Context) {
	ident, _ := currentIdent(c)
	list, err := h.svc.ListApplyCatalog(c.Request.Context(), ident)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) StartInstance(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	var in service.StartInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	inst, err := h.svc.StartInstance(c.Request.Context(), ident, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, inst)
}

func (h *Handler) ResubmitInstance(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Title         string              `json:"title"`
		Summary       string              `json:"summary"`
		FormData      map[string]any      `json:"formData"`
		SelfAssignees map[string][]string `json:"selfAssignees"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	inst, err := h.svc.ResubmitInstance(c.Request.Context(), ident, id, body.Title, body.Summary, body.FormData, body.SelfAssignees)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, inst)
}

func (h *Handler) GetInstanceDetail(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dto, err := h.svc.GetInstanceDetail(c.Request.Context(), ident, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, dto)
}

func (h *Handler) DeleteDraftInstance(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteDraftInstance(c.Request.Context(), ident, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DownloadAttachment(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	instID, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	fileID, err := parseID(c, "fileId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	data, name, mime, err := h.svc.ReadInstanceAttachment(c.Request.Context(), ident, instID, fileID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	disp := "attachment"
	if c.Query("inline") == "1" {
		disp = "inline"
	}
	c.Header("Content-Disposition", fmt.Sprintf("%s; filename*=UTF-8''%s", disp, url.QueryEscape(name)))
	c.Data(http.StatusOK, mime, data)
}

func (h *Handler) WithdrawInstance(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.svc.WithdrawInstance(c.Request.Context(), ident, id, body.Reason); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) RemindInstance(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.RemindInstance(c.Request.Context(), ident, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) TerminateInstance(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.svc.TerminateInstance(c.Request.Context(), ident, id, body.Reason); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) PurgeInstances(c *gin.Context) {
	var body struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	n, err := h.svc.PurgeInstances(c.Request.Context(), body.IDs)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": n})
}

func (h *Handler) ListMyInstances(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	uid := ident.UserID
	res, err := h.svc.ListInstances(c.Request.Context(), service.InstanceQuery{
		PageQuery:   parsePage(c),
		Keyword:     c.Query("keyword"),
		Status:      c.Query("status"),
		DefCode:     c.Query("defCode"),
		InitiatorID: &uid,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListInstances(c *gin.Context) {
	res, err := h.svc.ListInstances(c.Request.Context(), service.InstanceQuery{
		PageQuery: parsePage(c),
		Keyword:   c.Query("keyword"),
		Status:    c.Query("status"),
		DefCode:   c.Query("defCode"),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ExportInstances(c *gin.Context) {
	data, err := h.svc.ExportInstancesCSV(c.Request.Context(), service.InstanceQuery{
		Keyword: c.Query("keyword"),
		Status:  c.Query("status"),
		DefCode: c.Query("defCode"),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	name := url.QueryEscape(fmt.Sprintf("workflow_instances_%s.csv", time.Now().Format("20060102150405")))
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+name)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}

// ==================== 待办 / 已办 / 抄送 / 代理 ====================

func (h *Handler) GetCenterCounts(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	res, err := h.svc.GetCenterCounts(c.Request.Context(), ident.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListTodoTasks(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	res, err := h.svc.ListMyTasks(c.Request.Context(), ident.UserID, service.TaskQuery{
		PageQuery: parsePage(c),
		Keyword:   c.Query("keyword"),
	}, true)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListDoneTasks(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	res, err := h.svc.ListMyTasks(c.Request.Context(), ident.UserID, service.TaskQuery{
		PageQuery: parsePage(c),
		Keyword:   c.Query("keyword"),
		Status:    c.Query("status"),
	}, false)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) HandleTask(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.HandleTaskInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	inst, err := h.svc.HandleTask(c.Request.Context(), ident, id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, inst)
}

func (h *Handler) ListMyCC(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	unreadOnly := c.Query("unreadOnly") == "true" || c.Query("unreadOnly") == "1"
	res, err := h.svc.ListMyCC(c.Request.Context(), ident.UserID, service.TaskQuery{
		PageQuery: parsePage(c),
		Keyword:   c.Query("keyword"),
	}, unreadOnly)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) MarkCCRead(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.MarkCCRead(c.Request.Context(), ident.UserID, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ListMyDelegates(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	list, err := h.svc.ListMyDelegates(c.Request.Context(), ident.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) SaveDelegate(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	var id *uuid.UUID
	if raw := c.Param("id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, httpx.BadRequest("无效的代理 ID"))
			return
		}
		id = &parsed
	}
	var in service.DelegateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest(err.Error()))
		return
	}
	d, err := h.svc.SaveDelegate(c.Request.Context(), ident, id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, d)
}

func (h *Handler) DeleteDelegate(c *gin.Context) {
	ident, ok := currentIdent(c)
	if !ok {
		httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
		return
	}
	id, err := parseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteDelegate(c.Request.Context(), ident.UserID, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
