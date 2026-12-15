package sal

import (
	"os"
	"strings"
	"testing"
)

func TestSeedPermsConsistency(t *testing.T) {
	b, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql: %v", err)
	}
	content := string(b)
	m := New(nil, nil, nil, nil)
	for _, p := range m.Perms() {
		if !strings.Contains(content, "'"+p.Code+"'") {
			t.Errorf("sql/seed.sql 缺少权限码 %s", p.Code)
		}
	}
}
