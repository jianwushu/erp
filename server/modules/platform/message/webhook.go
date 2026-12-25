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
		payload := buildFeishuPayload(title, content, category, level, actionURL)
		if secret := strings.TrimSpace(ch.Secret); secret != "" {
			ts := time.Now().Unix()
			stringToSign := fmt.Sprintf("%d\n%s", ts, secret)
			mac := hmac.New(sha256.New, []byte(stringToSign))
			payload["timestamp"] = strconv.FormatInt(ts, 10)
			payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
		return postJSON(pushCtx, client, ch.WebhookURL, payload)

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

func sendSMTP(ctx context.Context, ch ChannelConfig, title, content, category, level, actionURL string) error {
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
	raw := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: [%s] %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		from, from, level, title, msgBody)

	dialer := &net.Dialer{Timeout: externalPushTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = client.Close() }()

	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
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
	if err := client.Rcpt(from); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(raw)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}
