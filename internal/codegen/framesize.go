package codegen

import (
	"fmt"
	"go/token"
	"sort"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// FrameWarning reports a function that runs on a goroutine stack and whose
// estimated frame is over a quarter of it (docs/design/0017-scheduler.md).
type FrameWarning struct {
	Pos   token.Pos // the function
	Name  string
	Frame int64     // estimated frame size in bytes
	Start token.Pos // a go statement or wg.Go literal that reaches it
}

// LargeGoroutineFrames finds the functions reachable from goroutine entry
// points (go statements, wg.Go literals) through direct calls, function
// values and closures created on the way, whose estimated frame (the sum
// of their locals' sizes) exceeds stack/4. Calls through interfaces and
// function-value parameters are not followed. The estimate ignores
// register allocation and slot sharing by the C compiler: it is meant to
// catch large arrays on goroutine stacks, not to bound stack use.
func LargeGoroutineFrames(prog *ir.Program, stack int64) []FrameWarning {
	bySrc := map[*types.Func]*ir.Func{}
	for _, fn := range prog.Funcs {
		bySrc[fn.Src] = fn
	}
	start := map[*ir.Func]token.Pos{} // reached function → goroutine start
	var work []*ir.Func
	reach := func(fn *ir.Func, from token.Pos) {
		if fn == nil || fn.Src.Archetype {
			return
		}
		if _, ok := start[fn]; !ok {
			start[fn] = from
			work = append(work, fn)
		}
	}
	// entries: scan every function for go statements and wg.Go literals
	for _, fn := range prog.Funcs {
		if fn.Src.Archetype {
			continue
		}
		lits := map[ir.LocalID]*ir.Func{} // closure locals of fn
		forStmts(fn, func(s ir.Stmt) {
			if a, ok := s.(*ir.Assign); ok {
				if mc, ok := a.Src.(*ir.MakeClosure); ok && len(a.Dst.Proj) == 0 {
					lits[a.Dst.Local] = mc.Fn
				}
			}
		})
		forStmts(fn, func(s ir.Stmt) {
			g, ok := s.(*ir.Go)
			if !ok {
				return
			}
			if g.Func != nil {
				reach(bySrc[g.Func], g.P)
			} else if g.Callee.Kind != ir.OpConst && len(g.Callee.Place.Proj) == 0 {
				reach(lits[g.Callee.Place.Local], g.P)
			}
		})
	}
	for len(work) > 0 {
		fn := work[len(work)-1]
		work = work[:len(work)-1]
		from := start[fn]
		forStmts(fn, func(s ir.Stmt) {
			var rv ir.Rvalue
			switch s := s.(type) {
			case *ir.Assign:
				rv = s.Src
			case *ir.Eval:
				rv = s.Src
			}
			switch r := rv.(type) {
			case *ir.Call:
				reach(bySrc[r.Func], from)
			case *ir.FuncValue:
				reach(bySrc[r.Func], from)
			case *ir.MakeClosure:
				reach(r.Fn, from)
			}
		})
	}
	var out []FrameWarning
	for fn, from := range start {
		var size int64
		for _, l := range fn.Locals {
			if l.Type != nil {
				size += typeSize(l.Type, 0)
			}
		}
		if size > stack/4 {
			out = append(out, FrameWarning{Pos: fn.Pos, Name: fn.Name, Frame: size, Start: from})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pos < out[j].Pos })
	return out
}

func forStmts(fn *ir.Func, f func(ir.Stmt)) {
	for _, b := range fn.Blocks {
		for _, s := range b.Stmts {
			f(s)
		}
	}
}

// typeSize estimates the C size of a value of type t (alignment padding
// ignored; runtime handles counted by their struct sizes).
func typeSize(t *types.Type, depth int) int64 {
	if depth > 32 {
		return 8
	}
	if types.IsIface(t) || types.IsIfaceRef(t) {
		return 16
	}
	switch t.Kind {
	case types.Bool, types.Int8, types.Uint8:
		return 1
	case types.Int16, types.Uint16:
		return 2
	case types.Int32, types.Uint32:
		return 4
	case types.Named:
		return typeSize(t.Name.Underlying, depth+1)
	case types.String, types.Slice, types.Fn, types.OwnFn, types.StaticFn, types.DeferList:
		return 24
	case types.View, types.MutView:
		return 16
	case types.Maybe, types.MutMaybe:
		return 24
	case types.Atomic:
		return typeSize(t.Elem, depth+1)
	case types.Array:
		return t.Len * typeSize(t.Elem, depth+1)
	case types.Struct:
		var n int64
		for _, f := range t.Fields {
			n += typeSize(f.Type, depth+1)
		}
		return n
	case types.Tuple:
		var n int64
		for _, e := range t.Elems {
			n += typeSize(e, depth+1)
		}
		return n
	case types.Cell, types.Mutex, types.RWMutex:
		return 16 + typeSize(t.Elem, depth+1)
	case types.Once:
		return 48 + typeSize(t.Elem, depth+1)
	case types.Map, types.WaitGroup:
		return 32
	case types.CountWG:
		return 16
	}
	return 8 // pointers, handles, int, float64
}

// FormatFrameWarning renders w for the command line.
func FormatFrameWarning(fset *token.FileSet, w FrameWarning, stack int64) string {
	return fmt.Sprintf("%s: warning: %s has a stack frame of about %d KiB, more than a quarter of the %d KiB goroutine stack, and runs on a goroutine\n\t%s: note: goroutine started here (build with a larger -stack, or allocate large arrays on the heap)",
		fset.Position(w.Pos), w.Name, (w.Frame+1023)/1024, stack/1024, fset.Position(w.Start))
}
