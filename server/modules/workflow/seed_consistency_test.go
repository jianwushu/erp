package workflow

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestSeedPermConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read sql/seed.sql: %v", err)
	}
	re := regexp.MustCompile(`'workflow:[a-z0-9_:]+'`)
	seedPerms := make(map[string]bool)
	for _, m := range re.FindAllString(string(raw), -1) {
		seedPerms[strings.Trim(m, "'")] = true
	}

	declared := make(map[string]bool)
	for _, p := range modulePerms() {
		declared[p.Code] = true
		if !seedPerms[p.Code] {
			t.Errorf("perm %q declared in perms.go but missing in sql/seed.sql", p.Code)
		}
	}
	for code := range seedPerms {
		if !declared[code] {
			t.Errorf("perm %q in sql/seed.sql but not declared in perms.go", code)
		}
	}
}
