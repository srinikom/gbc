package types

import (
	"fmt"
	"strings"
)

// C name mangling (docs/design/0041-c-package-tree.md decision 3, M51
// T2). Generated C names are
//
//	F_<prefix><ident>          functions (and lifted literals, instances)
//	M_<prefix><recv>__<ident>  methods
//	T_<prefix><ident>          named types
//	G_<prefix><ident>          package-level variables
//
// where <prefix> is "" for the main package and PkgPrefix(path) for
// every other package, and <ident> is MangleIdent of the Go name. Both
// encodings are injective and never produce "__", so a name splits
// uniquely at its first "__" (the end of the prefix) and, for methods,
// at its last "__": no two Go entities share a C name, whatever their
// package paths and identifiers. Names depend only on the entity's own
// package path and name (and, for instances, on the type arguments), never
// on the rest of the program. They are not an ABI: they may change
// between gbc versions.

// PkgPrefix is the C prefix of the package with the given import path:
// "P" + the encoded path + "__". In the encoded path letters and digits
// stand for themselves; "/" before a letter is "_"; every other
// character is "_" and a digit: "_0" '_', "_1" '.', "_2" '-', "_3" '~',
// "_4hh" any other byte (two lower-case hex digits), "_5" a "/" not
// followed by a letter. So example.com/app/internal/util is
// Pexample_1com_app_internal_util__, and a/b_c (Pa_b_0c__) differs from
// a_b/c (Pa_0b_c__).
func PkgPrefix(path string) string {
	var b strings.Builder
	b.WriteString("P")
	for i := 0; i < len(path); i++ {
		c := path[i]
		switch {
		case isAlnum(c):
			b.WriteByte(c)
		case c == '/' && i+1 < len(path) && isLetter(path[i+1]):
			b.WriteByte('_')
		case c == '/':
			b.WriteString("_5")
		case c == '_':
			b.WriteString("_0")
		case c == '.':
			b.WriteString("_1")
		case c == '-':
			b.WriteString("_2")
		case c == '~':
			b.WriteString("_3")
		default:
			fmt.Fprintf(&b, "_4%02x", c)
		}
	}
	b.WriteString("__")
	return b.String()
}

// MangleIdent encodes a Go name (an identifier, or an instance name such
// as Pair[int,example.com/m.Meters]) as a C identifier fragment: letters
// and digits stand for themselves, '_' is "_0", any other rune r is
// "_u%04x" (r <= 0xFFFF) or "_U%08x".
func MangleIdent(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x80 && isAlnum(byte(r)):
			b.WriteRune(r)
		case r == '_':
			b.WriteString("_0")
		case r <= 0xFFFF:
			fmt.Fprintf(&b, "_u%04x", r)
		default:
			fmt.Fprintf(&b, "_U%08x", r)
		}
	}
	return b.String()
}

// PathString renders t as String does, but with every named type
// qualified by its package's import path (example.com/m/x/util.T), not
// its package name: two distinct types never print alike.
func (t *Type) PathString() string { return t.str(pathQual) }

func pathQual(tn *TypeName) string {
	if tn.Pkg == nil {
		return tn.PathName()
	}
	return tn.Pkg.Path + "." + tn.PathName()
}

func pathList(ts []*Type) string {
	parts := make([]string, len(ts))
	for i, t := range ts {
		parts[i] = t.PathString()
	}
	return strings.Join(parts, ",")
}

// PathName is tn's name for mangling: its Name, with an instance's type
// arguments qualified by import path (Pair[int,example.com/m.Meters]).
func (tn *TypeName) PathName() string {
	if tn.Origin != nil {
		return tn.Origin.Name + "[" + pathList(tn.TArgs) + "]"
	}
	if len(tn.LocalTArgs) > 0 {
		return tn.Name + "[" + pathList(tn.LocalTArgs) + "]"
	}
	return tn.Name
}

// PathName is f's name for mangling (without its receiver): its Name,
// with a function instance's type arguments qualified by import path, and
// a function literal named after its enclosing function's PathName
// (Run.func1, Wrap[example.com/m/x/util.T].func1) instead of its
// package-name-qualified Name (util.Run.func1).
func (f *Func) PathName() string {
	switch {
	case f.Lit != nil:
		root := f
		for root.Parent != nil {
			root = root.Parent
		}
		if root == f || !strings.HasPrefix(f.Name, root.FullName()+".") {
			return f.Name
		}
		base := root.PathName()
		if root.RecvBase != nil {
			base = root.RecvBase.PathName() + "." + base
		}
		return base + strings.TrimPrefix(f.Name, root.FullName())
	case f.Origin != nil && f.RecvBase == nil:
		return f.Origin.Name + "[" + pathList(f.TArgs) + "]"
	}
	return f.Name
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isAlnum(c byte) bool  { return isLetter(c) || c >= '0' && c <= '9' }
