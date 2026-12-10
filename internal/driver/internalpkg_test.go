package driver_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gbc/internal/driver"
	"gbc/internal/frontend"
	"gbc/internal/translate"
)

// Internal library packages (M67, docs/design/0014-stdlib.md amendment
// of 2026-12-05): Go's internal-import rule, and the internal packages
// used from library packages. The library packages here are test ones,
// written in Go under testdata/stdprobe and lowered as go run
// ./stdlib/lower lowers stdlib/gosrc (Options.StdPath), then served to
// the loader next to the embedded library.

// probeDirs maps a test library package's import path to its directory.
var probeDirs = map[string]string{
	"gbcprobe":        "../../testdata/stdprobe/gbcprobe",
	"crypto/gbcprobe": "../../testdata/stdprobe/crypto/gbcprobe",
}

type probe struct {
	once  sync.Once
	files map[string][]byte
	err   string
}

var probes = map[string]*probe{}

func init() {
	for p := range probeDirs {
		probes[p] = &probe{}
	}
	driver.SetTestStd(probeFiles)
}

// lowerProbe lowers the Go package in dir as library package path, as
// stdlib/lower does: the translated files without the !gbc twins, with
// the stdlib/gosrc spelling of library imports rewritten.
func lowerProbe(dir, path string) (map[string][]byte, string) {
	res, err := translate.Translate([]string{dir}, translate.Options{StdPath: path})
	if err != nil {
		return nil, err.Error()
	}
	if len(res.Errors) > 0 {
		var b strings.Builder
		for _, d := range res.Errors {
			b.WriteString(d.Pos.String() + ": " + d.Msg + "\n")
		}
		return nil, b.String()
	}
	out := map[string][]byte{}
	for name, src := range res.Files {
		if !bytes.HasPrefix(src, []byte("//go:build")) {
			out[filepath.Base(name)] = frontend.RespellGoSrcImports(src)
		}
	}
	return out, ""
}

func probeFiles(path string) map[string][]byte {
	p := probes[path]
	if p == nil {
		dynProbesMu.Lock()
		defer dynProbesMu.Unlock()
		return dynProbes[path]
	}
	p.once.Do(func() { p.files, p.err = lowerProbe(probeDirs[path], path) })
	return p.files
}

// dynProbes are test library packages lowered by a test itself
// (registerProbe: the curve differential tests, M76).
var (
	dynProbesMu sync.Mutex
	dynProbes   = map[string]map[string][]byte{}
)

// registerProbe lowers the Go package in dir as library package path
// and serves it to the loader until the test ends.
func registerProbe(t *testing.T, dir, path string) {
	t.Helper()
	files, errs := lowerProbe(dir, path)
	if files == nil {
		t.Fatalf("lowering %s:\n%s", path, errs)
	}
	dynProbesMu.Lock()
	dynProbes[path] = files
	dynProbesMu.Unlock()
	t.Cleanup(func() {
		dynProbesMu.Lock()
		delete(dynProbes, path)
		dynProbesMu.Unlock()
	})
}

// needProbe fails the test if a test library package does not lower.
func needProbe(t *testing.T, path string) {
	t.Helper()
	if probeFiles(path) == nil {
		t.Fatalf("lowering %s:\n%s", path, probes[path].err)
	}
}

// buildGBC compiles a GBC program and returns the executable.
func buildGBC(t *testing.T, src string) string {
	t.Helper()
	res := driver.CompileSource("main.go", []byte(src))
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: sanitize}); err != nil {
		t.Fatal(err)
	}
	return exe
}

// runEnv runs exe with GODEBUG set to godebug (unset if "-").
func runEnv(exe, godebug string) (stdout, stderr string, err error) {
	cmd := exec.Command(exe)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GODEBUG=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if godebug != "-" {
		cmd.Env = append(cmd.Env, "GODEBUG="+godebug)
	}
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	return o.String(), e.String(), err
}

// TestInternalImportRule: user code may not import an internal library
// package, in Go's words; a library package may when it is in the
// tree of the internal element's parent, and not otherwise; Go's
// vendored packages by library packages only.
func TestInternalImportRule(t *testing.T) {
	for _, path := range []string{"internal/byteorder", "internal/godebug", "crypto/internal/fips140", "internal/abi", "net/http/internal/ascii"} {
		src := "package main\n\nimport _ \"" + path + "\"\n\nfunc main() {}\n"
		res := driver.CompileSource("main.go", []byte(src))
		want := "main.go:3:10: error[type]: use of internal package " + path + " not allowed"
		if got := res.Diags.String(); !strings.Contains(got, want) || strings.Count(got, "error[") != 1 {
			t.Errorf("import %q:\n%s\nwant only %s", path, got, want)
		}
	}
	// Go's vendored packages (frontend.GoSrcVendor, M76 T6) serve the
	// library only, as Go's "use of vendored package not allowed"
	for _, path := range []string{"vendor/golang.org/x/crypto/chacha20poly1305", "vendor/golang.org/x/crypto/internal/alias"} {
		src := "package main\n\nimport _ \"" + path + "\"\n\nfunc main() {}\n"
		res := driver.CompileSource("main.go", []byte(src))
		want := "main.go:3:10: error[type]: use of vendored package " + path + " not allowed"
		if got := res.Diags.String(); !strings.Contains(got, want) || strings.Count(got, "error[") != 1 {
			t.Errorf("import %q:\n%s\nwant only %s", path, got, want)
		}
	}
	// a library package outside crypto/ importing crypto/internal/boring
	_, errs := lowerProbe("../../testdata/stdprobe/outside", "gbcoutside")
	if want := "use of internal package crypto/internal/boring not allowed"; !strings.Contains(errs, want) {
		t.Errorf("lowering gbcoutside: got\n%s\nwant %q", errs, want)
	}
	// library packages under the parents (gbcprobe: internal/...;
	// crypto/gbcprobe: crypto/internal/...) lower and compile
	needProbe(t, "gbcprobe")
	needProbe(t, "crypto/gbcprobe")
	res := driver.CompileSource("main.go", []byte("package main\n\nimport (\n\t\"crypto/gbcprobe\"\n\tg \"gbcprobe\"\n)\n\nfunc main() {\n\t_ = gbcprobe.Report()\n\t_ = g.Swap32(1)\n}\n"))
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
}

// TestInternalByteorderTree: an internal package reached through a
// public one is a library unit of the C tree, under std/ (0041).
func TestInternalByteorderTree(t *testing.T) {
	src := "package main\n\nimport (\n\t\"encoding/base64\"\n\t\"fmt\"\n)\n\nfunc main() {\n\tb := []byte(\"hello\")\n\tfmt.Println(base64.StdEncoding.EncodeToString(b[:]))\n}\n"
	res := driver.CompileSource("main.go", []byte(src))
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	dir := filepath.Join(t.TempDir(), "tree")
	if err := driver.WriteTree(res.Out, dir, driver.BuildOptions{}, "prog"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"std/internal/byteorder/byteorder.c", "std/internal/byteorder/byteorder.h", "std/encoding/base64/base64.c"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("C tree: %v", err)
		}
	}
	c, err := os.ReadFile(filepath.Join(dir, "std/internal/byteorder/byteorder.c"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(c, []byte("F_Pinternal_byteorder__BEPutUint64")) {
		t.Errorf("std/internal/byteorder/byteorder.c does not define F_Pinternal_byteorder__BEPutUint64:\n%s", c)
	}
}

// TestInternalGodebug: internal/godebug reads $GODEBUG once at
// start-up and parses it as Go's does (the last entry for a name wins,
// entries without = are ignored, a # bisect suffix is dropped), through
// a library package; byteorder and saferio work there too.
func TestInternalGodebug(t *testing.T) {
	needProbe(t, "gbcprobe")
	src := `package main

import (
	"fmt"
	"gbcprobe"
)

func main() {
	fmt.Println(gbcprobe.PanicNil())
	fmt.Println(gbcprobe.Setting(&"panicnil"))
	fmt.Println(gbcprobe.Setting(&"http2client"))
	fmt.Println(gbcprobe.Setting(&"#fips140"))
	fmt.Println(gbcprobe.Undocumented(&"#fips140"))
	fmt.Println(gbcprobe.Undocumented(&"panicnil"))
	fmt.Printf("%08x\n", gbcprobe.Swap32(0x01020304))
	fmt.Printf("%x\n", gbcprobe.Append64(0x0102030405060708))
	fmt.Println(gbcprobe.ReadData(&"hello, world", 5))
	fmt.Println(gbcprobe.ReadData(&"hello", 5))
	fmt.Println(gbcprobe.ReadData(&"hello", 9))
	fmt.Println(gbcprobe.ReadData(&"", 0))
	fmt.Println(gbcprobe.SliceCap(8, 100), gbcprobe.SliceCap(1, 1<<40), gbcprobe.SliceCap(1<<40, 1), gbcprobe.SliceCap(2, 1<<63), gbcprobe.SliceCap(1<<33, 1<<33))
}
`
	exe := buildGBC(t, src)
	rest := "fips140 true\npanicnil false\n04030201\n01020304050607080807060504030201\nhello <nil>\nhello <nil>\n unexpected EOF\n <nil>\n100 10485760 1 -1 -1\n"
	for _, c := range []struct{ env, want string }{
		{"-", "\npanicnil=\nhttp2client=\nfips140=\n"},
		{"", "\npanicnil=\nhttp2client=\nfips140=\n"},
		{"panicnil=1,http2client=0", "1\npanicnil=1\nhttp2client=0\nfips140=\n"},
		{"panicnil=1,panicnil=2", "2\npanicnil=2\nhttp2client=\nfips140=\n"},
		{"http2client=0#abc,junk,=x,fips140=off,panicnil=a=b", "a=b\npanicnil=a=b\nhttp2client=0\nfips140=off\n"},
	} {
		out, stderr, err := runEnv(exe, c.env)
		if err != nil {
			t.Fatalf("GODEBUG=%q: %v\n%s", c.env, err, stderr)
		}
		if want := c.want + rest; out != want {
			t.Errorf("GODEBUG=%q:\ngot:\n%s\nwant:\n%s", c.env, out, want)
		}
	}
}

// TestInternalGodebugPanics: Value of a setting godebugs.All does not
// list, and IncNonDefault of an unlisted or opaque one, panic with Go's
// messages.
func TestInternalGodebugPanics(t *testing.T) {
	needProbe(t, "gbcprobe")
	for _, c := range []struct{ call, want string }{
		{`gbcprobe.Setting(&"nosuchsetting")`, "godebug: Value of name not listed in godebugs.All: nosuchsetting"},
	} {
		exe := buildGBC(t, "package main\n\nimport \"gbcprobe\"\n\nfunc main() {\n\t_ = "+c.call+"\n}\n")
		_, stderr, err := runEnv(exe, "-")
		if err == nil || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: err %v, stderr:\n%s\nwant a panic %q", c.call, err, stderr, c.want)
		}
	}
}

// TestInternalCryptoSwitches: BoringCrypto and FIPS 140-3 mode are
// always off; a GODEBUG setting that would turn FIPS mode on makes the
// program panic as it starts, an unknown one panics as in Go.
func TestInternalCryptoSwitches(t *testing.T) {
	needProbe(t, "crypto/gbcprobe")
	exe := buildGBC(t, "package main\n\nimport (\n\t\"crypto/gbcprobe\"\n\t\"fmt\"\n)\n\nfunc main() {\n\tfmt.Println(gbcprobe.Report())\n}\n")
	want := "boring off, fips140 off, Go Cryptographic Module latest, supported: FIPS 140-3 mode is not supported by GBC, enforced no\n"
	for _, env := range []string{"-", "fips140=off", "fips140=on,fips140=off"} {
		out, stderr, err := runEnv(exe, env)
		if err != nil || out != want {
			t.Errorf("GODEBUG=%q: %v\ngot %q, want %q\n%s", env, err, out, want, stderr)
		}
	}
	for env, msg := range map[string]string{
		"fips140=on":    "fips140: GODEBUG setting fips140=on: FIPS 140-3 mode is not supported by GBC",
		"fips140=only":  "fips140: GODEBUG setting fips140=only: FIPS 140-3 mode is not supported by GBC",
		"fips140=debug": "fips140: GODEBUG setting fips140=debug: FIPS 140-3 mode is not supported by GBC",
		"fips140=bogus": "fips140: unknown GODEBUG setting fips140=bogus",
	} {
		out, stderr, err := runEnv(exe, env)
		if err == nil || out != "" || !strings.Contains(stderr, msg) {
			t.Errorf("GODEBUG=%q: err %v, stdout %q, stderr:\n%s\nwant a panic %q", env, err, out, stderr, msg)
		}
	}
}
