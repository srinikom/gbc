package translate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRuntimeCallerSites: runtime.Caller(0) becomes runtime.CallerSite
// with Go's function name, the absolute file and the line; any other
// skip stays runtime.Caller and is listed for -explain (0072 decision
// 11, M94 T17).
func TestRuntimeCallerSites(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	src := `package main

import "runtime"

type T struct{}

func (*T) M() uintptr {
	pc, _, _, _ := runtime.Caller(0)
	return pc
}

func main() {
	f := func() bool {
		_, _, _, ok := runtime.Caller(2)
		return ok
	}
	println(f(), (&T{}).M())
}
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Translate([]string{file}, Options{})
	if err != nil || !res.OK() {
		t.Fatalf("translate: %v %v", err, res.Errors)
	}
	out := string(res.Lowered[0].Src)
	want := `runtime.CallerSite("main.(*T).M", "` + file + `", 8)`
	if !strings.Contains(out, want) {
		t.Errorf("want %s in:\n%s", want, out)
	}
	if !strings.Contains(out, "runtime.Caller(2)") {
		t.Errorf("Caller(2) rewritten:\n%s", out)
	}
	if len(res.Divergences) != 1 || res.Divergences[0].Pos.Line != 14 || !strings.Contains(res.Divergences[0].Msg, "runtime.Caller(2) reports no caller") {
		t.Errorf("divergences: %v", res.Divergences)
	}
}
