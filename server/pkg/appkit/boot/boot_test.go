package boot

import (
	"testing"

	"base-admin/pkg/appkit/ext"
)

type stubMod struct {
	name string
	deps []string
}

func (s *stubMod) Name() string        { return s.name }
func (s *stubMod) Setup(*Kernel) error { return nil }
func (s *stubMod) Routes(*Router)      {}
func (s *stubMod) DependsOn() []string { return s.deps }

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

func TestSubModuleDependencyConsistency(t *testing.T) {
	parent := &stubParent{stubMod: stubMod{name: "agg", deps: []string{"core", "a"}}}
	sub1 := &stubMod{name: "s1", deps: []string{"core", "a"}}
	sub2 := &stubMod{name: "s2", deps: []string{"core", "s1"}} // s1 为内部依赖
	parent.subs = []Module{sub1, sub2}

	// 1. 父模块 DependsOn 等于子域外部依赖并集：通过
	if err := ValidateModules([]Module{&stubMod{name: "core"}, &stubMod{name: "a"}, parent}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	// 2. 父模块漏声明子域外部依赖：报错
	missing := &stubParent{stubMod: stubMod{name: "agg", deps: []string{"core"}}}
	missing.subs = []Module{&stubMod{name: "s1", deps: []string{"core", "a"}}}
	if err := ValidateModules([]Module{&stubMod{name: "core"}, &stubMod{name: "a"}, missing}); err == nil {
		t.Fatal("expected error when parent misses sub-module external dependency")
	}

	// 3. 父模块声明了子域未声明的多余依赖：报错
	extra := &stubParent{stubMod: stubMod{name: "agg", deps: []string{"core", "a", "b"}}}
	extra.subs = []Module{&stubMod{name: "s1", deps: []string{"core", "a"}}}
	if err := ValidateModules([]Module{
		&stubMod{name: "core"}, &stubMod{name: "a"}, &stubMod{name: "b"}, extra,
	}); err == nil {
		t.Fatal("expected error when parent declares extra dependency")
	}

	// 4. 子域内部依赖拼写错误（非已声明子域、非已注册模块）：报错
	typo := &stubParent{stubMod: stubMod{name: "agg", deps: []string{"core"}}}
	typo.subs = []Module{&stubMod{name: "s1", deps: []string{"core", "s2"}}}
	if err := ValidateModules([]Module{&stubMod{name: "core"}, typo}); err == nil {
		t.Fatal("expected error when sub-module depends on unknown internal module")
	}
}

type stubParent struct {
	stubMod
	subs []Module
}

func (s *stubParent) SubModules() []Module { return s.subs }

func TestMaskConfigMap(t *testing.T) {
	in := map[string]any{
		"driver":  "local",
		"secret":  "s3cr3t",
		"auth":    map[string]any{"apiKey": "k1", "issuer": "base-admin"},
		"dsn":     "postgres://user:pass@host/db",
		"targets": []any{map[string]any{"token": "t1", "name": "n1"}},
	}
	out := maskConfigMap(in)
	if out["secret"] != "***" || out["dsn"] != "***" {
		t.Fatalf("sensitive top-level keys not masked: %#v", out)
	}
	if out["driver"] != "local" {
		t.Fatalf("non-sensitive value changed: %#v", out["driver"])
	}
	auth := out["auth"].(map[string]any)
	if auth["apiKey"] != "***" || auth["issuer"] != "base-admin" {
		t.Fatalf("nested masking unexpected: %#v", auth)
	}
	targets := out["targets"].([]any)
	item := targets[0].(map[string]any)
	if item["token"] != "***" || item["name"] != "n1" {
		t.Fatalf("slice masking unexpected: %#v", item)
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
