package message

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	msgapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/httpx"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	weComTokenURL         = "https://qyapi.weixin.qq.com/cgi-bin/gettoken"
	weComSendURL          = "https://qyapi.weixin.qq.com/cgi-bin/message/send"
	weComMediaUploadURL   = "https://qyapi.weixin.qq.com/cgi-bin/media/upload"
	feishuTokenURL        = "https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal"
	feishuSendURL         = "https://open.feishu.cn/open-apis/im/v1/messages"
	feishuBatchSendURL    = "https://open.feishu.cn/open-apis/message/v4/batch_send/"
	feishuFileUploadURL   = "https://open.feishu.cn/open-apis/im/v1/files"
	tokenRefreshAhead     = 5 * time.Minute
	weComBatchUserLimit   = 1000
	feishuBatchUserLimit  = 200
)

// cachedToken 自建应用 access_token 进程内缓存条目。
type cachedToken struct {
	Token     string
	ExpiresAt time.Time
}

func (s *Service) getCachedToken(key string) (string, bool) {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	ct, ok := s.tokens[key]
	if !ok || ct.Token == "" || time.Now().After(ct.ExpiresAt) {
		return "", false
	}
	return ct.Token, true
}

func (s *Service) setCachedToken(key, token string, ttl time.Duration) {
	if token == "" || ttl <= 0 {
		return
	}
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	if s.tokens == nil {
		s.tokens = make(map[string]cachedToken)
	}
	s.tokens[key] = cachedToken{Token: token, ExpiresAt: time.Now().Add(ttl)}
}

// clearCachedTokens 清理指定渠道的 access_token 与邮箱身份解析缓存（密钥或应用凭证变更后调用）。
func (s *Service) clearCachedTokens(channelID uuid.UUID) {
	s.tokenMu.Lock()
	marker := ":" + channelID.String() + ":"
	for k := range s.tokens {
		if strings.Contains(k, marker) {
			delete(s.tokens, k)
		}
	}
	s.tokenMu.Unlock()
	s.clearCachedEmailIDs(channelID)
}

// pushIdentity 用户在企业微信 / 飞书中的身份映射（来源于 sys_user.ext 与 email）。
type pushIdentity struct {
	UserID       uuid.UUID
	WeComUserID  string
	FeishuOpenID string
	Email        string
}

// loadPushIdentities 批量加载接收人的企微/飞书身份（通过 core/api.UserDirectory 查询，不直接访问 sys_user 表）。
// 约定：sys_user.ext.wecomUserId / ext.feishuOpenId 优先，缺失时按 sys_user.email 自动惰性解析。
func (s *Service) loadPushIdentities(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]pushIdentity, error) {
	out := make(map[uuid.UUID]pushIdentity, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	if s.userDir == nil {
		return nil, httpx.Internal("message: core user directory not configured", nil)
	}
	list, err := s.userDir.UserIdentities(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		out[r.UserID] = pushIdentity{
			UserID:       r.UserID,
			WeComUserID:  r.WeComUserID,
			FeishuOpenID: r.FeishuOpenID,
			Email:        r.Email,
		}
	}
	return out, nil
}

// resolveActionURL 将站内相对路径拼接为可点击的绝对地址；未配置 portalBaseUrl 时返回空串。
func resolveActionURL(baseURL, actionURL string) string {
	actionURL = strings.TrimSpace(actionURL)
	if actionURL == "" {
		return ""
	}
	if strings.HasPrefix(actionURL, "http://") || strings.HasPrefix(actionURL, "https://") {
		return actionURL
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" || (!strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://")) {
		return ""
	}
	if !strings.HasPrefix(actionURL, "/") {
		actionURL = "/" + actionURL
	}
	return base + actionURL
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max])
}

func postJSONBody(ctx context.Context, client *http.Client, targetURL string, payload any, bearerToken string) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, sanitizeHTTPRequestError(targetURL, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return body, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

// weComAccessToken 获取并缓存企业微信自建应用 access_token（默认有效期 7200s）。
func (s *Service) weComAccessToken(ctx context.Context, ch ChannelConfig) (string, error) {
	key := "wecom:" + ch.ID.String() + ":" + ch.CorpID
	if tok, ok := s.getCachedToken(key); ok {
		return tok, nil
	}
	if strings.TrimSpace(ch.CorpID) == "" || strings.TrimSpace(ch.Secret) == "" {
		return "", fmt.Errorf("wecom corp_id or corpsecret is empty")
	}
	pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
	defer cancel()
	u := fmt.Sprintf("%s?corpid=%s&corpsecret=%s", weComTokenURL, url.QueryEscape(ch.CorpID), url.QueryEscape(ch.Secret))
	req, err := http.NewRequestWithContext(pushCtx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", sanitizeHTTPRequestError(u, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var out struct {
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("wecom gettoken decode failed: %w", err)
	}
	if out.ErrCode != 0 || out.AccessToken == "" {
		return "", fmt.Errorf("wecom gettoken errcode=%d errmsg=%s", out.ErrCode, out.ErrMsg)
	}
	ttl := time.Duration(out.ExpiresIn)*time.Second - tokenRefreshAhead
	if ttl <= 0 {
		ttl = time.Minute
	}
	s.setCachedToken(key, out.AccessToken, ttl)
	return out.AccessToken, nil
}

// feishuTenantToken 获取并缓存飞书自建应用 tenant_access_token（默认有效期约 7200s）。
func (s *Service) feishuTenantToken(ctx context.Context, ch ChannelConfig) (string, error) {
	key := "feishu:" + ch.ID.String() + ":" + ch.AppID
	if tok, ok := s.getCachedToken(key); ok {
		return tok, nil
	}
	if strings.TrimSpace(ch.AppID) == "" || strings.TrimSpace(ch.Secret) == "" {
		return "", fmt.Errorf("feishu app_id or app_secret is empty")
	}
	pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
	defer cancel()
	body, err := postJSONBody(pushCtx, s.httpClient, feishuTokenURL, map[string]string{
		"app_id":     ch.AppID,
		"app_secret": ch.Secret,
	}, "")
	if err != nil {
		return "", err
	}
	var out struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("feishu tenant token decode failed: %w", err)
	}
	if out.Code != 0 || out.TenantAccessToken == "" {
		return "", fmt.Errorf("feishu tenant token code=%d msg=%s", out.Code, out.Msg)
	}
	ttl := time.Duration(out.Expire)*time.Second - tokenRefreshAhead
	if ttl <= 0 {
		ttl = time.Minute
	}
	s.setCachedToken(key, out.TenantAccessToken, ttl)
	return out.TenantAccessToken, nil
}

func feishuHeaderTemplate(level string) string {
	switch level {
	case msgapi.LevelUrgent:
		return "red"
	case msgapi.LevelWarn:
		return "orange"
	default:
		return "blue"
	}
}

func (s *Service) sendWeComAppPayload(ctx context.Context, token string, body map[string]any) error {
	u := fmt.Sprintf("%s?access_token=%s", weComSendURL, url.QueryEscape(token))
	raw, err := postJSONBody(ctx, s.httpClient, u, body, "")
	if err != nil {
		return err
	}
	var out struct {
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		InvalidUser string `json:"invaliduser"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("wecom send decode failed: %w", err)
	}
	if out.ErrCode != 0 {
		return fmt.Errorf("wecom send errcode=%d errmsg=%s invaliduser=%s", out.ErrCode, out.ErrMsg, out.InvalidUser)
	}
	return nil
}

func (s *Service) sendWeComAppMessage(ctx context.Context, token string, ch ChannelConfig, toUser string, p deliveryPayload) error {
	absURL := resolveActionURL(ch.PortalBaseURL, p.ActionURL)
	body := map[string]any{
		"touser":                   toUser,
		"agentid":                  ch.AgentID,
		"enable_duplicate_check":   1,
		"duplicate_check_interval": 1800,
	}
	switch {
	case p.Format == msgapi.FormatText:
		body["msgtype"] = "text"
		body["text"] = map[string]any{
			"content": truncateRunes(formatPlainTextBody(p.Title, p.Content, p.Level, absURL), 600),
		}
	case absURL != "":
		body["msgtype"] = "textcard"
		body["textcard"] = map[string]any{
			"title":       truncateRunes(p.Title, 120),
			"description": truncateRunes(plainBody(stripMarkdown(p.Content), p.Category, p.Level), 500),
			"url":         absURL,
			"btntxt":      "查看详情",
		}
	case p.Format == msgapi.FormatMarkdown:
		body["msgtype"] = "markdown"
		body["markdown"] = map[string]any{
			"content": truncateRunes(formatMarkdownBody(p.Title, p.Content, p.Category, p.Level, absURL), 2048),
		}
	default:
		body["msgtype"] = "text"
		body["text"] = map[string]any{
			"content": truncateRunes(formatPlainTextBody(p.Title, p.Content, p.Level, absURL), 600),
		}
	}
	return s.sendWeComAppPayload(ctx, token, body)
}

func (s *Service) uploadWeComAppFile(ctx context.Context, token string, f resolvedFile) (string, error) {
	u := fmt.Sprintf("%s?access_token=%s&type=file", weComMediaUploadURL, url.QueryEscape(token))
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("media", f.FileName)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(f.Content); err != nil {
		return "", err
	}
	_ = writer.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", sanitizeHTTPRequestError(u, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var out struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		MediaID string `json:"media_id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("wecom media upload decode failed: %w", err)
	}
	if out.ErrCode != 0 || out.MediaID == "" {
		return "", fmt.Errorf("wecom media upload errcode=%d errmsg=%s", out.ErrCode, out.ErrMsg)
	}
	return out.MediaID, nil
}

func plainBody(content, category, level string) string {
	parts := make([]string, 0, 2)
	var header []string
	if strings.EqualFold(strings.TrimSpace(level), msgapi.LevelUrgent) {
		header = append(header, "【紧急】")
	}
	if catLabel := categoryLabel(category); catLabel != "" {
		header = append(header, catLabel)
	}
	if len(header) > 0 {
		parts = append(parts, strings.Join(header, " "))
	}
	if strings.TrimSpace(content) != "" {
		parts = append(parts, strings.TrimSpace(content))
	}
	return strings.Join(parts, "\n")
}

func buildFeishuAppCardOrText(ch ChannelConfig, p deliveryPayload) (msgType string, cardObj map[string]any, textContent string) {
	absURL := resolveActionURL(ch.PortalBaseURL, p.ActionURL)
	if p.Format != msgapi.FormatText && (absURL != "" || p.Format == msgapi.FormatMarkdown || strings.Contains(p.Content, "**") || strings.Contains(p.Content, "\n")) {
		card := map[string]any{
			"config": map[string]any{"wide_screen_mode": true},
			"header": map[string]any{
				"title":    map[string]any{"tag": "plain_text", "content": truncateRunes(p.Title, 100)},
				"template": feishuHeaderTemplate(p.Level),
			},
			"elements": buildFeishuCardElements(p.Content, p.Category, absURL, ""),
		}
		return "interactive", card, ""
	}
	var b strings.Builder
	b.WriteString(p.Title)
	if strings.TrimSpace(p.Content) != "" {
		b.WriteString("\n")
		b.WriteString(stripMarkdown(p.Content))
	}
	if absURL != "" {
		b.WriteString("\n")
		b.WriteString(absURL)
	}
	return "text", nil, b.String()
}

func (s *Service) sendFeishuAppMessage(ctx context.Context, token, receiveIDType, receiveID string, ch ChannelConfig, p deliveryPayload) error {
	msgType, cardObj, textBody := buildFeishuAppCardOrText(ch, p)
	var contentJSON string
	if msgType == "interactive" {
		b, _ := json.Marshal(cardObj)
		contentJSON = string(b)
	} else {
		b, _ := json.Marshal(map[string]string{"text": textBody})
		contentJSON = string(b)
	}
	body := map[string]any{
		"receive_id": receiveID,
		"msg_type":   msgType,
		"content":    contentJSON,
	}
	u := fmt.Sprintf("%s?receive_id_type=%s", feishuSendURL, url.QueryEscape(receiveIDType))
	raw, err := postJSONBody(ctx, s.httpClient, u, body, token)
	if err != nil {
		return err
	}
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("feishu send decode failed: %w", err)
	}
	if out.Code != 0 {
		return fmt.Errorf("feishu send code=%d msg=%s", out.Code, out.Msg)
	}
	return nil
}

// sendFeishuAppBatch 通过飞书 batch_send 接口批量推送（单次最多 200 个 open_id），适用于早报/多接收人推送。
func (s *Service) sendFeishuAppBatch(ctx context.Context, token string, openIDs []string, ch ChannelConfig, p deliveryPayload) error {
	msgType, cardObj, textBody := buildFeishuAppCardOrText(ch, p)
	for start := 0; start < len(openIDs); start += feishuBatchUserLimit {
		end := start + feishuBatchUserLimit
		if end > len(openIDs) {
			end = len(openIDs)
		}
		batch := openIDs[start:end]
		body := map[string]any{
			"open_ids": batch,
			"msg_type": msgType,
		}
		if msgType == "interactive" {
			body["card"] = cardObj
		} else {
			body["content"] = map[string]string{"text": textBody}
		}
		reqCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
		raw, err := postJSONBody(reqCtx, s.httpClient, feishuBatchSendURL, body, token)
		cancel()
		if err != nil {
			return err
		}
		var out struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return fmt.Errorf("feishu batch_send decode failed: %w", err)
		}
		if out.Code != 0 {
			return fmt.Errorf("feishu batch_send code=%d msg=%s", out.Code, out.Msg)
		}
	}
	return nil
}

func (s *Service) uploadFeishuAppFile(ctx context.Context, token string, f resolvedFile) (string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("file_type", "stream")
	_ = writer.WriteField("file_name", f.FileName)
	part, err := writer.CreateFormFile("file", f.FileName)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(f.Content); err != nil {
		return "", err
	}
	_ = writer.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, feishuFileUploadURL, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", sanitizeHTTPRequestError(feishuFileUploadURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			FileKey string `json:"file_key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("feishu file upload decode failed: %w", err)
	}
	if out.Code != 0 || out.Data.FileKey == "" {
		return "", fmt.Errorf("feishu file upload code=%d msg=%s", out.Code, out.Msg)
	}
	return out.Data.FileKey, nil
}

func (s *Service) sendFeishuFileSingle(ctx context.Context, token, receiveIDType, receiveID, fileKey string) error {
	contentBytes, _ := json.Marshal(map[string]string{"file_key": fileKey})
	body := map[string]any{
		"receive_id": receiveID,
		"msg_type":   "file",
		"content":    string(contentBytes),
	}
	u := fmt.Sprintf("%s?receive_id_type=%s", feishuSendURL, url.QueryEscape(receiveIDType))
	raw, err := postJSONBody(ctx, s.httpClient, u, body, token)
	if err != nil {
		return err
	}
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if out.Code != 0 {
		return fmt.Errorf("feishu file send code=%d msg=%s", out.Code, out.Msg)
	}
	return nil
}

// dispatchPerUserChannel 兼容旧签名（供 TestChannel 复用）。
func (s *Service) dispatchPerUserChannel(
	ctx context.Context,
	logger *zap.Logger,
	ch ChannelConfig,
	identities map[uuid.UUID]pushIdentity,
	recipients []uuid.UUID,
	title, content, category, level, actionURL string,
) error {
	return s.dispatchAppChannel(ctx, logger, ch, identities, recipients, deliveryPayload{
		Title:     title,
		Content:   content,
		Category:  category,
		Level:     level,
		Format:    msgapi.FormatAuto,
		ActionURL: actionURL,
	})
}

// dispatchAppChannel 执行自建应用消息推送（支持定向/批量、邮箱自动解析平台 ID、以及文件消息）。
func (s *Service) dispatchAppChannel(
	ctx context.Context,
	logger *zap.Logger,
	ch ChannelConfig,
	identities map[uuid.UUID]pushIdentity,
	recipients []uuid.UUID,
	p deliveryPayload,
) error {
	isBatchAll := p.Target.DeliverMode == msgapi.DeliverBatch && p.Target.BatchAll
	if !isBatchAll && len(recipients) == 0 && len(p.ExtraEmails) == 0 {
		return nil
	}
	var firstErr error
	recordErr := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}

	switch ch.ChannelType {
	case msgapi.ChannelWeComApp:
		token, err := s.weComAccessToken(ctx, ch)
		if err != nil {
			logger.Warn("message: get wecom access_token failed",
				zap.String("channelId", ch.ID.String()), zap.Error(err))
			return err
		}

		// 构造投递批次：BatchAll 直接使用 "@all"，否则每批最多 1000 个 UserID 用 "|" 拼接单次批量送达
		var batches []string
		if isBatchAll {
			batches = []string{"@all"}
		} else {
			wecomUsers := s.resolveWeComUsersForPush(ctx, logger, token, ch, identities, recipients, p.ExtraEmails)
			if len(wecomUsers) == 0 {
				return fmt.Errorf("no valid wecom user ids resolved")
			}
			for start := 0; start < len(wecomUsers); start += weComBatchUserLimit {
				end := start + weComBatchUserLimit
				if end > len(wecomUsers) {
					end = len(wecomUsers)
				}
				batches = append(batches, strings.Join(wecomUsers[start:end], "|"))
			}
		}

		// 预上传文件素材（所有批次复用同一个 media_id）
		mediaIDs := make([]string, 0, len(p.Files))
		for _, f := range p.Files {
			if len(f.Content) == 0 {
				continue
			}
			upCtx, cancel := context.WithTimeout(ctx, externalPushTimeout*2)
			mid, err := s.uploadWeComAppFile(upCtx, token, f)
			cancel()
			if err != nil {
				logger.Warn("message: wecom_app file upload failed", zap.String("fileName", f.FileName), zap.Error(err))
				recordErr(err)
				continue
			}
			mediaIDs = append(mediaIDs, mid)
		}

		for _, toUser := range batches {
			pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
			err := s.sendWeComAppMessage(pushCtx, token, ch, toUser, p)
			cancel()
			if err != nil {
				logger.Warn("message: wecom_app push failed",
					zap.String("channelId", ch.ID.String()), zap.Error(err))
				recordErr(err)
			}
			for _, mid := range mediaIDs {
				fCtx, fCancel := context.WithTimeout(ctx, externalPushTimeout)
				err := s.sendWeComAppPayload(fCtx, token, map[string]any{
					"touser":  toUser,
					"agentid": ch.AgentID,
					"msgtype": "file",
					"file":    map[string]any{"media_id": mid},
				})
				fCancel()
				if err != nil {
					logger.Warn("message: wecom_app file push failed",
						zap.String("channelId", ch.ID.String()), zap.Error(err))
					recordErr(err)
				}
			}
		}

	case msgapi.ChannelFeishuApp:
		token, err := s.feishuTenantToken(ctx, ch)
		if err != nil {
			logger.Warn("message: get feishu tenant token failed",
				zap.String("channelId", ch.ID.String()), zap.Error(err))
			return err
		}
		openIDs, fallbackEmails := s.resolveFeishuTargetsForPush(ctx, token, ch, identities, recipients, p.ExtraEmails)
		if len(openIDs) == 0 && len(fallbackEmails) == 0 {
			return fmt.Errorf("no valid feishu open_ids or emails resolved")
		}

		// 预上传文件素材
		fileKeys := make([]string, 0, len(p.Files))
		for _, f := range p.Files {
			if len(f.Content) == 0 {
				continue
			}
			upCtx, cancel := context.WithTimeout(ctx, externalPushTimeout*2)
			fk, err := s.uploadFeishuAppFile(upCtx, token, f)
			cancel()
			if err != nil {
				logger.Warn("message: feishu_app file upload failed", zap.String("fileName", f.FileName), zap.Error(err))
				recordErr(err)
				continue
			}
			fileKeys = append(fileKeys, fk)
		}

		// open_id 列表：批量模式或多人时走 batch_send（单次最多 200 人）
		if len(openIDs) > 1 || (p.Target.DeliverMode == msgapi.DeliverBatch && len(openIDs) > 0) {
			if err := s.sendFeishuAppBatch(ctx, token, openIDs, ch, p); err != nil {
				logger.Warn("message: feishu_app batch push failed",
					zap.String("channelId", ch.ID.String()), zap.Error(err))
				recordErr(err)
			}
		} else if len(openIDs) == 1 {
			pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
			err := s.sendFeishuAppMessage(pushCtx, token, "open_id", openIDs[0], ch, p)
			cancel()
			if err != nil {
				logger.Warn("message: feishu_app push failed",
					zap.String("channelId", ch.ID.String()), zap.Error(err))
				recordErr(err)
			}
		}

		// 未能换取 open_id 的邮箱回退逐个以 receive_id_type=email 发送
		for _, email := range fallbackEmails {
			pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
			err := s.sendFeishuAppMessage(pushCtx, token, "email", email, ch, p)
			cancel()
			if err != nil {
				logger.Warn("message: feishu_app email push failed",
					zap.String("channelId", ch.ID.String()), zap.String("email", email), zap.Error(err))
				recordErr(err)
			}
		}

		// 发送文件消息
		for _, fk := range fileKeys {
			for _, oid := range openIDs {
				fCtx, fCancel := context.WithTimeout(ctx, externalPushTimeout)
				err := s.sendFeishuFileSingle(fCtx, token, "open_id", oid, fk)
				fCancel()
				if err != nil {
					recordErr(err)
				}
			}
			for _, email := range fallbackEmails {
				fCtx, fCancel := context.WithTimeout(ctx, externalPushTimeout)
				err := s.sendFeishuFileSingle(fCtx, token, "email", email, fk)
				fCancel()
				if err != nil {
					recordErr(err)
				}
			}
		}
	}
	return firstErr
}
