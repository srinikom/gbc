package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSummaryCache (M49 T6): a Go-source build with a cache directory
// lowers bottom-up and stores each package's analysis in summaries/.
// With the lowering cache removed, the warm build analyses nothing (-x
// prints only summary cache hits) and lowers the same bytes as the cold
// build and as the whole-program translation (no cache); the program
// prints what go run prints.
func TestSummaryCache(t *testing.T) {
	const fixture = "../../testdata/translate/mod/notes"
	cache := t.TempDir()
	build := func(step string) (*Result, string) {
		var x bytes.Buffer
		r := Compile([]string{fixture}, Options{Cache: cache, Trace: &x})
		if !r.OK() {
			t.Fatalf("%s:\n%s", step, r.Diags)
		}
		return r, x.String()
	}
	cold, xc := build("cold")
	if n := strings.Count(xc, "analysed "); n != 3 || strings.Contains(xc, "summary cache hit") {
		t.Errorf("cold -x:\n%s", xc)
	}
	if err := os.RemoveAll(filepath.Join(cache, "lowered")); err != nil {
		t.Fatal(err)
	}
	warm, xw := build("warm")
	if strings.Contains(xw, "analysed ") || strings.Count(xw, "summary cache hit") != 3 {
		t.Errorf("warm -x:\n%s", xw)
	}
	whole := Compile([]string{fixture}, Options{Cache: "off"})
	if !whole.OK() {
		t.Fatal(whole.Diags)
	}
	lowered := func(r *Result) string {
		var b strings.Builder
		for _, l := range r.Lowered {
			b.WriteString(l.GoFile + "\n" + string(l.Src))
		}
		return b.String()
	}
	if lowered(cold) != lowered(warm) || lowered(cold) != lowered(whole) {
		t.Errorf("lowered files differ:\ncold\n%s\nwarm\n%s\nwhole\n%s", lowered(cold), lowered(warm), lowered(whole))
	}
	want := goRunDir(t, fixture)
	for _, r := range []*Result{cold, warm} {
		if got := buildRun(t, r); !bytes.Equal(got, want) {
			t.Errorf("gbc printed %q, want %q", got, want)
		}
	}
	// a damaged entry is a miss, not an error
	ents, _ := os.ReadDir(filepath.Join(cache, "summaries"))
	for _, e := range ents {
		p := filepath.Join(cache, "summaries", e.Name())
		b, _ := os.ReadFile(p)
		b[0] ^= 0xff
		os.WriteFile(p, b, 0o644)
	}
	os.RemoveAll(filepath.Join(cache, "lowered"))
	again, xa := build("damaged")
	if strings.Count(xa, "analysed ") != 3 || lowered(again) != lowered(cold) {
		t.Errorf("damaged entries -x:\n%s", xa)
	}
}
