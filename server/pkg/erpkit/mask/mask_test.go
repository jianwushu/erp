package mask

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/money"
)

type sampleOrderDTO struct {
	BillNo        string           `json:"billNo" sens:"S0"`
	SupplierName  string           `json:"supplierName" sens:"S1"`
	SupplierPhone string           `json:"supplierPhone,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	Price         *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Lines         []sampleLineDTO  `json:"lines"`
}

type sampleLineDTO struct {
	ItemCode string           `json:"itemCode" sens:"S0"`
	Margin   *decimal.Decimal `json:"margin,omitempty" mask:"erp:field:margin" sens:"S2"`
}

func newSample() *sampleOrderDTO {
	p := money.MustParse("99.50")
	m := money.MustParse("18.25")
	return &sampleOrderDTO{
		BillNo:        "PO202612120001",
		SupplierName:  "星辰金属",
		SupplierPhone: "13800138000",
		Price:         &p,
		Lines: []sampleLineDTO{
			{ItemCode: "RAW-001", Margin: &m},
		},
	}
}

func TestMaskWebWarehouseKeeperNoPrice(t *testing.T) {
	sc := &authz.Scope{
		Permissions: map[string]struct{}{}, // 仓管员：无任何价格/成本/联系人字段权限
	}
	ctx := authz.IntoCtx(context.Background(), sc)

	dto := newSample()
	Apply(ctx, dto)

	if dto.BillNo != "PO202612120001" || dto.SupplierName != "星辰金属" {
		t.Fatalf("public fields should remain intact")
	}
	if dto.SupplierPhone != "***" {
		t.Fatalf("web redacted string want ***, got %q", dto.SupplierPhone)
	}
	if dto.Price != nil {
		t.Fatalf("price should be nil")
	}
	if dto.Lines[0].Margin != nil {
		t.Fatalf("nested line margin should be nil")
	}
}

func TestMaskMCPDefaultS1BlocksS2AndS3(t *testing.T) {
	// 即使归属账号是超级管理员，默认 MCP S1 也必须屏蔽 S2 和 S3
	sc := &authz.Scope{IsAdmin: true}
	ctx := authz.IntoCtx(context.Background(), sc)
	ctx = WithMCP(ctx, S1)

	dto := newSample()
	Apply(ctx, dto)

	if dto.BillNo != "PO202612120001" || dto.SupplierName != "星辰金属" {
		t.Fatalf("S0/S1 should be visible on MCP S1")
	}
	if dto.Price != nil || dto.Lines[0].Margin != nil {
		t.Fatalf("S2 fields must be blocked on MCP S1")
	}
	if dto.SupplierPhone != "" {
		t.Fatalf("S3 field must be emptied on MCP, got %q", dto.SupplierPhone)
	}
}

func TestMaskMCPS2AllowsS2WithPermButNeverS3(t *testing.T) {
	sc := &authz.Scope{
		Permissions: map[string]struct{}{
			PermPurPrice:       {},
			PermPartnerContact: {},
		},
	}
	ctx := authz.IntoCtx(context.Background(), sc)
	// 即使恶意尝试传 S3，WithMCP 必须强制封顶 S2
	ctx = WithMCP(ctx, S3)

	if MaxSensitivity(ctx) != S2 {
		t.Fatalf("MCP max sensitivity must be capped at S2, got %s", MaxSensitivity(ctx))
	}

	dto := newSample()
	Apply(ctx, dto)

	if dto.Price == nil || !dto.Price.Equal(money.MustParse("99.50")) {
		t.Fatalf("S2 pur_price should be visible with perm on MCP S2")
	}
	if dto.Lines[0].Margin != nil {
		t.Fatalf("S2 margin without perm must still be blocked")
	}
	if dto.SupplierPhone != "" {
		t.Fatalf("S3 must NEVER be returned via MCP even with perm")
	}
}

func TestHasFieldPermWebVsMCP(t *testing.T) {
	sc := &authz.Scope{
		Permissions: map[string]struct{}{
			PermPurPrice:       {},
			PermPartnerContact: {},
		},
	}
	webCtx := authz.IntoCtx(context.Background(), sc)
	if !HasFieldPerm(webCtx, PermPurPrice, S2) {
		t.Fatalf("web context with perm should allow S2 field")
	}
	if HasFieldPerm(webCtx, PermInvCost, S2) {
		t.Fatalf("web context without perm should deny S2 field")
	}
	if !HasFieldPerm(webCtx, PermPartnerContact, S3) {
		t.Fatalf("web context with perm should allow S3 field")
	}

	mcpS1Ctx := WithMCP(webCtx, S1)
	if HasFieldPerm(mcpS1Ctx, PermPurPrice, S2) {
		t.Fatalf("MCP S1 must block S2 field even with user perm")
	}
	if !HasFieldPerm(mcpS1Ctx, PermPurPrice, S1) {
		t.Fatalf("MCP S1 should allow S1 field with user perm")
	}

	mcpS2Ctx := WithMCP(webCtx, S3) // 自动封顶 S2
	if !HasFieldPerm(mcpS2Ctx, PermPurPrice, S2) {
		t.Fatalf("MCP S2 with perm should allow S2 field")
	}
	if HasFieldPerm(mcpS2Ctx, PermInvCost, S2) {
		t.Fatalf("MCP S2 without perm should deny S2 field")
	}
	if HasFieldPerm(mcpS2Ctx, PermPartnerContact, S3) {
		t.Fatalf("MCP must NEVER allow S3 field even when WithMCP passes S3")
	}
}
