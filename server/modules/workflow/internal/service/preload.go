package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"

	"github.com/google/uuid"
)

// PreloadInput 前端发起页实时请求预加载数据的入参。
type PreloadInput struct {
	DefCode  string         `json:"defCode"`
	BizType  string         `json:"bizType"`
	Keys     []string       `json:"keys"` // 为空时按表单定义加载，否则仅加载指定 DataLoader key
	Params   map[string]any `json:"params,omitempty"`
	FormData map[string]any `json:"formData,omitempty"`
}

// PreloadItem 单个预加载数据源的结果（允许局部降级容错，不阻断整体渲染）。
type PreloadItem struct {
	Key   string         `json:"key"`
	Data  map[string]any `json:"data,omitempty"`
	Error string         `json:"error,omitempty"`
}

// ExecutePreload 为当前登录发起人执行一个或多个已注册的 DataLoader（发起人身份强制取自 auth.Identity）。
func (s *Service) ExecutePreload(ctx context.Context, ident *auth.Identity, in PreloadInput) ([]PreloadItem, error) {
	if ident == nil || ident.UserID == uuid.Nil {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	var deptID *uuid.UUID
	if s.org != nil {
		if u, err := s.org.UserBriefByID(ctx, ident.UserID); err == nil && u != nil {
			deptID = u.DeptID
		}
	}
	results := make([]PreloadItem, 0, len(in.Keys))
	for _, rawKey := range in.Keys {
		key := strings.TrimSpace(rawKey)
		if key == "" {
			continue
		}
		loader, ok := s.getDataLoader(key)
		if !ok {
			results = append(results, PreloadItem{Key: key, Error: fmt.Sprintf("预加载数据源 %q 未注册", key)})
			continue
		}
		data, err := loader.Load(ctx, wfapi.DataLoaderRequest{
			InitiatorID: ident.UserID,
			DeptID:      deptID,
			BizType:     in.BizType,
			DefCode:     in.DefCode,
			Params:      in.Params,
			FormData:    in.FormData,
		})
		if err != nil {
			results = append(results, PreloadItem{Key: key, Error: err.Error()})
			continue
		}
		results = append(results, PreloadItem{Key: key, Data: data})
	}
	return results, nil
}

// snapshotPreloadFields 在提交审批瞬间由服务端二次拉取所有带 SnapshotOnSubmit 的预加载字段并固化进 formData，
// 防止前端伪造，并保证历史审批单永久保留提交时的真实指标值。
func (s *Service) snapshotPreloadFields(
	ctx context.Context,
	initiatorID uuid.UUID,
	deptID *uuid.UUID,
	defCode, bizType string,
	schema []wfapi.FormField,
	formData map[string]any,
) error {
	if formData == nil {
		return nil
	}
	cache := make(map[string]map[string]any)
	for _, f := range schema {
		if f.Preload == nil || !f.Preload.SnapshotOnSubmit || strings.TrimSpace(f.Preload.Key) == "" {
			continue
		}
		key := strings.TrimSpace(f.Preload.Key)
		data, cached := cache[key]
		if !cached {
			loader, ok := s.getDataLoader(key)
			if !ok {
				if f.Preload.RequiredOnLoad {
					return httpx.BadRequest(fmt.Sprintf("预加载数据源 %q 未注册", key))
				}
				continue
			}
			var err error
			data, err = loader.Load(ctx, wfapi.DataLoaderRequest{
				InitiatorID: initiatorID,
				DeptID:      deptID,
				BizType:     bizType,
				DefCode:     defCode,
				Params:      f.Preload.Params,
				FormData:    formData,
			})
			if err != nil {
				if f.Preload.RequiredOnLoad {
					return httpx.BadRequest(fmt.Sprintf("加载「%s」失败: %v", f.Label, err))
				}
				continue
			}
			cache[key] = data
		}
		if f.Preload.Path == "" {
			formData[f.Key] = data
		} else if v, ok := extractMapPath(data, f.Preload.Path); ok {
			formData[f.Key] = v
		}
	}
	return nil
}

func extractMapPath(data map[string]any, path string) (any, bool) {
	if data == nil || path == "" {
		return nil, false
	}
	if v, ok := data[path]; ok {
		return v, true
	}
	var cur any = data
	for _, p := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := m[p]
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// bindFormAttachments 提取表单中可编辑的 attachment 字段文件 ID，并绑定到 platform/file 归属该流程实例。
// 只读附件字段（如来自 ERP 业务单据的只读引用附件）不改写原文件归属，防止覆盖原业务单据的 biz_type/biz_id。
func (s *Service) bindFormAttachments(ctx context.Context, instanceID uuid.UUID, schema []wfapi.FormField, formData map[string]any) error {
	if s.files == nil || formData == nil {
		return nil
	}
	var fileIDs []uuid.UUID
	seen := make(map[uuid.UUID]bool)
	for _, f := range schema {
		if f.Type != "attachment" || f.Readonly {
			continue
		}
		refs := parseAttachmentRefs(formData[f.Key])
		for _, ref := range refs {
			if ref.FileID != uuid.Nil && !seen[ref.FileID] {
				seen[ref.FileID] = true
				fileIDs = append(fileIDs, ref.FileID)
			}
		}
	}
	if len(fileIDs) == 0 {
		return nil
	}
	return s.files.Bind(ctx, "workflow_instance", instanceID, fileIDs)
}

func (s *Service) bindHistoryAttachments(ctx context.Context, instanceID uuid.UUID, refs []wfapi.AttachmentRef) error {
	if s.files == nil || len(refs) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(refs))
	for _, r := range refs {
		if r.FileID != uuid.Nil {
			ids = append(ids, r.FileID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return s.files.Bind(ctx, "workflow_instance", instanceID, ids)
}

func parseAttachmentRefs(v any) []wfapi.AttachmentRef {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []wfapi.AttachmentRef
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// ReadInstanceAttachment 校验当前用户有权访问流程实例后，读取对应附件字节流（解决跨部门审批人下载 403 问题）。
// 仅放行归属本实例的文件或明确被本实例表单/审批历史引用的业务单据附件，严防越权下载任意临时文件或跨单据文件。
func (s *Service) ReadInstanceAttachment(ctx context.Context, ident *auth.Identity, instanceID, fileID uuid.UUID) ([]byte, string, string, error) {
	if s.files == nil {
		return nil, "", "", httpx.BadRequest("系统未启用附件服务")
	}
	dto, err := s.GetInstanceDetail(ctx, ident, instanceID)
	if err != nil {
		return nil, "", "", err
	}
	data, meta, err := s.files.ReadBytes(ctx, fileID)
	if err != nil {
		return nil, "", "", err
	}
	ownedByInst := meta.BizType == "workflow_instance" && meta.BizID != nil && *meta.BizID == instanceID
	if !ownedByInst && !isFileReferencedByInstance(dto, fileID) {
		return nil, "", "", httpx.Forbidden("该附件不属于当前审批单")
	}
	return data, meta.OrigName, meta.MimeType, nil
}

func isFileReferencedByInstance(dto *InstanceDetailDTO, fileID uuid.UUID) bool {
	if dto == nil || fileID == uuid.Nil {
		return false
	}
	for _, f := range dto.Instance.FormSnapshot {
		if f.Type != "attachment" {
			continue
		}
		for _, ref := range parseAttachmentRefs(dto.Instance.FormData[f.Key]) {
			if ref.FileID == fileID {
				return true
			}
		}
	}
	for _, h := range dto.Histories {
		for _, ref := range h.Attachments {
			if ref.FileID == fileID {
				return true
			}
		}
	}
	return false
}
