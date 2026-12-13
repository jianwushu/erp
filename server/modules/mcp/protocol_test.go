package mcp

import (
	"context"
	"encoding/json"
	"testing"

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
