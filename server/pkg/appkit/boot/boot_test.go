package boot

import (
	"testing"

	"base-admin/pkg/appkit/ext"
)

type stubMod struct {
	name string
	deps []string
}

func (s *stubMod) Name() string          { return s.name }
func (s *stubMod) Setup(*Kernel) error   { return nil }
func (s *stubMod) Routes(*Router)        {}
func (s *stubMod) DependsOn() []string   { return s.deps }

func TestResolveModules(t *testing.T) {
	// 1. 正常拓扑排序，core 始终排第一
	sorted, _, names, err := resolveModules([]Module{
		&stubMod{name: "b", deps: []string{"a"}},
		&stubMod{name: "a", deps: []string{"core"}},
		&stubMod{name: "core"},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(sorted) != 3 || names[0] != "core" || names[1] != "a" || names[2] != "b" {
		t.Fatalf("unexpected order: %v", names)
	}

	// 2. 缺 core 报错
	if _, _, _, err := resolveModules([]Module{&stubMod{name: "a"}}); err == nil {
		t.Fatal("expected error when core is missing")
	}

	// 3. 循环依赖报错
	if _, _, _, err := resolveModules([]Module{
		&stubMod{name: "core"},
		&stubMod{name: "a", deps: []string{"b"}},
		&stubMod{name: "b", deps: []string{"a"}},
	}); err == nil {
		t.Fatal("expected error on cycle dependency")
	}

	// 4. 缺失依赖报错
	if _, _, _, err := resolveModules([]Module{
		&stubMod{name: "core"},
		&stubMod{name: "a", deps: []string{"missing"}},
	}); err == nil {
		t.Fatal("expected error on missing dependency")
	}
}

func TestSingleSlotConflict(t *testing.T) {
	slot := ext.NewSingleSlot("DBScope", "default")
	if err := slot.Replace("tenant", "rls"); err != nil {
		t.Fatalf("first replace failed: %v", err)
	}
	if slot.Get() != "rls" {
		t.Fatalf("expected rls, got %s", slot.Get())
	}
	if err := slot.Replace("other", "custom"); err == nil {
		t.Fatal("expected conflict error on second replace")
	}
}
