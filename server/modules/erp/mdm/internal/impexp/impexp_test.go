package impexp

import (
	"testing"

	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/modules/erp/mdm/internal/service"
)

type fakeImpexpRegistry struct {
	keys []string
}

func (f *fakeImpexpRegistry) RegisterProvider(p erpimpexp.Provider) {
	f.keys = append(f.keys, p.Key())
}

func TestRegisterProviders(t *testing.T) {
	reg := &fakeImpexpRegistry{}
	svc := service.New()
	Register(reg, svc, Perms{})

	want := []string{"mdm.item", "mdm.category", "mdm.unit", "mdm.supplier", "mdm.customer", "mdm.warehouse", "mdm.bom"}
	if len(reg.keys) != len(want) {
		t.Fatalf("expected %d providers, got %d (%v)", len(want), len(reg.keys), reg.keys)
	}
	for i, k := range want {
		if reg.keys[i] != k {
			t.Errorf("provider[%d] = %s, want %s", i, reg.keys[i], k)
		}
	}
}
