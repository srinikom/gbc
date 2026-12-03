package gosrc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

// TestSharedConfig (M48 T8): testdata/gosrc/shared_config.go shares a
// //gbc:shared *Config between two services, with mutating and reading
// methods; gbc prints what go run prints. Without the directive the
// program is rejected.
func TestSharedConfig(t *testing.T) {
	const file = "../../testdata/gosrc/shared_config.go"
	if got, want := buildRun(t, Compile([]string{file}, Options{})), goRun(t, file); !bytes.Equal(got, want) {
		t.Errorf("gbc printed\n%s\ngo run printed\n%s", got, want)
	}
	src, _ := os.ReadFile(file)
	plain := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(plain, bytes.Replace(src, []byte("//gbc:shared\n"), nil, 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := Compile([]string{plain}, Options{}); res.OK() {
		t.Error("compiled without the directive")
	}
}

var sharedFrameRe = regexp.MustCompile(`(?m)^#\d+\s+.* in F_\S+ \(.*\) at (\S+):(\d+)$`)

// TestSharedBorrowPanic (M48 T8): a conflicting run-time borrow of a
// //gbc:shared value panics with "cell already mutably borrowed"; the
// first program frame of the panic (gdb, -panic=abort, Go input's
// #line and -g) is the Go line of the conflicting read.
func TestSharedBorrowPanic(t *testing.T) {
	in := linesDir + "shared/main.go"
	exe := buildGo(t, in, translate.Options{}, driver.BuildOptions{})
	out, err := exec.Command(exe).CombinedOutput()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 || !strings.Contains(string(out), "panic: cell already mutably borrowed") {
		t.Fatalf("err %v, output %q", err, out)
	}
	if _, err := exec.LookPath("gdb"); err != nil {
		t.Skip("gdb not installed")
	}
	exe = buildGo(t, in, translate.Options{}, driver.BuildOptions{PanicAbort: true})
	bt, _ := exec.Command("gdb", "-batch", "-nx", "-ex", "set breakpoint pending on", "-ex", "break _exit", "-ex", "run", "-ex", "bt", exe).CombinedOutput()
	m := sharedFrameRe.FindSubmatch(bt)
	if m == nil {
		t.Skipf("gdb could not trace the program (ptrace restricted?):\n%s", bt)
	}
	abs, _ := filepath.Abs(in)
	if string(m[1]) != abs || string(m[2]) != "20" {
		t.Errorf("first program frame at %s:%s, want %s:20\n%s", m[1], m[2], abs, bt)
	}
}
