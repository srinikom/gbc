package gosrc

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var updateDivergences = flag.Bool("update-divergences", false, "rewrite testdata/gosrc/divergences.golden")

// TestExplainDivergences (M48 T25): gbc build -explain lists every
// directive that makes GBC behave differently from Go (class 2 of
// docs/design/0040-go-source-mode.md): the clone (statements, and fields
// and types: clone_fields.go, M97), take, shared, shared
// sync, weak, shared variable, shared capture (M56) and drop fixtures,
// and the maps.Clone/Copy/Insert calls of maps_clone_sites.go (0071),
// give the lines of
// testdata/gosrc/divergences.golden, from a fresh lowering and from the
// lowering cache; programs without such directives (//gbc:move and
// split inference, which never change an accepted program; one with
// only //gbc:result; one with none) list nothing.
func TestExplainDivergences(t *testing.T) {
	const dir = "../../testdata/gosrc/"
	files := []string{"clone_sites.go", "clone_fields.go", "take_sites.go", "shared_config.go", "shared_sync.go", "weak_links.go", "shared_vars.go", "../run/shared_capture_locked.go", "drop_sites.go", "maps_clone_sites.go", "move_sites.go", "split_sites.go", "result_borrows.go", "../translate/basics.go"}
	cache := t.TempDir()
	for _, round := range []string{"fresh", "cached"} {
		var b strings.Builder
		for _, f := range files {
			r := Compile([]string{dir + f}, Options{Lang: "go", Check: true, Explain: true, Cache: cache})
			if !r.OK() {
				t.Fatalf("%s: %s", f, r.Diags.String())
			}
			b.WriteString("== " + filepath.Base(f) + "\n")
			for _, d := range r.Divergences {
				d.Pos.Filename = filepath.Base(d.Pos.Filename)
				b.WriteString(FormatDivergence(d) + "\n")
			}
		}
		golden := dir + "divergences.golden"
		if *updateDivergences && round == "fresh" {
			os.WriteFile(golden, []byte(b.String()), 0o644)
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if b.String() != string(want) {
			t.Errorf("%s: -explain divergences:\n%s\nwant (%s):\n%s", round, b.String(), golden, want)
		}
	}
}
