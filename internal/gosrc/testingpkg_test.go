package gosrc

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"gbc/internal/driver"
)

var durationRe = regexp.MustCompile(`\(\d+\.\d\ds\)`)

// TestTestingReports (M52 T3): the testing package's reports. The
// fixture's test functions (testdata/gotest/report) are run by GBC's
// testing.Main and by Go's, with and without -test.v; the outputs are
// identical, durations aside: "--- FAIL" lines, messages with the
// file:line of the call (of a helper's caller after t.Helper, also
// through testing.TB), subtests, cleanups, FailNow unwinding the test,
// skips, TempDir and Setenv. Both exit with status 1.
func TestTestingReports(t *testing.T) {
	dir, _ := filepath.Abs("../../testdata/gotest/report")
	res := Compile([]string{dir}, Options{Cache: "off"})
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "report")
	opts := driver.BuildOptions{LeakCheck: true, Opt: "-O1"}
	switch os.Getenv("GBC_SANITIZE") { // as the driver's fixtures (make sanitize, make tsan)
	case "1":
		opts.Sanitize = true
	case "thread":
		opts.TSan = true
	}
	if err := driver.BuildBinary(res.Out, exe, opts); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"-test.v"}} {
		got := runStatus1(t, exec.Command(exe, args...))
		want := runStatus1(t, exec.Command("go", append([]string{"run", "."}, args...)...), dir)
		got, want = durationRe.ReplaceAll(got, []byte("(0.00s)")), durationRe.ReplaceAll(want, []byte("(0.00s)"))
		if !bytes.Equal(got, want) {
			t.Errorf("args %q: gbc printed\n%s\ngo printed\n%s", args, got, want)
		}
	}
}

// runStatus1 runs cmd (in dir, if given) and returns its standard
// output; it must exit with status 1 (failing tests).
func runStatus1(t *testing.T, cmd *exec.Cmd, dir ...string) []byte {
	t.Helper()
	if len(dir) > 0 {
		cmd.Dir = dir[0]
	} else {
		cmd.Dir = t.TempDir()
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("%s: %v (want exit status 1)\n%s%s", cmd, err, out, stderr.Bytes())
	}
	return out
}
