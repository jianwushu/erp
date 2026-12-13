package message

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/smtp"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	msgapi "base-admin/modules/message/api"
)

const externalPushTimeout = 5 * time.Second

// levelRank 返回消息级别权重：info(1) < warn(2) < urgent(3)。
func levelRank(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case msgapi.LevelUrgent:
		return 3
	case msgapi.LevelWarn:
		return 2
	case msgapi.LevelInfo:
		return 1
	default:
		return 0
	}
}

func isValidLevel(level string) bool {
	return levelRank(level) > 0
}

func isValidChannelType(t string) bool {
	switch t {
	case msgapi.ChannelWeCom, msgapi.ChannelDingTalk, msgapi.ChannelFeishu, msgapi.ChannelSMTP:
		return true
	default:
		return false
	}
}

// channelMatches 判断渠道是否匹配当前消息的级别与分类。
func channelMatches(ch ChannelConfig, category, level string) bool {
	if ch.Status != 1 {
		return false
	}
	msgRank := levelRank(level)
	if msgRank == 0 {
		msgRank = levelRank(msgapi.LevelInfo)
	}
	minRank := levelRank(ch.MinLevel)
	if minRank == 0 {
		minRank = levelRank(msgapi.LevelWarn)
	}
	if msgRank < minRank {
		return false
	}
	if len(ch.Categories) == 0 {
		return true
	}
	return slices.Contains(ch.Categories, category)
}

func formatMarkdownBody(title, content, category, level, actionURL string) string {
	var b strings.Builder
	b.WriteString("### ")
	if level != "" {
		b.WriteString("[")
		b.WriteString(strings.ToUpper(level))
		b.WriteString("] ")
	}
	b.WriteString(title)
	if category != "" {
		b.WriteString("\n> 分类：")
		b.WriteString(category)
	}
	if strings.TrimSpace(content) != "" {
		b.WriteString("\n\n")
		b.WriteString(content)
	}
	if strings.TrimSpace(actionURL) != "" {
		b.WriteString("\n\n链接：")
		b.WriteString(actionURL)
	}
	return b.String()
}

// buildWeComPayload 构造企业微信机器人 Markdown Webhook 载荷。
func buildWeComPayload(title, content, category, level, actionURL string) map[string]any {
	return map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"content": formatMarkdownBody(title, content, category, level, actionURL),
		},
	}
}

// buildDingTalkPayload 构造钉钉机器人 Markdown Webhook 载荷。
func buildDingTalkPayload(title, content, category, level, actionURL string) map[string]any {
	return map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"title": title,
			"text":  formatMarkdownBody(title, content, category, level, actionURL),
		},
	}
}

// buildFeishuPayload 构造飞书自定义机器人 Webhook 载荷。
func buildFeishuPayload(title, content, category, level, actionURL string) map[string]any {
	var b strings.Builder
	if level != "" {
		b.WriteString("[")
		b.WriteString(strings.ToUpper(level))
		b.WriteString("] ")
	}
	b.WriteString(title)
	if category != "" {
		b.WriteString(" (")
		b.WriteString(category)
		b.WriteString(")")
	}
	if strings.TrimSpace(content) != "" {
		b.WriteString("\n")
		b.WriteString(content)
	}
	if strings.TrimSpace(actionURL) != "" {
		b.WriteString("\n")
		b.WriteString(actionURL)
	}
	return map[string]any{
		"msg_type": "text",
		"content": map[string]any{
			"text": b.String(),
		},
	}
}

// signDingTalkURL 为钉钉 Webhook 附加可选的 HMAC-SHA256 签名参数。
func signDingTalkURL(webhookURL, secret string, timestampMs int64) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return webhookURL, nil
	}
	u, err := url.Parse(webhookURL)
	if err != nil {
		return "", fmt.Errorf("invalid dingtalk webhook url: %w", err)
	}
	stringToSign := fmt.Sprintf("%d\n%s", timestampMs, secret)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stringToSign))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	q := u.Query()
	q.Set("timestamp", strconv.FormatInt(timestampMs, 10))
	q.Set("sign", sig)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// dispatchExternal 按渠道类型执行单次外部推送（5s 超时）。
func dispatchExternal(ctx context.Context, client *http.Client, ch ChannelConfig, title, content, category, level, actionURL string) error {
	pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
	defer cancel()

	switch ch.ChannelType {
	case msgapi.ChannelWeCom:
		if strings.TrimSpace(ch.WebhookURL) == "" {
			return fmt.Errorf("wecom webhook url is empty")
		}
		return postJSON(pushCtx, client, ch.WebhookURL, buildWeComPayload(title, content, category, level, actionURL))

	case msgapi.ChannelDingTalk:
		if strings.TrimSpace(ch.WebhookURL) == "" {
			return fmt.Errorf("dingtalk webhook url is empty")
		}
		targetURL, err := signDingTalkURL(ch.WebhookURL, ch.Secret, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		return postJSON(pushCtx, client, targetURL, buildDingTalkPayload(title, content, category, level, actionURL))

	case msgapi.ChannelFeishu:
		if strings.TrimSpace(ch.WebhookURL) == "" {
			return fmt.Errorf("feishu webhook url is empty")
		}
		return postJSON(pushCtx, client, ch.WebhookURL, buildFeishuPayload(title, content, category, level, actionURL))

	case msgapi.ChannelSMTP:
		return sendSMTP(pushCtx, ch, title, content, category, level, actionURL)

	default:
		return fmt.Errorf("unsupported channel type: %s", ch.ChannelType)
	}
}

func postJSON(ctx context.Context, client *http.Client, targetURL string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func sendSMTP(ctx context.Context, ch ChannelConfig, title, content, category, level, actionURL string) error {
	if strings.TrimSpace(ch.SMTPHost) == "" {
		return fmt.Errorf("smtp host is empty")
	}
	from := strings.TrimSpace(ch.SMTPFrom)
	if from == "" {
		from = strings.TrimSpace(ch.SMTPUser)
	}
	if from == "" {
		return fmt.Errorf("smtp sender address is empty")
	}
	port := ch.SMTPPort
	if port <= 0 {
		port = 587
	}
	addr := fmt.Sprintf("%s:%d", ch.SMTPHost, port)
	var auth smtp.Auth
	if ch.SMTPUser != "" {
		auth = smtp.PlainAuth("", ch.SMTPUser, ch.SMTPPass, ch.SMTPHost)
	}
	msgBody := formatMarkdownBody(title, content, category, level, actionURL)
	raw := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: [%s] %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		from, from, strings.ToUpper(level), title, msgBody)

	errCh := make(chan error, 1)
	go func() {
		errCh <- smtp.SendMail(addr, auth, from, []string{from}, []byte(raw))
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}
