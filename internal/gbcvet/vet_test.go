package gbcvet

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestVetPairs (M48 T18): the twin fixtures of M47 T5 and M48 T17 match
// (mixed pairs (c mut[Counter]) Add(s ref[string]) with (c *Counter)
// Add(s string); twinlib pairs view[int] results with []int);
// testdata/gbcvet/missing's gbc twin lacks a function, has one
// the Go side lacks, and declares a different signature.
func TestVetPairs(t *testing.T) {
	for _, d := range []string{"../../testdata/gosrc/mixed", "../../testdata/gosrc/twinlib/..."} {
		fs, err := Vet([]string{d})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fs {
			t.Errorf("%s: %s", d, f)
		}
	}
	fs, err := Vet([]string{"../../testdata/gbcvet/missing"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range fs {
		got = append(got, f.String())
	}
	want := []string{
		"stats_go.go:17:6: func Max has no gbc twin (no //go:build gbc file of the package declares it)",
		"stats_gbc.go:9:6: func Mean differs from its Go twin at stats_go.go:13 with modes erased: func([]float64) (float64) here, func([]float64) (float64, bool) there",
		"stats_gbc.go:15:6: func Spread has no Go twin (no //go:build !gbc file of the package declares it)",
	}
	if len(got) != len(want) {
		t.Fatalf("findings\n%s\nwant %d", strings.Join(got, "\n"), len(want))
	}
	for i := range want {
		if !strings.HasSuffix(got[i], want[i]) {
			t.Errorf("finding %d: %s\nwant suffix %s", i, got[i], want[i])
		}
	}
}

// TestVetWithSharedArc (M80 T3): VetWith runs the //gbc:shared arc
// check over exactly the directories whose Go files use the directive.
func TestVetWithSharedArc(t *testing.T) {
	var seen []string
	_, err := VetWith([]string{"../../testdata/pkgs/run/sharedarc/...", "../../testdata/pkgs/run/privmutex/..."}, func(dir string) ([]Finding, error) {
		seen = append(seen, filepath.ToSlash(dir))
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || !strings.HasSuffix(seen[0], "sharedarc/pool") {
		t.Errorf("checked %v, want only sharedarc/pool", seen)
	}
}
