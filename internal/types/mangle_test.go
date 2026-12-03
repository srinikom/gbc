package types

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// decodePrefix inverts PkgPrefix; ok is false if p is not an encoding.
func decodePrefix(p string) (string, bool) {
	if !strings.HasPrefix(p, "P") || !strings.HasSuffix(p, "__") {
		return "", false
	}
	body := p[1 : len(p)-2]
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if isAlnum(c) {
			b.WriteByte(c)
			continue
		}
		if c != '_' || i+1 >= len(body) {
			return "", false
		}
		i++
		switch d := body[i]; {
		case isLetter(d):
			b.WriteByte('/')
			b.WriteByte(d)
		case d == '0':
			b.WriteByte('_')
		case d == '1':
			b.WriteByte('.')
		case d == '2':
			b.WriteByte('-')
		case d == '3':
			b.WriteByte('~')
		case d == '5':
			b.WriteByte('/')
		case d == '4' && i+2 < len(body):
			v, err := strconv.ParseUint(body[i+1:i+3], 16, 8)
			if err != nil {
				return "", false
			}
			b.WriteByte(byte(v))
			i += 2
		default:
			return "", false
		}
	}
	return b.String(), true
}

// decodeIdent inverts MangleIdent.
func decodeIdent(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isAlnum(c) {
			b.WriteByte(c)
			continue
		}
		if c != '_' || i+1 >= len(s) {
			return "", false
		}
		i++
		n := 0
		switch s[i] {
		case '0':
			b.WriteByte('_')
			continue
		case 'u':
			n = 4
		case 'U':
			n = 8
		default:
			return "", false
		}
		if i+n >= len(s) {
			return "", false
		}
		v, err := strconv.ParseUint(s[i+1:i+1+n], 16, 32)
		if err != nil {
			return "", false
		}
		b.WriteRune(rune(v))
		i += n
	}
	return b.String(), true
}

// TestMangleCollisions (M51 T2): package prefixes and identifiers are
// injective (they decode back) and never contain "__", so full C names
// split uniquely: no two packages, and no package and main-package name,
// share a C name.
func TestMangleCollisions(t *testing.T) {
	// paths that the old scheme (every non-alphanumeric byte to '_') merged
	same := [][]string{
		{"a/b_c", "a_b/c", "a/b/c", "a.b.c", "a-b-c", "a_b_c"},
		{"example.com/x/util", "example.com/x_util", "example_com/x/util"},
		{"a/9", "a_9", "a/_9", "a_/9"},
		{"a/u", "a_u", "a/_u"},
	}
	for _, group := range same {
		seen := map[string]string{}
		for _, p := range group {
			m := PkgPrefix(p)
			if q, ok := seen[m]; ok {
				t.Errorf("PkgPrefix(%q) = PkgPrefix(%q) = %s", p, q, m)
			}
			seen[m] = p
		}
	}
	if got, want := PkgPrefix("example.com/app/internal/util"), "Pexample_1com_app_internal_util__"; got != want {
		t.Errorf("PkgPrefix = %s, want %s (documented in 0041)", got, want)
	}

	rng := rand.New(rand.NewSource(1))
	alphabet := []rune("ab9_/.-~+@ éＸ😀")
	gen := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		return b.String()
	}
	for i := 0; i < 20000; i++ {
		p := gen(1 + rng.Intn(8))
		m := PkgPrefix(p)
		if strings.Contains(m[:len(m)-2], "__") || strings.HasSuffix(m[:len(m)-2], "_") {
			t.Fatalf("PkgPrefix(%q) = %s: \"__\" inside the prefix", p, m)
		}
		if d, ok := decodePrefix(m); !ok || d != p {
			t.Fatalf("PkgPrefix(%q) = %s decodes to %q, %v", p, m, d, ok)
		}
		id := gen(1 + rng.Intn(8))
		if !utf8.ValidString(id) {
			continue
		}
		mi := MangleIdent(id)
		if strings.Contains(mi, "__") || strings.HasSuffix(mi, "_") {
			t.Fatalf("MangleIdent(%q) = %s contains \"__\" or ends in '_'", id, mi)
		}
		if d, ok := decodeIdent(mi); !ok || d != id {
			t.Fatalf("MangleIdent(%q) = %s decodes to %q, %v", id, mi, d, ok)
		}
	}

	// full names: F_<prefix><ident> (prefix "" in main), M_<prefix><recv>__<name>
	type ent struct{ pkg, recv, name string } // pkg "" = main
	cname := func(e ent) string {
		pre := ""
		if e.pkg != "" {
			pre = PkgPrefix(e.pkg)
		}
		if e.recv != "" {
			return "M_" + pre + MangleIdent(e.recv) + "__" + MangleIdent(e.name)
		}
		return "F_" + pre + MangleIdent(e.name)
	}
	ents := []ent{
		{"", "", "Pa__x"}, {"a", "", "x"}, {"", "", "Pa"}, {"a", "", "_x"},
		{"", "T_x", "y"}, {"", "T", "x_y"}, {"", "T", "_y"}, {"", "T_", "y"},
		{"a", "T", "x"}, {"", "Pa", "T"}, {"a", "", "T__x"},
		{"a/b_c", "", "F"}, {"a_b/c", "", "F"}, {"a/b", "c", "F"}, {"a", "b_c", "F"},
	}
	for i := 0; i < 3000; i++ {
		e := ent{name: gen(1 + rng.Intn(4))}
		if rng.Intn(2) == 0 {
			e.pkg = gen(1 + rng.Intn(4))
		}
		if rng.Intn(2) == 0 {
			e.recv = gen(1 + rng.Intn(4))
		}
		ents = append(ents, e)
	}
	seen := map[string]ent{}
	for _, e := range ents {
		n := cname(e)
		if o, ok := seen[n]; ok && o != e {
			t.Fatalf("%+v and %+v both mangle to %s", e, o, n)
		}
		seen[n] = e
	}
}
