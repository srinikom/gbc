package godebug

import (
	"strings"
	"testing"
)

// Tests of GBC's internal/godebug (M67) run by Go: the parsing of
// $GODEBUG (Go's parse in internal/godebug/godebug.go) and the API's
// documented defaults and panics. TestInternalGodebug
// (internal/driver) runs the lowered package with $GODEBUG set.

func TestLookup(t *testing.T) {
	for _, c := range []struct{ env, name, want string }{
		{"", "panicnil", ""},
		{"panicnil=1", "panicnil", "1"},
		{"panicnil=1", "panic", ""},
		{"xpanicnil=1", "panicnil", ""},
		{"panicnil=1,panicnil=2", "panicnil", "2"},
		{"panicnil=1,http2client=0", "http2client", "0"},
		{"panicnil=1,http2client=0", "panicnil", "1"},
		{"panicnil=a=b", "panicnil", "a=b"},
		{"panicnil", "panicnil", ""},
		{"panicnil,panicnil=3,junk", "panicnil", "3"},
		{"panicnil=", "panicnil", ""},
		{"panicnil=1#y", "panicnil", "1"},
		{"panicnil=#y", "panicnil", ""},
		{"=x", "", "x"},
		{",,panicnil=4,,", "panicnil", "4"},
		{"panicnil=5,panicnil", "panicnil", "5"},
	} {
		if got := lookup(c.env, c.name); got != c.want {
			t.Errorf("lookup(%q, %q) = %q, want %q", c.env, c.name, got, c.want)
		}
	}
}

func TestSetting(t *testing.T) {
	s := New("#fips140")
	if s.Name() != "fips140" || !s.Undocumented() {
		t.Errorf("New(#fips140): Name %q, Undocumented %v", s.Name(), s.Undocumented())
	}
	s = New("panicnil")
	if s.Name() != "panicnil" || s.Undocumented() {
		t.Errorf("New(panicnil): Name %q, Undocumented %v", s.Name(), s.Undocumented())
	}
	if want := "panicnil=" + lookup(env, "panicnil"); s.String() != want {
		t.Errorf("String() = %q, want %q", s.String(), want)
	}
	s.IncNonDefault() // listed, not opaque: counts nothing
	if s := New(""); s.Name() != "" || s.Undocumented() {
		t.Errorf("New(\"\"): Name %q, Undocumented %v", s.Name(), s.Undocumented())
	}
}

func TestInfo(t *testing.T) {
	for _, c := range []struct {
		name           string
		listed, opaque bool
	}{
		{"panicnil", true, false},
		{"fips140", true, true},
		{"zipinsecurepath", true, false},
		{"allowmultiplevcs", true, false},
		{"nosuchsetting", false, false},
		{"", false, false},
	} {
		if l, o := info(c.name); l != c.listed || o != c.opaque {
			t.Errorf("info(%q) = %v, %v, want %v, %v", c.name, l, o, c.listed, c.opaque)
		}
	}
}

func TestPanics(t *testing.T) {
	for _, c := range []struct {
		name string
		f    func()
		want string
	}{
		{"Value of an unlisted name", func() { New("nosuchsetting").Value() }, "godebug: Value of name not listed in godebugs.All: nosuchsetting"},
		{"IncNonDefault of an unlisted name", func() { New("#nosuchsetting").IncNonDefault() }, "godebug: unexpected IncNonDefault of #nosuchsetting"},
		{"IncNonDefault of an opaque setting", func() { New("fips140").IncNonDefault() }, "godebug: unexpected IncNonDefault of fips140"},
	} {
		func() {
			defer func() {
				r := recover()
				if s, _ := r.(string); !strings.Contains(s, c.want) {
					t.Errorf("%s: recovered %v, want %q", c.name, r, c.want)
				}
			}()
			c.f()
		}()
	}
	New("#nosuchsetting").Value() // undocumented: no panic
}
