package gotest

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"gbc/internal/driver"
)

func names(fs []Func) []string {
	var out []string
	for _, f := range fs {
		n := f.Name
		if f.External {
			n += " (external)"
		}
		out = append(out, n)
	}
	return out
}

// TestGbcTestDiscovery (M52 T4): the tests, benchmarks, fuzz targets,
// examples and TestMain go test finds in testdata/gotest/discover, in its
// order (internal files first); a test with the wrong signature is
// rejected with go test's message.
func TestGbcTestDiscovery(t *testing.T) {
	p, err := Discover("../../testdata/gotest/discover")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what      string
		got, want []string
	}{
		{"tests", names(p.Tests), []string{"TestDouble", "Test", "Test_lower", "TestÜber", "TestExternal (external)"}},
		{"benchmarks", names(p.Benchmarks), []string{"BenchmarkDouble"}},
		{"fuzz targets", names(p.Fuzz), []string{"FuzzDouble"}},
		{"examples", names(p.Examples), []string{"ExampleDouble", "Example (external)"}},
		{"gbc build's tests", names(p.GBCTests), names(p.Tests)},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s: %q, want %q", c.what, c.got, c.want)
		}
	}
	if p.TestMain == nil || p.TestMain.External || filepath.Base(p.TestMain.Pos.Filename) != "main_test.go" {
		t.Errorf("TestMain: %+v", p.TestMain)
	}
	if p.Name != "lib" || len(p.Internal) != 2 || len(p.External) != 1 {
		t.Errorf("package %s, internal %q, external %q", p.Name, p.Internal, p.External)
	}
	if _, err := Discover("../../testdata/gotest/discover/badsig"); err == nil || !strings.Contains(err.Error(), "bad_test.go:3:6: wrong signature for TestBad, must be: func TestBad(t *testing.T)") {
		t.Errorf("badsig: %v", err)
	}
	// go test's naming rule (vet rejects Testx in a test file)
	for name, want := range map[string]bool{"Test": true, "TestX": true, "Test_x": true, "Test1": true, "TestÜber": true, "Testx": false, "Testüber": false, "Tes": false, "Example_suffix": true} {
		prefix := "Test"
		if strings.HasPrefix(name, "Example") {
			prefix = "Example"
		}
		if got := isTestName(name, prefix); got != want {
			t.Errorf("isTestName(%q) = %v", name, got)
		}
	}
}

var timesRe = regexp.MustCompile(`\(\d+\.\d+s\)|\t\d+\.\d+s\n`)

func normTimes(b []byte) string {
	return timesRe.ReplaceAllStringFunc(string(b), func(s string) string {
		if strings.HasPrefix(s, "(") {
			return "(T)"
		}
		return "\tT\n"
	})
}

// TestGbcTest (M52 T4): gbc test on testdata/gotest/module prints what
// go test prints (times aside) and fails as it does: a library package
// with internal and external tests, export_test.go, TestMain and a
// failing test; a package main with tests; a package without tests.
// With -v, -short and -run too.
func TestGbcTest(t *testing.T) {
	dir, _ := filepath.Abs("../../testdata/gotest/module")
	for _, c := range []struct {
		args []string
		opts Options
	}{
		{nil, Options{}},
		{[]string{"-v", "-short"}, Options{Verbose: true, Short: true}},
		{[]string{"-run", "Area|Scale"}, Options{Run: regexp.MustCompile("Area|Scale")}},
	} {
		dirs, err := Packages([]string{filepath.Join(dir, "...")})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		opts := c.opts
		opts.Stdout, opts.Stderr, opts.Cache = &out, &out, "off"
		opts.Build = driver.BuildOptions{Opt: "-O1", LeakCheck: true}
		gotOK := Test(dirs, opts)
		cmd := exec.Command("go", append(append([]string{"test", "-count=1"}, c.args...), "./...")...)
		cmd.Dir = dir
		want, err := cmd.CombinedOutput()
		wantOK := err == nil
		if gotOK != wantOK || normTimes(out.Bytes()) != normTimes(want) {
			t.Errorf("%q: gbc test (ok %v) printed\n%s\ngo test (ok %v) printed\n%s", c.args, gotOK, out.Bytes(), wantOK, want)
		}
	}
}
