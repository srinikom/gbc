package gosrc

import (
	"strings"
	"testing"

	"gbc/internal/translate"
)

// TestTranslateWarnings (maintenance, 2026-12-03): the translator's
// warnings reach Go-input compilations at their Go positions (they were
// dropped before, so -clone and -rc copies and sharing were silent in
// gbc check/build/run), also from a warm lowering cache.
func TestTranslateWarnings(t *testing.T) {
	const dir = "../../testdata/gosrc/warnings"
	cache := t.TempDir()
	for _, round := range []string{"miss", "hit"} {
		var tr strings.Builder
		res := Compile([]string{dir}, Options{Cache: cache, Trace: &tr, Translate: translate.Options{Clone: true}})
		if !res.OK() {
			t.Fatalf("%s: %s", round, res.Diags.String())
		}
		if !strings.HasPrefix(tr.String(), "lowering cache "+round) {
			t.Fatalf("trace %q, want a %s", tr.String(), round)
		}
		if len(res.Warnings) != 1 {
			t.Fatalf("%s: warnings %v, want one", round, res.Warnings)
		}
		got := FormatWarning(res.Warnings[0])
		if !strings.HasSuffix(got, "testdata/gosrc/warnings/main.go:10:7: warning[translate]: -clone: a is copied here (Go shares it; the copies differ if either is modified afterwards)") {
			t.Errorf("%s: %s", round, got)
		}
	}
	if res := Compile([]string{dir}, Options{Cache: t.TempDir()}); res.OK() || len(res.Warnings) != 0 {
		t.Errorf("without -clone: ok %v, warnings %v", res.OK(), res.Warnings)
	}
}
