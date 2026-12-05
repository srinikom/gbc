package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/translate"
)

// TestStaleAny (M59): //gbc:any is stale where nothing would make T
// copyable, except on exported declarations (an API pin).
func TestStaleAny(t *testing.T) {
	tr, err := translate.Translate([]string{"../../testdata/gosrc/stale_any.go"}, translate.Options{})
	var got []string
	for _, w := range tr.Warnings {
		got = append(got, w.String())
	}
	const want = "stale_any.go:9:1: stale directive //gbc:any T: the translation is the same without it (remove it)"
	if err != nil || !tr.OK() || len(got) != 1 || !strings.HasSuffix(got[0], want) {
		t.Errorf("err %v, errors %v, warnings %v; want one warning ending %q", err, tr.Errors, got, want)
	}
}

// TestStaleDirectives (M48 T3): a directive that changes nothing is a
// warning, or an error with Strict. stale_clone.go needs its //gbc:clone;
// removing the later use of a removes the need, and the warning appears.
// stale_pins.go pins what inference decides anyway.
func TestStaleDirectives(t *testing.T) {
	const needed = "../../testdata/gosrc/stale_clone.go"
	tr, err := translate.Translate([]string{needed}, translate.Options{Strict: true})
	if err != nil || !tr.OK() || len(tr.Warnings) > 0 {
		t.Fatalf("needed directive: err %v, errors %v, warnings %v", err, tr.Errors, tr.Warnings)
	}

	src, err := os.ReadFile(needed)
	if err != nil {
		t.Fatal(err)
	}
	unneeded := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(unneeded, bytes.Replace(src, []byte("fmt.Println(a, b)"), []byte("fmt.Println(b)"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	const want = ":12:2: stale directive //gbc:clone: the translation is the same without it (remove it)"
	tr, err = translate.Translate([]string{unneeded}, translate.Options{})
	if err != nil || !tr.OK() || len(tr.Warnings) != 1 || !strings.HasSuffix(tr.Warnings[0].String(), want) {
		t.Errorf("need removed: err %v, errors %v, warnings %v; want one warning ending %q", err, tr.Errors, tr.Warnings, want)
	}
	tr, err = translate.Translate([]string{unneeded}, translate.Options{Strict: true})
	if err != nil || len(tr.Errors) != 1 || !strings.HasSuffix(tr.Errors[0].String(), want) {
		t.Errorf("need removed, strict: err %v, errors %v; want one error ending %q", err, tr.Errors, want)
	}
	// Go-source builds report it too, and still compile
	if res := Compile([]string{unneeded}, Options{}); !res.OK() || len(res.Warnings) != 1 {
		t.Errorf("gbc build: ok %v, warnings %v", res.OK(), res.Warnings)
	}

	tr, err = translate.Translate([]string{"../../testdata/gosrc/stale_pins.go"}, translate.Options{})
	var got []string
	for _, w := range tr.Warnings {
		got = append(got, w.Msg)
	}
	wantPins := []string{
		"stale directive //gbc:recv mut: the translation is the same without it (remove it)",
		"stale directive //gbc:param xs=view: the translation is the same without it (remove it)",
	}
	if err != nil || !tr.OK() || strings.Join(got, "\n") != strings.Join(wantPins, "\n") {
		t.Errorf("pins: err %v, errors %v, warnings\n%s\nwant\n%s", err, tr.Errors, strings.Join(got, "\n"), strings.Join(wantPins, "\n"))
	}
}
