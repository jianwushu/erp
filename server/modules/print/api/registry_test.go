package api_test

import (
	"context"
	"testing"

	printapi "base-admin/modules/print/api"
	"base-admin/pkg/appkit/ext"
)

type stubProvider struct {
	bizType string
	name    string
	module  string
}

func (s *stubProvider) BizType() string { return s.bizType }
func (s *stubProvider) Meta() printapi.BizMeta {
	return printapi.BizMeta{
		BizType:        s.bizType,
		Name:           s.name,
		Module:         s.module,
		SupportedTypes: []string{printapi.TemplateTypeDoc},
	}
}
func (s *stubProvider) LoadData(context.Context, printapi.DataReq) ([]printapi.DataItem, error) {
	return nil, nil
}

func TestRegisterProviderViaPrintGateway(t *testing.T) {
	// 1. 默认未装配 print 模块（NoopPrintGateway）时应安全返回 false，不 panic
	noopGW := ext.NoopPrintGateway{}
	if noopGW.Enabled() {
		t.Fatalf("expected NoopPrintGateway.Enabled() to be false")
	}
	if ok := printapi.RegisterProvider(noopGW, &stubProvider{bizType: "pur.order", name: "采购订单", module: "pur"}); ok {
		t.Fatalf("expected RegisterProvider to return false on NoopPrintGateway")
	}

	// 2. 装配 print 模块并替换 PrintGateway 后，业务模块可零耦合注册
	reg := printapi.NewRegistry()
	if !reg.Enabled() {
		t.Fatalf("expected memRegistry.Enabled() to be true")
	}
	slot := ext.NewSingleSlot[ext.PrintGateway]("PrintGateway", ext.NoopPrintGateway{})
	if err := slot.Replace("print", reg); err != nil {
		t.Fatalf("Replace PrintGateway failed: %v", err)
	}

	if ok := printapi.RegisterProvider(slot.Get(), &stubProvider{bizType: "pur.order", name: "采购订单", module: "pur"}); !ok {
		t.Fatalf("expected RegisterProvider to succeed on active PrintGateway")
	}
	if ok := printapi.RegisterProvider(slot.Get(), &stubProvider{bizType: "", name: "无效"}); ok {
		t.Fatalf("expected empty bizType to be rejected")
	}

	p, found := reg.Get("pur.order")
	if !found || p.Meta().Name != "采购订单" {
		t.Fatalf("expected pur.order to be registered, got found=%v", found)
	}
	if got := len(reg.List()); got != 1 {
		t.Fatalf("expected 1 registered bizType, got %d", got)
	}
}
