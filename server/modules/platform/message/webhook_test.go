package message

import (
	"bufio"
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestIsValidWebhookURLBlocksInternalAddresses(t *testing.T) {
	blocked := []string{
		"http://127.0.0.1/hook",
		"http://10.0.0.5/hook",
		"http://192.168.1.10/hook",
		"http://169.254.169.254/latest/meta-data",
		"http://[::1]/hook",
		"http://100.64.0.1/hook",
		"ftp://example.com/hook",
		"http:///nohost",
	}
	for _, u := range blocked {
		if isValidWebhookURL(u) {
			t.Errorf("expected %q to be rejected", u)
		}
	}
	allowed := []string{
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc",
		"https://oapi.dingtalk.com/robot/send?access_token=abc",
		"https://open.feishu.cn/open-apis/bot/v2/hook/abc",
	}
	for _, u := range allowed {
		if !isValidWebhookURL(u) {
			t.Errorf("expected %q to be allowed", u)
		}
	}
}

func TestParseSMTPRecipients(t *testing.T) {
	got, err := parseSMTPRecipients("   ")
	if err != nil || len(got) != 0 {
		t.Fatalf("expected empty nil slice, got %v, err=%v", got, err)
	}

	got, err = parseSMTPRecipients("a@example.com, b@example.com；a@example.com\nc@example.com，d@example.com")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	invalidCases := []string{
		"not-an-email",
		"@example.com",
		"user@",
		"user@localhost",
		"a@b@c.com",
		"good@example.com, bad",
	}
	for _, raw := range invalidCases {
		if _, err := parseSMTPRecipients(raw); err == nil {
			t.Errorf("expected error for %q, got nil", raw)
		}
	}
}

func TestDialSMTPClientImplicitTLSOnPort465(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer func() { _ = ln.Close() }()

	firstByteCh := make(chan byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 1)
		if n, _ := conn.Read(buf); n == 1 {
			firstByteCh <- buf[0]
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// 端口传 465，期望客户端先发起 TLS ClientHello（首字节 0x16）而非等待明文 SMTP banner
	_, _ = dialSMTPClient(ctx, ln.Addr().String(), "smtp.example.com", 465)

	select {
	case b := <-firstByteCh:
		if b != 0x16 {
			t.Fatalf("expected TLS ClientHello record byte 0x16, got 0x%x", b)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for TLS ClientHello on port 465")
	}
}

func TestDialSMTPClientPlainOnPort587(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer func() { _ = ln.Close() }()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Write([]byte("220 smtp.example.com ESMTP ready\r\n"))
		r := bufio.NewReader(conn)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				_, _ = conn.Write([]byte("250-smtp.example.com\r\n250 OK\r\n"))
			case strings.HasPrefix(upper, "QUIT"):
				_, _ = conn.Write([]byte("221 Bye\r\n"))
				return
			default:
				_, _ = conn.Write([]byte("250 OK\r\n"))
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	client, err := dialSMTPClient(ctx, ln.Addr().String(), "smtp.example.com", 587)
	if err != nil {
		t.Fatalf("dialSMTPClient(587) failed: %v", err)
	}
	_ = client.Quit()
}
