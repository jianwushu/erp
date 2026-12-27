package message

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	msgapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const maxPushFileBytes = 20 * 1024 * 1024 // 20MB（兼容企微/飞书上传上限）

// SceneView 返回给前端的场景路由视图（合并代码注册元数据与数据库路由配置）。
type SceneView struct {
	Code         string          `json:"code"`
	Module       string          `json:"module"`
	Name         string          `json:"name"`
	Category     string          `json:"category"`
	DefaultLevel string          `json:"defaultLevel"`
	Description  string          `json:"description"`
	DefaultInbox bool            `json:"defaultInbox"`
	AudienceHint string          `json:"audienceHint"`
	IsBroadcast  bool            `json:"isBroadcast"`
	VarHints     []msgapi.VarHint `json:"varHints"`
	Registered   bool            `json:"registered"`
	Configured   bool            `json:"configured"`
	Route        *SceneRoute     `json:"route,omitempty"`
}

// UpsertSceneRouteReq 保存场景路由配置的请求体。
type UpsertSceneRouteReq struct {
	Enabled        bool            `json:"enabled"`
	InboxEnabled   bool            `json:"inboxEnabled"`
	MsgFormat      string          `json:"msgFormat"`
	TitleTpl       string          `json:"titleTpl"`
	ContentTpl     string          `json:"contentTpl"`
	Targets        RouteTargetList `json:"targets"`
	ExtraEmails    StringSlice     `json:"extraEmails"`
	ExtraRoleCodes StringSlice     `json:"extraRoleCodes"`
	Remark         string          `json:"remark"`
}

// RegisterScene 注册业务消息场景元数据（启动阶段调用，线程安全）。
func (s *Service) RegisterScene(meta msgapi.SceneMeta) {
	code := strings.TrimSpace(meta.Code)
	if code == "" {
		return
	}
	meta.Code = code
	if strings.TrimSpace(meta.Category) == "" {
		meta.Category = msgapi.CategorySystem
	}
	if !isValidLevel(meta.DefaultLevel) {
		meta.DefaultLevel = msgapi.LevelInfo
	}
	s.sceneMu.Lock()
	defer s.sceneMu.Unlock()
	if s.scenes == nil {
		s.scenes = make(map[string]msgapi.SceneMeta)
	}
	if _, exists := s.scenes[code]; !exists {
		s.sceneOrder = append(s.sceneOrder, code)
	}
	s.scenes[code] = meta
}

func (s *Service) getScene(code string) (msgapi.SceneMeta, bool) {
	s.sceneMu.RLock()
	defer s.sceneMu.RUnlock()
	meta, ok := s.scenes[strings.TrimSpace(code)]
	return meta, ok
}

func defaultInboxOf(meta msgapi.SceneMeta) bool {
	if meta.DefaultInbox == nil {
		return true
	}
	return *meta.DefaultInbox
}

// ListScenes 返回全部已注册业务场景及其当前租户的路由配置。
func (s *Service) ListScenes(ctx context.Context) ([]SceneView, error) {
	var routes []SceneRoute
	if err := pgdb.DB(ctx).Find(&routes).Error; err != nil {
		return nil, err
	}
	routeMap := make(map[string]SceneRoute, len(routes))
	for i := range routes {
		if routes[i].Targets == nil {
			routes[i].Targets = RouteTargetList{}
		}
		if routes[i].ExtraEmails == nil {
			routes[i].ExtraEmails = StringSlice{}
		}
		if routes[i].ExtraRoleCodes == nil {
			routes[i].ExtraRoleCodes = StringSlice{}
		}
		routeMap[routes[i].SceneCode] = routes[i]
	}

	s.sceneMu.RLock()
	order := append([]string(nil), s.sceneOrder...)
	scenesCopy := make(map[string]msgapi.SceneMeta, len(s.scenes))
	for k, v := range s.scenes {
		scenesCopy[k] = v
	}
	s.sceneMu.RUnlock()

	out := make([]SceneView, 0, len(order)+len(routeMap))
	seen := make(map[string]struct{}, len(order))
	for _, code := range order {
		meta := scenesCopy[code]
		seen[code] = struct{}{}
		view := SceneView{
			Code:         meta.Code,
			Module:       meta.Module,
			Name:         meta.Name,
			Category:     meta.Category,
			DefaultLevel: meta.DefaultLevel,
			Description:  meta.Description,
			DefaultInbox: defaultInboxOf(meta),
			AudienceHint: meta.AudienceHint,
			IsBroadcast:  meta.IsBroadcast,
			VarHints:     meta.VarHints,
			Registered:   true,
		}
		if view.VarHints == nil {
			view.VarHints = []msgapi.VarHint{}
		}
		if r, ok := routeMap[code]; ok {
			rc := r
			view.Configured = true
			view.Route = &rc
		}
		out = append(out, view)
	}
	// 兜底展示数据库中存在但当前未注册的孤立路由（方便管理员识别清理）
	for code, r := range routeMap {
		if _, ok := seen[code]; ok {
			continue
		}
		rc := r
		out = append(out, SceneView{
			Code:         code,
			Name:         code,
			Category:     msgapi.CategorySystem,
			DefaultLevel: msgapi.LevelInfo,
			DefaultInbox: true,
			VarHints:     []msgapi.VarHint{},
			Registered:   false,
			Configured:   true,
			Route:        &rc,
		})
	}
	return out, nil
}

func isValidMsgFormat(f string) bool {
	switch strings.TrimSpace(f) {
	case "", msgapi.FormatAuto, msgapi.FormatText, msgapi.FormatMarkdown:
		return true
	default:
		return false
	}
}

func isValidMentionMode(m string) bool {
	switch strings.TrimSpace(m) {
	case "", msgapi.MentionNone, msgapi.MentionAll, msgapi.MentionRecipients, msgapi.MentionCustom:
		return true
	default:
		return false
	}
}

func isValidDeliverMode(m string) bool {
	switch strings.TrimSpace(m) {
	case "", msgapi.DeliverPerUser, msgapi.DeliverBatch:
		return true
	default:
		return false
	}
}

func cleanStringList(in []string) StringSlice {
	out := make(StringSlice, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// UpsertSceneRoute 保存或更新指定业务场景的推送路由配置。
func (s *Service) UpsertSceneRoute(ctx context.Context, sceneCode string, req UpsertSceneRouteReq) (*SceneRoute, error) {
	sceneCode = strings.TrimSpace(sceneCode)
	if sceneCode == "" {
		return nil, httpx.BadRequestKey("message.scene_code_required")
	}
	if !isValidMsgFormat(req.MsgFormat) {
		return nil, httpx.BadRequestKey("message.msg_format_invalid")
	}
	if strings.TrimSpace(req.MsgFormat) == "" {
		req.MsgFormat = msgapi.FormatAuto
	}
	if strings.TrimSpace(req.TitleTpl) != "" {
		if _, err := template.New("title").Parse(req.TitleTpl); err != nil {
			return nil, httpx.BadRequestKey("message.template_invalid", err.Error())
		}
	}
	if strings.TrimSpace(req.ContentTpl) != "" {
		if _, err := template.New("content").Parse(req.ContentTpl); err != nil {
			return nil, httpx.BadRequestKey("message.template_invalid", err.Error())
		}
	}

	targets := make(RouteTargetList, 0, len(req.Targets))
	seenCh := make(map[uuid.UUID]struct{}, len(req.Targets))
	for _, t := range req.Targets {
		if t.ChannelID == uuid.Nil {
			continue
		}
		if _, dup := seenCh[t.ChannelID]; dup {
			continue
		}
		if !isValidMentionMode(t.MentionMode) || !isValidDeliverMode(t.DeliverMode) {
			return nil, httpx.BadRequestKey("message.invalid_request")
		}
		if t.MentionMode == "" {
			t.MentionMode = msgapi.MentionNone
		}
		if t.DeliverMode == "" {
			t.DeliverMode = msgapi.DeliverPerUser
		}
		t.MentionEmails = []string(cleanStringList(t.MentionEmails))
		seenCh[t.ChannelID] = struct{}{}
		targets = append(targets, t)
	}

	extraEmails := cleanStringList(req.ExtraEmails)
	extraRoleCodes := cleanStringList(req.ExtraRoleCodes)

	var existing SceneRoute
	err := pgdb.DB(ctx).Where("scene_code = ?", sceneCode).First(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		rec := SceneRoute{
			SceneCode:      sceneCode,
			Enabled:        req.Enabled,
			InboxEnabled:   req.InboxEnabled,
			MsgFormat:      req.MsgFormat,
			TitleTpl:       req.TitleTpl,
			ContentTpl:     req.ContentTpl,
			Targets:        targets,
			ExtraEmails:    extraEmails,
			ExtraRoleCodes: extraRoleCodes,
			Remark:         strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
			return nil, err
		}
		return &rec, nil
	}

	updates := map[string]any{
		"enabled":          req.Enabled,
		"inbox_enabled":    req.InboxEnabled,
		"msg_format":       req.MsgFormat,
		"title_tpl":        req.TitleTpl,
		"content_tpl":      req.ContentTpl,
		"targets":          targets,
		"extra_emails":     extraEmails,
		"extra_role_codes": extraRoleCodes,
		"remark":           strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Model(&SceneRoute{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	existing.Enabled = req.Enabled
	existing.InboxEnabled = req.InboxEnabled
	existing.MsgFormat = req.MsgFormat
	existing.TitleTpl = req.TitleTpl
	existing.ContentTpl = req.ContentTpl
	existing.Targets = targets
	existing.ExtraEmails = extraEmails
	existing.ExtraRoleCodes = extraRoleCodes
	existing.Remark = strings.TrimSpace(req.Remark)
	return &existing, nil
}

// DeleteSceneRoute 删除场景路由配置（恢复该场景的默认推送行为）。
func (s *Service) DeleteSceneRoute(ctx context.Context, sceneCode string) error {
	sceneCode = strings.TrimSpace(sceneCode)
	if sceneCode == "" {
		return httpx.BadRequestKey("message.scene_code_required")
	}
	return pgdb.DB(ctx).Where("scene_code = ?", sceneCode).Delete(&SceneRoute{}).Error
}

// renderTemplate 使用 Go text/template 渲染轻量模板；模板为空或渲染失败时安全回退默认值。
func renderTemplate(logger *zap.Logger, tplStr, fallback string, vars map[string]any) string {
	if strings.TrimSpace(tplStr) == "" {
		return fallback
	}
	t, err := template.New("msg").Option("missingkey=zero").Parse(tplStr)
	if err != nil {
		if logger != nil {
			logger.Warn("message: parse template failed, fallback to default", zap.Error(err))
		}
		return fallback
	}
	data := vars
	if data == nil {
		data = map[string]any{}
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		if logger != nil {
			logger.Warn("message: execute template failed, fallback to default", zap.Error(err))
		}
		return fallback
	}
	out := strings.TrimSpace(buf.String())
	if out == "" {
		return fallback
	}
	return out
}

var (
	reMDLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reMDHeading = regexp.MustCompile(`(?m)^#{1,6}\s+`)
	reMDQuote  = regexp.MustCompile(`(?m)^>\s?`)
)

// stripMarkdown 极简剥离常见 Markdown 语法，供不支持 Markdown 的纯文本渠道（如企微 @人 text）降级展示。
func stripMarkdown(s string) string {
	s = reMDLink.ReplaceAllString(s, "$1 ($2)")
	s = reMDHeading.ReplaceAllString(s, "")
	s = reMDQuote.ReplaceAllString(s, "")
	s = strings.NewReplacer("**", "", "__", "", "`", "").Replace(s)
	return strings.TrimSpace(s)
}

// resolvedFile 已准备就绪的待发送文件。
type resolvedFile struct {
	FileID      *uuid.UUID
	FileName    string
	MimeType    string
	Content     []byte
	DownloadURL string // 相对下载地址，配合 portalBaseUrl 用于飞书机器人或超限降级
}

// resolveFiles 同步加载待发送的文件内容（避免 goroutine 中使用已取消的请求上下文）。
func (s *Service) resolveFiles(ctx context.Context, files []msgapi.MessageFile) []resolvedFile {
	if len(files) == 0 {
		return nil
	}
	logger := log.FromCtx(ctx)
	out := make([]resolvedFile, 0, len(files))
	for _, f := range files {
		rf := resolvedFile{
			FileID:   f.FileID,
			FileName: strings.TrimSpace(f.FileName),
			MimeType: strings.TrimSpace(f.MimeType),
		}
		if f.FileID != nil && *f.FileID != uuid.Nil {
			rf.DownloadURL = fmt.Sprintf("/api/v1/file/objects/%s/download", f.FileID.String())
			if len(f.Content) > 0 {
				rf.Content = f.Content
			} else if s.fileSvc != nil {
				data, meta, err := s.fileSvc.ReadBytes(ctx, *f.FileID)
				if err != nil {
					logger.Warn("message: read attachment failed", zap.String("fileId", f.FileID.String()), zap.Error(err))
				} else {
					rf.Content = data
					if meta != nil {
						if rf.FileName == "" {
							rf.FileName = meta.OrigName
						}
						if rf.MimeType == "" {
							rf.MimeType = meta.MimeType
						}
					}
				}
			}
		} else if len(f.Content) > 0 {
			rf.Content = f.Content
		}
		if rf.FileName == "" {
			rf.FileName = "attachment.bin"
		} else {
			rf.FileName = filepath.Base(rf.FileName)
		}
		if rf.MimeType == "" {
			rf.MimeType = "application/octet-stream"
		}
		if len(rf.Content) > maxPushFileBytes {
			logger.Warn("message: attachment exceeds 20MB limit, degrading to link only",
				zap.String("fileName", rf.FileName), zap.Int("bytes", len(rf.Content)))
			rf.Content = nil
		}
		if len(rf.Content) > 0 || rf.DownloadURL != "" {
			out = append(out, rf)
		}
	}
	return out
}
