package message

import (
	"strings"
	"testing"

	msgapi "base-admin/modules/platform/api"
)

func TestResolveActionURL(t *testing.T) {
	if got := resolveActionURL("", "/workflow/todo"); got != "" {
		t.Errorf("empty base should yield empty url, got %q", got)
	}
	if got := resolveActionURL("https://erp.example.com/", "/workflow/todo"); got != "https://erp.example.com/workflow/todo" {
		t.Errorf("unexpected resolved url: %q", got)
	}
	if got := resolveActionURL("https://erp.example.com", "workflow/todo"); got != "https://erp.example.com/workflow/todo" {
		t.Errorf("unexpected resolved url without leading slash: %q", got)
	}
	if got := resolveActionURL("https://erp.example.com", "https://other.example.com/x"); got != "https://other.example.com/x" {
		t.Errorf("absolute action url should be kept: %q", got)
	}
	if got := resolveActionURL("ftp://bad", "/x"); got != "" {
		t.Errorf("non-http base should yield empty url, got %q", got)
	}
}

func TestTruncateRunesAndPlainBody(t *testing.T) {
	if got := truncateRunes("审批通知测试", 3); got != "审批通" {
		t.Errorf("unexpected truncated string: %q", got)
	}
	if got := truncateRunes("abc", 10); got != "abc" {
		t.Errorf("short string should be unchanged, got %q", got)
	}
	body := plainBody("采购单 PO-001 待审批", msgapi.CategoryApproval, msgapi.LevelWarn)
	if !strings.Contains(body, "[WARN]") || !strings.Contains(body, "approval") || !strings.Contains(body, "PO-001") {
		t.Errorf("unexpected plain body: %q", body)
	}
}

func TestChannelTypeValidationCoversPerUserChannels(t *testing.T) {
	if !isValidChannelType(msgapi.ChannelWeComApp) || !isValidChannelType(msgapi.ChannelFeishuApp) {
		t.Fatalf("expected wecom_app and feishu_app to be valid channel types")
	}
	if !msgapi.IsPerUserChannel(msgapi.ChannelWeComApp) || !msgapi.IsPerUserChannel(msgapi.ChannelFeishuApp) {
		t.Fatalf("expected per-user channel detection to work")
	}
	if msgapi.IsPerUserChannel(msgapi.ChannelWeCom) || msgapi.IsPerUserChannel(msgapi.ChannelSMTP) {
		t.Fatalf("broadcast channels must not be treated as per-user channels")
	}

	ch := ChannelConfig{ChannelType: msgapi.ChannelWeComApp, Name: "企微应用"}
	if err := validateChannelInput(&ch); err == nil {
		t.Fatalf("expected missing corpId to be rejected")
	}
	ch.CorpID = "ww123"
	if err := validateChannelInput(&ch); err == nil {
		t.Fatalf("expected missing agentId to be rejected")
	}
	ch.AgentID = 1000002
	ch.MinLevel = msgapi.LevelWarn
	if err := validateChannelInput(&ch); err != nil {
		t.Fatalf("expected valid wecom_app channel, got %v", err)
	}

	fch := ChannelConfig{ChannelType: msgapi.ChannelFeishuApp, Name: "飞书应用"}
	if err := validateChannelInput(&fch); err == nil {
		t.Fatalf("expected missing appId to be rejected")
	}
	fch.AppID = "cli_xxx"
	fch.PortalBaseURL = "https://erp.example.com"
	if err := validateChannelInput(&fch); err != nil {
		t.Fatalf("expected valid feishu_app channel, got %v", err)
	}
}
