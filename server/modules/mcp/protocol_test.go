package mcp

import (
	"context"
	"encoding/json"
	"testing"

	mcpapi "base-admin/modules/mcp/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"github.com/google/uuid"
)

func TestMCPProtocolPermissionAndRiskGuard(t *testing.T) {
	k := &boot.Kernel{Ext: ext.NewRegistry()}
	permRead := authz.Perm{Code: "demo:read", Name: "Demo Read"}
	permWrite := authz.Perm{Code: "demo:write", Name: "Demo Write"}

	type echoIn struct {
		Text string `json:"text" binding:"required"`
	}
	k.Ext.AgentTool.Add("demo", ext.NewTool[echoIn]("demo_echo", "Echo text", permRead, ext.RiskRead, func(_ context.Context, in echoIn) (any, error) {
		return map[string]string{"echo": in.Text}, nil
	}))
	k.Ext.AgentTool.Add("demo", ext.NewTool[echoIn]("demo_write", "Write text", permWrite, ext.RiskWrite, func(_ context.Context, in echoIn) (any, error) {
		return map[string]string{"written": in.Text}, nil
	}))
	k.Ext.AgentTool.Add("demo", ext.NewTool[echoIn]("demo_destroy", "Destroy", permWrite, ext.RiskDestructive, func(_ context.Context, _ echoIn) (any, error) {
		return "destroyed", nil
	}))

	svc := NewService(k, Config{RateLimitPerMin: 60})

	// 仅拥有 mcp:call 与 demo:read，且为外部只读 PAT
	ctx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID: uuid.New(),
		Permissions: map[string]struct{}{
			PermCall.Code: {},
			permRead.Code: {},
			permWrite.Code: {},
		},
	})
	ctx = withTokenPolicy(ctx, &tokenPolicy{
		AllowWrite: false,
		IsExternal: true,
	})

	// 1. initialize
	initResp := svc.HandleRPC(ctx, rpcRequest{JSONRPC: "2.0", ID: 1, Method: "initialize"})
	if initResp == nil || initResp.Error != nil {
		t.Fatalf("initialize failed: %+v", initResp)
	}

	// 2. tools/list 应只返回 demo_echo（写与破坏性工具被裁剪）
	tools := svc.ListTools(ctx)
	if len(tools) != 1 || tools[0].Name != "demo_echo" {
		t.Fatalf("expected only demo_echo, got %+v", tools)
	}

	// 3. tools/call 正常调用只读工具
	callResp := svc.HandleRPC(ctx, rpcRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"demo_echo","arguments":{"text":"hello"}}`),
	})
	if callResp == nil || callResp.Error != nil {
		t.Fatalf("tools/call failed: %+v", callResp)
	}
	resMap := callResp.Result.(map[string]any)
	if isErr, _ := resMap["isError"].(bool); isErr {
		t.Fatalf("unexpected tool error: %+v", resMap)
	}

	// 4. 外部只读 PAT 调用写工具被拦截
	if _, err := svc.CallTool(ctx, "demo_write", json.RawMessage(`{"text":"x"}`)); err == nil {
		t.Fatalf("expected write tool to be blocked for read-only PAT")
	}

	// 5. 即使开启 AllowWrite，外部 Agent 仍禁止直接调用破坏性工具
	ctxWrite := withTokenPolicy(ctx, &tokenPolicy{AllowWrite: true, IsExternal: true})
	if _, err := svc.CallTool(ctxWrite, "demo_destroy", json.RawMessage(`{"text":"x"}`)); err == nil {
		t.Fatalf("expected destructive tool to be blocked for external agent")
	}
}

func TestMCPAllowedPermsForToolsAndResources(t *testing.T) {
	// 1. 验证 mcpapi.AllowsPerm 上下文约束语义
	if !mcpapi.AllowsPerm(context.Background(), "demo:read") {
		t.Fatalf("expected AllowsPerm to allow when not in MCP context")
	}
	ctxWildcard := mcpapi.WithMeta(context.Background(), mcpapi.ContextMeta{
		IsMCP:        true,
		AllowedPerms: []string{"*"},
	})
	if !mcpapi.AllowsPerm(ctxWildcard, "demo:other") {
		t.Fatalf("expected wildcard AllowedPerms to allow all perms")
	}
	ctxRestricted := mcpapi.WithMeta(context.Background(), mcpapi.ContextMeta{
		IsMCP:        true,
		AllowedPerms: []string{"demo:read"},
	})
	if !mcpapi.AllowsPerm(ctxRestricted, "demo:read") || mcpapi.AllowsPerm(ctxRestricted, "demo:other") {
		t.Fatalf("expected AllowedPerms to restrict to demo:read only")
	}

	// 2. 验证 Tool 与 Resource 的 AllowedPerms 交集裁剪与调用/读取拦截
	k := &boot.Kernel{Ext: ext.NewRegistry()}
	permRead := authz.Perm{Code: "demo:read", Name: "Demo Read"}
	permOther := authz.Perm{Code: "demo:other", Name: "Demo Other"}

	type emptyIn struct{}
	k.Ext.AgentTool.Add("demo", ext.NewTool[emptyIn]("tool_read", "Read tool", permRead, ext.RiskRead, func(_ context.Context, _ emptyIn) (any, error) {
		return map[string]string{"ok": "read"}, nil
	}))
	k.Ext.AgentTool.Add("demo", ext.NewTool[emptyIn]("tool_other", "Other tool", permOther, ext.RiskRead, func(_ context.Context, _ emptyIn) (any, error) {
		return map[string]string{"ok": "other"}, nil
	}))

	k.Ext.AgentResource.Add("demo", ext.AgentResource{
		URI:      "res://public",
		Name:     "Public",
		MimeType: "application/json",
		Read:     func(_ context.Context) (string, error) { return `{"public":true}`, nil },
	})
	k.Ext.AgentResource.Add("demo", ext.AgentResource{
		URI:      "res://read",
		Name:     "Read Only",
		MimeType: "application/json",
		Perm:     permRead,
		Read:     func(_ context.Context) (string, error) { return `{"read":true}`, nil },
	})
	k.Ext.AgentResource.Add("demo", ext.AgentResource{
		URI:      "res://other",
		Name:     "Other Only",
		MimeType: "application/json",
		Perm:     permOther,
		Read:     func(_ context.Context) (string, error) { return `{"other":true}`, nil },
	})

	svc := NewService(k, Config{RateLimitPerMin: 60})
	ctx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID: uuid.New(),
		Permissions: map[string]struct{}{
			PermCall.Code:  {},
			permRead.Code:  {},
			permOther.Code: {},
		},
	})
	ctx = withTokenPolicy(ctx, &tokenPolicy{
		MaxSensitivity: mcpapi.SensitivityS1,
		AllowedPerms:   map[string]struct{}{permRead.Code: {}},
		IsExternal:     true,
	})
	ctx = mcpapi.WithMeta(ctx, mcpapi.ContextMeta{
		IsMCP:          true,
		MaxSensitivity: mcpapi.SensitivityS1,
		AllowedPerms:   []string{permRead.Code},
	})

	tools := svc.ListTools(ctx)
	if len(tools) != 1 || tools[0].Name != "tool_read" {
		t.Fatalf("expected only tool_read visible, got %+v", tools)
	}
	if _, err := svc.CallTool(ctx, "tool_other", json.RawMessage(`{}`)); err == nil {
		t.Fatalf("expected tool_other to be denied by PAT allowed_perms")
	}
	if _, err := svc.CallTool(ctx, "tool_read", json.RawMessage(`{}`)); err != nil {
		t.Fatalf("expected tool_read allowed, got %v", err)
	}

	resources := svc.ListResources(ctx)
	if len(resources) != 2 {
		t.Fatalf("expected 2 visible resources (public + read), got %+v", resources)
	}
	for _, r := range resources {
		if r.URI == "res://other" {
			t.Fatalf("res://other should be hidden by allowed_perms")
		}
	}
	if _, _, err := svc.ReadResource(ctx, "res://other"); err == nil {
		t.Fatalf("expected res://other read to be denied by PAT allowed_perms")
	}
	if body, _, err := svc.ReadResource(ctx, "res://read"); err != nil || body != `{"read":true}` {
		t.Fatalf("expected res://read allowed, got body=%q err=%v", body, err)
	}
	if body, _, err := svc.ReadResource(ctx, "res://public"); err != nil || body != `{"public":true}` {
		t.Fatalf("expected res://public allowed, got body=%q err=%v", body, err)
	}
}
