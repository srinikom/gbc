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

// TestSharedSync (M48 T9): testdata/gosrc/shared_sync.go shares a
// //gbc:shared sync *Config (arc[mutex[Config]]) with goroutines. It
// prints what go run prints on both goroutine runtimes, with the leak
// check, and under ThreadSanitizer (no report).
func TestSharedSync(t *testing.T) {
	runConcurrentGo(t, "../../testdata/gosrc/shared_sync.go", "gbc_mutex_lock_checked")
}

// runConcurrentGo compiles a Go fixture whose C contains want and checks
// that it prints go run's output on both goroutine runtimes, with the
// leak check and under ThreadSanitizer.
func runConcurrentGo(t *testing.T, file, want string) {
	res := Compile([]string{file}, Options{})
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	if !strings.Contains(res.C, want) {
		t.Errorf("no %s in the C", want)
	}
	out := goRun(t, file)
	for _, sched := range []string{"user", "threads"} {
		for _, tsan := range []bool{false, true} {
			name := sched
			if tsan {
				name += "/tsan"
			}
			t.Run(name, func(t *testing.T) {
				exe := filepath.Join(t.TempDir(), "prog")
				opts := driver.BuildOptions{LeakCheck: !tsan, TSan: tsan, Sched: sched, Opt: "-O1"}
				if err := driver.BuildBinary(res.Out, exe, opts); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(exe)
				if tsan {
					sa, err := exec.LookPath("setarch")
					if err != nil {
						t.Skip("setarch not installed (ThreadSanitizer needs ASLR off)")
					}
					cmd = exec.Command(sa, "-R", exe)
				}
				got, err := cmd.CombinedOutput()
				if err != nil || !bytes.Equal(got, out) {
					t.Errorf("err %v, output\n%s\nwant\n%s", err, got, out)
				}
			})
		}
	}
}

// TestSharedSyncRelock (M48 T9, option B): a statement holding a
// //gbc:shared sync value's lock that reaches the value again on the
// same goroutine panics with "mutex already locked by this goroutine"
// (instead of deadlocking); gdb shows the Go line.
func TestSharedSyncRelock(t *testing.T) {
	in := linesDir + "sharedsync/main.go"
	exe := buildGo(t, in, translate.Options{}, driver.BuildOptions{})
	out, err := exec.Command(exe).CombinedOutput()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 || !strings.Contains(string(out), "panic: mutex already locked by this goroutine") {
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

// TestGuards (M48 T11): testdata/gosrc/guards.go, a struct with two
// //gbc:guards mutexes guarding different fields, prints go run's output
// on both runtimes and under ThreadSanitizer.
func TestGuards(t *testing.T) {
	runConcurrentGo(t, "../../testdata/gosrc/guards.go", "ServerLogMuGuarded")
}
