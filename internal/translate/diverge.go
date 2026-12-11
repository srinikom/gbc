package translate

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"
)

// divergences returns one Diag per directive that acknowledges a
// behaviour difference from Go (class 2, docs/design/0040-go-source-mode.md
// "Go programs GBC accepts"; M48 T25), at the directive, in file and
// source order. gbc build -explain lists them.
func (t *translator) divergences() []Diag {
	var out []Diag
	for _, d := range t.directives {
		var msg string
		switch d.Name {
		case "clone":
			if _, stmt := d.Node.(ast.Stmt); !stmt {
				continue // a field or type: per field below (clonefields.go)
			}
			msg = "copies the value where Go shares it: a write through one copy is not seen through the other"
		case "take":
			msg = "moves the value out and leaves the place zero, where Go keeps it there"
		case "shared":
			if sc := t.sharedCapOf(d.Node); sc != nil {
				if !sc.locked {
					continue // an atomic behaves as Go's variable (0046 decision 1)
				}
				msg = "the variable is shared through a counted, locked handle (arc[mutex[T]]): a statement that changes it holds the lock, so code it calls that uses the variable again panics and other goroutines wait, where Go does not lock"
			} else if _, ok := d.Node.(*ast.TypeSpec); !ok {
				msg = "the value is shared through a counted handle with run-time borrow checks (rc[cell[...]]): a statement that writes it while another borrows it panics, where Go reads or writes"
			} else if len(d.Args) > 0 && strings.Contains(strings.Join(d.Args, " "), "sync") {
				msg = "pointers are counted and locked (arc[mutex[T]]): a statement that locks the value again panics, where Go does not lock"
			} else {
				msg = "pointers are counted with run-time borrow checks (rc[cell[T]]): a conflicting borrow panics, where Go reads or writes"
			}
		case "drop":
			msg = "Drop is the destructor: it runs when the value is destroyed (at the end of its scope, on an early return, while a panic unwinds), where Go never calls it"
		case "weak":
			msg = "the field does not keep its object alive: it reads nil once no strong pointer is left (locals hold theirs to the end of their scope), where Go keeps the object"
		default:
			continue
		}
		out = append(out, Diag{Pos: t.fset.Position(d.Pos), Msg: d.String() + ": " + msg})
	}
	mc := t.mapsCloneSites()
	mc = append(mc, t.hookDivergences()...)
	mc = append(mc, t.cloneFieldNotes()...)
	// reads of once-set fields before Do (0072 decision 1c, oncefields.go)
	for pos, msg := range t.oncePeeks {
		mc = append(mc, Diag{Pos: t.fset.Position(pos), Msg: msg})
	}
	// runtime.Caller(n != 0) (0072 decision 11, callers.go)
	for pos, msg := range t.callerSkips {
		mc = append(mc, Diag{Pos: t.fset.Position(pos), Msg: msg})
	}
	// handlers that are not thread-safe (0078 decision 3 (C), lockedhandlers.go)
	for e := range t.lockedHandlers {
		mc = append(mc, Diag{Pos: t.fset.Position(e.Pos()), Msg: "http.LockedHandlerFunc: this handler changes what it captures, or its captures are not known, so it is not thread-safe: each call holds its own lock and its requests are serialized, where Go runs them at once"})
	}
	if len(mc) > 0 {
		out = append(out, mc...)
		sort.SliceStable(out, func(i, j int) bool { return lessPos(out[i].Pos, out[j].Pos) })
	}
	return out
}

// mapsCloneSites returns the calls of maps.Clone and maps.Copy, and of
// maps.Insert(m, maps.All(x)), whose map values share something in Go
// (a pointer, slice, map or interface inside): Go's copy is shallow,
// GBC's clones the values (insertRef clones the borrowed values
// maps.All lends), so a write through a value of one map is not seen
// through the other (docs/design/0071-maps-rest.md decisions 1-3), in
// file and source order.
func (t *translator) mapsCloneSites() []Diag {
	var out []Diag
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fn := t.calleeFunc(call)
			if !isMapsFunc(fn, "Clone", "Copy", "Insert") {
				return true
			}
			arg := call.Args[len(call.Args)-1] // Clone(m), Copy(dst, src)
			if fn.Name() == "Insert" {
				// Insert(m, maps.All(x)): the values of x
				all, ok := unparen(arg).(*ast.CallExpr)
				if !ok || len(all.Args) != 1 || !isMapsFunc(t.calleeFunc(all), "All") {
					return true
				}
				arg = all.Args[0]
			}
			tv, ok := t.info.Types[arg]
			if !ok {
				return true
			}
			m, ok := tv.Type.Underlying().(*types.Map)
			if !ok || !sharesInGo(m.Elem(), map[types.Type]bool{}) {
				return true
			}
			out = append(out, Diag{Pos: t.fset.Position(call.Pos()), Msg: "maps." + fn.Name() + ": copies the map's values where Go shares what they point to: a write through a value of one map is not seen through the other"})
			return true
		})
	}
	return out
}

// isMapsFunc reports whether fn is one of the named functions of
// package maps.
func isMapsFunc(fn *types.Func, names ...string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "maps" {
		return false
	}
	for _, n := range names {
		if fn.Name() == n {
			return true
		}
	}
	return false
}

// sharesInGo reports whether a Go copy of a value of type ty shares
// memory with the original: it holds a pointer, slice, map or interface
// (strings are immutable, channels are shared handles in GBC too).
func sharesInGo(ty types.Type, seen map[types.Type]bool) bool {
	if seen[ty] {
		return false
	}
	seen[ty] = true
	switch u := ty.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface:
		return true
	case *types.Array:
		return sharesInGo(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if sharesInGo(u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}
