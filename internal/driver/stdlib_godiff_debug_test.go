package driver_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// goDiffModule is goDiffRun for a module: files maps paths relative to
// a temporary module root (go.mod included) to their contents; the
// main package is the root's. Both programs run in the root with env
// added to the environment, as the arguments of the command wrap if it
// is not empty.
func goDiffModule(t *testing.T, files map[string]string, env, wrap []string, args ...string) {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res := compileFixture([]string{dir}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors (%s input):\n%s", res.Lang, res.Diags.String())
	}
	exe := filepath.Join(t.TempDir(), "prog")
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	tsan := os.Getenv("GBC_SANITIZE") == "thread"
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: sanitize, TSan: tsan}); err != nil {
		t.Fatal(err)
	}
	goExe := filepath.Join(t.TempDir(), "goprog")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", goExe, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	run := func(p string) string {
		argv := append(append(append([]string{}, wrap...), p), args...)
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v\nstderr:\n%s", filepath.Base(p), err, stderr.String())
		}
		return string(out)
	}
	compareLines(t, run(exe), run(goExe))
}

// compareLines reports the lines where got (gbc's output) and want
// (go's) differ.
func compareLines(t *testing.T, got, want string) {
	t.Helper()
	if want == "" {
		t.Fatal("the program printed nothing")
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	bad := 0
	for i := 0; i < len(g) || i < len(w); i++ {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			t.Errorf("line %d:\n  gbc: %s\n  go:  %s", i+1, a, b)
			if bad++; bad > 10 {
				t.Fatal("too many differences")
			}
		}
	}
}

// TestStdDifferentialDebug: runtime/debug (M84 T2,
// docs/design/0068-os-runtime-extras.md decision 5) in a module that
// requires a locally replaced module: ReadBuildInfo's path, main module,
// dependency and replacement, Go version and target settings;
// ParseBuildInfo of String and of malformed text; the recorded settings'
// return values; ReadGCStats before any collection; Stack's first line;
// SetGCPercent's -1 and FreeOSMemory are GBC's (not compared).
func TestStdDifferentialDebug(t *testing.T) {
	goDiffModule(t, map[string]string{
		"go.mod":     "module example.com/bi\n\ngo 1.26\n\nrequire example.com/dep v0.1.0\n\nreplace example.com/dep => ./dep\n",
		"dep/go.mod": "module example.com/dep\n\ngo 1.26\n",
		"dep/dep.go": "package dep\n\nfunc Name() string { return \"dep\" }\n",
		"main.go":    debugProg,
	}, nil, nil)
}

// TestStdDifferentialDebugDeps: ReadBuildInfo of a program using a
// module from the module cache (no replacement): the dep line has its
// version and go.sum hash, as Go's (M84 T2). Skipped when the module is
// not in the cache (GOPROXY=off).
func TestStdDifferentialDebugDeps(t *testing.T) {
	const mod = "github.com/kballard/go-shellquote@v0.0.0-20180428030007-95032a82bc51"
	cmd := exec.Command("go", "mod", "download", "-json", mod)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=-mod=mod")
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("%s is not in the module cache: %v", mod, err)
	}
	var info struct{ Sum, GoModSum string }
	if err := json.Unmarshal(out, &info); err != nil || info.Sum == "" {
		t.Skipf("go mod download -json %s: %v", mod, err)
	}
	t.Setenv("GOPROXY", "off")
	goDiffModule(t, map[string]string{
		"go.mod": "module example.com/bi\n\ngo 1.26\n\nrequire github.com/kballard/go-shellquote v0.0.0-20180428030007-95032a82bc51\n",
		"go.sum": "github.com/kballard/go-shellquote v0.0.0-20180428030007-95032a82bc51 " + info.Sum + "\ngithub.com/kballard/go-shellquote v0.0.0-20180428030007-95032a82bc51/go.mod " + info.GoModSum + "\n",
		"main.go": `package main

import (
	"fmt"
	"runtime/debug"

	"github.com/kballard/go-shellquote"
)



func main() {
	fmt.Println(shellquote.Join("a b", "c"))
	info, ok := debug.ReadBuildInfo()
	fmt.Println(ok, info.Path, info.Main.Path, info.Main.Version)
	for _, d := range info.Deps {
		fmt.Printf("dep %q %q %q %v\n", d.Path, d.Version, d.Sum, d.Replace == nil)
	}
}
`,
	}, nil, nil)
}

const debugProg = `package main

import (
	"fmt"
	"math"
	"runtime/debug"
	"strings"
	"time"

	"example.com/dep"
)

func main() {
	fmt.Println(dep.Name())
	info, ok := debug.ReadBuildInfo()
	fmt.Println("ok", ok)
	if !ok {
		return
	}
	fmt.Println("go", info.GoVersion)
	fmt.Println("path", info.Path)
	fmt.Printf("main %q %q %q %v\n", info.Main.Path, info.Main.Version, info.Main.Sum, info.Main.Replace == nil)
	for _, d := range info.Deps {
		fmt.Printf("dep %q %q %q\n", d.Path, d.Version, d.Sum)
		if d.Replace != nil {
			fmt.Printf("  => %q %q %q\n", d.Replace.Path, d.Replace.Version, d.Replace.Sum)
		}
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "-buildmode", "GOOS", "GOARCH":
			fmt.Printf("setting %s=%s\n", s.Key, s.Value)
		}
	}

	// String and ParseBuildInfo round trip
	bi := &debug.BuildInfo{
		GoVersion: "go1.99",
		Path:      "example.com/x/cmd",
		Main:      debug.Module{Path: "example.com/x", Version: "v1.2.3", Sum: "h1:abc="},
		Deps: []*debug.Module{
			{Path: "example.com/a", Version: "v0.0.1", Sum: "h1:a="},
			{Path: "example.com/b", Version: "v2.0.0", Replace: &debug.Module{Path: "../b", Version: "", Sum: ""}},
		},
		Settings: []debug.BuildSetting{{Key: "-compiler", Value: "gc"}, {Key: "with space", Value: "a b"}, {Key: "k", Value: "back` + "`" + `tick"}, {Key: "empty", Value: ""}},
	}
	s := bi.String()
	fmt.Print(s)
	p, err := debug.ParseBuildInfo(s)
	fmt.Println("parse", err)
	if err == nil {
		fmt.Println(p.GoVersion == "", p.Path, p.Main.Path, p.Main.Version, p.Main.Sum, len(p.Deps), len(p.Settings))
		fmt.Println(strings.TrimPrefix(s, "go\tgo1.99\n") == p.String())
	}
	for _, bad := range []string{
		"mod\tonly\n",
		"dep\ta\tb\tc\td\n",
		"=>\ta\tb\tc\n",
		"mod\ta\tv1\n=>\tx\ty\n",
		"build\t\n",
		"build\t=v\n",
		"build\tk v\n",
		"build\t\"k\"\n",
		"build\t\"k\"x\n",
		"build\t\"k\n",
		"build\tk=\"v\n",
		"build\tk=a b\n",
		"build\ta b=c\n",
		"path\tp\nmod\tm\tv\nbuild\tk=v\nunknown line\nbuild\tk2=v2",
	} {
		p, err := debug.ParseBuildInfo(bad)
		if err != nil {
			fmt.Println("error:", err)
		} else {
			fmt.Printf("ok %q %d\n", p.Path, len(p.Settings))
		}
	}

	// recorded settings: the previous value, Go's defaults first
	fmt.Println(debug.SetMaxStack(1<<20), debug.SetMaxStack(2<<20), debug.SetMaxStack(1000000000))
	fmt.Println(debug.SetMaxThreads(500), debug.SetMaxThreads(10000))
	fmt.Println(debug.SetMemoryLimit(-1) == math.MaxInt64, debug.SetMemoryLimit(1<<30) == math.MaxInt64, debug.SetMemoryLimit(-1), debug.SetMemoryLimit(math.MaxInt64))
	debug.SetTraceback("all")
	debug.FreeOSMemory()

	var st debug.GCStats
	st.PauseQuantiles = make([]time.Duration, 5)
	debug.ReadGCStats(&st)
	// the values differ: Go may have collected already
	fmt.Println(st.NumGC >= 0, len(st.Pause) == len(st.PauseEnd), len(st.PauseQuantiles))

	fmt.Println(strings.HasPrefix(string(debug.Stack()), "goroutine "), strings.Contains(strings.SplitN(string(debug.Stack()), "\n", 2)[0], "[running]:"))
}
`

// TestModinfoOnlyWithDebug: only programs that import runtime/debug get
// the build information, and only those importing time/tzdata the zone
// archive (M84 T2, T4): other programs' C is unchanged.
func TestModinfoOnlyWithDebug(t *testing.T) {
	res := compileFixture([]string{filepath.Join(repoRoot(t), "testdata", "run", "gc_stubs.go")}, "", false)
	if !res.OK() {
		t.Fatal(res.Diags)
	}
	if !strings.Contains(res.C, "gbc_modinfo = ") {
		t.Error("gc_stubs imports runtime/debug but records no build information")
	}
	res = compileFixture([]string{filepath.Join(repoRoot(t), "testdata", "run", "std_strings.go")}, "", false)
	if !res.OK() {
		t.Fatal(res.Diags)
	}
	if strings.Contains(res.C, "gbc_modinfo = ") || strings.Contains(res.C, "gbc_tzdata_zip") {
		t.Error("std_strings imports neither runtime/debug nor time/tzdata but records build information or zone data")
	}
}
