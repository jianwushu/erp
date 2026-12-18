package file

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// StorageDriver 底层对象存储驱动契约。
type StorageDriver interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

// Config file 模块配置段（对应配置文件中的 file: 节点）。
type Config struct {
	Driver      string   `mapstructure:"driver"`      // local | s3，默认 local
	LocalDir    string   `mapstructure:"localDir"`    // 默认 ./data/files
	MaxSizeMB   int      `mapstructure:"maxSizeMB"`   // 默认 20
	AllowedExts []string `mapstructure:"allowedExts"` // 留空则使用默认安全白名单
	S3          S3Config `mapstructure:"s3"`
}

// S3Config 兼容 AWS S3 / MinIO / 阿里云 OSS / 腾讯云 COS 的对象存储配置。
type S3Config struct {
	Endpoint     string `mapstructure:"endpoint"`
	Region       string `mapstructure:"region"`
	Bucket       string `mapstructure:"bucket"`
	AccessKey    string `mapstructure:"accessKey"`
	SecretKey    string `mapstructure:"secretKey"`
	UsePathStyle bool   `mapstructure:"usePathStyle"` // MinIO 通常为 true，OSS/COS 为 false
	Prefix       string `mapstructure:"prefix"`
}

func newStorageDriver(cfg Config) (StorageDriver, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Driver)) {
	case "", "local":
		dir := strings.TrimSpace(cfg.LocalDir)
		if dir == "" {
			dir = "./data/files"
		}
		return newLocalDriver(dir)
	case "s3":
		return newS3Driver(cfg.S3)
	default:
		return nil, fmt.Errorf("file: unsupported storage driver %q", cfg.Driver)
	}
}

// localDriver 本地文件系统存储驱动，内置路径穿越校验。
type localDriver struct {
	baseDir string
}

func newLocalDriver(dir string) (*localDriver, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("file: resolve localDir %q: %w", dir, err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("file: create localDir %q: %w", abs, err)
	}
	return &localDriver{baseDir: abs}, nil
}

func (d *localDriver) resolvePath(key string) (string, error) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(key, "\\", "/"))
	if cleaned == "" || strings.HasPrefix(cleaned, "/") || strings.Contains(cleaned, "\x00") {
		return "", fmt.Errorf("file: invalid storage key %q", key)
	}
	parts := strings.Split(cleaned, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return "", fmt.Errorf("file: path traversal rejected in key %q", key)
		}
	}
	full := filepath.Join(d.baseDir, filepath.FromSlash(cleaned))
	rel, err := filepath.Rel(d.baseDir, full)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("file: path escapes baseDir for key %q", key)
	}
	return full, nil
}

func (d *localDriver) Put(_ context.Context, key string, data []byte, _ string) error {
	full, err := d.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("file: mkdir for key %q: %w", key, err)
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return fmt.Errorf("file: write key %q: %w", key, err)
	}
	return nil
}

func (d *localDriver) Get(_ context.Context, key string) ([]byte, error) {
	full, err := d.resolvePath(key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("file: key %q not found: %w", key, os.ErrNotExist)
		}
		return nil, fmt.Errorf("file: read key %q: %w", key, err)
	}
	return data, nil
}

func (d *localDriver) Delete(_ context.Context, key string) error {
	full, err := d.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("file: remove key %q: %w", key, err)
	}
	return nil
}

// s3Driver 基于 Go 标准库实现的 AWS SigV4 对象存储驱动（零外部依赖，兼容 MinIO/OSS/COS）。
type s3Driver struct {
	scheme       string
	host         string
	bucket       string
	region       string
	accessKey    string
	secretKey    string
	usePathStyle bool
	prefix       string
	client       *http.Client
}

func newS3Driver(cfg S3Config) (*s3Driver, error) {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		return nil, errors.New("file: s3.endpoint is required")
	}
	if !strings.Contains(endpoint, "://") {
		endpoint = "https://" + endpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("file: invalid s3.endpoint %q", cfg.Endpoint)
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, errors.New("file: s3.bucket is required")
	}
	if strings.TrimSpace(cfg.AccessKey) == "" || strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, errors.New("file: s3.accessKey and s3.secretKey are required")
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}
	return &s3Driver{
		scheme:       u.Scheme,
		host:         u.Host,
		bucket:       bucket,
		region:       region,
		accessKey:    cfg.AccessKey,
		secretKey:    cfg.SecretKey,
		usePathStyle: cfg.UsePathStyle,
		prefix:       strings.Trim(strings.TrimSpace(cfg.Prefix), "/"),
		client:       &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (s *s3Driver) objectURL(key string) (reqURL, host, canonicalURI string, err error) {
	cleaned := strings.Trim(strings.ReplaceAll(strings.TrimSpace(key), "\\", "/"), "/")
	if cleaned == "" || strings.Contains(cleaned, "..") {
		return "", "", "", fmt.Errorf("file: invalid s3 key %q", key)
	}
	if s.prefix != "" {
		cleaned = path.Join(s.prefix, cleaned)
	}
	if s.usePathStyle {
		host = s.host
		canonicalURI = "/" + awsURIEncodePath(s.bucket+"/"+cleaned)
	} else {
		host = s.bucket + "." + s.host
		canonicalURI = "/" + awsURIEncodePath(cleaned)
	}
	reqURL = fmt.Sprintf("%s://%s%s", s.scheme, host, canonicalURI)
	return reqURL, host, canonicalURI, nil
}

func (s *s3Driver) Put(ctx context.Context, key string, data []byte, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	resp, err := s.doSigned(ctx, http.MethodPut, key, data, map[string]string{
		"Content-Type": contentType,
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("file: s3 PUT %s failed: status=%d body=%s", key, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (s *s3Driver) Get(ctx context.Context, key string) ([]byte, error) {
	resp, err := s.doSigned(ctx, http.MethodGet, key, nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("file: s3 key %q not found: %w", key, os.ErrNotExist)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("file: s3 GET %s failed: status=%d body=%s", key, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return io.ReadAll(resp.Body)
}

func (s *s3Driver) Delete(ctx context.Context, key string) error {
	resp, err := s.doSigned(ctx, http.MethodDelete, key, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return fmt.Errorf("file: s3 DELETE %s failed: status=%d body=%s", key, resp.StatusCode, strings.TrimSpace(string(msg)))
}

func (s *s3Driver) doSigned(ctx context.Context, method, key string, payload []byte, extraHeaders map[string]string) (*http.Response, error) {
	reqURL, host, canonicalURI, err := s.objectURL(key)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if len(payload) > 0 {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, reqURL, body)
	if err != nil {
		return nil, err
	}
	req.Host = host
	if len(payload) > 0 {
		req.ContentLength = int64(len(payload))
	}

	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256HexBytes(payload)

	headersToSign := map[string]string{
		"host":                 host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	req.Header.Set("X-Amz-Date", amzDate)
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
		headersToSign[strings.ToLower(k)] = strings.TrimSpace(v)
	}

	headerKeys := make([]string, 0, len(headersToSign))
	for k := range headersToSign {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	var canonicalHeaders strings.Builder
	for _, k := range headerKeys {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(headersToSign[k])
		canonicalHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(headerKeys, ";")

	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		"",
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256HexBytes([]byte(canonicalRequest)),
	}, "\n")

	signingKey := awsSigV4SigningKey(s.secretKey, dateStamp, s.region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, credentialScope, signedHeaders, signature)
	req.Header.Set("Authorization", authHeader)

	return s.client.Do(req)
}

func sha256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func awsSigV4SigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	return hmacSHA256(kService, []byte("aws4_request"))
}

// awsURIEncodePath 按 AWS SigV4 规范编码路径各段，保留斜杠。
func awsURIEncodePath(p string) string {
	segments := strings.Split(p, "/")
	for i, seg := range segments {
		segments[i] = awsURIEncodeSegment(seg)
	}
	return strings.Join(segments, "/")
}

func awsURIEncodeSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
