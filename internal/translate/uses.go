package translate

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/token"
	"go/types"
	"runtime"
	"sort"
	"strings"
)

// Unsupported code reached from main (docs/design/0040-go-source-mode.md
// review Q10, M50 T9): a reachable function that uses unsafe, reflect or
// cgo is one diagnostic at its first such use, naming the call chain
// from the program's roots and the remedy, instead of the checker's
// errors at the import and at every use. A function a GBC
// standard-library package does not provide is reported by the checker
// on the lowered code (it alone knows what the translator rewrites);
// its diagnostic gains the call chain (reachedBy). Files a gbc-tagged
// twin replaces are not GBC's code and are skipped. Unreachable code of
// dependencies is pruned (T8); the main module's unreachable code is
// translated as before.

// checkUnsupportedUses reports the reachable functions using unsupported
// code. It runs after pruning, before inference.
func (t *translator) checkUnsupportedUses() {
	type use struct {
		pos token.Pos
		msg string
	}
	var uses []use
	done := map[ast.Node]bool{} // one diagnostic per function or initializer
	t.reached = map[ast.Node]*reachNode{}
	replaced := map[string]bool{}
	for i, f := range t.files {
		if twinReplaced(f) {
			replaced[t.names[i]] = true
		}
	}
	t.reachWalk(func(r *reachNode, n ast.Node) {
		if t.reached[r.body] == nil {
			t.reached[r.body] = r
		}
		if done[r.body] || replaced[t.fset.Position(r.body.Pos()).Filename] {
			return
		}
		what := t.unsupportedUse(n)
		if what == "" {
			return
		}
		done[r.body] = true
		remedy := "replace it with a gbc-tagged twin (docs/directives.md)"
		if r.fn != nil && t.isDepPkg(r.fn.Pkg()) {
			remedy = "replace it with a gbc-tagged twin in a fork of its module (a replace directive)"
		}
		subject := r.name
		uses = append(uses, use{n.Pos(), fmt.Sprintf("%s uses %s (%s); %s", subject, what, strings.Join(r.chain(), " → "), remedy)})
	})
	sort.SliceStable(uses, func(i, j int) bool { return uses[i].pos < uses[j].pos })
	for _, u := range uses {
		t.errs = append(t.errs, Diag{Pos: t.fset.Position(u.pos), Msg: u.msg})
	}
}

// isDepPkg reports whether p is a package of a required module.
func (t *translator) isDepPkg(p *types.Package) bool {
	for i, q := range t.pkgs {
		if q == p {
			return t.srcPkgs[i].dep != ""
		}
	}
	return false
}

// unsupportedUse describes what node n uses that GBC does not support
// (unsafe.X, reflect.X, C.X), or "".
func (t *translator) unsupportedUse(n ast.Node) string {
	sel, ok := n.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	pn, ok := t.info.Uses[id].(*types.PkgName)
	if !ok {
		return ""
	}
	path := pn.Imported().Path()
	if t.localPath(path) {
		return ""
	}
	switch path {
	case "unsafe":
		return "package unsafe (" + id.Name + "." + sel.Sel.Name + "), which GBC does not support: no unchecked pointer operations in safe code"
	case "C":
		return "cgo (C." + sel.Sel.Name + "), which GBC does not support"
	case "reflect":
		// GBC's reflect is a subset (docs/design/0038 amendment; setters
		// and constructors: 0057, reflectmut.go)
		if !gbcReflect[sel.Sel.Name] {
			return "package reflect (" + id.Name + "." + sel.Sel.Name + "), which GBC's reflect does not provide"
		}
	}
	return ""
}

// reachedBy is the call chain " (main → F)" reaching the function or
// initializer containing pos, or "" (not reachable, or no chains
// computed).
func (t *translator) reachedBy(pos token.Pos) string {
	var best *reachNode
	for body, r := range t.reached {
		if body.Pos() <= pos && pos < body.End() && (best == nil || body.Pos() > best.body.Pos()) {
			best = r
		}
	}
	if best == nil {
		return ""
	}
	return " (" + strings.Join(best.chain(), " → ") + ")"
}

// twinReplaced reports whether file f is excluded when the gbc build tag
// is set (a //go:build !gbc twin): GBC compiles its gbc-tagged twin.
func twinReplaced(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() >= f.Package {
			break
		}
		for _, c := range cg.List {
			if !constraint.IsGoBuild(c.Text) {
				continue
			}
			x, err := constraint.Parse(c.Text)
			if err == nil && !x.Eval(func(tag string) bool { return tag == "gbc" || tag == runtime.GOOS || tag == runtime.GOARCH }) {
				return true
			}
		}
	}
	return false
}

// localPath reports whether path is a translated package (the module's
// or a required module's).
func (t *translator) localPath(path string) bool {
	for _, sp := range t.srcPkgs {
		if sp.path == path {
			return true
		}
	}
	return false
}

// gbcReflect are the package-level names GBC's reflect provides
// (stdlib/gosrc/reflect; docs/design/0038-type-descriptors.md, amendment).
var gbcReflect = map[string]bool{
	"TypeOf": true, "ValueOf": true, "Indirect": true, "Type": true, "Value": true, "Kind": true,
	"StructField": true, "StructTag": true, "MapIter": true, "Ptr": true,
	"Invalid": true, "Bool": true, "Int": true, "Int8": true, "Int16": true, "Int32": true, "Int64": true,
	"Uint": true, "Uint8": true, "Uint16": true, "Uint32": true, "Uint64": true, "Uintptr": true,
	"Float32": true, "Float64": true, "Complex64": true, "Complex128": true, "Array": true, "Chan": true,
	"Func": true, "Interface": true, "Map": true, "Pointer": true, "Slice": true, "String": true,
	"Struct": true, "UnsafePointer": true,
	"New": true, "Zero": true, "MakeSlice": true, "MakeMap": true, "MakeMapWithSize": true, "Append": true,
}
