package directive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseHints (M50 T5): testdata/hints/ok.hints uses every target
// form and parses without errors.
func TestParseHints(t *testing.T) {
	src, err := os.ReadFile("../../testdata/hints/ok.hints")
	if err != nil {
		t.Fatal(err)
	}
	secs, errs := ParseHints(HintsFile, src)
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	var got []string
	for _, s := range secs {
		got = append(got, s.Pkg+"@"+s.Version)
		for _, h := range s.Hints {
			tg := h.Target
			got = append(got, strings.Join([]string{tg.Kind.String(), tg.Recv, map[bool]string{true: "*"}[tg.Ptr], tg.Name, h.Dir.String()}, "|"))
		}
	}
	want := []string{
		"example.com/lib/tree@v1.4.0",
		"function|Tree|*|Insert|//gbc:param n=own",
		"function|Tree|*|Len|//gbc:recv ref",
		"function|Tree||Root|//gbc:result borrows(t)",
		"type|||Node|//gbc:shared",
		"field|Node||parent|//gbc:weak",
		"interface method|Store||Put|//gbc:mut",
		`function|||Dump|//gbc:unsupported "uses reflect"`,
		"field|Node||label|//gbc:clone",
		"type|||Leaf|//gbc:clone",
		"example.com/other/pool@v0.3.1-0.20240101000000-abcdef123456",
		"type|||Pool|//gbc:shared sync",
		"field|Pool||mu|//gbc:guards items free",
		"function|File|*|Close|//gbc:closer",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestHintsFail (M50 T5): each testdata/hints/fail/NAME.hints gives
// exactly the errors in NAME.errors.
func TestHintsFail(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/hints/fail/*.hints")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, _ := os.ReadFile(f)
			want, err := os.ReadFile(strings.TrimSuffix(f, ".hints") + ".errors")
			if err != nil {
				t.Fatal(err)
			}
			_, errs := ParseHints(HintsFile, src)
			var got []string
			for _, e := range errs {
				got = append(got, e.Error())
			}
			if g := strings.Join(got, "\n") + "\n"; g != string(want) {
				t.Errorf("errors:\n%s\nwant:\n%s", g, want)
			}
		})
	}
}
