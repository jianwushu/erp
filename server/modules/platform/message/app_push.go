package message

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	msgapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	weComTokenURL     = "https://qyapi.weixin.qq.com/cgi-bin/gettoken"
	weComSendURL      = "https://qyapi.weixin.qq.com/cgi-bin/message/send"
	feishuTokenURL    = "https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal"
	feishuSendURL     = "https://open.feishu.cn/open-apis/im/v1/messages"
	tokenRefreshAhead = 5 * time.Minute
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

// clearCachedTokens 清理指定渠道的 access_token 缓存（密钥或应用凭证变更后调用）。
func (s *Service) clearCachedTokens(channelID uuid.UUID) {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	marker := ":" + channelID.String() + ":"
	for k := range s.tokens {
		if strings.Contains(k, marker) {
			delete(s.tokens, k)
		}
	}
}

// pushIdentity 用户在企业微信 / 飞书中的身份映射（来源于 sys_user.ext 与 email）。
type pushIdentity struct {
	UserID       uuid.UUID
	WeComUserID  string
	FeishuOpenID string
	Email        string
}

func extString(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// loadPushIdentities 批量加载接收人的企微/飞书身份。
// 约定：sys_user.ext.wecomUserId 存企业微信成员 UserID；ext.feishuOpenId 存飞书 open_id，缺省时回退使用 sys_user.email。
func (s *Service) loadPushIdentities(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]pushIdentity, error) {
	out := make(map[uuid.UUID]pushIdentity, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ID    uuid.UUID
		Email string
		Ext   []byte
	}
	if err := pgdb.DB(ctx).Table("sys_user").
		Select("id, email, ext").
		Where("id IN ? AND deleted_at IS NULL", userIDs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		ident := pushIdentity{
			UserID: r.ID,
			Email:  strings.TrimSpace(r.Email),
		}
		if len(r.Ext) > 0 {
			var ext map[string]any
			if err := json.Unmarshal(r.Ext, &ext); err == nil {
				ident.WeComUserID = firstNonEmpty(extString(ext["wecomUserId"]), extString(ext["wecom_userid"]))
				ident.FeishuOpenID = firstNonEmpty(extString(ext["feishuOpenId"]), extString(ext["feishu_open_id"]))
			}
		}
		out[r.ID] = ident
	}
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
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

func (s *Service) sendWeComAppMessage(ctx context.Context, token string, ch ChannelConfig, toUser, title, content, category, level, actionURL string) error {
	absURL := resolveActionURL(ch.PortalBaseURL, actionURL)
	body := map[string]any{
		"touser":                   toUser,
		"agentid":                  ch.AgentID,
		"enable_duplicate_check":   1,
		"duplicate_check_interval": 1800,
	}
	if absURL != "" {
		body["msgtype"] = "textcard"
		body["textcard"] = map[string]any{
			"title":       truncateRunes(title, 120),
			"description": truncateRunes(plainBody(content, category, level), 500),
			"url":         absURL,
			"btntxt":      "查看详情",
		}
	} else {
		body["msgtype"] = "text"
		body["text"] = map[string]any{
			"content": truncateRunes(formatMarkdownBody(title, content, category, level, actionURL), 600),
		}
	}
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

func plainBody(content, category, level string) string {
	parts := make([]string, 0, 3)
	if level != "" {
		parts = append(parts, "["+strings.ToUpper(level)+"]")
	}
	if category != "" {
		parts = append(parts, "分类："+category)
	}
	if strings.TrimSpace(content) != "" {
		parts = append(parts, content)
	}
	return strings.Join(parts, "\n")
}

func (s *Service) sendFeishuAppMessage(ctx context.Context, token, receiveIDType, receiveID string, ch ChannelConfig, title, content, category, level, actionURL string) error {
	absURL := resolveActionURL(ch.PortalBaseURL, actionURL)
	var msgType, contentJSON string
	if absURL != "" {
		card := map[string]any{
			"config": map[string]any{"wide_screen_mode": true},
			"header": map[string]any{
				"title":    map[string]any{"tag": "plain_text", "content": truncateRunes(title, 100)},
				"template": feishuHeaderTemplate(level),
			},
			"elements": []any{
				map[string]any{
					"tag":  "div",
					"text": map[string]any{"tag": "lark_md", "content": truncateRunes(formatMarkdownBody(title, content, category, level, ""), 1500)},
				},
				map[string]any{
					"tag": "action",
					"actions": []any{
						map[string]any{
							"tag":  "button",
							"text": map[string]any{"tag": "plain_text", "content": "查看详情"},
							"type": "primary",
							"url":  absURL,
						},
					},
				},
			},
		}
		b, _ := json.Marshal(card)
		msgType, contentJSON = "interactive", string(b)
	} else {
		b, _ := json.Marshal(map[string]string{
			"text": formatMarkdownBody(title, content, category, level, actionURL),
		})
		msgType, contentJSON = "text", string(b)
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

// dispatchPerUserChannel 按接收人逐人推送自建应用消息（企业微信应用消息 / 飞书应用消息）。
// 单个成员映射缺失或推送失败不影响其他成员，最终返回首个错误供日志/测试接口使用。
func (s *Service) dispatchPerUserChannel(
	ctx context.Context,
	logger *zap.Logger,
	ch ChannelConfig,
	identities map[uuid.UUID]pushIdentity,
	recipients []uuid.UUID,
	title, content, category, level, actionURL string,
) error {
	if len(recipients) == 0 {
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
		for _, uid := range recipients {
			ident, ok := identities[uid]
			if !ok || ident.WeComUserID == "" {
				logger.Warn("message: skip wecom_app push, user missing ext.wecomUserId",
					zap.String("channelId", ch.ID.String()), zap.String("userId", uid.String()))
				recordErr(fmt.Errorf("user %s missing wecomUserId", uid.String()))
				continue
			}
			pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
			err := s.sendWeComAppMessage(pushCtx, token, ch, ident.WeComUserID, title, content, category, level, actionURL)
			cancel()
			if err != nil {
				logger.Warn("message: wecom_app push failed",
					zap.String("channelId", ch.ID.String()), zap.String("userId", uid.String()), zap.Error(err))
				recordErr(err)
			}
		}

	case msgapi.ChannelFeishuApp:
		token, err := s.feishuTenantToken(ctx, ch)
		if err != nil {
			logger.Warn("message: get feishu tenant token failed",
				zap.String("channelId", ch.ID.String()), zap.Error(err))
			return err
		}
		for _, uid := range recipients {
			ident, ok := identities[uid]
			receiveIDType, receiveID := "open_id", ""
			if ok {
				receiveID = ident.FeishuOpenID
				if receiveID == "" && ident.Email != "" {
					receiveIDType, receiveID = "email", ident.Email
				}
			}
			if receiveID == "" {
				logger.Warn("message: skip feishu_app push, user missing ext.feishuOpenId and email",
					zap.String("channelId", ch.ID.String()), zap.String("userId", uid.String()))
				recordErr(fmt.Errorf("user %s missing feishuOpenId/email", uid.String()))
				continue
			}
			pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
			err := s.sendFeishuAppMessage(pushCtx, token, receiveIDType, receiveID, ch, title, content, category, level, actionURL)
			cancel()
			if err != nil {
				logger.Warn("message: feishu_app push failed",
					zap.String("channelId", ch.ID.String()), zap.String("userId", uid.String()), zap.Error(err))
				recordErr(err)
			}
		}
	}
	return firstErr
}
