package codegen

import (
	"fmt"
	"regexp"
	"strings"

	"gbc/internal/types"
)

// Per-package headers (docs/design/0041-c-package-tree.md decision 2,
// M51 T3). Every package of the program gets a header that declares what
// other units need from it: the layouts of its named types (with the
// definitions of the composite types they hold by value, guarded so that
// two headers may both carry one), its package-level variables, and the
// prototypes of its functions that other units call. A header includes
// the headers of the packages it imports (and of any other package
// owning a type its layouts hold by value), so it compiles on its own.
// A unit includes its own package's header and the headers declaring
// the other names it uses; the declarations no header holds (composite
// types, closure environments, static helpers, instance prototypes) it
// carries itself (decls.go, M54).

// cdef is one C struct definition.
type cdef struct {
	name     string
	text     string
	owner    *types.Package // the package declaring the named type; nil: shared
	exported bool           // an exported named type (public header)
	deps     []string       // the C types it holds by value
}

// Header is a generated C header, written into the build directory at
// Path (an import-path-shaped relative path) before the units compile.
type Header struct {
	Path string
	Src  string
}

// defOwner is the package whose header defines t: a named type that is
// not a generic instance belongs to its package; composite types and
// instances (which may hold types of packages that do not import the
// generic's) are shared.
func defOwner(t *types.Type) *types.Package {
	if t.Kind == types.Named && t.Name.Origin == nil && len(t.Name.LocalTArgs) == 0 && !t.Name.Archetype {
		return t.Name.Pkg
	}
	return nil
}

// HeaderPath is the header of package p in the build tree: the import
// path and its last element (example.com/app/util/util.h); stdlib
// packages under std/, the prelude as gbc/prelude/prelude.h.
func HeaderPath(p *types.Package) string {
	dir := p.Path
	if p.Std && !p.Hidden {
		dir = "std/" + dir
	}
	return dir + "/" + dir[strings.LastIndex(dir, "/")+1:] + ".h"
}

var typeNameRe = regexp.MustCompile(`\b(?:T_[A-Za-z0-9_]+|gbc_x[0-9a-f]{16})\b`)

// pkgHeaders builds the public and private headers of every package in
// pkgs (and of the packages they import): the public ones in dependency
// order, then the private ones. pub and priv hold each package's
// prototypes and extern declarations for its public and private header.
func (g *gen) pkgHeaders(pkgs []*types.Package, pub, priv map[*types.Package]*strings.Builder, pool *declPool) []Header {
	byName := map[string]*cdef{}
	for _, d := range g.cdefs {
		byName[d.name] = d
	}
	// every package that gets a header: the given ones, the owners of
	// defined types, and their imports, transitively
	var all []*types.Package
	seen := map[*types.Package]bool{}
	var add func(p *types.Package)
	add = func(p *types.Package) {
		if p == nil || seen[p] {
			return
		}
		seen[p] = true
		for _, q := range p.Imports {
			add(q)
		}
		all = append(all, p) // after its imports
	}
	for _, p := range pkgs {
		add(p)
	}
	for _, d := range g.cdefs {
		add(d.owner)
	}
	text := func(m map[*types.Package]*strings.Builder, p *types.Package) string {
		if b := m[p]; b != nil {
			return b.String()
		}
		return ""
	}

	type hdr struct {
		pkg, path string
		includes  []string
		text      string
	}
	var pubs, privs []*hdr
	pubOf := map[*types.Package]*hdr{}
	deps := map[*hdr][]*types.Package{} // public headers a header includes
	for _, p := range all {
		// the public types: exported ones and those the public
		// declarations name, with the package's types they hold by value
		public := map[*cdef]bool{}
		through := map[*cdef]bool{} // shared definitions already followed
		var mark func(d *cdef)
		mark = func(d *cdef) {
			if d == nil || public[d] || through[d] {
				return
			}
			if d.owner != p {
				// a shared definition (a generic instance such as
				// mutex[T], a composite type) is emitted in the public
				// header with the public types holding it, so the
				// package's types it holds by value are public too
				if d.owner == nil {
					through[d] = true
					for _, n := range d.deps {
						mark(byName[n])
					}
				}
				return
			}
			public[d] = true
			for _, n := range d.deps {
				mark(byName[n])
			}
		}
		for _, d := range g.cdefs {
			if d.owner == p && d.exported {
				mark(d)
			}
		}
		for _, n := range typeNameRe.FindAllString(text(pub, p), -1) {
			mark(byName[n])
		}
		// body: the given roots and the shared definitions they hold by
		// value (guarded); other packages' types (and, in the private
		// header, the package's public ones) come from included headers
		body := func(roots func(*cdef) bool, here func(*cdef) bool) (string, map[*types.Package]bool, string) {
			emit := map[*cdef]bool{}
			incl := map[*types.Package]bool{}
			var visit func(d *cdef)
			visit = func(d *cdef) {
				if emit[d] {
					return
				}
				emit[d] = true
				for _, n := range d.deps {
					dd := byName[n]
					switch {
					case dd == nil:
					case dd.owner == nil || here(dd):
						visit(dd)
					case dd.owner != p:
						incl[dd.owner] = true
					}
				}
			}
			for _, d := range g.cdefs {
				if roots(d) {
					visit(d)
				}
			}
			var b, own strings.Builder
			for _, d := range g.cdefs {
				switch {
				case !emit[d]:
				case d.owner == nil:
					fmt.Fprintf(&b, "#ifndef GBC_DEF_%s\n#define GBC_DEF_%s\n%s#endif\n", d.name, d.name, d.text)
				default:
					b.WriteString(d.text)
					own.WriteString(d.text)
				}
			}
			return b.String(), incl, own.String()
		}
		typedefs := func(s string) string {
			var b strings.Builder
			done := map[string]bool{}
			for _, n := range typeNameRe.FindAllString(s, -1) {
				if l, ok := g.fwdLine[n]; ok && !done[n] {
					done[n] = true
					b.WriteString(l)
				}
			}
			return b.String()
		}
		includes := func(incl map[*types.Package]bool, first []*types.Package) []*types.Package {
			var out []*types.Package
			for _, q := range first {
				out = append(out, q)
				delete(incl, q)
			}
			for _, q := range all { // owners outside the imports (the prelude), in a fixed order
				if incl[q] {
					out = append(out, q)
				}
			}
			return out
		}

		isPub := func(d *cdef) bool { return public[d] }
		pb, pincl, pown := body(isPub, isPub)
		pb += text(pub, p)
		if pool != nil {
			pool.declare(HeaderPath(p), pown+text(pub, p))
		}
		ph := &hdr{pkg: p.Path, path: HeaderPath(p), text: typedefs(pb) + pb}
		deps[ph] = includes(pincl, p.Imports)
		for _, q := range deps[ph] {
			ph.includes = append(ph.includes, HeaderPath(q))
		}
		pubs = append(pubs, ph)
		pubOf[p] = ph

		isPriv := func(d *cdef) bool { return d.owner == p && !public[d] }
		vb, vincl, vown := body(isPriv, isPriv)
		vb += text(priv, p)
		if vb == "" {
			continue
		}
		if pool != nil {
			pool.declare(ImplHeaderPath(p), vown+text(priv, p))
		}
		vh := &hdr{pkg: p.Path, path: ImplHeaderPath(p), text: typedefs(vb) + vb}
		vh.includes = []string{ph.path}
		for _, q := range includes(vincl, nil) {
			vh.includes = append(vh.includes, HeaderPath(q))
		}
		privs = append(privs, vh)
	}

	render := func(h *hdr, what string) Header {
		guard := "GBC_H_" + types.MangleIdent(h.path)
		var b strings.Builder
		fmt.Fprintf(&b, "/* package %s%s: generated by gbc; do not edit */\n#ifndef %s\n#define %s\n", h.pkg, what, guard, guard)
		for _, inc := range h.includes {
			fmt.Fprintf(&b, "#include \"%s\"\n", inc)
		}
		b.WriteString(h.text)
		b.WriteString("#endif\n")
		return Header{Path: h.path, Src: b.String()}
	}
	// public headers in dependency order (a header after those it
	// includes); a cycle cannot come from Go imports, only from an owner
	// include, and is a compiler bug
	var out []Header
	state := map[*types.Package]int{}
	var place func(p *types.Package)
	place = func(p *types.Package) {
		switch state[p] {
		case 1:
			panic("codegen: header include cycle through " + p.Path)
		case 2:
			return
		}
		state[p] = 1
		h := pubOf[p]
		for _, q := range deps[h] {
			place(q)
		}
		state[p] = 2
		out = append(out, render(h, ""))
	}
	for _, p := range all {
		place(p)
	}
	for _, h := range privs {
		out = append(out, render(h, " (private)"))
	}
	return out
}

// ImplHeaderPath is the private header of package p, beside its public
// one (example.com/app/util/util_impl.h).
func ImplHeaderPath(p *types.Package) string {
	return strings.TrimSuffix(HeaderPath(p), ".h") + "_impl.h"
}
