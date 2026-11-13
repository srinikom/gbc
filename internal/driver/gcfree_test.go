package driver

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNoGCDependencies verifies that generated programs depend only on the
// C standard library: the C source includes only standard headers, and the
// linked binary has no garbage-collector or Go runtime symbols.
func TestNoGCDependencies(t *testing.T) {
	res := CompilePaths([]string{filepath.Join(repoRoot(t), "testdata", "run", "boxes.go")})
	if !res.OK() {
		t.Fatal(res.Diags)
	}
	allowed := map[string]bool{"stdint.h": true, "stdbool.h": true, "stdio.h": true, "stdlib.h": true, "string.h": true, "math.h": true, "stdarg.h": true}
	for _, m := range regexp.MustCompile(`#include <([^>]+)>`).FindAllStringSubmatch(res.C, -1) {
		if !allowed[m[1]] {
			t.Errorf("generated C includes non-standard header %s", m[1])
		}
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(res.C, exe, BuildOptions{}); err != nil {
		t.Fatal(err)
	}
	nm, err := exec.Command("nm", "-D", "--undefined-only", exe).Output()
	if err != nil {
		t.Skipf("nm unavailable: %v", err)
	}
	allowedSyms := regexp.MustCompile(`^(malloc|calloc|realloc|free|memcpy|memset|memcmp|strlen|strchr|strtod|atoi|snprintf|vsnprintf|fprintf|fwrite|fflush|exit|getenv|fmod|printf|puts|putchar|stdout|stderr|__.*|_.*)$`)
	for _, line := range strings.Split(string(nm), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		sym := strings.SplitN(f[len(f)-1], "@", 2)[0]
		if strings.Contains(strings.ToLower(sym), "gc") || strings.HasPrefix(sym, "runtime") || !allowedSyms.MatchString(sym) {
			t.Errorf("unexpected dynamic symbol dependency: %s", sym)
		}
	}
}
