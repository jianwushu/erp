package message

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	msgapi "base-admin/modules/platform/api"
)

const externalPushTimeout = 5 * time.Second

// deliveryPayload 经过场景路由、轻量模板渲染、文件加载后的标准化推送载荷。
type deliveryPayload struct {
	Title       string
	Content     string
	Category    string
	Level       string
	Format      string // auto | text | markdown
	ActionURL   string
	Files       []resolvedFile
	Target      RouteTarget
	ExtraEmails []string
}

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
	case msgapi.ChannelWeCom, msgapi.ChannelDingTalk, msgapi.ChannelFeishu, msgapi.ChannelSMTP,
		msgapi.ChannelWeComApp, msgapi.ChannelFeishuApp:
		return true
	default:
		return false
	}
}

// channelMatches 判断渠道是否匹配当前消息的级别与分类（用于未配置场景路由时的兜底匹配）。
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
	b.WriteString("**")
	if strings.EqualFold(strings.TrimSpace(level), msgapi.LevelUrgent) && !strings.Contains(title, "紧急") {
		b.WriteString("【紧急】")
	}
	b.WriteString(title)
	b.WriteString("**")
	if strings.TrimSpace(content) != "" {
		b.WriteString("\n\n")
		b.WriteString(strings.TrimSpace(content))
	}
	if u := strings.TrimSpace(actionURL); strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		b.WriteString("\n\n[查看详情](")
		b.WriteString(u)
		b.WriteString(")")
	}
	return b.String()
}

func formatPlainTextBody(title, content, level, absURL string) string {
	var b strings.Builder
	if strings.EqualFold(strings.TrimSpace(level), msgapi.LevelUrgent) && !strings.Contains(title, "紧急") {
		b.WriteString("【紧急】")
	}
	b.WriteString(title)
	if body := stripMarkdown(content); body != "" {
		b.WriteString("\n\n")
		b.WriteString(body)
	}
	if u := strings.TrimSpace(absURL); strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		b.WriteString("\n\n详情：")
		b.WriteString(u)
	}
	return b.String()
}

func appendFileLinks(content, baseURL string, files []resolvedFile) string {
	if len(files) == 0 {
		return content
	}
	lines := make([]string, 0, len(files))
	for _, f := range files {
		if abs := resolveActionURL(baseURL, f.DownloadURL); abs != "" {
			lines = append(lines, fmt.Sprintf("- 附件 [%s](%s)", f.FileName, abs))
		} else if f.FileName != "" {
			lines = append(lines, fmt.Sprintf("- 附件：%s", f.FileName))
		}
	}
	if len(lines) == 0 {
		return content
	}
	if strings.TrimSpace(content) == "" {
		return strings.Join(lines, "\n")
	}
	return content + "\n\n" + strings.Join(lines, "\n")
}

// buildWeComPayload 构造企业微信机器人默认 Markdown Webhook 载荷。
func buildWeComPayload(title, content, category, level, actionURL string) map[string]any {
	return buildWeComPayloadWithOpts(title, content, category, level, actionURL, msgapi.FormatMarkdown, false, nil)
}

// buildWeComPayloadWithOpts 构造企业微信群机器人载荷：
// 当需要 @全体 / @指定人 或显式指定 text 格式时自动切换为 text 类型（企微官方 markdown 不支持 mentioned_list）。
func buildWeComPayloadWithOpts(title, content, category, level, actionURL, format string, mentionAll bool, mentionIDs []string) map[string]any {
	needMention := mentionAll || len(mentionIDs) > 0
	if needMention || format == msgapi.FormatText {
		mentioned := make([]string, 0, len(mentionIDs)+1)
		if mentionAll {
			mentioned = append(mentioned, "@all")
		} else {
			mentioned = append(mentioned, mentionIDs...)
		}
		textBody := formatPlainTextBody(title, content, level, actionURL)
		textObj := map[string]any{"content": textBody}
		if len(mentioned) > 0 {
			textObj["mentioned_list"] = mentioned
		}
		return map[string]any{
			"msgtype": "text",
			"text":    textObj,
		}
	}
	return map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"content": formatMarkdownBody(title, content, category, level, actionURL),
		},
	}
}

// buildDingTalkPayload 构造钉钉机器人 Markdown Webhook 载荷。
func buildDingTalkPayload(title, content, category, level, actionURL string) map[string]any {
	return buildDingTalkPayloadWithOpts(title, content, category, level, actionURL, msgapi.FormatMarkdown, false)
}

func buildDingTalkPayloadWithOpts(title, content, category, level, actionURL, format string, mentionAll bool) map[string]any {
	var payload map[string]any
	if format == msgapi.FormatText {
		payload = map[string]any{
			"msgtype": "text",
			"text": map[string]any{
				"content": stripMarkdown(formatMarkdownBody(title, content, category, level, actionURL)),
			},
		}
	} else {
		payload = map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]any{
				"title": title,
				"text":  formatMarkdownBody(title, content, category, level, actionURL),
			},
		}
	}
	if mentionAll {
		payload["at"] = map[string]any{"isAtAll": true}
	}
	return payload
}

// buildFeishuPayload 构造飞书自定义机器人默认文本 Webhook 载荷。
func buildFeishuPayload(title, content, category, level, actionURL string) map[string]any {
	return buildFeishuPayloadWithOpts(title, content, category, level, actionURL, "", msgapi.FormatText, false, nil)
}

func categoryLabel(category string) string {
	switch strings.TrimSpace(category) {
	case msgapi.CategoryApproval:
		return "审批通知"
	case msgapi.CategoryAlert:
		return "异常预警"
	case msgapi.CategoryShortage:
		return "库存缺货"
	case msgapi.CategorySystem:
		return "系统消息"
	default:
		return strings.TrimSpace(category)
	}
}

// buildFeishuCardElements 构造精简美观的飞书交互卡片元素：
// Header 已承载标题与级别色，正文不再重复标题，也不使用 lark_md 不支持的 ### / > 语法。
func buildFeishuCardElements(content, category, absURL, atPrefix string) []any {
	body := strings.TrimSpace(content)
	if atPrefix != "" {
		if body != "" {
			body = atPrefix + "\n" + body
		} else {
			body = strings.TrimSpace(atPrefix)
		}
	}
	if body == "" {
		body = "请前往系统查看详情"
	}
	elements := []any{
		map[string]any{
			"tag":  "div",
			"text": map[string]any{"tag": "lark_md", "content": truncateRunes(body, 2000)},
		},
	}
	if absURL != "" {
		elements = append(elements, map[string]any{
			"tag": "action",
			"actions": []any{
				map[string]any{
					"tag":  "button",
					"text": map[string]any{"tag": "plain_text", "content": "查看详情"},
					"type": "primary",
					"url":  absURL,
				},
			},
		})
	}
	if catLabel := categoryLabel(category); catLabel != "" {
		elements = append(elements, map[string]any{
			"tag": "note",
			"elements": []any{
				map[string]any{"tag": "plain_text", "content": catLabel},
			},
		})
	}
	return elements
}

// buildFeishuCardAt 构造飞书交互卡片（lark_md）专用的 @ 语法：
// 支持 <at id=all></at>、<at id=ou_xxx></at> 以及原生邮箱 <at email=xxx@example.com></at>。
func buildFeishuCardAt(mentionAll bool, mentionTargets []string) string {
	if mentionAll {
		return "<at id=all></at>"
	}
	if len(mentionTargets) == 0 {
		return ""
	}
	parts := make([]string, 0, len(mentionTargets))
	for _, target := range mentionTargets {
		t := strings.TrimSpace(target)
		if t == "" {
			continue
		}
		if strings.Contains(t, "@") {
			parts = append(parts, fmt.Sprintf("<at email=%s></at>", t))
		} else {
			parts = append(parts, fmt.Sprintf("<at id=%s></at>", t))
		}
	}
	return strings.Join(parts, " ")
}

// buildFeishuTextAt 构造飞书纯文本（text）消息专用的 @ 语法（仅支持 all 或 open_id）。
func buildFeishuTextAt(mentionAll bool, mentionTargets []string) string {
	if mentionAll {
		return `<at user_id="all">所有人</at>`
	}
	if len(mentionTargets) == 0 {
		return ""
	}
	parts := make([]string, 0, len(mentionTargets))
	for _, target := range mentionTargets {
		t := strings.TrimSpace(target)
		if t == "" || strings.Contains(t, "@") {
			continue
		}
		parts = append(parts, fmt.Sprintf(`<at user_id="%s"></at>`, t))
	}
	return strings.Join(parts, " ")
}

// buildFeishuPayloadWithOpts 构造飞书自定义机器人载荷：支持 interactive 卡片与 text，并支持 @全体/@指定人（卡片原生支持邮箱 @）。
func buildFeishuPayloadWithOpts(title, content, category, level, actionURL, portalBaseURL, format string, mentionAll bool, mentionTargets []string) map[string]any {
	absURL := resolveActionURL(portalBaseURL, actionURL)
	useCard := format == msgapi.FormatMarkdown ||
		(format == msgapi.FormatAuto && (absURL != "" || strings.Contains(content, "**") || strings.Contains(content, "\n") || len(mentionTargets) > 0))
	if useCard {
		cardAt := buildFeishuCardAt(mentionAll, mentionTargets)
		return map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"config": map[string]any{"wide_screen_mode": true},
				"header": map[string]any{
					"title":    map[string]any{"tag": "plain_text", "content": truncateRunes(title, 100)},
					"template": feishuHeaderTemplate(level),
				},
				"elements": buildFeishuCardElements(content, category, absURL, cardAt),
			},
		}
	}

	var b strings.Builder
	if textAt := buildFeishuTextAt(mentionAll, mentionTargets); textAt != "" {
		b.WriteString(textAt)
		b.WriteString(" ")
	}
	b.WriteString(title)
	if strings.TrimSpace(content) != "" {
		b.WriteString("\n")
		b.WriteString(stripMarkdown(content))
	}
	if absURL != "" {
		b.WriteString("\n")
		b.WriteString(absURL)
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

// isDisallowedIP 判断目标 IP 是否属于回环、私网、链路本地、组播、未指定或运营商级 NAT 地址。
func isDisallowedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true // 100.64.0.0/10 CGNAT
	}
	return false
}

// resolveAllowedIPs 解析主机名并拒绝任一不安全地址，防止 Webhook/SMTP 访问内网（SSRF）。
func resolveAllowedIPs(ctx context.Context, host string) ([]net.IP, error) {
	h := strings.TrimSpace(host)
	if h == "" {
		return nil, errors.New("empty host")
	}
	if ip := net.ParseIP(h); ip != nil {
		if isDisallowedIP(ip) {
			return nil, fmt.Errorf("address %s is not allowed", ip)
		}
		return []net.IP{ip}, nil
	}
	rctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(rctx, h)
	if err != nil {
		return nil, fmt.Errorf("resolve host %q: %w", h, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("no address found for host %q", h)
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if isDisallowedIP(a.IP) {
			return nil, fmt.Errorf("host %q resolves to disallowed address %s", h, a.IP)
		}
		out = append(out, a.IP)
	}
	return out, nil
}

// safeDialContext 在建立连接前解析并校验目标地址，阻断 DNS 重绑定与内网访问。
func safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := resolveAllowedIPs(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: externalPushTimeout}
	var lastErr error
	for _, ip := range ips {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no allowed address for host %q", host)
	}
	return nil, lastErr
}

// isValidWebhookURL 校验 Webhook 地址协议、主机，并拒绝字面量内网/回环地址。
func isValidWebhookURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.Host == "" {
		return false
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && isDisallowedIP(ip) {
		return false
	}
	return true
}

// uploadWeComWebhookFile 上传文件到企业微信群机器人临时素材接口，返回 media_id。
func uploadWeComWebhookFile(ctx context.Context, client *http.Client, webhookURL string, f resolvedFile) (string, error) {
	u, err := url.Parse(strings.TrimSpace(webhookURL))
	if err != nil {
		return "", err
	}
	key := u.Query().Get("key")
	if key == "" {
		return "", fmt.Errorf("wecom webhook url missing key parameter")
	}
	uploadURL := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/webhook/upload_media?key=%s&type=file", url.QueryEscape(key))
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

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		return "", sanitizeHTTPRequestError(uploadURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var out struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		MediaID string `json:"media_id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("wecom webhook upload decode failed: %w", err)
	}
	if out.ErrCode != 0 || out.MediaID == "" {
		return "", fmt.Errorf("wecom webhook upload errcode=%d errmsg=%s", out.ErrCode, out.ErrMsg)
	}
	return out.MediaID, nil
}

// dispatchExternal 兼容旧签名（供 TestChannel 等简单调用复用）。
func dispatchExternal(ctx context.Context, client *http.Client, ch ChannelConfig, title, content, category, level, actionURL string, smtpRecipients []string) error {
	return dispatchExternalPayload(ctx, client, ch, deliveryPayload{
		Title:     title,
		Content:   content,
		Category:  category,
		Level:     level,
		Format:    msgapi.FormatAuto,
		ActionURL: actionURL,
	}, false, nil, smtpRecipients)
}

// dispatchExternalPayload 按渠道类型执行群机器人/SMTP 外部推送（支持 @人、富文本降级与文件消息）。
func dispatchExternalPayload(
	ctx context.Context,
	client *http.Client,
	ch ChannelConfig,
	p deliveryPayload,
	mentionAll bool,
	mentionIDs []string,
	smtpRecipients []string,
) error {
	pushCtx, cancel := context.WithTimeout(ctx, externalPushTimeout*2)
	defer cancel()

	format := p.Format
	if format == "" {
		format = msgapi.FormatAuto
	}

	switch ch.ChannelType {
	case msgapi.ChannelWeCom:
		if strings.TrimSpace(ch.WebhookURL) == "" {
			return fmt.Errorf("wecom webhook url is empty")
		}
		absURL := resolveActionURL(ch.PortalBaseURL, p.ActionURL)
		payload := buildWeComPayloadWithOpts(p.Title, p.Content, p.Category, p.Level, absURL, format, mentionAll, mentionIDs)
		if err := postJSON(pushCtx, client, ch.WebhookURL, payload); err != nil {
			return err
		}
		for _, f := range p.Files {
			if len(f.Content) == 0 {
				continue
			}
			mediaID, err := uploadWeComWebhookFile(pushCtx, client, ch.WebhookURL, f)
			if err != nil {
				return err
			}
			if err := postJSON(pushCtx, client, ch.WebhookURL, map[string]any{
				"msgtype": "file",
				"file":    map[string]any{"media_id": mediaID},
			}); err != nil {
				return err
			}
		}
		return nil

	case msgapi.ChannelDingTalk:
		if strings.TrimSpace(ch.WebhookURL) == "" {
			return fmt.Errorf("dingtalk webhook url is empty")
		}
		targetURL, err := signDingTalkURL(ch.WebhookURL, ch.Secret, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		content := appendFileLinks(p.Content, ch.PortalBaseURL, p.Files)
		return postJSON(pushCtx, client, targetURL, buildDingTalkPayloadWithOpts(p.Title, content, p.Category, p.Level, p.ActionURL, format, mentionAll))

	case msgapi.ChannelFeishu:
		if strings.TrimSpace(ch.WebhookURL) == "" {
			return fmt.Errorf("feishu webhook url is empty")
		}
		// 飞书群机器人不支持直接上传文件，自动降级为正文附带下载链接
		content := appendFileLinks(p.Content, ch.PortalBaseURL, p.Files)
		payload := buildFeishuPayloadWithOpts(p.Title, content, p.Category, p.Level, p.ActionURL, ch.PortalBaseURL, format, mentionAll, mentionIDs)
		if secret := strings.TrimSpace(ch.Secret); secret != "" {
			ts := time.Now().Unix()
			stringToSign := fmt.Sprintf("%d\n%s", ts, secret)
			mac := hmac.New(sha256.New, []byte(stringToSign))
			payload["timestamp"] = strconv.FormatInt(ts, 10)
			payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
		return postJSON(pushCtx, client, ch.WebhookURL, payload)

	case msgapi.ChannelSMTP:
		return sendSMTP(pushCtx, ch, p.Title, p.Content, p.Category, p.Level, p.ActionURL, smtpRecipients, p.Files)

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
		return sanitizeHTTPRequestError(targetURL, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// sanitizeHTTPRequestError 去除 *url.Error 中可能包含密钥的 query 与 userinfo，避免泄露到日志/接口错误。
func sanitizeHTTPRequestError(rawURL string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		if u, parseErr := url.Parse(rawURL); parseErr == nil {
			u.RawQuery = ""
			u.User = nil
			return fmt.Errorf("%s %s: %v", ue.Op, u.String(), ue.Err)
		}
		return fmt.Errorf("%s: %v", ue.Op, ue.Err)
	}
	return err
}

// sanitizeMailHeader 移除邮件头中的 CR/LF，防止邮件头注入。
func sanitizeMailHeader(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

func sendSMTP(ctx context.Context, ch ChannelConfig, title, content, category, level, actionURL string, toEmails []string, files []resolvedFile) error {
	host := strings.TrimSpace(ch.SMTPHost)
	if host == "" {
		return fmt.Errorf("smtp host is empty")
	}
	from := strings.TrimSpace(ch.SMTPFrom)
	if from == "" {
		from = strings.TrimSpace(ch.SMTPUser)
	}
	if from == "" {
		return fmt.Errorf("smtp sender address is empty")
	}
	from = sanitizeMailHeader(from)
	title = sanitizeMailHeader(title)
	level = sanitizeMailHeader(strings.ToUpper(level))
	port := ch.SMTPPort
	if port <= 0 {
		port = 587
	}
	if port > 65535 {
		return fmt.Errorf("invalid smtp port %d", port)
	}

	rcpts := make([]string, 0, len(toEmails)+1)
	seen := make(map[string]struct{})
	for _, e := range toEmails {
		e = sanitizeMailHeader(strings.TrimSpace(e))
		if e == "" || !strings.Contains(e, "@") {
			continue
		}
		if _, dup := seen[e]; !dup {
			seen[e] = struct{}{}
			rcpts = append(rcpts, e)
		}
	}
	if len(rcpts) == 0 {
		rcpts = append(rcpts, from)
	}

	allowedIPs, err := resolveAllowedIPs(ctx, host)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(allowedIPs[0].String(), strconv.Itoa(port))
	var auth smtp.Auth
	if ch.SMTPUser != "" {
		auth = smtp.PlainAuth("", ch.SMTPUser, ch.SMTPPass, ch.SMTPHost)
	}

	msgBody := formatMarkdownBody(title, content, category, level, actionURL)
	var rawBuf bytes.Buffer
	rawBuf.WriteString(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: [%s] %s\r\nMIME-Version: 1.0\r\n",
		from, strings.Join(rcpts, ", "), level, title))

	attachable := make([]resolvedFile, 0, len(files))
	for _, f := range files {
		if len(f.Content) > 0 {
			attachable = append(attachable, f)
		}
	}

	if len(attachable) == 0 {
		rawBuf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
		rawBuf.WriteString(msgBody)
	} else {
		boundary := fmt.Sprintf("msg-boundary-%d", time.Now().UnixNano())
		rawBuf.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=%q\r\n\r\n", boundary))
		rawBuf.WriteString(fmt.Sprintf("--%s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", boundary, msgBody))
		for _, f := range attachable {
			fname := sanitizeMailHeader(f.FileName)
			mimeType := sanitizeMailHeader(f.MimeType)
			rawBuf.WriteString(fmt.Sprintf("--%s\r\nContent-Type: %s; name=%q\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=%q\r\n\r\n",
				boundary, mimeType, fname, fname))
			encoded := base64.StdEncoding.EncodeToString(f.Content)
			for i := 0; i < len(encoded); i += 76 {
				end := i + 76
				if end > len(encoded) {
					end = len(encoded)
				}
				rawBuf.WriteString(encoded[i:end] + "\r\n")
			}
		}
		rawBuf.WriteString(fmt.Sprintf("--%s--\r\n", boundary))
	}

	client, err := dialSMTPClient(ctx, addr, host, port)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	if auth != nil {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return err
			}
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, r := range rcpts {
		if err := client.Rcpt(r); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(rawBuf.Bytes()); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}

// dialSMTPClient 建立 SMTP 连接：465 端口走隐式 SSL/TLS，其余端口走明文建连并按需 STARTTLS 升级。
func dialSMTPClient(ctx context.Context, addr, host string, port int) (*smtp.Client, error) {
	dialer := &net.Dialer{Timeout: externalPushTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if port == 465 {
		tlsConn := tls.Client(conn, &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, err
		}
		conn = tlsConn
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{
				ServerName: host,
				MinVersion: tls.VersionTLS12,
			}); err != nil {
				_ = client.Close()
				return nil, err
			}
		}
	}
	return client, nil
}
