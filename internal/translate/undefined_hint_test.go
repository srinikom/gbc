package translate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTranslateUndefinedNoHint: an undefined method of a borrowed
// library value is reported as undefined alone, without the lifetime
// hint "Go pointers into a value's storage ..." (M99 T7).
func TestTranslateUndefinedNoHint(t *testing.T) {
	file := filepath.Join(repoRoot(t), "testdata", "translate", "fail", "undefined_lib_method.go")
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Translate([]string{file}, fixtureOptions(src))
	if err != nil {
		t.Fatal(err)
	}
	if res.OK() || len(res.Errors) != 1 {
		t.Fatalf("want one error, got %v", res.Errors)
	}
	m := res.Errors[0].Msg
	if !strings.HasSuffix(m, "has no field or method MatchReader)") {
		t.Errorf("message %q: want it to end with the undefined method", m)
	}
}
