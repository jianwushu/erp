package mcp

import (
	"context"
	"testing"

	"base-admin/modules/mcp/api"
	"github.com/google/uuid"
)

func TestSensitivityValidationAndContext(t *testing.T) {
	if !api.IsValidSensitivity("") || !api.IsValidSensitivity("S0") || !api.IsValidSensitivity("S1") || !api.IsValidSensitivity("s2") {
		t.Fatal("expected empty/S0/S1/S2 to be valid")
	}
	if api.IsValidSensitivity("S3") || api.IsValidSensitivity("S9") {
		t.Fatal("S3 and unknown levels must be rejected")
	}
	if got := api.NormalizeSensitivity("S3"); got != api.SensitivityS1 {
		t.Fatalf("expected S3 to downgrade to S1, got %s", got)
	}
	if got := api.NormalizeSensitivity("s2"); got != api.SensitivityS2 {
		t.Fatalf("expected s2 -> S2, got %s", got)
	}

	ctx := api.WithMeta(context.Background(), api.ContextMeta{
		IsMCP:          true,
		TokenID:        uuid.New(),
		TokenName:      "erp-bot",
		MaxSensitivity: "S2",
	})
	if !api.IsMCP(ctx) {
		t.Fatal("expected IsMCP=true")
	}
	if api.MaxSensitivity(ctx) != api.SensitivityS2 {
		t.Fatalf("expected MaxSensitivity=S2, got %s", api.MaxSensitivity(ctx))
	}
	if api.TokenName(ctx) != "erp-bot" {
		t.Fatalf("expected TokenName=erp-bot, got %s", api.TokenName(ctx))
	}
}
