package ir

import (
	"go/token"

	"gbc/internal/types"
)

// Panic points (docs/design/0009-panics.md). A statement that may panic
// transfers control to its block's unwind target; analyses treat each such
// statement as an exit edge, and code generation emits the checks that
// take it. Both use MayPanic / TermMayPanic so they agree on where control
// can leave a block.

// PlaceMayPanic reports whether evaluating place p of function fn performs a
// runtime check (index bounds, nil box dereference).
func PlaceMayPanic(fn *Func, p Place) bool {
	t := fn.Locals[p.Local].Type
	for _, pr := range p.Proj {
		switch pr.Kind {
		case ProjIndex:
			return true
		case ProjDeref:
			if t.Kind == types.Box || types.IsShared(t) {
				return true
			}
		}
		t = ProjType(t, pr)
	}
	return false
}

func operandMayPanic(fn *Func, o Operand) bool {
	return o.Kind != OpConst && PlaceMayPanic(fn, o.Place)
}

func anyOperandMayPanic(fn *Func, ops []Operand) bool {
	for _, o := range ops {
		if operandMayPanic(fn, o) {
			return true
		}
	}
	return false
}

// RvalueMayPanic reports whether evaluating rv may panic: a call (the
// callee may panic), a runtime check, or a failed assertion.
func RvalueMayPanic(fn *Func, rv Rvalue) bool {
	switch r := rv.(type) {
	case *Use:
		return operandMayPanic(fn, r.Op)
	case *BinOp:
		if operandMayPanic(fn, r.X) || operandMayPanic(fn, r.Y) {
			return true
		}
		switch r.Op {
		case token.QUO, token.REM:
			return types.IsInteger(r.X.Type)
		case token.SHL, token.SHR:
			return types.IsInteger(r.Y.Type) && !types.IsUnsigned(r.Y.Type)
		}
		return false
	case *UnOp:
		return operandMayPanic(fn, r.X)
	case *Ref:
		return PlaceMayPanic(fn, r.Place) || r.Conv != nil && r.Conv.Kind == ConvAssert && r.Conv.Mode == AssertPanic
	case *SliceRef:
		return true // bounds check
	case *MakeClosure:
		if anyOperandMayPanic(fn, r.Ops) {
			return true
		}
		for _, p := range r.Places {
			if PlaceMayPanic(fn, p) {
				return true
			}
		}
		return false
	case *FuncValue:
		return false
	case *FnBorrow:
		return PlaceMayPanic(fn, r.Place)
	case *MapRef:
		return r.Mode != MapZero || PlaceMayPanic(fn, r.Map) || operandMayPanic(fn, r.Key)
	case *MapEntry:
		return PlaceMayPanic(fn, r.Map) || operandMayPanic(fn, r.Index)
	case *Call, *CallValue, *CallIface:
		return true
	case *Fmt:
		// fmt catches panics of String/Error methods (as Go does)
		return anyOperandMayPanic(fn, r.AllArgs())
	case *Builtin:
		switch r.Name {
		case "make", "substr", "strindex", "split", "makechan", "chansend", "close", "cborrow", "cborrowmut", "lockchecked", "once.do", "onceget", "oncepeek", "reslice", "resize", "cwg.Add", "cwg.Done":
			return true
		}
		if GenericMayPanic(r.Name) {
			return true
		}
		return anyOperandMayPanic(fn, r.Args)
	case *Aggregate:
		return anyOperandMayPanic(fn, r.Ops)
	case *Take:
		return PlaceMayPanic(fn, r.Place)
	case *TypeTest:
		return operandMayPanic(fn, r.Op)
	}
	return true
}

// MayPanic reports whether executing statement s may panic. Destruction
// never panics: a panic escaping a Drop method aborts the program.
func MayPanic(fn *Func, s Stmt) bool {
	switch s := s.(type) {
	case *Assign:
		return RvalueMayPanic(fn, s.Src) || PlaceMayPanic(fn, s.Dst)
	case *Eval:
		return RvalueMayPanic(fn, s.Src)
	case *AppendInPlace:
		return s.Op != "" || PlaceMayPanic(fn, s.Place) || anyOperandMayPanic(fn, s.Elems)
	case *Swap:
		return PlaceMayPanic(fn, s.A) || PlaceMayPanic(fn, s.B)
	case *MapInsert:
		return true // nil map
	case *MapDelete:
		return PlaceMayPanic(fn, s.Map) || operandMayPanic(fn, s.Key)
	case *DeferMark:
		// the end of a deferred call run on a normal exit is where a
		// panic it raised starts unwinding
		return !s.Begin && !s.Unwinding
	case *Go:
		return s.Func == nil && operandMayPanic(fn, s.Callee) || anyOperandMayPanic(fn, s.Args)
	case *Select:
		for _, c := range s.Cases {
			if c.Send || operandMayPanic(fn, c.Chan) {
				return true // send on a closed channel
			}
		}
	}
	return false
}

// TermMayPanic reports whether terminator t may panic.
func TermMayPanic(fn *Func, t Terminator) bool {
	switch t := t.(type) {
	case *Panic:
		return true
	case *If:
		return operandMayPanic(fn, t.Cond)
	}
	return false
}
