package driver

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestLineDirectives (M51 T9, docs/design/0041-c-package-tree.md
// decision 8): each C file of GBC input carries #line directives to its
// own GBC file, the standard library's none; a panic in pick.go, built
// with -g and -panic=abort, is named by addr2line (on the panicking
// call's address, from gdb at exit) at pick.go line 9.
func TestLineDirectives(t *testing.T) {
	dir, _ := filepath.Abs(filepath.Join(repoRoot(t), "testdata", "lines", "panic"))
	r := CompilePaths([]string{dir})
	if !r.OK() {
		t.Fatal(r.Diags.String())
	}
	lineRe := regexp.MustCompile(`(?m)^#line \d+ "([^"]*)"$`)
	for _, u := range r.Out.Units {
		files := map[string]bool{}
		for _, m := range lineRe.FindAllStringSubmatch(u.Src, -1) {
			files[m[1]] = true
		}
		switch {
		case u.Runtime || u.Std || strings.HasPrefix(u.Name, "gbc/"):
			for f := range files {
				if strings.HasSuffix(f, ".go") {
					t.Errorf("%s has a #line to %s", u.Name, f)
				}
			}
		default: // example.com/lines/main.c names main.go, pick.c pick.go
			want := filepath.Join(dir, strings.TrimSuffix(filepath.Base(u.Name), ".c")+".go")
			if !files[want] {
				t.Errorf("%s has no #line to %s (has %v)", u.Name, want, files)
			}
		}
	}

	for _, tool := range []string{"gdb", "addr2line"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(r.Out, exe, BuildOptions{Debug: true, PanicAbort: true}); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command("gdb", "-batch", "-nx", "-ex", "set breakpoint pending on", "-ex", "break _exit",
		"-ex", "run", "-ex", "bt", "-ex", "info proc mappings", exe).CombinedOutput()
	pc := regexp.MustCompile(`(?m)^#\d+\s+0x([0-9a-f]+) in F_pick `).FindSubmatch(out)
	base := regexp.MustCompile(`(?m)^\s+0x([0-9a-f]+)\s+0x[0-9a-f]+\s+0x[0-9a-f]+\s+0x0\s+.*/prog$`).FindSubmatch(out)
	if pc == nil || base == nil {
		t.Skipf("gdb could not trace the program (ptrace restricted?):\n%s", out)
	}
	p, _ := strconv.ParseUint(string(pc[1]), 16, 64)
	b, _ := strconv.ParseUint(string(base[1]), 16, 64)
	// the return address minus one: the call instruction itself
	addr := strconv.FormatUint(p-b-1, 16)
	line, err := exec.Command("addr2line", "-e", exe, "0x"+addr).Output()
	if err != nil {
		t.Fatalf("addr2line: %v", err)
	}
	want := filepath.Join(dir, "pick.go") + ":9"
	if got := strings.TrimSpace(string(line)); !strings.HasPrefix(got, want) {
		t.Errorf("addr2line 0x%s: %q, want %s", addr, got, want)
	}
	if !strings.Contains(string(out), "pick.go:9") {
		t.Errorf("gdb backtrace does not name pick.go:9:\n%s", out)
	}
}
