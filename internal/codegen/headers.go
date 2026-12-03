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
// Until T4-T6 the units still include one program header after them, for
// composite types, closure environments, helpers and type descriptors.

// cdef is one C struct definition.
type cdef struct {
	name  string
	text  string
	owner *types.Package // the package declaring the named type; nil: shared
	deps  []string       // the C types it holds by value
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

var typeNameRe = regexp.MustCompile(`\b(?:T_[A-Za-z0-9_]+|gbc_t[0-9]+)\b`)

// pkgHeaders builds the header of every package in pkgs (and of the
// packages they import), returned in dependency order.
func (g *gen) pkgHeaders(pkgs []*types.Package, protos map[*types.Package]*strings.Builder, externs map[*types.Package]*strings.Builder) []Header {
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

	type hdr struct {
		includes []*types.Package
		text     string
	}
	hs := map[*types.Package]*hdr{}
	for _, p := range all {
		// the package's own definitions and the shared ones they hold by
		// value; packages owning other types they hold are included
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
				case dd.owner == nil || dd.owner == p:
					visit(dd)
				default:
					incl[dd.owner] = true
				}
			}
		}
		for _, d := range g.cdefs {
			if d.owner == p {
				visit(d)
			}
		}
		var body strings.Builder
		for _, d := range g.cdefs {
			if !emit[d] {
				continue
			}
			if d.owner == nil {
				fmt.Fprintf(&body, "#ifndef GBC_DEF_%s\n#define GBC_DEF_%s\n%s#endif\n", d.name, d.name, d.text)
			} else {
				body.WriteString(d.text)
			}
		}
		if b := externs[p]; b != nil {
			body.WriteString(b.String())
		}
		if b := protos[p]; b != nil {
			body.WriteString(b.String())
		}
		var tds strings.Builder
		done := map[string]bool{}
		for _, n := range typeNameRe.FindAllString(body.String(), -1) {
			if l, ok := g.fwdLine[n]; ok && !done[n] {
				done[n] = true
				tds.WriteString(l)
			}
		}
		var includes []*types.Package
		for _, q := range p.Imports {
			includes = append(includes, q)
			delete(incl, q)
		}
		for _, q := range all { // owners outside the imports (the prelude), in a fixed order
			if incl[q] {
				includes = append(includes, q)
			}
		}
		hs[p] = &hdr{includes: includes, text: tds.String() + body.String()}
	}

	// dependency order (a header after the headers it includes); a cycle
	// cannot come from Go imports, only from an owner include, and is a
	// compiler bug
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
		h := hs[p]
		for _, q := range h.includes {
			place(q)
		}
		state[p] = 2
		guard := "GBC_H_" + types.PkgPrefix(p.Path)
		var b strings.Builder
		fmt.Fprintf(&b, "/* package %s: generated by gbc; do not edit */\n#ifndef %s\n#define %s\n", p.Path, guard, guard)
		for _, q := range h.includes {
			fmt.Fprintf(&b, "#include \"%s\"\n", HeaderPath(q))
		}
		b.WriteString(h.text)
		b.WriteString("#endif\n")
		out = append(out, Header{Path: HeaderPath(p), Src: b.String()})
	}
	for _, p := range all {
		place(p)
	}
	return out
}
