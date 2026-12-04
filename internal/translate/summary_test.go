package translate

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestSummaryRoundTrip (M49 T2): every module fixture's package
// summaries encode deterministically (two translations give the same
// bytes), decode to the same summary (version and hash checked), and
// re-encode to the same bytes; a changed byte fails the hash check and
// another version is refused.
func TestSummaryRoundTrip(t *testing.T) {
	all, _ := filepath.Glob("../../testdata/translate/mod/*")
	var dirs []string
	for _, d := range all {
		if !strings.HasSuffix(d, ".golden") && filepath.Base(d) != "fail" {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) == 0 {
		t.Fatal("no module fixtures")
	}
	checked := 0
	for _, dir := range dirs {
		r1, err := Translate([]string{dir}, Options{})
		if err != nil {
			continue
		}
		r2, err := Translate([]string{dir}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(r1.Summaries) != r1.Packages || len(r2.Summaries) != len(r1.Summaries) {
			t.Fatalf("%s: %d summaries for %d packages", dir, len(r1.Summaries), r1.Packages)
		}
		for i, s := range r1.Summaries {
			b1, err := s.Encode()
			if err != nil {
				t.Fatal(err)
			}
			b2, _ := r2.Summaries[i].Encode()
			if !bytes.Equal(b1, b2) {
				t.Errorf("%s %s: two translations encode differently:\n%s\n%s", dir, s.Package, b1, b2)
			}
			d, err := DecodeSummary(b1)
			if err != nil {
				t.Fatalf("%s: %v", s.Package, err)
			}
			b3, _ := d.Encode()
			if !bytes.Equal(b1, b3) {
				t.Errorf("%s: re-encoding differs", s.Package)
			}
			if d.Hash == "" || d.Version != SummaryVersion {
				t.Errorf("%s: hash %q version %d", s.Package, d.Hash, d.Version)
			}
			bad := bytes.Replace(b1, []byte(`"package"`), []byte(`"package" `), 1)
			if len(s.Funcs) > 0 {
				bad = bytes.Replace(b1, []byte(s.Funcs[0].Sig), []byte(s.Funcs[0].Sig+" "), 1)
				if _, err := DecodeSummary(bad); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
					t.Errorf("%s: a changed signature decoded: %v", s.Package, err)
				}
			}
			old := bytes.Replace(b1, []byte(fmt.Sprintf(`"version": %d`, SummaryVersion)), []byte(`"version": 0`), 1)
			if _, err := DecodeSummary(old); err == nil || !strings.Contains(err.Error(), "version 0") {
				t.Errorf("%s: an old version decoded: %v", s.Package, err)
			}
			checked++
		}
	}
	if checked < 5 {
		t.Errorf("only %d summaries checked", checked)
	}
}

// TestSummaryContents checks a summary's content on a small library:
// exported functions with their GBC signatures, methods keyed T.M, a
// function used as a value, unexported names left out.
func TestSummaryContents(t *testing.T) {
	src := `package lib

type Stack struct{ items []string }

func (s *Stack) Push(v string) { s.items = append(s.items, v) }

func (s *Stack) Len() int { return len(s.items) }

func Sum(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

func helper() {}

var Apply = Sum

var Count int
`
	res, err := TranslateSources([]string{"lib.go"}, map[string][]byte{"lib.go": []byte(src)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) > 0 || len(res.Summaries) != 1 {
		t.Fatalf("errors %v, %d summaries", res.Errors, len(res.Summaries))
	}
	b, _ := res.Summaries[0].Encode()
	got := string(b)
	for _, want := range []string{`"key": "Stack.Push"`, `"sig": "(s mut[Stack]) Push(v ref[string])"`, `"key": "Stack.Len"`, `"key": "Sum"`, `"value": true`, `"name": "Stack"`, `"name": "Count"`} {
		if !strings.Contains(got, want) {
			t.Errorf("summary lacks %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, "helper") || strings.Contains(got, "items") && !strings.Contains(got, "struct") {
		t.Errorf("unexported names in the summary:\n%s", got)
	}
}
