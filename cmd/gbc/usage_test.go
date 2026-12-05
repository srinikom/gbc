package main

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// TestMain prints gbc's usage (which exits) when re-executed by
// TestUsageListsFlags.
func TestMain(m *testing.M) {
	if os.Getenv("GBC_TEST_USAGE") == "1" {
		usage()
	}
	os.Exit(m.Run())
}

// TestUsageListsFlags (maintenance, 2026-12-04): every flag a gbc command
// defines is described in gbc -h (-gbc-syntax was missing).
func TestUsageListsFlags(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "GBC_TEST_USAGE=1")
	text, _ := cmd.CombinedOutput()
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`fs\.(?:Bool|String|Int|Int64|Duration|Var)\("([^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		if !regexp.MustCompile(`(^|[\s,(/])-` + regexp.QuoteMeta(name) + `\b`).Match(text) {
			t.Errorf("flag -%s is not described in gbc -h", name)
		}
	}
	if len(seen) < 20 || !strings.Contains(string(text), "-gbc-syntax") {
		t.Fatalf("found %d flags; usage:\n%s", len(seen), text)
	}
}
