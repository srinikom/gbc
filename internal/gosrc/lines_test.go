package gosrc

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

const linesDir = "../../testdata/gosrc/lines/"

// buildGo compiles a Go program through the Go path and builds it with
// opts and debug information.
func buildGo(t *testing.T, in string, topts translate.Options, opts driver.BuildOptions) string {
	t.Helper()
	res := Compile([]string{in}, Options{Translate: topts})
	if !res.OK() || res.Lang != translate.LangGo {
		t.Fatalf("lang %v, errors:\n%s", res.Lang, res.Diags.String())
	}
	if !strings.Contains(res.C, "#line ") {
		t.Fatal("no #line directives in the C")
	}
	opts.Debug = true
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(res.Out, exe, opts); err != nil {
		t.Fatal(err)
	}
	return exe
}

var (
	frameRe = regexp.MustCompile(`(?m)^#\d+\s+0x([0-9a-f]+) in F_pick `)
	mapRe   = regexp.MustCompile(`(?m)^\s+0x([0-9a-f]+)\s+0x[0-9a-f]+\s+0x[0-9a-f]+\s+0x0\s+.*/prog$`)
)

// TestLinePanic (M47 T8): a panic in Go code, built with -panic=abort:
// the address of the panicking call (from gdb at exit) given to
// addr2line names the Go file and line of the index expression.
func TestLinePanic(t *testing.T) {
	for _, tool := range []string{"gdb", "addr2line"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	in := linesDir + "panic/main.go"
	exe := buildGo(t, in, translate.Options{}, driver.BuildOptions{PanicAbort: true})
	out, _ := exec.Command("gdb", "-batch", "-nx", "-ex", "set breakpoint pending on", "-ex", "break _exit",
		"-ex", "run", "-ex", "bt", "-ex", "info proc mappings", exe).CombinedOutput()
	pc, base := frameRe.FindSubmatch(out), mapRe.FindSubmatch(out)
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
	abs, _ := filepath.Abs(in)
	if got := strings.TrimSpace(string(line)); !strings.HasPrefix(got, abs+":9") {
		t.Errorf("addr2line 0x%s: %q, want %s:9", addr, got, abs)
	}
}

// TestLineASan (M47 T8): AddressSanitizer reports a leak (an rc cycle,
// which Go's collector would free) with the allocations' Go lines.
func TestLineASan(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "probe.c")
	os.WriteFile(probe, []byte("int main(void) { return 0; }\n"), 0o644)
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	if out, err := exec.Command(cc, "-fsanitize=address", "-o", probe+".exe", probe).CombinedOutput(); err != nil {
		t.Skipf("the C compiler cannot link AddressSanitizer programs: %v\n%s", err, out)
	}
	in := linesDir + "cycle/main.go"
	exe := buildGo(t, in, translate.Options{RC: true}, driver.BuildOptions{Sanitize: true, Opt: "-O1"})
	out, err := exec.Command(exe).CombinedOutput()
	if err == nil {
		t.Fatalf("no leak reported:\n%s", out)
	}
	abs, _ := filepath.Abs(in)
	for _, line := range []string{"15", "16"} {
		if !strings.Contains(string(out), " in F_main "+abs+":"+line) {
			t.Errorf("no allocation at %s:%s in the report:\n%s", abs, line, out)
		}
	}
}
