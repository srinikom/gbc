package driver_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// goDiffProgram builds the Go program src with gbc and with go build,
// as dir/gbc/prog and dir/go/prog (the same os.Args[0] when run from
// their directories), and returns a function that runs both with args
// and reports differences in standard output, standard error (each
// passed through norm first, when not nil) and exit status
// (TestStdDifferentialFlag, TestStdDifferentialLog).
func goDiffProgram(t *testing.T, src string, norm func(string) string) func(args ...string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := compileFixture([]string{file}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors (%s input):\n%s", res.Lang, res.Diags.String())
	}
	for _, d := range []string{"gbc", "go"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(dir, "gbc", "prog")
	// GBC_SANITIZE=1: ASan+UBSan; GBC_SANITIZE=thread: ThreadSanitizer
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	tsan := os.Getenv("GBC_SANITIZE") == "thread"
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: sanitize, TSan: tsan}); err != nil {
		t.Fatal(err)
	}
	goExe := filepath.Join(dir, "go", "prog")
	build := exec.Command("go", "build", "-o", goExe, file)
	build.Dir = dir
	build.Env = append(os.Environ(), "GO111MODULE=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	run := func(exe string, args []string) (string, string, int) {
		cmd := exec.Command("./prog", args...)
		cmd.Dir = filepath.Dir(exe)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var ee *exec.ExitError
			if !errors.As(err, &ee) {
				t.Fatal(err)
			}
			code = ee.ExitCode()
		}
		if norm != nil {
			return norm(stdout.String()), norm(stderr.String()), code
		}
		return stdout.String(), stderr.String(), code
	}
	return func(args ...string) {
		t.Helper()
		gs, ge, gc := run(exe, args)
		ws, we, wc := run(goExe, args)
		if gc != wc {
			t.Errorf("args %q: exit status %d, go: %d", args, gc, wc)
		}
		for _, o := range [][3]string{{"stdout", gs, ws}, {"stderr", ge, we}} {
			g, w := strings.Split(o[1], "\n"), strings.Split(o[2], "\n")
			for i := 0; i < len(g) || i < len(w); i++ {
				var a, b string
				if i < len(g) {
					a = g[i]
				}
				if i < len(w) {
					b = w[i]
				}
				if a != b {
					t.Errorf("args %q, %s line %d:\n  gbc: %q\n  go:  %q", args, o[0], i+1, a, b)
					break
				}
			}
		}
	}
}
