package platform

import (
	"context"
	"strings"
	"testing"

	api "base-admin/modules/platform/api"
)

func TestWithoutMessageDetachable(t *testing.T) {
	mod := New(nil, WithoutMessage())

	for _, sub := range mod.SubModules() {
		if sub.Name() == "message" {
			t.Fatalf("expected message submodule to be detached")
		}
	}
	for _, tbl := range mod.Schema().Tables {
		if strings.HasPrefix(tbl.Name, "msg_") {
			t.Fatalf("expected no msg_* table in schema when message is detached, got %s", tbl.Name)
		}
	}
	for _, p := range mod.Perms() {
		if strings.HasPrefix(p.Code, "message:") {
			t.Fatalf("expected no message:* perm when message is detached, got %s", p.Code)
		}
	}

	sender := mod.Sender()
	if _, ok := sender.(api.NoopSender); !ok {
		t.Fatalf("expected NoopSender when message is detached, got %T", sender)
	}
	sender.RegisterScene(api.SceneMeta{Code: "workflow.notify", Module: "workflow", Name: "审批", Category: api.CategoryApproval, DefaultLevel: api.LevelWarn})
	if err := sender.Send(context.Background(), api.SendReq{Scene: "workflow.notify", Title: "test"}); err != nil {
		t.Fatalf("NoopSender.Send failed: %v", err)
	}
}

func TestWithoutWatermarkDetachable(t *testing.T) {
	mod := New(nil, WithoutWatermark())

	for _, sub := range mod.SubModules() {
		if sub.Name() == "watermark" {
			t.Fatalf("expected watermark submodule to be detached")
		}
	}
	for _, tbl := range mod.Schema().Tables {
		if tbl.Name == "sys_watermark_config" {
			t.Fatalf("expected no sys_watermark_config table when watermark is detached")
		}
	}
	for _, p := range mod.Perms() {
		if strings.HasPrefix(p.Code, "watermark:") {
			t.Fatalf("expected no watermark:* perm when watermark is detached, got %s", p.Code)
		}
	}
}
