package plan

import (
	"os"
	"strings"
	"testing"
)

func TestSeedContainsAllDeclaredPerms(t *testing.T) {
	b, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read sql/seed.sql: %v", err)
	}
	seed := string(b)
	for _, p := range AllPerms() {
		if !strings.Contains(seed, "'"+p.Code+"'") {
			t.Errorf("sql/seed.sql 缺少权限码 %q", p.Code)
		}
	}
}
