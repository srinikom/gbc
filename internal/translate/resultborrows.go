package translate

import (
	"go/ast"
	"go/types"
	"strings"

	"gbc/internal/directive"
)

// //gbc:result borrows(x) (M48 T13, docs/design/0040-go-source-mode.md
// decision 4) declares that a function's or method's pointer or slice
// results borrow parameter (or receiver) x: it is planned as a reference
// result function (0025 decision 3) with x as its one source, also for
// methods, which 0025 never infers. borrows(x, y) (M53 P4) lists
// several sources: each return is data of one of them, and a function
// names one lifetime on all of them (the result borrows each). Every return of such a result must
// be data of x (&x.items[i], x.buf[a:b], ...); anything else, nil
// included (GBC references are never nil), is an error at the return.
// A function gets a named lifetime on x at once (no repair needed); a
// method's result stays elided (GBC methods cannot name lifetimes), so
// it borrows the receiver and every other reference argument.

// planResultBorrows plans fd from its //gbc:result directive; false when
// it has none (0025's inference then applies).
func (t *translator) planResultBorrows(fn *types.Func, fd *ast.FuncDecl) bool {
	idx := -1
	for i, d := range t.directives {
		if d.Name == "result" && d.Node == ast.Node(fd) {
			idx = i
		}
	}
	var d directive.Directive
	var names []string
	switch {
	case idx >= 0:
		d = t.directives[idx]
		t.dirUsed[idx] = true
		names = directive.BorrowSources(d.Args)
	case t.recvReturns[fn]:
		// a receiver-returning method (0070 decision 2): as if it had
		// //gbc:result borrows(z)
		names = []string{fd.Recv.List[0].Names[0].Name}
		d = directive.Directive{Name: "result", Args: names, Pos: fd.Pos()}
	case t.onceResult(fd):
		// returns data of fields a Once's Do sets (oncefields.go): read
		// through Get, which borrows the receiver
		names = []string{fd.Recv.List[0].Names[0].Name}
		d = directive.Directive{Name: "result", Args: names, Pos: fd.Pos()}
	default:
		return false
	}
	var fields []*ast.Field
	if fd.Recv != nil {
		fields = append(fields, fd.Recv.List...)
	}
	fields = append(fields, fd.Type.Params.List...)
	srcs := map[*types.Var]bool{}
	var order []*types.Var
	for _, name := range names {
		var src *types.Var
		for _, fl := range fields {
			for _, n := range fl.Names {
				if n.Name == name {
					src, _ = t.info.Defs[n].(*types.Var)
				}
			}
		}
		if src == nil {
			return true // reported by the directive check
		}
		switch src.Type().Underlying().(type) {
		case *types.Slice, *types.Pointer, *types.Map:
			// a map source lends its entries (0045 decision 6)
		default:
			t.dirErrorf(d, "%s is not a pointer, slice or map: a result can only borrow through one", name)
			return true
		}
		srcs[src] = true
		order = append(order, src)
	}
	list := strings.Join(names, ", ")
	t.resultDirs[fd] = srcs
	sig := fn.Type().(*types.Signature)
	rf := &refFunc{fn: fn, decl: fd, results: map[int]bool{}, sources: srcs, required: map[*types.Var]mode{}}
	if fd.Type.Results != nil && t.planIterBorrows(fn, fd, d, order, rf) {
		return true // an iterator yielding borrows (iterborrows.go)
	}
	nres := fd.Type.Results.NumFields()
	for i := 0; i < sig.Results().Len(); i++ {
		switch sig.Results().At(i).Type().Underlying().(type) {
		case *types.Slice, *types.Pointer:
		default:
			continue
		}
		bad := false
		used := map[*types.Var]bool{}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				if len(n.Results) != nres {
					t.errorf(n.Pos(), "%s has //gbc:result borrows(%s): return its results explicitly", fd.Name.Name, list)
					bad = true
					return false
				}
				r := n.Results[i]
				if id, ok := unparen(r).(*ast.Ident); ok && id.Name == "nil" && t.info.Uses[id] == types.Universe.Lookup("nil") {
					t.errorf(r.Pos(), "%s's result borrows %s (//gbc:result) and cannot be nil: GBC references are never nil (return an index and a bool, or a zero element)", fd.Name.Name, list)
					bad = true
					return true
				}
				vs, _, good := t.paramDerived(fd, r, 0)
				for _, v := range vs {
					good = good && srcs[v]
					used[v] = true
				}
				if !good {
					t.errorf(r.Pos(), "%s is not data of %s (//gbc:result borrows(%s))", t.srcOf(r), orList(names), list)
					bad = true
				}
			}
			return true
		})
		if bad {
			continue
		}
		rf.results[i] = t.resultWritten(fn, i)
		for _, src := range order {
			if !used[src] {
				continue
			}
			m := mView
			switch src.Type().Underlying().(type) {
			case *types.Pointer, *types.Map:
				m = mRef
			}
			if rf.results[i] {
				m = mutOf(m)
			}
			if prev, ok := rf.required[src]; ok {
				m = joinMode(prev, m)
			}
			rf.required[src] = m
		}
	}
	if len(rf.results) == 0 {
		return true
	}
	for _, src := range order {
		if t.escapesOtherwise(fd, src) {
			t.dirErrorf(d, "%s is also stored or reassigned in %s: it cannot be borrowed by the result", src.Name(), fd.Name.Name)
			return true
		}
	}
	if fd.Recv == nil {
		t.narrow(rf)
	}
	t.refFuncs[fn] = rf
	return true
}

// orList is "x", "x or y", "x, y or z".
func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// resultShared reports whether fn has the shared form of the directive,
// //gbc:result ref borrows(...) (M76, 0077 decision 7): its borrowed
// results are shared (ref[T], view[T]) also when fn is exported, where
// an exported pointer result is otherwise mutable (resultWritten). The
// checker then rejects writes through the result, and a mutable use of
// the source while it is held, as for any shared borrow.
func (t *translator) resultShared(fn *types.Func) bool {
	fd := t.funcs[fn]
	if fd == nil {
		return false
	}
	for _, d := range t.directives {
		if d.Name == "result" && d.Node == ast.Node(fd) {
			return directive.ResultShared(d.Args)
		}
	}
	return false
}

// ifaceResultRef is the //gbc:result ref directive on interface method
// field f, or nil: the method's pointer and slice results are shared
// borrows of the receiver (ref[T], view[T]), so an implementation whose
// result is //gbc:result ref borrows(recv) implements it (M76,
// ecdh.KeyExchanger.PublicKey).
func (t *translator) ifaceResultRef(f *ast.Field) *directive.Directive {
	for i, d := range t.directives {
		if d.Name == "result" && d.Node == ast.Node(f) {
			t.dirUsed[i] = true
			return &t.directives[i]
		}
	}
	return nil
}
