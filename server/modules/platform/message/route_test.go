package message

import (
	"context"
	"strings"
	"testing"

	msgapi "base-admin/modules/platform/api"
)

func TestRegisterSceneAndDefaults(t *testing.T) {
	svc := newService(nil)
	svc.RegisterScene(msgapi.SceneMeta{
		Code:         "workflow.notify",
		Module:       "workflow",
		Name:         "审批流通知",
		Category:     msgapi.CategoryApproval,
		DefaultLevel: msgapi.LevelWarn,
		DefaultInbox: msgapi.BoolPtr(true),
	})
	svc.RegisterScene(msgapi.SceneMeta{
		Code:         "report.daily",
		Module:       "scheduler",
		Name:         "每日早报",
		DefaultInbox: msgapi.BoolPtr(false),
		IsBroadcast:  true,
	})

	meta, ok := svc.getScene("workflow.notify")
	if !ok || meta.Category != msgapi.CategoryApproval || !defaultInboxOf(meta) {
		t.Fatalf("unexpected workflow scene meta: %+v ok=%v", meta, ok)
	}
	meta2, ok := svc.getScene("report.daily")
	if !ok || meta2.Category != msgapi.CategorySystem || meta2.DefaultLevel != msgapi.LevelInfo || defaultInboxOf(meta2) {
		t.Fatalf("unexpected report.daily defaults: %+v ok=%v", meta2, ok)
	}
}

func TestRenderTemplateAndFallback(t *testing.T) {
	vars := map[string]any{"billNo": "PO-001", "initiator": "张三"}
	got := renderTemplate(nil, "单据 {{.billNo}} 由 {{.initiator}} 发起", "默认文案", vars)
	if got != "单据 PO-001 由 张三 发起" {
		t.Fatalf("unexpected rendered template: %q", got)
	}
	// 语法错误时安全回退默认文案
	fallback := renderTemplate(nil, "{{.unclosed", "默认文案", vars)
	if fallback != "默认文案" {
		t.Fatalf("expected fallback on invalid template, got %q", fallback)
	}
	// 空模板回退默认文案
	empty := renderTemplate(nil, "   ", "默认文案", vars)
	if empty != "默认文案" {
		t.Fatalf("expected fallback on empty template, got %q", empty)
	}
}

func TestWeComMentionDowngradesMarkdownToText(t *testing.T) {
	// 无 @人 时保持 markdown
	mdPayload := buildWeComPayloadWithOpts("标题", "**加粗内容**", msgapi.CategoryApproval, msgapi.LevelWarn, "", msgapi.FormatMarkdown, false, nil)
	if mdPayload["msgtype"] != "markdown" {
		t.Fatalf("expected markdown without mention, got %v", mdPayload["msgtype"])
	}

	// @全体 时自动切为 text 并附带 mentioned_list=["@all"]
	allPayload := buildWeComPayloadWithOpts("标题", "**加粗内容**", msgapi.CategoryApproval, msgapi.LevelWarn, "", msgapi.FormatMarkdown, true, nil)
	if allPayload["msgtype"] != "text" {
		t.Fatalf("expected text when mentionAll=true, got %v", allPayload["msgtype"])
	}
	textObj := allPayload["text"].(map[string]any)
	mentioned := textObj["mentioned_list"].([]string)
	if len(mentioned) != 1 || mentioned[0] != "@all" {
		t.Fatalf("unexpected mentioned_list: %+v", mentioned)
	}
	if strings.Contains(textObj["content"].(string), "**") {
		t.Fatalf("expected markdown markers stripped in text mode, got %q", textObj["content"])
	}

	// @指定人
	userPayload := buildWeComPayloadWithOpts("标题", "内容", msgapi.CategoryApproval, msgapi.LevelWarn, "", msgapi.FormatAuto, false, []string{"zhangsan", "lisi"})
	if userPayload["msgtype"] != "text" {
		t.Fatalf("expected text when mentionIDs non-empty, got %v", userPayload["msgtype"])
	}
	mentionedUsers := userPayload["text"].(map[string]any)["mentioned_list"].([]string)
	if len(mentionedUsers) != 2 || mentionedUsers[0] != "zhangsan" {
		t.Fatalf("unexpected mentioned users: %+v", mentionedUsers)
	}
}

func TestFeishuCardAndMentions(t *testing.T) {
	cardPayload := buildFeishuPayloadWithOpts("审批提醒", "**采购单**待处理", msgapi.CategoryApproval, msgapi.LevelUrgent, "/workflow/todo", "https://erp.example.com", msgapi.FormatMarkdown, true, nil)
	if cardPayload["msg_type"] != "interactive" {
		t.Fatalf("expected interactive card, got %v", cardPayload["msg_type"])
	}
	card := cardPayload["card"].(map[string]any)
	elements := card["elements"].([]any)
	if len(elements) != 3 {
		t.Fatalf("expected div + action button + note, got %d elements", len(elements))
	}
	divText := elements[0].(map[string]any)["text"].(map[string]any)["content"].(string)
	if !strings.Contains(divText, `<at id=all></at>`) {
		t.Fatalf("expected <at id=all></at> tag in feishu card, got %q", divText)
	}
	if strings.Contains(divText, "###") || strings.Contains(divText, "> 分类") {
		t.Fatalf("feishu lark_md should not contain unsupported ### or > syntax, got %q", divText)
	}

	// 验证飞书卡片原生支持按邮箱 @ 指定人
	emailCard := buildFeishuPayloadWithOpts("审批提醒", "请处理", msgapi.CategoryApproval, msgapi.LevelWarn, "", "", msgapi.FormatAuto, false, []string{"zhangsan@example.com"})
	emailDiv := emailCard["card"].(map[string]any)["elements"].([]any)[0].(map[string]any)["text"].(map[string]any)["content"].(string)
	if !strings.Contains(emailDiv, `<at email=zhangsan@example.com></at>`) {
		t.Fatalf("expected <at email=...> in feishu card, got %q", emailDiv)
	}
}

func TestNoopSenderSafeWhenDetached(t *testing.T) {
	s := msgapi.OrNoop(nil)
	s.RegisterScene(msgapi.SceneMeta{Code: "test.scene", Module: "test", Name: "Test", Category: msgapi.CategorySystem, DefaultLevel: msgapi.LevelInfo})
	if err := s.Send(context.Background(), msgapi.SendReq{Scene: "test.scene", Title: "hello"}); err != nil {
		t.Fatalf("NoopSender.Send should return nil, got %v", err)
	}
}
