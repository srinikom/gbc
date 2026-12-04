package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHintsApplied (M50 T6): testdata/gosrc/hints/app's dependency
// example.com/counter needs //gbc:shared on Counter, given by the app's
// gbc.hints. It builds and prints what go run prints; without the hints
// file it is rejected; a hints section for another version is reported
// stale and not applied; a hint for a missing declaration, or a malformed
// one, is an error at its gbc.hints line.
func TestHintsApplied(t *testing.T) {
	const fixture = "../../testdata/gosrc/hints"
	app := fixture + "/app"
	res := Compile([]string{app}, Options{Cache: "off"})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, app); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}

	cases := []struct {
		name, hints string
		want        []string // in the diagnostics or warnings
	}{
		// M50 T4: at the module path, with the hint that fixes it
		{"none", "", []string{`example.com/counter@v0.1.0/counter.go:16:2: error[translate]: cannot translate: c is used after it was moved (at line 16); Go pointers alias, GBC boxes have one owner (add "type Counter //gbc:shared" to gbc.hints under example.com/counter@v0.1.0 (gbc translate -hints) to share them through rc[cell[Counter]])`}},
		{"stale", "example.com/counter@v0.0.9\n\ttype Counter //gbc:shared\n", []string{
			"gbc.hints:1:1: warning[translate]: stale hints for example.com/counter@v0.0.9: the build uses v0.1.0",
			"c is used after it was moved"}},
		{"missing", "example.com/counter@v0.1.0\n\ttype Counter //gbc:shared\n\ttype Nope //gbc:shared\n", []string{
			"gbc.hints:3:1: error[translate]: //gbc:shared: no type Nope in example.com/counter@v0.1.0"}},
		{"badargs", "example.com/counter@v0.1.0\n\ttype Counter //gbc:shared\n\tfunc (*Counter).Inc //gbc:param x=own\n", []string{
			"gbc.hints:3:1: error[translate]: //gbc:param: Inc has no parameter x"}},
		{"syntax", "example.com/counter@v0.1.0\n\ttype Counter //gbc:sharde\n", []string{
			"gbc.hints:2:1: error[translate]: unknown directive //gbc:sharde (did you mean //gbc:shared?)"}},
		{"unused", "example.com/counter@v0.1.0\n\ttype Counter //gbc:shared\nexample.com/other@v1.0.0\n\ttype T //gbc:shared\n", []string{
			"gbc.hints:3:1: warning[translate]: hints for example.com/other: the program does not use that package of another module"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copyTree(t, fixture)
			hp := filepath.Join(dir, "app", "gbc.hints")
			if c.hints == "" {
				os.Remove(hp)
			} else if err := os.WriteFile(hp, []byte(c.hints), 0o644); err != nil {
				t.Fatal(err)
			}
			r := Compile([]string{filepath.Join(dir, "app")}, Options{Cache: "off"})
			var out strings.Builder
			out.WriteString(r.Diags.String())
			for _, w := range r.Warnings {
				out.WriteString("\n" + FormatWarning(w))
			}
			for _, w := range c.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("want %q in\n%s", w, out.String())
				}
			}
			if c.name == "unused" && !r.OK() {
				t.Errorf("an unused section must not fail the build:\n%s", out.String())
			}
		})
	}
}
