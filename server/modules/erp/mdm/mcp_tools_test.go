package mdm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpapi "base-admin/modules/mcp/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"github.com/google/uuid"
)

func TestPartnerSearchDualPermissionGuard(t *testing.T) {
	k := &boot.Kernel{Ext: ext.NewRegistry()}
	(&Module{}).registerMCPTools(k)

	var partnerTool ext.AgentTool
	var found bool
	for _, item := range k.Ext.AgentTool.Items() {
		if item.Value.Name == "erp.partner.search" {
			partnerTool = item.Value
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected erp.partner.search tool to be registered")
	}

	// 1. 仅具备供应商查询权时，查询 customer 必须被拒绝
	supOnlyCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{PermSupplierList.Code: {}},
	})
	supOnlyCtx = mcpapi.WithMeta(supOnlyCtx, mcpapi.ContextMeta{IsMCP: true, MaxSensitivity: mcpapi.SensitivityS1})
	if _, err := partnerTool.Handler(supOnlyCtx, json.RawMessage(`{"partnerType":"customer"}`)); err == nil || !strings.Contains(err.Error(), PermCustomerList.Code) {
		t.Fatalf("expected customer search without %s to be denied, got %v", PermCustomerList.Code, err)
	}

	// 2. 仅具备客户查询权时，查询 supplier 必须被拒绝
	custOnlyCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{PermCustomerList.Code: {}},
	})
	custOnlyCtx = mcpapi.WithMeta(custOnlyCtx, mcpapi.ContextMeta{IsMCP: true, MaxSensitivity: mcpapi.SensitivityS1})
	if _, err := partnerTool.Handler(custOnlyCtx, json.RawMessage(`{"partnerType":"supplier"}`)); err == nil || !strings.Contains(err.Error(), PermSupplierList.Code) {
		t.Fatalf("expected supplier search without %s to be denied, got %v", PermSupplierList.Code, err)
	}

	// 3. 账号双权限齐全，但 PAT allowed_perms 仅放行 supplier，查 customer 同样必须被拒绝
	patLimitedCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID: uuid.New(),
		Permissions: map[string]struct{}{
			PermCustomerList.Code: {},
			PermSupplierList.Code: {},
		},
	})
	patLimitedCtx = mcpapi.WithMeta(patLimitedCtx, mcpapi.ContextMeta{
		IsMCP:          true,
		MaxSensitivity: mcpapi.SensitivityS1,
		AllowedPerms:   []string{PermSupplierList.Code},
	})
	if _, err := partnerTool.Handler(patLimitedCtx, json.RawMessage(`{"partnerType":"customer"}`)); err == nil || !strings.Contains(err.Error(), PermCustomerList.Code) {
		t.Fatalf("expected PAT allowed_perms to block customer search, got %v", err)
	}

	// 4. 非法 partnerType 拒绝
	if _, err := partnerTool.Handler(patLimitedCtx, json.RawMessage(`{"partnerType":"invalid"}`)); err == nil {
		t.Fatalf("expected invalid partnerType to fail")
	}
}
